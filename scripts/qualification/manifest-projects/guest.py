#!/usr/bin/python3
"""Focused manifest workflow inside a freshly booted, networkless QEMU guest."""
import base64, hashlib, json, os, socket, stat, subprocess, time, traceback, urllib.request, urllib.parse
from http.cookiejar import CookieJar
from pathlib import Path
from network_case import thread_poke, thread_receipt
I=Path('/opt/omabit-release-input');O=Path('/opt/omabit-release-results')
assert os.geteuid()==0 and Path('/sys/class/dmi/id/sys_vendor').read_text().strip()=='QEMU'
assert 'omabit.disposable-guest=release-upgrade-v1' in Path('/proc/cmdline').read_text().split()
scenario=json.loads((I/'scenario.json').read_text());report={'passed':False,'checks':{},'inputs':scenario,'timings':{}}
SOCK='/run/user/1000/urbit-runner/runner.sock';P='harness';PROFILE='vere-4.6-jsonfix-0774857c'

def run(args,owner=False,timeout=90,ok=True):
 args=list(map(str,args))
 if owner:args=['runuser','-u','review','--','env','HOME=/home/review','XDG_RUNTIME_DIR=/run/user/1000','DBUS_SESSION_BUS_ADDRESS=unix:path=/run/user/1000/bus','PATH=/usr/bin:/bin',*args]
 print('MANIFEST_STEP '+json.dumps(args[:18]),flush=True)
 r=subprocess.run(args,capture_output=True,text=True,timeout=timeout)
 with (O/'commands.jsonl').open('a') as f:f.write(json.dumps({'args':args,'exit':r.returncode,'out':r.stdout[-20000:],'err':r.stderr[-4000:]})+'\n')
 if ok and r.returncode:raise RuntimeError('Command failed '+json.dumps(args[:18])+'\n'+r.stdout[-3000:]+'\n'+r.stderr[-2000:])
 return r

def tool(n):return I/'tools'/(n+'-linux-amd64')
def docker(*args,**kw):return run(['docker','--host','unix:///run/user/1000/urbit-docker.sock',*args],True,**kw)
def project(action,*args,ok=True,timeout=1500,project=P):
 r=run([tool('omabit'),'project',action,'--runner','local','--project',project,*args],True,timeout=timeout,ok=ok)
 if not ok:return r
 return json.loads(r.stdout.splitlines()[-1])
def state():return project('status')
def check(name,value=True):report['checks'][name]=value;print('MANIFEST_CHECK '+name,flush=True)
def lens(member,expression):
 rows=[s.split() for s in (Path(member['pier'])/'.http.ports').read_text().splitlines()]
 port=next(int(p) for p,security,scope in rows if security=='insecure' and scope=='loopback')
 body=json.dumps({'source':{'dojo':expression},'sink':{'stdout':None}})
 value=docker('exec',member['container_id'],'curl','-fsS','--max-time','120','-H','Content-Type: application/json','--data-binary',body,'http://127.0.0.1:'+str(port),timeout=130).stdout
 return json.loads(value).strip()

def peers(members):
 clients={}
 for member in members:
  name=member['config']['ship'][1:];port=member['published_http_port']
  code=lens(member,'+code');report.setdefault('fake_login_codes',{})['~'+name]=code
  client=urllib.request.build_opener(urllib.request.ProxyHandler({}),urllib.request.HTTPCookieProcessor(CookieJar()))
  with client.open('http://127.0.0.1:'+str(port)+'/~/login',urllib.parse.urlencode({'password':code}).encode(),timeout=20) as r:assert r.status==200
  clients[name]=(client,port)
 for sender,receiver in [('zod','nec'),('nec','zod')]:
  client,port=clients[sender];receipt='omabit-receipt-'+os.urandom(16).hex()
  request=urllib.request.Request('http://127.0.0.1:'+str(port)+'/spider/base/ted-eval/khan-eval/noun',data=thread_poke(receiver,'omabit-manifest-'+os.urandom(12).hex(),receipt),headers={'Content-Type':'application/x-urb-jam','Accept':'application/x-urb-jam'})
  with client.open(request,timeout=90) as r:thread_receipt(r.status,r.read(65536),receipt)
 check('bidirectional_gall_acknowledgements_over_ames')

