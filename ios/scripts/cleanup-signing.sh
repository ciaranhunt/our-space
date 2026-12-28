#!/bin/bash
set -eu
: "${RUNNER_TEMP:?Missing runner temporary directory}"
SIGNING_TEMP="$RUNNER_TEMP/ourplace-signing"
KEYCHAIN="$RUNNER_TEMP/ourplace-signing.keychain-db"
if [[ -f "$SIGNING_TEMP/profile-uuid" ]]; then
  PROFILE_UUID="$(cat "$SIGNING_TEMP/profile-uuid")"
  if [[ "$PROFILE_UUID" =~ ^[a-fA-F0-9-]{36}$ ]]; then
    rm -f "$HOME/Library/MobileDevice/Provisioning Profiles/$PROFILE_UUID.mobileprovision" \
      "$HOME/Library/Developer/Xcode/UserData/Provisioning Profiles/$PROFILE_UUID.mobileprovision"
  fi
fi
security delete-keychain "$KEYCHAIN" > /dev/null 2>&1 || true
rm -rf "$SIGNING_TEMP"
