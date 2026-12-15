import QtQuick
import QtQuick.Layouts
import qs.Commons
import "Workspace.js" as Workspace

Card {
  id: root
  required property var member
  property bool detailed: false
  readonly property var info: Workspace.status(member)
  readonly property var config: member.config
  readonly property var runtime: config.runtime || {}
  implicitHeight: description.implicitHeight+Style.space(28)
  function amount(value, unit) { return value===undefined || value===null ? "Unknown" : Number(value).toFixed(2)+" "+unit }
  Column {
    id:description
    anchors.left:parent.left; anchors.right:parent.right; anchors.top:parent.top
    anchors.margins:Style.space(14); spacing:Style.space(7)
    RowLayout {
      width:parent.width
      ShipName {
        Layout.fillWidth:true; Layout.minimumWidth:0
        instance:({mode:"fake",ship:root.config.ship})
        font.bold:true
        font.pixelSize:root.detailed ? Style.space(22) : Style.font.bodySmall
      }
      StatusBadge {text:root.info.label;tone:root.info.tone}
    }
    Label {width:parent.width;text:root.config.id;secondary:true}
    Label {width:parent.width;text:"Loom "+root.config.loom+" · RAM cap "+root.config.memory_gib+" GiB · CPU cap "+root.config.cpu_cores+" · conn.sock "+(root.config.native_control ? "enabled" : "disabled")}
    Label {
      width:parent.width; secondary:true
      text:"Usage: "+(root.member.memory_bytes==null ? "Unknown" : root.amount(root.member.memory_bytes/1073741824,"GiB"))+" · "+root.amount(root.member.cpu_cores,"cores")
    }
    Label {width:parent.width;secondary:true;text:"Runtime: "+(root.runtime.profile || root.runtime.image || "Unknown")}
    Label {
      width:parent.width; visible:root.detailed; secondary:true
      text:"HTTP on runner loopback: "+(root.member.published_http_port || "Not published")+" · Snapshot interval: "+root.config.snapshot_minutes+" min"
    }
    Label {width:parent.width;visible:root.detailed && !!root.config.pill;secondary:true;text:"Configured pill: "+(root.config.pill || "")}
    Label {width:parent.width;visible:root.detailed && !!root.member.pier;caption:true;secondary:true;text:"Pier: "+(root.member.pier || "")}
    Label {width:parent.width;visible:root.detailed && !!root.config.native_control;caption:true;secondary:true;text:"Native control: .urb/conn.sock inside this pier"}
    Label {width:parent.width;visible:!!root.member.image_id;caption:true;secondary:true;text:"Image: "+(root.member.image_id || "")}
    Label {width:parent.width;visible:!!root.member.error || !!root.member.oom_killed;text:root.info.detail;color:Design.warning}
  }
}
