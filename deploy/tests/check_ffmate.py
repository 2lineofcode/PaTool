"""Opt-in live smoke test: synthetic video only; removes its own files/tasks."""
import json
import subprocess
import time
from pathlib import Path

root = Path(__file__).resolve().parents[2]
compose = ['docker', 'compose', '--env-file', '.env', '-f', 'deploy/compose.yaml']

def inside(*args):
    return subprocess.check_output([*compose, 'exec', '-T', 'ffmate', *args], cwd=root, stderr=subprocess.STDOUT).decode()

def request(path, payload=None, method=None):
    args = ['curl', '--fail', '--silent', '--show-error', '--max-time', '15']
    if method:
        args.extend(['--request', method])
    if payload is not None:
        args.extend(['--header', 'Content-Type: application/json', '--data-binary', json.dumps(payload)])
    return inside(*args, 'http://127.0.0.1:3000' + path)

def api(path, payload=None, method=None):
    body = request(path, payload, method)
    return json.loads(body) if body else None

assert api('/health')['status'] == 'ok'
for path in ['/ui/', '/swagger/index.html']:
    assert request(path)
config = json.loads(subprocess.check_output([*compose, 'config', '--format', 'json'], cwd=root))
uid = inside('id', '-u').strip()
gid = inside('id', '-g').strip()
assert uid != '0' and f'{uid}:{gid}' == config['services']['ffmate']['user']
directory = inside('mktemp', '-d', '/downloads/ffmate-smoke-XXXXXXXX').strip()
assert directory.startswith('/downloads/ffmate-smoke-')
tasks = []
try:
    source = directory + '/input.mp4'
    inside('ffmpeg', '-nostdin', '-v', 'error', '-f', 'lavfi', '-i',
           'testsrc2=size=320x180:rate=24:duration=1', '-c:v', 'libx264', source)
    for encoder, codec in [('h264_nvenc', 'h264'), ('hevc_nvenc', 'hevc'), ('av1_nvenc', 'av1')]:
        output = directory + '/' + encoder + '.mp4'
        task = api('/api/v1/tasks', {
            'name': 'Patool synthetic NVENC smoke test', 'inputFile': source,
            'outputFile': output, 'priority': 0,
            'command': f'-nostdin -i ${{INPUT_FILE}} -c:v {encoder} -preset p4 -cq 28 ${{OUTPUT_FILE}}'})
        task_id = task['uuid']
        tasks.append(task_id)
        deadline = time.monotonic() + 45
        while True:
            task = api('/api/v1/tasks/' + task_id)
            if task['status'].startswith('DONE_'):
                break
            assert time.monotonic() < deadline, task
            time.sleep(.5)
        assert task['status'] == 'DONE_SUCCESSFUL', task
        result = json.loads(inside('ffprobe', '-v', 'error', '-show_entries',
                                  'stream=codec_name', '-of', 'json', output))
        assert result['streams'][0]['codec_name'] == codec, result
        inside('ffmpeg', '-nostdin', '-v', 'error', '-i', output, '-f', 'null', '-')
        print(encoder, 'API job + output codec + decode OK', flush=True)
finally:
    for task_id in tasks:
        task = api('/api/v1/tasks/' + task_id)
        if not task['status'].startswith('DONE_'):
            api('/api/v1/tasks/' + task_id + '/cancel', method='PATCH')
        api('/api/v1/tasks/' + task_id, method='DELETE')
    inside('rm', '-rf', directory)
print('Web UI, Swagger, API, non-root user, and NVIDIA encoding checks passed')
