#!/usr/bin/env python3
"""Ephemeral simulator HTTPS proxy; only localhost, no request/credential logging."""
import http.server
import ssl
import sys
import urllib.error
import urllib.parse
import urllib.request


class NoRedirect(urllib.request.HTTPRedirectHandler):
    def redirect_request(self, req, fp, code, msg, headers, newurl):
        return None


class Handler(http.server.BaseHTTPRequestHandler):
    upstream = 'http://127.0.0.1:3344'

    def log_message(self, *args):
        pass

    def proxy(self):
        path = urllib.parse.urlsplit(self.path).path
        if not (path.startswith('/api/') or path == '/health'):
            self.send_error(404)
            return
        try:
            length = int(self.headers.get('Content-Length', '0'))
        except ValueError:
            self.send_error(400)
            return
        limit = 8 * 1024 * 1024 if path == '/api/media' else 32768
        if length < 0 or length > limit:
            self.send_error(413)
            return
        headers = {key: self.headers[key] for key in
                   ('Authorization', 'Content-Type', 'Idempotency-Key')
                   if self.headers.get(key) is not None}
        request = urllib.request.Request(
            self.upstream + self.path,
            data=self.rfile.read(length) if length else None,
            method=self.command, headers=headers)
        opener = urllib.request.build_opener(
            urllib.request.ProxyHandler({}), NoRedirect())
        try:
            response = opener.open(request, timeout=60)
        except urllib.error.HTTPError as error:
            response = error
        with response:
            data = response.read()
            self.send_response(response.code)
            for key in ('Content-Type', 'Cache-Control', 'X-Content-Type-Options'):
                if response.headers.get(key):
                    self.send_header(key, response.headers[key])
            self.send_header('Content-Length', str(len(data)))
            self.end_headers()
            self.wfile.write(data)

    do_GET = do_POST = do_PUT = do_PATCH = do_DELETE = proxy


def main():
    server = http.server.ThreadingHTTPServer(('127.0.0.1', 3443), Handler)
    context = ssl.SSLContext(ssl.PROTOCOL_TLS_SERVER)
    context.load_cert_chain(sys.argv[1], sys.argv[2])
    server.socket = context.wrap_socket(server.socket, server_side=True)
    server.serve_forever()


if __name__ == '__main__':
    main()
