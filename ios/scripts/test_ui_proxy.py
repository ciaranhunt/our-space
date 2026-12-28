"""Real local HTTP proxy contract; no production endpoint or login."""
import http.server
import importlib.util
from pathlib import Path
import threading
import unittest
import urllib.error
import urllib.request

spec = importlib.util.spec_from_file_location('ui_proxy', Path(__file__).with_name('ui-proxy.py'))
proxy = importlib.util.module_from_spec(spec)
spec.loader.exec_module(proxy)


class ProxyContractTests(unittest.TestCase):
    def test_media_headers_bytes_size_and_binary_response(self):
        received = []

        class Upstream(http.server.BaseHTTPRequestHandler):
            def log_message(self, *args):
                pass

            def do_POST(self):
                body = self.rfile.read(int(self.headers.get('Content-Length', '0')))
                received.append((self.path, dict(self.headers), body))
                self.send_response(409 if self.path.endswith('/conflict') else 200)
                self.send_header('Content-Type', 'image/jpeg')
                self.send_header('Cache-Control', 'no-store')
                self.end_headers()
                self.wfile.write(b'\xff\xd8binary-image\xff\xd9')

            do_GET = do_POST

        upstream = http.server.ThreadingHTTPServer(('127.0.0.1', 0), Upstream)
        handler = type('TestProxy', (proxy.Handler,), {'upstream': 'http://127.0.0.1:' + str(upstream.server_port)})
        gateway = http.server.ThreadingHTTPServer(('127.0.0.1', 0), handler)
        workers = []
        for server in (upstream, gateway):
            worker = threading.Thread(target=server.serve_forever, kwargs={'poll_interval': 0.01}, daemon=True)
            worker.start()
            workers.append(worker)
        try:
            base = 'http://127.0.0.1:' + str(gateway.server_port)
            opener = urllib.request.build_opener(urllib.request.ProxyHandler({}))
            body = b'\xff\xd8' + b'x' * 40000 + b'\xff\xd9'
            req = urllib.request.Request(base + '/api/media?kind=memories', data=body,
                headers={'Authorization': 'Bearer isolated-fixture', 'Content-Type': 'image/jpeg', 'Idempotency-Key': 'isolated-retry-key'})
            with opener.open(req) as response:
                self.assertEqual(response.headers['Content-Type'], 'image/jpeg')
                self.assertEqual(response.headers['Cache-Control'], 'no-store')
                self.assertEqual(response.read(), b'\xff\xd8binary-image\xff\xd9')
            path, headers, forwarded = received[0]
            self.assertEqual(path, '/api/media?kind=memories')
            headers = {k.lower(): v for k, v in headers.items()}
            self.assertEqual(headers['idempotency-key'], 'isolated-retry-key')
            self.assertEqual(headers['content-type'], 'image/jpeg')
            self.assertEqual(headers['authorization'], 'Bearer isolated-fixture')
            self.assertEqual(forwarded, body)
            with opener.open(urllib.request.Request(base + '/api/media/' + 'a' * 32, headers={'Authorization': 'Bearer isolated-fixture'})) as response:
                self.assertEqual(response.headers['Content-Type'], 'image/jpeg')
                self.assertEqual(response.read(), b'\xff\xd8binary-image\xff\xd9')
            self.assertEqual(received[1][0], '/api/media/' + 'a' * 32)
            with self.assertRaises(urllib.error.HTTPError) as error:
                opener.open(urllib.request.Request(base + '/api/modules/memories', data=body))
            self.assertEqual(error.exception.code, 413)
            self.assertEqual(len(received), 2)
            with self.assertRaises(urllib.error.HTTPError) as error:
                opener.open(urllib.request.Request(base + '/api/conflict', data=b'{}'))
            self.assertEqual(error.exception.code, 409)
        finally:
            for server in (gateway, upstream):
                server.shutdown()
                server.server_close()
            for worker in workers:
                worker.join(timeout=2)
