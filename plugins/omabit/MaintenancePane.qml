import QtQuick
import QtQuick.Controls as Controls
import QtQuick.Layouts
import qs.Commons
import "Model.js" as Model
import "Display.js" as Display

Column {
  id: root
  property var service
  property var connection
  property var instance
  property var retentionTarget: null
  property var handledInspections: ({})
  property int reviewGeneration: 0
  property string section: "manual"
  signal revealRequested(var item)
  readonly property alias routinePane: routinePolicy
  readonly property string selectionKey: Model.inspectionKey(connection,instance)
  readonly property var inspection: service ? service.inspections[Model.inspectionKey(connection,instance)] || null : null
  readonly property bool inspecting: Model.inspectionPending(inspection)
  readonly property string lifecycle: service ? service.lifecycleKind(connection,instance) : ""
  onSelectionKeyChanged: clearReview()
  onVisibleChanged: if (!visible) clearReview()
  onSectionChanged: reviewGeneration++
  spacing: Style.space(16)
  Label { width: parent.width; visible: root.instance && root.instance.mode === "comet" && !Model.hasFeature(root.connection,"comet-prune-prefix"); text: "This runner supports comet history previews only. Update the runner for confirmed history removal."; color: Design.warning }
  function clearReview() { reviewGeneration++; retentionTarget = null; consent.checked = false; if (service) service.clearEpochPreview() }
  function runMaintenance(kind) {
    if (!service || !service.observing || service.busy || lifecycle || ["pack","meld","roll"].indexOf(kind)<0 || !Model.canOperate(connection,instance,kind,service.now)) return false
    var target=Model.maintenanceTarget(connection,instance,kind,service.now)
    if (!service.maintain(target)) return false
    clearReview()
    return true
  }
  function reviewRetention(c, i) { clearReview(); retentionTarget = Model.epochTarget(c,i,service.now); Qt.callLater(function(){if (root.visible && root.retentionTarget) root.revealRequested(historyReview)}) }
  function selectCutoff(name) { service.clearEpochPreview(); consent.checked = false; retentionTarget = Model.selectedEpochTarget(retentionTarget,name) }
  function queueInspectionReview() {
    var owner=service, handled=Object.assign({},handledInspections)
    if (!owner) return
    Object.keys(owner.inspections).forEach(function(key) {
      var target=owner.inspections[key]
      if (!target || target.status!=="ready") return
      var request=JSON.stringify([target.runner,target.connection,target.instance,target.revision,target.request])
      if (handled[request]) return
      // Consume each completion once, including completions while hidden or on
      // another ship. Reconnects must not reopen old or explicitly closed reviews.
      handled[request]=true
      if (!root.visible || root.section!=="manual" || key!==root.selectionKey) return
      var selected=Object.freeze(Object.assign({},target)), generation=root.reviewGeneration
      // Reconciliation emits from inside connectionsChanged, before the monitor's
      // connection/instance bindings have necessarily reached the new snapshot.
      Qt.callLater(function(){root.openInspectionReview(owner,selected,generation)})
    })
    handledInspections=handled
  }
  function openInspectionReview(owner,target,generation) {
    if (service!==owner || reviewGeneration!==generation || !visible || section!=="manual" || !owner.observing) return
    if (!connection || !instance || connection.runner_id!==target.runner || connection.name!==target.connection || instance.id!==target.instance || instance.config_revision!==target.revision) return
    var latest=owner.inspections[selectionKey]
    if (!latest || latest.status!=="ready" || latest.request!==target.request || latest.revision!==target.revision || latest.operation!==target.operation) return
    // Start from pending so a missing receipt cannot reuse a retained ready state.
    if (Model.inspectionStatus(owner.connections,Object.assign({},target,{status:"queued"}),owner.now).status!=="ready" || !Model.canReviewEpochs(connection,instance,owner.now)) return
    var review=Model.epochTarget(connection,instance,owner.now)
    if (!Model.currentEpochTarget(owner.connections,review,owner.now)) return
    reviewRetention(connection,instance)
  }
  Connections {
    target: root.service
    function onEpochPreviewChanged() { consent.checked = false }
    function onCanConfirmPruneChanged() { if (!root.service.canConfirmPrune) consent.checked = false }
    function onInspectionsChanged() { root.queueInspectionReview() }
  }
  RowLayout {
    ActionButton { text: "Manual"; compact:true; primary: root.section === "manual"; onClicked: root.section = "manual" }
    ActionButton { text: "Routine"; compact:true; primary: root.section === "routine"; onClicked: { root.clearReview(); root.section = "routine"; Qt.callLater(function(){root.revealRequested(routinePolicy)}) } }
  }
  Readout { objectName: "maintenance-wait-status"; width: parent.width; visible: !!(root.instance && root.instance.maintenance && root.instance.maintenance.wait); value: Model.maintenanceWaitText(root.instance && root.instance.maintenance ? root.instance.maintenance.wait : null,root.service ? root.service.now : Date.now()); secondary: true }
  Readout {
    width:parent.width;visible:!!root.lifecycle && !!root.instance && !root.instance.active_operation_id && !root.service.busy
    value:"Waiting for the runner to confirm "+Model.operationTitle(root.lifecycle)+". Check Ship activity for progress."
    secondary:true;caption:true
  }
  RoutinePane { id: routinePolicy; width: parent.width; visible: root.section === "routine"; service: root.service; connection: root.connection; instance: root.instance }
  Column {
    width: parent.width; spacing: Style.space(14); visible: root.section === "manual"
    Label { width: parent.width; text: "Stop the ship before maintenance. It stays stopped afterward."; secondary: true }
    Repeater {
      model: [{kind:"pack",title:"Pack",description:"Compact the event database."}, {kind:"meld",title:"Meld",description:"Compact loom storage and pack events."}, {kind:"roll",title:"Roll epoch",description:"Start a new log segment with a snapshot."}]
      Card {
        id: action
        required property var modelData
        width: root.width; implicitHeight: Math.max(Style.space(66),buttons.implicitHeight+Style.space(24))
        RowLayout {
          id:buttons; anchors.fill: parent; anchors.margins: Style.space(12)
          Column { Layout.fillWidth: true; Layout.minimumWidth:0; spacing: Style.space(6)
            CardTitle { text: action.modelData.title }
            Label { width:parent.width; text: action.modelData.description; secondary: true; caption: true }
          }
          ActionButton { objectName: "run-"+action.modelData.kind; text: root.lifecycle===action.modelData.kind ? "Running "+root.lifecycle+"…" : "Run "+action.modelData.kind; enabled: !root.lifecycle && root.service && root.service.observing && !root.service.busy && Model.canOperate(root.connection,root.instance,action.modelData.kind,root.service.now); onClicked: root.runMaintenance(action.modelData.kind) }
        }
      }
    }
    Label { visible: root.instance && !!root.instance.roll_requires_run; text: "Another roll requires a healthy runtime start, followed by an explicit stop."; color: Design.warning; width: parent.width }
    Card {
      width: parent.width; implicitHeight: retain.implicitHeight + Style.space(28)
      Column {
        id: retain
        anchors.left: parent.left; anchors.right: parent.right; anchors.top: parent.top; anchors.margins: Style.space(14); spacing: Style.space(10)
        CardTitle { text: "Epoch history & retention" }
        Label { width: parent.width; text: "Review the oldest log segments for removal. The newest two epochs stay protected."; secondary: true }
        Label { width: parent.width; text: "Inspection is read-only. It leaves the ship stopped."; secondary: true; caption: true }
        Label { width: parent.width; visible: root.instance && root.instance.observed_state === "running"; text: "Stop the ship to inspect its history."; color: Design.warning }
        Flow {
          width: parent.width; spacing: Style.space(8)
          ActionButton {
            objectName:"inspect-epochs";text:root.inspecting ? "Inspecting…" : "Inspect epochs"
            enabled:!root.lifecycle && root.service && root.service.observing && !root.service.busy && !root.inspecting && Model.canOperate(root.connection,root.instance,"inspect-epochs",root.service.now)
            onClicked:if(enabled){root.clearReview();root.service.operate(root.connection,root.instance,"inspect-epochs")}
          }
          ActionButton { text: "Review retention…"; enabled: root.service && root.service.observing && !root.service.busy && Model.canReviewEpochs(root.connection,root.instance,root.service.now); onClicked: root.reviewRetention(root.connection,root.instance) }
        }
        Readout { objectName: "inspection-feedback"; width: parent.width; visible: !!root.inspection; value: root.inspection ? root.inspection.message : ""; color: root.inspection && root.inspection.status === "ready" ? Design.success : Design.accent }
      }
    }
  }
  Column {
    id: historyReview
    width: parent.width; visible: !!root.retentionTarget; spacing: Style.space(12)
    objectName: "history-review"
    Label { text: "Retained epochs · oldest to newest"; font.pixelSize: Style.space(20); font.bold: true }
    Label { width: parent.width; text: root.retentionTarget ? "Inspected " + Model.humanTime(root.retentionTarget.inventory.observed_at,root.service.now) + " · " + root.retentionTarget.inventory.entries.length + " epochs\nChoose the last old epoch to remove. Every earlier epoch is included; protected entries stay." : ""; secondary: true; caption: true }
    Repeater {
      model: root.retentionTarget ? root.retentionTarget.inventory.entries : []
      RowLayout {
        required property int index
        required property var modelData
        width: root.width
        Column {
          Layout.fillWidth: true; Layout.minimumWidth: 0; spacing: Style.space(4)
          Readout {
            width:parent.width;font.bold:true
            text:root.retentionTarget ? Model.epochLabel(index,root.retentionTarget.inventory.entries.length) : ""
            hint:Model.epochHint(root.instance,modelData.name,root.service.now)
          }
          Label { width: parent.width; text: Model.epochDate(root.instance,parent.parent.modelData.name,root.service.now); caption: true; secondary: true }
        }
        Label { text: Display.bytes(modelData.logical_bytes); caption: true; secondary: true }
        ActionButton { property var epoch: parent.modelData; objectName: "cutoff-" + epoch.name; text: epoch.protected ? "Protected" : root.retentionTarget && root.retentionTarget.cutoff && !Model.epochLess(root.retentionTarget.cutoff,epoch.name) ? "Selected" : "Remove through here"; compact: true; primary: root.retentionTarget && root.retentionTarget.cutoff && !Model.epochLess(root.retentionTarget.cutoff,epoch.name); enabled: !epoch.protected && root.service.canReviewTarget(root.retentionTarget); onClicked: root.selectCutoff(epoch.name) }
      }
    }
    Label { width: parent.width; visible: root.retentionTarget && !root.service.busy && !root.service.canReviewTarget(root.retentionTarget); text: "Review expired or changed. Inspect again; the selected digest is never refreshed automatically."; color: Design.warning }
    RowLayout {
      ActionButton { objectName: "preview-prefix"; text: "Preview history removal"; enabled: root.retentionTarget && !!root.retentionTarget.cutoff && root.service.canReviewTarget(root.retentionTarget); onClicked: root.service.previewEpochs(root.retentionTarget) }
      ActionButton { text: "Cancel"; onClicked: root.clearReview() }
    }
    Card {
      width: parent.width; visible: !!root.service.epochPreview; implicitHeight: previewBody.implicitHeight + Style.space(28); border.color: Design.warning
      Column {
        id: previewBody
        readonly property var preview: root.service.epochPreview
        anchors.left: parent.left; anchors.right: parent.right; anchors.top: parent.top; anchors.margins: Style.space(14); spacing: Style.space(12)
        CardTitle { text:"History removal" }
        Label { width: parent.width; text: previewBody.preview ? "REMOVE  " + previewBody.preview.selected.map(function(e) { return e.name }).join(", ") : ""; color: Design.danger }
        Label { width: parent.width; text: previewBody.preview ? "RETAIN  " + previewBody.preview.retained.map(function(e) { return e.name }).join(", ") : ""; color: Design.success }
        Label { width: parent.width; text: previewBody.preview ? Model.bytesText(previewBody.preview.selected_logical_bytes) + " logical · " + Model.bytesText(previewBody.preview.selected_allocated_bytes) + " allocated. Reclaimed disk space may differ." : ""; secondary: true; caption: true }
        Label { width: parent.width; text: "Deletion permanently removes this history and its snapshots. Retained metadata is not a verified backup." }
        Label { visible: previewBody.preview && !previewBody.preview.deletion_supported; text: "Preview only: unsupported deletion layout or capability."; color: Design.warning; width: parent.width }
        CheckField {
          id: consent; objectName: "confirm-history-loss"; width: parent.width; enabled: root.service.canConfirmPrune
          text: "I accept irreversible loss of the exact history listed above."
        }
        ActionButton { objectName: "delete-prefix"; text: "Delete selected history"; danger: true; enabled: consent.checked && root.service.canConfirmPrune; onClicked: if (root.service.prunePreview(consent.checked)) root.retentionTarget = null }
      }
    }
  }
}
