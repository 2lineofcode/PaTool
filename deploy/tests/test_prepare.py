import contextlib
import io
from pathlib import Path
import runpy
import subprocess
import sys
from types import SimpleNamespace as NS
import unittest
from unittest.mock import Mock, patch

ROOT = Path(__file__).resolve().parents[2]

class PrepareTests(unittest.TestCase):
    def run_script(self, name, modules):
        with patch.dict(sys.modules, modules), contextlib.redirect_stdout(io.StringIO()):
            runpy.run_path(str(ROOT / 'deploy/models' / name))

    def test_whisper_uses_service_model_cache_without_inference(self):
        download = Mock(return_value='/cache/medium')
        self.run_script('whisper.py', {
            'app.config': NS(CONFIG=NS(MODEL_NAME='medium', MODEL_PATH='/cache/whisper')),
            'faster_whisper.utils': NS(download_model=download),
        })
        download.assert_called_once_with('medium', cache_dir='/cache/whisper')

    def translate_modules(self, installed, install):
        download = Mock()
        package = NS(get_installed_packages=lambda: [NS(from_code=a, to_code=b) for a,b in installed])
        modules = {'argostranslate': NS(package=package),
                   'libretranslate.init': NS(check_and_install_models=install),
                   'minisbd': NS(download_models=download)}
        return modules, download

    def test_translate_populates_empty_cache(self):
        installed = []
        install = Mock(side_effect=lambda **kwargs: installed.extend([('en','id'),('id','en')]))
        modules, download = self.translate_modules(installed, install)
        self.run_script('translate.py', modules)
        install.assert_called_once_with(load_only_lang_codes=['en','id'], update=True)
        self.assertEqual(download.call_args.args[0], ['en','id'])

    def test_translate_reuses_existing_cache(self):
        install = Mock()
        modules, _ = self.translate_modules([('en','id'),('id','en')], install)
        self.run_script('translate.py', modules)
        install.assert_called_once_with(load_only_lang_codes=['en','id'], update=False)

    def test_incomplete_or_failed_download_is_not_reported_ready(self):
        modules, download = self.translate_modules([], Mock())
        with self.assertRaises(RuntimeError):
            self.run_script('translate.py', modules)
        download.side_effect = OSError('offline')
        with self.assertRaises(OSError):
            self.run_script('translate.py', modules)

    def test_make_plan_includes_all_models_and_never_starts_services(self):
        plan = subprocess.check_output(['make','-n','prepare','ENV_FILE=.env.example'], cwd=ROOT).decode()
        for stage in ['--profile tools pull --ignore-buildable', 'build --pull',
                      'deploy/models/whisper.py', 'deploy/models/translate.py',
                      'download-weights --model kiyo-v4', 'download-weights --model kiyo-ltx-v1']:
            self.assertIn(stage, plan)
        self.assertNotIn(' up ', plan)
        self.assertNotRegex(plan, r'\sdown(?:\s|$)')
        self.assertNotIn('restart', plan)
        self.assertIn('--env-file ".env.example"', plan)

if __name__ == '__main__':
    unittest.main()
