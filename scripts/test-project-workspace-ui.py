#!/usr/bin/env python3
"""Exercise the real project dashboard in a private, networkless QML fixture."""
import argparse
import importlib.util
import json
from pathlib import Path
import re
import subprocess

ROOT=Path(__file__).resolve().parents[1]
BACKEND='''#!/usr/bin/python3
import copy,json,sys
from datetime import datetime,timezone
from pathlib import Path
args=sys.argv[2:]
assert args[0]=='project'
action=args[1]
def arg(name):return args[args.index(name)+1]
runner=arg('--expected-runner-id')
file=Path('/data/state/workspace-fixture.json')
saved=json.loads(file.read_text()) if file.exists() else {'revision':1,'budgets':{'memory_gib':8,'cpu_cores':4,'disk_gib':20}}
if action=='budget':
 assert int(arg('--revision'))==saved['revision']
 assert arg('--request-id').startswith('ui-')
 saved={'revision':saved['revision']+1,'budgets':{'memory_gib':float(arg('--budget-memory-gib')),'cpu_cores':float(arg('--budget-cpu-cores')),'disk_gib':float(arg('--budget-disk-gib'))}}
 file.write_text(json.dumps(saved))
 print(json.dumps({'status':'submitting'}));print(json.dumps({'status':'succeeded'}));raise SystemExit()
assert action in ('list','observe')
member={'config':{'id':'zod','ship':'~zod','loom':34,'native_control':True,'memory_gib':16,'cpu_cores':2,'runtime':{'profile':'official'}},'image_id':'sha256:'+'b'*64,'state':'running','memory_bytes':1073741824,'cpu_cores':0.3}
state={'format':1,'runner_id':runner,'id':'a'*32,'revision':saved['revision'],'manifest':{'project':'sample','budgets':saved['budgets'],'repositories':[{'name':'app','path':'/approved/app'}]},'members':[member],'checkpoints':[{'name':'ready','members':[member],'created_at':'2026-12-08T00:00:00Z'}],'pills':{'base':{'kind':'brass','sha256':'c'*64}},'generation':2,'based_on':'ready','network_id':'d'*64,'operation':{'request':{'action':'up'},'status':'succeeded','phase':'complete'}}
member['config']['snapshot_minutes']=2
other=copy.deepcopy(state)
other['id']='e'*32
other['manifest']['project']='zeta'
other['members'].append(copy.deepcopy(member))
other['members'][1]['config'].update(id='nec',ship='~nec')
other['members'][1]['published_http_port']=32771
if sys.argv[1]=='newer':
 other['revision']+=1
 other['manifest']['budgets']['memory_gib']=17
if sys.argv[1]=='replacement':
 other['id']='f'*32
if action=='list':
 # A saved state is not a current runtime observation.
 for s in (state,other):
  for m in s['members']:m['state']='stopped'
 print(json.dumps([state,other,{'deleted':True}]))
else:
 state={'sample':state,'zeta':other}[arg('--project')]
 if arg('--runner')=='preview-remote':state['members'][0]['state']='stopped'
 print(json.dumps({'state':state,'observed_at':datetime.now(timezone.utc).isoformat(),'usage':{'memory_bytes':1073741824,'cpu_cores':0.3,'disk_bytes':4294967296,'host_cpus':8,'host_available_memory_bytes':17179869184,'host_available_disk_bytes':34359738368,'scope':'Fixture project storage; excludes Docker layers.'},'alerts':[]}))
'''
QML='''import QtQuick
Item {
 id:test
 required property var window
 property int phase:0
 property int ticks:0
 property bool captured:false
 function check(v,s){if(!v)throw new Error(s)}
 function find(o,n){if(o.objectName===n)return o;var c=o.children||[];for(var i=0;i<c.length;i++){var f=find(c[i],n);if(f)return f}return null}
 function click(name) {
  var button=find(window.contentItem,name)
  check(button && button.visible && button.enabled && button.height>0 && button.width>0,"Button unavailable: "+name)
  button.clicked()
 }
 Timer {interval:80;running:true;repeat:true;onTriggered:{try{
  test.check(++test.ticks<240,'timed out phase '+test.phase)
  var w=test.window,p=w.projectWorkspacePane,c=p.controller
  var local='preview-local-040', remote='preview-remote-040', tag=local+'-workspace-'+'e'.repeat(32)
  if(test.phase===0){test.click('monitor-projects');test.phase=1;return}
  if(test.phase===27){
   test.check(!c.observation && !test.find(w.contentItem,'monitor-agent-help').enabled,'stale help enabled after disconnect')
   w.service.remoteMode='online';w.service.refresh();test.phase=28;return
  }
  if(test.phase===29){
   if(!c.listing || !c.listing.projects.some(function(s){return s.id==='f'.repeat(32)}))return
   test.check(!c.observation && !c.selected && !!c.error,'same-name replacement silently selected')
   test.check(!test.find(w.contentItem,'monitor-agent-help').enabled,'header used an unverified project')
   test.check(!test.find(w.contentItem,'fleet-select-'+remote+'-workspace-'+'e'.repeat(32)+'-zod'),'removed project remained visible')
   test.click('nav-project-'+remote+'-workspace-'+'f'.repeat(32))
   test.phase=30;return
  }
  if(c.busy)return
  test.check(!c.error,c.error)
  if(test.phase===1 && c.observation){
   test.check(p.projectState.manifest.project==='sample','wrong project')
   test.check(!test.find(w.contentItem,'workspace-budget-memory').visible,'editor covers usage by default')
   test.click('workspace-edit-budget')
   var edit=test.find(w.contentItem,'workspace-budget-memory')
   edit.text='32';edit.textEdited()
   test.find(w.contentItem,'workspace-save-budget').clicked();test.phase=2
  }else if(test.phase===2 && c.observation && c.observation.state.revision===2){
   test.check(c.observation.state.manifest.budgets.memory_gib===32,'budget lost')
   test.check(!test.find(w.contentItem,'workspace-budget-memory').visible,'successful edit did not return to usage')
   test.click('workspace-inspect-zod')
   test.check(p.memberID==='zod','member shortcut did not select its ship')
   test.click('workspace-back')
   test.check(!p.memberID,'member shortcut did not return to project')
   test.click('workspace-explain')
   test.check(w.service.lastHelp.topic==='project-explain','wrong explain topic')
   var explain=JSON.stringify(w.service.lastHelp)
   test.click('monitor-agent-help')
   test.check(JSON.stringify(w.service.lastHelp)===explain,'header and project help differ')
   test.check(w.service.lastHelp.context.project_id==='a'.repeat(32),'lost project identity')
   test.check(w.service.lastHelp.context.snapshot.members[0].loom===34,'missing deployment context')
   test.click('workspace-work')
   test.check(w.service.lastHelp.topic==='project-work','wrong work topic')
   test.click('fleet-select-preview-publisher')
   test.check(w.page==='overview' && w.instance.id==='preview-publisher','ship click stuck on Projects')
   test.check(!test.find(w.contentItem,'nav-project-'+tag),'tree initially expanded')
   test.click('nav-projects-'+local);test.phase=20
  }else if(test.phase===20){
   test.check(!test.find(w.contentItem,'fleet-select-'+tag+'-nec'),'collapsed project exposed members')
   test.click('nav-project-'+local+'-legacy-project-old')
   test.click('fleet-select-preview-project-nec')
   test.check(w.page==='overview' && w.instance.id==='preview-project-nec','legacy project navigation lost')
   test.click('nav-project-'+tag);test.phase=21
  }else if(test.phase===21 && c.observation){
   test.check(c.project==='zeta' && test.find(w.contentItem,'workspace-project-select').currentIndex===1,'wrong project selected')
   test.check(test.find(w.contentItem,'fleet-status-'+tag+'-nec').tone==='good','saved state took precedence over live status')
   w.service.refresh()
   test.phase=22
  }else if(test.phase===22){
   test.click('fleet-select-'+tag+'-nec')
   test.check(test.find(w.contentItem,'workspace-focus-nec').visible,'member focus lost')
   test.check(!test.find(w.contentItem,'ship-start').visible,'workspace member exposed managed ship controls')
   test.check(w.selectedKey===local+'/preview-project-nec','member reused managed selection')
   test.phase=23
  }else if(test.phase===23){
   w.contentItem.grabToImage(function(i){test.captured=i.saveToFile('/data/state/projects-wide.png')});test.phase=3
  }else if(test.phase===3 && test.captured){
   test.captured=false;w.width=800;test.phase=4
  }else if(test.phase===4){
   w.contentItem.grabToImage(function(i){test.captured=i.saveToFile('/data/state/projects-narrow.png')});test.phase=5
  }else if(test.phase===5 && test.captured){
   test.click('nav-project-'+tag)
   test.check(!test.find(w.contentItem,'nav-ship-'+tag+'-nec'),'project did not collapse')
   test.click('nav-projects-'+local)
   test.check(!test.find(w.contentItem,'nav-project-'+tag),'directory did not collapse')
   test.click('nav-projects-'+remote);test.phase=24
  }else if(test.phase===24 && test.find(w.contentItem,'nav-project-'+remote+'-workspace-'+'e'.repeat(32))){
   test.click('nav-project-'+remote+'-workspace-'+'e'.repeat(32))
   test.phase=25
  }else if(test.phase===25 && c.observation){
   test.check(p.connection.runner_id===remote && test.find(w.contentItem,'workspace-runner-select').currentIndex===1,'runner selection crossed aliases')
   test.check(test.find(w.contentItem,'fleet-status-'+remote+'-workspace-'+'e'.repeat(32)+'-zod').tone==='muted','same-ID remote member inherited local status')
   test.click('workspace-explain')
   test.check(w.service.lastHelp.context.runner_id===remote,'wrong runner in help')
   test.click('workspace-edit-budget')
   var draft=test.find(w.contentItem,'workspace-budget-memory')
   draft.text='14';draft.textEdited()
   test.check(p.editedRevision===2,'editor did not pin the displayed revision')
   w.service.projectMode='newer';w.service.refresh();c.refresh();test.phase=26
  }else if(test.phase===26 && c.observation && c.observation.state.revision===3){
   test.check(p.budgetConflict && !test.find(w.contentItem,'workspace-save-budget').enabled,'stale edit can save')
   test.check(test.find(w.contentItem,'workspace-budget-memory').text==='14','refresh overwrote draft')
   test.click('workspace-reset-budget')
   test.check(test.find(w.contentItem,'workspace-budget-memory').text==='17','latest budget missing')
   w.service.remoteMode='offline';w.service.refresh();test.phase=27
  }else if(test.phase===28 && c.observation){
   w.service.projectMode='replacement';w.service.refresh();c.refresh();test.phase=29
  }else if(test.phase===30 && c.observation){
   test.check(c.observation.state.id==='f'.repeat(32),'new selection was not bound')
   w.service.transportStopping=true;test.phase=6
  }else if(test.phase===6){
   test.check(!c.observation && !c.available,'drain retained stale project context')
   console.log('PASS: project dashboard, budget edit, Agent Help context and drain isolation');Qt.quit()
  }
 }catch(e){console.error('FAIL: '+e.message+' '+e.stack);Qt.exit(1)}}}
}
'''

