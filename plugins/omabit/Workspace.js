// Workspace member IDs are local to a project. Never use them as keys for
// managed-ship actions, even when the ID and @p match an ordinary ship.
function runnerKey(connection) {
  return connection ? JSON.stringify([connection.runner_id, connection.name, connection.mode]) : ""
}
function folderKey(runner, kind, id) {
  return JSON.stringify([runner, kind, id])
}
function supported(c) {
  return !!c && c.access_role === "operator" && Array.isArray(c.features)
    && c.features.indexOf("project-workspaces-v1") >= 0
}
function validName(name) {
  return typeof name === "string" && /^[a-z][a-z0-9-]{0,47}$/.test(name)
}
function folder(s, runner) {
  if (!s || s.format !== 1 || s.runner_id !== runner || !s.manifest || !validName(s.manifest.project)
      || typeof s.id !== "string" || !/^[0-9a-f]{32}$/.test(s.id)
      || !Number.isSafeInteger(s.revision) || s.revision < 1
      || !Array.isArray(s.members) || s.members.length > 256)
    throw new Error("Invalid project inventory")
  var seen = new Set()
  var ships = s.members.map(function(m) {
    var c = m && m.config
    if (!c || !validName(c.id) || seen.has(c.id) || typeof c.ship !== "string" || !/^~[a-z-]{3,64}$/.test(c.ship))
      throw new Error("Invalid project member")
    seen.add(c.id)
    return {id:c.id, ship:c.ship, mode:"fake"}
  })
  // List is a saved inventory. It is not evidence that a container is live.
  return {id:s.id, name:s.manifest.project, revision:s.revision, ships:ships}
}
function inventory(rows, runner) {
  if (!Array.isArray(rows) || rows.length > 4096) throw new Error("Invalid project inventory")
  var names = new Set(), ids = new Set()
  return rows.filter(function(s) { return !s || s.deleted !== true }).map(function(s) {
    var item = folder(s, runner)
    if (names.has(item.name) || ids.has(item.id)) throw new Error("Ambiguous project inventory")
    names.add(item.name)
    ids.add(item.id)
    return item
  }).sort(function(a,b) { return a.name.localeCompare(b.name) })
}
function fresh(observed, now) {
  var age = now - Date.parse(observed)
  return typeof observed === "string" && age >= -5000 && age < 60000
}
function observation(value, target) {
  var state = value && value.state, item = folder(state, target.runner)
  if (state.deleted || item.id !== target.id || item.name !== target.project || item.revision < target.revision
      || !fresh(value.observed_at,Date.now()) || !value.usage || !Array.isArray(value.alerts)
      || !value.alerts.every(function(a) {return a && typeof a.message === "string"})
      || !Array.isArray(state.checkpoints) || !state.checkpoints.every(function(c) {return c && Array.isArray(c.members)})
      || !state.pills || typeof state.pills !== "object" || Array.isArray(state.pills)
      || !Object.keys(state.pills).every(function(k) {return state.pills[k] && typeof state.pills[k].sha256 === "string"})
      || (state.operation && !state.operation.request)
      || !state.members.every(function(m) {return typeof m.state === "string" && !!m.config.runtime}))
    throw new Error("Project observation does not match the selected project")
  return item
}
// Build a bounded selection hint. Never forward the raw manifest, login
// codes or historic checkpoint members to an agent launcher.
function helpContext(c, value) {
  var s=value.state, usage=value.usage
  var snapshot={
    observed_at:value.observed_at, generation:s.generation, based_on:s.based_on || "",
    member_count:s.members.length, checkpoint_count:s.checkpoints.length, pill_count:Object.keys(s.pills).length,
    usage:{
      memory_bytes:usage.memory_bytes, cpu_cores:usage.cpu_cores, disk_bytes:usage.disk_bytes,
      host_available_memory_bytes:usage.host_available_memory_bytes, host_cpus:usage.host_cpus,
      host_available_disk_bytes:usage.host_available_disk_bytes
    },
    budgets:s.manifest.budgets, alerts:value.alerts.slice(0,16), network_id:s.network_id || "",
    repositories:s.manifest.repositories || [],
    members:s.members.slice(0,8).map(function(m){
      return {id:m.config.id, ship:m.config.ship, state:m.state, loom:m.config.loom,
              native_control:m.config.native_control, memory_gib:m.config.memory_gib, cpu_cores:m.config.cpu_cores,
              memory_bytes:m.memory_bytes, cpu_usage:m.cpu_cores, runtime_image:m.image_id || ""}
    }),
    checkpoints:s.checkpoints.slice(0,8).map(function(cp){
      return {name:cp.name, created_at:cp.created_at, members:cp.members.length}
    }),
    pills:Object.keys(s.pills).slice(0,8).map(function(k){
      return {name:k, sha256:s.pills[k].sha256, kind:s.pills[k].kind}
    })
  }
  if(JSON.stringify(snapshot).length>20000) {
    snapshot={observed_at:value.observed_at, member_count:s.members.length, checkpoint_count:s.checkpoints.length,
              note:"Read full project observation with the supplied command."}
  }
  return {runner_name:c.name, runner_id:c.runner_id, project:s.manifest.project,
          project_id:s.id, revision:s.revision, snapshot:snapshot}
}
function status(member) {
  if (!member) return {label:"Unknown",tone:"muted",detail:"Waiting for a current runtime observation."}
  if (member.oom_killed) return {label:"OOM",tone:"bad",detail:"Container ran out of memory."}
  var state = member.state
  if (member.error) return {label:"Check",tone:"warn",detail:String(member.error).slice(0,360)}
  if (state === "running") return {label:"Running",tone:"good",detail:"Running"}
  if (state === "exited" && member.exit_code) return {label:"Failed",tone:"bad",detail:"Exited with code "+member.exit_code}
  if (["failed","dead"].indexOf(state)>=0) return {label:"Failed",tone:"bad",detail:"Runtime failed"}
  if (["created","starting","restarting","stopping"].indexOf(state)>=0)
    return {label:state,tone:"accent",detail:"Runtime "+state}
  if (["stopped","exited","uninitialized","absent","disposed"].indexOf(state)>=0)
    return {label:state,tone:"muted",detail:state === "uninitialized" ? "Not booted" : "Runtime "+state}
  return {label:"Unknown",tone:"warn",detail:"Runtime state is unavailable."}
}
