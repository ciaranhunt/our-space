#!/usr/bin/env python3
"""Generate a manual HTTPS OTA manifest for an already Ad Hoc signed IPA."""
import argparse
import plistlib
from urllib.parse import urlsplit

parser = argparse.ArgumentParser(description=__doc__)
parser.add_argument('--ipa-url', required=True, help='HTTPS URL serving the signed IPA directly')
parser.add_argument('--bundle-id', required=True, help='Same IOS_BUNDLE_ID used for signing')
parser.add_argument('--version', default='1.0.0')
parser.add_argument('--output', required=True, help='Output manifest.plist path')
args = parser.parse_args()
url = urlsplit(args.ipa_url)
if url.scheme != 'https' or not url.hostname or url.username or url.password or url.fragment:
    parser.error('Use a direct HTTPS IPA URL without embedded credentials or fragments')
manifest = {'items': [{'assets': [{'kind': 'software-package', 'url': args.ipa_url}], 'metadata': {
    'bundle-identifier': args.bundle_id, 'bundle-version': args.version,
    'kind': 'software', 'title': '我们的空间'
}}]}
with open(args.output, 'wb') as f:
    plistlib.dump(manifest, f)
