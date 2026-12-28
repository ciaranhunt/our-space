#!/bin/bash
set -euo pipefail
cd "$(dirname "$0")/.."
mkdir -p build/artifacts
API_BASE_URL="${OURPLACE_API_BASE_URL:-https://api.example.com}"
xcodebuild -project OurPlace.xcodeproj -scheme OurPlace -configuration Release \
  -sdk iphoneos -destination 'generic/platform=iOS' -derivedDataPath build/unsigned \
  CODE_SIGNING_ALLOWED=NO CODE_SIGNING_REQUIRED=NO \
  OURPLACE_API_BASE_URL="$API_BASE_URL" build
APP=build/unsigned/Build/Products/Release-iphoneos/OurPlace.app
test -d "$APP"
if codesign --verify "$APP" 2>/dev/null; then
  echo 'Expected an unsigned app but found a signature.' >&2; exit 1
fi
mkdir -p build/package/Payload
cp -R "$APP" build/package/Payload/
(cd build/package && ditto -c -k --keepParent Payload ../artifacts/OurPlace-2.2-plugins-memories-UNSIGNED-device.ipa)
cat > build/artifacts/UNSIGNED-READ-ME.txt <<'TEXT'
OurPlace-2.2-plugins-memories-UNSIGNED-device.ipa is an UNSIGNED ARM64 device build.
It CANNOT be installed directly on iPhone or iPad, and is NOT an Ad Hoc or App Store release.
It must be signed with a valid Apple certificate and a matching provisioning profile
that includes the target device before installation. See ios/README.md.
TEXT
