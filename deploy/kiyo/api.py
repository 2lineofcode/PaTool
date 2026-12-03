"""Private HTTP worker for the existing Kukkiri CLI; no shell or Docker socket."""
import contextlib
import json
import math
import os
from pathlib import Path
import re
import shutil
import signal
import stat
import subprocess
import threading
import time
import uuid
import traceback
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
from importlib.metadata import version

VIDEO_EXTENSIONS = {'.mp4', '.mkv', '.mov', '.webm', '.m4v', '.avi', '.ts', '.mpg', '.mpeg', '.ogv'}
ANSI = re.compile(r'\x1b\[[0-?]*[ -/]*[@-~]')


def source_path(root, value):
    if not isinstance(value, str) or not value or value.startswith('/'):
        raise ValueError('Path video tidak valid.')
    parts = value.split('/')
    if any(not part or part.startswith('.') or any(ord(c) < 32 for c in part) for part in parts):
        raise ValueError('Path video tidak valid.')
    candidate = root / value
    for index in range(1, len(parts) + 1):
        if root.joinpath(*parts[:index]).is_symlink():
            raise ValueError('Symlink tidak didukung.')
    resolved = candidate.resolve(strict=True)
    resolved.relative_to(root.resolve())
    if not resolved.is_file() or resolved.suffix.lower() not in VIDEO_EXTENSIONS or not resolved.stat().st_size:
        raise ValueError('Pilih file video yang tidak kosong.')
    return resolved


def settings(payload):
    if not isinstance(payload, dict) or set(payload) - {'path', 'model', 'sensitivity', 'max1080', 'skipCheck', 'outputPolicy', 'sampleStart'}:
        raise ValueError('Permintaan tidak valid.')
    if payload.get('outputPolicy', '') not in ('', 'ask', 'new', 'overwrite'):
        raise ValueError('Pilihan file hasil tidak valid.')
    if 'sampleStart' in payload:
        start = payload['sampleStart']
        if type(start) not in (int, float) or not math.isfinite(start) or start < 0:
            raise ValueError('Detik mulai sample tidak valid.')
    model = payload.get('model', 'kiyo-v4')
    sensitivity = payload.get('sensitivity', 'normal')
    limit = payload.get('max1080', True)
    skip_check = payload.get('skipCheck', False)
    if type(skip_check) is not bool:
        raise ValueError('Opsi pemeriksaan awal tidak valid.')
    if model not in ('kiyo-v4', 'kiyo-ltx-v1') or sensitivity not in ('normal', 'low', 'high') or type(limit) is not bool:
        raise ValueError('Model atau opsi Kiyo tidak valid.')
    return model, sensitivity, limit, skip_check


class OutputConflict(Exception):
    def __init__(self, path, can_overwrite):
        self.path, self.can_overwrite = path, can_overwrite


