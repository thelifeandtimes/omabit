import QtQuick
import QtQuick.Window
import QtQuick.Controls as Controls
import QtQuick.Layouts
import Quickshell
import qs.Commons
import "Model.js" as Model
import "Display.js" as Display
import "Workspace.js" as Workspace

Window {
  id: root
  // The service is a parentless Item, not a visual window. Do not wait for an
  // inferred parent window to become visible when loaded as an Omarchy plugin.
  transientParent: null
  required property var service
  property string selectedKey: ""
  property string page: "overview"
  property bool technical: false
  property bool pierActions: false
  property bool epochsExpanded: false
  readonly property var memorySamples: selected ? service.memoryHistory[selected.key] || [] : []
  readonly property var cpuSamples: selected ? service.cpuHistory[selected.key] || [] : []
  property var revealTarget: null
  property Component headerAccessory: null
  readonly property alias maintenancePane: maintenance
  readonly property alias activityPane: activity
  readonly property alias setupPane: windowSetup
  readonly property alias shipRoutesPane: shipRoutes
  readonly property alias projectWorkspacePane: projects
  readonly property var fleet: service ? Model.fleet(service.connections) : []
  readonly property string fleetCountText: {
    var count = fleet.length, complete = true
    service.connections.filter(Workspace.supported).forEach(function(c) {
      var list = projects.controller.directory.lists[Workspace.runnerKey(c)]
      if (!list || list.error) complete = false
      else list.projects.forEach(function(p) { count += p.ships.length })
    })
    var n = service.connections.length
    var ships=complete ? Display.count(count,"ship") : count ? count+" listed" : "Ship count pending"
    return ships+" · "+Display.count(n,"runner")
  }
  readonly property var selected: fleet.filter(function(s) { return s.key === root.selectedKey })[0] || (!selectedKey && fleet.length ? fleet[0] : null)
  readonly property var connection: selected ? selected.connection : null
  readonly property var instance: selected ? selected.instance : null
  readonly property var status: instance ? Model.shipStatus(connection,instance,service.now,service.observing) : ({label:"Select a ship",tone:"muted",detail:""})
  readonly property var runningLoom: service && service.observing && Model.available(connection,service.now)
    && instance && instance.observed_state === "running" && Model.fresh(instance.observed_at,service.now,30000)
    && (!instance.runtime_status || instance.runtime_status.running !== false) ? Model.runtimeLoom(instance) : null
  readonly property var resources: Model.resourceView(connection,instance,service.now,service.observing)
  readonly property var sample: resources.sample
  readonly property var cpu: Model.cpuView(connection,instance,service.now,service.observing)
  readonly property var epochs: Model.epochDisplay(instance,service ? service.now : Date.now())
  readonly property var roll: Model.lastRoll(instance)
  component MaintenanceRecord: Readout {
    required property var report
    width:parent.width;secondary:true;caption:true
    value:!report ? "" : "Last "+report.kind+" · "+(report.finished_at ? Model.humanTime(report.finished_at,root.service.now) : "unfinished")
      +"\nPier logical size · "+Display.bytes(report.before_pier_bytes)+" → "+(report.finished_at ? Display.bytes(report.after_pier_bytes) : "pending")
      +(report.created_epoch ? " · new epoch" : "")
      +(report.wait ? "\n"+Model.maintenanceWaitText(report.wait,root.service.now) : "")
    hint:Model.maintenanceText(report,root.service.now)
  }
  readonly property bool shipPage: page === "overview" || page === "maintenance" || page === "urls" || page === "recordings"
  title: "Omabit"+(service && service.profileName!=="default" ? " · "+service.profileName.toUpperCase() : "")+" · Monitor & maintenance"
  color: Design.background
  width: Style.space(1100)
  height: Style.space(770)
  minimumWidth: Style.space(780)
  minimumHeight: Style.space(540)
  readonly property bool watching: visible && visibility !== Window.Minimized
  readonly property bool fullscreen: visibility === Window.FullScreen
  visible: false
  function present() { activation.activate() }
  WindowActivation {
    id: activation
    targetWindow: root
    onFailed: if (root.service) root.service.lastError = "Could not focus the monitor window. Try opening it again."
  }
  function selectManagedShip(key) {
    selectedKey = key
    if (!shipPage) page = "overview"
  }
  function showWorkspace(connection, id, member) {
    projects.select(connection, id, member)
    page = "projects"
    bodyScroll.contentY = 0
  }
  function agentHelp() {
    if (page === "projects" && (projects.controller.selected || projects.selection.id)) return projects.controller.help(false)
    return service.requestAgentHelp(page==="setup" && windowSetup.mode==="development" ? "app-development" : "general")
  }
  onVisibleChanged: if (!visible) maintenance.clearReview()
  onSelectedKeyChanged: { technical = false; pierActions=false; epochsExpanded=false; bodyScroll.contentY = 0; revealTimer.stop(); revealTarget=null;if(service && typeof service.saveDesktopView==="function")service.saveDesktopView() }
  onPageChanged: { bodyScroll.contentY = 0; revealTimer.stop(); revealTarget=null;if(service && typeof service.saveDesktopView==="function")service.saveDesktopView() }
  function revealItem(item) {
    revealTarget=item; revealTimer.restart()
  }
  Timer {
    id: revealTimer
    interval: 50
    onTriggered: {
      // Let positioners finish the new section's layout before clamping scroll.
      var item=root.revealTarget
      if (item && item.visible) bodyScroll.contentY=Math.max(0,Math.min(item.mapToItem(body,0,0).y,bodyScroll.contentHeight-bodyScroll.height))
      root.revealTarget=null
    }
  }
  FocusScope {
    objectName: "monitor-content"
    anchors.fill: parent; focus: true
    Keys.onEscapePressed: root.visible = false
    Toast { objectName:"monitor-action-progress";service: root.service; anchors.horizontalCenter: parent.horizontalCenter; anchors.top: parent.top; anchors.topMargin: Style.space(74) }
    ColumnLayout {
      anchors.fill: parent; spacing: 0
      Rectangle {
        Layout.fillWidth: true; implicitHeight: Style.space(68); color: Design.surface
        RowLayout {
          anchors.fill: parent; anchors.leftMargin: Style.space(24); anchors.rightMargin: Style.space(24); spacing: Style.space(18)
          Column {
            Layout.fillWidth:true; Layout.minimumWidth:0; spacing:Style.space(2)
            Readout {
              width:parent.width;wrapMode:Text.NoWrap;elide:Text.ElideRight
              value:"omabit"+(root.service && root.service.profileName!=="default" ? " · "+root.service.profileName.toUpperCase() : "")
              font.pixelSize:Style.space(23);font.bold:true;font.letterSpacing:-1
            }
            Readout {
              objectName:"monitor-version";width:parent.width;wrapMode:Text.NoWrap;elide:Text.ElideRight
              value:root.service ? root.service.applicationVersion+" · "+root.service.releaseLabel : "Loading"
              caption:true;secondary:true
            }
          }
          ActionButton {
            objectName:"monitor-agent-help";compact:true;text:"Agent Help"
            readonly property bool projectHelp:root.page==="projects" && !!(projects.controller.selected || projects.selection.id)
            hint:projectHelp ? (projects.controller.observation ? "Explain this project's deployment" : "Waiting for a current project observation") : "Open your default Omarchy agent with the relevant Omabit instructions"
            enabled:!!root.service && !!root.service.agentHelp && !root.service.agentHelp.busy && (!projectHelp || !!projects.controller.observation)
            onClicked:root.agentHelp()
          }
          Loader { visible:!!root.headerAccessory;sourceComponent:root.headerAccessory }
          ActionButton { objectName: "monitor-refresh"; text: "↻"; quiet: true; hint: "Refresh runner observations"; enabled: !root.service.busy; onClicked: { root.service.refresh(); projects.controller.directory.refreshAll() } }
          ActionButton { text: "×"; quiet: true; hint: "Close monitoring window"; onClicked: root.visible = false }
        }
      }
      Rectangle { Layout.fillWidth: true; height: 1; color: Design.line }
      RowLayout {
        Layout.fillWidth: true; Layout.fillHeight: true; spacing: 0
        Rectangle {
          Layout.fillHeight: true; Layout.preferredWidth: Style.space(235); color: Design.surface
          ColumnLayout {
            anchors.fill: parent; anchors.margins: Style.space(16); spacing: Style.space(10)
            Label { text: "FLEET"; caption: true; secondary: true; font.letterSpacing: 2 }
            Controls.ScrollView {
              Layout.fillWidth: true; Layout.fillHeight: true; clip: true
              Controls.ScrollBar.horizontal.policy: Controls.ScrollBar.AlwaysOff
              Column {
                width: parent.width; spacing: Style.space(16)
                Repeater {
                  // Compute groups before QML converts delegate data into model roles. A
                  // later-added project inventory must invalidate the group list too.
                  model: root.service.connections.map(function(c){return {connection:c,groups:Model.shipGroups(c)}})
                  Column {
                    id: navRunner
                    required property var modelData
                    // Read the original arrays. Qt converts arrays nested in a
                    // delegate's modelData into roles on some Qt versions.
                    readonly property var connection: root.service.connections.find(function(c) {
                      return c.name===navRunner.modelData.connection.name && c.runner_id===navRunner.modelData.connection.runner_id
                    }) || modelData.connection
                    width: Style.space(203); spacing: Style.space(6)
                    Readout { width: parent.width; value: Model.runnerTitle(navRunner.connection,root.service.runnerPreferences).toUpperCase(); secondary: true; caption: true; elide: Text.ElideRight; wrapMode: Text.NoWrap }
                    Repeater {
                      objectName: "nav-groups-"+navRunner.connection.runner_id
                      model: navRunner.modelData.groups.filter(function(g) { return !g.project })
                      Column {
                        id: navGroup
                        required property var modelData
                        width: parent.width; spacing: Style.space(5)
                        Label { width: parent.width; text: navGroup.modelData.type; caption: true; secondary: true }
                        Repeater {
                          model: navGroup.modelData.ships
                          FleetShipButton {
                            required property var modelData
                            readonly property string key: navRunner.connection.runner_id + "/" + modelData.id
                            ship: modelData
                            statusInfo: Model.shipStatus(navRunner.connection,ship,root.service.now,root.service.observing)
                            selectedInView: root.shipPage && !!root.selected && root.selected.key === key
                            onClicked: root.selectManagedShip(key)
                          }
                        }
                      }
                    }
                    ProjectTree {
                      width: parent.width
                      monitor: root
                      connection: navRunner.connection
                      reservations: navRunner.modelData.groups.filter(function(g) { return !!g.project })
                    }
                  }
                }
              }
            }
            Rectangle { Layout.fillWidth: true; height: 1; color: Design.line }
            ActionButton { Layout.fillWidth: true; text: "Activity feed"; primary: root.page === "activity"; onClicked: { root.page = "activity"; activity.runnerFilter = ""; activity.shipFilter = "" } }
            ActionButton {objectName:"monitor-projects";Layout.fillWidth:true;text:"Projects";primary:root.page==="projects";onClicked:root.page="projects"}
            ActionButton { objectName: "monitor-setup"; Layout.fillWidth: true; text: "Setup"; primary: root.page === "setup"; onClicked: { root.page = "setup"; if(root.service.firstRun) windowSetup.mode="local" } }
            Label { objectName:"fleet-count";Layout.fillWidth:true;text:root.fleetCountText;secondary:true;caption:true }
          }
        }
        Rectangle { Layout.fillHeight: true; width: 1; color: Design.line }
        Flickable {
          id: bodyScroll
          objectName: "monitor-scroll"
          Layout.fillWidth: true; Layout.fillHeight: true
          contentWidth: width; contentHeight: body.implicitHeight + Style.space(48)
          clip: true; boundsBehavior: Flickable.StopAtBounds
          Controls.ScrollBar.vertical: Controls.ScrollBar {}
          Column {
            id: body
            x: (bodyScroll.width - width) / 2; y: Style.space(24); width: Math.min(bodyScroll.width - Style.space(48), Style.space(1150)); spacing: Style.space(20)
            ProjectWorkspacePane {id:projects;onInspectMember:function(memberID){root.showWorkspace(connection,controller.selected.id,memberID)};width:parent.width;visible:root.page==="projects";watching:root.watching;active:root.watching && visible;service:root.service}
            Column {
              width: parent.width; spacing: Style.space(14); visible: root.shipPage && !!root.instance
              Column {
                width: parent.width
                spacing: Style.space(10)
                ShipContext { objectName: "monitor-ship-context"; width: parent.width; host: root.connection ? Model.runnerTitle(root.connection,root.service.runnerPreferences) : ""; instanceName: root.instance ? root.instance.id : ""; status: root.status.label; annotation: root.runningLoom ? root.runningLoom.label.replace(" Loom"," loom") : ""; tone: root.status.tone; hint: root.status.detail+(root.runningLoom ? "\n"+root.runningLoom.hint : "") }
                ShipName { objectName: "monitor-ship-name"; width: parent.width; instance: root.instance; compact:true; font.pixelSize: Style.space(30); font.bold: true }
                Flow {
                  width: parent.width; spacing: Style.space(8)
                ActionButton { objectName: "ship-start"; readonly property string pending: root.service.lifecycleKind(root.connection,root.instance); text: pending==="start" ? "Starting…" : "▶ Start"; enabled: !pending && root.service.observing && !root.service.busy && Model.canOperate(root.connection,root.instance,"start",root.service.now); onClicked: root.service.operate(root.connection,root.instance,"start") }
                ActionButton { objectName: "ship-stop"; readonly property string pending: root.service.lifecycleKind(root.connection,root.instance); text: pending==="stop" ? "Stopping…" : "■ Stop"; enabled: !pending && root.service.observing && !root.service.busy && Model.canOperate(root.connection,root.instance,"stop",root.service.now); onClicked: root.service.operate(root.connection,root.instance,"stop") }
                CopyCodeButton { objectName: "monitor-copy-code"; service: root.service; runnerID: root.connection ? root.connection.runner_id : ""; connectionName: root.connection ? root.connection.name : ""; instanceID: root.instance ? root.instance.id : "" }
                ActionButton { objectName: "monitor-open-ship"; text: "Open ship ↗"; hint: "Open this ship when startup and health checks complete"; enabled: root.service.observing && Model.shipLive(root.connection,root.instance,root.service.now) && !!Model.shipURL(root.connection,root.instance,root.service.registrations,root.service.runnerPreferences); onClicked: root.service.openShip(root.connection,root.instance) }
                }
              }
              ConnectivityStatus { width:parent.width;service:root.service;connection:root.connection;instance:root.instance }
              Flow {
                width:parent.width;spacing:Style.space(6)
                ActionButton { compact:true; text: "Overview"; primary: root.page === "overview"; onClicked: root.page = "overview" }
                ActionButton { objectName: "ship-urls-tab"; compact:true; text: "Ship URLs"; primary: root.page === "urls"; onClicked: root.page = "urls" }
                ActionButton {objectName:"recordings-tab";compact:true;text:"Recordings";primary:root.page==="recordings";onClicked:root.page="recordings"}
                ActionButton { compact:true; text: "Maintenance"; primary: root.page === "maintenance"; onClicked: root.page = "maintenance" }
                ActionButton { compact:true; text: "Ship activity ↗"; quiet: true; onClicked: { activity.runnerFilter = root.connection.runner_id; activity.shipFilter = root.selected.key; root.page = "activity" } }
              }
              RecordingsPane {width:parent.width;visible:root.page==="recordings";active:root.visible && root.visibility!==Window.Minimized && visible;service:root.service;connection:root.connection;instance:root.instance}
              Column {
                width: parent.width; spacing: Style.space(16); visible: root.page === "overview"
                GridLayout {
                  width:parent.width;columns:3;columnSpacing:Style.space(10)
                  visible:!root.resources.inactive
                  Metric {
                    objectName:"container-memory";label:"Container RAM"
                    value:root.sample ? Display.bytes(root.sample.value) : root.resources.value
                    note:root.sample ? "of "+Display.bytes(root.sample.limit) : root.resources.note
                    ratio:root.sample && root.sample.limit ? root.sample.value/root.sample.limit : -1
                  }
                  Metric {
                    label:"CPU";value:root.cpu.value;note:root.cpu.sample ? "of "+root.cpu.sample.limit+"%" : root.cpu.note
                    explanation:root.cpu.note
                    ratio:root.cpu.sample && root.cpu.sample.limit ? root.cpu.sample.value/root.cpu.sample.limit : -1
                  }
                  Metric {
                    label:"Tasks"
                    value:root.sample && root.instance.resources.pids_current!==undefined ? String(root.instance.resources.pids_current) : "—"
                    note:"Processes + threads"
                  }
                }
                RuntimePane { width:parent.width;service:root.service;connection:root.connection;instance:root.instance;active:root.visible&&root.visibility!==Window.Minimized&&root.page==="overview" }
                GridLayout {
                  width:parent.width;columns:width>=Style.space(750)?2:1
                  columnSpacing:Style.space(12);rowSpacing:Style.space(12)
                  visible:root.cpuSamples.length>0 || root.memorySamples.length>0
                  Card {
                    objectName: "cpu-chart-card"; visible:root.cpuSamples.length>0
                    Layout.fillWidth:true;Layout.minimumWidth:0;Layout.preferredWidth:1;Layout.fillHeight:true; implicitHeight: cpuBody.implicitHeight + Style.space(32)
                    Column {
                      id: cpuBody
                      anchors.left: parent.left; anchors.right: parent.right; anchors.top: parent.top; anchors.margins: Style.space(16); spacing: Style.space(10)
                      RowLayout { width: parent.width
                        CardTitle { text: "Container CPU"; Layout.fillWidth: true }
                        StatusBadge { objectName: "container-cpu-value"; text: root.cpu.inactive ? "History" : root.cpu.value; tone: root.cpu.sample ? "good" : "muted" }
                      }
                      ResourceChart { objectName: "cpu-chart"; width: parent.width; metric: "cpu"; samples: root.cpuSamples; emptyText: root.cpu.inactive ? root.cpu.note : "Collecting CPU samples…" }
                      Label { width: parent.width; text: root.cpu.note; secondary: true; caption: true }
                    }
                  }
                  Card {
                    objectName: "memory-chart-card"; visible:root.memorySamples.length>0
                    Layout.fillWidth:true;Layout.minimumWidth:0;Layout.preferredWidth:1;Layout.fillHeight:true; implicitHeight: ram.implicitHeight + Style.space(32)
                    Column {
                      id: ram
                      anchors.left: parent.left; anchors.right: parent.right; anchors.top: parent.top; anchors.margins: Style.space(16); spacing: Style.space(10)
                      RowLayout { width: parent.width
                        CardTitle { text: "Container RAM"; Layout.fillWidth: true }
                        StatusBadge { text: root.resources.inactive ? "History" : root.sample ? "Live" : "No fresh sample"; tone: root.sample ? "good" : "muted" }
                      }
                      ResourceChart { objectName: "memory-chart"; width: parent.width; samples: root.memorySamples; emptyText: root.resources.inactive ? root.resources.note : "Collecting memory samples…" }
                      Label { width: parent.width; text: "Includes cache and kernel memory. Loom use is separate."; secondary: true; caption: true }
                    }
                  }
                }
                RoutineCard { width: parent.width; visible: root.instance && !!root.instance.schedule; service: root.service; connection: root.connection; instance: root.instance; onEditRequested: { root.page="maintenance"; maintenance.section="routine"; Qt.callLater(function(){maintenance.routinePane.edit()}) } }
                Card {
                  width: parent.width; implicitHeight: epochBody.implicitHeight + Style.space(32)
                  Column {
                    id: epochBody
                    anchors.left: parent.left; anchors.right: parent.right; anchors.top: parent.top; anchors.margins: Style.space(16); spacing: Style.space(12)
                    RowLayout { width: parent.width
                      CardTitle { text: root.epochs.entries.length ? Display.count(root.epochs.entries.length,"retained epoch") : "Epoch history"; Layout.fillWidth: true; Layout.minimumWidth:0 }
                      ActionButton {
                        text:"Manage retention →";compact:true;quiet:true
                        onClicked:{root.page="maintenance";maintenance.section="manual"}
                      }
                    }
                    Readout {
                      width:parent.width;visible:!!root.roll;secondary:true
                      text:root.roll ? "Last roll · "+Model.humanTime(root.roll.finished_at,root.service.now) : ""
                      hint:root.roll && root.roll.created_epoch ? Model.epochHint(root.instance,root.roll.created_epoch,root.service.now) : ""
                    }
                    Label {
                      readonly property var report:root.instance && root.instance.pruning
                      readonly property bool uncertain:!!report && (report.uncertain || !report.finished_at)
                      width:parent.width;visible:!!report;color:uncertain ? Design.warning : Design.muted
                      text:!report ? "" : uncertain ? "Prune incomplete · review required" : "Last prune · "+Model.humanTime(report.finished_at,root.service.now)+" · removed "+Display.count((report.removed_epochs || []).length,"epoch")
                    }
                    Label { width: parent.width; visible: root.epochs.entries.length === 0; text: "Inspect a stopped pier to see its epoch inventory."; secondary: true }
                    Label {
                      width:parent.width;visible:!!root.epochs.time;secondary:true;caption:true
                      text:root.epochs.time ? root.epochs.label+" · "+Model.humanTime(root.epochs.time,root.service.now)
                        +(root.epochs.measured ? "" : "\nInspect the stopped ship for a fresh inventory.") : ""
                    }
                    ActionButton {
                      objectName:"epoch-list-toggle";visible:root.epochs.entries.length>0;compact:true;quiet:true
                      text:root.epochsExpanded ? "Hide epochs −" : "Show epochs +"
                      onClicked:root.epochsExpanded=!root.epochsExpanded
                    }
                    Flow {
                      width: parent.width; spacing: Style.space(6)
                      visible:root.epochsExpanded
                      Repeater {
                        model: root.epochsExpanded ? root.epochs.entries : []
                        Rectangle {
                          required property int index
                          required property var modelData
                          width: epochBody.width < Style.space(480) ? epochBody.width : (epochBody.width-Style.space(6))/2
                          height: epochTile.implicitHeight + Style.space(24); radius: Style.space(6)
                          color: Design.fade(modelData.protected ? Design.success : Design.accent,0.09)
                          border.color: Design.fade(modelData.protected ? Design.success : Design.accent,0.25)
                          Column { id: epochTile; anchors.centerIn: parent; width: parent.width - Style.space(24); spacing: Style.space(6)
                            Readout {
                              width:parent.width;font.bold:true
                              text:Model.epochLabel(index,root.epochs.entries.length)
                              hint:Model.epochHint(root.instance,modelData.name,root.service.now)
                            }
                            Label {
                              width:parent.width;caption:true;secondary:true
                              text:Model.epochDate(root.instance,modelData.name,root.service.now)
                              visible:text!=="Creation time not recorded"
                            }
                            Label { width: parent.width; text: (modelData.protected ? "PROTECTED" : "RETAINED") + (root.epochs.measured ? " · " + Display.bytes(modelData.logical_bytes) : ""); caption: true; color: modelData.protected ? Design.success : Design.muted }
                          }
                        }
                      }
                    }
                  }
                }
                Card {
                  objectName: "connectivity-runtime-card"
                  width: parent.width; implicitHeight: network.implicitHeight + Style.space(32)
                  Column {
                    id: network
                    anchors.left: parent.left; anchors.right: parent.right; anchors.top: parent.top; anchors.margins: Style.space(16); spacing: Style.space(10)
                    CardTitle { text:"Runtime settings" }
                    Label {
                      width:parent.width
                      text:root.instance ? "HTTP "+(root.instance.config.http_port || "unassigned")+"  ·  "
                        +(root.instance.project_id ? "Project network" : root.instance.mode==="fake" ? "Ames on loopback" :
                          (root.instance.ames_published ? "Ames UDP " : "Guest Ames ")+root.instance.config.ames_port) : ""
                    }
                    Label {
                      width:parent.width;secondary:true
                      text:root.instance ? "Loom "+root.instance.config.loom+"  ·  "+(root.instance.config.memory_gib || 4)
                        +" GiB RAM  ·  "+Display.count(root.instance.config.cpu_cores || 2,"CPU") : ""
                    }
                    Readout {
                      width:parent.width;caption:true;secondary:true
                      readonly property string path:root.instance && root.connection && root.instance.pier_path ? Model.absolutePierPath(root.connection,root.instance.pier_path) : ""
                      text:path ? "Pier · "+Display.path(path) : "Pier location unavailable"
                      hint:path
                    }
                    Label {
                      width:parent.width;visible:!!root.instance && root.instance.config_revision!==root.instance.applied_revision
                      text:"Settings changed since the last launch.";color:Design.warning;caption:true
                    }
                    ShipPortsPane { width:parent.width;service:root.service;connection:root.connection;instance:root.instance }
                    ActionButton {
                      objectName:"pier-actions-toggle";compact:true;quiet:true
                      visible:!!root.instance && !root.instance.handoff && !root.instance.delete_pending
                      text:root.pierActions ? "Close pier actions −" : "Move or delete pier…"
                      onClicked:root.pierActions=!root.pierActions
                    }
                    Column {
                      width:parent.width;spacing:Style.space(12)
                      visible:root.pierActions || !!root.instance && (!!root.instance.handoff || !!root.instance.delete_pending)
                      HostMovePane { width:parent.width;service:root.service;connection:root.connection;instance:root.instance }
                      DeletePierPane { objectName:"overview-delete-pier";width:parent.width;service:root.service;connection:root.connection;instance:root.instance }
                    }
                    ActionButton { width:parent.width;readonly property int found:Model.discoveredPiers(root.service.connections).length;visible:found>0;text:"Review "+Display.count(found,"discovered pier")+" →";onClicked:{root.page="setup";windowSetup.mode="storage"} }
                  }
                }
                ActionButton {
                  objectName:"ship-technical-toggle"; text:root.technical ? "Technical details −" : "Technical details +"; quiet:true
                  onClicked:{root.technical=!root.technical;if(root.technical)root.revealItem(runtimeDetails)}
                }
                RuntimeDetails {
                  id:runtimeDetails;objectName:"ship-runtime-details";width:parent.width;visible:root.technical
                  connection:root.connection;instance:root.instance;now:root.service.now
                }
                MaintenanceRecord {visible:root.technical && !!report;report:root.roll}
                MaintenanceRecord {
                  visible:root.technical && !!report && report.kind!=="roll"
                  report:root.instance ? root.instance.maintenance : null
                }
                Readout {
                  objectName:"prune-history-detail"
                  readonly property var report:root.instance && root.instance.pruning
                  readonly property bool incomplete:!!report && (report.uncertain || !report.finished_at)
                  width:parent.width;visible:root.technical && !!report;caption:true
                  color:incomplete ? Design.warning : Design.muted
                  value:!report ? "" : "Last prune · "+(incomplete ? "incomplete, review required" : Model.humanTime(report.finished_at,root.service.now))
                    +"\n"+report.removed_files+" / "+report.expected_files+" files removed"
                    +" · "+Display.count((report.removed_epochs || []).length,"epoch")+" removed"
                    +(!incomplete ? " · "+(report.retained_epochs || []).length+" retained" : "")
                  hint:Model.pruningText(report)
                }
                Readout {
                  readonly property var report:root.instance && root.instance.import
                  width:parent.width;visible:root.technical && !!report;secondary:true;caption:true
                  text:report ? "Import · "+(report.uncertain ? "incomplete / in progress" : "complete")+" · "+report.copied_files+"/"+report.expected_files+" files · "+Display.bytes(report.copied_bytes)+" / "+Display.bytes(report.expected_bytes) : ""
                  hint:report && report.source_run_id ? "Source run\n"+report.source_run_id : ""
                }
                Readout {width:parent.width;visible:root.technical && !!root.service.lastResult;value:"Last result · "+root.service.lastResult;caption:true;secondary:true}
              }
              ShipRoutesPane { id: shipRoutes; objectName: "ship-urls"; width: parent.width; service: root.service; selectedKey: root.selected ? root.selected.key : ""; visible: root.page === "urls"; active: root.watching && visible }
              MaintenancePane { id: maintenance; width: parent.width; service: root.service; connection: root.connection; instance: root.instance; visible: root.page === "maintenance"; onRevealRequested: function(item) { root.revealItem(item) } }
            }
            Column { width: parent.width; spacing: Style.space(12); visible: root.shipPage && Model.fleet(root.service.connections).length === 0
              Label {
                width:parent.width;secondary:true
                text:root.service.firstRun ? "Set up this computer to run your first Urbit ship."
                  : projects.runners.length ? "No individual ships listed. Open Projects to see project fleets."
                  : "No ships yet. Add your first ship to this fleet."
              }
              ActionButton {objectName:"empty-fleet-projects";visible:projects.runners.length>0;text:"Open Projects";onClicked:root.page="projects"}
              ActionButton { objectName: "empty-fleet-add-ship"; visible: windowSetup.readyRunners.length>0; text: "Add a ship →"; primary: true; onClicked: {root.page="setup";windowSetup.addShip()} }
              ActionButton { objectName: "empty-fleet-setup"; visible: root.service.firstRun; text: "Set up this computer →"; primary: true; onClicked: {root.page="setup";windowSetup.mode="local";root.service.checkLocalSetup()} }
            }
            Controls.BusyIndicator { running: root.shipPage && !root.instance && !!root.selectedKey; visible:running; anchors.horizontalCenter:parent.horizontalCenter }
            Label { width: parent.width; visible: root.shipPage && !root.instance && (!!root.selectedKey || Model.fleet(root.service.connections).length > 0); text: root.selectedKey ? "Loading the selected ship…" : "Select a ship from the fleet to inspect its runtime."; secondary: true }
            Readout { width:parent.width;visible:root.shipPage && !root.instance && text!=="";value:root.service.feedError;color:Design.warning }
            ActivityPane { id: activity; width: parent.width; service: root.service; visible: root.page === "activity" }
            Column {
              width: parent.width; spacing: Style.space(16); visible: root.page === "setup"
              Label { visible:windowSetup.mode==="home"; text: "Setup"; font.pixelSize: Style.space(26); font.bold: true }
              SetupPane { id: windowSetup; width: parent.width; onModeChanged:if(visible)bodyScroll.contentY=0; service: root.service; active: root.visible && root.page === "setup"; onShowFleet: root.page="overview" }
            }
            Readout {width:parent.width;visible:root.page==="overview" && root.technical && !!root.service.requestIdentity;text:"Last request ID · hover to inspect";hint:root.service.requestIdentity;secondary:true;caption:true}
          }
        }
      }
    }
  }
  component Metric: Card {
    id:metric
    property string label
    property string value
    property string note
    property string explanation: ""
    property real ratio: -1
    Layout.fillWidth:true;Layout.fillHeight:true;Layout.minimumWidth:0;Layout.preferredWidth:1
    implicitHeight:Math.max(Style.space(100),metricBody.implicitHeight+Style.space(28))
    Column {
      id:metricBody
      objectName:"metric-body"
      anchors.left:parent.left;anchors.top:parent.top;anchors.right:parent.right
      anchors.margins:Style.space(14);spacing:Style.space(8)
      CardTitle { width:parent.width;text:metric.label }
      Readout { width:parent.width;value:metric.value;font.pixelSize:Style.space(18);font.bold:true;elide:Text.ElideRight;wrapMode:Text.NoWrap }
      Rectangle {
        width:parent.width;height:Style.space(4);radius:2;color:Design.line;visible:metric.ratio>=0
        Rectangle { width:parent.width*Math.min(1,Math.max(0,metric.ratio));height:parent.height;radius:2;color:Design.accent }
      }
      Readout { width:parent.width;value:metric.note;hint:metric.explanation;caption:true;secondary:true }
    }
  }
}
