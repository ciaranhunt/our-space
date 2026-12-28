#!/usr/bin/env python3
"""Validate an Ad Hoc profile and write only non-secret build parameters to a file."""
from datetime import datetime, timezone
from pathlib import Path
import os
import plistlib
import re
import shutil
import sys


def prepare(profile, team, bundle, temp, profile_dir):
    if not re.fullmatch(r'[A-Z0-9]{10}', team):
        raise ValueError('IOS_TEAM_ID must be a 10-character Apple team ID')
    if not re.fullmatch(r'[A-Za-z0-9-]+(?:\.[A-Za-z0-9-]+)+', bundle):
        raise ValueError('IOS_BUNDLE_ID must be a reverse-DNS identifier')
    if team not in profile.get('TeamIdentifier', []):
        raise ValueError('Provisioning profile team does not match IOS_TEAM_ID')
    expiry = profile.get('ExpirationDate')
    if not isinstance(expiry, datetime) or expiry.replace(tzinfo=timezone.utc) <= datetime.now(timezone.utc):
        raise ValueError('Provisioning profile has expired or has no expiration date')
    entitlements = profile.get('Entitlements', {})
    if entitlements.get('application-identifier') != team + '.' + bundle:
        raise ValueError('Use an explicit Ad Hoc App ID matching IOS_TEAM_ID and IOS_BUNDLE_ID')
    if entitlements.get('get-task-allow', False) or profile.get('ProvisionsAllDevices') or not profile.get('ProvisionedDevices'):
        raise ValueError('An Ad Hoc distribution profile containing registered devices is required')
    uuid = profile.get('UUID', '')
    if not re.fullmatch(r'[A-Fa-f0-9-]{36}', uuid):
        raise ValueError('Invalid provisioning profile UUID')
    (temp / 'profile-uuid').write_text(uuid)
    # Modern Xcode uses UserData; retain legacy location for compatibility.
    for directory in [profile_dir / 'Developer/Xcode/UserData/Provisioning Profiles', profile_dir / 'MobileDevice/Provisioning Profiles']:
        directory.mkdir(parents=True, exist_ok=True)
        shutil.copyfile(temp / 'profile.mobileprovision', directory / (uuid + '.mobileprovision'))
    options = dict(method='release-testing', signingStyle='manual', teamID=team,
                   signingCertificate='Apple Distribution', provisioningProfiles={bundle: uuid},
                   stripSwiftSymbols=True, manageAppVersionAndBuildNumber=False)
    (temp / 'ExportOptions.plist').write_bytes(plistlib.dumps(options))
    return uuid

if __name__ == '__main__':
    temp = Path(os.environ['SIGNING_TEMP'])
    try:
        prepare(plistlib.loads((temp / 'profile.plist').read_bytes()), os.environ['IOS_TEAM_ID'],
                os.environ['IOS_BUNDLE_ID'], temp, Path.home() / 'Library')
    except (ValueError, KeyError, OSError):
        # Never dump profile contents, device identifiers, or secret environment values.
        sys.exit('Signing profile validation failed: check expiry, Ad Hoc type, registered devices, explicit App ID and team/bundle variables.')
