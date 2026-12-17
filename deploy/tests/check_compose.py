"""Validate a fresh deployment without reading the machine's credentials."""
import json
import os
from pathlib import Path
import subprocess

root = Path(__file__).resolve().parents[2]
env = dict(os.environ)
config = json.loads(subprocess.check_output(
    ['docker', 'compose', '--env-file', '.env.example', '-f', 'deploy/compose.yaml', '--profile', '*',
     'config', '--format', 'json'], cwd=root, env=env))
default_services = subprocess.check_output(
    ['docker', 'compose', '--env-file', '.env.example', '-f', 'deploy/compose.yaml',
     'config', '--services'], cwd=root, env=env).decode().splitlines()
assert 'kiyo' not in default_services
assert 'restore-worker' not in default_services
services = config['services']
assert set(services) == {'patool', 'whisper', 'translate', 'subtitles', 'kiyo', 'ffmate', 'kiyo-worker', 'restore-worker', 'browser'}
gpu_services = {'patool', 'whisper', 'translate', 'kiyo', 'ffmate', 'kiyo-worker', 'restore-worker'}
for name in gpu_services:
    assert [device['source'] for device in services[name]['devices']] == ['nvidia.com/gpu=all']
    assert not services[name].get('gpus')
assert not config['networks']['default'].get('external', False)
assert not services['translate'].get('ports')
assert '--n-gpu-layers' not in services['translate']['command']
assert set(services['translate']['networks']) == {'translation'}
assert config['networks']['translation']['internal']
for name, service in services.items():
    for port in service.get('ports', []):
        assert port['host_ip'] == '0.0.0.0', (name, port)
    if 'build' in service:
        build = service['build']
        assert (Path(build['context']) / build.get('dockerfile', 'Dockerfile')).is_file()
    for volume in service.get('volumes', []):
        if volume['type'] == 'bind':
            assert '.t3/scratch' not in volume['source']
assert 'kiyo-worker' in default_services
assert services['kiyo-worker']['user'] == '1000:1000'
assert not services['kiyo-worker'].get('ports')
assert services['kiyo-worker']['environment']['KUKKIRI_LOW_RAM'] == '1'
assert {v['target'] for v in services['kiyo-worker']['volumes']} == {'/data', '/weights', '/downloads', '/gpu-lock'}
restore = services['restore-worker']
assert restore['profiles'] == ['restore'] and not restore.get('ports')
assert 'restore-worker' not in services['patool'].get('depends_on', {})
mounts = [{v['target']: v['source'] for v in services[name]['volumes']} for name in ('kiyo-worker', 'restore-worker', 'kiyo')]
assert mounts[0]['/gpu-lock'] == mounts[1]['/gpu-lock'] == mounts[2]['/gpu-lock']
assert all(mounts[0][target] != mounts[1][target] for target in ('/data', '/weights'))
assert 'ffmate' in default_services
assert not services['ffmate'].get('ports')
assert services['ffmate']['user'] == '1000:1000'
assert services['ffmate']['environment']['MAX_CONCURRENT_TASKS'] == '1'
assert {v['target'] for v in services['ffmate']['volumes']} == {'/app/db', '/downloads', '/job-logs'}
assert 'ffmate-db' in config['volumes']
assert '--labels=patool-compress' in (root / 'deploy/ffmate/Dockerfile').read_text()
assert services['kiyo']['profiles'] == ['tools']
assert services['kiyo']['user'] == '1000:1000'
assert not services['kiyo'].get('ports')
assert {v['target'] for v in services['kiyo']['volumes']} == {'/data', '/weights', '/downloads', '/gpu-lock'}
assert services['subtitles']['depends_on'].keys() == {'whisper', 'translate'}
print('Fresh stack: services, build contexts, GPU, private translation, persistent storage and bind addresses OK')

assert not services['browser'].get('ports')
assert 'browser-config' in config['volumes']
assert not services['browser'].get('privileged', False)

assert services['browser']['dns'] == ['1.1.1.1', '1.0.0.1']




assert {'/host/netdev', '/host/netroute'} <= {v['target'] for v in services['patool']['volumes'] if v.get('read_only')}

assert next(v['source'] for v in services['browser']['volumes'] if v['target']=='/output') == next(v['source'] for v in services['browser']['volumes'] if v['target']=='/config/Downloads')

assert 'apparmor=patool-browser' in services['browser']['security_opt']
assert not services['browser'].get('cap_add')
sandbox = json.loads((root / 'deploy/browser/seccomp.json').read_text())
assert {'unshare', 'clone', 'setns', 'mount', 'umount2', 'pivot_root'} <= set(sandbox['syscalls'][-1]['names'])
