import QtQuick
import qs.Commons
import "Model.js" as Model

Column {
  id: root
  property var service
  property var connection
  property var instance
  property var target: null
  property string targetRunner: ""
  property string targetName: ""
  property string targetPath: ""
  property bool submitted: false
  property bool showTrigger: true
  readonly property string selection:connection && instance ? JSON.stringify([connection.runner_id,instance.id]) : ""
  function closeReview() {
    target=null
    targetPath=""
    confirmation.text=""
  }
  onSelectionChanged:closeReview()
  onVisibleChanged:if(!visible)closeReview()
  function review() {
    if (!service || service.busy || !Model.canDeletePier(connection,instance,service.now)) return false
    targetName=connection.name;targetPath=Model.absolutePierPath(connection,instance.pier_path)
    target=JSON.parse(JSON.stringify(instance));targetRunner=connection.runner_id;submitted=false;confirmation.text=""
    return true
  }
  spacing: Style.space(8)
  readonly property bool current: !!target && !!connection && connection.runner_id===targetRunner && connection.name===targetName && !!instance && instance.id===target.id && instance.pier_path===target.pier_path && Model.absolutePierPath(connection,instance.pier_path)===targetPath && instance.config_revision===target.config_revision && instance.ship===target.ship
  ActionButton { objectName: "delete-pier-review"; visible: root.showTrigger; text: root.instance && root.instance.delete_pending ? "Continue pier deletion…" : "Delete pier…"; enabled: root.service && !root.service.busy && Model.canDeletePier(root.connection,root.instance,root.service.now); onClicked: root.review() }
  Column {
    width: parent.width; spacing: Style.space(8); visible: !!root.target
    Readout {
      width:parent.width;color:Design.danger;font.bold:true
      text:root.target ? "Permanently delete "+root.target.id+" ("+(root.target.ship || "uninitialized")+") on "+root.targetName+"?" : ""
      hint:root.targetRunner
    }
    Label {width:parent.width;wrapMode:Text.WrapAnywhere;text:root.targetPath}
    Label {width:parent.width;color:Design.danger;text:"This removes all pier data and the registration. Operation history stays. You cannot undo this."}
    Field { id: confirmation; objectName: "delete-pier-name"; width: parent.width; placeholderText: "Type the exact instance name"; enabled: !root.submitted && !root.service.busy }
    ActionButton { objectName: "delete-pier-submit"; text: root.submitted ? "Deletion submitted — inspect activity" : "Permanently delete pier"; enabled: root.current && !root.submitted && !root.service.busy && confirmation.text===root.target.id && Model.canDeletePier(root.connection,root.instance,root.service.now); onClicked: if(root.service.deletePier(root.connection,root.target,confirmation.text))root.submitted=true }
    ActionButton { objectName: "delete-pier-close"; text: "Close deletion review"; quiet: true; onClicked: root.closeReview() }
    Label { width: parent.width; visible: !root.current; text: "The selected instance changed or was removed. Open a fresh review before deleting."; secondary: true }
  }
}
