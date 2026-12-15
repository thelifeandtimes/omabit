import QtQuick
import QtQuick.Controls as Controls
import QtQuick.Layouts
import qs.Commons

Card {
  id: root
  property var updater: null
  property bool detailsOpen: false
  width: parent.width
  implicitHeight: contents.implicitHeight + Style.space(32)
  Column {
    id: contents
    anchors.left:parent.left;anchors.right:parent.right;anchors.top:parent.top;anchors.margins:Style.space(16)
    spacing:Style.space(10)
    CardTitle { width:parent.width;text:"Service updates" }
    Label { width:parent.width;secondary:true;text:"Check whether the local runner needs an update to match your desktop." }
    Label { width:parent.width;caption:true;secondary:true;text:"Updates require OS authorization. They preserve ships, keys, Docker packages and runtimes." }
    Readout { objectName:"service-upgrade-builds";width:parent.width;visible:root.detailsOpen && !!root.updater && !!root.updater.status;caption:true;secondary:true;value:visible ? "Installed build: " + root.updater.status.installed_build + " · Selected update: " + root.updater.status.target_build : "" }
    RowLayout {
      width:parent.width
      Controls.BusyIndicator { running:!!root.updater && root.updater.busy;visible:running;implicitWidth:Style.space(24);implicitHeight:Style.space(24) }
      Readout { objectName:"service-upgrade-progress";Layout.fillWidth:true;Layout.minimumWidth:0;value:root.updater ? root.updater.message : "" }
    }
    Readout { objectName:"service-upgrade-error";width:parent.width;visible:!!root.updater && !!root.updater.error;value:root.updater ? root.updater.error : "";color:Design.danger }
    Flow {
      width:parent.width;spacing:Style.space(8)
      ActionButton { objectName:"service-upgrade-check";text:"Check services";enabled:!!root.updater && root.updater.canStart;onClicked:root.updater.check() }
      ActionButton { objectName:"service-upgrade-details";text:root.detailsOpen ? "Hide details" : "Technical details";quiet:true;visible:!!root.updater && !!root.updater.status;onClicked:root.detailsOpen=!root.detailsOpen }
      ActionButton { objectName:"service-upgrade-apply";text:root.updater && root.updater.status && root.updater.status.pending ? "Retry service update" : "Update services";primary:true;visible:!!root.updater && !!root.updater.status && root.updater.status.available;enabled:!!root.updater && root.updater.canStart;onClicked:root.updater.upgrade() }
    }
  }
}
