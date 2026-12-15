import QtQuick
import QtQuick.Layouts
import qs.Commons
import "Display.js" as Display
import "Workspace.js" as Workspace

Card {
  id: root
  required property var member
  property bool detailed: false
  signal inspect()
  readonly property var info: Workspace.status(member)
  readonly property var config: member.config
  readonly property var runtime: config.runtime || {}
  readonly property string runtimeName: (runtime.profile ? Display.runtimeName(runtime.profile) : Display.imageName(runtime.image))
    + (runtime.binary ? " · personal binary" : "")
  readonly property string runtimeDetails: [runtime.profile, runtime.image, runtime.binary && runtime.binary.sha256,
    member.image_id].filter(function(s){return !!s}).join("\n")
  implicitHeight: description.implicitHeight+Style.space(28)
  Column {
    id: description
    anchors.left: parent.left; anchors.right: parent.right; anchors.top: parent.top
    anchors.margins: Style.space(14); spacing: Style.space(7)
    RowLayout {
      width: parent.width
      ShipName {
        Layout.fillWidth: true; Layout.minimumWidth: 0
        instance: ({mode:"fake",ship:root.config.ship})
        font.bold: true
        font.pixelSize: Style.space(root.detailed ? 22 : 16)
      }
      StatusBadge { text:root.info.label; tone:root.info.tone; hint:root.info.detail }
      ActionButton {
        visible: !root.detailed; text:"›"; quiet:true; compact:true
        objectName:"workspace-inspect-"+root.config.id
        hint:"Inspect "+root.config.ship+" · "+root.config.id
        Accessible.name: hint
        onClicked: root.inspect()
      }
    }
    Readout {
      width:parent.width; visible:root.config.id!==root.config.ship.replace(/^~/,"")
      value:root.config.id; secondary:true; caption:true
    }
    Readout {
      width:parent.width; color:root.info.tone==="bad" ? Design.danger : Design.warning
      visible:root.info.tone==="warn" || root.info.tone==="bad"; value:root.info.detail
    }
    Label {
      width:parent.width
      text:"RAM "+Display.bytes(root.member.memory_bytes)+" / "+root.config.memory_gib+" GiB"
        +"    CPU "+Display.amount(root.member.cpu_cores)+" / "+Display.count(root.config.cpu_cores,"core")
    }
    Readout {
      objectName:"workspace-runtime-"+root.config.id
      width:parent.width; secondary:true
      value:"Loom "+root.config.loom+" · "+root.runtimeName+" · conn.sock "+(root.config.native_control ? "on" : "off")
      hint:root.runtimeDetails
    }
    Label {
      width:parent.width; visible:root.detailed; secondary:true
      text:(root.member.published_http_port ? "HTTP on runner loopback · "+root.member.published_http_port : "HTTP unpublished")
        +(root.config.snapshot_minutes ? "    Snapshots every "+Display.count(root.config.snapshot_minutes,"minute") : "")
    }
    Readout {width:parent.width;visible:root.detailed && !!root.config.pill;value:"Pill · "+(root.config.pill || "")}
    Readout {width:parent.width;visible:root.detailed && !!root.member.pier;secondary:true;caption:true;text:"Pier · "+Display.path(root.member.pier);hint:root.member.pier || ""}
    Label {width:parent.width;visible:root.detailed && !!root.config.native_control;caption:true;secondary:true;text:"Native control is local to this pier at .urb/conn.sock"}
  }
}
