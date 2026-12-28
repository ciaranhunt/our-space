from datetime import datetime, timedelta
from pathlib import Path
from tempfile import TemporaryDirectory
import copy
import importlib.util
import plistlib
import unittest

spec = importlib.util.spec_from_file_location('profile_validator', Path(__file__).with_name('validate-profile.py'))
validator = importlib.util.module_from_spec(spec)
spec.loader.exec_module(validator)

class ProfileTests(unittest.TestCase):
    def setUp(self):
        self.directory = TemporaryDirectory()
        self.addCleanup(self.directory.cleanup)
        self.root = Path(self.directory.name)
        self.temp = self.root / 'temp'
        self.temp.mkdir()
        (self.temp / 'profile.mobileprovision').write_bytes(b'test fixture')
        self.profile = {
            'UUID': '12345678-1234-1234-1234-123456789ABC',
            'TeamIdentifier': ['ABCDE12345'],
            'ExpirationDate': datetime.now() + timedelta(days=10),
            'ProvisionedDevices': ['test-device'],
            'Entitlements': {'application-identifier': 'ABCDE12345.com.example.ourplace', 'get-task-allow': False}
        }
    def prepare(self, profile):
        return validator.prepare(profile, 'ABCDE12345', 'com.example.ourplace', self.temp, self.root / 'Library')
    def test_valid_adhoc_generates_export_and_installs_profiles(self):
        uuid = self.prepare(self.profile)
        options = plistlib.loads((self.temp / 'ExportOptions.plist').read_bytes())
        self.assertEqual(options['method'], 'release-testing')
        self.assertEqual(options['provisioningProfiles'], {'com.example.ourplace': uuid})
        self.assertTrue((self.root / 'Library/Developer/Xcode/UserData/Provisioning Profiles' / (uuid + '.mobileprovision')).is_file())
    def test_invalid_profiles_are_rejected(self):
        for key, value in [('TeamIdentifier', ['OTHER12345']), ('ExpirationDate', datetime.now() - timedelta(days=1)), ('ProvisionedDevices', []), ('ProvisionsAllDevices', True), ('UUID', '../../unsafe')]:
            profile = copy.deepcopy(self.profile)
            profile[key] = value
            with self.subTest(key=key), self.assertRaises(ValueError):
                self.prepare(profile)
        for app_id, debug in [('ABCDE12345.*', False), ('ABCDE12345.com.example.ourplace', True)]:
            profile = copy.deepcopy(self.profile)
            profile['Entitlements'] = {'application-identifier': app_id, 'get-task-allow': debug}
            with self.assertRaises(ValueError):
                self.prepare(profile)

if __name__ == '__main__':
    unittest.main()
