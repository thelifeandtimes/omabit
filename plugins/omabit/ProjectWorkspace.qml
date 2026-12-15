import QtQuick
import Quickshell.Io
import "Model.js" as Model
import "Workspace.js" as Workspace

Item {
  id: root
  property var service: null
  property bool active: false
  property bool watching: active
  property var connection: null
  property string requestedID: ""
  property string requestID: ""
  property string submittedKey: ""
  property string submissionError: ""
  readonly property alias directory: directory
  readonly property string runnerKey: Workspace.runnerKey(connection)
  readonly property var listing: directory.lists[runnerKey] || null
  readonly property var projects: listing ? listing.projects : []
  readonly property var selected: requestedID ? projects.find(function(p) { return p.id===root.requestedID }) || null : projects[0] || null
  readonly property string project: selected ? selected.name : ""
  readonly property string projectKey: selected ? Workspace.folderKey(runnerKey,"workspace",selected.id) : ""
  readonly property var reading: directory.readings[projectKey] || null
  readonly property bool available: active && directory.enabledForReads && Workspace.supported(connection) && Model.available(connection,service.now)
  readonly property bool stale: !!(available && reading && reading.value && !Workspace.fresh(reading.observed,service.now))
  readonly property var observation: available && !stale && reading && reading.value && selected && reading.revision >= selected.revision ? reading.value : null
  readonly property bool saving: !!requestID
  readonly property bool busy: saving || (available && (!listing || (!!selected && !reading)
      || (!!directory.request && [runnerKey,projectKey].indexOf(directory.request.key)>=0)))
  readonly property string error: !active || !service || service.transportStopping || !service.activationEnabled ? "" : !available && connection ? "The selected runner is unavailable."
    : submissionError || (listing && listing.error) || (reading && reading.error) || (stale ? "Project status is stale. Refresh to retry." : "")
      || (listing && requestedID && !selected ? "The selected project is no longer available. Choose another project." : "")
  signal saved()
  WorkspaceDirectory {
    id: directory
    service: root.service
    watching: root.watching
    selectedRunner: root.active ? root.runnerKey : ""
    selectedProject: root.active && root.selected ? root.selected.id : ""
  }
  function refresh() { directory.refresh(runnerKey) }

  // A budget submission is independent of the view. Changing selection must
  // neither interrupt it nor apply its result to a different project.
  ReaderLifecycle {service:root.service;process:helper;kind:"project-workspace"}
  onProjectKeyChanged: submissionError=""
  function budgets(memory,cpu,disk) {
    if (!observation || observation.state.recovery_required || busy || ![memory,cpu,disk].every(function(n){return isFinite(n) && n>=0})) return false
    requestID=Model.requestId()
    submittedKey=projectKey
    submissionError=""
    helper.command=service.themeCommand(["project","budget","--runner",connection.name,"--expected-runner-id",connection.runner_id,
      "--project",project,"--revision",String(observation.state.revision),"--request-id",requestID,
      "--budget-memory-gib",String(memory),"--budget-cpu-cores",String(cpu),"--budget-disk-gib",String(disk)])
    deadline.restart()
    helper.running=true
    return true
  }
  function help(work) {
    if(!observation || !service)return false
    return service.requestAgentHelp(work ? "project-work" : "project-explain",Workspace.helpContext(connection,observation))
  }
  Timer {id:deadline;interval:60000;onTriggered:if(helper.running){helper.signal(15);hardStop.restart()}}
  Timer {id:hardStop;interval:5000;onTriggered:if(helper.running)helper.signal(9)}
  Process {
    id:helper
    stdout:SplitParser {splitMarker:"";onRead:function(data){}}
    stderr:SplitParser {splitMarker:"";onRead:function(data){}}
    onExited:function(code,status) {
      deadline.stop();hardStop.stop()
      var message = code===0 && status===0 ? "" : "Budget update was not confirmed. Read operation "+root.requestID+" before retrying."
      root.requestID=""
      if (message && root.service.showToast) root.service.showToast(message,"bad")
      if (root.submittedKey===root.projectKey) {
        root.submissionError=message
        if (!message) root.saved()
        root.refresh()
      }
    }
  }
}
