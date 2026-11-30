#!/usr/bin/env python3
"""Fault-injection qualification using real NGINX and independent Go Admin."""
import json
import os
import pathlib
import signal
import socket
import ssl
import subprocess
import sys
import tempfile
import time
import urllib.error
import urllib.request


def port():
    with socket.socket() as s:
        s.bind(('127.0.0.1', 0))
        return s.getsockname()[1]


def until(fn, timeout=15):
    end = time.monotonic() + timeout
    while time.monotonic() < end:
        try:
            value = fn()
            if value:
                return value
        except (OSError, ValueError, urllib.error.URLError):
            pass
        time.sleep(.05)
    raise AssertionError('condition did not become true')


def get(url, ctx=None):
    try:
        with urllib.request.urlopen(url, context=ctx, timeout=.8) as r:
            return r.status, r.read()
    except urllib.error.HTTPError as e:
        return e.code, e.read()


def children(pid):
    out = subprocess.run(['ps', '-o', 'pid=,args=', '--ppid', str(pid)],
                         capture_output=True, text=True, check=False).stdout
    result = {}
    for line in out.splitlines():
        item = line.strip().split(None, 1)
        if len(item) != 2:
            continue
        p, cmd = item
        if ' admin ' in cmd:
            result['admin'] = int(p)
        elif cmd.startswith('nginx: master process '):
            result['nginx'] = int(p)
        elif cmd.startswith('nginx: worker process'):
            result.setdefault('workers', []).append(int(p))
    return result


def config(root, p, revision, observed=None):
    observed = observed or revision
    return (f'# npmi-revision {revision}\nworker_processes 1; pid {root}/nginx.pid; '
            f'error_log stderr; events {{ worker_connections 64; }} http {{ '
            f'access_log off; server {{ listen 127.0.0.1:{p}; return 200 "known-good"; }} '
            f'server {{ listen unix:{root}/revision.sock; return 200 "{observed}"; }} }}\n').encode()


def main():
    binary = str(pathlib.Path(sys.argv[1]).resolve())
    nginx = sys.argv[2] if len(sys.argv) > 2 else '/usr/sbin/nginx'
    with tempfile.TemporaryDirectory(prefix='npmi-readiness-') as tmp:
        d = pathlib.Path(tmp)
        a, p = port(), port()
        while a == p:
            p = port()
        good = config(d, p, '1'*32)
        wrong = config(d, p, '2'*32, '3'*32)
        invalid = b'# npmi-revision 22222222222222222222222222222222\ninvalid_directive;\n'
        active, journal = d/'active.conf', d/'rollback.conf'
        active.write_bytes(invalid)
        env = os.environ | {'NPMI_DATA_ROOT': tmp, 'NPMI_ADMIN_ADDR': f'127.0.0.1:{a}',
                            'NPMI_NGINX_BIN': nginx, 'NPMI_NGINX_CONFIG': str(active),
                            'NPMI_ADMIN_TRANSPORT': 'https', 'NPMI_TRUSTED_NETWORKS': ''}
        with (d/'runtime.log').open('w+') as log:
            proc = subprocess.Popen([binary], env=env, stdout=log, stderr=log)
            paused = set()
            try:
                cert = d/'admin-bootstrap.pem'
                until(cert.exists)
                ctx = ssl.create_default_context(cafile=str(cert))
                admin = f'https://127.0.0.1:{a}/healthz'
                traffic = f'http://127.0.0.1:{p}/'
                def health():
                    code, body = get(admin, ctx)
                    return code, json.loads(body)
                def ready():
                    code, body = health()
                    return code == 200 and body['configuration'] == 'verified' and body['traffic_health'] == 'unverified'
                def notready():
                    return health()[0] == 503
                until(notready)
                assert active.read_bytes() == invalid and not journal.exists()
                assert 'nginx' not in children(proc.pid)
                admin_pid = until(lambda: children(proc.pid).get('admin'))
                print('PASS invalid ordinary managed configuration blocks startup; Admin still responds', flush=True)
                active.write_bytes(wrong)
                until(lambda: 'nginx' in children(proc.pid))
                wrong_master = children(proc.pid)['nginx']
                until(notready)
                until(lambda: children(proc.pid).get('nginx') != wrong_master)
                assert children(proc.pid)['admin'] == admin_pid
                print('PASS wrong served revision cannot become ready; isolated restart is bounded', flush=True)
                active.write_bytes(good)
                until(ready)
                assert get(traffic) == (200, b'known-good')
                first_master = children(proc.pid)['nginx']
                print('PASS normal managed startup requires verified live configuration', flush=True)
                os.kill(proc.pid, signal.SIGSTOP)
                paused.add(proc.pid)
                until(notready)
                assert get(traffic) == (200, b'known-good')
                time.sleep(4.2)
                assert notready()
                os.kill(proc.pid, signal.SIGCONT)
                paused.remove(proc.pid)
                until(ready)
                assert children(proc.pid)['nginx'] == first_master
                print('PASS frozen supervisor and stale heartbeat are unverified; traffic unaffected', flush=True)
                worker = until(lambda: (children(first_master).get('workers') or [None])[0])
                os.kill(worker, signal.SIGSTOP)
                paused.add(worker)
                until(notready)
                assert children(proc.pid)['admin'] == admin_pid
                os.kill(worker, signal.SIGCONT)
                paused.remove(worker)
                until(ready)
                print('PASS frozen NGINX worker cannot pass revision probe', flush=True)
                # A real pending activation on disk must not be reported as committed.
                journal.write_bytes(good)
                assert notready()
                active.write_bytes(invalid)
                oldworker = until(lambda: (children(first_master).get('workers') or [None])[0])
                os.kill(first_master, signal.SIGKILL)
                until(notready)
                until(lambda: ready() and not journal.exists())
                assert active.read_bytes() == good and get(traffic) == (200, b'known-good')
                until(lambda: not pathlib.Path(f'/proc/{oldworker}').exists())
                assert children(proc.pid)['admin'] == admin_pid
                print('PASS interrupted activation restored; orphaned old worker reaped', flush=True)
                second_master = children(proc.pid)['nginx']
                os.kill(second_master, signal.SIGKILL)
                until(notready)
                until(ready)
                assert children(proc.pid)['nginx'] != second_master
                print('PASS ordinary forced restart revalidates and clears stale socket', flush=True)
                third_master = children(proc.pid)['nginx']
                os.kill(admin_pid, signal.SIGKILL)
                for _ in range(20):
                    assert get(traffic) == (200, b'known-good')
                    assert children(proc.pid)['nginx'] == third_master
                    time.sleep(.05)
                until(ready)
                assert children(proc.pid)['admin'] != admin_pid
                print('PASS Admin crash preserves existing traffic and certificate trust', flush=True)
                proc.send_signal(signal.SIGTERM)
                assert proc.wait(timeout=12) == 0
                print('PASS orderly shutdown after crash recovery', flush=True)
            except BaseException:
                log.flush()
                log.seek(0)
                print(log.read(), file=sys.stderr)
                raise
            finally:
                for pid in paused:
                    try:
                        os.kill(pid, signal.SIGCONT)
                    except ProcessLookupError:
                        pass
                if proc.poll() is None:
                    proc.send_signal(signal.SIGTERM)
                    try:
                        proc.wait(timeout=12)
                    except subprocess.TimeoutExpired:
                        proc.kill()
                        proc.wait()


if __name__ == '__main__':
    main()
