"""Private job API for the Kiyo and Restore worker containers."""
import contextlib
import fcntl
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
PHOTO_EXTENSIONS = {'.jpg', '.jpeg', '.png', '.webp'}
ANSI = re.compile(r'\x1b\[[0-?]*[ -/]*[@-~]')


def source_path(root, value, extensions=VIDEO_EXTENSIONS):
    if not isinstance(value, str) or not value or value.startswith('/'):
        raise ValueError('Path media tidak valid.')
    parts = value.split('/')
    if any(not part or part.startswith('.') or any(ord(c) < 32 for c in part) for part in parts):
        raise ValueError('Path media tidak valid.')
    candidate = root / value
    for index in range(1, len(parts) + 1):
        if root.joinpath(*parts[:index]).is_symlink():
            raise ValueError('Symlink tidak didukung.')
    resolved = candidate.resolve(strict=True)
    resolved.relative_to(root.resolve())
    if not resolved.is_file() or resolved.suffix.lower() not in extensions or not resolved.stat().st_size:
        raise ValueError('Pilih file media yang tidak kosong dan formatnya didukung.')
    return resolved


def settings(payload):
    if not isinstance(payload, dict) or set(payload) - {'path', 'model', 'sensitivity', 'max1080', 'skipCheck', 'outputPolicy', 'sampleStart', 'fidelity'}:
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
    if model not in ('kiyo-v4', 'kiyo-ltx-v1.2', 'kiyo-ltx-v1', 'codeformer') or sensitivity not in ('normal', 'low', 'high') or type(limit) is not bool:
        raise ValueError('Model atau opsi restorasi tidak valid.')
    if model == 'codeformer':
        fidelity = payload.get('fidelity')
        if type(fidelity) not in (int, float) or not 0 <= fidelity <= 1 or 'sampleStart' in payload:
            raise ValueError('Opsi CodeFormer tidak valid.')
    elif 'fidelity' in payload:
        raise ValueError('Fidelity hanya tersedia untuk CodeFormer.')
    return model, sensitivity, limit, skip_check


def output_task(model, sample):
    task = {'kiyo-ltx-v1.2': 'ltx', 'kiyo-ltx-v1': 'ltx', 'kiyo-v4': 'kiyo', 'codeformer': 'codeformer'}[model]
    return 'sample-' + task if sample else task


class OutputConflict(Exception):
    def __init__(self, path, can_overwrite):
        self.path, self.can_overwrite = path, can_overwrite


