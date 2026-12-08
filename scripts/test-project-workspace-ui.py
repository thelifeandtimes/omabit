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
import json,sys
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
if action=='list':print(json.dumps([state]))
else:print(json.dumps({'state':state,'observed_at':'2026-12-08T00:00:00Z','usage':{'memory_bytes':1073741824,'cpu_cores':0.3,'disk_bytes':4294967296,'host_cpus':8,'host_available_memory_bytes':17179869184,'host_available_disk_bytes':34359738368,'scope':'Fixture project storage; excludes Docker layers.'},'alerts':[]}))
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
 Timer {interval:80;running:true;repeat:true;onTriggered:{try{
  test.check(++test.ticks<240,'timed out phase '+test.phase)
  var w=test.window,p=w.projectWorkspacePane,c=p.controller
  if(test.phase===0){w.page='projects';test.phase=1;return}
  if(c.busy)return
  test.check(!c.error,c.error)
  if(test.phase===1 && c.observation){
   test.check(p.projectState.manifest.project==='sample','wrong project')
   test.find(w.contentItem,'workspace-budget-memory').text='32'
   test.find(w.contentItem,'workspace-save-budget').clicked();test.phase=2
  }else if(test.phase===2 && c.observation && c.observation.state.revision===2){
   test.check(c.observation.state.manifest.budgets.memory_gib===32,'budget lost')
   test.find(w.contentItem,'workspace-explain').clicked()
   test.check(w.service.lastHelp.topic==='project-explain','wrong explain topic')
   test.check(w.service.lastHelp.context.project_id==='a'.repeat(32),'lost project identity')
   test.check(w.service.lastHelp.context.snapshot.members[0].loom===34,'missing deployment context')
   test.find(w.contentItem,'workspace-work').clicked()
   test.check(w.service.lastHelp.topic==='project-work','wrong work topic')
   w.contentItem.grabToImage(function(i){test.captured=i.saveToFile('/data/state/projects-wide.png')});test.phase=3
  }else if(test.phase===3 && test.captured){
   test.captured=false;w.width=800;test.phase=4
  }else if(test.phase===4){
   w.contentItem.grabToImage(function(i){test.captured=i.saveToFile('/data/state/projects-narrow.png')});test.phase=5
  }else if(test.phase===5 && test.captured){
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
    service=service.replace('"/preview/backend.py",remoteMode].concat(args)','(args[0]==="project" ? "/preview/workspace-backend.py" : "/preview/backend.py"),remoteMode].concat(args)')
    service=service.replace('features:[]','features:["project-workspaces-v1"]')
    service=service.replace('property bool activationEnabled:true','''property bool activationEnabled:true
  property var agentHelp:({busy:false,value:null,target:"",error:"",message:""})
  function lifecycleKind(connection,instance){return ""}
  property var lastHelp:null
  function requestAgentHelp(topic,context){lastHelp={topic:topic,context:JSON.parse(JSON.stringify(context))};return true}''')
    (out/'PreviewService.qml').write_text(service)
    shell=(out/'shell.qml').read_text().replace('ShellRoot {','ShellRoot {\n WorkspaceChecks {window:window}',1)
    shell=shell.replace('setupPane.mode="development"','page="projects"').replace('if(Quickshell.env("OMABIT_PREVIEW_SMOKE")==="1")Qt.quit()','')
    (out/'shell.qml').write_text(shell)
    result=subprocess.run(['/usr/bin/python3','-B',str(out/'launch.py'),'smoke'],capture_output=True,text=True,timeout=35)
    log=(out/'data/state/window.log').read_text();print(log)
    assert result.returncode==0 and 'PASS: project dashboard' in log,result.stdout+result.stderr+log
    assert not any(s in log for s in ('WARN','ERROR','Error:','FAIL:','Unable to assign','Binding loop')),log

if __name__=='__main__':main()
