import QtQuick
import QtQuick.Layouts
import qs.Commons
import "Display.js" as Display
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
  property bool editing: false
  signal inspectMember(string memberID)
  readonly property var usage: value ? value.usage : ({})
  readonly property var operation: projectState && projectState.operation
  ProjectWorkspace {
    id:controller
    service:root.service
    active:root.active
    watching:root.watching
    connection:root.connection
    requestedID:root.selection.id
    onProjectKeyChanged:{root.editing=false;root.loadBudget();Qt.callLater(root.pinSelection)}
    onSaved:{root.editedRevision=0;root.editing=false}
  }
  onBudgetChanged: if(!editedRevision)loadBudget()
  RowLayout {
    width:parent.width; spacing:Style.space(8)
    Label {Layout.fillWidth:true;text:"Projects";font.pixelSize:Style.space(26);font.bold:true}
    ActionButton {objectName:"workspace-refresh";text:"Refresh";compact:true;enabled:controller.available && !controller.busy;onClicked:controller.refresh()}
  }
  RowLayout {
    width:parent.width; spacing:Style.space(8); visible:root.runners.length>0
    SelectField {
      objectName:"workspace-runner-select"; Accessible.name:"Runner"
      Layout.fillWidth:true;Layout.minimumWidth:0;Layout.preferredWidth:1
      model:root.runners.map(function(c) {return c.name})
      currentIndex:root.runners.findIndex(function(c) {return Workspace.runnerKey(c)===controller.runnerKey})
      onActivated:function(i) {if (root.runners[i]) root.select(root.runners[i],"","")}
    }
    SelectField {
      objectName:"workspace-project-select"; Accessible.name:"Project"
      Layout.fillWidth:true;Layout.minimumWidth:0;Layout.preferredWidth:1
      model:controller.projects.map(function(p) {return p.name})
      currentIndex:controller.projects.findIndex(function(p) {return controller.selected && p.id===controller.selected.id})
      onActivated:function(i) {if (controller.projects[i]) root.select(root.connection,controller.projects[i].id,"")}
    }
  }
  Label {width:parent.width;visible:!root.connection;secondary:true;text:root.selection.runner ? "The selected runner is unavailable. Choose an operator runner." : "No runner supports manifest projects with operator access."}
  Readout {width:parent.width;visible:!!controller.error;color:Design.warning;value:controller.error}
  Label {visible:controller.busy && !root.projectState;text:"Reading project…";secondary:true}
  Label {
    visible:controller.available && !controller.error && !controller.busy && !controller.projects.length
    text:"No projects yet. Use an agent or run omabit project init in your repository, then plan and up."
    width:parent.width;secondary:true
  }
  Column {
    width:parent.width;spacing:Style.space(14);visible:!!root.projectState
    RowLayout {
      width:parent.width
      Readout {
        Layout.fillWidth:true; Layout.minimumWidth:0
        value:root.projectState ? "Generation "+root.projectState.generation+(root.projectState.based_on ? " · checkpoint “"+root.projectState.based_on+"”" : " · fresh fleet")
          +" · "+Display.count(root.projectState.members.length,"ship") : ""
        hint:root.projectState ? root.projectState.manifest.project+" · revision "+root.projectState.revision+"\n"+root.projectState.id : ""
      }
      StatusBadge {
        objectName:"workspace-network"
        text:root.projectState && root.projectState.network_id ? "Network allocated" : "No network"
        tone:root.projectState && root.projectState.network_id ? "accent" : "muted"
        hint:root.projectState && root.projectState.network_id ? "Docker network\n"+root.projectState.network_id : ""
      }
    }
    Readout {
      width:parent.width;visible:!!root.operation;caption:true
      color:root.operation && root.operation.error ? Design.danger : Design.muted
      value:root.operation ? Workspace.operationName(root.operation.request.action)+" · "+root.operation.status
        +(root.operation.phase && root.operation.phase!=="complete" ? " · "+root.operation.phase.replace(/[-_]/g," ") : "")
        +(root.operation.error ? "\n"+root.operation.error : "") : ""
      hint:root.operation ? [root.operation.request.action,root.operation.phase,root.operation.error].filter(Boolean).join("\n") : ""
    }
    Label {
      width:parent.width;color:Design.warning;visible:!!root.projectState && !!root.projectState.recovery_required
      text:"Review required. Agent Help can inspect the last operation and guide recovery. Stop alone will keep the project locked."
    }
    Repeater {
      model:root.value ? Workspace.alertRows(root.value.alerts) : []
      Readout {
        required property var modelData
        width:parent.width;value:modelData.text;hint:modelData.hint
        color:modelData.critical ? Design.danger : Design.warning
      }
    }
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
    Card {
      width:parent.width;implicitHeight:budgets.implicitHeight+Style.space(28)
      Column {
        id:budgets
        anchors.left:parent.left;anchors.right:parent.right;anchors.top:parent.top
        anchors.margins:Style.space(14);spacing:Style.space(12)
        RowLayout {
          width:parent.width
          CardTitle {Layout.fillWidth:true;text:"Project usage"}
          ActionButton {
            objectName:"workspace-edit-budget";compact:true;quiet:true
            text:root.editing ? "Cancel" : "Edit thresholds"
            enabled:!!root.projectState && (!root.projectState.recovery_required || root.editing) && !controller.saving
            onClicked:{root.loadBudget();root.editing=!root.editing}
          }
        }
        RowLayout {
          width:parent.width;spacing:Style.space(14)
          Usage {label:"RAM";amount:Display.bytes(root.usage.memory_bytes);limit:root.budget.memory_gib || 0;observed:root.usage.memory_bytes/1073741824}
          Usage {label:"CPU";amount:Display.amount(root.usage.cpu_cores,root.usage.cpu_cores===1?"core":"cores");limit:root.budget.cpu_cores || 0;observed:Number(root.usage.cpu_cores);unit:limit===1?"core":"cores"}
          Usage {label:"Disk";amount:Display.bytes(root.usage.disk_bytes);limit:root.budget.disk_gib || 0;observed:root.usage.disk_bytes/1073741824;hint:root.usage.scope || ""}
        }
        Readout {
          width:parent.width;caption:true;secondary:true
          value:"Host available · "+Display.bytes(root.usage.host_available_memory_bytes)+" RAM · "+Display.bytes(root.usage.host_available_disk_bytes)+" disk"
            +(root.usage.host_cpus ? " · "+root.usage.host_cpus+" CPUs total" : "")
          hint:root.usage.scope || ""
        }
        Repeater {model:root.usage.errors || [];Readout {required property var modelData;width:parent.width;value:modelData;color:Design.warning}}
        Column {
          width:parent.width;spacing:Style.space(10);visible:root.editing
          Rectangle {width:parent.width;height:1;color:Design.line}
          Label {width:parent.width;secondary:true;text:"Thresholds trigger alerts only. Use 0 for no alert. Each ship keeps its own limits."}
          GridLayout {
            width:parent.width;columns:3;columnSpacing:Style.space(10)
            Label {text:"RAM · GiB"} Label {text:"CPU · cores"} Label {text:"Disk · GiB"}
            Field {id:memory;objectName:"workspace-budget-memory";Accessible.name:"RAM threshold in GiB";Layout.fillWidth:true;Layout.minimumWidth:0;placeholderText:"0";enabled:!controller.saving;onTextEdited:root.beginEdit()}
            Field {id:cpu;objectName:"workspace-budget-cpu";Accessible.name:"CPU threshold in cores";Layout.fillWidth:true;Layout.minimumWidth:0;placeholderText:"0";enabled:!controller.saving;onTextEdited:root.beginEdit()}
            Field {id:disk;objectName:"workspace-budget-disk";Accessible.name:"Disk threshold in GiB";Layout.fillWidth:true;Layout.minimumWidth:0;placeholderText:"0";enabled:!controller.saving;onTextEdited:root.beginEdit()}
          }
          Label {width:parent.width;visible:root.budgetConflict;text:"The project changed. Load the current thresholds before saving.";color:Design.warning}
          Flow {
            width:parent.width;spacing:Style.space(8)
            ActionButton {
              objectName:"workspace-save-budget";text:controller.saving ? "Saving…" : "Save thresholds";primary:true
              enabled:root.editing && !!root.projectState && !root.projectState.recovery_required && !root.budgetConflict && !controller.busy
                && [memory.text,cpu.text,disk.text].every(function(s){return s.trim()!=="" && isFinite(Number(s)) && Number(s)>=0})
              onClicked:controller.budgets(Number(memory.text),Number(cpu.text),Number(disk.text))
            }
            ActionButton {objectName:"workspace-reset-budget";visible:root.editedRevision>0 && !controller.saving;text:"Load current thresholds";onClicked:root.loadBudget()}
          }
        }
      }
    }
    CardTitle {text:root.memberID ? "Other ships" : "Ships";visible:!!allCards.count}
    GridLayout {
      width:parent.width;columns:width>=Style.space(730) ? 2 : 1
      columnSpacing:Style.space(10);rowSpacing:Style.space(10)
      visible:!!allCards.count
      Repeater {
        id:allCards
        model:root.projectState ? root.projectState.members.filter(function(m){return m.config.id!==root.memberID}) : []
        ProjectMemberCard {
          required property var modelData
          Layout.fillWidth:true;Layout.minimumWidth:0;Layout.preferredWidth:1;Layout.fillHeight:true
          member:modelData
          onInspect:root.inspectMember(modelData.config.id)
        }
      }
    }
    Flow {
      width:parent.width;spacing:Style.space(8)
      ActionButton {objectName:"workspace-explain";text:"Explain this project's deployment";hint:"Ask your agent about the current fleet and resource usage";enabled:!!root.projectState && !!root.service && !root.service.agentHelp.busy;onClicked:controller.help(false)}
      ActionButton {objectName:"workspace-work";text:"Work on this project";hint:"Review repositories and issues with your agent";enabled:!!root.projectState && !!root.service && !root.service.agentHelp.busy;onClicked:controller.help(true)}
    }
    GridLayout {
      width:parent.width;columns:width<Style.space(620) ? 1 : 2
      columnSpacing:Style.space(20);rowSpacing:Style.space(14)
      Column {
        Layout.fillWidth:true;Layout.minimumWidth:0;Layout.preferredWidth:1;Layout.alignment:Qt.AlignTop;spacing:Style.space(8)
        CardTitle {text:"Checkpoints"}
        Label {visible:!checkpoints.count;text:"None saved";secondary:true}
        Repeater {
          id:checkpoints
          model:root.projectState ? root.projectState.checkpoints : []
          Readout {
            required property var modelData
            width:parent.width
            value:modelData.name+" · "+Display.count(modelData.members.length,"ship")+"\n"+Display.localTime(modelData.created_at)
            hint:modelData.name+" · "+modelData.created_at
          }
        }
      }
      Column {
        Layout.fillWidth:true;Layout.minimumWidth:0;Layout.preferredWidth:1;Layout.alignment:Qt.AlignTop;spacing:Style.space(8)
        CardTitle {text:"Pills"}
        Label {visible:!pills.count;text:"None saved";secondary:true}
        Repeater {
          id:pills
          model:root.projectState ? Object.keys(root.projectState.pills) : []
          Readout {
            required property var modelData
            readonly property var pill:root.projectState && root.projectState.pills[modelData] || ({})
            width:parent.width;value:modelData+" · "+(pill.kind || "custom")
            hint:pill.sha256 ? "SHA-256\n"+pill.sha256 : ""
          }
        }
      }
    }
  }
  component Usage: Column {
    id:metric
    required property string label
    required property string amount
    required property real observed
    required property real limit
    property string unit:"GiB"
    property string hint:""
    readonly property bool known:amount!=="Unknown" && isFinite(observed)
    readonly property bool above:known && limit>0 && observed>limit
    Layout.fillWidth:true;Layout.minimumWidth:0;Layout.preferredWidth:1
    spacing:Style.space(5)
    CardTitle {text:metric.label}
    Readout {width:parent.width;text:metric.amount;hint:metric.hint;font.pixelSize:Style.space(16);font.bold:true;color:metric.above ? Design.warning : Design.ink}
    Rectangle {
      width:parent.width;height:Style.space(3);radius:height/2;color:Design.line
      Rectangle {
        visible:metric.known && metric.limit>0
        width:visible ? parent.width*Math.max(0,Math.min(1,metric.observed/metric.limit)) : 0
        height:parent.height;radius:parent.radius;color:metric.above ? Design.warning : Design.accent
      }
    }
    Label {
      width:parent.width;caption:true;secondary:true
      text:metric.limit>0 ? "Alert at "+metric.limit+" "+metric.unit : "Alerts off"
    }
  }
}
