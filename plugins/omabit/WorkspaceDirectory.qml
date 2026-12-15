import QtQuick
import Quickshell.Io
import "Model.js" as Model
import "Workspace.js" as Workspace

// One reader for the whole window. Fleet snapshots replace row delegates every
// few seconds, so neither processes nor expansion state may live in a delegate.
Item {
  id: root
  visible: false
  property var service
  property bool watching: false
  property string selectedRunner: ""
  property string selectedProject: ""
  property var expanded: ({})
  property var lists: ({})
  property var readings: ({})
  property var request: null
  property string output: ""
  property bool rejected: false
  readonly property string scope: service ? JSON.stringify(service.themeCommand([])) : ""
  readonly property bool enabledForReads: watching && !!service && service.activationEnabled && !service.transportStopping && service.observing
  readonly property var runners: enabledForReads ? service.connections.filter(function(c) {
    return Workspace.supported(c) && Model.available(c, root.service.now)
  }) : []
  readonly property var targets: {
    var tasks = []
    runners.forEach(function(c) {
      var key = Workspace.runnerKey(c), dashboard = key === root.selectedRunner
      if (!dashboard && !root.expanded[key]) return
      tasks.push({key:key, owner:key, name:c.name, runner:c.runner_id})
      var listing = root.lists[key]
      if (!listing || listing.error) return
      listing.projects.forEach(function(p) {
        var folder = Workspace.folderKey(key,"workspace",p.id)
        var selected = dashboard && p.id === root.selectedProject
        if (!selected && !(root.expanded[key] && root.expanded[folder])) return
        var task = {key:folder, owner:key, name:c.name, runner:c.runner_id, project:p.name, id:p.id, revision:p.revision}
        // A selected dashboard has priority over a background refresh.
        if (selected) tasks.unshift(task)
        else tasks.push(task)
      })
    })
    return tasks
  }
  readonly property string demand: JSON.stringify(targets)
  readonly property string liveRunners: JSON.stringify(runners.map(Workspace.runnerKey))
  onDemandChanged: schedule.restart()
  onSelectedProjectChanged: schedule.restart()
  onLiveRunnersChanged: prune()
  onScopeChanged: {
    lists = ({}); readings = ({}); expanded = ({})
    if (request) request.cancelled = true
    schedule.restart()
  }
  ReaderLifecycle { service:root.service; process:reader; kind:"project-directory" }

  function toggle(key) {
    var next = Object.assign({},expanded)
    if (next[key]) delete next[key]
    else next[key] = true
    expanded = next
    return !!next[key]
  }
  function update(source,key,value) {
    var copy = Object.assign({},source)
    if (value) copy[key] = value
    else delete copy[key]
    return copy
  }
  function prune() {
    var allowed = runners.map(Workspace.runnerKey)
    var next = {}
    for (var key of Object.keys(lists)) if (allowed.indexOf(key)>=0) next[key] = lists[key]
    lists = next
    schedule.restart()
  }
  function refresh(key) {
    var entry = lists[key]
    if (entry) lists = update(lists,key,Object.assign({},entry,{time:0}))
    var next = Object.assign({},readings)
    for (var k of Object.keys(next)) {
      if (next[k].owner === key) next[k] = Object.assign({},next[k],{time:0})
    }
    readings = next
    schedule.restart()
  }
  function refreshAll() {
    for (var key of Object.keys(lists)) refresh(key)
  }
  function cancel() {
    rejected = true
    if (reader.running && !hardStop.running) { reader.signal(15); hardStop.restart() }
  }
  function matches(task) {
    return targets.some(function(t) { return t.key === task.key && t.project === task.project && t.revision === task.revision })
  }
  function poll() {
    // Only retain full observations for the visible dashboard. The sidebar
    // needs a few status fields, never pier paths or manifest login codes.
    var selected = Workspace.folderKey(selectedRunner,"workspace",selectedProject)
    var keep = {}, changed = false
    for (var key of Object.keys(readings)) {
      var entry = readings[key]
      if (!targets.some(function(t) { return t.key === key && t.revision <= entry.revision })) { changed = true; continue }
      if (entry.value && key !== selected) {
        entry = Object.assign({},entry,{value:null})
        changed = true
      }
      keep[key] = entry
    }
    if (changed) readings = keep
    if (request) {
      // Let an ordinary navigation finish its in-flight read. Signalling a
      // helper would make its descendant cleanup uncertain during upgrades.
      if (!matches(request)) request.cancelled = true
      return
    }
    var now = Date.now()
    var due = targets.filter(function(task) {
      var last = task.project ? readings[task.key] : lists[task.key]
      return !last || now < last.time || now-last.time >= 30000 || (task.key===selected && !last.value && !last.error)
    })
    // Refresh membership first so removed projects never inherit a new
    // project's observation just because its display name was reused.
    var task = due.find(function(t) { return !t.project && t.owner===selectedRunner }) || due[0]
    if (task) {
      request = Object.assign({},task)
      output = ""; rejected = false
      var args = ["project",task.project ? "observe" : "list","--runner",task.name,"--expected-runner-id",task.runner]
      if (task.project) args.push("--project",task.project)
      reader.command = service.themeCommand(args)
      deadline.restart()
      reader.running = true
      return
    }
  }
  function finish(success) {
    deadline.stop(); hardStop.stop()
    var task = request, data = output
    request = null; output = ""
    schedule.restart()
    if (!task || !matches(task) || task.cancelled) return
    var entry = {owner:task.owner,time:Date.now(),revision:task.revision,error:""}
    try {
      if (!success || rejected) throw new Error("Request failed")
      var value = JSON.parse(data)
      if (!task.project) {
        entry.projects = Workspace.inventory(value,task.runner)
      } else {
        var item = Workspace.observation(value,task)
        entry.revision = item.revision
        entry.observed = value.observed_at
        if (item.revision > task.revision) {
          var listing = lists[task.owner]
          var projects = listing.projects.map(function(p) {return p.id===item.id ? item : p})
          lists = update(lists,task.owner,Object.assign({},listing,{projects:projects}))
        }
        entry.statuses = {}
        value.state.members.forEach(function(m) {
          entry.statuses[m.config.id] = {ship:m.config.ship, status:Workspace.status(m)}
        })
        if (task.owner === selectedRunner && task.id === selectedProject) entry.value = value
      }
    } catch (_) {
      entry.error = task.project ? "Could not verify this project's current status. Refresh to retry." : "Could not read projects. Refresh to retry."
      entry.projects = []
    }
    if (task.project) readings = update(readings,task.key,entry)
    else lists = update(lists,task.key,entry)
  }
  Timer { id:schedule; interval:30; onTriggered:root.poll() }
  Timer { interval:1000; repeat:true; running:root.targets.length>0; onTriggered:root.poll() }
  Timer { id:deadline; interval:60000; onTriggered:root.cancel() }
  Timer { id:hardStop; interval:5000; onTriggered:if (reader.running) reader.signal(9) }
  Process {
    id:reader
    stdout:SplitParser {
      splitMarker:""
      onRead:function(data) {
        if (root.output.length + data.length > 33554432) root.cancel()
        else root.output += data
      }
    }
    stderr:SplitParser { splitMarker:""; onRead:function(data) {} }
    onExited:function(code,status) { root.finish(code===0 && status===0) }
  }
}