def main():
    parser=argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--output',type=Path,required=True)
    parser.add_argument('--storage-budget-gib',type=int,choices=(40,48,80),default=40)
    args=parser.parse_args();out=args.output.absolute()
    if out.parent!=Path('/tmp') or not re.fullmatch(r'omabit-project-ui-[A-Za-z0-9-]+',out.name) or out.exists():
        parser.error('select a new /tmp/omabit-project-ui-NAME directory')
    spec=importlib.util.spec_from_file_location('budget',ROOT/'scripts/qualification/issues-recovery/run.py')
    budget=importlib.util.module_from_spec(spec);spec.loader.exec_module(budget)
    admission=budget.charge(64<<20,args.storage_budget_gib<<30)
    subprocess.run(['/usr/bin/python3','-B',str(ROOT/'scripts/prepare-app-development-preview.py'),'--output',str(out)],check=True)
    (out/'admission.json').write_text(json.dumps(admission,indent=2)+'\n')
    (out/'workspace-backend.py').write_text(BACKEND)
    (out/'WorkspaceChecks.qml').write_text(QML)
    service=(out/'PreviewService.qml').read_text()
    # Fixture scenarios change helper responses without changing the profile's
    # command prefix, just like a runner disappearing from a real inventory.
    service=service.replace('"/preview/backend.py",remoteMode].concat(args)','(args[0]==="project" ? "/preview/workspace-backend.py" : "/preview/backend.py"),!args.length ? "profile" : args[0]==="project" ? projectMode : remoteMode].concat(args)')
    service=service.replace('features:[]','features:["project-workspaces-v1"]')
    service=service.replace('instances:[ship("preview-remote-bus","~bus")]','instances:[]')
    service=service.replace('ship("preview-project-nec","~nec")','Object.assign(ship("preview-project-nec","~nec"),{project_id:"project-old",project_label:"old"})')
    service=service.replace('property bool activationEnabled:true','''property bool activationEnabled:true
  property var agentHelp:({busy:false,value:null,target:"",error:"",message:""})
  property var lastHelp:null
  property string projectMode:"online"
  function requestAgentHelp(topic,context){lastHelp={topic:topic,context:JSON.parse(JSON.stringify(context))};return true}''')
    (out/'PreviewService.qml').write_text(service)
    shell=(out/'shell.qml').read_text().replace('ShellRoot {','ShellRoot {\n WorkspaceChecks {window:window}',1)
    shell=shell.replace('setupPane.mode="development"','page="overview"').replace('if(Quickshell.env("OMABIT_PREVIEW_SMOKE")==="1")Qt.quit()','')
    (out/'shell.qml').write_text(shell)
    result=subprocess.run(['/usr/bin/python3','-B',str(out/'launch.py'),'smoke'],capture_output=True,text=True,timeout=35)
    log=(out/'data/state/window.log').read_text();print(log)
    assert result.returncode==0 and 'PASS: project dashboard' in log,result.stdout+result.stderr+log
    assert not any(s in log for s in ('WARN','ERROR','Error:','FAIL:','Unable to assign','Binding loop')),log

if __name__=='__main__':main()
