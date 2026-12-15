import QtQuick
import "Model.js" as Model
import "Display.js" as Display

Label {
  id: root
  property var instance: null
  property bool compact: false
  property bool hintEnabled: true
  readonly property string fullName: Model.instanceTitle(instance)
  text: Display.shipName(fullName)
  Accessible.name: fullName
  font.italic: !!instance && instance.mode === "fake"
  wrapMode: compact ? Text.NoWrap : Text.Wrap
  elide: compact ? Text.ElideMiddle : Text.ElideNone
  HoverHandler { id: hover }
  Hint { text: root.fullName; visible: root.hintEnabled && (root.text!==root.fullName || root.truncated) && hover.hovered }
}
