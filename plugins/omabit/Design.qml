pragma Singleton
import QtQuick
import qs.Commons as Commons

QtObject {
  function fade(c, opacity) { return Qt.rgba(c.r, c.g, c.b, opacity) }
  // Status colors need to remain legible on both dark and light Omarchy
  // themes, including the slightly tinted background inside a status badge.
  function luminance(c) {
    function linear(v) { return v<=0.04045 ? v/12.92 : Math.pow((v+0.055)/1.055,2.4) }
    return 0.2126*linear(c.r)+0.7152*linear(c.g)+0.0722*linear(c.b)
  }
  function contrast(a,b) {
    var x=luminance(a),y=luminance(b)
    return (Math.max(x,y)+0.05)/(Math.min(x,y)+0.05)
  }
  function readable(color) {
    var c=color
    for (var i=0;i<10;i++) {
      if (contrast(c,Qt.tint(surface,fade(c,0.1)))>=4.5) break
      c=Qt.tint(c,fade(ink,0.14))
    }
    return c
  }
  readonly property color background: Commons.Color.background
  readonly property color ink: Commons.Color.foreground
  readonly property bool light: luminance(background)>luminance(ink)
  readonly property color accent: readable(Commons.Color.accent)
  readonly property color muted: fade(ink,light ? 0.8 : 0.72)
  readonly property color line: fade(Commons.Color.foreground, 0.12)
  readonly property color surface: Qt.tint(Commons.Color.background, fade(Commons.Color.foreground, 0.035))
  readonly property color raised: Qt.tint(Commons.Color.background, fade(Commons.Color.foreground, 0.065))
  readonly property color success: light ? "#206342" : "#8fbc9b"
  readonly property color warning: light ? "#795013" : "#d9b778"
  readonly property color danger: readable(Commons.Color.urgent)
  function tone(value) {
    return value === "good" ? success : value === "warn" ? warning : value === "bad" ? danger : value === "accent" ? accent : muted
  }
}
