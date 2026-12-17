import QtQuick
import QtTest
import Quickshell
import "Plugin" as Plugin

Item {
  id: test
  required property var window
  required property var widths
  property bool capture: false
  property int item: 0
  property int widthIndex: 0
  property int steps: 0
  property int waitForContent: 0
  property bool awaitingLayout: true
  property bool saving: false
  TestCase { id:input;name:"WalkthroughInput";when:false;optional:true }
  function check(v,message){if(!v)throw new Error(message)}
  readonly property var views: [
    "overview","technical","epochs","runtime-edit","runtime-switch","runtime-review","pier-actions","delete-review","running","logs","busy","comet-online",
    "offline","maintenance","epoch-review","routine","routine-edit","urls","recordings","activity","activity-detail",
    "projects","budget","member","home","diagnostics","manage","edit","connection","local","remote",
    "comet","key","fake","pier","import","storage","networks","hosted","hosted-login","apps",
    "development","permissions","agent","agent-directory","failure","projects-only","empty"
  ]
  readonly property string view: views[item] || ""
  readonly property string name: widths[widthIndex]+"-"+view
  function find(o,n,shownOnly) {
    if(shownOnly && !o.visible)return null
    if(o.objectName===n)return o
    var c=o.children || []
    for(var i=0;i<c.length;i++) {var f=find(c[i],n,shownOnly);if(f)return f}
    return null
  }
  function control(n) {
    var item=find(window.contentItem,n,true)
    check(!!item && item.visible,n+" missing or hidden")
    return item
  }
  function click(n) {
    var item=control(n)
    check(item.enabled,n+" disabled")
    item.clicked()
  }
  function show() {
    var w=window, s=w.service, setup=w.setupPane, page=view
    w.width=widths[widthIndex]
    w.height=widthIndex===0?620:780
    if(page==="overview") {
      var palette=Plugin.Design
      ;[palette.success,palette.warning,palette.danger,palette.accent].forEach(function(color){
        var fill=Qt.tint(palette.surface,palette.fade(color,0.1))
        check(palette.contrast(color,fill)>=4.5,"unreadable badge color "+color)
      })
      s.now=Date.now()
      s.memoryHistory={};s.cpuHistory={}
      s.connections=s.examples()
      s.firstRun=false
      s.lastResult=""
      s.lastError=""
      s.toastText=""
      s.requestIdentity=""
      w.selectedKey=""
      w.activityPane.expanded=""
      w.epochsExpanded=false
      w.pierActions=false
      w.maintenancePane.section="manual"
      setup.appDevelopmentPane.mapOpen=true
      setup.appDevelopmentPane.detailsOpen=false
      find(w.contentItem,"desktop-details-toggle").parent.expanded=false
      find(w.contentItem,"runtime-pane").following=true
      setup.developmentOptions=false
    }
    w.technical=page==="technical"
    if(page==="technical") {
      s.requestIdentity="req-"+s.digest.slice(0,32)
      s.lastResult="Recorded container "+s.digest+"."
      page="overview"
    } else if(page==="epochs") {
      click("epoch-list-toggle")
      page="overview"
    } else if(page==="runtime-edit") {
      click("epoch-list-toggle")
      click("edit-ship-ports")
      page="overview"
    } else if(page==="runtime-switch") {
      click("cancel-runtime-edit")
      click("choose-runtime-build")
      page="overview"
    } else if(page==="runtime-review") {
      var build=control("runtime-profile-choice")
      build.activated(1)
      var consent=control("runtime-change-consent")
      check(!consent.checked && !control("submit-runtime-change").enabled,"automatic build approval")
      consent.checked=true
      check(control("submit-runtime-change").enabled,"build approval ignored")
      click("cancel-runtime-change")
      click("choose-runtime-build")
      check(!consent.checked && build.currentIndex===0 && !consent.visible,"cancel kept a build choice")
      build.activated(1)
      page="overview"
    } else if(page==="pier-actions") {
      click("cancel-runtime-change")
      click("pier-actions-toggle")
      page="overview"
    } else if(page==="delete-review") {
      click("delete-pier-review")
      var typed=control("delete-pier-name"),submit=control("delete-pier-submit")
      typed.text="other"
      check(!submit.enabled,"wrong name accepted")
      typed.text=w.instance.id
      check(submit.enabled && control("overview-delete-pier").targetPath==="/srv/urbit/piers/"+w.instance.pier_path,"exact review target")
      page="overview"
    } else if(page==="running") {
      click("pier-actions-toggle")
      check(!find(w.contentItem,"delete-pier-name").text && !find(w.contentItem,"overview-delete-pier").target,"stale deletion review")
      s.connections=s.activeExamples()
      page="overview"
    } else if(page==="logs") {
      var pane=control("runtime-pane")
      pane.following=false
      pane.logs={source:"retained",observed_at:new Date().toISOString(),truncated:true,
        lines:["2026-12-15T03:10:11.987654321Z live: ready","error: digest sha256:"+s.digest,"2026-12-15T03:10:12Z Ames listening on 34885"]}
      page="overview"
    } else if(page==="busy") {
      control("runtime-pane").logs=null
      s.busy=true;s.currentAction="pack"
      var pending=s.examples(),i=pending[0].snapshot.instances[0]
      i.active_operation_id="op-"+s.digest.slice(0,32)
      i.runtime_status={stage:"maintenance-dispatched-comet-pack",running:true}
      pending[0].snapshot.operations[0].status="running"
      s.connections=pending
      page="overview"
    } else if(page==="comet-online") {
      s.busy=false;s.currentAction=""
      var list=s.activeExamples(),comet=list[0].snapshot.instances[0]
      comet.mode="comet"
      comet.ship="~dinnyt-divsud-rivdut-pitryl--macteb-nilbex-mistun-ponrus"
      comet.id="development-comet-with-an-unusually-long-highly-descriptive-name"
      s.connections=list
      page="overview"
    } else if(page==="offline") {
      var offline=s.examples()
      offline[0].status="unavailable";offline[0].error="Collector unavailable on runner-"+s.digest.slice(0,32)
      s.connections=offline
      page="overview"
    } else if(page==="maintenance") {
      s.memoryHistory={};s.cpuHistory={}
      var changed=s.examples()
      changed[0].snapshot.instances[0].config_revision=2
      s.connections=changed
    } else if(page==="epoch-review") {
      w.maintenancePane.reviewRetention(w.connection,w.instance)
      page="maintenance"
    } else if(page==="routine" || page==="routine-edit") {
      w.maintenancePane.clearReview()
      w.maintenancePane.section="routine"
      if(page==="routine-edit")control("routine-policy-card").editRequested()
      page="maintenance"
    } else if(page==="activity-detail") {
      var op=w.activityPane.events.find(function(e){return !!e.operationID})
      check(!!op,"no operation in activity")
      w.activityPane.expanded=op.key
      page="activity"
    } else if(page==="budget") {
      click("workspace-edit-budget")
      return
    } else if(page==="projects" || page==="member") {
      w.showWorkspace(s.connections[0],"e".repeat(32),page==="member"?"nec":"")
      return
    } else if(page==="agent-directory") {
      click("agent-skills-change")
      page="setup"
    } else if(page==="failure") {
      click("agent-skills-change")
      page="setup"
      setup.mode="agent"
      s.lastError="Cannot connect to runner-"+s.digest.slice(0,32)+". Reconnect the runner."
      s.toastText="Operation op-"+s.digest.slice(0,32)+" failed."
    } else if(page==="projects-only") {
      var one=s.examples()[0]
      one.snapshot.instances=[]
      w.selectedKey=""
      s.connections=[one]
      s.lastError=""
      s.toastText=""
      page="overview"
    } else if(page==="empty") {
      s.firstRun=true
      w.selectedKey=""
      s.connections=[]
      s.lastError=""
      s.toastText=""
      page="overview"
    } else if(["overview","maintenance","urls","recordings","activity"].indexOf(page)<0) {
      if(["comet","fake","key","pier","import"].indexOf(page)>=0) {
        setup.developmentOptions=page==="fake" || page==="pier"
        setup.mode="ship";setup.shipKind=page
      } else if(page==="hosted") {
        s.appExamples()
        setup.mode="hosted"
      } else if(page==="hosted-login") {
        click("hosted-renew-"+s.applicationConnections.ships[0].id)
      } else if(page==="diagnostics") {
        click("desktop-details-toggle")
      } else if(page==="permissions") {
        click("app-policy-map-toggle")
        click("app-policy-details")
      } else if(page==="edit") setup.editRunner(s.connections[1])
      else if(page==="connection") setup.editConnection(s.registrations[0])
      else setup.mode=page==="networks"?"projects":page
      page="setup"
    }
    w.page=page
    find(w.contentItem,"monitor-scroll").contentY=0
  }
  function inspect(o, left, right, values) {
    if(!o.visible || o.opacity===0)return
    var x=o.mapToItem(window.contentItem,0,0).x
    if(o.objectName==="metric-body" && o.y+o.implicitHeight>o.parent.height-4)
      console.log("ISSUE:",name,"metric overflow",o.y+o.implicitHeight,o.parent.height)
    // The zoomable tree is a two-axis canvas with its own pan controls.
    if(o.clip && o.width>0 && o.contentWidth>o.width+2) {
      left=x-o.contentX;right=left+o.contentWidth
    } else if(o.clip && o.width>0) { left=Math.max(x,left); right=Math.min(x+o.width,right) }
    // Text leaves only. An editor must preserve its exact value.
    if(o.paintedWidth!==undefined && o.readOnly===undefined && typeof o.text==="string" && o.text) {
      var t=o.text
      values.push(t)
      if(/sha256:|\bui-\d{11,}-|\b[a-f0-9]{12,}\b|[a-z0-9]{32,}|T\d\d:\d\d:\d\d\.\d{3,}Z/i.test(t))
        console.log("ISSUE:",name,"machine text",t.slice(0,180))
      if(o.width<=0 || x<left-2 || x+o.width>right+2 || (o.paintedWidth>o.width+2 && !o.truncated))
        console.log("ISSUE:",name,"bounds",left,right,x,o.width,o.paintedWidth,t.slice(0,100))
      if(o.paintedHeight>o.height+2 && !o.truncated)
        console.log("ISSUE:",name,"height",o.height,o.paintedHeight,t.slice(0,100))
    }
    var c=o.children||[]
    for(var i=0;i<c.length;i++)inspect(c[i],left,right,values)
  }
  function advance() {
    saving=false;steps=0;waitForContent=0;awaitingLayout=true
    if(++item===views.length) {
      if(++widthIndex===widths.length){console.log("PASS: UI walkthrough");Qt.quit();return}
      item=0
    }
  }
  function step() {
    if(saving)return
    if(steps===0){show();steps=1;return}
    var w=window,scroll=find(w.contentItem,"monitor-scroll")
    if((view==="projects"||view==="member") && !w.projectWorkspacePane.projectState) {
      if(++waitForContent>70)throw new Error("Missing project state "+w.projectWorkspacePane.controller.error)
      return
    }
    if(view==="development" && !w.setupPane.appDevelopmentPane.policyView) {
      check(++waitForContent<60,"permission map never loaded")
      return
    }
    // The response can arrive after the last rendered frame. Let the newly
    // created delegates complete a layout pass before measuring or hovering.
    if (awaitingLayout && ["projects","member","development"].indexOf(view)>=0) {
      awaitingLayout=false
      waitForContent=0
      return
    }
    if(view==="projects" && widthIndex===0 && steps!==2) {
      var label=control("workspace-runtime-zod")
      if (steps===1) {
        var p=label.mapToItem(scroll.contentItem,0,0)
        scroll.contentY=Math.min(Math.max(0,p.y-scroll.height/2), Math.max(0,scroll.contentHeight-scroll.height))
        steps=3;return
      }
      if (steps===3) {input.mouseMove(label,label.width/2,label.height/2);steps=4;return}
      var popup=find(label,"readout-hint").item
      if(steps===4) {
        if ((!popup || !popup.visible) && ++waitForContent<24)return
        check(!!popup && popup.visible && popup.text===label.hint && /sha256:/.test(popup.text) && !/sha256:/.test(label.text),"hover lost the exact runtime reference")
        input.mouseMove(w.contentItem,2,2)
        scroll.contentY=0
        steps=5;waitForContent=0;return
      }
      if(popup && popup.visible && ++waitForContent<10)return
      check(!popup || !popup.visible,"tooltip remained after pointer left")
      console.log("PASS: runtime hover and dismissal")
      steps=1
    }
    if(view==="activity-detail" && steps===1) {
      click("activity-copy-operation")
      check(Quickshell.clipboardText==="op-"+w.service.digest.slice(0,32),"copy lost the operation identity")
    }
    if(capture && steps===1) {
      w.height=Math.min(3200,Math.max(w.height,Math.ceil(scroll.contentHeight+w.height-scroll.height)+4))
      steps=2
      return
    }
    var values=[]
    inspect(w.contentItem,0,w.width,values)
    var shown=values.join("\n")
    if (view==="overview") check(/out of memory/.test(shown),"missing failure")
    if (view==="epochs" || view==="epoch-review") check(/Epoch 4 of 4/.test(shown) && !/0i90071/.test(shown),"opaque epoch boundary in summary")
    if (view==="runtime-edit") control("save-ship-http-port")
    if (view==="projects-only") check(control("empty-fleet-projects").enabled && shown.indexOf("No ships yet")<0 && shown.indexOf("0+ ships")<0,"project-only runner shown as empty")
    if (view==="technical") {
      var pruned=control("prune-history-detail")
      check(/2 epochs removed/.test(pruned.text) && /0i83527834962349/.test(pruned.hint),"prune summary lost its source")
    }
    if (view==="runtime-switch") check(control("runtime-profile-choice") && !find(w.contentItem,"save-ship-http-port").visible,"build shares the port editor")
    if (view==="runtime-review") check(!control("submit-runtime-change").enabled && !control("runtime-change-consent").checked,"stale build consent")
    if (view==="comet-online") check(control("monitor-ship-name").text==="~dinnyt…ponrus" && control("monitor-ship-name").fullName===w.instance.ship,"comet identity")
    if (view==="agent-directory") control("agent-skills-target")
    if (view==="running") check(/45.20%/.test(shown) && /1.53 GiB/.test(shown),"missing usage")
    if (view==="logs") check(control("runtime-log-text").text.indexOf("sha256:")<0 && /error:/.test(control("runtime-log-text").text),"log rendering")
    if (view==="delete-review") check(shown.indexOf(w.instance.pier_path)>=0,"incomplete deletion path")
    if (view==="routine-edit") control("save-routine")
    if (view==="routine") check(control("routine-policy-status").text==="Needs review","stale schedule appears enabled")
    if (view==="budget") control("workspace-save-budget")
    if (view==="permissions") check(!find(w.contentItem,"app-policy-tree").visible && control("app-policy-save"),"permissions missing")
    if (view==="apps") check(shown.indexOf("Example integration")>=0 && /Revoke/.test(shown),"permission recovery missing")
    if(values.length<6)throw new Error("Missing window contents")
    console.log("VIEW:",name,w.width,w.height,Math.ceil(scroll.contentHeight),values.length)
    if(!capture){advance();return}
    saving=true
    w.contentItem.grabToImage(function(image) {
      if(!image.saveToFile("/data/state/"+test.name+".png")) {console.error("FAIL: capture");Qt.exit(1);return}
      test.advance()
    })
  }
  Timer {
    running:true;repeat:true;interval:50
    onTriggered:try{test.step()}catch(e){console.error("FAIL:",test.name,e.message,e.stack);Qt.exit(1)}
  }
}
