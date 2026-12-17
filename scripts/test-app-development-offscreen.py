#!/usr/bin/env python3
"""Exercise the real policy editor with an inert helper in a private desktop."""
import argparse, json, os, re, shutil, subprocess
from pathlib import Path

ROOT = Path(__file__).resolve().parents[1]
COMPONENTS = ('AppDevelopment.qml', 'AppDevelopmentPane.qml', 'AppPolicyTree.qml', 'AppPolicy.js', 'AppWorkflow.qml', 'AppWorkflowPane.qml', 'AppWorkflow.js', 'NotesField.qml', 'AppSource.qml', 'AppSourcePane.qml', 'AppSource.js', 'ReaderLifecycle.qml', 'Field.qml', 'ActionButton.qml', 'SelectField.qml', 'Label.qml','Readout.qml','Display.js', 'Hint.qml', 'Design.qml', 'Card.qml', 'CardTitle.qml', 'StatusBadge.qml')
HELPER = r'''
import json, signal, sys, time
from pathlib import Path
scenario, profile, command, *args = sys.argv[1:]
assert command in ('app-development-status','app-development-save','app-development-retry','desk-list','app-development-workflow','app-development-configure','desk-source-status')
path=Path('/lab/policy.json')
v=json.loads(path.read_text())
with Path('/lab/calls.jsonl').open('a') as f:f.write(json.dumps({'profile':profile,'command':command,'args':args})+'\n')
if command=='desk-source-status':
    from datetime import datetime, timezone, timedelta
    opts=dict(zip(args[::2],args[1::2]));target={'instance_id':opts['--instance'],'desk':opts['--desk']}
    assert opts['--runner']=='lab' and opts['--expected-runner-id']=='runner-lab'
    settings=json.loads(Path('/lab/workflows.json').read_text()) if Path('/lab/workflows.json').exists() else {}
    setting=settings.get(json.dumps(target,sort_keys=True),{'revision':0,'desk':{'source_name':target['desk']}})
    now=datetime.now(timezone.utc);changed=scenario.startswith('source-')
    v={'version':1,'runner_id':'runner-lab','mode':'simulation','request':{'selection':{'target':target,'runtime_id':'a'*64,'config_revision':1},'settings_revision':setting['revision']},'source_name':setting['desk']['source_name'],'read_at':now.isoformat(),'baseline_at':(now-timedelta(minutes=1)).isoformat(),'observation':{'exists':True,'revision':3,'clay_hash':'0v123','publication':'private'},'state':'unix-changes' if changed else 'synchronized','autocommit':'unknown','unix_digest':'a'*64,'canonical_unix_digest':('b' if changed else 'a')*64,'clay_digest':'a'*64,'difference_count':2 if changed else 0,'unix_change_count':2 if changed else 0,'clay_change_count':0,'conflict_count':0,'differences':[{'path':'app/my-app.hoon','kind':'modified'},{'path':'lib/helper.hoon','kind':'only-unix'}] if changed else []}
    if scenario=='source-error':print(json.dumps({'error':'Fixture source unavailable'}),file=sys.stderr);sys.exit(1)
    if scenario=='source-mismatch':v['request']['selection']['target']['instance_id']='another'
    if scenario=='source-delay':
        signal.signal(signal.SIGTERM,lambda *_:None);time.sleep(.6)
    print(json.dumps(v));sys.exit(0)
if command in ('app-development-workflow','app-development-configure'):
    from datetime import datetime, timezone
    r=json.loads(args[1]);target=r['target'];key=json.dumps(target,sort_keys=True);path=Path('/lab/workflows.json')
    settings=json.loads(path.read_text()) if path.exists() else {}
    setting=settings.get(key,{'version':1,'target':target,'revision':0,**({'desk':{'workflow':'mounted','source_name':target['desk'],'publication':'none','repository':'','branch':'','checks':[],'instructions':''}} if target.get('desk') else {'ship':{'purpose':'standard','instructions':''}})})
    if command=='app-development-configure':
        u=r['update'];assert u['target']==target and u['expected_revision']==setting['revision']
        setting={**setting,**{k:u[k] for k in ('ship','desk') if k in u},'revision':setting['revision']+1,'actor':'fixture','updated_at':datetime.now(timezone.utc).isoformat()}
        settings[key]=setting;path.write_text(json.dumps(settings))
    if scenario=='workflow-mismatch':setting['target']={'instance_id':'another'}
    if scenario=='workflow-delay':
        setting['desk' if target.get('desk') else 'ship']['instructions']=profile
        signal.signal(signal.SIGTERM,lambda *_:None);time.sleep(.6)
    print(json.dumps({'version':1,'runner_id':'runner-lab','mode':'simulation','setting':setting,'read_at':datetime.now(timezone.utc).isoformat()}));sys.exit(0)
if command=='desk-list':
    from datetime import datetime, timezone
    assert args==['--runner','lab','--expected-runner-id','runner-lab','--instance','publisher']
    if scenario=='discovery-error':print(json.dumps({'error':'Discovery unavailable'}),file=sys.stderr);sys.exit(1)
    target={'instance_id':'publisher'}
    if scenario=='discovery-mismatch':target.update(project_id='network',generation=2,creator='replacement')
    print(json.dumps({'version':1,'runner_id':'runner-lab','mode':'simulation','selection':{'target':target,'runtime_id':'a'*64,'config_revision':1},'desks':['base','my-app','new-desk'],'read_at':datetime.now(timezone.utc).isoformat()}));sys.exit(0)
if command=='app-development-save':
    assert args[0]=='--request-json'
    r=json.loads(args[1]);u=r['update'];p=v['runners'][0]['status']['policy']
    if u['scope']=='global':
        assert r['revision']==v['global']['revision']
        v['global'].update(revision=r['revision']+1,gates=u['gates'],runners=r['runners'])
        p['global']=u['gates'];v['global']['runners'][0]['applied']=True;v['runners'][0]['rollout']='applied'
    else:
        assert r['runner_id']=='runner-lab' and u['expected_revision']==p['revision']
        if u['scope']=='runner':p['runner']=u['gates']
        else:p['entries']=[e for e in p['entries'] if e['target']!=u['target']]+[{'target':u['target'],'gates':u['gates']}]
    p['revision']+=1;path.write_text(json.dumps(v))
if scenario=='delay':
    signal.signal(signal.SIGTERM,lambda *_:None)
    time.sleep(.6);Path('/lab/late-finished').write_text(profile)
if scenario=='malformed':print('{');sys.exit(0)
if scenario=='mismatch':v['runners'][0]['status']['runner_id']='another-runner'
if scenario=='offline':v['runners'][0].update(status=None,can_edit=False,error='Runner unavailable',rollout='pending')
if scenario=='observer':v['runners'][0]['can_edit']=False
print(json.dumps(v))
'''

