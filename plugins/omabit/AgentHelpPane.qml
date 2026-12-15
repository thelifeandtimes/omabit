import QtQuick
import QtQuick.Layouts
import qs.Commons

Column {
  id:root
  property var service
  readonly property var controller:service && service.agentHelp ? service.agentHelp : null
  readonly property var status:controller ? controller.value : null
  spacing:Style.space(12)
  onVisibleChanged:if(visible && controller)controller.refresh()
  Label {text:"Agent Help and skills";font.pixelSize:Style.space(19);font.bold:true}
  Label {width:parent.width;text:"All Help buttons use the guides included with this desktop. Install a copy only if you want other agent sessions to discover it.";secondary:true}
  Label {width:parent.width;visible:!!text;text:root.controller && root.controller.updateNotice || "";color:Design.warning;caption:true}
  Label {width:parent.width;visible:!!root.service && !!root.service.customAgentTools;text:"Custom helper paths are set. Agent Help uses the bundled tools so they match these guides.";color:Design.warning;caption:true}
  Card {
    width:parent.width;implicitHeight:agentBody.implicitHeight+Style.space(32)
    Column {
      id:agentBody;anchors.left:parent.left;anchors.right:parent.right;anchors.top:parent.top;anchors.margins:Style.space(16);spacing:Style.space(10)
      CardTitle {text:"Default agent"}
      Label {width:parent.width;text:root.status ? root.status.agent || "No agent selected" : "Refresh to check Omarchy's default agent."}
      Label {width:parent.width;visible:!!root.status && !!root.status.problem;text:root.status ? root.status.problem : "";secondary:true}
      Flow {
        width:parent.width;spacing:Style.space(8)
        ActionButton {objectName:"agent-help-launch";text:"Open Agent Help";primary:true;enabled:!!root.status && !!root.status.agent && !root.controller.busy;onClicked:root.service.requestAgentHelp("general")}
        ActionButton {objectName:"agent-help-refresh";text:"Refresh";enabled:!!root.controller && !root.controller.busy;onClicked:root.controller.refresh()}
      }
    }
  }
  Card {
    width:parent.width;implicitHeight:skillsBody.implicitHeight+Style.space(32)
    Column {
      id:skillsBody;anchors.left:parent.left;anchors.right:parent.right;anchors.top:parent.top;anchors.margins:Style.space(16);spacing:Style.space(10)
      CardTitle {text:"Install bundled skills"}
      Label {width:parent.width;visible:!!root.status;text:root.status ? "Desktop "+root.status.bundle.version+" · "+root.status.bundle.source_commit.slice(0,10)+" · "+root.controller.profile+" · guides "+root.status.manifest_sha256.slice(0,12)+(root.status.bundle.development ? " · "+root.status.bundle.development.label : "") : "";secondary:true;caption:true}
      Label {width:parent.width;text:"Agent skill directory";caption:true;secondary:true}
      Field {id:target;objectName:"agent-skills-target";width:parent.width;text:root.controller ? root.controller.target : "";placeholderText:"Absolute path to your agent's skills directory";enabled:!!root.controller && !root.controller.busy}
      Label {width:parent.width;text:"OpenCode’s directory is detected automatically. For another agent, choose its documented directory. This directory may be shared by several Omabit profiles.";secondary:true;caption:true}
      Flow {
        width:parent.width;spacing:Style.space(8)
        ActionButton {objectName:"agent-skills-review";text:"Review destination";enabled:!!root.controller && !root.controller.busy && target.text.trim().startsWith("/");onClicked:{target.text=target.text.trim().replace(/\/+$/,"") || "/";root.controller.target=target.text;root.controller.refresh()}}
        ActionButton {text:"Use agent default";enabled:!!root.controller && !root.controller.busy;onClicked:{target.text=Qt.binding(function(){return root.controller.target});root.controller.target="";root.controller.refresh()}}
      }
      Label {width:parent.width;text:"Keep updated follows newer releases of this profile. Changes to a copy, removal or a rollback pause updates for review. Custom skills and links are always preserved.";secondary:true;caption:true}
      Repeater {
        model:root.controller && root.controller.tracked ? root.controller.tracked.filter(function(t){return t.target!==target.text}) : []
        ActionButton {
          required property var modelData
          width:skillsBody.width;compact:true
          text:"Review "+modelData.name+" · "+modelData.target
          enabled:!root.controller.busy
          onClicked:{target.text=modelData.target;root.controller.target=target.text;root.controller.refresh()}
        }
      }
      Repeater {
        model:root.status && target.text===root.status.target && target.text===root.controller.target ? root.status.skills : []
        Column {
          id:skill
          required property var modelData
          readonly property var tracked:root.controller.following(modelData.name)
          readonly property bool paused:!!tracked && (modelData.pin!==tracked.pin || modelData.state!=="installed")
          width:skillsBody.width;spacing:Style.space(8)
          Rectangle {width:parent.width;height:1;color:Design.line}
          Label {width:parent.width;font.bold:true;text:({"omabit-operator":"Omabit operator","omabit-plugin-developer":"Omabit plugin developer","omabit-app-developer":"Omabit application developer"})[modelData.name] || modelData.name}
          Label {width:parent.width;caption:true;secondary:true;text:({"omabit-operator":"Manage ships, diagnose setup, and follow fleet policies.","omabit-plugin-developer":"Build Omarchy interfaces and optional Omabit authentication.","omabit-app-developer":"Develop Gall or Grubbery backends with staged source, tests and recovery."})[modelData.name] || "Read the bundled skill before installation."}
          Label {width:parent.width;caption:true;secondary:true;text:"Destination: "+modelData.target}
          Label {
            width:parent.width;caption:true;visible:!!skill.modelData.current
            text:visible && skill.modelData.current ? "Installed "+skill.modelData.current.version+" · "+skill.modelData.current.source_commit.slice(0,10)
              +(skill.modelData.action==="update" ? " · differs from desktop" : " · matches desktop") : ""
            color:skill.modelData.action==="update" ? Design.warning : Design.muted
          }
          Label {width:parent.width;caption:true;visible:skill.paused;text:"Updates paused. Review this copy before following it again.";color:Design.warning}
          Label {width:parent.width;caption:true;visible:!!modelData.message;text:modelData.message || "";color:Design.warning}
          Flow {
            width:parent.width;spacing:Style.space(8)
            ActionButton {
              objectName:"agent-skill-install-"+skill.modelData.name
              text:skill.modelData.action==="update" ? "Update once" : "Install once"
              visible:skill.modelData.action!=="none"
              enabled:visible && !!root.controller && !root.controller.busy
              onClicked:root.controller.install(skill.modelData,false)
            }
            ActionButton {
              objectName:"agent-skill-follow-"+skill.modelData.name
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
  Label {width:parent.width;visible:!!root.controller && !!root.controller.error;text:root.controller ? root.controller.error : "";color:Design.danger;caption:true}
  Label {width:parent.width;visible:!!root.controller && !!root.controller.message;text:root.controller ? root.controller.message : "";color:Design.success;caption:true}
}
