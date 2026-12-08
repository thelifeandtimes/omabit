import QtQuick
import Quickshell.Io
import "Model.js" as Model

Item {
  id: root
  property var service: null
  property bool active: false
  property var connection: null
  property string project: ""
  property var projects: []
  property var observation: null
  property string error: ""
  property string requestID: ""
  property string action: ""
  property string output: ""
  property string errors: ""
  property int generation: 0
  property int requestGeneration: -1
  property bool pending: false
  property bool refreshPending: false
  readonly property bool busy: pending || helper.running
  readonly property bool available: active && !!service && service.activationEnabled && !service.transportStopping && !!connection && Model.hasFeature(connection,"project-workspaces-v1") && connection.access_role === "operator"
  readonly property string runnerKey: connection ? connection.runner_id+"/"+connection.name : ""
  onRunnerKeyChanged: {projects=[];project=""}
  readonly property string binding: JSON.stringify([service ? service.themeCommand([]) : [],connection ? connection.name : "",connection ? connection.runner_id : "",project])
  ReaderLifecycle {service:root.service;process:helper;kind:"project-workspace"}
  onBindingChanged: invalidate()
  onAvailableChanged: invalidate()
  function invalidate() {
    generation++;observation=null;error="";refreshPending=available
    periodic.stop()
    if(helper.running){helper.signal(15);hardStop.restart()}
    debounce.restart()
  }
  function run(kind,extra) {
    if(!available || busy)return false
    requestGeneration=generation;action=kind;output="";errors="";error="";pending=true;periodic.stop()
    var args=["project",kind,"--runner",connection.name,"--expected-runner-id",connection.runner_id]
    if(kind!=="list")args=args.concat(["--project",project])
    helper.command=service.themeCommand(args.concat(extra || []));deadline.restart();helper.running=true;return true
  }
  function refresh() {refreshPending=false;return run(project ? "observe" : "list",[])}
  function list() {project="";projects=[];if(!busy)return run("list",[]);refreshPending=true;return false}
  function budgets(memory,cpu,disk) {
    if(!observation || busy || ![memory,cpu,disk].every(function(n){return isFinite(n) && n>=0}))return false
    requestID=Model.requestId()
    return run("budget",["--revision",String(observation.state.revision),"--request-id",requestID,"--budget-memory-gib",String(memory),"--budget-cpu-cores",String(cpu),"--budget-disk-gib",String(disk)])
  }
  function help(work) {
    if(!observation || !service)return false
    var s=observation.state
    var snapshot={observed_at:observation.observed_at,usage:observation.usage,budgets:s.manifest.budgets,alerts:observation.alerts.slice(0,16),network_id:s.network_id || "",generation:s.generation,based_on:s.based_on || "",member_count:s.members.length,checkpoint_count:s.checkpoints.length,pill_count:Object.keys(s.pills).length,repositories:s.manifest.repositories || [],members:s.members.slice(0,8).map(function(m){return {id:m.config.id,ship:m.config.ship,state:m.state,loom:m.config.loom,native_control:m.config.native_control,memory_gib:m.config.memory_gib,cpu_cores:m.config.cpu_cores,memory_bytes:m.memory_bytes,cpu_usage:m.cpu_cores,runtime_image:m.image_id || ""}}),checkpoints:s.checkpoints.slice(0,8).map(function(c){return {name:c.name,created_at:c.created_at,members:c.members.length}}),pills:Object.keys(s.pills).slice(0,8).map(function(k){return {name:k,sha256:s.pills[k].sha256,kind:s.pills[k].kind}})}
    // Full inventories remain available through the pinned read command.
    if(JSON.stringify(snapshot).length>20000)snapshot={observed_at:observation.observed_at,member_count:s.members.length,checkpoint_count:s.checkpoints.length,note:"Read full project observation with the supplied command."}
    return service.requestAgentHelp(work ? "project-work" : "project-explain",{runner_name:connection.name,runner_id:connection.runner_id,project:project,project_id:s.id,revision:s.revision,snapshot:snapshot})
  }
  function finish(code,status) {
    deadline.stop();hardStop.stop();pending=false
    if(requestGeneration!==generation || !available){if(refreshPending)debounce.restart();return}
    periodic.restart()
    if(code!==0 || status!==0){error=action==="budget" ? "Budget update was not confirmed. Read operation "+requestID+" before retrying." : "Project observation is unavailable. Refresh to retry.";return}
    try {
      if(action==="list") {
        var rows=JSON.parse(output)
        if(!Array.isArray(rows) || !rows.every(function(s){return s && s.format===1 && s.runner_id===connection.runner_id && s.manifest && typeof s.manifest.project==="string"}))throw new Error("Invalid project inventory")
        projects=rows.filter(function(s){return !s.deleted})
        if(projects.length)project=projects[0].manifest.project
      } else if(action==="observe") {
        var v=JSON.parse(output)
        if(!v || !v.state || v.state.format!==1 || v.state.runner_id!==connection.runner_id || v.state.manifest.project!==project || !Array.isArray(v.state.members) || !Array.isArray(v.state.checkpoints) || !v.usage || !Array.isArray(v.alerts))throw new Error("Invalid project observation")
        observation=v
      } else {refreshPending=true;debounce.restart()}
    } catch(e){error=e.message}
  }
  Timer {id:debounce;interval:150;onTriggered:if(root.refreshPending && root.available && !root.busy)root.refresh()}
  Timer {id:periodic;interval:30000;onTriggered:root.refresh()}
  Timer {id:deadline;interval:60000;onTriggered:if(helper.running){helper.signal(15);hardStop.restart()}}
  Timer {id:hardStop;interval:5000;onTriggered:if(helper.running)helper.signal(9)}
  Process {
    id:helper
    stdout:SplitParser {splitMarker:"";onRead:function(data){if(root.output.length+data.length>33554432)helper.signal(9);else root.output+=data}}
    stderr:SplitParser {splitMarker:"";onRead:function(data){if(root.errors.length+data.length<=8192)root.errors+=data}}
    onExited:function(code,status){root.finish(code,status)}
  }
}