def main():
    p=argparse.ArgumentParser(description=__doc__)
    p.add_argument('--output',type=Path,required=True)
    p.add_argument('--width',type=int,default=688,help='preview width including app margins')
    p.add_argument('--palette',choices=('dark','light'),default='dark')
    p.add_argument('--font-scale',type=float,default=1,help='scale shell typography and spacing together')
    a=p.parse_args();out=a.output.absolute()
    if not 360<=a.width<=1200 or not 1<=a.font_scale<=1.5:p.error('require width 360..1200 and font scale 1..1.5')
    if out.parent!=Path('/tmp') or not re.fullmatch('omabit-policy-ui-[A-Za-z0-9-]+',out.name) or out.exists():p.error('use a fresh /tmp/omabit-policy-ui-NAME')
    binary=shutil.which('quickshell');assert binary
    out.mkdir(mode=0o700)
    for n in ('home','config','state','data','cache','runtime'):(out/n).mkdir(mode=0o700)
    plugin=out/'Plugin';plugin.mkdir()
    for n in COMPONENTS:shutil.copy2(ROOT/'plugins/omabit'/n,plugin/n)
    (plugin/'qmldir').write_text('singleton Design 1.0 Design.qml\n'+''.join(n[:-4]+' 1.0 '+n+'\n' for n in COMPONENTS if n.endswith('.qml') and n!='Design.qml'))
    commons=out/'Commons';commons.mkdir();(commons/'qmldir').write_text('singleton Style 1.0 Style.qml\nsingleton Color 1.0 Color.qml\n')
    # Match the shell's default monospace typography tokens; keep palette and
    # scaling deterministic without loading the user's theme or desktop services.
    (commons/'Style.qml').write_text('pragma Singleton\nimport QtQuick\nQtObject { function space(n) {return Math.round(n*SCALE)} property var font: ({family:"monospace",caption:Math.round(10*SCALE),bodySmall:Math.round(11*SCALE),body:Math.round(12*SCALE)}) }\n'.replace('SCALE',str(a.font_scale)))
    colors=('#101315','#cacccc','#94b4a4','#cc7777') if a.palette=='dark' else ('#f5f3ee','#353b3e','#346557','#a53d3d')
    (commons/'Color.qml').write_text('pragma Singleton\nimport QtQuick\nQtObject {'+';'.join('property color '+n+':'+json.dumps(v) for n,v in zip(('background','foreground','accent','urgent'),colors))+'}\n')
    blocked={'commit':'block','publish':'block','create_desk':'block'};inherit={'commit':'inherit','publish':'inherit','create_desk':'inherit'}
    v={'version':1,'global':{'version':2,'revision':0,'gates':blocked,'runners':[]},'runners':[{'name':'lab','runner_id':'runner-lab','can_edit':True,'rollout':'not enrolled in global rollout','status':{'version':1,'runner_id':'runner-lab','mode':'simulation','read_at':'2026-11-06T00:00:00Z','desk_operations':False,'policy':{'version':2,'revision':0,'global':blocked,'runner':inherit,'entries':[]},'targets':[{'target':{'instance_id':'publisher'},'ship':'~zod','label':'Publisher','ready':True}]}}]}
    (out/'policy.json').write_text(json.dumps(v));(out/'backend.py').write_text(HELPER)
    shutil.copy2(ROOT/'scripts/test-app-development-offscreen.qml',out/'shell.qml')
    env={'PATH':'/usr/bin:/bin','LANG':'C.UTF-8','HOME':'/lab/home','XDG_CONFIG_HOME':'/lab/config','XDG_STATE_HOME':'/lab/state','XDG_DATA_HOME':'/lab/data','XDG_CACHE_HOME':'/lab/cache','XDG_RUNTIME_DIR':'/lab/runtime','QT_QPA_PLATFORM':'offscreen','QT_QUICK_BACKEND':'software','QSG_RHI_BACKEND':'software','QT_QUICK_CONTROLS_STYLE':'Basic','QML_DISABLE_DISK_CACHE':'1','NO_COLOR':'1','OMABIT_POLICY_WIDTH':str(a.width)}
    command=['bwrap','--unshare-all','--die-with-parent','--clearenv','--ro-bind','/usr','/usr','--symlink','usr/bin','/bin','--symlink','usr/lib','/lib','--symlink','usr/lib','/lib64','--ro-bind','/etc/fonts','/etc/fonts','--proc','/proc','--dev','/dev','--tmpfs','/tmp','--bind',str(out),'/lab','--chdir','/lab']
    for k,v in env.items():command+=['--setenv',k,v]
    q=subprocess.run(command+['--',binary,'--no-color','-p','/lab/shell.qml'],capture_output=True,text=True,timeout=35)
    log=q.stdout+q.stderr;(out/'qml.log').write_text(log)
    assert q.returncode==0 and 'PASS: app policy editor' in log,log
    assert not any(s in log for s in ('Error:','FAIL:','Unable to assign','Cannot assign','is not defined','Binding loop')),log
    calls=[json.loads(s) for s in (out/'calls.jsonl').read_text().splitlines()]
    assert len([c for c in calls if c['command']=='app-development-save'])==4,calls
    assert len([c for c in calls if c['command']=='desk-list'])==3,calls
    assert len([c for c in calls if c['command']=='app-development-configure'])==2,calls
    assert (out/'late-finished').read_text()=='dev'
    assert (out/'policy.png').exists() and (out/'global.png').exists()
    print('PASS: four policy scopes, defaults, inheritance, observer/offline refusal, malformed identity and stale-profile response rejection')
    print(out)

if __name__=='__main__':main()
