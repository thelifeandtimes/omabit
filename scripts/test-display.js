#!/usr/bin/env node
// Shared display functions run in a bare JavaScript context like QML.
const assert = require("node:assert/strict")
const fs = require("node:fs")
const path = require("node:path")
const vm = require("node:vm")
function plugin(name) {
  const env = vm.createContext({})
  vm.runInContext(fs.readFileSync(path.join(__dirname, "../plugins/omabit", name), "utf8"), env)
  return env
}
const d = plugin("Display.js")
const digest = "a41e1b00".repeat(8)
const pin = "docker.io/registry/vere:4.6@sha256:" + digest
const id = "op-" + digest.slice(0,32)
const time = "2026-12-15T04:02:28.909771522Z"
const comet = "~doznec-salbud-salwex-sogref--tasweb-navfun-batwet-sigfet"
assert.equal(d.shipName("["+comet+"]"),"[~doznec…sigfet]")
assert.equal(d.logLine("found comet: "+comet),"found comet: ~doznec…sigfet")
assert.equal(d.shipName("~laglyd-midpet-dozzod-labbel"),"~laglyd-midpet-dozzod-labbel")
for (const normal of ["~dinnyt-divsud", "[~laglyd-midpet-dozzod-labbel]", "rc4-playground",
  "0i138474550", "0.6.1-rc.4+dev.ui.2", "HTTP 8080 · UDP 34543", "100.103.103.103:8000",
  "12.75 GiB", "sha256 mismatch", "Insufficient RAM. Raise the limit.", "<b>escaped</b>"]) {
  assert.equal(d.summary(normal), normal)
}
for (const technical of [digest, "SHA256:"+digest.toUpperCase(), pin, id,
  digest.slice(0,12), "local-"+digest.slice(0,56), "ui-1797314203166-bb11abcd1798",
  "incident-7b78c0bd-a6c4-4380-8056-bec5af6816cf", "UGrby90k".repeat(6),
  "SHA256:hEe30PWLt/rNTGxHD2++YJJhi1vdd9BOrQMIxNaO="]) {
  let message = "Failed " + technical + ". Retry."
  let value = d.summary(message)
  assert.match(value, /^Failed .*\. Retry\.$/)
  assert.doesNotMatch(value, /[a-f0-9]{12,}|sha256:|[a-z0-9]{32,}/i)
  assert(!value.includes(technical))
  assert.equal(d.summary(value), value)
}
assert.doesNotMatch(d.localTime(time), /T|Z|909771522|unavailable/)
assert.equal(d.localTime(time), d.localTime(time.slice(0,23)+"Z"))
assert.equal(d.summary("Saved "+time), "Saved "+d.localTime(time))
assert.equal(d.logLine(time+" error seeing "+pin), "2026-12-15T04:02:28Z error seeing docker.io/registry/vere:4.6 (pinned)")
assert.equal(d.logLine("2026-10-20T00:00:00Z http: fail 504"), "2026-10-20T00:00:00Z http: fail 504")
const view = d.logView("\n🌕 first "+digest+"\nplain\n"+id)
assert.equal(d.logHint(view, 0),"")
assert.equal(d.logHint(view, 1),"🌕 first "+digest)
assert.equal(d.logHint(view, view.text.indexOf("plain")-1),"🌕 first "+digest)
assert.equal(d.logHint(view, view.text.indexOf("plain")),"")
assert.equal(d.logHint(view, view.text.length),id)
assert.equal(d.logHint(view, -1),"")
assert.equal(d.logHint(null, 0),"")
assert.equal(d.imageName(pin), "Vere 4.6")
assert.equal(d.imageName("docker.io/tloncorp/vere@sha256:"+digest), "Vere")
assert.equal(d.imageName("sha256:"+digest), "Custom image")
assert.equal(d.runtimeName("vere-4.6-5a7614f"), "Official · Vere 4.6")
assert.equal(d.runtimeName("vere-4.6-jsonfix-0774857c"), "Reviewed · Vere 4.6 JSON fix")
assert.equal(d.runtimeName("vere-4.7-ca87120"), "Vere 4.7")
assert.equal(d.runtimeName("local-"+digest.slice(0,56)), "Local build")
assert.equal(d.path("/srv/urbit/example"), "/srv/urbit/example")
assert.equal(d.path("/home/runner/archive/omabit/development/projects/twelve/piers/zod"), "…/piers/zod")
assert.equal(d.path("/path/"+"directory-".repeat(9)+"/zod"),"…/zod")
assert(d.path("/path/"+"filename-".repeat(9)+".pill").endsWith(".pill"))
assert(d.path("/path/"+"filename-".repeat(9)+".pill").length<=46)
assert.equal(d.bytes(1024*1024*64), "64 MiB")
assert.equal(d.bytes(3.25*2**30), "3.25 GiB")
assert.equal(d.bytes(0), "0 B")
assert.equal(d.bytes(null), "Unknown")
assert.equal(d.amount(0.0001, "cores"), "<0.01 cores")
assert.equal(d.count(1, "ship"), "1 ship")
assert.equal(d.count(2, "ship"), "2 ships")
const workspace = plugin("Workspace.js")
assert.equal(workspace.operationName("up"),"Start fleet")
assert.equal(workspace.operationName("checkpoint-restore"),"Restore checkpoint")
assert.equal(workspace.operationName("later-feature"),"later feature")
const warning = (ship,n)=>({code:"configuration",message:ship+": loom address space exceeds the "+n+" GiB container RAM ceiling; loom is not RAM allocation"})
const alerts = [warning("zod",3),{code:"oom_killed",message:"Review zod"},warning("nec",3),warning("bus",4),
                {code:"configuration",message:"Unrecognized, keep intact"}]