class Worker:
    def __init__(self, root, state, engine='kiyo', gpu_lock=None):
        self.root, self.state = Path(root), Path(state)
        self.engine, self.gpu_lock = engine, gpu_lock
        self.state.mkdir(parents=True, exist_ok=True, mode=0o700)
        self.lock = threading.RLock()
        self.active = None
        self.process = None
        self.cancel_requested = False
        self.dispatching = False
        file = self.state / 'jobs.json'
        self.jobs = json.loads(file.read_text()) if file.exists() else []
        for job in self.jobs:
            if job['status'] in ('running', 'cancelling'):
                job.update(status='error', error='Worker restart; job terputus. File parsial tetap disimpan.')
        self.save()
        if any(job['status'] == 'queued' for job in self.jobs):
            self.start_queue()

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

    def choose_output(self, source, task, extension, policy, exclude=None):
        root = self.root.resolve()
        occupied = {job.get('target') for job in self.jobs
                    if job['id'] != exclude and job['status'] in ('queued', 'running', 'cancelling')}
        target = source.with_name(f'{source.stem}-{task}{extension}')
        relative = str(target.relative_to(root))
        if policy in ('ask', 'overwrite'):
            exists = os.path.lexists(target)
            can_overwrite = relative not in occupied and (not exists or stat.S_ISREG(target.lstat().st_mode))
            if not can_overwrite or (policy == 'ask' and exists):
                raise OutputConflict(relative, can_overwrite)
            return target
        number = 1
        while relative in occupied or os.path.lexists(target):
            number += 1
            target = source.with_name(f'{source.stem}-{task}-{number}{extension}')
            relative = str(target.relative_to(root))
        return target

    def acquire_gpu(self):
        if self.gpu_lock is None:
            return None
        gpu = Path(self.gpu_lock).open('a')
        try:
            fcntl.flock(gpu, fcntl.LOCK_EX | fcntl.LOCK_NB)
        except OSError:
            gpu.close()
            raise
        return gpu

    def start_queue(self):
        if not self.dispatching:
            self.dispatching = True
            threading.Thread(target=self.dispatch_queue, daemon=True).start()

    def dispatch_queue(self):
        photo = self.engine == 'restore'
        extensions = PHOTO_EXTENSIONS if photo else VIDEO_EXTENSIONS
        prefix = 'restore-' if photo else 'kiyo-'
        filename = 'result.png' if photo else 'result.mp4'
        while True:
            with self.lock:
                # History is stored newest first. Start the oldest job still waiting.
                job = next((job for job in reversed(self.jobs) if job['status'] == 'queued'), None)
                if job is None:
                    self.dispatching = False
                    return
                gpu = None
                try:
                    gpu = self.acquire_gpu()
                except BlockingIOError:
                    pass
                except OSError:
                    job.update(status='error', error='Slot GPU tidak dapat dibuka.')
                else:
                    try:
                        source = source_path(self.root, job['input'], extensions)
                        output = source.parent / (prefix + job['id']) / filename
                        output.parent.mkdir()
                    except (ValueError, OSError):
                        if gpu is not None:
                            gpu.close()
                        job.update(status='error', error='File sumber atau folder hasil tidak tersedia.')
                    else:
                        job['output'] = str(output.relative_to(self.root.resolve()))
                        self.active, self.cancel_requested = job['id'], False

                if job['status'] == 'error':
                    job['finishedAt'] = time.time_ns() // 1_000_000
                    try:
                        self.save()
                    except OSError:
                        traceback.print_exc()
                    continue
            if self.active == job['id']:
                self.run(job, source, output, gpu)
            else:
                time.sleep(1)

    def create(self, payload):
        model, sensitivity, limit, skip_check = settings(payload)
        photo = model == 'codeformer'
        if photo != (self.engine == 'restore'):
            raise ValueError('Model tidak tersedia di worker ini.')
        source = source_path(self.root, payload.get('path'), PHOTO_EXTENSIONS if photo else VIDEO_EXTENSIONS)
        extension = '.png' if photo else '.mp4'
        with self.lock:
            policy = payload.get('outputPolicy', '')
            task = output_task(model, 'sampleStart' in payload)
            target = self.choose_output(source, task, extension, policy)
            job_id = uuid.uuid4().hex
            job = dict(id=job_id, input=payload['path'], model=model, sensitivity=sensitivity,
                       max1080=limit, skipCheck=skip_check, outputPolicy=policy, status='queued', output='',
                       target=str(target.relative_to(self.root.resolve())),
                       createdAt=int(time.time()), error='')
            if 'sampleStart' in payload:
                job['sample'] = dict(start=payload['sampleStart'], duration=60)
            if photo:
                job['fidelity'] = payload['fidelity']
            old_jobs = self.jobs
            self.jobs = [job, *old_jobs]
            try:
                self.save()
            except OSError:
                self.jobs = old_jobs
                raise
            self.start_queue()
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
            elif job['status'] == 'queued':
                job.update(status='cancelled', finishedAt=time.time_ns() // 1_000_000)
                try:
                    self.save()
                except OSError:
                    job.pop('finishedAt')
                    job['status'] = 'queued'
                    raise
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

    def run(self, job, source, output, gpu):
        command = ['kukkiri', 'restore', str(source), '-o', str(output), '--model', job['model'],
                   '--weights', '/weights', '--sensitivity', job['sensitivity']]
        env = {**os.environ, 'PYTHONUNBUFFERED': '1'}
        engine = 'Kukkiri'
        if job['model'] == 'codeformer':
            engine = 'CodeFormer'
            command = ['python3', '/opt/codeformer/patool_codeformer.py', str(source), '-o', str(output),
                       '--fidelity', str(job['fidelity'])]
        if job.get('sample'):
            command.extend(['--start', str(job['sample']['start']), '--duration', str(job['sample']['duration'])])
        if job.get('skipCheck', False) and engine == 'Kukkiri':
            command.append('--skip-check')
        if job['max1080'] and engine != 'CodeFormer':
            command.append('--max-1080p')
        try:
            with (self.state / (job['id'] + '.log')).open('wb') as log:
                with self.lock:
                    (self.state / (job['id'] + '.log')).chmod(0o600)
                    if self.cancel_requested:
                        job['status'] = 'cancelled'
                        return
                    # The subprocess keeps the lease if its worker exits first.
                    self.process = subprocess.Popen(command, stdout=log, stderr=subprocess.STDOUT,
                                                    start_new_session=True, env=env,
                                                    pass_fds=(gpu.fileno(),) if gpu else ())
                    job['status'] = 'running'
                    job['startedAt'] = time.time_ns() // 1_000_000
                    self.save()
                code = self.process.wait()
                with self.lock:
                    if self.cancel_requested:
                        job['status'] = 'cancelled'
                    elif code != 0:
                        job.update(status='error', error=f'{engine} berhenti (exit code {code}). Lihat log.')
                    elif output.is_file() and output.stat().st_size > 0:
                        task = output_task(job['model'], job.get('sample'))
                        policy = job.get('outputPolicy', '')
                        if policy == 'overwrite' or not job.get('target'):
                            target = self.choose_output(source, task, output.suffix, policy, exclude=job['id'])
                        else:
                            target = self.root.resolve() / job['target']
                        while True:
                            try:
                                if policy == 'overwrite':
                                    os.replace(output, target)
                                else:
                                    os.link(output, target)
                                break
                            except FileExistsError:
                                if policy == 'ask':
                                    raise
                                target = self.choose_output(source, task, output.suffix, 'new', exclude=job['id'])
                        job.update(status='done', output=str(target.relative_to(self.root.resolve())))
                        with contextlib.suppress(OSError):
                            output.unlink(missing_ok=True)
                    else:
                        message = {
                            'CodeFormer': 'Tidak ada wajah yang terdeteksi. Lihat log.',
                            'Kukkiri': 'Kukkiri tidak menghasilkan output; file ditolak atau tidak perlu diproses. Lihat log.',
                        }[engine]
                        job.update(status='skipped', error=message)
        except Exception:
            traceback.print_exc()
            with self.lock:
                self.terminate(self.process)
                job.update(status='error', error='Worker gagal menjalankan/menyimpan job. Periksa izin, disk, dan log worker.')
        finally:
            with self.lock:
                if gpu is not None:
                    gpu.close()
                with contextlib.suppress(OSError):
                    if job['model'] == 'codeformer' and job['status'] != 'done':
                        output.unlink(missing_ok=True)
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
            engine = self.server.worker.engine
            release = os.environ.get('RESTORE_VERSION', '') if engine == 'restore' else version('kukkiri')
            self.reply(200, {'status': 'ok', 'version': release, 'queueEnabled': True})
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
        except RuntimeError as error:
            self.reply(409, {'error': str(error)})
        except KeyError:
            self.reply(404, {'error': 'Job tidak ditemukan.'})
        except OSError:
            self.reply(503, {'error': 'Workspace tidak tersedia. Periksa izin/disk.'})


if __name__ == '__main__':
    engine = os.environ.get('VIDEO_WORKER', 'kiyo')
    state = '/data' if engine == 'restore' else '/data/patool-kiyo'
    worker = Worker('/downloads', state, engine, '/gpu-lock/restoration.lock')
    server = ThreadingHTTPServer(('0.0.0.0', 9010), Handler)
    server.worker = worker
    server.serve_forever()
