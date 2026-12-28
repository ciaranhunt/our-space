#!/bin/bash
set -euo pipefail
# Never enable shell tracing; all signing secrets arrive through step environment variables.
cd "$(dirname "$0")/.."
for name in IOS_CERTIFICATE_P12_BASE64 IOS_CERTIFICATE_PASSWORD IOS_PROFILE_BASE64 IOS_TEAM_ID IOS_BUNDLE_ID; do
  if [[ -z "${!name:-}" ]]; then echo "Missing required signing configuration: $name" >&2; exit 1; fi
done
: "${OURPLACE_API_BASE_URL:?Set OURPLACE_API_BASE_URL to the deployed HTTPS API origin}"
: "${RUNNER_TEMP:?Run this script on an isolated macOS runner}"
export SIGNING_TEMP="$RUNNER_TEMP/ourplace-signing"
KEYCHAIN="$RUNNER_TEMP/ourplace-signing.keychain-db"
mkdir -p "$SIGNING_TEMP" build/artifacts
chmod 700 "$SIGNING_TEMP"
# trap covers ordinary failure; workflow always() cleanup also covers cancelled jobs.
trap 'bash scripts/cleanup-signing.sh' EXIT
python3 - <<'PY'
import base64, os
from pathlib import Path
p = Path(os.environ['SIGNING_TEMP'])
for key, name in [('IOS_CERTIFICATE_P12_BASE64', 'certificate.p12'), ('IOS_PROFILE_BASE64', 'profile.mobileprovision')]:
    try:
        (p / name).write_bytes(base64.b64decode(os.environ[key], validate=True))
        (p / name).chmod(0o600)
    except Exception:
        raise SystemExit('Invalid base64 signing material; check GitHub Secrets')
PY
security cms -D -i "$SIGNING_TEMP/profile.mobileprovision" > "$SIGNING_TEMP/profile.plist"
python3 scripts/validate-profile.py
PROFILE_UUID="$(cat "$SIGNING_TEMP/profile-uuid")"
KEYCHAIN_PASSWORD="$(openssl rand -hex 32)"
echo "::add-mask::$KEYCHAIN_PASSWORD"
security create-keychain -p "$KEYCHAIN_PASSWORD" "$KEYCHAIN"
security set-keychain-settings -lut 21600 "$KEYCHAIN"
security unlock-keychain -p "$KEYCHAIN_PASSWORD" "$KEYCHAIN"
security import "$SIGNING_TEMP/certificate.p12" -P "$IOS_CERTIFICATE_PASSWORD" -t cert -f pkcs12 -k "$KEYCHAIN" -T /usr/bin/codesign -T /usr/bin/security > /dev/null
security set-key-partition-list -S apple-tool:,apple:,codesign: -k "$KEYCHAIN_PASSWORD" "$KEYCHAIN" > /dev/null
security list-keychains -d user -s "$KEYCHAIN" "$HOME/Library/Keychains/login.keychain-db"
xcodebuild -project OurPlace.xcodeproj -scheme OurPlace -configuration Release \
  -sdk iphoneos -destination 'generic/platform=iOS' -archivePath build/OurPlace.xcarchive \
  "PRODUCT_BUNDLE_IDENTIFIER=$IOS_BUNDLE_ID" "DEVELOPMENT_TEAM=$IOS_TEAM_ID" \
  "OURPLACE_API_BASE_URL=$OURPLACE_API_BASE_URL" \
  CODE_SIGN_STYLE=Manual CODE_SIGN_IDENTITY='Apple Distribution' \
  "PROVISIONING_PROFILE_SPECIFIER=$PROFILE_UUID" "OTHER_CODE_SIGN_FLAGS=--keychain $KEYCHAIN" archive
xcodebuild -exportArchive -archivePath build/OurPlace.xcarchive \
  -exportOptionsPlist "$SIGNING_TEMP/ExportOptions.plist" -exportPath build/signed-export
test -f build/signed-export/OurPlace.ipa
cp build/signed-export/OurPlace.ipa build/artifacts/OurPlace-AdHoc-SIGNED.ipa
cat > build/artifacts/SIGNED-READ-ME.txt <<'TEXT'
Ad Hoc signed IPA for registered devices in the supplied provisioning profile only.
Requires iOS 17+ and unexpired Apple Distribution certificate/profile. This is not an App Store release.
GitHub's artifact URL is not an OTA installation manifest. See ios/README.md for installation options.
TEXT
