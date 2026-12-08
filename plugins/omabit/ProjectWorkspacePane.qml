import QtQuick
import QtQuick.Layouts
import qs.Commons
import "Model.js" as Model

Column {
  id: root
  property var service: null
  property bool active: false
  property string selectedRunner: ""
  property bool budgetEdited: false
  readonly property alias controller: controller
  readonly property var runners: service ? service.connections.filter(function(c){return Model.hasFeature(c,"project-workspaces-v1") && c.access_role==="operator"}) : []
  readonly property var connection: runners.filter(function(c){return c.runner_id===root.selectedRunner})[0] || runners[0] || null
  readonly property var value: controller.observation
  readonly property var projectState: value ? value.state : null
  readonly property var budget: projectState ? projectState.manifest.budgets || {} : ({})
  spacing: Style.space(16)
  function amount(n,unit) {return n===undefined || n===null ? "Unknown" : Number(n).toFixed(2)+" "+unit}
  function gib(n) {return n===undefined || n===null ? "Unknown" : amount(n/1073741824,"GiB")}
  ProjectWorkspace {id:controller;service:root.service;active:root.active;connection:root.connection}
  onBudgetChanged: if(!budgetEdited){memory.text=String(budget.memory_gib || 0);cpu.text=String(budget.cpu_cores || 0);disk.text=String(budget.disk_gib || 0)}
  onConnectionChanged: budgetEdited=false
  Connections {target:controller;function onProjectChanged(){root.budgetEdited=false}}
  Label {text:"Projects";font.pixelSize:Style.space(26);font.bold:true}
  Label {width:parent.width;secondary:true;text:"Repository manifests describe your fake fleet. Use the CLI or an agent to start ships, manage checkpoints and build pills."}
  RowLayout {
    width:parent.width
    SelectField {Layout.fillWidth:true;model:root.runners.map(function(c){return {name:c.name,id:c.runner_id}});textRole:"name";onActivated:function(i){root.selectedRunner=root.runners[i].runner_id;controller.list()}}
    SelectField {objectName:"workspace-project-select";Layout.fillWidth:true;model:controller.projects.map(function(s){return s.manifest.project});onActivated:function(i){controller.project=controller.projects[i].manifest.project}}
    ActionButton {text:"Refresh";enabled:controller.available && !controller.busy;onClicked:controller.refresh()}
    ActionButton {text:"Projects ↻";enabled:controller.available && !controller.busy;onClicked:controller.list()}
  }
  Hint {width:parent.width;visible:!root.connection;text:"No runner supports manifest projects with operator access. Pair a matching RC runner to experiment."}
  Hint {width:parent.width;visible:!!controller.error;text:controller.error}
  Label {visible:controller.busy;text:"Reading project…";secondary:true}
  Label {visible:!!root.connection && !controller.busy && !controller.projects.length;text:"No manifest projects yet. Start with omabit project init, then plan and up.";width:parent.width;secondary:true}
  Column {
    width:parent.width;spacing:Style.space(16);visible:!!root.projectState
    Label {text:root.projectState ? root.projectState.manifest.project : "";font.pixelSize:Style.space(22);font.bold:true}
    Label {width:parent.width;secondary:true;text:root.projectState ? "Working generation "+root.projectState.generation+(root.projectState.based_on ? " · from "+root.projectState.based_on : " · fresh fleet")+" · "+root.projectState.members.length+" ships" : ""}
    Hint {width:parent.width;visible:!!root.projectState && !!root.projectState.recovery_required;text:"An operation needs review. Agent Help can inspect its receipt and guide explicit reconciliation. Stop does not clear this state."}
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
          Field {id:memory;objectName:"workspace-budget-memory";Layout.fillWidth:true;placeholderText:"0";onTextEdited:root.budgetEdited=true}
          Field {id:cpu;objectName:"workspace-budget-cpu";Layout.fillWidth:true;placeholderText:"0";onTextEdited:root.budgetEdited=true}
          Field {id:disk;objectName:"workspace-budget-disk";Layout.fillWidth:true;placeholderText:"0";onTextEdited:root.budgetEdited=true}
          Label {text:root.value ? root.gib(root.value.usage.memory_bytes)+" used" : ""}
          Label {text:root.value ? root.amount(root.value.usage.cpu_cores,"cores")+" used" : ""}
          Label {text:root.value ? root.gib(root.value.usage.disk_bytes)+" stored" : ""}
        }
        ActionButton {objectName:"workspace-save-budget";text:"Save thresholds";enabled:!!root.projectState && !root.projectState.recovery_required && !controller.busy && [memory.text,cpu.text,disk.text].every(function(s){return s.trim()!=="" && isFinite(Number(s)) && Number(s)>=0});onClicked:controller.budgets(Number(memory.text),Number(cpu.text),Number(disk.text))}
        Label {width:parent.width;caption:true;secondary:true;text:root.value ? "Host available: "+root.gib(root.value.usage.host_available_memory_bytes)+" RAM · "+root.gib(root.value.usage.host_available_disk_bytes)+" disk · "+root.value.usage.host_cpus+" CPUs" : ""}
        Label {width:parent.width;caption:true;secondary:true;text:root.value ? root.value.usage.scope : ""}
        Repeater {model:root.value ? root.value.usage.errors || [] : [];Label {required property var modelData;width:parent.width;text:modelData;secondary:true}}
      }
    }
    CardTitle {text:"Ships"}
    Repeater {
      model:root.projectState ? root.projectState.members : []
      Card {
        id:ship;required property var modelData;width:parent.width;implicitHeight:shipInfo.implicitHeight+Style.space(24)
        Column {
          id:shipInfo;anchors.left:parent.left;anchors.right:parent.right;anchors.top:parent.top;anchors.margins:Style.space(12);spacing:Style.space(5)
          Label {width:parent.width;text:ship.modelData.config.ship+" · "+ship.modelData.config.id+" · "+ship.modelData.state;font.bold:true}
          Label {width:parent.width;text:"Loom "+ship.modelData.config.loom+" · RAM cap "+ship.modelData.config.memory_gib+" GiB · CPU cap "+ship.modelData.config.cpu_cores+" · conn.sock "+(ship.modelData.config.native_control ? "enabled" : "disabled");secondary:true}
          Label {width:parent.width;text:"Usage: "+root.gib(ship.modelData.memory_bytes)+" · "+root.amount(ship.modelData.cpu_cores,"cores");secondary:true}
          Label {width:parent.width;text:"Runtime: "+(ship.modelData.image_id || ship.modelData.config.runtime.profile || ship.modelData.config.runtime.image);caption:true;secondary:true}
          Label {width:parent.width;text:ship.modelData.error || "";visible:!!ship.modelData.error}
        }
      }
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