class Worker:
    def __init__(self, root, state):
        self.root, self.state = Path(root), Path(state)
        self.state.mkdir(parents=True, exist_ok=True, mode=0o700)
        self.lock = threading.RLock()
        self.active = None
        self.process = None
        self.cancel_requested = False
        file = self.state / 'jobs.json'
        self.jobs = json.loads(file.read_text()) if file.exists() else []
        for job in self.jobs:
            if job['status'] in ('queued', 'running', 'cancelling'):
                job.update(status='error', error='Worker restart; job terputus. File parsial tetap disimpan.')
        self.save()

    def save(self):
        temporary = self.state / 'jobs.json.tmp'
        with temporary.open('w') as file:
            json.dump(self.jobs, file, ensure_ascii=False)
            file.flush()
            os.fsync(file.fileno())
        temporary.chmod(0o600)
        temporary.replace(self.state / 'jobs.json')

    def log(self, job_id):
        try:
            with (self.state / (job_id + '.log')).open('rb') as file:
                file.seek(0, os.SEEK_END)
                file.seek(max(0, file.tell() - 16384))
                return ANSI.sub('', file.read().decode('utf-8', errors='replace')).replace('\r', '\n')
        except FileNotFoundError:
            return ''

    def list(self):
        with self.lock:
            return [{**job, 'log': self.log(job['id'])} for job in self.jobs]

    def create(self, payload):
        model, sensitivity, limit, skip_check = settings(payload)
        source = source_path(self.root, payload.get('path'))
        with self.lock:
            if self.active:
                raise RuntimeError('Masih ada job Kiyo yang berjalan.')
            policy = payload.get('outputPolicy', '')
            task = 'ltx' if model == 'kiyo-ltx-v1' else 'kiyo'
            if 'sampleStart' in payload:
                task = 'sample-' + task
            target = source.with_name(f'{source.stem}-{task}.mp4')
            if policy in ('ask', 'overwrite') and os.path.lexists(target):
                can_overwrite = stat.S_ISREG(target.lstat().st_mode)
                if policy == 'ask' or not can_overwrite:
                    raise OutputConflict(str(target.relative_to(self.root.resolve())), can_overwrite)
            job_id = uuid.uuid4().hex
            directory = source.parent / ('kiyo-' + job_id)
            directory.mkdir()  # A dedicated directory prevents overwriting any existing media.
            output = directory / 'result.mp4'
            job = dict(id=job_id, input=payload['path'], model=model, sensitivity=sensitivity,
                       max1080=limit, skipCheck=skip_check, outputPolicy=policy, status='queued', output=str(output.relative_to(self.root.resolve())),
                       createdAt=int(time.time()), error='')
            if 'sampleStart' in payload:
                job['sample'] = dict(start=payload['sampleStart'], duration=60)
            old_jobs = self.jobs
            self.jobs = [job, *old_jobs]
            try:
                self.save()
            except OSError:
                self.jobs = old_jobs
                directory.rmdir()
                raise
            self.active, self.cancel_requested = job_id, False
            threading.Thread(target=self.run, args=(job, source, output), daemon=True).start()
            return dict(job)

    @staticmethod
    def terminate(process):
        if process and process.poll() is None:
            try:
                os.killpg(process.pid, signal.SIGTERM)
            except ProcessLookupError:
                return
            def force():
                if process.poll() is None:
                    try:
                        os.killpg(process.pid, signal.SIGKILL)
                    except ProcessLookupError:
                        pass
            timer = threading.Timer(10, force)
            timer.daemon = True
            timer.start()

    def cancel(self, job_id):
        with self.lock:
            job = next((job for job in self.jobs if job['id'] == job_id), None)
            if job is None:
                raise KeyError('Job tidak ditemukan.')
            if self.active == job_id and job['status'] in ('queued', 'running', 'cancelling'):
                self.cancel_requested = True
                job['status'] = 'cancelling'
                self.save()
                self.terminate(self.process)
            return {'ok': True}

    def archive_log(self, job_id):
        with self.lock:
            job = next((job for job in self.jobs if job['id'] == job_id), None)
            if job is None:
                raise KeyError(job_id)
            if self.active == job_id or job['status'] not in ('done', 'error', 'cancelled', 'skipped'):
                raise RuntimeError('Job masih aktif.')
            log = self.state / (job_id + '.log')
            try:
                return log.open('rb')
            except FileNotFoundError:
                return None

    def remove(self, job_id):
        with self.lock:
            if any(job['id'] == job_id for job in self.jobs):
                with self.archive_log(job_id) or contextlib.nullcontext():
                    pass
                old_jobs = self.jobs
                self.jobs = [job for job in self.jobs if job['id'] != job_id]
                try:
                    self.save()
                except OSError:
                    self.jobs = old_jobs
                    raise
            (self.state / (job_id + '.log')).unlink(missing_ok=True)

    def run(self, job, source, output):
        command = ['kukkiri', 'restore', str(source), '-o', str(output), '--model', job['model'],
                   '--weights', '/weights', '--sensitivity', job['sensitivity']]
        if job.get('sample'):
            command.extend(['--start', str(job['sample']['start']), '--duration', str(job['sample']['duration'])])
        if job.get('skipCheck', False):
            command.append('--skip-check')
        if job['max1080']:
            command.append('--max-1080p')
        try:
            with (self.state / (job['id'] + '.log')).open('wb') as log:
                with self.lock:
                    (self.state / (job['id'] + '.log')).chmod(0o600)
                    if self.cancel_requested:
                        job['status'] = 'cancelled'
                        return
                    self.process = subprocess.Popen(command, stdout=log, stderr=subprocess.STDOUT,
                                                    start_new_session=True, env={**os.environ, 'PYTHONUNBUFFERED': '1'})
                    job['status'] = 'running'
                    job['startedAt'] = time.time_ns() // 1_000_000
                    self.save()
                code = self.process.wait()
                with self.lock:
                    if self.cancel_requested:
                        job['status'] = 'cancelled'
                    elif code != 0:
                        job.update(status='error', error=f'Kukkiri berhenti (exit code {code}). Lihat log.')
                    elif output.is_file() and output.stat().st_size > 0:
                        task = 'ltx' if job['model'] == 'kiyo-ltx-v1' else 'kiyo'
                        if job.get('sample'):
                            task = 'sample-' + task
                        number = 1
                        while True:
                            suffix = '' if number == 1 else f'-{number}'
                            target = source.with_name(f'{source.stem}-{task}{suffix}.mp4')
                            try:
                                if job.get('outputPolicy') == 'overwrite':
                                    os.replace(output, target)
                                else:
                                    os.link(output, target)
                                break
                            except FileExistsError:
                                if job.get('outputPolicy') == 'ask':
                                    raise
                                number += 1
                        job.update(status='done', output=str(target.relative_to(self.root.resolve())))
                        with contextlib.suppress(OSError):
                            output.unlink(missing_ok=True)
                    else:
                        job.update(status='skipped', error='Kukkiri tidak menghasilkan output; file ditolak atau tidak perlu diproses. Lihat log.')
        except Exception:
            traceback.print_exc()
            with self.lock:
                self.terminate(self.process)
                job.update(status='error', error='Worker gagal menjalankan/menyimpan job. Periksa izin, disk, dan log worker.')
        finally:
            with self.lock:
                with contextlib.suppress(OSError):
                    output.parent.rmdir()
                job['finishedAt'] = time.time_ns() // 1_000_000
                self.active, self.process = None, None
                try:
                    self.save()
                except OSError:
                    job.update(status='error', error='Gagal menyimpan history. Periksa disk dan izin workspace.')


