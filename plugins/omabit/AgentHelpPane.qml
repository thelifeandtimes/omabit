import QtQuick
import QtQuick.Layouts
import qs.Commons

Column {
  id:root
  property var service
  readonly property var controller:service && service.agentHelp ? service.agentHelp : null
  readonly property var status:controller ? controller.value : null
  property bool editingTarget:false
  function selectTarget(path) {
    controller.target=path
    target.text=Qt.binding(function(){return root.controller.target})
    editingTarget=false
    controller.refresh()
  }
  spacing:Style.space(12)
  onVisibleChanged:if(visible && controller)controller.refresh()
  Label {text:"Agent Help and skills";font.pixelSize:Style.space(19);font.bold:true}
  Label {width:parent.width;text:"Agent Help uses the guides bundled with this desktop. Install copies for use in other sessions.";secondary:true}
  Readout {width:parent.width;visible:!!text;value:root.controller && root.controller.updateNotice || "";color:Design.warning;caption:true}
  Label {width:parent.width;visible:!!root.service && !!root.service.customAgentTools;text:"Custom helper paths are set. Agent Help uses the bundled tools so they match these guides.";color:Design.warning;caption:true}
  Card {
    width:parent.width;implicitHeight:agentBody.implicitHeight+Style.space(32)
    Column {
      id:agentBody;anchors.left:parent.left;anchors.right:parent.right;anchors.top:parent.top;anchors.margins:Style.space(16);spacing:Style.space(10)
      RowLayout {
        width:parent.width;spacing:Style.space(8)
        Column {
          Layout.fillWidth:true;Layout.minimumWidth:0;spacing:Style.space(6)
          CardTitle {width:parent.width;text:"Default agent"}
          Readout {width:parent.width;value:root.status ? root.status.agent || "No agent selected" : "Checking default agent…"}
        }
        ActionButton {objectName:"agent-help-launch";text:"Open Agent Help";primary:true;enabled:!!root.status && !!root.status.agent && !root.controller.busy;onClicked:root.service.requestAgentHelp("general")}
        ActionButton {objectName:"agent-help-refresh";compact:true;quiet:true;text:"↻";hint:"Refresh agent and installed skills";enabled:!!root.controller && !root.controller.busy;onClicked:root.controller.refresh()}
      }
      Readout {width:parent.width;visible:!!root.status && !!root.status.problem;value:root.status ? root.status.problem : "";secondary:true}
    }
  }
  Card {
    width:parent.width;implicitHeight:skillsBody.implicitHeight+Style.space(32)
    Column {
      id:skillsBody;anchors.left:parent.left;anchors.right:parent.right;anchors.top:parent.top;anchors.margins:Style.space(16);spacing:Style.space(10)
      CardTitle {text:"Install bundled skills"}
      Readout {
        width:parent.width;visible:!!root.status;secondary:true;caption:true
        value:root.status ? "Desktop "+root.status.bundle.version+" · "+root.controller.profile : ""
        hint:root.status ? "Source: "+root.status.bundle.source_commit+"\nGuides: "+root.status.manifest_sha256
          +(root.status.bundle.development ? "\nBuild: "+root.status.bundle.development.label : "") : ""
      }
      RowLayout {
        width:parent.width;spacing:Style.space(8)
        Readout {
          Layout.fillWidth:true;Layout.minimumWidth:0
          value:!root.controller || !root.controller.target ? "Agent skill directory" : root.controller.target
          wrapMode:Text.NoWrap;elide:Text.ElideMiddle
        }
        ActionButton {
          objectName:"agent-skills-change";compact:true;quiet:true;enabled:!!root.controller && !root.controller.busy
          text:root.editingTarget ? "Cancel" : "Change directory…"
          onClicked:{target.text=Qt.binding(function(){return root.controller.target});root.editingTarget=!root.editingTarget}
        }
      }
      Column {
        visible:root.editingTarget || !root.controller || !root.controller.target
        width:parent.width;spacing:Style.space(8)
        Field {id:target;objectName:"agent-skills-target";width:parent.width;text:root.controller ? root.controller.target : "";placeholderText:"Absolute path to your agent's skills directory";enabled:!!root.controller && !root.controller.busy}
        Label {width:parent.width;text:"OpenCode is detected automatically. Other agents may use a different directory.";secondary:true;caption:true}
        Flow {
          width:parent.width;spacing:Style.space(8)
          ActionButton {objectName:"agent-skills-review";text:"Review destination";enabled:!!root.controller && !root.controller.busy && target.text.trim().startsWith("/");onClicked:root.selectTarget(target.text.trim().replace(/\/+$/,"") || "/")}
          ActionButton {text:"Use agent default";enabled:!!root.controller && !root.controller.busy;onClicked:root.selectTarget("")}
        }
      }
      Readout {width:parent.width;visible:!!root.controller && !!root.controller.error;value:root.controller ? root.controller.error : "";color:Design.danger;caption:true}
      Readout {width:parent.width;visible:!!root.controller && !!root.controller.message;value:root.controller ? root.controller.message : "";color:Design.success;caption:true}
      Label {width:parent.width;visible:!root.editingTarget;text:"“Keep updated” follows this profile. Edits, removals and rollbacks pause updates for review. Custom skills and links are preserved.";secondary:true;caption:true}
      Repeater {
        model:root.controller && root.controller.tracked ? root.controller.tracked.filter(function(t){return t.target!==target.text}) : []
        ActionButton {
          required property var modelData
          width:skillsBody.width;compact:true
          text:"Review "+modelData.name+" in another directory";hint:modelData.target
          enabled:!root.controller.busy
          onClicked:root.selectTarget(modelData.target)
        }
      }
      Repeater {
        model:!root.editingTarget && root.status && target.text===root.status.target && target.text===root.controller.target ? root.status.skills : []
        Column {
          id:skill
          required property var modelData
          readonly property var tracked:root.controller.following(modelData.name)
          readonly property bool paused:!!tracked && (modelData.pin!==tracked.pin || modelData.state!=="installed")
          width:skillsBody.width;spacing:Style.space(8)
          Rectangle {width:parent.width;height:1;color:Design.line}
          Readout {width:parent.width;font.bold:true;value:({"omabit-operator":"Omabit operator","omabit-plugin-developer":"Omabit plugin developer","omabit-app-developer":"Omabit application developer"})[modelData.name] || modelData.name;hint:modelData.target}
          Label {width:parent.width;caption:true;secondary:true;text:({"omabit-operator":"Manage ships, diagnose setup, and follow fleet policies.","omabit-plugin-developer":"Build Omarchy interfaces and optional Omabit authentication.","omabit-app-developer":"Develop Gall or Grubbery backends with staged source, tests and recovery."})[modelData.name] || "Read the bundled skill before installation."}
          Readout {
            width:parent.width;caption:true;visible:!!skill.modelData.current
            value:skill.modelData.current ? "Installed "+skill.modelData.current.version
              +(skill.modelData.action==="update" ? " · differs from desktop" : " · matches desktop")
              +(skill.tracked && !skill.paused ? " · updates on" : "") : ""
            hint:skill.modelData.current ? "Installed source\n"+skill.modelData.current.source_commit : ""
            color:skill.modelData.action==="update" ? Design.warning : Design.muted
          }
          Label {width:parent.width;caption:true;visible:skill.paused;text:"Updates paused. Review this copy before following it again.";color:Design.warning}
          Readout {width:parent.width;caption:true;visible:!!modelData.message;value:modelData.message || "";color:Design.warning}
          Flow {
            width:parent.width;spacing:Style.space(8)
            ActionButton {
              objectName:"agent-skill-install-"+skill.modelData.name
              hint:skill.modelData.target
              text:skill.modelData.action==="update" ? "Update once" : "Install once"
              visible:skill.modelData.action!=="none"
              enabled:visible && !!root.controller && !root.controller.busy
              onClicked:root.controller.install(skill.modelData,false)
            }
            ActionButton {
              objectName:"agent-skill-follow-"+skill.modelData.name
              hint:skill.modelData.target
              text:skill.modelData.action==="update" ? "Update and keep updated" : skill.modelData.action==="install" ? "Install and keep updated" : "Keep updated"
              visible:skill.modelData.action!=="none" || (skill.modelData.state==="installed" && (!skill.tracked || skill.paused))
              enabled:visible && !!root.controller && !root.controller.busy
              onClicked:skill.modelData.state==="installed" ? root.controller.follow(skill.modelData,true) : root.controller.install(skill.modelData,true)
            }
            ActionButton {
              objectName:"agent-skill-stop-"+skill.modelData.name
              text:"Stop following";visible:!!skill.tracked
              enabled:visible && !!root.controller && !root.controller.busy
              onClicked:root.controller.follow(skill.modelData,false)
            }
          }
        }
      }
    }
  }
}
