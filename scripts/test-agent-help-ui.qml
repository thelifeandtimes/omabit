import QtQuick
import Quickshell

Item {
  id:test
  required property var window
  readonly property var service:window.service
  readonly property var agent:service.agentHelp
  property int phase:0
  property bool persistentAgent:false
  property int expectedSkillCount:3
  property double launchedAt:0
  property int ticks:0
  property bool captured:false
  function check(value,message){if(!value)throw new Error(message)}
  function find(o,name){if(o.objectName===name)return o;var kids=o.children||[];for(var i=0;i<kids.length;i++){var found=find(kids[i],name);if(found)return found}return null}
  Timer {
    interval:80;running:true;repeat:true
    onTriggered:{
      try {
        test.check(++test.ticks<(test.persistentAgent ? 450 : 230),"Timed out at phase "+test.phase)
        var a=test.agent,w=test.window
        if(a.busy)return
        test.check(!a.error,a.error)
        if(test.phase===0 && a.value){
          test.check(a.value.agent==="opencode" && a.target==="/data/config/opencode/skills","Default agent or installation directory incorrect")
          test.check(a.value.skills.length===test.expectedSkillCount,"Fixture skill inventory differs")
          var edit=test.find(w.contentItem,"agent-skills-change"),target=test.find(w.contentItem,"agent-skills-target")
          test.check(edit && target && !target.visible,"Skill directory should be read-only until changed")
          edit.clicked();target.text="/data/unreviewed"
          test.check(target.visible && !test.find(w.contentItem,"agent-skill-follow-omabit-operator"),"unreviewed destination exposes installation")
          edit.clicked()
          test.check(!target.visible && target.text===a.target && a.target==="/data/config/opencode/skills","Cancel did not restore the reviewed destination")
          test.phase=1
        }else if(test.phase===1){
          var pending=a.value.skills.filter(function(s){return s.state!=="installed"})
          if(pending.length){
            var mode=pending[0].name==="omabit-operator" ? "follow" : "install"
            test.find(w.contentItem,"agent-skill-"+mode+"-"+pending[0].name).clicked()
          }else{
            var prefs=JSON.parse(test.service.skillSettings)
            test.check(prefs.profile==="preview" && prefs.tracked.length===1 && prefs.tracked[0].name==="omabit-operator","Only the operator should follow updates")
            test.service.activationEnabled=false
            test.service.applicationVersion="99.0.0"
            test.service.toolsDirectory="file:///preview/next/bin"
            a.commandPrefix=["/usr/bin/env","OMABIT_AGENT_FIXTURE_MODE=online","/usr/bin/python3","-B","/preview/next/ui/agent-help.py"]
            test.service.activationEnabled=true
            a.refresh()
            test.phase=2
          }
        }else if(test.phase===2 && a.value){
          test.check(a.tracked.length===1 && !a.updateNotice && a.value.bundle.version==="99.0.0","Reactivation lost the followed receipt")
          test.check(a.value.skills[0].state==="installed" && a.value.skills[0].pin===JSON.parse(test.service.skillSettings).tracked[0].pin,"Followed skill was not upgraded")
          test.check(a.value.skills[1].action==="update","One-time copy was silently replaced")
          test.find(w.contentItem,"agent-skill-stop-omabit-operator").clicked()
          test.check(JSON.parse(test.service.skillSettings).tracked.length===0,"Stop following did not persist")
          test.find(w.contentItem,"agent-skill-follow-omabit-operator").clicked()
          test.check(JSON.parse(test.service.skillSettings).tracked.length===1,"Already installed skill cannot opt in")
          test.find(w.contentItem,"agent-help-launch").clicked();test.phase=3
        }else if(test.phase===3 && a.message.indexOf("Opened opencode")===0){
          a.commandPrefix=["/usr/bin/env","OMABIT_AGENT_FIXTURE_MODE=offline","/usr/bin/python3","-B","/preview/next/ui/agent-help.py"]
          test.service.remoteMode="offline";a.refresh();test.phase=4
        }else if(test.phase===4 && a.value.agent===""){
          test.check(a.value.problem.indexOf("Defaults")>=0,"No-default guidance missing")
          test.check(!test.find(w.contentItem,"agent-help-launch").enabled,"Launch enabled without an agent")
          w.contentItem.grabToImage(function(result){test.captured=result.saveToFile("/data/state/agent-no-default.png")})
          test.phase=5
        }else if(test.phase===5 && test.captured){
          a.commandPrefix=["/usr/bin/env","OMABIT_AGENT_FIXTURE_MODE=online","/usr/bin/python3","-B","/preview/next/ui/agent-help.py"]
          test.service.remoteMode="online";a.refresh();test.phase=6
        }else if(test.phase===6 && a.value.agent==="opencode"){
          test.service.remoteSetup={id:"11111111111111111111111111111111",phase:"failed",message:"Fixture failure",options:{host:"fixture-only"},busy:false}
          w.setupPane.mode="remote";test.phase=7
        }else if(test.phase===7){
          var help=test.find(w.contentItem,"remote-setup-agent-help");test.check(help.visible && help.enabled,"Failed setup has no Agent Help")
          help.clicked();test.phase=8
        }else if(test.phase===8 && a.message.indexOf("Opened opencode")===0){
          w.setupPane.mode="agent";w.width=900;test.launchedAt=Date.now();test.phase=9
        }else if(test.phase===9 && a.value){
          test.captured=false;w.contentItem.grabToImage(function(result){test.captured=result.saveToFile("/data/state/agent-skills.png")});test.phase=10
        }else if(test.phase===10 && test.captured && test.persistentAgent){
          test.service.activationEnabled=false;w.visible=false;test.phase=11
        }else if(test.phase===10 && test.captured || test.phase===11 && Date.now()-test.launchedAt>22000){console.log("PASS: agent help uses the default launcher, preserves the profile, installs all complete skills and explains no default");Qt.quit()}
      }catch(e){console.error("FAIL: "+e.message+" "+e.stack);Qt.exit(1)}
    }
  }
}