class Handler(BaseHTTPRequestHandler):
    def log_message(self, *_args):
        pass

    def reply(self, code, value):
        data = json.dumps(value, ensure_ascii=False).encode()
        self.send_response(code)
        self.send_header('Content-Type', 'application/json')
        self.send_header('Cache-Control', 'no-store')
        self.send_header('Content-Length', str(len(data)))
        self.end_headers()
        self.wfile.write(data)

    def do_GET(self):
        if self.path == '/health':
            self.reply(200, {'status': 'ok', 'version': version('kukkiri')})
        elif self.path == '/jobs':
            self.reply(200, self.server.worker.list())
        elif re.fullmatch(r'/jobs/[a-f0-9]{32}/log', self.path):
            try:
                with self.server.worker.archive_log(self.path.split('/')[2]) or contextlib.nullcontext() as log:
                    self.send_response(200)
                    self.send_header('Content-Length', str(os.fstat(log.fileno()).st_size if log else 0))
                    self.end_headers()
                    if log:
                        shutil.copyfileobj(log, self.wfile)
            except KeyError:
                self.reply(404, {'error': 'Job tidak ditemukan.'})
            except RuntimeError:
                self.reply(409, {'error': 'Job masih aktif.'})
        else:
            self.reply(404, {'error': 'Not found'})

    def do_DELETE(self):
        if not re.fullmatch(r'/jobs/[a-f0-9]{32}', self.path):
            self.reply(404, {'error': 'Not found'})
            return
        try:
            self.server.worker.remove(self.path.split('/')[2])
            self.reply(200, {'ok': True})
        except RuntimeError:
            self.reply(409, {'error': 'Job masih aktif.'})
        except OSError:
            self.reply(503, {'error': 'Riwayat worker tidak bisa dihapus.'})

    def do_POST(self):
        try:
            if self.path == '/jobs':
                length = int(self.headers.get('Content-Length', '0'))
                if not 0 < length <= 8192:
                    raise ValueError('Ukuran request tidak valid.')
                self.reply(202, self.server.worker.create(json.loads(self.rfile.read(length))))
            elif re.fullmatch(r'/jobs/[a-f0-9]{32}/cancel', self.path):
                self.reply(200, self.server.worker.cancel(self.path.split('/')[2]))
            else:
                self.reply(404, {'error': 'Not found'})
        except OutputConflict as error:
            self.reply(409, {'code': 'output_exists', 'path': error.path, 'canOverwrite': error.can_overwrite})
        except (ValueError, FileNotFoundError):
            self.reply(400, {'error': 'File, model, atau opsi tidak valid.'})
        except RuntimeError:
            self.reply(409, {'error': 'Masih ada job Kiyo yang berjalan.'})
        except KeyError:
            self.reply(404, {'error': 'Job tidak ditemukan.'})
        except OSError:
            self.reply(503, {'error': 'Workspace tidak tersedia. Periksa izin/disk.'})


if __name__ == '__main__':
    worker = Worker('/downloads', '/data/patool-kiyo')
    server = ThreadingHTTPServer(('0.0.0.0', 9010), Handler)
    server.worker = worker
    server.serve_forever()
