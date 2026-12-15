import QtQuick
import QtQuick.Layouts
import qs.Commons
import "Workspace.js" as Workspace

Column {
  id: root
  property var service: null
  property bool active: false
  property bool watching: active
  property var selection: ({runner:"",id:"",member:""})
  property double editedRevision: 0
  readonly property bool budgetConflict: !!projectState && editedRevision>0 && editedRevision!==projectState.revision
  readonly property alias controller: controller
  readonly property var runners: service ? service.connections.filter(Workspace.supported) : []
  readonly property var connection: selection.runner ? runners.find(function(c) {return Workspace.runnerKey(c)===root.selection.runner}) || null : runners[0] || null
  readonly property string memberID: selection.member
  function select(c,id,member) {
    selection = {runner:Workspace.runnerKey(c),id:id,member:member || ""}
  }
  function pinSelection() {
    if (active && controller.selected && !selection.id) select(connection,controller.selected.id,"")
  }
  function beginEdit() {
    if (!editedRevision && projectState) editedRevision=projectState.revision
  }
  function loadBudget() {
    editedRevision=0
    memory.text=String(budget.memory_gib || 0)
    cpu.text=String(budget.cpu_cores || 0)
    disk.text=String(budget.disk_gib || 0)
  }
  readonly property var value: controller.observation
  readonly property var projectState: value ? value.state : null
  readonly property var budget: projectState ? projectState.manifest.budgets || {} : ({})
  spacing: Style.space(16)
  function amount(n,unit) {return n===undefined || n===null ? "Unknown" : Number(n).toFixed(2)+" "+unit}
  function gib(n) {return n===undefined || n===null ? "Unknown" : amount(n/1073741824,"GiB")}
  ProjectWorkspace {
    id:controller
    service:root.service
    active:root.active
    watching:root.watching
    connection:root.connection
    requestedID:root.selection.id
    onProjectKeyChanged:{root.loadBudget();Qt.callLater(root.pinSelection)}
    onSaved:root.editedRevision=0
  }
  onBudgetChanged: if(!editedRevision)loadBudget()
  Label {text:"Projects";font.pixelSize:Style.space(26);font.bold:true}
  Label {width:parent.width;secondary:true;text:"Repository manifests describe your fake fleet. Use the CLI or an agent to start ships, manage checkpoints and build pills."}
  RowLayout {
    width:parent.width
    SelectField {
      objectName:"workspace-runner-select"
      Layout.fillWidth:true;Layout.minimumWidth:0
      model:root.runners.map(function(c) {return c.name})
      currentIndex:root.runners.findIndex(function(c) {return Workspace.runnerKey(c)===controller.runnerKey})
      onActivated:function(i) {if (root.runners[i]) root.select(root.runners[i],"","")}
    }
    SelectField {
      objectName:"workspace-project-select"
      Layout.fillWidth:true;Layout.minimumWidth:0
      model:controller.projects.map(function(p) {return p.name})
      currentIndex:controller.projects.findIndex(function(p) {return controller.selected && p.id===controller.selected.id})
      onActivated:function(i) {if (controller.projects[i]) root.select(root.connection,controller.projects[i].id,"")}
    }
    ActionButton {objectName:"workspace-refresh";text:"Refresh";enabled:controller.available && !controller.busy;onClicked:controller.refresh()}
  }
  Label {width:parent.width;visible:!root.connection;secondary:true;text:root.selection.runner ? "The selected runner is unavailable. Choose an operator runner." : "No runner supports manifest projects with operator access."}
  Label {width:parent.width;visible:!!controller.error;color:Design.warning;text:controller.error}
  Label {visible:controller.busy && !root.projectState;text:"Reading project…";secondary:true}
  Label {visible:controller.available && !controller.error && !controller.busy && !controller.projects.length;text:"No manifest projects yet. Start with omabit project init, then plan and up.";width:parent.width;secondary:true}
  Column {
    width:parent.width;spacing:Style.space(16);visible:!!root.projectState
    Label {text:root.projectState ? root.projectState.manifest.project : "";font.pixelSize:Style.space(22);font.bold:true}
    Label {width:parent.width;secondary:true;text:root.projectState ? "Working generation "+root.projectState.generation+(root.projectState.based_on ? " · from "+root.projectState.based_on : " · fresh fleet")+" · "+root.projectState.members.length+" ships" : ""}
    RowLayout {
      width:parent.width;visible:!!root.memberID
      CardTitle {Layout.fillWidth:true;text:"Selected ship"}
      ActionButton {objectName:"workspace-back";text:"Project overview";compact:true;onClicked:root.select(root.connection,controller.selected.id,"")}
    }
    Repeater {
      id:focusCards
      model:root.memberID && root.projectState ? root.projectState.members.filter(function(m){return m.config.id===root.memberID}) : []
      ProjectMemberCard {required property var modelData;objectName:"workspace-focus-"+modelData.config.id;width:parent.width;member:modelData;detailed:true}
    }
    Label {width:parent.width;visible:!!root.memberID && !focusCards.count;color:Design.warning;text:"This member is no longer in the working fleet."}
    Label {width:parent.width;color:Design.warning;visible:!!root.projectState && !!root.projectState.recovery_required;text:"An operation needs review. Agent Help can inspect its receipt and guide explicit reconciliation. Stop does not clear this state."}
    Repeater {model:root.value ? root.value.alerts : [];Label {required property var modelData;width:parent.width;text:modelData.message;color:Design.warning}}
    Card {
      width:parent.width;implicitHeight:budgets.implicitHeight+Style.space(28)
      Column {
        id:budgets;anchors.left:parent.left;anchors.right:parent.right;anchors.top:parent.top;anchors.margins:Style.space(14);spacing:Style.space(10)
        CardTitle {text:"Resource thresholds"}
        Label {width:parent.width;secondary:true;text:"Advisory alerts only. Ships keep their own container limits. Zero leaves a threshold unset."}
        GridLayout {
          width:parent.width;columns:3;columnSpacing:Style.space(10)
          Label {text:"RAM · GiB"} Label {text:"CPU · cores"} Label {text:"Disk · GiB"}
          Field {id:memory;objectName:"workspace-budget-memory";Layout.fillWidth:true;placeholderText:"0";enabled:!controller.saving;onTextEdited:root.beginEdit()}
          Field {id:cpu;objectName:"workspace-budget-cpu";Layout.fillWidth:true;placeholderText:"0";enabled:!controller.saving;onTextEdited:root.beginEdit()}
          Field {id:disk;objectName:"workspace-budget-disk";Layout.fillWidth:true;placeholderText:"0";enabled:!controller.saving;onTextEdited:root.beginEdit()}
          Label {text:root.value ? root.gib(root.value.usage.memory_bytes)+" used" : ""}
          Label {text:root.value ? root.amount(root.value.usage.cpu_cores,"cores")+" used" : ""}
          Label {text:root.value ? root.gib(root.value.usage.disk_bytes)+" stored" : ""}
        }
        Label {width:parent.width;visible:root.budgetConflict;text:"The project changed while you were editing. Load the current thresholds before saving.";color:Design.warning}
        Flow {
          width:parent.width;spacing:Style.space(8)
          ActionButton {
            objectName:"workspace-save-budget";text:controller.saving ? "Saving…" : "Save thresholds"
            enabled:!!root.projectState && !root.projectState.recovery_required && !root.budgetConflict && !controller.busy
              && [memory.text,cpu.text,disk.text].every(function(s){return s.trim()!=="" && isFinite(Number(s)) && Number(s)>=0})
            onClicked:controller.budgets(Number(memory.text),Number(cpu.text),Number(disk.text))
          }
          ActionButton {objectName:"workspace-reset-budget";visible:root.editedRevision>0 && !controller.saving;text:"Load current thresholds";onClicked:root.loadBudget()}
        }
        Label {width:parent.width;caption:true;secondary:true;text:root.value ? "Host available: "+root.gib(root.value.usage.host_available_memory_bytes)+" RAM · "+root.gib(root.value.usage.host_available_disk_bytes)+" disk · "+root.value.usage.host_cpus+" CPUs" : ""}
        Label {width:parent.width;caption:true;secondary:true;text:root.value ? root.value.usage.scope : ""}
        Repeater {model:root.value ? root.value.usage.errors || [] : [];Label {required property var modelData;width:parent.width;text:modelData;secondary:true}}
      }
    }
    CardTitle {text:root.memberID ? "Other ships" : "Ships";visible:!!allCards.count}
    Repeater {
      id:allCards
      model:root.projectState ? root.projectState.members.filter(function(m){return m.config.id!==root.memberID}) : []
      ProjectMemberCard {required property var modelData;width:parent.width;member:modelData}
    }
    CardTitle {text:"Checkpoints and pills"}
    Repeater {model:root.projectState ? root.projectState.checkpoints : [];Label {required property var modelData;width:parent.width;text:modelData.name+" · "+modelData.members.length+" ships · "+modelData.created_at;secondary:true}}
    Repeater {model:root.projectState ? Object.keys(root.projectState.pills) : [];Label {required property var modelData;width:parent.width;text:modelData+" · "+(root.projectState.pills[modelData].kind || "custom")+" · "+root.projectState.pills[modelData].sha256.slice(0,16);secondary:true}}
    Label {width:parent.width;caption:true;secondary:true;text:root.projectState ? "Network: "+(root.projectState.network_id || "not allocated")+" · one working fleet" : ""}
    Label {width:parent.width;secondary:true;text:root.projectState && root.projectState.operation ? "Latest operation: "+root.projectState.operation.request.action+" · "+root.projectState.operation.status+" · "+root.projectState.operation.phase+(root.projectState.operation.error ? "\n"+root.projectState.operation.error : "") : ""}
    CardTitle {text:"Agent Help"}
    Flow {
      width:parent.width;spacing:Style.space(8)
      ActionButton {objectName:"workspace-explain";text:"Explain this project's deployment";enabled:!!root.projectState && !!root.service && !root.service.agentHelp.busy;onClicked:controller.help(false)}
      ActionButton {objectName:"workspace-work";text:"Work on this project";enabled:!!root.projectState && !!root.service && !root.service.agentHelp.busy;onClicked:controller.help(true)}
    }
  }
}
