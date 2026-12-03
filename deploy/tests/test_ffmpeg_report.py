import hashlib
import os
from pathlib import Path
import subprocess
import tempfile
import unittest


class ReportNamesTests(unittest.TestCase):
    def test_overwrite_keeps_old_file_until_success(self):
        for container in ('mp4', 'mkv'):
            with self.subTest(container=container):
                with tempfile.TemporaryDirectory() as directory:
                    root = Path(directory)
                    source = root / 'source.mp4'
                    source.write_bytes(b'source')
                    output = root / f'source-compress-gpu-h265.{container}'
                    output.write_bytes(b'old result')
                    ffmpeg = root / 'ffmpeg'
                    ffmpeg.write_text(f'#!/usr/bin/env python3\nimport os,sys\nfrom pathlib import Path\nPath(next(arg for arg in sys.argv[1:] if arg.endswith("/result.{container}"))).write_bytes(b"new result")\nsys.exit(int(os.environ.get("FAIL", "0")))\n')
                    ffmpeg.chmod(0o700)
                    script = (Path(__file__).resolve().parents[1] / 'ffmate/ffmpeg-report.sh').read_text()
                    script = script.replace('/downloads/', directory + '/').replace('/usr/bin/ffmpeg', str(ffmpeg))
                    arguments = ['bash', '-c', script, '--', '--patool-overwrite', '-n', '-i', str(source), str(output), '-progress', 'pipe:1', '-stats_period', '0.5']
                    env = {**os.environ, 'FAIL': '1'}
                    self.assertNotEqual(subprocess.run(arguments, env=env).returncode, 0)
                    self.assertEqual(output.read_bytes(), b'old result')
                    env['FAIL'] = '0'
                    subprocess.run(arguments, env=env, check=True)
                    self.assertEqual(output.read_bytes(), b'new result')
                    self.assertEqual(source.read_bytes(), b'source')
                    self.assertEqual(list(root.glob('.patool-compress.*')), [])

    def report(self, output):
        script = (Path(__file__).resolve().parents[1] / 'ffmate/ffmpeg-report.sh').read_text()
        script = script.replace('exec /usr/bin/ffmpeg "$@"', 'printf "%s" "${FFREPORT-}"')
        return subprocess.check_output(['bash', '-c', script, '--', '-i', '/downloads/source.mp4', output],
                                       env={'PATH': os.environ['PATH']}, text=True)

    def test_readable_paths_have_safe_unique_reports(self):
        for output in ['/downloads/日本 %: movie-sample-gpu-h265-2.mp4',
                       '/downloads/other/日本 %: movie-sample-gpu-h265-2.mp4',
                       '/downloads/PPPD-868-compress-cpu-h265.mp4',
                       '/downloads/movie-compress-gpu-av1.mkv']:
            digest = hashlib.sha256(output.encode()).hexdigest()
            self.assertEqual(self.report(output), f'file=/job-logs/{digest}.log:level=32')

    def test_legacy_and_non_output(self):
        name = 'sample-av1-ABCDEFGHIJKLMNOPQRSTUVWXYZ.mp4'
        self.assertEqual(self.report('/downloads/' + name), f'file=/job-logs/{name}.log:level=32')
        self.assertEqual(self.report('/downloads/source.mp4'), '')
