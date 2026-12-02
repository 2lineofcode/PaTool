"""Opt-in live smoke test: synthetic video only; removes its own files/tasks."""
import json
import subprocess
import sys
import time
import urllib.request
from pathlib import Path

root = Path(__file__).resolve().parents[2]
base = (sys.argv[1] if len(sys.argv) > 1 else 'http://192.168.10.97:3001').rstrip('/')
compose = ['docker', 'compose', '--env-file', '.env', '-f', 'deploy/compose.yaml']

def inside(*args):
    return subprocess.check_output([*compose, 'exec', '-T', 'ffmate', *args], cwd=root, stderr=subprocess.STDOUT).decode()

def api(path, payload=None, method=None):
    data = None if payload is None else json.dumps(payload).encode()
    request = urllib.request.Request(base + path, data=data, method=method,
                                     headers={'Content-Type': 'application/json'} if data is not None else {})
    with urllib.request.urlopen(request, timeout=15) as response:
        body = response.read()
        return json.loads(body) if body else None

assert api('/health')['status'] == 'ok'
for path in ['/ui/', '/swagger/index.html']:
    with urllib.request.urlopen(base + path, timeout=10) as response:
        assert response.status == 200
assert inside('id', '-u').strip() == '1000'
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
