import importlib.util
import json
from pathlib import Path
import subprocess
import sys
import tempfile
import time
import unittest
from unittest.mock import patch

ROOT = Path(__file__).resolve().parents[2]
spec = importlib.util.spec_from_file_location('kiyo_worker', ROOT / 'deploy/kiyo/api.py')
api = importlib.util.module_from_spec(spec)
spec.loader.exec_module(api)


class KiyoWorkerTests(unittest.TestCase):
    def setUp(self):
        self.temp = tempfile.TemporaryDirectory()
        self.addCleanup(self.temp.cleanup)
        self.base = Path(self.temp.name)
        self.root, self.state = self.base / 'downloads', self.base / 'state'
        self.root.mkdir()
        self.source = self.root / "日本 ' $(example).mp4"
        self.source.write_bytes(b'original source')
        self.stub = self.base / 'cli.py'
        self.stub.write_text('''import sys,time
from pathlib import Path
source=Path(sys.argv[2]).read_bytes()
print('processing fixture',flush=True)
if source==b'wait':time.sleep(30)
if source==b'fail':sys.exit(2)
if source!=b'skip':Path(sys.argv[sys.argv.index('-o')+1]).write_bytes(b'result fixture')
''')
        self.commands = []
        real_popen = subprocess.Popen
        def launch(command, **kwargs):
            self.commands.append(command)
            self.assertFalse(kwargs.get('shell', False))
            return real_popen([sys.executable, str(self.stub), *command[1:]], **kwargs)
        self.launcher = patch.object(api.subprocess, 'Popen', side_effect=launch)
        self.launcher.start()
        self.addCleanup(self.launcher.stop)
        self.worker = api.Worker(self.root, self.state)

    def wait(self):
        deadline = time.monotonic() + 5
        while time.monotonic() < deadline:
            with self.worker.lock:
                if not self.worker.active:
                    return self.worker.list()[0]
            time.sleep(.01)
        self.fail('Worker did not finish')

    def test_validated_fixed_argv_output_source_and_persistent_history(self):
        for model in ['kiyo-v4', 'kiyo-ltx-v1']:
            self.worker.create({'path': self.source.name, 'model': model})
            job = self.wait()
            self.assertEqual(job['status'], 'done', job)
            task = 'ltx' if model == 'kiyo-ltx-v1' else 'kiyo'
            self.assertEqual(job['output'], f'{self.source.stem}-{task}.mp4')
            self.assertEqual(self.source.read_bytes(), b'original source')
            self.assertEqual((self.root / job['output']).read_bytes(), b'result fixture')
            self.assertIn('processing fixture', job['log'])
            command = self.commands[-1]
            self.assertEqual(command[:3], ['kukkiri', 'restore', str(self.source)])
            self.assertEqual(command[command.index('--model') + 1], model)
            self.assertIn('--max-1080p', command)
            self.assertNotIn('--full-frame', command)
        restored = api.Worker(self.root, self.state)
        self.assertEqual(len(restored.list()), 2)
        self.assertEqual(restored.list()[0]['status'], 'done')
        self.assertEqual((self.state / 'jobs.json').stat().st_mode & 0o777, 0o600)

    def test_output_collision_keeps_existing_file(self):
        existing = self.source.with_name(self.source.stem + '-ltx.mp4')
        existing.write_bytes(b'previous result')
        self.worker.create({'path': self.source.name, 'model': 'kiyo-ltx-v1'})
        job = self.wait()
        self.assertEqual(job['status'], 'done', job)
        self.assertEqual(job['output'], self.source.stem + '-ltx-2.mp4')
        self.assertEqual(existing.read_bytes(), b'previous result')
        self.assertEqual(self.source.read_bytes(), b'original source')

    def test_conflict_choice_overwrite_and_failure(self):
        existing = self.source.with_name(self.source.stem + '-ltx.mp4')
        existing.write_bytes(b'old result')
        payload = {'path': self.source.name, 'model': 'kiyo-ltx-v1', 'outputPolicy': 'ask'}
        with self.assertRaises(api.OutputConflict) as raised:
            self.worker.create(payload)
        self.assertTrue(raised.exception.can_overwrite)
        self.assertEqual(self.commands, [])
        payload['outputPolicy'] = 'overwrite'
        self.source.write_bytes(b'fail')
        self.worker.create(payload)
        self.assertEqual(self.wait()['status'], 'error')
        self.assertEqual(existing.read_bytes(), b'old result')
        self.source.write_bytes(b'original source')
        self.worker.create(payload)
        job = self.wait()
        self.assertEqual(job['status'], 'done', job)
        self.assertEqual(job['output'], existing.name)
        self.assertEqual(existing.read_bytes(), b'result fixture')
        payload['outputPolicy'] = 'new'
        self.worker.create(payload)
        self.assertEqual(self.wait()['output'], self.source.stem + '-ltx-2.mp4')

    def test_sample_range_names_collision_and_full_job(self):
        for model, task, start in [('kiyo-v4', 'kiyo', 0), ('kiyo-ltx-v1', 'ltx', 23.5)]:
            full = self.source.with_name(f'{self.source.stem}-{task}.mp4')
            full.write_bytes(b'previous full result')
            payload = dict(path=self.source.name, model=model, sampleStart=start, outputPolicy='ask')
            self.worker.create(payload)
            job = self.wait()
            self.assertEqual(job['status'], 'done', job)
            self.assertEqual(job['sample'], dict(start=start, duration=60))
            self.assertEqual(job['output'], f'{self.source.stem}-sample-{task}.mp4')
            command = self.commands[-1]
            self.assertEqual(command[command.index('--start') + 1], str(start))
            self.assertEqual(command[command.index('--duration') + 1], '60')
            self.assertEqual(command[2], str(self.source))
            with self.assertRaises(api.OutputConflict) as raised:
                self.worker.create(payload)
            self.assertTrue(raised.exception.can_overwrite)
            self.assertEqual(raised.exception.path, job['output'])
            self.worker.create({**payload, 'outputPolicy': 'new'})
            self.assertEqual(self.wait()['output'], f'{self.source.stem}-sample-{task}-2.mp4')
            self.worker.create({**payload, 'outputPolicy': 'overwrite'})
            self.assertEqual(self.wait()['output'], job['output'])
            self.assertEqual(full.read_bytes(), b'previous full result')
            self.worker.create(dict(path=self.source.name, model=model))
            full_job = self.wait()
            self.assertNotIn('sample', full_job)
            self.assertNotIn('--start', self.commands[-1])
            self.assertNotIn('--duration', self.commands[-1])
            self.assertEqual(self.source.read_bytes(), b'original source')

    def test_invalid_sample_start(self):
        for start in [-1, True, None, '1', float('inf'), float('nan')]:
            with self.assertRaises(ValueError):
                self.worker.create(dict(path=self.source.name, sampleStart=start))
        self.assertEqual(self.commands, [])

    def test_rejects_paths_symlinks_and_arbitrary_arguments(self):
        outside = self.base / 'outside.mp4'
        outside.write_bytes(b'private')
        (self.root / 'link.mp4').symlink_to(outside)
        (self.root / 'empty.mp4').touch()
        for payload in [{'path': '../outside.mp4'}, {'path': str(outside)}, {'path': 'link.mp4'},
                        {'path': 'empty.mp4'}, {'path': self.source.name, 'model': '--anything'},
                        {'path': self.source.name, 'command': 'anything'},
                        {'path': self.source.name, 'max1080': 'false'},
                        {'path': self.source.name, 'skipCheck': 'true'},
                        {'path': self.source.name, 'sensitivity': 'arbitrary'}]:
            with self.assertRaises((ValueError, FileNotFoundError)):
                self.worker.create(payload)
        self.assertEqual(self.commands, [])

    def test_skip_check_requires_explicit_opt_in(self):
        self.worker.create({'path': self.source.name})
        self.wait()
        self.assertNotIn('--skip-check', self.commands[-1])
        self.worker.create({'path': self.source.name, 'skipCheck': True})
        job = self.wait()
        self.assertTrue(job['skipCheck'])
        self.assertIn('--skip-check', self.commands[-1])

    def test_single_job_and_cancel_process_group(self):
        self.source.write_bytes(b'wait')
        job = self.worker.create({'path': self.source.name})
        try:
            deadline = time.monotonic() + 3
            while self.worker.process is None and time.monotonic() < deadline:
                time.sleep(.01)
            with self.assertRaises(RuntimeError):
                self.worker.create({'path': self.source.name})
            self.worker.cancel(job['id'])
            self.assertEqual(self.wait()['status'], 'cancelled')
        finally:
            self.worker.cancel(job['id'])
            self.wait()

    def test_failure_skip_and_restart_recovery(self):
        for source, status in [(b'fail', 'error'), (b'skip', 'skipped')]:
            self.source.write_bytes(source)
            self.worker.create({'path': self.source.name, 'max1080': False})
            job = self.wait()
            self.assertEqual(job['status'], status)
            self.assertFalse((self.root / job['output']).exists())
            self.assertFalse((self.root / job['output']).parent.exists())
            self.assertNotIn('--max-1080p', self.commands[-1])
        self.worker.jobs[0]['status'] = 'running'
        self.worker.save()
        recovered = api.Worker(self.root, self.state)
        self.assertEqual(recovered.list()[0]['status'], 'error')
        self.assertIn('restart', recovered.list()[0]['error'])

    def test_late_cancel_preserves_terminal_status(self):
        submitted = self.worker.create({'path': self.source.name})
        completed = self.wait()
        self.assertEqual(completed['status'], 'done')
        self.assertTrue((self.root / completed['output']).is_file())
        with self.worker.lock:
            # The worker sets the terminal status before clearing the active ID.
            self.worker.active = submitted['id']
            for status in ('done', 'error', 'skipped', 'cancelled'):
                with self.subTest(status=status):
                    self.worker.jobs[0]['status'] = status
                    self.worker.cancel(submitted['id'])
                    self.assertEqual(self.worker.jobs[0]['status'], status)
                    self.assertFalse(self.worker.cancel_requested)


if __name__ == '__main__':
    unittest.main()