def main():
 assert not O.exists();O.mkdir(mode=0o700)
 for path in ('/etc/urbit-runner','/srv/urbit/piers','/home/review/.local/share/urbit-runner'):assert not Path(path).exists()
 assert run(['pgrep','-x','dockerd'],ok=False).returncode==1
 for name,sha in scenario['tools'].items():assert hashlib.sha256((I/'tools'/name).read_bytes()).hexdigest()==sha
 run(['sysctl','-w','vm.overcommit_memory=1']);run(['loginctl','enable-linger','review']);run(['systemctl','start','user@1000.service'])
 run(['ssh-keygen','-q','-t','ed25519','-N','','-f','/home/review/manifest-operator'],True)
 run([tool('urbit-runner'),'install-host','--owner','review','--bundle',I/'rootless','--public-key','/home/review/manifest-operator.pub','--acknowledge-host-changes'],timeout=600)
 run([tool('urbit-collector'),'enroll','local','--socket',SOCK],True)
 docker('load','--input',I/'runtime.oci.tar')
 run([tool('urbit-runner'),'runtime-profile-install','--profile',PROFILE,'--archive',I/'jsonfix.tar.gz'],True,timeout=180)
 repo=Path('/home/review/repository');repo.mkdir();os.chown(repo,1000,1000)
 # The literal manifest is the public user entry point. No hidden test API.
 run([tool('omabit'),'project','init','--project',P,'--manifest',repo/'omabit.manifest'],True)
 manifest=json.loads((repo/'omabit.manifest').read_text());hierarchy=json.loads(json.dumps(manifest['ships']));manifest['ships']=manifest['ships'][:3]
 for member in manifest['ships']:member['http_port']=0
 manifest['defaults'].update(loom=34,native_control=True,memory_gib=3,cpu_cores=1,runtime={'profile':PROFILE},pill='fixture')
 manifest['workflow']={'parallel':3,'ready_seconds':900,'stop_seconds':180,'copy_method':'auto'}
 manifest['pills']={'fixture':{'source':'boot.pill','kind':'custom'}}
 (repo/'omabit.manifest').write_text(json.dumps(manifest));(repo/'boot.pill').write_bytes((I/'boot.pill').read_bytes());os.chown(repo/'boot.pill',1000,1000)
 started=time.monotonic();project('up','--manifest',repo/'omabit.manifest');report['timings']['first_boot_seconds']=time.monotonic()-started
 s=state();assert len(s['members'])==3 and all(x['initialized'] for x in s['members'])
 for member in s['members']:
  c=json.loads(docker('inspect',member['container_id']).stdout)[0]
  assert c['HostConfig']['NetworkMode']=='container:'+s['anchor_id']
  assert c['HostConfig']['Memory']==3*1024**3 and c['HostConfig']['MemorySwap']==3*1024**3
  assert member['config']['loom']==34 and stat.S_ISSOCK(Path(member['native_socket']).stat().st_mode)
  assert lens(member,'our')==member['config']['ship']
  # Connecting proves the opt-in socket is local and listening, without
  # assuming a protocol for the user's arbitrary runtime selection.
  previous=os.getcwd();os.chdir(member['pier'])
  try:
   conn=socket.socket(socket.AF_UNIX);conn.settimeout(2);conn.connect('.urb/conn.sock');conn.close()
  finally:os.chdir(previous)
 check('three_fakes_shared_network_loom34_native_socket_and_hard_ship_limits')
 peers(s['members'])
 ids=[x['container_id'] for x in s['members']]
 run(['systemctl','--user','restart','urbit-runner.service'],True)
 time.sleep(2);assert [x['container_id'] for x in state()['members']]==ids;check('runner_restart_retains_running_fleet')
 project('budget','--budget-memory-gib','0.1','--budget-cpu-cores','0.1','--budget-disk-gib','0.001')
 observed=project('observe');assert observed['alerts'] and [x['container_id'] for x in state()['members']]==ids
 check('budgets_alert_without_stopping_or_reconfiguring')
 started=time.monotonic();project('pill-build','--name','prepared','--member','zod');report['timings']['brass_seconds']=time.monotonic()-started
 pill=state()['pills']['prepared'];assert pill['kind']=='brass';check('brass_pill_built_and_content_tracked')
 project('artifact-export','--artifact',pill['sha256'],'--output','/home/review/prepared.pill')
 assert hashlib.sha256(Path('/home/review/prepared.pill').read_bytes()).hexdigest()==pill['sha256']
 check('pill_export_matches_collection_hash')
 project('checkpoint-save','--checkpoint','ready','--stop')
 saved=state();assert len(saved['checkpoints'])==1;check('stopped_whole_fleet_checkpoint_published')
 project('checkpoint-restore','--checkpoint','ready','--loom','33')
 restored=state();assert restored['working_directory']!=saved['working_directory'] and Path(saved['working_directory']).exists()
 started=time.monotonic();project('up');report['timings']['checkpoint_boot_seconds']=time.monotonic()-started
 assert all(x['config']['loom']==33 for x in state()['members']);peers(state()['members'])
 check('checkpoint_restore_retains_old_copy_settings_and_ames')
 project('stop');project('checkpoint-save','--checkpoint','second')
 assert len(state()['checkpoints'])==2;check('multiple_checkpoints_one_working_fleet')
 # Add the remaining conventional descendants from the generated brass pill.
 # Start/stop one at a time: no need to reserve eight ships' RAM simultaneously.
 expanded=state()['manifest']
 for item in hierarchy[3:]:
  item['http_port']=0;item['settings']={'pill':'prepared'};expanded['ships'].append(item)
 (repo/'expanded.manifest').write_text(json.dumps(expanded));os.chown(repo/'expanded.manifest',1000,1000)
 project('apply','--manifest',repo/'expanded.manifest')
 for item in hierarchy[3:]:
  project('up','--member',item['id'])
  member=next(x for x in state()['members'] if x['config']['id']==item['id'])
  assert lens(member,'our')==item['ship']
  report['fake_login_codes'][item['ship']]=lens(member,'+code')
  project('stop','--member',item['id'])
  check('brass_boot_'+item['id'])
 for item in hierarchy:
  assert item['login_code']==report['fake_login_codes'][item['ship']]
 check('all_eight_conventional_fake_codes_observed')
 project('dispose');assert len(state()['checkpoints'])==2 and not state().get('working_directory');check('explicit_dispose_retains_checkpoints')
 project('checkpoint-restore','--checkpoint','ready');project('delete','--acknowledge')
 assert state()['deleted'] and not docker('ps','-aq').stdout.strip()
 nets=json.loads(docker('network','ls','--format','json').stdout.splitlines()[0]) if False else docker('network','ls','--filter','label=org.omabit.workspace','--format','{{.ID}}').stdout
 assert not nets.strip();check('explicit_delete_removes_owned_containers_network_and_copies')
 report['passed']=True

try:main()
except Exception as error:
 report['error']=str(error);report['traceback']=traceback.format_exc()
 if O.exists():
  try:
   report['state']=state()
   report['logs']={x['config']['id']:docker('logs','--tail','60',x['container_id'],ok=False).stdout[-12000:] for x in report['state'].get('members',[]) if x.get('container_id')}
  except Exception as extra:report['diagnostic_error']=str(extra)
finally:
 raw=json.dumps(report,separators=(',',':')).encode();encoded=base64.b64encode(raw).decode();chunks=[encoded[i:i+3000] for i in range(0,len(encoded),3000)]
 for i,data in enumerate(chunks):print('OMABIT_PROFILE_REPORT_CHUNK '+json.dumps({'i':i,'data':data}),flush=True)
 print('OMABIT_PROFILE_REPORT_END '+json.dumps({'chunks':len(chunks),'sha256':hashlib.sha256(raw).hexdigest()}),flush=True)
 subprocess.run(['systemctl','poweroff'],check=False)
