import QtQuick
import qs.Commons
import "Display.js" as Display

Column {
  id:root
  property var service:null
  property string version:""
  property var report:null
  property bool expanded:false
  visible:!!service && !!service.bootstrap
  spacing:Style.space(8)
  function refresh() {report=service && service.bootstrap ? service.bootstrap.diagnostic() : null}
  onServiceChanged:refresh()
  Component.onCompleted:refresh()
  Timer {interval:1000;repeat:true;running:root.visible;onTriggered:root.refresh()}
  Readout {width:parent.width;color:Design.danger;visible:!!text;value:root.report ? root.report.error || "" : ""}
  ActionButton {
    visible:!!root.report && !!root.report.error
    text:"Retry desktop activation";onClicked:root.service.bootstrap.retry()
  }
  ActionButton {
    objectName:"desktop-details-toggle";quiet:true;compact:true
    text:root.expanded ? "Desktop details −" : "Desktop details +";onClicked:root.expanded=!root.expanded
  }
  Column {
    width:parent.width;spacing:Style.space(6);visible:root.expanded
    Readout {
      width:parent.width
      value:root.service ? "Omabit "+root.version+" · "+root.service.distributionChannel+" · "+root.service.releaseLabel : ""
    }
    Readout {
      width:parent.width;caption:true;secondary:true
      value:root.report ? "Profile · "+root.report.profile+" · "+root.report.phase
        +(root.report.loaded_version!==root.version ? "\nLoaded · "+(root.report.loaded_version || "Starting") : "")
        +(root.report.requested_version!==root.report.loaded_version ? " · requested "+root.report.requested_version : "") : ""
      hint:root.report ? "Release: "+(root.report.loaded_release || "Pending")+"\nSource: "+(root.report.source_commit || "Pending")
        +(root.report.development ? "\nBuild: "+root.report.development.label : "") : ""
    }
    Label {
      width:parent.width;caption:true;secondary:true
      text:root.report ? "Collector · "+(root.report.observing ? "Observing" : "Reconnecting")+" · "+Display.count(root.report.runners,"runner")+" · "+Display.count(root.report.ships,"ship") : ""
    }
    Label {
      width:parent.width;caption:true;secondary:true;visible:!!root.service && root.service.distributionChannel!=="stable"
      text:"Update this channel from the installed checkout with scripts/omabit-channel.py update. The standard plugin updater follows master."
    }
  }
}
