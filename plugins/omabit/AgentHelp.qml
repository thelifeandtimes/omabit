import QtQuick
import Quickshell.Io
import "Model.js" as Model

Item {
  id:root
  property var service:null
  property var value:null
  property string target:""
  property string error:""
  onErrorChanged:if(error && service && service.showToast)service.showToast(error,"bad")
  property string message:""
  property string operation:""
  property string savedPreferences:""
  property var tracked:[]
  property bool activated:false
  property bool followInstall:false
  property bool refreshPending:false
  property string updateNotice:""
  readonly property string profile:service && service.profileName || "default"
  signal savePreferences(string value)
  property string output:""
  property string errors:""
  property var commandPrefix:["python3","-B",Model.localPath(Qt.resolvedUrl("agent-help.py"))]
  readonly property bool busy:worker.running
  readonly property bool available:!!service && service.activationEnabled && !service.transportStopping
  ReaderLifecycle {service:root.service;process:worker;kind:"agent-help"}
  Component.onCompleted:Qt.callLater(activate)
  function activate() {
    if(!available || activated || busy)return
    activated=true
    if(!savedPreferences)return
    try {
      var stored=JSON.parse(savedPreferences)
      if(stored.version!==1 || stored.profile!==profile || typeof stored.target!=="string" || !Array.isArray(stored.tracked)
          || stored.tracked.length>24 || !stored.tracked.every(function(t){return t && typeof t.target==="string"
          && t.target.startsWith("/") && typeof t.name==="string" && /^[a-f0-9]{64}$/.test(t.pin)}))throw new Error()
      target=stored.target
      tracked=stored.tracked
      if(tracked.length)run("sync",["--tracked-json",JSON.stringify(tracked)])
    }catch(_){updateNotice="Saved skill settings could not be read. Review the destination in Setup."}
  }
  function remember() {
    savePreferences(JSON.stringify({version:1,profile:profile,target:target,tracked:tracked}))
  }
  function following(name) {
    return tracked.find(function(t){return t.target===root.target && t.name===name}) || null
  }
  function follow(row,enabled) {
    var next=tracked.filter(function(t){return t.target!==root.target || t.name!==row.name})
    if(enabled) {
      if(row.state!=="installed" || !row.pin || row.target!==target+"/"+row.name)return
      next.push({target:target,name:row.name,pin:row.pin})
      if(next.length>24 || JSON.stringify(next).length>64000){error="Stop following another skill before adding this destination.";return}
    }
    tracked=next
    remember()
    updateNotice=""
  }
  function syncResult(results) {
    if(!Array.isArray(results) || results.length!==tracked.length)throw new Error("Review managed skills in Setup")
    var paused=0,updated=0
    tracked=tracked.map(function(t,i) {
      var result=results[i]
      if(result.state==="current" && result.pin===t.pin)return t
      if(result.state==="updated" && /^[0-9a-f]{64}$/.test(result.pin)) {
        updated++
        return {target:t.target,name:t.name,pin:result.pin}
      }
      paused++
      return t
    })
    if(updated)remember()
    updateNotice=paused ? "Some installed skills need review. Check their destinations in Setup → Agent Help and skills." : ""
    if(service && service.showToast && (paused || updated))service.showToast(updateNotice || "Updated "+updated+" Omabit skill"+(updated===1 ? "" : "s")+".",paused ? "warn" : "good")
  }
  function run(action,args) {
    if(!available || busy)return false
    error="";message="";output="";errors="";operation=action
    var command=commandPrefix.concat([action])
    if(service.applicationVersion)command.push("--desktop-version",service.applicationVersion)
    if(service.bootstrap && service.bootstrap.active)command.push("--desktop-source",service.bootstrap.active.source_commit)
    if(service.toolsDirectory)command.push("--desktop-tools",Model.localPath(service.toolsDirectory))
    worker.command=command.concat(args || [])
    worker.running=true;return true
  }
  function refresh(){
    if(!activated)activate()
    if(operation==="sync"){refreshPending=true;return false}
    return run("status",target ? ["--target",target] : [])
  }
  function launch(context){return run("launch",["--context-json",JSON.stringify(context)])}
  function install(row,keepUpdated){
    if(busy || !row || row.action==="none")return false
    followInstall=!!keepUpdated
    return run("install",["--target",target,"--skill",row.name,"--review",row.review])
  }
  onAvailableChanged:{
    if(!available){value=null;activated=false;if(worker.running)worker.signal(15)}
    else Qt.callLater(activate)
  }
  Timer {id:deadline;interval:20000;onTriggered:if(worker.running)worker.signal(9)}
  Process {
    id:worker
    onRunningChanged:if(running)deadline.restart();else deadline.stop()
    stdout:SplitParser {splitMarker:"";onRead:function(data){if(root.output.length+data.length>131072){worker.signal(9);return}root.output+=data}}
    stderr:SplitParser {splitMarker:"";onRead:function(data){if(root.errors.length+data.length<=8192)root.errors+=data}}
    onExited:function(code,status) {
      var action=root.operation;root.operation=""
      if(!root.available)return
      if(root.refreshPending){root.refreshPending=false;Qt.callLater(root.refresh)}
      if(code!==0 || status!==0){
        root.error="Could not complete the agent request. Refresh to inspect its current state."
        try{var failure=JSON.parse(root.errors);if(typeof failure.error==="string")root.error=failure.error}catch(_){}
        return
      }
      try {
        var response=JSON.parse(root.output)
        if(!response || response.version!==1)throw new Error("Unsupported agent response")
        if(action==="sync"){
          root.syncResult(response.results)
        }else if(action==="status"){
          var names=response.bundle ? response.bundle.skills : null
          var pair="omabit-operator,omabit-plugin-developer"
          if(typeof response.agent!=="string" || typeof response.target!=="string" || !Array.isArray(names) || (names.join(",")!==pair && names.join(",")!==pair+",omabit-app-developer") || !Array.isArray(response.skills) || response.skills.length>3 || (response.skills.length!==0 && response.skills.length!==names.length) || !response.skills.every(function(row,index){return row && row.name===names[index] && typeof row.target==="string"}))throw new Error("Invalid agent status")
          root.value=response;root.target=response.target
        }else if(action==="install"){
          if(!response.installed || response.installed.state!=="installed")throw new Error("Skill installation needs review")
          root.follow(response.installed,root.followInstall)
          Qt.callLater(function(){root.refresh();root.message="Skill installed. New agent sessions can discover it."})
        }else if(action==="launch"){
          if(typeof response.launched!=="string")throw new Error("Agent launch was not acknowledged")
          root.message="Opened "+response.launched+" with Omabit's bundled instructions."
          if(root.service.showToast)root.service.showToast(root.message)
        }
      }catch(e){root.error=e.message}
    }
  }
}
