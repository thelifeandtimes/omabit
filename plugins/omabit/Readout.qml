import QtQuick
import "Display.js" as Display

// Use for a display value with optional technical context. The caller can
// specify a more informative text and keep the exact reference in hint.
Label {
  id: root
  property string value: ""
  property string hint: value && value !== text ? value : truncated ? text : ""
  text: Display.summary(value)
  Accessible.description: hint
  HoverHandler { id: hover; enabled: root.hint !== "" }
  Loader {
    objectName:"readout-hint"
    active: hover.hovered && root.hint !== ""
    sourceComponent: Hint { parent: root; text: root.hint; visible: true }
  }
}
