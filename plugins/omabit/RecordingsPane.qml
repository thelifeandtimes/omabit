import QtQuick
import QtQuick.Controls as Controls
import QtQuick.Layouts
import qs.Commons
import "Recordings.js" as RecordingModel
import "Display.js" as Display

Card {
  id:root
  objectName:"recordings-pane"
  property var service
  property var connection
  property var instance
  property bool active:false
  property alias controller:reader
  function tailLabel(tail) {
    switch(tail) {
      case "snapshot-eof": return "End of saved output"
      case "not-scanned": return "More output may be available"
      case "incomplete": return "Incomplete recording"
      case "corrupt": return "Damaged recording"
      default: return "Coverage unknown"
    }
  }
  implicitHeight:content.implicitHeight+Style.space(32)
  Recordings {id:reader;service:root.service;connection:root.connection;instance:root.instance;active:root.active}
  Column {
    id:content
    anchors.left:parent.left;anchors.right:parent.right;anchors.top:parent.top;anchors.margins:Style.space(16)
    spacing:Style.space(12)
    CardTitle {text:"Saved runtime recordings"}
    Label {width:parent.width;visible:reader.available;secondary:true;text:"Review earlier launches, including removed containers. A saved session may have incomplete or missing output."}
    Label {width:parent.width;visible:!reader.available;secondary:true;text:"Recordings require an available operator connection and a runner that supports retained recordings."}
    SwitchField {
      objectName:"recordings-private-consent";text:"Allow private recording reads for this selection"
      checked:reader.consent;enabled:reader.available;visible:reader.available
      onToggled:reader.consent=checked
    }
    Label {visible:reader.available;width:parent.width;caption:true;secondary:true;text:"Output can contain private data even after redaction. Review it before sharing. Originals require a separate choice. Reading never starts a capture."}
    Flow {
      width:parent.width;spacing:Style.space(8);visible:reader.available && reader.consent
      ActionButton {objectName:"recordings-history";text:"Read history";enabled:reader.available && reader.consent && !reader.busy;onClicked:reader.readHistory(false)}
      ActionButton {objectName:"recordings-next-history";text:"Next saved sessions";visible:!!reader.history && !!reader.history.next_job_id;enabled:reader.available && reader.consent && !reader.busy;onClicked:reader.readHistory(true)}
      ActionButton {objectName:"recordings-controls";text:"Read retention settings";enabled:reader.controlsAvailable && reader.consent && !reader.busy;onClicked:reader.readControls()}
    }
    Label {width:parent.width;visible:reader.busy;text:"Reading recordings…";caption:true;secondary:true}
    Readout {objectName:"recordings-error";width:parent.width;visible:!!reader.error;value:reader.error;color:Design.danger}
    Label {width:parent.width;visible:!!reader.history && !reader.history.sessions.length;text:"No sessions saved in this part of the history. Output may still have existed.";secondary:true}
    Repeater {
      model:reader.history ? reader.history.sessions : []
      ActionButton {
        required property var modelData
        required property int index
        width:content.width
        objectName:"recording-session-"+modelData.job_id
        text:"Session "+(index+1)+" · "+Display.localTime(modelData.created_at)
        hint:modelData.created_at+"\nOperation: "+modelData.operation_id+"\nJob: "+modelData.job_id
        primary:!!reader.selected && reader.selected.job_id===modelData.job_id
        enabled:reader.available && reader.consent && !reader.busy
        onClicked:reader.selectJob(modelData)
      }
    }
    Column {
      width:parent.width;spacing:Style.space(10);visible:!!reader.selected
      Readout {
        width:parent.width;caption:true;secondary:true
        text:reader.selected ? "Choose what to read from this session." : ""
        hint:reader.selected ? reader.selected.created_at+"\nJob: "+reader.selected.job_id+"\nContainer: "+reader.selected.container_id : ""
      }
      Flow {
        width:parent.width;spacing:Style.space(8)
        ActionButton {objectName:"recording-read-redacted";text:"Redacted output";primary:true;enabled:reader.available && reader.consent && !reader.busy;onClicked:reader.readWindow("redacted",false)}
        ActionButton {objectName:"recording-read-original";text:"Private original · base64";enabled:reader.available && reader.consent && !reader.busy;onClicked:reader.readWindow("original",false)}
        ActionButton {objectName:"recording-next-window";text:"Next window →";visible:!!reader.window && !!reader.window.next;enabled:reader.available && reader.consent && !reader.busy;onClicked:reader.readWindow(reader.window.representation,true)}
      }
    }
    Column {
      width:parent.width;spacing:Style.space(8);visible:!!reader.window
      Readout {
        objectName:"recording-coverage";width:parent.width;caption:true;secondary:true
        color:reader.window && ["corrupt","incomplete"].indexOf(reader.window.tail)>=0 ? Design.warning : Design.muted
        value:!reader.window ? "" : Display.count(reader.window.frame_count,"frame")+" · "+root.tailLabel(reader.window.tail)
          +"\nProcess exit "+(reader.window.status.exit_saved===true ? "recorded" : "not established")
          +" · "+(reader.window.status.closed_durably===true ? "Close saved" : "Close not confirmed")
        hint:reader.window ? "Saved state: "+reader.window.status.state+"\nStorage: "+reader.window.status.session_storage
          +"\n"+(reader.window.status.writer_present ? "Writer lock present. Health is unverified." : "No writer lock observed. This does not prove exit.")
          +"\nCoverage: "+reader.window.tail : ""
      }
      Label {width:parent.width;visible:!!reader.window && !reader.window.status.exit_saved;text:"Output may end before the process exits.";caption:true;secondary:true}
      Label {width:parent.width;visible:!!reader.window && reader.window.representation==="original";text:"Private originals · unchanged octets encoded as base64. This view does not decode or execute terminal control sequences.";caption:true;color:Design.warning}
      Controls.ScrollView {
        width:parent.width;height:Style.space(300);contentWidth:availableWidth
        LogTextArea {
          objectName:"recording-window-text"
          source:reader.window ? {text:RecordingModel.windowText(reader.window),verbatim:reader.window.representation==="original"} : null
        }
      }
    }
    Column {
      width:parent.width;spacing:Style.space(8);visible:!!reader.controls
      Label {width:parent.width;text:!reader.controls ? "" : "Recording pilot: "+(reader.controls.pilot_enabled ? "enabled for new ordinary launches" : "not enabled")+"\n"+reader.controls.state.policy.max_jobs+" job limit · "+RecordingModel.bytes(reader.controls.state.policy.max_session_bytes)+" per session\nHost limit "+RecordingModel.bytes(reader.controls.state.policy.host_max_raw_bytes)+" · default ship limit "+RecordingModel.bytes(reader.controls.state.policy.instance_max_raw_bytes)+"\nFree-space floor "+RecordingModel.bytes(reader.controls.state.policy.reserve_free_bytes)+" · "+reader.controls.state.pins.length+" saved incident/owner pins";caption:true;secondary:true}
      Label {objectName:"recording-capacity";width:parent.width;text:!reader.controls ? "" : reader.controls.capacity_status==="available" ? "Admission commitments: "+RecordingModel.bytes(reader.controls.capacity.committed_bytes)+" across "+reader.controls.capacity.jobs+" retained jobs. Every job charges its full original maximum, including closed jobs; this is not measured disk use." : reader.controls.capacity_status==="unknown" ? "Capacity unknown · new recording admissions are refused. Preserve the saved jobs and investigate their storage." : "Pilot disabled · saved history may still be available.";caption:true;secondary:true}
      Readout {objectName:"recording-storage-usage";width:parent.width;value:RecordingModel.usageText(reader.controls,root.instance ? root.instance.id : "");caption:true;secondary:true}
      Label {width:parent.width;text:"Reading keeps saved data intact. Nothing expires automatically. Settings changes affect future recordings only.";caption:true;secondary:true}
    }
  }
}
