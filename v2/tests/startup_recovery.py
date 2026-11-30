#!/usr/bin/env python3
"""Exercise supervisor recovery using real Admin HTTPS and NGINX processes."""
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


def until(check, timeout=10):
    end = time.monotonic() + timeout
    while time.monotonic() < end:
        try:
            value = check()
            if value:
                return value
        except (OSError, ValueError, urllib.error.URLError):
            pass
        time.sleep(.05)
    raise AssertionError('condition did not become true')


def get(url, ctx=None):
    try:
        with urllib.request.urlopen(url, context=ctx, timeout=.5) as r:
            return r.status, r.read()
    except urllib.error.HTTPError as e:
        return e.code, e.read()


def main():
    binary = str(pathlib.Path(sys.argv[1]).resolve())
    nginx = sys.argv[2] if len(sys.argv) > 2 else '/usr/sbin/nginx'
    with tempfile.TemporaryDirectory(prefix='npmi-startup-') as tmp:
        d = pathlib.Path(tmp)
        a, p = port(), port()
        while a == p:
            p = port()
        rev = '1' * 32
        good = (f'# npmi-revision {rev}\nworker_processes 1; pid {d}/nginx.pid; '
                f'error_log stderr; events {{ worker_connections 64; }} http {{ '
                f'access_log off; server {{ listen 127.0.0.1:{p}; return 200 "known-good"; }} '
                f'server {{ listen unix:{d}/revision.sock; return 200 "{rev}"; }} }}').encode()
        bad = b'# npmi-revision 22222222222222222222222222222222\ninvalid_directive;\n'
        active, journal = d/'active.conf', d/'rollback.conf'
        active.write_bytes(bad)
        journal.write_bytes(bad)
        env = os.environ | {'NPMI_DATA_ROOT': tmp, 'NPMI_ADMIN_ADDR': f'127.0.0.1:{a}',
                            'NPMI_NGINX_BIN': nginx, 'NPMI_NGINX_CONFIG': str(active),
                            'NPMI_ADMIN_TRANSPORT': 'https', 'NPMI_TRUSTED_NETWORKS': ''}
        with (d/'runtime.log').open('w+') as log:
            proc = subprocess.Popen([binary], env=env, stdout=log, stderr=log)
            try:
                cert = d/'admin-bootstrap.pem'
                until(cert.exists)
                ctx = ssl.create_default_context(cafile=str(cert))
                admin = f'https://127.0.0.1:{a}/healthz'
                traffic = f'http://127.0.0.1:{p}/'
                until(lambda: get(admin, ctx)[0] == 503)
                assert active.read_bytes() == bad and journal.read_bytes() == bad
                try:
                    get(traffic)
                except OSError:
                    pass
                else:
                    raise AssertionError('traffic engine started with invalid journal')
                print('PASS corrupt journal blocks traffic but not independent HTTPS Admin', flush=True)
                # Emulate restored known-good transaction state from authorized recovery.
                replacement = d/'journal.tmp'
                replacement.write_bytes(good)
                replacement.replace(journal)
                until(lambda: get(admin, ctx)[0] == 200 and not journal.exists())
                assert active.read_bytes() == good and get(traffic) == (200, b'known-good')
                print('PASS automatic retry serves previous revision and clears verified journal', flush=True)
                # A new interrupted transaction followed by a real master crash.
                master = int((d/'nginx.pid').read_text())
                journal.write_bytes(good)
                active.write_bytes(bad)
                os.kill(master, signal.SIGKILL)
                until(lambda: get(admin, ctx)[0] == 503)
                until(lambda: get(admin, ctx)[0] == 200 and not journal.exists())
                assert int((d/'nginx.pid').read_text()) != master
                assert active.read_bytes() == good and get(traffic) == (200, b'known-good')
                print('PASS NGINX crash recovers pending activation without Admin TLS loss', flush=True)
                master = int((d/'nginx.pid').read_text())
                os.kill(master, signal.SIGKILL)
                until(lambda: get(admin, ctx)[0] == 503)
                until(lambda: get(admin, ctx)[0] == 200 and get(traffic) == (200, b'known-good'))
                assert int((d/'nginx.pid').read_text()) != master
                print('PASS ordinary managed restart removes only stale revision socket', flush=True)
                proc.send_signal(signal.SIGTERM)
                assert proc.wait(timeout=12) == 0
            except BaseException:
                log.flush()
                log.seek(0)
                print(log.read(), file=sys.stderr)
                raise
            finally:
                if proc.poll() is None:
                    proc.send_signal(signal.SIGTERM)
                    try:
                        proc.wait(timeout=12)
                    except subprocess.TimeoutExpired:
                        proc.kill()
                        proc.wait()


if __name__ == '__main__':
    main()
