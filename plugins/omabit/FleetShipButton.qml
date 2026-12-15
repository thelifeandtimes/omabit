import QtQuick
import QtQuick.Layouts
import qs.Commons
import "Model.js" as Model
import "Display.js" as Display

ActionButton {
  id: root
  required property var ship
  required property var statusInfo
  required property bool selectedInView
  property string itemKey: ship.id
  property bool nested: false
  objectName: "fleet-select-"+itemKey
  width: parent.width
  quiet: true
  text: Model.instanceTitle(ship)
  leftPadding: Style.space(nested ? 26 : 14)
  rightPadding: Style.space(6)
  implicitHeight: navLabels.implicitHeight + topPadding + bottomPadding
  hint: (ship.ship || "") + " · " + ship.id + "\n" + statusInfo.label
    + (statusInfo.detail && statusInfo.detail !== statusInfo.label ? "\n"+statusInfo.detail : "")
  Accessible.name: text+" · "+ship.id+" · "+statusInfo.label
  contentItem: RowLayout {
    spacing: Style.space(8)
    StatusBadge { objectName:"fleet-status-"+root.itemKey; dotOnly:true; tone:root.statusInfo.tone; text:root.statusInfo.label }
    Column {
      id: navLabels
      Layout.fillWidth: true
      Layout.minimumWidth: 0
      spacing: Style.space(3)
      ShipName { objectName:"nav-ship-"+root.itemKey; width:parent.width; instance:root.ship; compact:true; hintEnabled:false; font.bold:root.selectedInView }
      Label { width:parent.width; text:Display.summary(root.ship.id); visible:text!=="…" && root.ship.id!==(root.ship.ship || "").replace(/^~/,""); caption:true; secondary:true; elide:Text.ElideRight; wrapMode:Text.NoWrap }
    }
    Label { objectName:"fleet-marker-"+root.itemKey; text:root.selectedInView ? "›" : ""; color:Design.accent }
  }
}
