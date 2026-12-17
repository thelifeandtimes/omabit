import QtQuick
import QtQuick.Controls as Controls
import QtQuick.Layouts
import qs.Commons
import "Model.js" as Model
import "Display.js" as Display

Column {
  id: root
  property var service
  property bool active: true
  property bool compact: false
  property string mode: "home"
  property string requestedApplication: ""
  readonly property alias appDevelopmentPane:appDevelopment
  function openApplications(pluginId) { requestedApplication=pluginId || ""; mode="apps" }
  function openProject(connection,id) {mode="projects";projectNetworks.present(connection,id)}
  property string transport: "ssh"
  property string shipKind: "comet"
  property bool developmentOptions: false
  readonly property var provisioningMethods: [
    {key:"comet",label:"Boot Ephemeral Identity",description:"Create a free comet for experiments. A comet controls its own keys and cannot rotate them."},
    {key:"key",label:"Boot Permanent Identity",description:"Start an Urbit ID you own with a networking key from Azimuth. If it has already booted, import its pier instead."},
    {key:"import",label:"Import existing pier",description:"Keep your ship’s data and history. Stop the ship and choose its pier folder on this runner."}
  ]
  readonly property var provisioningMethod: provisioningMethods.filter(function(method){return method.key===root.shipKind})[0] || null
  onShipKindChanged: if (shipKind==="fake" || shipKind==="pier") developmentOptions=true
  property var editing: null
  property var connectionTarget: null
  property string editTransport: "ssh"
  signal showFleet()
  spacing: Style.space(12)
  readonly property var runners: service ? service.connections : []
  readonly property var managedRunners: service ? service.registrations : []
  readonly property var readyRunners: runners.filter(function(c) { return root.service.observing && Model.writable(c, root.service.now) && Model.hasFeature(c, "create-fake") })
  readonly property var provisioningRunner: readyRunners.length === 1 ? readyRunners[0] : targetRunner.currentIndex >= 0 ? readyRunners[targetRunner.currentIndex] : null
  readonly property string provisioningSelection: provisioningRunner ? provisioningRunner.runner_id + "/" + provisioningRunner.name : ""
  onProvisioningSelectionChanged: if (provisioningRunner && shipKind === "comet" && !Model.hasFeature(provisioningRunner,"create-comet")) shipKind = "fake"
  onModeChanged: if (service && !service.busy) { service.lastError=""; service.lastResult="" }
  function addShip() { mode="ship" }
  function editRunner(c) {
    editing = {name: c.name, runner_id: c.runner_id}
    var p = Model.runnerPreference(service.runnerPreferences, c)
    displayName.text = p.label || ""; location.text = p.location || ""; browserHost.text = p.browserBase || ""
    mode = "edit"
  }
  function editConnection(entry) {
    if (!entry) entry = service.registrations.filter(function(r) { return r.name === root.editing.name && r.runner_id === root.editing.runner_id })[0]
    if (!entry || !entry.revision) { service.lastError = "Refresh enrollment with the updated collector before editing."; return }
    connectionTarget = JSON.parse(JSON.stringify(entry)); editTransport = entry.transport
    newConnectionName.text = entry.name
    newAddress.text = entry.transport === "ssh" ? entry.ssh.host : entry.socket
    newSSHConfig.text = entry.ssh ? entry.ssh.config_file || "" : ""
    mode = "connection"
  }
  RowLayout {
    width: parent.width; visible: root.mode !== "home"
    ActionButton { compact: true; quiet: true; text: ["runner","edit","connection"].indexOf(root.mode)>=0 ? "← Runners" : "← Setup"; onClicked: root.mode = ["runner","edit","connection"].indexOf(root.mode)>=0 ? "manage" : "home" }
  }
  Column {
    width: parent.width; spacing: Style.space(8); visible: root.mode === "home"
    ActionButton { text: "Set up remote server →"; visible: !!root.service && root.service.machineUse==="laptop"; onClicked: root.mode="remote" }
    Card {
      width: root.width; implicitHeight: localIntro.implicitHeight + Style.space(28)
      Column { id: localIntro; anchors.left: parent.left; anchors.right: parent.right; anchors.top: parent.top; anchors.margins: Style.space(14); spacing: Style.space(9)
        Label {width:parent.width;font.bold:true;font.pixelSize:Style.space(16);text:root.service && root.service.localSetupStatus && root.service.localSetupStatus.ready ? "This computer is connected" : "Set up your first runner"}
        Readout {width:parent.width;secondary:true;value:root.service && root.service.localSetupStatus && root.service.localSetupStatus.ready ? "Local runner · "+root.service.localSetupStatus.connection.name : "Run ships locally or connect a server over SSH."}
        Flow {
          width: parent.width; spacing: Style.space(8)
          ActionButton { objectName: "setup-add-ship"; text: "Add a ship →"; visible: root.readyRunners.length>0; primary: true; onClicked: root.addShip() }
          ActionButton { text: "Set up this computer →"; visible: root.service && (!root.service.localSetupStatus || !root.service.localSetupStatus.ready); primary: root.readyRunners.length===0; onClicked: { root.mode="local";root.service.checkLocalSetup() } }
          ActionButton { text: "Local services & updates"; quiet: true; visible: root.service && root.service.localSetupStatus && root.service.localSetupStatus.ready; onClicked: { root.mode="local";root.service.checkLocalSetup() } }
        }
      }
    }
    GridLayout {
      width:parent.width
      columns:width >= Style.space(660) ? 2 : 1
      columnSpacing:Style.space(10);rowSpacing:Style.space(10)
      Repeater {
        model:[
          {key:"manage",title:"Runners",detail:"Connect a server or edit a saved connection"},
          {key:"storage",title:"Piers and storage",detail:"Import a pier, move it or choose storage locations"},
          {key:"hosted",title:"Hosted ships",detail:"Sign in to a ship hosted elsewhere"},
          {key:"apps",title:"Application connections",detail:"Manage which plugins can access your ships"},
          {key:"development",title:"App development",detail:"Set agent permissions for desks and publishing"},
          {key:"agent",title:"Agent Help and skills",detail:"Open your agent and manage its installed guides"},
          {key:"projects",title:"Legacy project networks",detail:"Manage reservations. Open Projects for manifest fleets."}
        ]
        Card {
          id:tile
          required property var modelData
          objectName:"setup-card-"+modelData.key
          Layout.fillWidth:true;Layout.minimumWidth:0;Layout.preferredWidth:1;Layout.fillHeight:true
          implicitHeight:setupCardText.implicitHeight+Style.space(28)
          border.color:target.containsMouse || arrow.hovered || arrow.activeFocus ? Design.accent : Design.line
          Column {
            id:setupCardText;anchors.left:parent.left;anchors.right:parent.right;anchors.verticalCenter:parent.verticalCenter
            anchors.leftMargin:Style.space(14);anchors.rightMargin:arrow.width+Style.space(20);spacing:Style.space(5)
            Label {width:parent.width;text:tile.modelData.title;font.bold:true;font.pixelSize:Style.font.body}
            Label {width:parent.width;text:tile.modelData.detail;caption:true;secondary:true}
          }
          MouseArea {id:target;anchors.fill:parent;hoverEnabled:true;cursorShape:Qt.PointingHandCursor;onClicked:root.mode=tile.modelData.key}
          ActionButton {
            id:arrow;anchors.right:parent.right;anchors.verticalCenter:parent.verticalCenter;anchors.rightMargin:Style.space(8)
            text:"›";compact:true;quiet:true;hint:tile.modelData.title;Accessible.name:tile.modelData.title
            onClicked:root.mode=tile.modelData.key
          }
        }
      }
    }
  }
  HostSetupPane { width: parent.width; visible: root.mode === "local"; service: root.service; onAddShip: { root.addShip(); root.shipKind = "comet" } }
  DesktopDiagnostics {
    width:parent.width;service:root.service;visible:root.mode==="home" && !!root.service && !!root.service.bootstrap
    version:root.service ? root.service.applicationVersion || "" : ""
  }
  RemoteRunnerPane { width:parent.width;visible:root.mode==="remote"||root.mode==="runner";service:root.service;onViewRunners:root.mode="manage" }
  StoragePane { width: parent.width; visible: root.mode === "storage"; service: root.service }
  Column {
    objectName: "manage-runners"
    width: parent.width; spacing: Style.space(10); visible: root.mode === "manage"
    Label { text: "Manage runners"; font.pixelSize: Style.space(19); font.bold: true }
    Label { width: parent.width; text: "Connections saved on this desktop. Editing an address verifies the same runner."; secondary: true }
    ActionButton { objectName: "add-runner-connection"; text: "+ Connect another runner"; primary: true; enabled: root.service && !root.service.busy; onClicked: root.mode="runner" }
    Label { visible: root.managedRunners.length===0; text: "No runners are enrolled in this collector."; secondary: true }
    Repeater {
      model: root.managedRunners
      Card {
        id: row
        required property var modelData
        objectName: "managed-runner-"+modelData.name
        readonly property var observation: root.runners.filter(function(c){return c.name===row.modelData.name && c.runner_id===row.modelData.runner_id})[0] || null
        property bool detailsOpen: false
        readonly property bool online: !!row.observation && root.service.observing && Model.available(row.observation,root.service.now)
        readonly property var compatibility: Model.liveHostCompatibility(row.observation,root.service.now)
        width: root.width; implicitHeight: body.implicitHeight + Style.space(24)
        Column {
          id: body
          anchors.left: parent.left; anchors.right: parent.right; anchors.top: parent.top; anchors.margins: Style.space(12); spacing: Style.space(8)
          RowLayout {
            width: parent.width
            Readout {Layout.fillWidth:true;Layout.minimumWidth:0;value:Model.runnerTitle(row.modelData, root.service.runnerPreferences);font.bold:true;hint:row.modelData.runner_id}
            StatusBadge { text: row.online ? "Connected" : row.observation && row.observation.status==="identity_mismatch" ? "Needs review" : "Unavailable"; tone: row.online ? "good" : "muted" }
          }
          Readout { objectName:"runner-summary-"+row.modelData.name;width:parent.width;secondary:true;value:(row.observation && row.observation.snapshot ? (row.online ? "" : "Last seen · ")+Model.instances(row.observation).length+(Model.instances(row.observation).length===1 ? " ship" : " ships") : "Inventory not loaded")+(row.observation && row.observation.access_role ? " · "+(row.observation.access_role==="operator" ? "Operator access" : "Read-only access") : "")+(Model.runnerPreference(root.service.runnerPreferences,row.modelData).location ? " · "+Model.runnerPreference(root.service.runnerPreferences,row.modelData).location : "") }
          Label { width:parent.width;caption:true;color:Design.warning;visible:text!=="";text:row.observation&&row.observation.status==="identity_mismatch" ? "Connection identity or mode needs review in Technical details." : row.compatibility&&row.compatibility.restart_pending ? "Engine restart pending · see Technical details." : row.compatibility&&!row.compatibility.can_mutate ? "Host checks need attention · see Technical details." : "" }
          Flow {
            width: parent.width; spacing: Style.space(8)
            ActionButton { compact: true; text: "Connection…"; enabled: !root.service.busy; onClicked: root.editConnection(row.modelData) }
            ActionButton { compact: true; text: "Display settings…"; enabled: !root.service.busy; onClicked: root.editRunner(row.modelData) }
            ActionButton { objectName:"runner-details-toggle-"+row.modelData.name;compact:true;quiet:true;text:row.detailsOpen ? "Technical details −" : "Technical details +";onClicked:row.detailsOpen=!row.detailsOpen }
          }
          Column {
          objectName:"runner-details-"+row.modelData.name;width:parent.width;spacing:Style.space(8);visible:row.detailsOpen
          Rectangle { width:parent.width;height:1;color:Design.line }
          Readout {
            width:parent.width;caption:true;secondary:true
            readonly property string endpoint:row.modelData.transport==="ssh" ? row.modelData.ssh.host : row.modelData.socket || ""
            value:row.modelData.name+" · "+(row.modelData.transport==="ssh" ? "SSH" : "Local socket")+"\n"+Display.path(endpoint)
            hint:"Pinned runner\n"+row.modelData.runner_id+"\n"+endpoint
          }
          Label { width: parent.width; visible: !!row.observation && row.observation.status === "identity_mismatch"; text: "If this same runner was switched to serve-development, explicitly accept its broader mode below. Runner identity remains pinned."; caption: true; color: Design.warning }
          ActionButton { visible: !!row.observation && row.observation.status === "identity_mismatch"; text: "Accept development mode"; enabled: !root.service.busy; onClicked: root.service.acceptDevelopmentMode(row.observation) }
          HostCompatibility { objectName: "runner-host-compatibility-"+row.modelData.name; width: parent.width; report: Model.hostCompatibility(row.observation); envelope: row.observation ? row.observation.host_compatibility || null : null; problem: Model.hostCompatibilityHint(row.observation,root.service.now); now: root.service.now; details: true }
          }
        }
      }
    }
  }
  Column {
    width: parent.width; spacing: Style.space(10); visible: root.mode === "edit"
    Label {width:parent.width;text:"Runner display settings";font.pixelSize:Style.space(19);font.bold:true}
    Readout {width:parent.width;value:root.editing ? root.editing.name : "";secondary:true;wrapMode:Text.NoWrap;elide:Text.ElideMiddle}
    Label { text: "Display name"; caption: true; secondary: true }
    Field { id: displayName; width: parent.width; placeholderText: "Uses the connection name when empty" }
    Label { text: "Location / host label"; caption: true; secondary: true }
    Field { id: location; width: parent.width; placeholderText: "e.g. Home · Berlin, or this laptop" }
    Label { text: "Browser host"; caption: true; secondary: true }
    Field { id: browserHost; width: parent.width; placeholderText: "e.g. http://127.0.0.1 or http://host.tailnet" }
    Label { width: parent.width; text: "Omabit appends the ship’s HTTP port. For SSH, use an address this browser can reach."; secondary: true; caption: true }
    ActionButton { text: "Save preferences"; primary: true; onClicked: if (root.service.saveRunnerPresentation(root.editing, displayName.text, location.text, browserHost.text)) root.mode = "manage" }
    ActionButton { text: "Edit pinned connection…"; onClicked: root.editConnection() }
  }
  Column {
    width: parent.width; spacing: Style.space(10); visible: root.mode === "connection"
    Label { text: "Edit runner connection"; font.pixelSize: Style.space(19); font.bold: true }
    Readout {
      width:parent.width;secondary:true
      value:root.connectionTarget ? "Saved as "+root.connectionTarget.name : ""
      wrapMode:Text.NoWrap;elide:Text.ElideMiddle
      hint:root.connectionTarget ? root.connectionTarget.name+" · revision "+root.connectionTarget.revision+"\nPinned runner\n"+root.connectionTarget.runner_id : ""
    }
    Label {text:"Connection name";secondary:true;caption:true}
    Field { id: newConnectionName; width: parent.width; placeholderText: "Connection name";Accessible.name:placeholderText }
    RowLayout {
      ActionButton { text: "SSH"; primary: root.editTransport === "ssh"; onClicked: root.editTransport = "ssh" }
      ActionButton { text: "Local socket"; primary: root.editTransport === "unix"; onClicked: root.editTransport = "unix" }
    }
    Label {text:newAddress.placeholderText;secondary:true;caption:true}
    Field { id: newAddress; width: parent.width; placeholderText: root.editTransport === "ssh" ? "SSH host or alias" : "Absolute socket path";Accessible.name:placeholderText }
    Label {text:"SSH configuration file · optional";visible:root.editTransport==="ssh";secondary:true;caption:true}
    Field { id: newSSHConfig; width: parent.width; visible: root.editTransport === "ssh"; placeholderText: "Use the default SSH configuration";Accessible.name:"SSH configuration file" }
    Label { width: parent.width; text: "Omabit verifies the runner’s identity before saving. If verification fails or the connection has changed, your saved settings stay intact."; secondary: true; caption: true }
    ActionButton { text: "Verify & save connection"; primary: true; enabled: root.service && !root.service.busy; onClicked: if (root.service.updateRunner(root.connectionTarget,newConnectionName.text.trim(),root.editTransport,newAddress.text.trim(),newSSHConfig.text.trim())) root.mode = "manage" }
  }
  Column {
    width: parent.width; spacing: Style.space(10); visible: root.mode === "ship"
    Label { text: "Add a ship"; font.pixelSize: Style.space(19); font.bold: true }
    Label { visible: !root.compact || root.readyRunners.length > 1; text:"Runner"; secondary: true; caption: true }
    SelectField { id: targetRunner; objectName: "add-ship-runner"; visible: !root.compact || root.readyRunners.length > 1; width: parent.width; model: root.readyRunners.map(function(c){return Model.runnerTitle(c,root.service.runnerPreferences)}) }
    Label {width:parent.width;visible:root.readyRunners.length===0; text: "Connect an available operator runner first."; color: Design.warning }
    Label { visible: !root.compact; text:"How do you want to start?"; secondary: true; caption: true }
    SelectField { objectName: "compact-ship-method"; width: parent.width; visible: root.compact; model: root.provisioningMethods.map(function(m){return m.label}).concat(["Development fake", "Qualified development import"]); currentIndex: ["comet","key","import","fake","pier"].indexOf(root.shipKind); onActivated: root.shipKind=["comet","key","import","fake","pier"][currentIndex] }
    Flow {
      visible: !root.compact
      width: parent.width; spacing: Style.space(6)
      Repeater {
        model: root.provisioningMethods
        ActionButton { required property var modelData; objectName: "add-ship-method-"+modelData.key; text: modelData.label; primary: root.shipKind === modelData.key; compact: true; onClicked: root.shipKind = modelData.key }
      }
    }
    Card {
      objectName: "provisioning-explainer"
      width: parent.width; visible: !root.compact && !!root.provisioningMethod
      implicitHeight: methodExplanation.implicitHeight+Style.space(24)
      Label {
        id: methodExplanation; objectName: "provisioning-explanation"
        anchors.left: parent.left; anchors.right: parent.right; anchors.top: parent.top; anchors.margins: Style.space(12)
        text: root.provisioningMethod ? root.provisioningMethod.description : ""
        secondary: true
      }
    }
    ActionButton { visible: !root.compact; text: root.developmentOptions ? "Development options −" : "Development options +"; quiet: true; compact: true; onClicked: root.developmentOptions=!root.developmentOptions }
    Flow {
      width: parent.width; spacing: Style.space(6); visible: !root.compact && root.developmentOptions
      ActionButton { text: "Development fake"; primary: root.shipKind==="fake"; compact: true; onClicked: root.shipKind="fake" }
      ActionButton { text: "Qualified development import"; primary: root.shipKind==="pier"; compact: true; onClicked: root.shipKind="pier" }
    }
    KeyBootPane { width: parent.width; visible: root.shipKind === "key"; service: root.service; connection: root.provisioningRunner }
    StoragePane { objectName: "provisioning-pier-import"; width: parent.width; visible: root.shipKind === "import"; provisioning: true; service: root.service; preferredConnection: root.provisioningRunner }
    ImportPane { width: parent.width; visible: root.shipKind === "pier"; service: root.service; connection: targetRunner.currentIndex >= 0 ? root.readyRunners[targetRunner.currentIndex] : null }
    RegistrationPane { compact: root.compact; width: parent.width; visible: root.shipKind === "fake" || root.shipKind === "comet"; service: root.service; connection: root.provisioningRunner; kind: root.shipKind; onShowFleet: root.showFleet(); onShowProjects: root.mode="projects" }
  }
  ProjectNetworksPane { id:projectNetworks; onAddShip: {root.shipKind="fake";root.addShip()} width: parent.width; visible: root.mode === "projects"; active: visible && root.active; service: root.service }
  HostedUrbitsPane {width:parent.width;service:root.service;active:root.active&&root.mode==="hosted";visible:root.mode==="hosted";onShowApplications:root.mode="apps"}
  AppDevelopmentPane {id:appDevelopment;objectName:"setup-app-development";width:parent.width;visible:root.mode==="development";active:root.active && visible;service:root.service}
  AgentHelpPane {width:parent.width;visible:root.mode==="agent";service:root.service}
  ApplicationsPane { objectName:"application-connections-pane";requestedPlugin:root.requestedApplication; onShowHosted:root.mode="hosted"; width: parent.width; visible: root.mode === "apps"; active: visible && root.active; service: root.service }
  Column {
    width: parent.width; spacing: Style.space(10); visible: root.mode === "gaps"
    Label { text: "Secure +code access"; font.pixelSize: Style.space(19); font.bold: true }
    Label { width: parent.width; text: "Code copying requires an operator grant and a runner advertising login-code. The desktop helper hands it to a sensitive clipboard provider for up to 30 seconds."; secondary: true }
    Label { width: parent.width; text: "The code is not displayed or stored by the panel. Clipboard-history protection depends on the manager honoring the sensitive-content hint."; secondary: true; caption: true }
  }
  Readout { width: parent.width; visible: root.service && root.mode!=="home" && root.mode!=="ship" && root.mode!=="storage" && !!root.service.lastError; value: root.service ? root.service.lastError : ""; color: Design.danger; caption: true }
  Readout { width: parent.width; visible: root.service && root.mode!=="home" && root.mode!=="ship" && !!root.service.lastResult; value: root.service ? root.service.lastResult : ""; color: Design.success; caption: true }
}
