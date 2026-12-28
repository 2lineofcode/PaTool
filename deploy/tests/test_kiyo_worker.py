import importlib.util
import fcntl
import json
from pathlib import Path
import subprocess
import sys
import tempfile
import time
import unittest
from unittest.mock import patch

ROOT = Path(__file__).resolve().parents[2]
spec = importlib.util.spec_from_file_location('kiyo_worker', ROOT / 'deploy/video-worker/api.py')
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
                jobs = self.worker.list()
                if not self.worker.active and all(job['status'] != 'queued' for job in jobs):
                    return jobs[0]
            time.sleep(.01)
        self.fail('Worker did not finish')

    def wait_for_process(self):
        deadline = time.monotonic() + 3
        while time.monotonic() < deadline:
            with self.worker.lock:
                if self.worker.process is not None:
                    return
            time.sleep(.01)
        self.fail('Worker did not start')

    def test_validated_fixed_argv_output_source_and_persistent_history(self):
        for model in ['kiyo-v4', 'kiyo-ltx-v1.2']:
            self.worker.create({'path': self.source.name, 'model': model})
            job = self.wait()
            self.assertEqual(job['status'], 'done', job)
            task = 'ltx' if model == 'kiyo-ltx-v1.2' else 'kiyo'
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

    def test_photo_queue_resumes_in_order_after_restart_and_gpu_release(self):
        lock = self.base / 'gpu.lock'
        self.worker = api.Worker(self.root, self.state, gpu_lock=lock)
        restore_state = self.base / 'restore'
        restore = api.Worker(self.root, restore_state, engine='restore', gpu_lock=lock)
        self.source.write_bytes(b'wait')
        kiyo_job = self.worker.create({'path': self.source.name})
        self.wait_for_process()
        photos = ['first.png', 'cancel.png', 'last.png']
        with patch.object(restore, 'start_queue'):
            submitted = []
            for name in photos:
                (self.root / name).write_bytes(b'photo fixture')
                submitted.append(restore.create(dict(path=name, model='codeformer', fidelity=0.5)))
        restore = api.Worker(self.root, restore_state, engine='restore', gpu_lock=lock)
        try:
            self.assertEqual([job['status'] for job in restore.list()], ['queued'] * 3)
            restore.cancel(submitted[1]['id'])
            self.assertEqual(restore.list()[1]['status'], 'cancelled')
            self.assertFalse(any(cmd[0] == 'python3' for cmd in self.commands))
        finally:
            self.worker.cancel(kiyo_job['id'])
        self.assertEqual(self.wait()['status'], 'cancelled')
        self.worker = restore
        self.assertEqual(self.wait()['status'], 'done')
        self.assertEqual([Path(cmd[2]).name for cmd in self.commands if cmd[0] == 'python3'],
                         ['first.png', 'last.png'])
        self.assertEqual([job['status'] for job in restore.list()], ['done', 'cancelled', 'done'])

    def test_codeformer_photo_options_and_output(self):
        source = self.root / 'face.WEBP'
        source.write_bytes(b'original photo')
        payload = dict(path=source.name, model='codeformer', fidelity=0.5, outputPolicy='ask')
        with self.assertRaises(ValueError):
            self.worker.create(payload)

        self.worker = api.Worker(self.root, self.base / 'restore', engine='restore')
        with self.assertRaises(ValueError):
            self.worker.create(dict(path=self.source.name, model='keep'))
        for invalid in (dict(fidelity=True), dict(fidelity=1.1), dict(sampleStart=0), dict(path=self.source.name)):
            with self.assertRaises(ValueError):
                self.worker.create({**payload, **invalid})
        self.worker.create(payload)
        job = self.wait()
        self.assertEqual((job['status'], job['output'], job['fidelity']), ('done', 'face-codeformer.png', 0.5))
        self.assertEqual(self.commands[-1][5:], ['--fidelity', '0.5'])
        self.assertEqual(source.read_bytes(), b'original photo')
        with self.assertRaises(api.OutputConflict):
            self.worker.create(payload)
        self.worker.create({**payload, 'outputPolicy': 'new'})
        self.assertEqual(self.wait()['output'], 'face-codeformer-2.png')

    def test_waiting_jobs_reserve_output_names(self):
        lock = self.base / 'gpu.lock'
        self.worker = api.Worker(self.root, self.state, gpu_lock=lock)
        payload = dict(path=self.source.name, model='kiyo-ltx-v1', sampleStart=3, outputPolicy='ask')
        with lock.open('a') as held:
            fcntl.flock(held, fcntl.LOCK_EX)
            first = self.worker.create(payload)
            for policy in ('ask', 'overwrite'):
                with self.assertRaises(api.OutputConflict) as conflict:
                    self.worker.create({**payload, 'sampleStart': 4, 'outputPolicy': policy})
                self.assertEqual(conflict.exception.path, first['target'])
                self.assertFalse(conflict.exception.can_overwrite)
            second = self.worker.create({**payload, 'sampleStart': 4, 'outputPolicy': 'new'})
            self.assertNotEqual(first['target'], second['target'])
        self.assertEqual(self.wait()['status'], 'done')
        self.assertEqual([job['output'] for job in self.worker.list()], [second['target'], first['target']])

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

    def test_kiyo_queue_runs_one_at_a_time_and_keeps_each_jobs_options(self):
        self.source.write_bytes(b'wait')
        first = self.worker.create({'path': self.source.name})
        try:
            self.wait_for_process()
            second = self.root / 'second.mp4'
            third = self.root / 'third.mp4'
            for path in (second, third):
                path.write_bytes(b'video fixture')
            self.worker.create(dict(path=second.name, model='kiyo-ltx-v1', sensitivity='high', skipCheck=True, sampleStart=7))
            self.worker.create(dict(path=third.name, model='kiyo-v4', max1080=False))
            self.assertEqual([job['status'] for job in self.worker.list()], ['queued', 'queued', 'running'])
            self.assertEqual(len(self.commands), 1)
        finally:
            self.worker.cancel(first['id'])
            self.wait()
        self.assertEqual([job['status'] for job in self.worker.list()], ['done', 'done', 'cancelled'])
        self.assertEqual([Path(cmd[2]).name for cmd in self.commands], [self.source.name, second.name, third.name])
        self.assertIn('--skip-check', self.commands[1])
        self.assertEqual(self.commands[1][self.commands[1].index('--start')+1], '7')
        self.assertEqual(self.commands[1][self.commands[1].index('--sensitivity')+1], 'high')
        self.assertNotIn('--max-1080p', self.commands[2])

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
