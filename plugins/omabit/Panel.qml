import QtQuick
import QtQuick.Controls as Controls
import QtQuick.Layouts
import QtQuick.Effects
import Quickshell.Io
import qs.Commons
import qs.Commons as Commons
import qs.Ui as Ui
import "Model.js" as Model
import "Display.js" as Display
import "Workspace.js" as Workspace

Ui.Panel {
  id: root
  moduleName: "thelifeandtimes.omabit"
  ipcTarget: root.moduleName
  property var service: bar && bar.shell && typeof bar.shell.serviceFor === "function" ? bar.shell.serviceFor(moduleName) : null
  property string pane: "fleet"
  readonly property var connections: service ? service.connections : []
  readonly property int discovered: Model.discoveredPiers(connections).length
  readonly property bool projectsAvailable: connections.some(Workspace.supported)
  implicitWidth: button.implicitWidth
  implicitHeight: button.implicitHeight
  property var observationService: null
  function syncObservation() {
    if (observationService && observationService !== service && typeof observationService.setPanelOpen === "function") observationService.setPanelOpen(root, false)
    observationService = service
    if (service && typeof service.setPanelOpen === "function") service.setPanelOpen(root, opened)
  }
  onOpenedChanged: { syncObservation(); if (opened && service && !service.observing) service.refresh() }
  Component.onDestruction: if (observationService && typeof observationService.setPanelOpen === "function") observationService.setPanelOpen(root, false)
  function syncSettings() {
    if (service && service.settings !== settings) { service.settings = settings; service.refresh() }
  }
  onServiceChanged: { Qt.callLater(syncSettings); Qt.callLater(syncObservation) }
  onSettingsChanged: Qt.callLater(syncSettings)
  function monitor(connection, instance) { var s=service; root.close(); if(s) Qt.callLater(function(){s.openMonitor(connection, instance, "overview")}) }
  function remoteSetup() { var s=service;root.close();if(s)Qt.callLater(function(){s.openSetup("remote")}) }
  IpcHandler {
    enabled: root.manageIpc
    target: root.moduleName + ".setup"
    function open(): void { root.pane = "setup"; if(root.service && root.service.firstRun) setup.mode="local"; root.open() }
    function addShip(): void { root.pane="setup"; setup.addShip(); root.open() }
  }

  Ui.BarIconButton {
    id: button
    anchors.fill: parent; bar: root.bar; text: ""; active: root.opened
    activeColor: Qt.tint(foreground, Design.fade(Commons.Color.background, 0.25))
    iconComponent: Component {
      Item {
        anchors.centerIn: parent; width: Math.min(parent.width,parent.height); height: width
        Image {
          id: mark
          anchors.fill: parent; source: "omabit.svg"; visible: false
          sourceSize: Qt.size(width*2,height*2); fillMode: Image.PreserveAspectFit
        }
        MultiEffect { anchors.fill: parent; source: mark; colorization: 1; colorizationColor: button.active ? button.activeColor : button.foreground }
      }
    }
    tooltipText: "Omabit "+(root.service ? root.service.applicationVersion+" · "+root.service.releaseLabel : "Loading")+" · " + Model.fleet(root.connections).length + " instances"
    onPressed: function(code) { if (code === Qt.RightButton) { if (root.service) root.service.refresh() } else root.toggle() }
  }
  Ui.KeyboardPanel {
    owner: root; anchorItem: button; bar: root.bar; open: root.opened; focusTarget: form
    contentWidth: fittedContentWidth(Style.space(590))
    contentHeight: fittedContentHeight(content.implicitHeight, Style.space(690))
    FocusScope {
      id: form
      anchors.fill: parent
      Keys.onEscapePressed: root.close()
      Toast { objectName:"fleet-action-progress";service: root.service; anchors.horizontalCenter: parent.horizontalCenter; anchors.bottom: parent.bottom; anchors.bottomMargin: Style.space(12) }
      Flickable {
        id: scroll
        anchors.fill: parent; contentWidth: width; contentHeight: content.implicitHeight
        clip: true; boundsBehavior: Flickable.StopAtBounds
        Controls.ScrollBar.vertical: Controls.ScrollBar {}
        Column {
          id: content
          width: scroll.width; spacing: Style.space(16)
          RowLayout {
            width: parent.width
            Column {
              Layout.fillWidth: true; Layout.minimumWidth:0; spacing: Style.space(2)
              Readout { width:parent.width;wrapMode:Text.NoWrap;elide:Text.ElideRight;value: "omabit"+(root.service && root.service.profileName!=="default" ? " · "+root.service.profileName.toUpperCase() : ""); font.pixelSize: Style.space(23); font.bold: true; font.letterSpacing: -1 }
              Label {
                width:parent.width;caption:true;secondary:true
                text:root.pane!=="fleet" ? "Setup" : !root.connections.length ? "Fleet" :
                  Display.count(root.connections.length,"runner")+" · "+Display.count(Model.fleet(root.connections).length,"instance")
              }
            }
            ActionButton { compact: true; quiet: true; text: "↻"; hint: "Refresh runner observations"; enabled: root.service && !root.service.busy; onClicked: root.service.refresh() }
            ActionButton { compact: true; text: root.pane === "fleet" ? "Setup" : "← Fleet"; onClicked: { root.pane = root.pane === "fleet" ? "setup" : "fleet"; if(root.pane==="setup" && root.service && root.service.firstRun) setup.mode="local"; scroll.contentY = 0 } }
          }
          DependencyUpdateNotice {
            objectName: "menubar-dependency-update"
            showNotice:root.pane==="fleet" || setup.mode==="home"
            width:parent.width;service:root.service;active:root.opened
            onOpenRequested: { var s=root.service;root.close();if(s)Qt.callLater(function(){s.openSetup("local")}) }
          }
          ActionButton { width: parent.width; visible: root.discovered>0 && (root.pane==="fleet" || setup.mode==="home"); text:"Review "+Display.count(root.discovered,"discovered pier")+" →"; onClicked: {root.pane="setup";setup.mode="storage";scroll.contentY=0} }
          Column {
            width: parent.width; spacing: Style.space(12); visible: root.pane === "fleet"
            Repeater {
              model: root.connections.map(function(c){return {connection:c,groups:Model.shipGroups(c)}})
              Card {
                id: runner
                required property var modelData
                readonly property var connection: modelData.connection
                readonly property bool online: root.service && root.service.observing && Model.available(connection, root.service.now)
                width: parent.width; implicitHeight: runnerBody.implicitHeight + Style.space(24)
                Column {
                  id: runnerBody
                  anchors.left: parent.left; anchors.right: parent.right; anchors.top: parent.top
                  anchors.margins: Style.space(12); spacing: Style.space(10)
                  RowLayout {
                    width: parent.width; spacing: Style.space(8)
                    StatusBadge { dotOnly: true; tone: runner.online ? "good" : "warn"; text: runner.online ? "Connected" : "Unavailable"; hint: runner.connection.runner_id }
                    Readout { value:Model.runnerTitle(runner.connection, root.service.runnerPreferences); font.bold:true; Layout.minimumWidth:0; Layout.maximumWidth:runner.width*0.48; elide: Text.ElideRight; wrapMode: Text.NoWrap }
                    Readout { Layout.fillWidth: true; Layout.minimumWidth:0; horizontalAlignment: Text.AlignRight; caption: true; secondary: true; elide: Text.ElideMiddle; wrapMode: Text.NoWrap; value: Model.runnerAddress(runner.connection, root.service.registrations, root.service.runnerPreferences) }
                  }
                  Rectangle { width: parent.width; height: 1; color: Design.line }
                  Repeater {
                    model: runner.modelData.groups
                    Column {
                      id: shipGroup
                      required property var modelData
                      width: runnerBody.width; spacing: Style.space(9)
                      Readout { width:parent.width; value: shipGroup.modelData.type.toUpperCase() + " · " + shipGroup.modelData.ships.length; caption:true; secondary:true; font.letterSpacing:1 }
                      Repeater {
                        model: shipGroup.modelData.ships
                        GridLayout {
                          id: ship
                          required property var modelData
                          readonly property var status: Model.shipStatus(runner.connection,modelData,root.service.now,root.service.observing)
                          readonly property string pending: root.service.lifecycleKind(runner.connection,modelData)
                          width:runnerBody.width;columns:width>=Style.space(444) ? 2 : 1
                          columnSpacing:Style.space(10);rowSpacing:Style.space(4)
                          RowLayout {
                            Layout.fillWidth:true;Layout.minimumWidth:0;Layout.preferredWidth:1
                            spacing:Style.space(8)
                            StatusBadge { dotOnly: true; text: ship.status.label; tone: ship.status.tone; hint: ship.status.detail }
                            Column {
                              Layout.fillWidth: true; Layout.minimumWidth: Style.space(100); spacing: Style.space(2)
                              ShipName { width: parent.width; instance: ship.modelData; font.bold: true; compact: true }
                              Readout { width: parent.width; value: ship.status.label + (ship.modelData.id===(ship.modelData.ship || "").replace(/^~/,"") ? "" : " · "+ship.modelData.id); secondary: true; caption: true; elide: Text.ElideRight; wrapMode: Text.NoWrap }
                            }
                            Label { objectName: "fleet-http-port-"+ship.modelData.id; text: "HTTP\n" + ship.modelData.config.http_port; caption: true; secondary: true; horizontalAlignment: Text.AlignRight }
                          }
                          Flow {
                            Layout.fillWidth:true;Layout.minimumWidth:0;Layout.preferredWidth:1
                            spacing:Style.space(6)
                            CopyCodeButton { objectName: "fleet-copy-code-"+ship.modelData.id; compact: true; service: root.service; runnerID: runner.connection.runner_id; connectionName: runner.connection.name; instanceID: ship.modelData.id }
                            ActionButton { objectName: "fleet-open-ship-"+ship.modelData.id; compact: true; text: "Open →"; hint: "Open this ship when startup and health checks complete"; enabled: runner.online && Model.shipLive(runner.connection,ship.modelData,root.service.now) && !!Model.shipURL(runner.connection, ship.modelData, root.service.registrations, root.service.runnerPreferences); onClicked: root.service.openShip(runner.connection, ship.modelData) }
                            ActionButton { objectName: "start-" + ship.modelData.id; compact: true; quiet: true; text: ship.pending==="start" ? "…" : "▶"; Accessible.name:hint; hint: "Start " + ship.modelData.id; enabled: runner.online && !ship.pending && !root.service.busy && Model.canOperate(runner.connection, ship.modelData, "start", root.service.now); onClicked: root.service.operate(runner.connection, ship.modelData, "start") }
                            ActionButton { objectName: "stop-" + ship.modelData.id; compact: true; quiet: true; text: ship.pending==="stop" ? "…" : "■"; Accessible.name:hint; hint: "Stop " + ship.modelData.id; enabled: runner.online && !ship.pending && !root.service.busy && Model.canOperate(runner.connection, ship.modelData, "stop", root.service.now); onClicked: root.service.operate(runner.connection, ship.modelData, "stop") }
                            ActionButton { objectName: "fleet-monitor-"+ship.modelData.id; compact: true; quiet: true; text: ship.columns===1 ? "Details ›" : "›"; hint: "Monitor & maintain " + ship.modelData.id; onClicked: root.monitor(runner.connection, ship.modelData) }
                          }
                        }
                      }
                    }
                  }
                  Label {
                    width:parent.width;visible:Model.fleetInstances(runner.connection).length===0
                    text:!runner.online ? "No cached ship inventory." : Workspace.supported(runner.connection)
                      ? "No individual ships listed. Open Projects for project fleets." : "No ships yet. Add your first ship in Setup."
                    secondary:true;caption:true
                  }
                }
              }
            }
            ActionButton { objectName: "empty-fleet-add-ship"; visible: setup.readyRunners.length > 0 && Model.fleet(root.connections).length === 0; text: "Add a ship →"; primary: true; onClicked: { root.pane="setup"; setup.addShip(); scroll.contentY=0 } }
            Label { objectName: "fleet-welcome"; width: parent.width; visible: !!root.service && root.service.firstRun; text: 'An "urbit ship" is a peer-to-peer server for your apps. Run it here or connect a remote server over SSH.'; secondary: true }
            Flow {
              width:parent.width;spacing:Style.space(8)
              ActionButton { objectName: "setup-remote"; visible: !!root.service && root.service.machineUse==="laptop"; text: "Add remote runner"; onClicked: root.remoteSetup() }
              ActionButton { objectName: "open-monitor"; primary: true; text: root.service && root.service.firstRun ? "Set up this computer →" : "Monitor & maintenance ↗"; enabled: !!root.service; onClicked: { if(root.service.firstRun){root.pane="setup";setup.mode="local";root.service.checkLocalSetup();scroll.contentY=0}else root.monitor(null,null) } }
              ActionButton {
                objectName:"tray-projects";visible:root.projectsAvailable;text:"Projects ↗"
                hint:"Open project fleets, checkpoints and usage in the monitor"
                onClicked:{var s=root.service;root.close();if(s)Qt.callLater(function(){s.openMonitor(null,null,"projects")})}
              }
            }
          }
          SetupPane { id: setup; onModeChanged:if(visible)scroll.contentY=0; objectName: "panel-setup"; compact: true; width: parent.width; visible: root.pane === "setup"; service: root.service; active: root.opened && visible; onShowFleet: { root.pane="fleet";scroll.contentY=0 } }
        }
      }
    }
  }
}
