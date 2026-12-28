#!/bin/bash
set -euo pipefail
cd "$(dirname "$0")/.."
mkdir -p build
xcrun simctl list devices available -j > build/devices.json
DEVICE_ID="$(python3 - <<'PY'
import json
with open('build/devices.json') as f:
    devices = json.load(f)['devices']
for device in devices.get('com.apple.CoreSimulator.SimRuntime.iOS-26-2', []):
    if device.get('isAvailable') and device['name'].startswith('iPhone'):
        print(device['udid'])
        break
else:
    raise SystemExit('The pinned Xcode 26.2 requires an installed iOS 26.2 iPhone simulator runtime.')
PY
)"
# Run real UI flows against an isolated local API over trusted ephemeral HTTPS.
UI_BUILD="$PWD/build"
(cd ../server && go build -o "$UI_BUILD/ui-api" .)
APP_ENV=development HOST=127.0.0.1 PORT=3344 DATABASE_PATH="$UI_BUILD/ui.sqlite" "$UI_BUILD/ui-api" > "$UI_BUILD/ui-api.log" 2>&1 &
API_PID=$!
openssl req -x509 -newkey rsa:2048 -nodes -days 1 -subj '/CN=OurPlace Simulator Only' -addext 'subjectAltName=IP:127.0.0.1,DNS:localhost' -addext 'extendedKeyUsage=serverAuth' -keyout "$UI_BUILD/localhost.key" -out "$UI_BUILD/localhost.crt" > /dev/null 2>&1
chmod 600 "$UI_BUILD/localhost.key"
python3 scripts/ui-proxy.py "$UI_BUILD/localhost.crt" "$UI_BUILD/localhost.key" > "$UI_BUILD/ui-proxy.log" 2>&1 &
PROXY_PID=$!
finish() {
  mkdir -p build/UI-screenshots
  xcrun simctl spawn "$DEVICE_ID" log show --style compact --last 10m --predicate 'process == "OurPlace"' > build/UI-screenshots/app-runtime.txt 2>&1 || true
  kill "$API_PID" "$PROXY_PID" 2>/dev/null || true
  rm -f "$UI_BUILD/localhost.key"
  if [[ -d build/Tests.xcresult && ! -f build/.screenshots-exported ]]; then
    mkdir -p build/UI-screenshots
    xcrun xcresulttool export attachments --path build/Tests.xcresult --output-path build/UI-screenshots || true
  fi
}
trap finish EXIT
sleep 1
curl --noproxy '*' --fail --silent --cacert "$UI_BUILD/localhost.crt" https://127.0.0.1:3443/health
xcrun simctl boot "$DEVICE_ID" 2>/dev/null || true
xcrun simctl bootstatus "$DEVICE_ID" -b
xcrun simctl keychain "$DEVICE_ID" add-root-cert "$UI_BUILD/localhost.crt"
# A generated local image exercises the real system picker without external photos.
python3 - <<'PYFIXTURE'
import struct, zlib
from pathlib import Path
width, height = 120, 80
rows = b''.join(b'\x00' + bytes([35, 130, 115]) * width for _ in range(height))
def chunk(kind, data):
    return struct.pack('>I', len(data)) + kind + data + struct.pack('>I', zlib.crc32(kind + data) & 0xffffffff)
png = b'\x89PNG\r\n\x1a\n' + chunk(b'IHDR', struct.pack('>IIBBBBB', width, height, 8, 2, 0, 0, 0)) + chunk(b'IDAT', zlib.compress(rows)) + chunk(b'IEND', b'')
Path('build/Orca-UI-photo-fixture.png').write_bytes(png)
PYFIXTURE
xcrun simctl addmedia "$DEVICE_ID" "$UI_BUILD/Orca-UI-photo-fixture.png"
xcrun simctl ui "$DEVICE_ID" appearance light
# Fail early on the targeted photo lifecycle regression before the full real UI flow.
xcodebuild -project OurPlace.xcodeproj -scheme OurPlace -configuration Debug \
  -destination "platform=iOS Simulator,id=$DEVICE_ID" -derivedDataPath build/simulator \
  -resultBundlePath build/PhotoState.xcresult -parallel-testing-enabled NO \
  -only-testing:OurPlaceTests/PrivatePhotoStateTests \
  CODE_SIGNING_ALLOWED=YES CODE_SIGN_IDENTITY=- \
  OURPLACE_API_BASE_URL=https://127.0.0.1:3443 test
xcodebuild -project OurPlace.xcodeproj -scheme OurPlace -configuration Debug \
  -destination "platform=iOS Simulator,id=$DEVICE_ID" -derivedDataPath build/simulator \
  -resultBundlePath build/Tests.xcresult -parallel-testing-enabled NO \
  CODE_SIGNING_ALLOWED=YES CODE_SIGN_IDENTITY=- \
  OURPLACE_API_BASE_URL=https://127.0.0.1:3443 test
xcodebuild -project OurPlace.xcodeproj -scheme OurPlace -configuration Debug \
  -sdk iphonesimulator -destination 'generic/platform=iOS Simulator' \
  -derivedDataPath build/analysis CODE_SIGNING_ALLOWED=NO analyze

mkdir -p build/UI-screenshots
xcrun xcresulttool export attachments --path build/Tests.xcresult --output-path build/UI-screenshots
touch build/.screenshots-exported
xcrun simctl ui "$DEVICE_ID" appearance dark
xcrun simctl launch "$DEVICE_ID" local.ourplace.app
sleep 2
xcrun simctl io "$DEVICE_ID" screenshot build/UI-screenshots/09-dark-home.png
xcrun simctl ui "$DEVICE_ID" content_size accessibility-extra-large
sleep 1
xcrun simctl io "$DEVICE_ID" screenshot build/UI-screenshots/10-dynamic-type.png
xcrun simctl ui "$DEVICE_ID" content_size large
xcrun simctl ui "$DEVICE_ID" appearance light
