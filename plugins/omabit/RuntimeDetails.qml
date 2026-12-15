import QtQuick
import qs.Commons
import "Display.js" as Display
import "Model.js" as Model

Column {
  id: root
  property var connection
  property var instance
  property double now: Date.now()
  readonly property var diagnostic: instance && instance.runtime_status || ({})
  readonly property var operation: diagnostic.last_operation || null
  function profile(p) {
    if (!p) return "Unavailable"
    if (p.id==="vere-4.6-5a7614f" || p.id==="vere-4.6-jsonfix-0774857c") return Display.runtimeName(p.id)
    if (p.vere_version) return Display.summary((/^local-/.test(p.id) ? "Local build · " : "")+"Vere "+String(p.vere_version).replace(/-[a-f0-9]{7,}$/i,""))
    return Display.runtimeName(p.id)
  }
  function reference(p) {
    return p ? [p.vere_version,p.id,p.binary_sha256].filter(Boolean).join("\n") : ""
  }
  spacing: Style.space(10)
  CardTitle {text:"Runtime details"}
  Readout {
    objectName:"runtime-profile-details";width:parent.width
    text:"Requested runtime · "+root.profile(root.diagnostic.requested_runtime)
      +"\nRecorded launch · "+(root.diagnostic.launch_runtime ? root.profile(root.diagnostic.launch_runtime) : "None recorded")
    hint:[root.diagnostic.requested_runtime && "Requested: "+root.reference(root.diagnostic.requested_runtime),
          root.diagnostic.launch_runtime && "Launch: "+root.reference(root.diagnostic.launch_runtime),
          root.diagnostic.observed_image_id && "Image: "+root.diagnostic.observed_image_id].filter(Boolean).join("\n")
  }
  Label {
    width:parent.width;color:Design.warning;visible:!!root.diagnostic.requested_runtime && !!root.diagnostic.requested_runtime.requirement
    text:"This pier requires the reviewed JSON decoder fix. Stock Vere can crash during replay. Keep this runtime and your recovery backups."
  }
  Readout {
    objectName:"runtime-status-detail";width:parent.width;caption:true;secondary:true
    value:Model.runtimeDetail(root.instance)
    text:Display.summary(root.diagnostic.native_control_socket
      ? value.replace(root.diagnostic.native_control_socket,Display.path(root.diagnostic.native_control_socket)) : value)
  }
  Readout {
    width:parent.width;caption:true;secondary:true;visible:!!root.operation
    text:root.operation ? "Started "+Model.humanTime(root.operation.created_at,root.now)
      +(root.operation.finished_at ? " · Finished "+Model.humanTime(root.operation.finished_at,root.now) : " · Elapsed "+Math.max(0,Math.floor((root.now-Date.parse(root.operation.created_at))/1000))+"s") : ""
    hint:root.operation ? "Operation\n"+root.operation.id : ""
  }
  Readout {
    width:parent.width;caption:true;secondary:true;visible:!!root.diagnostic.container_id
    value:"Container · "+(root.diagnostic.container_kind || "runtime")
      +(root.diagnostic.observed_at ? " · Observed "+Model.humanTime(root.diagnostic.observed_at,root.now) : "")
    hint:root.diagnostic.container_id || ""
  }
  Readout {
    width:parent.width;caption:true;secondary:true;visible:!!root.instance
    value:root.instance ? Model.resourceText(root.instance,root.now) : ""
    hint:root.instance && root.instance.resources && root.instance.resources.container_id
      ? "Sampled container\n"+root.instance.resources.container_id+"\n"+root.instance.resources.observed_at : ""
  }
  CardTitle {text:"Runner and network"}
  Readout {
    width:parent.width;visible:!!root.instance && !!root.connection
    value:root.connection && root.instance ? root.connection.name+" · "+(root.connection.access_role || "Unknown access")
      +"\nDesired / observed · "+root.instance.desired_state+" / "+root.instance.observed_state
      +"\nConfigured / applied · "+root.instance.config_revision+" / "+root.instance.applied_revision : ""
    hint:root.connection ? "Runner\n"+root.connection.runner_id+(root.instance && root.instance.active_operation_id ? "\nActive operation\n"+root.instance.active_operation_id : "") : ""
  }
  Readout {
    width:parent.width;caption:true;secondary:true
    value:root.instance && root.instance.endpoint ? "Endpoint · "+root.instance.endpoint : "No endpoint reported"
  }
  Label {
    width:parent.width;caption:true;secondary:true
    text:!root.instance ? "" : root.instance.project_id ? "Ames uses this project's shared network."
      : root.instance.ames_published ? "Ames UDP is published on the host. HTTP is loopback-only."
      : root.instance.mode!=="fake" ? "Outbound Ames is enabled. The guest UDP port is private."
      : "This fake uses container loopback for Ames. Outbound HTTP is available. Each fake needs its own pier."
  }
  HostCompatibility {
    objectName:"runtime-host-compatibility";width:parent.width;details:true
    report:Model.hostCompatibility(root.connection)
    envelope:root.connection ? root.connection.host_compatibility || null : null
    problem:Model.hostCompatibilityHint(root.connection,root.now)
    now:root.now
  }
}
