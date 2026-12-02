#!/usr/bin/env python3
"""Packet/forwarding checks in the fresh offline release VM only."""
import hashlib,http.client,json,os,socket,subprocess,tarfile,threading,time,traceback
from pathlib import Path
I=Path('/opt/omabit-release-input');O=Path('/opt/omabit-release-results')
assert os.geteuid()==0 and Path('/sys/class/dmi/id/sys_vendor').read_text().strip()=='QEMU'
assert 'omabit.disposable-guest=release-upgrade-v1' in Path('/proc/cmdline').read_text().split()
assert not O.exists();O.mkdir(mode=0o700)
report={'passed':False,'scope':'offline probes; no real ships, WAN, router or production state','drivers':{}}
def run(args,owner=False,ok=True,timeout=60):
 args=list(map(str,args))
 if owner:args=['runuser','-u','review','--','env','HOME=/home/review','XDG_RUNTIME_DIR=/run/user/1000','DBUS_SESSION_BUS_ADDRESS=unix:path=/run/user/1000/bus','PATH=/usr/bin:/bin',*args]
 r=subprocess.run(args,capture_output=True,text=True,timeout=timeout)
 with (O/'commands.jsonl').open('a') as f:f.write(json.dumps({'args':args,'exit':r.returncode,'out':r.stdout[-10000:],'err':r.stderr[-5000:]})+'\n')
 if ok and r.returncode:raise RuntimeError(str(args)+': '+r.stderr[-2000:])
 return r

def wait(fn,timeout=60):
 end=time.monotonic()+timeout
 while time.monotonic()<end:
  try:
   x=fn()
   if x:return x
  except (OSError,ValueError,RuntimeError):pass
  time.sleep(.3)
 raise RuntimeError('readiness timeout')

def api(method,path,data=None):
 class UnixHTTP(http.client.HTTPConnection):
  def connect(self):self.sock=socket.socket(socket.AF_UNIX);self.sock.settimeout(5);self.sock.connect('/run/user/1000/ames-rootlesskit/api.sock')
 c=UnixHTTP('rootless');c.request(method,'/v1'+path,json.dumps(data) if data else None,{'Content-Type':'application/json'})
 r=c.getresponse();b=r.read();c.close();assert r.status//100==2,(r.status,b);return json.loads(b) if b else None

