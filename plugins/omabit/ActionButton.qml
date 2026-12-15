import QtQuick
import QtQuick.Controls as Controls
import qs.Commons
import "Display.js" as Display

Controls.Button {
  id: root
  property bool primary: false
  property bool quiet: false
  property bool danger: false
  property string hint: ""
  property bool compact: false
  hoverEnabled: true
  implicitHeight: Math.max(Style.space(compact ? 28 : 36),implicitContentHeight+topPadding+bottomPadding)
  leftPadding: Style.space(compact ? 9 : 14)
  rightPadding: leftPadding
  topPadding: Style.space(compact ? 4 : 6)
  bottomPadding: topPadding
  contentItem: Label {
    text: Display.summary(root.text)
    wrapMode: Text.NoWrap
    elide: Text.ElideRight
    horizontalAlignment: Text.AlignHCenter
    verticalAlignment: Text.AlignVCenter
    color: !root.enabled ? Design.fade(Design.ink,Design.light ? 0.61 : 0.53)
      : root.primary ? Design.background : root.danger ? Design.danger : Design.ink
    font.bold: root.primary
  }
  background: Rectangle {
    radius: Style.space(6)
    color: !root.enabled ? (root.primary ? Design.fade(Design.accent,0.1) : "transparent")
      : root.primary ? Design.accent : root.down || root.hovered ? Design.raised : root.quiet ? "transparent" : Design.surface
    border.width: root.activeFocus ? 2 : 1
    border.color: root.activeFocus ? Design.accent : root.quiet && !root.hovered ? "transparent"
      : root.enabled ? Design.line : Design.fade(Design.ink,0.075)
    Behavior on color { ColorAnimation { duration: 100 } }
  }
  HoverHandler { id: disabledHover; enabled: !root.enabled && !!root.hint }
  Hint {
    text: root.hint || (root.contentItem && (root.contentItem.truncated || root.contentItem.text !== root.text) ? root.text : "")
    visible: (root.hovered || disabledHover.hovered || root.visualFocus) && !!text
  }
  Accessible.name: text
  Accessible.description: hint
}
