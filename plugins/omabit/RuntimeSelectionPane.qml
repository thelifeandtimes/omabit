import QtQuick
import qs.Commons
import "Model.js" as Model

Column {
  id: root
  property var service
  property var connection
  property var instance
  readonly property string selection: connection && instance ?
    [connection.name,connection.runner_id,instance.id,instance.config_revision].join("/") : ""
  readonly property bool stopped: !!instance && !instance.project_id && instance.desired_state==="stopped"
    && ["stopped","uninitialized"].indexOf(instance.observed_state)>=0 && !instance.recovery_required && !instance.active_operation_id
  readonly property bool writable: !!service && !!connection && !!instance && service.canConfigure(Model.edit(connection,instance))
    && !service.busy && (!service.lifecycleKind || !service.lifecycleKind(connection,instance))
  readonly property string currentProfile: {
    var id=instance && instance.config && instance.config.runtime_profile || ""
    // The empty profile and this explicit pin resolve to the same build.
    return id==="vere-4.6-5a7614f" ? "" : id
  }
  readonly property bool changed: choice.selectedProfile!==currentProfile
  property string notice: ""
  signal cancelled()
  signal submitted()
  spacing: Style.space(10)

  function resetReview() {
    choice.selectedProfile=currentProfile
    consent.checked=false
    notice=""
  }
  onSelectionChanged: resetReview()
  onCurrentProfileChanged: resetReview()
  onVisibleChanged: resetReview()
  onStoppedChanged: if (!stopped) consent.checked=false
  onWritableChanged: if (!writable) consent.checked=false
  RuntimeProfileChoice {
    id:choice;width:parent.width;connection:root.connection
    enabled:root.stopped && root.writable
    onEdited:{consent.checked=false;root.notice=""}
  }
  Label {
    width:parent.width;caption:true;color:Design.warning
    visible:!root.stopped || root.changed
    text:root.stopped ? "Back up this pier first. A new build can change how events replay. Switching back may be impossible."
      : "Stop this ship and resolve recovery before changing its runtime."
  }
  CheckField {
    id:consent;objectName:"runtime-change-consent";width:parent.width
    visible:root.changed && root.stopped;enabled:root.writable
    text:"Use this build on the next start. Keep the pier stopped for now."
  }
  Flow {
    width:parent.width;spacing:Style.space(6)
    ActionButton {
      objectName:"submit-runtime-change";visible:root.changed;primary:true
      text:root.service && root.service.currentAction==="runtime-change" ? "Selecting build…" : "Save build"
      enabled:root.stopped && root.writable && root.changed && consent.checked && Model.hasFeature(root.connection,"runtime-transition-v1")
      onClicked:{
        if (!enabled) return
        if (root.service.selectRuntime(root.connection,root.instance,choice.selectedProfile || "vere-4.6-5a7614f")) root.submitted()
        else {
          consent.checked=false
          root.notice="The build was not changed. Refresh the ship and review its settings again."
        }
      }
    }
    ActionButton {objectName:"cancel-runtime-change";text:"Cancel";onClicked:root.cancelled()}
  }
  Label {width:parent.width;visible:root.notice!=="";text:root.notice;color:Design.warning}
}
