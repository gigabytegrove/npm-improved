#!/usr/bin/env python3
"""Local isolated NGINX and Admin failure-injection test. Linux only."""
import json, os, pathlib, signal, socket, ssl, subprocess, sys, tempfile, time, urllib.request, urllib.error

def port():
    with socket.socket() as s:
        s.bind(('127.0.0.1', 0)); return s.getsockname()[1]

def until(fn, timeout=12):
    end=time.monotonic()+timeout
    while time.monotonic()<end:
        try:
            result=fn()
            if result: return result
        except (OSError, ValueError): pass
        time.sleep(.05)
    raise AssertionError('condition did not become true')

def get(url, ctx=None):
    try:
        with urllib.request.urlopen(url,context=ctx,timeout=.5) as r: return r.status,r.read()
    except urllib.error.HTTPError as e: return e.code,e.read()

def children(pid):
    result={}
    output=subprocess.run(['ps','-o','pid=,args=','--ppid',str(pid)],capture_output=True,text=True).stdout
    for line in output.splitlines():
        child,cmd=line.strip().split(None,1)
        if ' admin ' in cmd: result['admin']=int(child)
        elif 'nginx' in cmd: result['nginx']=int(child)
    return result

def main():
    binary=str(pathlib.Path(sys.argv[1]).resolve()); nginx=sys.argv[2] if len(sys.argv)>2 else '/usr/sbin/nginx'
    with tempfile.TemporaryDirectory(prefix='npmi-test-') as tmp:
        d=pathlib.Path(tmp); a,p=port(),port()
        while a==p: p=port()
        conf=d/'nginx.conf'; conf.write_text(f'worker_processes 1; pid {d}/nginx.pid; error_log stderr; events {{ worker_connections 64; }} http {{ access_log off; server {{ listen 127.0.0.1:{p}; location / {{ return 200 "npmi-fixture"; }} }} }}')
        env=os.environ|{'NPMI_DATA_ROOT':tmp,'NPMI_ADMIN_ADDR':f'127.0.0.1:{a}','NPMI_NGINX_BIN':nginx,'NPMI_NGINX_CONFIG':str(conf),'NPMI_ADMIN_TRANSPORT':'https','NPMI_TRUSTED_NETWORKS':''}
        with (d/'runtime.log').open('w+') as log:
            proc=subprocess.Popen([binary],env=env,stdout=log,stderr=log)
            try:
                pem=d/'admin-bootstrap.pem'; until(pem.exists)
                # Trust the exact generated certificate, not an insecure TLS context.
                ctx=ssl.create_default_context(cafile=str(pem)); admin=f'https://127.0.0.1:{a}/healthz'; traffic=f'http://127.0.0.1:{p}/'
                until(lambda:get(admin,ctx)[0]==200); until(lambda:get(traffic)==(200,b'npmi-fixture')); old=until(lambda: x if len(x:=children(proc.pid))==2 else None)
                os.kill(old['nginx'],signal.SIGKILL)
                until(lambda:get(admin,ctx)[0]==503)
                assert children(proc.pid)['admin']==old['admin']; print('PASS NGINX crash: Admin PID unchanged; HTTPS diagnostic available, degraded state',flush=True)
                until(lambda:get(traffic)==(200,b'npmi-fixture')); until(lambda:children(proc.pid).get('nginx') not in (None,old['nginx'])); new=children(proc.pid)
                os.kill(new['admin'],signal.SIGKILL)
                for _ in range(20):
                    assert get(traffic)==(200,b'npmi-fixture'); assert children(proc.pid)['nginx']==new['nginx']; time.sleep(.05)
                until(lambda:get(admin,ctx)[0]==200); assert children(proc.pid)['admin']!=old['admin']; print('PASS Admin crash: NGINX PID unchanged and 20 HTTP probes succeeded; Admin recovered with same TLS trust',flush=True)
                conf.write_text('invalid_directive;'); os.kill(new['nginx'],signal.SIGKILL)
                until(lambda:get(admin,ctx)[0]==503); time.sleep(2.5); assert get(admin,ctx)[0]==503; print('PASS persistent NGINX startup failure: independent Admin responds',flush=True)
                proc.send_signal(signal.SIGTERM); assert proc.wait(timeout=12)==0; print('PASS orderly supervisor exit',flush=True)
            except BaseException:
                log.flush(); log.seek(0); print(log.read(),file=sys.stderr); raise
            finally:
                if proc.poll() is None:
                    proc.send_signal(signal.SIGTERM)
                    try: proc.wait(timeout=12)
                    except subprocess.TimeoutExpired: proc.kill(); proc.wait()
if __name__=='__main__': main()
