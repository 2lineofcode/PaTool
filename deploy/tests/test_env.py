import json
import os
from pathlib import Path
import re
import subprocess
import unittest

ROOT = Path(__file__).resolve().parents[2]


class EnvTests(unittest.TestCase):
    def template_keys(self):
        return re.findall(r'^([A-Z][A-Z0-9_]*)=', (ROOT / '.env.example').read_text(), re.M)

    def clean_environment(self):
        return {key: value for key, value in os.environ.items() if key not in self.template_keys()}

    def compose(self, env, env_file='.env.example'):
        return subprocess.run(
            ['docker', 'compose', '--env-file', env_file, '-f',
             'deploy/compose.yaml', '--profile', '*', 'config', '--format', 'json'],
            cwd=ROOT, env=env, capture_output=True, text=True)

    def test_template_covers_compose_inputs_without_duplicate_keys(self):
        keys = self.template_keys()
        referenced = set(re.findall(r'\$\{([A-Z][A-Z0-9_]*)', (ROOT / 'deploy/compose.yaml').read_text()))
        self.assertEqual(len(keys), len(set(keys)))
        self.assertEqual(set(keys), referenced)

    def test_fresh_template_uses_default_storage(self):
        env = self.clean_environment()
        result = self.compose(env)
        self.assertEqual(result.returncode, 0, 'Template did not resolve')
        config = json.loads(result.stdout)
        self.assert_download_mounts(config, ROOT / '.appdata/downloads')
        cache_mounts = {
            'whisper': {'/cache': 'whisper-cache'},
            'kiyo-worker': {'/data': 'kiyo', '/weights': 'kiyo-weights'},
            'restore-worker': {'/data': 'restore', '/weights': 'restore-weights'},
            'kiyo': {'/data': 'kiyo', '/weights': 'kiyo-weights'},
            'translate': {'/models': 'hy-mt2'},
        }
        for service, paths in cache_mounts.items():
            mounts = {mount['target']: mount for mount in config['services'][service]['volumes']}
            for target, directory in paths.items():
                self.assertEqual(mounts[target]['type'], 'bind', (service, target))
                self.assertEqual(mounts[target]['source'], str(ROOT / '.appdata' / directory))
        self.assertTrue(config['services']['translate']['volumes'][0]['read_only'])

    def test_host_identity_is_used_for_data_services(self):
        result = self.compose(self.clean_environment() | {'PATOOL_UID': '1002', 'PATOOL_GID': '1003'})
        self.assertEqual(result.returncode, 0, result.stderr)
        services = json.loads(result.stdout)['services']
        for name in ('patool', 'whisper', 'translate', 'ffmate', 'kiyo-worker', 'kiyo'):
            self.assertEqual(services[name]['user'], '1002:1003', name)
        browser = services['browser']['environment']
        self.assertEqual((browser['USER_ID'], browser['GROUP_ID']), ('1002', '1003'))
        for name in ('ffmate', 'kiyo-worker', 'kiyo'):
            args = services[name]['build']['args']
            self.assertEqual((args['PATOOL_UID'], args['PATOOL_GID']), ('1002', '1003'), name)
        self.assertEqual(services['whisper']['environment']['XDG_CACHE_HOME'], '/cache')

    def test_patool_host_port_defaults_to_8080_and_can_be_overridden(self):
        for override, published in [({}, '8080'), ({'PATOOL_PORT': '18080'}, '18080')]:
            with self.subTest(port=published):
                result = self.compose(self.clean_environment() | override, '/dev/null')
                self.assertEqual(result.returncode, 0, result.stderr)
                port, = json.loads(result.stdout)['services']['patool']['ports']
                self.assertEqual((port['host_ip'], port['published'], port['target']),
                                 ('0.0.0.0', published, 8080))

    def test_download_directory_can_be_overridden_or_left_empty(self):
        for configured, expected in [('/srv/patool-media', Path('/srv/patool-media')),
                                     ('', ROOT / '.appdata/downloads')]:
            with self.subTest(configured=configured):
                env = self.clean_environment()
                env['DOWNLOADS_DIR'] = configured
                result = self.compose(env)
                self.assertEqual(result.returncode, 0, result.stderr)
                self.assert_download_mounts(json.loads(result.stdout), expected)

    def test_whisper_model_can_reuse_a_cached_variant(self):
        env = self.clean_environment() | {'ASR_MODEL': 'large-v3'}
        result = self.compose(env)
        self.assertEqual(result.returncode, 0, result.stderr)
        whisper = json.loads(result.stdout)['services']['whisper']
        self.assertEqual(whisper['environment']['ASR_MODEL'], 'large-v3')

    def test_translation_model_can_be_swapped_in_configuration(self):
        env = self.clean_environment() | {'TRANSLATE_MODEL_FILE': 'other.gguf', 'TRANSLATE_MODELS_DIR': '/srv/experiments'}
        result = self.compose(env)
        self.assertEqual(result.returncode, 0, result.stderr)
        translate = json.loads(result.stdout)['services']['translate']
        self.assertIn('/models/other.gguf', translate['command'])
        self.assertIn('patool-translate', translate['command'])
        self.assertEqual(translate['volumes'][0]['source'], '/srv/experiments')

    def test_browser_can_use_a_host_apparmor_profile(self):
        env = self.clean_environment() | {'BROWSER_APPARMOR_PROFILE': 'patool-browser'}
        result = self.compose(env)
        self.assertEqual(result.returncode, 0, result.stderr)
        browser = json.loads(result.stdout)['services']['browser']
        self.assertIn('apparmor=patool-browser', browser['security_opt'])

    def assert_download_mounts(self, config, expected):
        media_mounts = {
            'patool': {'/host/disk'},
            'browser': {'/output', '/config/Downloads'},
            'ffmate': {'/downloads'},
            'kiyo-worker': {'/downloads'},
            'restore-worker': {'/downloads'},
            'kiyo': {'/downloads'},
        }
        for service, targets in media_mounts.items():
            mounts = {mount['target']: mount['source']
                      for mount in config['services'][service]['volumes']}
            for target in targets:
                self.assertEqual(mounts[target], str(expected), (service, target))


if __name__ == '__main__':
    unittest.main()
