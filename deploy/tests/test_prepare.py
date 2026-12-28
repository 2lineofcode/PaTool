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

    def test_make_plan_includes_all_models_and_never_starts_services(self):
        plan = subprocess.check_output(['make','-n','prepare','ENV_FILE=.env.example'], cwd=ROOT).decode()
        for stage in ['--profile tools pull --ignore-buildable', 'build --pull',
                      'deploy/models/whisper.py', 'sh deploy/models/translate.sh',
                      'download-weights --model kiyo-v4', 'download-weights --model kiyo-ltx-v1', 'download-weights --model kiyo-ltx-v1.2']:
            self.assertIn(stage, plan)
        self.assertNotIn(' up ', plan)
        self.assertNotRegex(plan, r'\sdown(?:\s|$)')
        self.assertNotIn('restart', plan)
        self.assertIn('--env-file ".env.example"', plan)

    def test_make_down_includes_optional_services(self):
        plan = subprocess.check_output(['make', '-n', 'down', 'ENV_FILE=.env.example'], cwd=ROOT).decode()
        self.assertIn("--profile '*' down", plan)

if __name__ == '__main__':
    unittest.main()
