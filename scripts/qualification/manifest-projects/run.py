#!/usr/bin/env python3
"""Focused manifest smoke test: one fresh offline VM, never an existing runner.

No arguments makes no changes. --run requires all exact input paths and an
explicit 80 GiB total budget, with 16 GiB reserved for this disposable lab.
"""
import argparse, fcntl, hashlib, importlib.util, json, os, re, shutil, signal, subprocess, sys, time
from pathlib import Path
ROOT=Path(__file__).resolve().parents[3];HERE=Path(__file__).resolve().parent;GIB=1024**3
spec=importlib.util.spec_from_file_location('profile_util',HERE.parent/'runtime-profiles/run.py')
util=importlib.util.module_from_spec(spec);spec.loader.exec_module(util)
run=util.run;digest=util.digest;allocated=util.allocated;cpio=util.cpio

def main():
 p=argparse.ArgumentParser(description=__doc__)
 for name in ('portable','tools','rootless','runtime','pill','profile','init','output'):p.add_argument('--'+name,type=Path)
 p.add_argument('--storage-budget-gib',type=int,choices=(80,),required=False)
 p.add_argument('--run',action='store_true');a=p.parse_args()
 if not a.run:p.print_help();return
 if os.geteuid()==0 or a.storage_budget_gib!=80 or any(getattr(a,n) is None for n in ('portable','tools','rootless','runtime','pill','profile','init','output')):p.error('owner, explicit inputs and --storage-budget-gib 80 required')
 labs=ROOT/'build/manifest-labs'
 labs.mkdir(mode=0o700,parents=True,exist_ok=True)
 if a.output.parent!=labs or labs.resolve()!=labs or not re.fullmatch('omabit-manifest-vm-[0-9]{2}',a.output.name) or a.output.exists() or a.output.is_symlink():p.error('fresh build/manifest-labs/omabit-manifest-vm-NN required')
 if subprocess.check_output(['findmnt','-n','-o','FSTYPE','--target',str(labs)],text=True).strip() in ('tmpfs','ramfs'):p.error('VM disks must use persistent storage, not RAM-backed tmpfs')
 for n in ('portable','tools','rootless','runtime','pill','profile','init'):
  path=getattr(a,n).absolute()
  if path.resolve()!=path or path.is_symlink():p.error('physical input required: '+n)
  setattr(a,n,path)
 boot_provenance=util.verify_boot(a.init)
 lock=os.open('/tmp/omabit-issues-vm-runtime.lock',os.O_RDWR|os.O_CREAT|os.O_NOFOLLOW,0o600);fcntl.flock(lock,fcntl.LOCK_EX|fcntl.LOCK_NB)
 budget=16*GIB;storage_limit=80*GIB;admission=util.full_charge(budget,storage_limit)
 available=int(next(x.split()[1] for x in Path('/proc/meminfo').read_text().splitlines() if x.startswith('MemAvailable:')))*1024
 if available<12*GIB:raise RuntimeError('12 GiB available RAM required for this 10 GiB scoped VM')
 meta=json.loads((a.portable/'bundle.json').read_text())
 for n in ('base.qcow2','boot/vmlinuz','boot/initramfs.cpio'):
  if (a.portable/n).is_symlink() or digest(a.portable/n)!=meta['sha256'][n]:raise RuntimeError('pristine input changed: '+n)
 expected={'runtime':'25d86c8984acdc031380a897ccbf7dd2289fc1e19c10f81ba8cbe216009938ec','pill':'85635c0b17a138a6473580ca362475faadf281e09cc9fa3746cfc698cc054f62','profile':'c8a412c42d53fa0c9a8c97aa55a580ddf2864bbdf32f80074dfb6bdfd837f510'}
 for key,value in expected.items():
  if digest(getattr(a,key))!=value:raise RuntimeError('pinned '+key+' input changed')
 work=a.output;work.mkdir(mode=0o700);(work/'control').mkdir(mode=0o700);payload=work/'payload';payload.mkdir()
 (payload/'tools').mkdir();tool_hashes={}
 for name in ('omabit','urbit-collector','urbit-runner'):
  source=a.tools/(name+'-linux-amd64');target=payload/'tools'/source.name
  shutil.copy2(source,target);target.chmod(0o755);tool_hashes[source.name]=digest(target)
 shutil.copytree(a.rootless,payload/'rootless')
 for key,name in [('runtime','runtime.oci.tar'),('pill','boot.pill'),('profile','jsonfix.tar.gz')]:util.stage_immutable(getattr(a,key),payload/name)
 shutil.copy2(HERE/'guest.py',payload/'guest.py')
 shutil.copy2(HERE.parent/'fake-networks/network_case.py',payload/'network_case.py')
 scenario={'tools':tool_hashes,'pinned':expected,'guest_sha256':digest(payload/'guest.py'),'source_head':subprocess.check_output(['git','rev-parse','HEAD'],cwd=ROOT,text=True).strip(),'source_dirty':bool(subprocess.check_output(['git','status','--porcelain'],cwd=ROOT))}
 (payload/'scenario.json').write_text(json.dumps(scenario))
 disk=work/'payload.ext4'
 with disk.open('xb') as f:f.truncate(GIB)
 run(['mkfs.ext4','-q','-F','-d',payload,disk],stdout=subprocess.DEVNULL);shutil.rmtree(payload)
 init=work/'init';shutil.copy2(a.init,init);boot=work/'boot';boot.mkdir()
 run(['bsdtar','-xf',a.portable/'boot/initramfs.cpio','-C',boot,'guest-modules','modules'])
 with (work/'initramfs.cpio').open('xb') as out:
  ino=0
  for n in ('proc','sys','dev','newroot','modules'):ino+=1;cpio(out,n,b'',0o40755,ino)
  for path in [init,boot/'guest-modules',*sorted((boot/'modules').glob('*.ko'))]:
   ino+=1;n='init' if path==init else str(path.relative_to(boot));cpio(out,n,path.read_bytes(),0o100755 if n=='init' else 0o100644,ino)
  cpio(out,'TRAILER!!!',b'',0,ino+1)
 tools=a.portable/'tools/qemu';tenv=dict(os.environ,LD_LIBRARY_PATH=str(tools/'usr/lib'),QEMU_MODULE_DIR=str(tools/'usr/lib/qemu'))
 base_info=json.loads(subprocess.check_output([tools/'usr/bin/qemu-img','info','--output=json',a.portable/'base.qcow2'],env=tenv,text=True))
 assert base_info['format']=='qcow2' and not base_info.get('backing-filename')
 run([tools/'usr/bin/qemu-img','create','-q','-u','-f','qcow2','-F','qcow2','-b','/base.qcow2',work/'root.qcow2',str(base_info['virtual-size'])],env=tenv)
 root_limit=((budget-allocated(work)-64*1024**2)//(64*1024**2))*(64*1024**2)
 cmd=['systemd-run','--user','--scope','--unit=omabit-'+work.name,'-p','MemoryMax=10G','-p','MemorySwapMax=0','-p','CPUQuota=300%','-p','TasksMax=512','--',
 'bwrap','--unshare-all','--die-with-parent','--clearenv','--ro-bind','/usr','/usr','--symlink','usr/bin','/bin','--symlink','usr/lib','/lib','--symlink','usr/lib','/lib64','--proc','/proc','--dev','/dev','--dev-bind','/dev/kvm','/dev/kvm','--tmpfs','/tmp','--dir','/run','--ro-bind',str(tools),'/tools','--ro-bind',str(a.portable/'base.qcow2'),'/base.qcow2','--ro-bind',str(a.portable/'boot/vmlinuz'),'/vmlinuz','--bind',str(work),'/lab','--chdir','/lab','--setenv','HOME','/lab','--setenv','PATH','/usr/bin:/bin','--setenv','LD_LIBRARY_PATH','/tools/usr/lib','--setenv','QEMU_MODULE_DIR','/tools/usr/lib/qemu','--','/usr/bin/prlimit','--fsize='+str(root_limit)+':'+str(root_limit),'--','/tools/usr/bin/qemu-system-x86_64','-accel','kvm','-cpu','host','-machine','q35','-m','6G','-smp','3','-nodefaults','-no-user-config','-display','none','-monitor','none','-nic','none','-no-reboot','-L','/tools/usr/share/qemu','-bios','/tools/usr/share/qemu/bios-256k.bin','-kernel','/vmlinuz','-initrd','/lab/initramfs.cpio','-append','console=ttyS0 panic=-1 quiet rdinit=/init omabit.disposable-guest=release-upgrade-v1 systemd.unit=multi-user.target','-drive','file=/lab/root.qcow2,format=qcow2,if=none,id=rootdisk,cache=none','-device','virtio-blk-pci,drive=rootdisk','-drive','file=/lab/payload.ext4,format=raw,if=none,id=payload,readonly=on,cache=none','-device','virtio-blk-pci,drive=payload','-qmp','unix:/lab/control/qmp.sock,server=on,wait=off','-serial','stdio']
 receipt={'boot_helper':boot_provenance,'storage_admission':admission,'peak_charged_bytes':admission['charged_bytes'],'scratch_limit':budget,'root_file_limit':root_limit,'scenario':scenario,'network':'none','scope_memory_gib':10,'guest_memory_gib':6,'scope_cpu_cores':3,'host_mounts':'read-only OS, QEMU, pristine base and fresh lab only','disk_cache':'none (direct I/O avoids duplicate guest/host page caches)' }
 (work/'host.json').write_text(json.dumps(receipt,indent=2)+'\n')
 with (work/'serial.log').open('wb') as log:
  proc=subprocess.Popen(cmd,stdout=log,stderr=subprocess.STDOUT);started=time.monotonic()
  def terminated(signum,frame):raise InterruptedError('driver signal '+str(signum))
  previous=signal.signal(signal.SIGTERM,terminated)
  try:
   while proc.poll() is None:
    time.sleep(10);charge=util.full_charge(0,storage_limit);receipt['peak_charged_bytes']=max(receipt['peak_charged_bytes'],charge['charged_bytes'])
    if (work/'root.qcow2').stat().st_size>=root_limit or allocated(work)>budget or (work/'serial.log').stat().st_size>32*1024**2 or time.monotonic()-started>2600:raise RuntimeError('lab budget/deadline exceeded')
  except BaseException as error:
   receipt['interruption']=str(error)
   if proc.poll() is None:
    subprocess.run(['systemctl','--user','kill','--signal=TERM','omabit-'+work.name+'.scope'],check=True);proc.wait(timeout=15)
   raise
  finally:
   signal.signal(signal.SIGTERM,previous);receipt['exit']=proc.poll();receipt['used_after']=util.full_charge(0,storage_limit)['charged_bytes'];(work/'host.json').write_text(json.dumps(receipt,indent=2)+'\n')
 lines=(work/'serial.log').read_text(errors='replace').splitlines()
 try:result=util.read_report(lines)
 except RuntimeError as error:result={'passed':False,'error':str(error),'guest_result_complete':False}
 receipt['guest_result_complete']='checks' in result;(work/'host.json').write_text(json.dumps(receipt,indent=2)+'\n')
 (work/'result.json').write_text(json.dumps(result,indent=2)+'\n')
 print(json.dumps({'passed':bool(result and result.get('passed')),'output':str(work),'error':result.get('error') if result else 'No completed guest result'}))
 if proc.returncode or not result or not result.get('passed'):raise SystemExit(1)
if __name__=='__main__':main()
