import QtQuick
import QtQuick.Layouts
import qs.Commons
import "Model.js" as Model

Column {
  id: root
  property var service
  property var connection
  property var instance
  property var target: null
  property string notice: ""
  property bool choosingBuild: false
  readonly property bool canChooseBuild: !!instance && !instance.project_id
    && Model.hasFeature(connection,"runtime-profiles-v1") && Model.hasFeature(connection,"runtime-transition-v1")
  readonly property string selection: connection && instance ? connection.runner_id+"/"+instance.id : ""
  spacing: Style.space(8)
  onSelectionChanged: {target=null;choosingBuild=false;notice=""}
  onVisibleChanged: if (!visible) {target=null;choosingBuild=false}
  onCanChooseBuildChanged: if (!canChooseBuild) choosingBuild=false
  Flow {
    width:parent.width;spacing:Style.space(6)
    ActionButton {
      objectName: "edit-ship-ports";visible:!root.choosingBuild
      text: root.target ? "Reload settings" : "Edit runtime settings…"
      enabled: root.service && root.service.canConfigure(Model.edit(root.connection,root.instance))
      onClicked: {root.target=Model.edit(root.connection,root.instance);httpPort.text=String(root.target.port);runtimeSettings.selectedLoom=root.target.loom;resources.memoryGiB=root.target.memoryGiB;resources.cpuCores=root.target.cpuCores;root.notice=""}
    }
    ActionButton {
      objectName:"choose-runtime-build"; visible:root.canChooseBuild && !root.target && !root.choosingBuild
      text:"Switch Vere build…";enabled:build.stopped && build.writable
      hint:build.stopped ? "Review a different runtime for the next start" : "Stop the ship and resolve recovery before changing its runtime."
      onClicked:{root.notice="";root.choosingBuild=true}
    }
  }
  RuntimeSelectionPane {
    id:build;width:parent.width;visible:root.choosingBuild
    service:root.service;connection:root.connection;instance:root.instance
    onCancelled:root.choosingBuild=false
    onSubmitted:{root.choosingBuild=false;root.notice="Build change submitted. Check ship activity for the result."}
  }
  Label { objectName: "maintenance-recovery-guidance"; width: parent.width; text: Model.maintenanceRecoveryGuidance(root.instance); visible: text!=="" }
  Label { width: parent.width; text: root.instance && root.instance.config ? Model.loomMemoryWarning(root.instance.config.loom,root.instance.config.memory_gib) : ""; visible: !root.target && !root.choosingBuild && text!==""; caption: true;color:Design.warning }
  Column {
    width: parent.width; spacing: Style.space(8); visible: !!root.target
    Label { text: "Host HTTP port"; secondary: true; caption: true }
    Field { id: httpPort; objectName: "ship-http-port"; width: parent.width; validator: IntValidator {bottom:1024;top:65535} }
    ContainerResourceFields { id: resources; maxMemoryGiB: root.target ? root.target.maxMemoryGiB : 16; loom: runtimeSettings.selectedLoom; width: parent.width; supported: !!root.target && root.target.containerResources; stopped: !!root.target && root.target.resourcesEditable }
    RuntimeSettingsFields { id: runtimeSettings; preservedLoom:root.target ? root.target.loom : 31; width: parent.width; supported: !!root.target && root.target.runtimeSettings }
    Label { width:parent.width;text:"Changes take effect on the next start. Saving checks for conflicting edits.";secondary:true;caption:true }
    Flow {
      width:parent.width;spacing:Style.space(6)
      ActionButton { objectName: "save-ship-http-port"; text: "Save runtime settings"; primary: true; enabled: root.target && root.service.canConfigure(root.target) && httpPort.acceptableInput && runtimeSettings.problem === "" && resources.problem === ""; onClicked: {if(root.service.configure(root.target,httpPort.text,runtimeSettings.selectedLoom,resources.memoryGiB,resources.cpuCores)){root.target=null;root.notice="Change submitted. The configuration above and ship activity show the result."}else root.notice=root.service.lastError || "Ship state changed; reload the configuration."} }
      ActionButton { objectName:"cancel-runtime-edit";text:"Cancel";onClicked:root.target=null }
    }
  }
  Readout { width: parent.width; visible: root.notice!==""; value: root.notice; caption: true; secondary: true }
}
