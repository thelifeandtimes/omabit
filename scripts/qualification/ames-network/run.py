#!/usr/bin/env python3
"""Run one offline Ames network probe in a new disposable VM, never a live engine."""
import argparse,fcntl,hashlib,importlib.util,json,os,shutil,subprocess,sys,time
from pathlib import Path
ROOT=Path(__file__).resolve().parents[3];HERE=Path(__file__).resolve().parent
spec=importlib.util.spec_from_file_location('util',ROOT/'scripts/qualification/patch-upgrade/run.py');util=importlib.util.module_from_spec(spec);spec.loader.exec_module(util)
def main():
 p=argparse.ArgumentParser(description=__doc__)
 for n in ['portable','init','probe','output']:p.add_argument('--'+n,type=Path,required=True)
 p.add_argument('--run',action='store_true');a=p.parse_args()
 if not a.run:p.print_help();return
 assert os.geteuid()!=0 and a.output.parent==Path('/tmp') and a.output.name.startswith('omabit-ames-061-') and not a.output.exists()
 lock=os.open('/tmp/omabit-issues-vm-runtime.lock',os.O_RDWR|os.O_CREAT|os.O_NOFOLLOW,0o600);fcntl.flock(lock,fcntl.LOCK_EX|fcntl.LOCK_NB)
 scratch=1024**3;admission=util.full_charge(scratch,40*1024**3)
 meta=json.loads((a.portable/'bundle.json').read_text())
 for n in ['base.qcow2','boot/vmlinuz','boot/initramfs.cpio']:
  assert not (a.portable/n).is_symlink() and util.digest(a.portable/n)==meta['sha256'][n]
 boot=util.verify_boot(a.init)
 assert a.probe.is_file() and not a.probe.is_symlink()
 work=a.output;work.mkdir(mode=0o700);payload=work/'payload';payload.mkdir();(work/'control').mkdir()
 for source,name in [(HERE/'guest.py','guest.py'),(a.probe,'probe'),(ROOT/'internal/rootless/assets/upstream/dockerd-rootless.sh','dockerd-rootless.sh'),(ROOT/'internal/rootless/assets/daemon.json','daemon.json')]:shutil.copy2(source,payload/name)
 (payload/'dockerd-rootless.sh').chmod(0o755)
 hashes={p.name:util.digest(p) for p in payload.iterdir()}
 disk=work/'payload.ext4'
 with disk.open('xb') as f:f.truncate(32*1024**2)
 subprocess.run(['mkfs.ext4','-q','-F','-d',payload,disk],check=True);shutil.rmtree(payload)
 init=work/'init';shutil.copy2(a.init,init);modules=work/'boot';modules.mkdir()
 subprocess.run(['bsdtar','-xf',a.portable/'boot/initramfs.cpio','-C',modules,'guest-modules','modules'],check=True)
 with (work/'initramfs.cpio').open('xb') as out:
  ino=0
  for n in ['proc','sys','dev','newroot','modules']:ino+=1;util.cpio(out,n,b'',0o40755,ino)
  for f in [init,modules/'guest-modules',*sorted((modules/'modules').glob('*.ko'))]:
   ino+=1;util.cpio(out,'init' if f==init else str(f.relative_to(modules)),f.read_bytes(),0o100755 if f==init else 0o100644,ino)
  util.cpio(out,'TRAILER!!!',b'',0,ino+1)
 tools=a.portable/'tools/qemu';env={**os.environ,'LD_LIBRARY_PATH':str(tools/'usr/lib'),'QEMU_MODULE_DIR':str(tools/'usr/lib/qemu')}
 subprocess.run([tools/'usr/bin/qemu-img','create','-q','-u','-f','qcow2','-F','qcow2','-b','/base.qcow2',work/'root.qcow2','16G'],env=env,check=True)
 limit=800*1024**2
 cmd=['systemd-run','--user','--scope','--unit='+work.name,'-p','MemoryMax=5G','-p','MemorySwapMax=0','-p','CPUQuota=100%','-p','TasksMax=512','--','bwrap','--unshare-all','--die-with-parent','--clearenv','--ro-bind','/usr','/usr','--symlink','usr/bin','/bin','--symlink','usr/lib','/lib','--symlink','usr/lib','/lib64','--proc','/proc','--dev','/dev','--dev-bind','/dev/kvm','/dev/kvm','--tmpfs','/tmp','--dir','/run','--ro-bind',str(tools),'/tools','--ro-bind',str(a.portable/'base.qcow2'),'/base.qcow2','--ro-bind',str(a.portable/'boot/vmlinuz'),'/vmlinuz','--bind',str(work),'/lab','--chdir','/lab','--setenv','HOME','/lab','--setenv','PATH','/usr/bin:/bin','--setenv','LD_LIBRARY_PATH','/tools/usr/lib','--setenv','QEMU_MODULE_DIR','/tools/usr/lib/qemu','--','/usr/bin/prlimit','--fsize='+str(limit)+':'+str(limit),'--','/tools/usr/bin/qemu-system-x86_64','-accel','kvm','-cpu','host','-machine','q35','-m','4G','-smp','2','-nodefaults','-no-user-config','-display','none','-monitor','none','-nic','none','-no-reboot','-L','/tools/usr/share/qemu','-bios','/tools/usr/share/qemu/bios-256k.bin','-kernel','/vmlinuz','-initrd','/lab/initramfs.cpio','-append','console=ttyS0 panic=-1 quiet rdinit=/init omabit.disposable-guest=release-upgrade-v1 systemd.unit=multi-user.target','-drive','file=/lab/root.qcow2,format=qcow2,if=none,id=rootdisk','-device','virtio-blk-pci,drive=rootdisk','-drive','file=/lab/payload.ext4,format=raw,if=none,id=payload,readonly=on','-device','virtio-blk-pci,drive=payload','-serial','stdio']
 receipt={'scope':'offline fresh Docker probes; no host service, socket, network, ship or credential exposed','storage_admission':admission,'scratch_bytes':scratch,'inputs':hashes,'boot':boot,'base_path':str(a.portable/'base.qcow2'),'base_sha256':meta['sha256']['base.qcow2'],'source_commit':subprocess.check_output(['git','rev-parse','HEAD'],cwd=ROOT,text=True).strip(),'harness_sha256':util.digest(Path(__file__))}
 (work/'host.json').write_text(json.dumps(receipt,indent=2)+'\n')
 with (work/'serial.log').open('wb') as log:
  proc=subprocess.Popen(cmd,stdout=log,stderr=subprocess.STDOUT);start=time.monotonic()
  try:
   while proc.poll() is None:
    time.sleep(5)
    util.full_charge(0,40*1024**3)
    if time.monotonic()-start>600 or util.allocated(work)>scratch or (work/'serial.log').stat().st_size>8*1024**2:raise RuntimeError('probe deadline/storage exceeded')
  except BaseException:
   subprocess.run(['systemctl','--user','kill','--signal=TERM',work.name+'.scope'],check=True);proc.wait(timeout=20);raise
 receipt['exit']=proc.returncode;receipt['charged_after']=util.full_charge(0,40*1024**3)['charged_bytes'];(work/'host.json').write_text(json.dumps(receipt,indent=2)+'\n')
 rows=(work/'serial.log').read_text(errors='replace').splitlines();report=next((json.loads(x.split('OMABIT_AMES_RESULT ',1)[1]) for x in rows if 'OMABIT_AMES_RESULT ' in x),None)
 (work/'result.json').write_text(json.dumps(report,indent=2)+'\n')
 print(json.dumps({'output':str(work),'passed':bool(report and report.get('passed')),'error':report.get('error') if report else 'no result','project_ports':{d:r.get('incremental_project') for d,r in report.get('drivers',{}).items()} if report else {}}))
 if not report or not report.get('passed'):raise SystemExit(1)
if __name__=='__main__':main()
