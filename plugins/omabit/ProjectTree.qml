import QtQuick
import QtQuick.Layouts
import qs.Commons
import "Model.js" as Model
import "Display.js" as Display
import "Workspace.js" as Workspace

Column {
  id: root
  required property var monitor
  required property var connection
  required property var reservations
  readonly property var pane: monitor.projectWorkspacePane
  readonly property var directory: pane.controller.directory
  readonly property string runner: Workspace.runnerKey(connection)
  readonly property bool supported: Workspace.supported(connection)
  readonly property var listing: directory.lists[runner] || null
  readonly property bool open: !!directory.expanded[runner]
  readonly property var folders: {
    var rows = reservations.map(function(group,index) {
      return {kind:"legacy",id:group.project,name:group.ships[0].project_label || "Network "+(index+1),ships:group.ships}
    })
    if (listing) listing.projects.forEach(function(p) {
      rows.push({kind:"workspace",id:p.id,name:p.name,ships:p.ships})
    })
    return rows.sort(function(a,b) { return a.name.localeCompare(b.name) || a.id.localeCompare(b.id) })
  }
  visible: supported || reservations.length > 0
  spacing: Style.space(3)

  component Disclosure: ActionButton {
    id: button
    required property bool expanded
    property string suffix: ""
    property bool current: false
    compact: true
    quiet: true
    width: parent.width
    rightPadding: Style.space(5)
    Accessible.name: text + (expanded ? ", expanded" : ", collapsed")
    contentItem: RowLayout {
      spacing:Style.space(6)
      Label {text:button.expanded ? "⌄" : "›";color:button.current ? Design.accent : Design.muted;Layout.preferredWidth:Style.space(10)}
      Label {text:Display.summary(button.text);font.bold:button.current;Layout.fillWidth:true;Layout.minimumWidth:0;wrapMode:Text.NoWrap;elide:Text.ElideRight;color:button.current ? Design.accent : Design.ink}
      Label {text:button.suffix;visible:!!text;caption:true;secondary:true}
    }
  }
  Disclosure {
    objectName:"nav-projects-"+root.connection.runner_id
    text:"Projects"
    leftPadding:0
    expanded:root.open
    suffix:root.listing && !root.listing.error || !root.supported ? String(root.folders.length) : ""
    onClicked:root.directory.toggle(root.runner)
  }
  Repeater {
    model:root.open ? root.folders : []
    Column {
      id: folder
      required property var modelData
      readonly property bool workspace: modelData.kind==="workspace"
      readonly property string key: Workspace.folderKey(root.runner,modelData.kind,modelData.id)
      readonly property bool expanded: !!root.directory.expanded[key]
      readonly property var reading: workspace ? root.directory.readings[key] || null : null
      readonly property bool current: workspace && root.monitor.page==="projects" && root.pane.controller.projectKey===key
      readonly property string tag: root.connection.runner_id+"-"+modelData.kind+"-"+modelData.id
      width:parent.width
      spacing:Style.space(2)
      Disclosure {
        objectName:"nav-project-"+folder.tag
        text:folder.modelData.name
        hint:text+(folder.workspace ? " · Manifest project" : " · Project network")+"\n"+folder.modelData.id
        expanded:folder.expanded
        current:folder.current
        leftPadding:Style.space(12)
        suffix:(folder.workspace ? "" : "Legacy · ")+folder.modelData.ships.length
        onClicked:{
          var opening = root.directory.toggle(folder.key)
          if (opening && folder.workspace) root.monitor.showWorkspace(root.connection,folder.modelData.id,"")
        }
      }
      Repeater {
        model:folder.expanded ? folder.modelData.ships : []
        FleetShipButton {
          required property var modelData
          readonly property string key: root.connection.runner_id+"/"+modelData.id
          readonly property var sample: folder.reading && folder.reading.statuses && folder.reading.statuses[modelData.id]
          ship:modelData
          nested:true
          itemKey:folder.workspace ? folder.tag+"-"+ship.id : ship.id
          selectedInView:folder.workspace ? folder.current && root.pane.memberID===ship.id
            : root.monitor.shipPage && !!root.monitor.selected && root.monitor.selected.key===key
          statusInfo:!folder.workspace ? Model.shipStatus(root.connection,ship,root.monitor.service.now,root.monitor.service.observing)
            : sample && sample.ship===ship.ship && Workspace.fresh(folder.reading.observed,root.monitor.service.now) ? sample.status : Workspace.status(null)
          onClicked: {
            if (folder.workspace) root.monitor.showWorkspace(root.connection,folder.modelData.id,ship.id)
            else root.monitor.selectManagedShip(key)
          }
        }
      }
      Label {
        width:parent.width;leftPadding:Style.space(26);secondary:true;caption:true
        visible:folder.expanded && !folder.modelData.ships.length
        text:"No working ships"
      }
      Label {
        width:parent.width;leftPadding:Style.space(26);caption:true;color:Design.warning
        visible:folder.expanded && !!folder.reading && !!folder.reading.error
        text:"Status unavailable"
      }
    }
  }
  Label {
    width:parent.width;leftPadding:Style.space(12);secondary:true;caption:true
    visible:root.open && root.supported && (!root.listing || !!root.listing.error || !root.folders.length)
    text:!Model.available(root.connection,root.monitor.service.now) ? "Runner unavailable" : !root.listing ? "Reading projects…"
      : root.listing.error || "No projects yet"
  }
}