const rows = workspace.alertRows(alerts)
assert.equal(rows.length, 4)
assert.match(rows[0].text, /zod, nec.*3 GiB/)
assert.equal(rows[1].critical, true)
assert.match(rows[2].text, /bus.*4 GiB/)
assert.equal(rows[3].text, alerts[4].message)
assert.equal(alerts.length,5)
const m = plugin("Model.js")
assert.equal(m.bytesText(4*2**30),"4 GiB")
assert.equal(m.bytesText(12*1024),"12 KiB")
const official="vere-4.6-5a7614f"
const catalogue={runtime_profiles:[{id:official,binary_sha256:digest},{id:"vere-4.6-jsonfix-0774857c",kind:"reviewed",vere_version:"4.6-82f4558"}]}
const pinned=m.runtimeChoices(catalogue,official)
assert.equal(pinned.length,2)
assert.equal(pinned[0].label,"Official · Vere 4.6")
assert(pinned[0].hint.includes(digest))
assert.equal(pinned[1].label,"Reviewed · Vere 4.6 JSON fix")
const builds = ["a","b"].map(x=>({id:"local-"+x.repeat(56),vere_version:"4.7-4b09a8d",binary_sha256:x.repeat(64)}))
const menu = m.runtimeChoices({runtime_profiles:builds},"")
assert.equal(menu[1].label,"Local build · Vere 4.7 · build 1")
assert.equal(menu[2].label,"Local build · Vere 4.7 · build 2")
for (let i=1;i<=2;i++) {
  assert.equal(menu[i].id,builds[i-1].id)
  assert(menu[i].hint.includes(builds[i-1].binary_sha256))
}
const projects = [{label:"Test",id:digest},{label:"Work",id:id},{label:"test",id:time}]
const names = m.projectChoices(projects)
assert.deepEqual(Array.from(names, p=>p.label), ["Test · 1","Work","test · 2"])
assert(names.every((name,i)=>name.hint.includes(projects[i].id)))
console.log("PASS: concise labels, diagnostic context, local timestamps and adaptive units")
