import QtQuick
import QtQuick.Controls as Controls
import qs.Commons
import "Display.js" as Display

Rectangle {
  id: root
  property string text: "Unknown"
  property string tone: "muted"
  property string hint: ""
  property bool dotOnly: false
  property bool flat: false
  readonly property color tint: Design.tone(tone)
  implicitWidth: dotOnly ? Style.space(10) : row.implicitWidth + (flat ? 0 : Style.space(16))
  implicitHeight: dotOnly ? Style.space(10) : flat ? row.implicitHeight : Math.max(Style.space(24),row.implicitHeight+Style.space(6))
  radius: height / 2
  color: dotOnly ? tint : flat ? "transparent" : Design.fade(tint, 0.1)
  Row {
    id: row
    visible: !root.dotOnly
    anchors.centerIn: parent
    spacing: Style.space(6)
    Rectangle { width: Style.space(6); height: width; radius: width / 2; color: root.tint; anchors.verticalCenter: parent.verticalCenter }
    Label { id: label; text: Display.summary(root.text); color: root.tint; caption: true; anchors.verticalCenter: parent.verticalCenter }
  }
  HoverHandler { id: hover }
  Hint { text: root.hint || (label.text !== root.text ? root.text : ""); visible: hover.hovered && !!text }
  Accessible.name: text
  Accessible.description: hint
}
