import QtQuick
import QtQuick.Controls as Controls
import qs.Commons
import "Display.js" as Display

Controls.TextArea {
  id: root
  // An explicitly requested private original is a byte representation.
  // Bind both fields at once so switching views can't accidentally format
  // a private original or pass it to a tooltip.
  required property var source
  readonly property var display: !source || source.verbatim ? null : Display.logView(source.text)
  text: !source ? "" : source.verbatim ? source.text : display ? display.text : ""
  textFormat: TextEdit.PlainText
  readOnly: true
  selectByMouse: true
  wrapMode: TextEdit.WrapAnywhere
  color: Design.ink
  selectionColor: Design.accent
  selectedTextColor: Design.background
  font.family: "monospace"
  font.pixelSize: Style.space(12)
  background: Rectangle {color:Design.background;radius:Style.space(5)}
  HoverHandler {id:hover;enabled:!!root.display}
  Hint {
    text:hover.hovered && !!root.display && root.selectionStart===root.selectionEnd
      ? Display.logHint(root.display,root.positionAt(hover.point.position.x,hover.point.position.y)) : ""
    visible:!!text
  }
}