def main():
 assert run(['pgrep','-x','dockerd'],ok=False).returncode==1
 assert not Path('/home/review/.local/share/urbit-runner').exists()
 report['versions']={n:run([n,'--version']).stdout.strip() for n in ['docker','rootlesskit','slirp4netns']}
 run(['ip','address','add','192.0.2.1/32','dev','lo'])
 run(['loginctl','enable-linger','review']);run(['systemctl','start','user@1000.service'])
 observed=[];stop=threading.Event();observer=socket.socket(socket.AF_INET,socket.SOCK_DGRAM);observer.bind(('192.0.2.1',34700));observer.settimeout(.3)
 def receive():
  while not stop.is_set():
   try:
    data,addr=observer.recvfrom(2048);observed.append({'data':data.decode(),'source':list(addr)});observer.sendto(b'observed:'+str(addr[1]).encode(),addr)
   except socket.timeout:pass
 thread=threading.Thread(target=receive);thread.start()
 try:
  for driver in ['builtin','slirp4netns']:
   unit='''[Unit]\nRequires=dbus.socket\nAfter=dbus.socket\n[Service]\nType=notify\nNotifyAccess=all\nEnvironment=HOME=/home/review\nEnvironment=PATH=/usr/bin:/bin\nEnvironment=DOCKERD_ROOTLESS_ROOTLESSKIT_NET=slirp4netns\nEnvironment=DOCKERD_ROOTLESS_ROOTLESSKIT_PORT_DRIVER='''+driver+'''\nEnvironment=DOCKERD_ROOTLESS_ROOTLESSKIT_STATE_DIR=%t/ames-rootlesskit\nEnvironment=DOCKERD_ROOTLESS_ROOTLESSKIT_DISABLE_HOST_LOOPBACK=true\nEnvironment=DOCKERD_ROOTLESS_ROOTLESSKIT_DETACH_NETNS=true\nExecStart=/bin/sh /opt/omabit-release-input/dockerd-rootless.sh --host=unix://%t/ames-docker.sock --data-root=/home/review/ames-docker --exec-root=%t/ames-docker --pidfile=%t/ames-docker.pid --exec-opt native.cgroupdriver=systemd --config-file=/opt/omabit-release-input/daemon.json\nDelegate=yes\nKillMode=mixed\nTimeoutStartSec=90\nTimeoutStopSec=60\n'''
   Path('/etc/systemd/user/omabit-ames-probe.service').write_text(unit)
   run(['systemctl','--user','daemon-reload'],True);run(['systemctl','--user','start','omabit-ames-probe.service'],True)
   def docker(*args,ok=True):return run(['docker','--host','unix:///run/user/1000/ames-docker.sock',*args],True,ok=ok)
   wait(lambda:docker('info',ok=False).returncode==0)
   if driver=='builtin':
    with tarfile.open('/tmp/probe.tar','w') as tar:tar.add(I/'probe',arcname='probe')
    docker('import','/tmp/probe.tar','ames-probe:local')
   docker('network','create','ames-a');docker('network','create','ames-b')
   observed.clear()
   for label,port,peer in [('a',34601,34602),('b',34602,34601)]:
    docker('run','-d','--name','ames-'+label,'--network','ames-'+label,'-p',f'{port}:{port}/udp','ames-probe:local','/probe',str(port),'192.0.2.1:34700',f'192.0.2.1:{peer}')
   time.sleep(5)
   report['drivers'][driver]={'observations':list(observed),'early_logs':{x:docker('logs','ames-'+x).stdout for x in ['a','b']}}
   client=socket.socket(socket.AF_INET,socket.SOCK_DGRAM);client.bind(('192.0.2.1',0));client.settimeout(5)
   incoming=[]
   for port in [34601,34602]:
    client.sendto(b'ping:unsolicited',('192.0.2.1',port));data,addr=client.recvfrom(2048);incoming.append({'data':data.decode(),'reply_source':list(addr)})
   client_address=list(client.getsockname());client.close()
   logs={x:docker('logs','ames-'+x).stdout for x in ['a','b']}
   row={'info':api('GET','/info'),'observations':list(observed),'logs':logs,'unsolicited_client':client_address,'unsolicited_replies':incoming}
   docker('run','-d','--name','project-probe','--network','ames-a','-p','127.0.0.1:18100:8080/tcp','ames-probe:local','/probe','http','8080')
   address=docker('inspect','--format','{{range .NetworkSettings.Networks}}{{.IPAddress}}{{end}}','project-probe').stdout.strip()
   spec={'proto':'tcp4','parentIP':'127.0.0.1','parentPort':18101,'childIP':address,'childPort':8080}
   publication=api('POST','/ports',spec)
   def fetch(port):
    try:
     c=http.client.HTTPConnection('127.0.0.1',port,timeout=4);c.request('GET','/');r=c.getresponse();b=r.read();c.close();return {'ok':r.status==200 and b==b'project-probe\n','status':r.status}
    except (OSError,TimeoutError) as e:return {'ok':False,'error':str(e)}
   row['docker_http']=fetch(18100);row['incremental_project']={'spec':spec,'receipt':publication,'fetch':fetch(18101)}
   api('DELETE','/ports/'+str(publication['id']))
   row['publication_removed']=all(p['id']!=publication['id'] for p in api('GET','/ports'))
   report['drivers'][driver]=row
   for n in ['ames-a','ames-b','project-probe']:docker('rm','-f',n)
   for n in ['ames-a','ames-b']:docker('network','rm',n)
   run(['systemctl','--user','stop','omabit-ames-probe.service'],True)
  baseline=report['drivers']['builtin'];candidate=report['drivers']['slirp4netns']
  assert baseline['incremental_project']['fetch']['ok']
  for row in [baseline,candidate]:assert row['docker_http']['ok'] and row['publication_removed']
  for port,label in [(34601,'a'),(34602,'b')]:
   sources={o['source'][1] for o in candidate['observations'] if o['data']==f'ping:{port}'};assert sources=={port},sources
   log=[json.loads(x) for x in candidate['logs'][label].splitlines()]
   assert any(x['data']=='ping:unsolicited' and x['source']==':'.join(map(str,candidate['unsolicited_client'])) for x in log)
   assert any(x['data'].startswith('pong:ping:') for x in log)
  report['passed']=True
 finally:stop.set();thread.join();observer.close()
try:main()
except BaseException as e:
 report['error']=str(e);traceback.print_exc()
 report['journal']=run(['journalctl','--no-pager','-n','60','_SYSTEMD_USER_UNIT=omabit-ames-probe.service'],ok=False).stdout
finally:
 (O/'result.json').write_text(json.dumps(report,indent=2)+'\n')
 print('OMABIT_AMES_RESULT '+json.dumps(report,separators=(',',':')),flush=True)
 run(['systemctl','poweroff'],ok=False)
