function validId(value) {
  return typeof value === "string" && /^[A-Za-z0-9_-]{1,64}$/.test(value)
}

function validRemoteHost(value) { return typeof value==="string" && /^[A-Za-z0-9_][A-Za-z0-9._-]{0,252}$/.test(value) }
function validateRemoteSetup(value) {
  if (!value || value.version!==1 || ["idle","prepared","opening_terminal","authenticate","prepare","authorize","verify","connected","revoked","failed","interrupted"].indexOf(value.phase)<0 || typeof value.busy!=="boolean" || typeof value.message!=="string" || value.message.length>8192 || !Number.isInteger(value.ships) || value.ships<0)
    throw new Error("Invalid remote setup status")
  if (value.phase!=="idle" && (!/^[a-f0-9]{32}$/.test(value.id || "") || !value.options || !validRemoteHost(value.options.host) || !validId(value.options.name) || ["operator","observer"].indexOf(value.options.role)<0)) throw new Error("Remote setup target is not bound")
  if (value.phase==="connected" && (!validId(value.runner_id) || !validId(value.connection) || value.mode!=="development-managed")) throw new Error("Remote connection is not verified")
  return value
}
function remoteSetupArgs(options) {
  if (!options || !validRemoteHost(options.host)) throw new Error("Enter an SSH alias or hostname.")
  var args=["remote-setup-start","--host",options.host]
  ;[["name","name"],["user","user"],["port","port"],["config","ssh-config"],["owner","owner"],["role","role"]].forEach(function(pair){if(options[pair[0]])args=args.concat(["--"+pair[1],String(options[pair[0]])])})
  return args
}

function recommendedPillSource(settings, manifest) {
  settings=settings || {}
  // Omarchy can pass only the explicit inline settings. An explicitly empty
  // source stays empty; an omitted source uses the packaged default.
  if (settings.recommendedPillUrl !== undefined) return String(settings.recommendedPillUrl || "").trim()
  if (settings.defaultBootPill !== undefined) return String(settings.defaultBootPill || "").trim()
  var defaults=manifest && manifest.barWidget && manifest.barWidget.defaults
  return defaults && typeof defaults.recommendedPillUrl === "string" ? defaults.recommendedPillUrl.trim() : "https://urbit-foundation.s3.us-east-2.amazonaws.com/omabit.pill"
}

function validateSetupStatus(v) {
  if (!v || v.execution_model !== "owner-user") throw new Error("The local helper needs the owner-user release. Update the pinned tools before setting up this computer.")
  if (!v || typeof v.ready !== "boolean" || typeof v.can_setup !== "boolean" || !Array.isArray(v.checks) || v.checks.length > 64)
    throw new Error("Invalid local setup status")
  if (!v.checks.every(function(c) { return c && typeof c.id === "string" && typeof c.detail === "string" && c.detail.length <= 8192 && ["pass","missing","blocked","unknown","info"].indexOf(c.status) >= 0 }))
    throw new Error("Invalid prerequisite checks")
  if (v.packages_to_install !== undefined && (!Array.isArray(v.packages_to_install) || v.packages_to_install.length > 16 || !v.packages_to_install.every(function(p){return typeof p === "string" && /^[a-z0-9][a-z0-9+._-]{0,63}$/.test(p)})))
    throw new Error("Invalid native package plan")
  if (v.ready && (!v.connection || !validId(v.connection.name) || !validId(v.connection.runner_id) || v.connection.mode !== "development-managed" || v.browser_base !== "http://127.0.0.1"))
    throw new Error("Invalid local runner identity")
  v.compatibility_problem = ""
  if (v.compatibility) {
    try { validateHostCompatibility(v.compatibility) }
    catch (_) { v.compatibility = null; v.compatibility_problem = "Local host compatibility report could not be read. Update the Omabit and runner helpers, then Check again." }
  }
  return v
}

// Validate the optional diagnostic independently of inventory. Version support,
// provenance and operation eligibility are decisions made by the core report.
function validateHostCompatibility(r) {
  function object(v) { return !!v && typeof v === "object" && !Array.isArray(v) }
  function text(v, limit) { return typeof v === "string" && v.length <= limit && !/[\u0000-\u0008\u000b-\u001f\u007f]/.test(v) }
  function fields(v, names, limit) { return object(v) && names.every(function(n) { return v[n] === undefined || text(v[n],limit) }) }
  function list(v, limit, valid) { return v === undefined || v === null || Array.isArray(v) && v.length <= limit && v.every(valid) }
  if (!r || r.schema_version !== 1 || JSON.stringify(r).length > 65536
      || !text(r.policy_id,128) || !r.policy_id || !text(r.platform,128)
      || !r.distribution || !fields(r.distribution,["id","version_id","provider","profile"],256)
      || !list(r.distribution.id_like,16,function(s){return text(s,128)})
      || !fields(r,["installed_engine_version"],256)
      || !["compatibility","qualification","provenance"].every(function(n){return text(r[n],128)})
      || !["restart_pending","can_observe","can_stop","can_mutate"].every(function(n){return typeof r[n] === "boolean"})
      || !text(r.observed_at,128) || !isFinite(Date.parse(r.observed_at))
      || r.engine !== null && r.engine !== undefined && (!fields(r.engine,["version","api_version","min_api_version","cgroup_driver","cgroup_version"],256) || !fields(r.engine,["data_root"],2048) || typeof r.engine.rootless !== "boolean")
      || !list(r.packages,64,function(p){return p && fields(p,["role","name","version","upstream_version","provenance"],256) && fields(p,["detail"],8192) && list(p.executables,32,function(s){return text(s,2048)})})
      || !list(r.checks,128,function(c){return c && text(c.id,128) && text(c.status,128) && text(c.detail,8192)})
      || !list(r.guidance,32,function(s){return text(s,8192)})) throw new Error("Invalid host compatibility report")
  return r
}

function hostCompatibility(connection) {
  var value=connection && connection.host_compatibility
  return value ? value.report || value : null
}

function validateHostCompatibilityEnvelope(value, connection) {
  if (!value || value.schema_version !== 1 || value.protocol_version !== 1 || value.runner_id !== connection.runner_id || value.mode !== connection.mode
      || !hasFeature(connection,"host-compatibility-v1") || !hasFeature(value,"host-compatibility-v1") || connection.status === "identity_mismatch"
      || typeof value.expires_at !== "string" || !isFinite(Date.parse(value.expires_at))) throw new Error("Unbound host compatibility report")
  var report=validateHostCompatibility(value.report), lifetime=Date.parse(value.expires_at)-Date.parse(report.observed_at)
  if (lifetime <= 0 || lifetime > 300000) throw new Error("Invalid host compatibility expiry")
  if (value.metadata_observed_at !== undefined && (typeof value.metadata_observed_at !== "string" || !isFinite(Date.parse(value.metadata_observed_at))
      || Date.parse(value.metadata_observed_at)>Date.parse(report.observed_at))) throw new Error("Invalid native evidence time")
  return report
}

// Metadata inspection intentionally returns false capability flags without a
// running engine. Only a fresh, identity-bound live evaluation may restrict
// controls. Qualification/provenance strings are diagnostic; core owns policy.
function liveHostCompatibility(connection, now) {
  var value=connection && connection.host_compatibility
  if (!available(connection,now) || connection.host_compatibility_status !== "available" || connection.host_compatibility_error || connection.host_compatibility_problem
      || !value || !value.report || !value.report.engine || connection.snapshot.runner_id !== connection.runner_id || connection.snapshot.mode !== connection.mode) return null
  try {
    var report=validateHostCompatibilityEnvelope(value,connection)
    return fresh(report.observed_at,now,300000) && Date.parse(value.expires_at)>now ? report : null
  } catch (_) { return null }
}

function compatibilitySummary(r) {
  if (!r) return "Host compatibility: not reported"
  return "Host compatibility: "+r.compatibility+" · qualification: "+r.qualification+" · provenance: "+r.provenance
    +(r.restart_pending ? "\nEngine restart pending — installed packages and the running daemon differ. Review host guidance before a coordinated restart." : "")
}

function compatibilityEvidence(r, now, envelope) {
  if (!r) return ""
  var stale=!fresh(r.observed_at,now,300000) || envelope && envelope.expires_at && Date.parse(envelope.expires_at)<=now
  var text="Host evidence: "+shortTime(r.observed_at)+(stale ? " · stale; refresh to recheck" : "")
  if (envelope && envelope.metadata_observed_at) text+="\nNative package evidence: "+envelope.metadata_observed_at
  if (envelope && envelope.expires_at) text+="\nReport expires: "+envelope.expires_at
  return text
}

function compatibilityFacts(r, now, envelope) {
  if (!r) return ""
  var d=r.distribution, e=r.engine, lines=["Policy: "+r.policy_id+" · platform: "+r.platform,
    "Distribution: "+(d.id || "unknown")+(d.version_id ? " "+d.version_id : "")+" · provider: "+(d.provider || "unknown")+" · profile: "+(d.profile || "none"),
    "Installed engine: "+(r.installed_engine_version || "unknown")+" · running engine: "+(e && e.version || "not observed")]
  if (e) lines.push("Engine API: "+(e.api_version || "unknown")+" · minimum API: "+(e.min_api_version || "unknown")+" · rootless: "+(e.rootless ? "yes" : "no")+" · cgroup: "+(e.cgroup_driver || "unknown")+" / "+(e.cgroup_version || "unknown")+(e.data_root ? "\nEngine data root: "+e.data_root : ""))
  lines.push(r.engine ? "Reported live permissions: observe "+(r.can_observe ? "yes" : "no")+" · Stop "+(r.can_stop ? "yes" : "no")+" · new runtime work "+(r.can_mutate ? "yes" : "no") : "Metadata only: live control permissions have not been evaluated.")
  lines.push("Restart pending: "+(r.restart_pending ? "yes" : "no"))
  lines.push(compatibilityEvidence(r,now,envelope))
  ;(r.packages || []).forEach(function(p){lines.push("Package "+(p.role || "unknown")+": "+(p.name || "unknown")+" "+(p.version || "unknown")+(p.upstream_version ? " · upstream "+p.upstream_version : "")+" · provenance: "+(p.provenance || "unknown")+(p.detail ? "\n"+p.detail : ""))})
  return lines.join("\n")
}

function compatibilityChecks(r, details) {
  return !r ? "" : (r.checks || []).filter(function(c){return details || ["pass","info"].indexOf(c.status)<0}).map(function(c){return c.id+": "+c.status+" — "+c.detail}).join("\n")
}

function compatibilityGuidance(r) { return r ? (r.guidance || []).join("\n") : "" }

function hostCompatibilityHint(connection, now) {
  if (!connection) return "Host compatibility has not been checked yet."
  if (connection.host_compatibility_problem) return connection.host_compatibility_problem
  if (connection.status === "identity_mismatch") return "Host identity needs review before compatibility can be checked."
  if (!available(connection,now)) return "Runner inventory is unavailable. Showing last known ships and any independently verified host evidence."
  if (!hasFeature(connection,"host-compatibility-v1") || connection.host_compatibility_status === "unsupported") return "Update this runner for host-compatibility-v1 checks. Its existing ship inventory remains available."
  var problem=connection.host_compatibility_error && connection.host_compatibility_error.code
  if (problem === "host_report_identity_mismatch") return "Host compatibility identity did not match the pinned runner. Review the runner connection; its separate ship inventory is retained."
  if (problem === "host_report_timeout") return "Host compatibility check timed out. Refresh to retry; ship inventory remains available."
  var value=connection.host_compatibility
  if (connection.host_compatibility_status === "stale" || value && value.expires_at && Date.parse(value.expires_at) <= now) return "Host compatibility evidence is stale. Refresh to recheck before new runtime work."
  if (!hostCompatibility(connection)) return "Host compatibility report unavailable. Refresh to retry; update the collector and runner if it persists. Ship inventory remains available."
  if (!value.report) return "Host compatibility is diagnostic only. Update the collector and runner for identity-bound live reports."
  if (!hostCompatibility(connection).engine) return "Host metadata is available; live engine permissions are unresolved. Existing controls still use the runner's per-request safety checks."
  return ""
}
function setupStepIndex(step) {
  var groups = {check:0,key:1,download:2,authorize:3,packages:3,"package-verify":3,engine:4,access:4,services:4,verify:4,host:4,connect:5,ready:6}
  return groups[step] === undefined ? -1 : groups[step]
}
function setupStepLabel(step) {
  return {check:"Checking this computer",key:"Preparing desktop access",download:"Verifying host helper",authorize:"Waiting for OS authorization",packages:"Installing native packages","package-verify":"Verifying native packages",engine:"Preparing the dedicated engine",access:"Configuring private SSH access",services:"Installing background services",verify:"Checking runner readiness",host:"Host setup complete",connect:"Connecting your desktop",ready:"Ready to add a ship"}[step] || "Local setup"
}
function setupEvent(text) {
  if (text.length > 131072) throw new Error("Setup response exceeds limit")
  var v = JSON.parse(text)
  if (!v || (setupStepIndex(v.step) < 0 && v.step !== "setup") || ["running","complete","failed"].indexOf(v.status) < 0 || (v.message !== undefined && (typeof v.message !== "string" || v.message.length > 16384))) throw new Error("Invalid setup progress")
  if (v.result) validateSetupStatus(v.result)
  return v
}

function observation(text) {
  if (text.length > 2 * 1024 * 1024) throw new Error("Collector observation exceeds limit")
  var v = JSON.parse(text)
  if (!v || !validId(v.name) || !validId(v.runner_id)
      || ["available", "unavailable", "identity_mismatch"].indexOf(v.status) < 0
      || !isFinite(Date.parse(v.checked_at))) throw new Error("Invalid collector observation")
  if (v.status === "available" && (!v.snapshot || v.snapshot.runner_id !== v.runner_id
      || v.snapshot.mode !== v.mode || !Array.isArray(v.snapshot.instances)
      || !Array.isArray(v.snapshot.operations) || !Array.isArray(v.snapshot.incidents)))
    throw new Error("Collector snapshot identity mismatch")
  if (v.snapshot && !v.snapshot.instances.every(function(i) {
    return i && validId(i.id) && Number.isSafeInteger(i.config_revision) && i.config_revision > 0
      && Number.isSafeInteger(i.applied_revision) && i.applied_revision >= 0 && i.config
      && Number.isInteger(i.config.http_port) && Number.isInteger(i.config.ames_port)
      && Number.isInteger(i.config.loom)
  })) throw new Error("Invalid instance configuration in collector observation")
  v.host_compatibility_problem = ""
  if (v.host_compatibility) {
    try {
      var report=v.host_compatibility
      if (!hasFeature(v,"host-compatibility-v1") || v.status==="identity_mismatch" || report.runner_id !== undefined && report.runner_id !== v.runner_id)
        throw new Error("Unbound host compatibility report")
      if (report.report) {
        report=validateHostCompatibilityEnvelope(report,v)
      }
      validateHostCompatibility(report)
    } catch (_) {
      v.host_compatibility=null
      v.host_compatibility_problem="Host compatibility report could not be verified. Refresh and update the collector/runner helpers. Ship inventory remains available."
    }
  }
  return v
}

function merge(rows, next) {
  var previous = rows.filter(function(row) { return row.name === next.name && row.runner_id === next.runner_id })[0]
  if (previous && next.status !== "available") next.last_snapshot = previous.snapshot || previous.last_snapshot
  if (previous && (next.status==="unavailable" || next.project_inventory_status==="unavailable") && next.status!=="identity_mismatch") next.last_project_inventory=previous.project_inventory || previous.last_project_inventory
  return rows.filter(function(row) { return row.name !== next.name }).concat([next])
    .sort(function(a, b) { return a.name.localeCompare(b.name) })
}

function projectMembers(connection) {
  var v=connection && (connection.project_inventory || connection.last_project_inventory)
  if (!v || v.schema_version!==1 || v.runner_id!==connection.runner_id || v.mode!==connection.mode || v.basis!=="stored-reservations" || v.runtime_observation!=="not-performed" || !isFinite(Date.parse(v.read_at)) || !Array.isArray(v.projects)) return []
  var rows=[],ids={}
  for (var p of v.projects) {
    if (!p || !validId(p.id) || p.revision!==1 || typeof p.label!=="string" || !Array.isArray(p.members) || !validDigest(p.review_digest)) return []
    for (var m of p.members.concat(p.additional_members || [])) {
      if (!m || !validId(m.instance_id) || ids[m.instance_id] || typeof m.ship!=="string" || !/^~[a-z]{3}$/.test(m.ship) || !Number.isInteger(m.http_port) || m.http_port<1024 || m.http_port>65535) return []
      ids[m.instance_id]=true
      rows.push({id:m.instance_id,ship:m.ship,label:m.instance_id,mode:"fake",project_id:p.id,project_label:p.label,config_revision:p.revision,applied_revision:0,
        config:{http_port:m.http_port,ames_port:0,loom:31},endpoint:"http://127.0.0.1:"+m.http_port,observed_state:"unknown",health:"unknown"})
    }
  }
  return rows
}
function fleetInstances(connection) { var live=instances(connection); return live.concat(projectMembers(connection).filter(function(m){return !live.some(function(i){return i.id===m.id})})) }

function instances(connection) { return ((connection && (connection.snapshot || connection.last_snapshot)) || {}).instances || [] }

function fakeIdentity(value) { value=String(value || "").trim(); return value[0] === "~" ? value : "~"+value }
function ownedPierPath(ship) {
  ship=fakeIdentity(ship)
  if (!/^~(?:[a-z]{3}|[a-z]{6}(?:-[a-z]{6}){0,3})$/.test(ship)) return ""
  var folder={Galaxies:"galaxies",Stars:"stars",Planets:"planets",Moons:"moons"}[shipType({ship:ship})]
  return folder ? "livenet/"+folder+"/"+ship.slice(1)+"/"+ship.slice(1) : ""
}
function optionalPort(value) {return String(value).trim()==="" || /^\d+$/.test(String(value)) && Number(value)>=1024 && Number(value)<=65535}
function bootstrapProblem(kind, source) {
  if (kind === "bare") return ""
  if (kind !== "recommended") return "Choose bare bootstrap or Recommended Apps."
  if (!String(source || "").trim()) return "The Recommended Apps pill is not configured yet. Set its direct release download URL in Omabit's plugin settings."
  if (!/^https:\/\/[^\s/@?#]+(?:[/?][^\s]*)?$/.test(String(source))) return "Recommended Apps requires a direct HTTPS pill download URL."
  return ""
}
function bootstrapArgs(kind, source) {
  var problem=bootstrapProblem(kind,source)
  if (problem) throw new Error(problem)
  return kind === "bare" ? ["--bootstrap","bare"] : ["--bootstrap","recommended","--pill",String(source).trim()]
}
function fakeOptionsProblem(connection, ship, pier) {
  if (!hasFeature(connection,"fake-ship-options")) return "Update this runner to choose a fake identity and pier directory."
  if (fakeIdentity(ship).length>28) return "The official runtime creates fake galaxies, stars, planets or moons; fake comet creation is unsupported."
  if (!/^~(?:[a-z]{3}|[a-z]{6}(?:-{1,2}[a-z]{6}){0,7})$/.test(fakeIdentity(ship))) return "Enter a fake Urbit identity such as ~bus or ~sampel-palnet."
  if (!validPierPath(pierPath("fake","",ship,pier))) return "Use a ship folder name or fakeships/project/ship/pier path with letters, digits, underscores and hyphens."
  return ""
}
function validPierPath(value) {
  value=String(value || "")
  if (value[0]==="@") {
    var root=value.slice(1).split("/")[0]
    if (!/^[A-Za-z0-9][A-Za-z0-9_-]{0,63}$/.test(root) || root==="default") return false
    value=value.slice(root.length+2)
  }
  var p=value.split("/")
  return String(value).length<=384 && p.length<=8 && p.every(function(s){return /^[A-Za-z0-9][A-Za-z0-9_-]{0,63}$/.test(s)})
    && (p[0]==="fakeships" && p.length>=3 || p[0]==="livenet" && p.length>=4 && ["galaxies","stars","planets","moons","comets"].indexOf(p[1])>=0)
}
function storageRoots(connection) {
  var c=connection && connection.snapshot && connection.snapshot.piers
  return c && c.roots && c.roots.length ? c.roots.filter(function(r){return r.id==="default"}).concat(c.roots.filter(function(r){return r.id!=="default"})) : [{id:"default",path:c && c.root || "/srv/urbit/piers"}]
}
function splitStoragePath(path) {
  var parts=String(path || "").split("/"), root=parts[0][0]==="@" ? parts.shift().slice(1) : "default"
  return {root:root,path:parts.join("/")}
}
function storagePath(root,path) {
  if (root==="") return ""
  root=root || "default";path=String(path || "")
  // A pasted prefix must agree with the visible selector, never override it.
  if (path[0]==="@") return splitStoragePath(path).root===root ? path : ""
  return root==="default" ? path : "@"+root+"/"+path
}
function pierMoveTarget(connection,instance) {
  if (!connection || !instance) return null
  var catalogue=connection.snapshot && connection.snapshot.piers
  var source=catalogue && (catalogue.candidates || []).filter(function(p){return p.path===instance.pier_path})[0]
  var location=storageRoots(connection).filter(function(r){return r.id===splitStoragePath(instance.pier_path).root})[0], identity=location && location.identity || {}
  return Object.freeze({connection:connection.name,runner:connection.runner_id,instance:instance.id,revision:instance.config_revision,
    path:instance.pier_path,ship:instance.ship || "",mode:instance.mode || "",absolutePath:absolutePierPath(connection,instance.pier_path),rootIdentity:JSON.stringify([identity.device,identity.inode,identity.birth]),fingerprint:source ? source.fingerprint : ""})
}
function currentPierMove(connection,target,now) {
  if (!target || !available(connection,now) || connection.name!==target.connection || connection.runner_id!==target.runner || connection.access_role!=="operator" || !hasFeature(connection,"pier-storage")) return false
  var i=instances(connection).filter(function(i){return i.id===target.instance})[0]
  if (!i || !validPierPath(i.pier_path) || i.desired_state!=="stopped" || ["stopped","uninitialized"].indexOf(i.observed_state)<0 || !fresh(i.observed_at,now,30000) || i.active_operation_id || i.recovery_required || i.delete_pending || handoffFenced(i)) return false
  var current=pierMoveTarget(connection,i)
  if (!Object.keys(current).every(function(key){return current[key]===target[key]})) return false
  var catalogue=connection.snapshot.piers
  var source=catalogue && (catalogue.candidates || []).filter(function(p){return p.path===target.path})[0]
  if (source && (source.enrolled_by!==i.id || source.moved===true || !currentPierSource(connection,source,now))) return false
  return !catalogue || !catalogue.error
}
function absolutePierPath(connection,path) {
  var parts=String(path || "").split("/"), id=parts[0][0]==="@" ? parts.shift().slice(1) : "default"
  var root=storageRoots(connection).filter(function(r){return r.id===id})[0]
  return root ? root.path+"/"+parts.join("/") : path
}
function hostPath(value) { return typeof value==="string" && value.length>1 && value.length<=2048 && value[0]==="/" && !/[\u0000\r\n,\"]/.test(value) && value.split("/").slice(1).every(function(s){return s && s!=="." && s!==".."}) }
function canDeletePier(connection,instance,now) {
  return writable(connection,now) && connection.access_role==="operator" && hasFeature(connection,"delete-pier") && !!instance && validPierPath(instance.pier_path) && !handoffFenced(instance) && (!instance.external_import || ["complete","enrolling"].indexOf(instance.external_import.stage)>=0 || instance.external_import.stage==="reviewed" && !instance.external_import.holding_path) && !instance.active_operation_id && instance.desired_state==="stopped" && (instance.delete_pending || ["stopped","uninitialized"].indexOf(instance.observed_state)>=0)
}
function externalReviewCurrent(connection,review,path,now) {
  return writable(connection,now) && connection.access_role==="operator" && hasFeature(connection,"import-pier") && !!review && review.runner===connection.runner_id && review.connection===connection.name && review.source.path===path && validDigest(review.source.fingerprint) && now-review.loadedAt>=0 && now-review.loadedAt<300000
}
function canRecoverImport(connection,instance,now) {
  return available(connection,now) && connection.access_role==="operator" && hasFeature(connection,"recover-import") && !!instance && instance.desired_state==="stopped" && !instance.active_operation_id && !instance.delete_pending && !handoffFenced(instance) && !!instance.external_import && instance.external_import.stage==="enrolling" && !!instance.runtime_status && instance.runtime_status.import_recovery_available===true
}
function importRecoveryTarget(connection,instance) {
  return {runner:connection.runner_id,connection:connection.name,instance:instance.id,revision:instance.config_revision,path:instance.pier_path,ship:instance.ship,source:instance.external_import.source,holding:instance.external_import.holding_path || ""}
}
function currentImportRecovery(connection,instance,target,now) {
  if (!target || !canRecoverImport(connection,instance,now) || !instance.external_import) return false
  var current=importRecoveryTarget(connection,instance)
  return ["runner","connection","instance","revision","path","ship","source","holding"].every(function(key){return target[key]===current[key]})
}
function validatePierImportPreview(v,runner,path,root,profile) {
  if (String(v && v.runtime_profile || "")!==String(profile || "")) throw new Error("Import runtime changed. Inspect again with the intended immutable runtime.")
  if (!v || v.runner_id!==runner || !v.source || v.source.path!==path || !validDigest(v.source.fingerprint) || !Number.isSafeInteger(v.source.bytes) || v.source.bytes<0 || v.source.bytes>8796093022208 || !Number.isInteger(v.source.files) || v.source.files<0 || v.source.files>8192 || v.storage_root!==root || !validId(v.instance_id) || !validPierPath(v.destination) || typeof v.ship!=="string" || !/^~[a-z-]+$/.test(v.ship) || ["livenet","fakenet"].indexOf(v.network)<0 || !Number.isInteger(v.http_port) || v.http_port<1024 || v.http_port>65535 || typeof v.in_place!=="boolean") throw new Error("Import review does not match the selected source, host and storage location.")
  var parts=v.destination.split("/"),location=parts[0][0]==="@" ? parts.shift().slice(1) : "default"
  if (location!==root || parts[parts.length-1]!==v.ship.slice(1) || parts[parts.length-2]!==v.instance_id || (v.network==="fakenet" ? v.kind!=="fake" || parts[0]!=="fakeships" : parts[0]!=="livenet" || parts[1]!==({galaxy:"galaxies",star:"stars",planet:"planets",moon:"moons",comet:"comets"})[v.kind])) throw new Error("Import identity and destination classification disagree.")
  return v
}
function importStage(stage) {
  return ({reviewed:"Reviewing the stopped source", "holding-source":"Securing the source in its private holding directory",moving:"Moving the pier into the selected location",copying:"Copying the pier across filesystems",verifying:"Verifying source and destination contents","removing-source":"Removing the verified old copy",enrolling:"Enrolling the stopped ship",complete:"Import complete — ship remains stopped"})[stage] || "Waiting for the runner"
}
function importRequestKey(target) { return target ? JSON.stringify([target.runner,target.connection,target.request]) : "" }
function importProgress(connections,target,now) {
  var empty={active:true,indeterminate:true,value:0,detail:target ? target.message : "",log:""}
  if (!target || target.kind!=="import-pier") return empty
  if (target.progress && !target.progress.active) return target.progress
  if (target.status==="failed") {empty.active=false;empty.indeterminate=false;return empty}
  var c=connections.filter(function(c){return c.runner_id===target.runner && c.name===target.connection})[0]
  if (!available(c,now)) {empty.detail="Connection unavailable. The runner may still be importing; wait for its receipt before retrying.";return empty}
  var op=(c.snapshot.operations || []).filter(function(o){return o.instance_id===target.instance && o.request_id===target.request && o.kind==="import-pier" && (!target.operation || o.id===target.operation) && (!target.revision || o.config_revision===target.revision)})[0]
  var i=instances(c).filter(function(i){return i.id===target.instance && (!op || i.config_revision===op.config_revision)})[0]
  var done=!!op && op.status==="succeeded", failed=!!op && ["failed","interrupted"].indexOf(op.status)>=0
  // The receipt resolves this request even after configure, deletion or reuse of
  // its instance name. Only current, matching source evidence supplies step logs.
  if (!op || !i || !i.external_import || i.external_import.source!==target.source) return done ? {active:false,indeterminate:false,value:1,detail:"Import complete — recorded request succeeded. Current ship details are unavailable for this request.",log:""} : failed ? {active:false,indeterminate:false,value:0,detail:"Import needs review. Its recorded data has been retained.",log:"Import stopped: "+String(op.message || "Inspect the recorded source and destination before retrying.").slice(0,512)} : empty
  var s=i.external_import
  var ratio=s.total_bytes>0 ? Math.max(0,Math.min(1,(s.copied_bytes || 0)/s.total_bytes)) : 0
  var events=Array.isArray(s.events) ? s.events.slice(-16) : []
  var log=events.map(function(e){return (e.at ? humanTime(e.at,now)+" · " : "")+importStage(e.stage)}).join("\n")
  if(failed)log+="\nImport stopped: "+String(op.message || "Inspect the recorded source and destination before retrying.").slice(0,512)
  return {active:!done&&!failed,indeterminate:!done&&!failed&&s.stage!=="copying",value:done ? 1 : ratio,detail:failed ? "Import needs review. Its recorded data has been retained." : done ? importStage("complete") : importStage(s.stage)+(s.stage==="copying" ? " · "+bytesText(s.copied_bytes || 0)+" / "+bytesText(s.total_bytes || 0) : ""),log:log}
}
function completedImportTarget(connections,target,now) {
  if (!target || target.kind!=="import-pier") return null
  var c=connections.filter(function(c){return c.runner_id===target.runner && c.name===target.connection})[0]
  if (!available(c,now)) return null
  var op=(c.snapshot.operations || []).filter(function(o){return o.kind==="import-pier" && o.status==="succeeded" && o.instance_id===target.instance && o.request_id===target.request && (!target.operation || o.id===target.operation) && (!target.revision || o.config_revision===target.revision)})[0]
  if (!op) return null
  var i=instances(c).filter(function(i){return i.id===target.instance && i.config_revision===op.config_revision && i.pier_path===target.path && i.ship===target.ship && i.external_import && i.external_import.source===target.source && i.external_import.stage==="complete"})[0]
  return i ? {connection:c,instance:i} : null
}
function pierPath(kind,name,ship,input) {
  input=String(input || "").trim()
  if (input.indexOf("/")>=0) return input
  return (kind==="fake" ? "fakeships/" : "livenet/comets/")+(input || name || fakeIdentity(ship).slice(1))+"/"+(kind==="fake" ? fakeIdentity(ship).slice(1) : "pier")
}
function discoveredPiers(connections) {
  var out=[]
  connections.forEach(function(c){var catalogue=c.snapshot && c.snapshot.piers;if(c.status==="available" && catalogue && !catalogue.error && Array.isArray(catalogue.candidates))catalogue.candidates.forEach(function(p){if(!p.enrolled_by || p.moved)out.push({connection:c,source:p})})})
  return out
}
function currentPierSource(connection,source,now) {
  var catalogue=connection && connection.snapshot && connection.snapshot.piers
  return !!source && validPierPath(source.path) && validDigest(source.fingerprint) && available(connection,now) && hasFeature(connection,"pier-storage") && !!catalogue && catalogue.runner_id===connection.runner_id && !catalogue.error && fresh(catalogue.observed_at,now,30000)
    && Array.isArray(catalogue.candidates) && catalogue.candidates.some(function(p){return p.path===source.path && p.fingerprint===source.fingerprint && !p.busy && !p.problem && p.enrolled_by===source.enrolled_by && p.moved===source.moved})
}
function httpPortOwner(connection, port) {
  return fleetInstances(connection).filter(function(i) {
    var observed = String(i.endpoint || "").match(/:([0-9]+)\/?$/)
    return i.config.http_port === Number(port) || observed && Number(observed[1]) === Number(port)
  })[0] || null
}
function registrationProblem(connection, name, port, kind, now) {
  if (!writable(connection,now) || connection.access_role !== "operator" || !hasFeature(connection,kind === "comet" ? "create-comet" : "create-fake")) return "Select an available operator runner."
  if (!validId(name)) return "Use 1–64 letters, numbers, hyphens or underscores for the instance name."
  if (fleetInstances(connection).some(function(i){return i.id === name})) return "Instance “"+name+"” already exists on this runner. Choose another name or open it in the fleet."
  if (!Number.isInteger(Number(port)) || Number(port)<1024 || Number(port)>65535) return "Choose a host HTTP port from 1024 to 65535."
  var owner=httpPortOwner(connection,port)
  return owner ? "HTTP port "+port+" is already reserved by “"+owner.id+"”." : ""
}
function suggestInstance(connection, kind) {
  var base=kind === "comet" ? "comet" : "development", n=1, name=base+"-"+n
  while(fleetInstances(connection).some(function(i){return i.id === name})) name=base+"-"+(++n)
  return name
}
function suggestHTTPPort(connection) {
  for(var port=18080;port<=65535;port++) if(!httpPortOwner(connection,port)) return String(port)
  return ""
}
function instanceTitle(instance) {
  if (!instance) return "Ship identity unavailable"
  return instance.mode === "fake" ? "[" + (instance.ship || "~zod") + "]" : instance.ship || "Identity pending"
}
function shipType(instance) {
  if (instance.mode === "fake") return "Fakeships"
  if (instance.mode === "comet") return "Comets"
  var name=String(instance.ship || "").replace(/^~/,"").replace(/-/g,"")
  if (!/^[a-z]+$/.test(name)) return "Unassigned"
  return name.length === 3 ? "Galaxies" : name.length === 6 ? "Stars" : name.length === 12 ? "Planets"
    : name.length > 12 && name.length <= 24 && name.length % 6 === 0 ? "Moons"
    : name.length > 24 && name.length <= 48 && name.length % 6 === 0 ? "Comets" : "Unassigned"
}
function shipGroups(connection) {
  return ["Galaxies","Stars","Planets","Moons","Comets","Fakeships","Unassigned"].map(function(type) {
    return {type:type,ships:instances(connection).filter(function(i){return !i.project_id && shipType(i) === type}).slice().sort(function(a,b) {
      return Number(b.observed_state === "running")-Number(a.observed_state === "running")
        || String(a.ship || "").localeCompare(String(b.ship || "")) || a.id.localeCompare(b.id)
    })}
  }).filter(function(group){return group.ships.length > 0}).concat(fleetInstances(connection).filter(function(i){return !!i.project_id}).reduce(function(groups,i){
    var group=groups.filter(function(g){return g.project===i.project_id})[0]
    if(!group){group={type:"Project · "+(i.project_label || "Network "+(groups.length+1)),project:i.project_id,ships:[]};groups.push(group)}
    group.ships.push(i);return groups
  },[]))
}
function registrationFailure(text) {
  var code=errorCode(text)
  return {message:errorMessage(text),uncertain:["instance_exists","port_conflict","pier_path_conflict","pier_changed_or_busy","pier_not_found","pier_already_enrolled","relink_conflict","invalid_state","revision_conflict","recovery_required","ship_already_enrolled","source_changed","source_reserved","source_unavailable","identity_changed","key_staging_failed","development_capacity","invalid_request","comet_mode_required","unauthorized_peer","operator_required","ssh_access_denied"].indexOf(code)<0}
}
function errorCode(text) { try { return JSON.parse(text).error.code || "" } catch (_) { return "" } }
function inspectionRejected(code,text,outputFailed) {
  // These operate errors are returned before journal admission. Generic client,
  // transport and journal errors cannot establish whether a request took effect.
  return !outputFailed && (code===2 || code===1 && ["invalid_state","revision_conflict","invalid_request","instance_not_found","instance_busy","handoff_fenced","deletion_pending","recovery_required","unauthorized_peer","operator_required","ssh_access_denied"].indexOf(errorCode(text))>=0)
}
function runnerPreference(preferences, connection) { return connection ? (preferences || {})[connection.runner_id] || {} : {} }
function runnerTitle(connection, preferences) { return runnerPreference(preferences, connection).label || connection.name }
function runnerAddress(connection, registrations, preferences) {
  var pref = runnerPreference(preferences, connection)
  var registration = (registrations || []).filter(function(r) { return r.name === connection.name && r.runner_id === connection.runner_id })[0]
  if (pref.location) return pref.location
  return !registration ? "Connection details loading" : registration.transport === "unix" ? "Local · Unix socket" : "SSH · " + registration.ssh.host
}

function shipStatus(connection, instance, now, observing) {
  if (!observing || !available(connection, now)) return {label: "Unknown", tone: "muted", detail: "Runner unavailable; showing last known ship."}
  if (instance.project_id && !instance.observed_at) return {label:"Project",tone:"muted",detail:"Reserved project member. Runtime status is unavailable."}
  if (handoffFenced(instance)) return {label:instance.handoff.state==="moved" ? "Moved" : instance.handoff.error ? "Move paused" : "Moving",tone:instance.handoff.error ? "warn" : "muted",detail:instance.handoff.error || instance.handoff.message || "Stopped host move; Start is fenced."}
  if (instance.observed_state === "missing") return {label:"Missing pier",tone:"warn",detail:"The registered directory is missing or replaced. Review discovered piers in Setup → Pier storage; storage will not be recreated automatically."}
  if (instance.recovery_required) return {label: "Recovery", tone: "bad", detail: runtimeDetail(instance)}
  if (instance.active_operation_id) return {label: runtimeStage(instance.runtime_status && instance.runtime_status.stage) || "Working", tone: "accent", detail: runtimeDetail(instance)}
  if (!fresh(instance.observed_at,now,30000)) return {label: "Stale", tone: "warn", detail: "The runner is reachable, but the runtime observation is stale."}
  if (instance.observed_state === "running") return instance.health === "healthy"
    ? {label: "Healthy", tone: "good", detail: "Running · healthy"}
    : {label: "Check", tone: "warn", detail: "Running · health " + (instance.health || "unknown")}
  if (instance.observed_state === "uninitialized") return {label: "Not booted", tone: "muted", detail: "Registered; first explicit Start initializes the ship."}
  if (instance.identity_pending) return {label:"Verify identity",tone:"muted",detail:"Start the enrolled pier to verify its expected identity. Mutating maintenance stays unavailable until verification succeeds."}
  if (instance.observed_state === "stopped") return {label: "Stopped", tone: "muted", detail: "Runtime stopped"}
  return {label: instance.observed_state || "Unknown", tone: "warn", detail: "Observed state: " + (instance.observed_state || "unknown")}
}

function fleet(connections) {
  var out = []
  connections.forEach(function(c) { fleetInstances(c).forEach(function(i) {
    out.push({key: c.runner_id + "/" + i.id, connection: c, instance: i})
  }) })
  return out
}

function browserBase(value) {
  value = String(value || "").trim().replace(/\/$/, "")
  if (!value) return ""
  if (!/^https?:\/\/(\[[0-9a-fA-F:]+\]|[A-Za-z0-9](?:[A-Za-z0-9.-]*[A-Za-z0-9])?)$/.test(value))
    throw new Error("Use http://host or https://host without a port, path, or credentials.")
  return value
}

function connectionEditArgs(target, name, transport, address, config) {
  if (!target || !validId(target.name) || !validId(target.runner_id) || !Number.isSafeInteger(target.revision) || target.revision < 1 || !validId(name))
    throw new Error("Select a current enrollment and a valid connection name.")
  if (transport !== "ssh" && transport !== "unix") throw new Error("Select SSH or local socket.")
  var args = ["runner-edit",target.name,"--runner-id",target.runner_id,"--revision",String(target.revision),"--name",name,transport === "ssh" ? "--ssh" : "--socket",address]
  if (config && transport === "ssh") args = args.concat(["--ssh-config",config])
  return args
}

function canCopyCode(connection, instance, now) {
  return available(connection,now) && connection.access_role === "operator" && hasFeature(connection,"login-code")
    && shipLive(connection,instance,now)
    && fresh(instance.observed_at,now,30000) && !!instance.resources && /^[0-9a-f]{64}$/.test(instance.resources.container_id || "")
}
function shipLive(connection,instance,now) {
  return available(connection,now) && !!instance && instance.observed_state==="running" && instance.health==="healthy"
    && !instance.identity_pending && !instance.recovery_required && !instance.active_operation_id && !handoffFenced(instance)
    && instance.applied_revision===instance.config_revision && fresh(instance.observed_at,now,30000)
}
function codeUnavailable(connection,instance,now,observing) {
  if (!observing || !available(connection,now)) return "Connect to the runner for +code access."
  if (connection.access_role !== "operator") return "Operator access is required to copy +code."
  if (!hasFeature(connection,"login-code")) return "Update this runner to enable +code access."
  if (instance && instance.active_operation_id) return "Wait for the ship's current operation to finish."
  if (instance && instance.recovery_required) return "Review the recovery details and runtime logs before restarting or retrieving +code."
  if (!instance || instance.observed_state !== "running") return "Start the ship to retrieve its +code."
  if (!shipLive(connection,instance,now)) return "Waiting for the ship to be healthy and its identity verified."
  return canCopyCode(connection,instance,now) ? "" : "Waiting for a fresh runtime identity."
}

function importAvailable(connections, target, now) {
  return !!target && connections.some(function(c) { return c.name === target.connection && c.runner_id === target.runner
    && available(c,now) && c.access_role === "operator" && hasFeature(c,"import-qualified-fake") })
}
function validImportSource(source) {
  return !!source && /^[0-9a-f]{32}$/.test(source.run_id || "") && validDigest(source.content_digest)
    && source.ship === "~zod" && Number.isInteger(source.files) && source.files > 0 && source.files <= 8192
    && byteCount(source.bytes) && source.bytes <= 8796093022208 && isFinite(Date.parse(source.qualified_at))
}
function importTarget(catalogue, source, name, port, now) {
  if (!catalogue || now-catalogue.loadedAt > 300000 || now < catalogue.loadedAt-5000 || !validImportSource(source) || source.claimed_by
      || !validId(name) || !Number.isInteger(Number(port)) || Number(port)<1024 || Number(port)>65535)
    throw new Error("Select a fresh unclaimed source, a valid instance name and an HTTP port.")
  if (!catalogue.sources.some(function(s) { return s.run_id === source.run_id && s.content_digest === source.content_digest && !s.claimed_by }))
    throw new Error("The source does not belong to the selected catalogue.")
  return {connection:catalogue.connection,runner:catalogue.runner,loadedAt:catalogue.loadedAt,
    source:JSON.parse(JSON.stringify(source)),instance:name,port:Number(port)}
}
function importArgs(target,id) {
  return ["--runner",target.connection,"--expected-runner-id",target.runner,"import-fake",target.instance,
    "--source-run",target.source.run_id,"--expected-digest",target.source.content_digest,"--http-port",String(target.port),"--request-id",id,"--confirm-stopped"]
}

function shipURL(connection, instance, registrations, preferences) {
  if (!connection || !instance) return ""
  var url = instance.endpoint || ""
  if (!/^https?:\/\/(\[[0-9a-fA-F:]+\]|[A-Za-z0-9.-]+):[0-9]{1,5}\/?$/.test(url)) return ""
  var base = runnerPreference(preferences, connection).browserBase
  // Use the observed endpoint port: a staged configuration may not be applied yet.
  if (base) { try { return browserBase(base) + ":" + url.match(/:([0-9]+)\/?$/)[1] } catch (_) { return "" } }
  var registration = (registrations || []).filter(function(r) { return r.runner_id === connection.runner_id && r.name === connection.name })[0]
  // A remote runner's loopback URL addresses that host, not this browser.
  if (/^https?:\/\/(127\.[0-9.]+|localhost|\[::1\]):/.test(url) && (!registration || registration.transport !== "unix")) return ""
  return url
}

function importRestorationDetail(operation) {
  var r=operation && operation.kind==="restore-import" && operation.status==="succeeded" && operation.import_restoration
  if (!r || !validImportRestorationResult(r)) return ""
  return "\nRestored source: "+r.restore_to+"\nRetained partial copy: "+r.retain_at+"\nFailed registration removed; restoration finished with the ship stopped."
}
function validImportRestorationResult(r) {
  return validDigest(r.review_digest) && [r.source,r.restore_to,r.destination,r.retain_at].every(hostPath)
}
function activity(connections, runner, ship, filter, preferences) {
  var out = []
  connections.forEach(function(c) {
    if (runner && c.runner_id !== runner) return
    var snapshot = c.snapshot || c.last_snapshot
    if (!snapshot) return
    function subject(id) { return (snapshot.instances || []).filter(function(i){return i.id === id})[0] || {id:id} }
    ;(snapshot.operations || []).forEach(function(o) {
      if (ship && c.runner_id + "/" + o.instance_id !== ship) return
      if (filter === "incidents" || (filter === "attention" && ["failed", "interrupted"].indexOf(o.status) < 0)) return
      out.push({key: c.runner_id + "/" + o.id, runner: runnerTitle(c,preferences), instance: o.instance_id, subject:subject(o.instance_id),
        kind: o.kind, status: o.status, time: o.finished_at || o.created_at, message: o.message || "",
        tone: o.status === "succeeded" ? "good" : o.status === "skipped" ? "muted" : ["failed", "interrupted"].indexOf(o.status) >= 0 ? "bad" : "accent",
        operationID:o.id, detail:(o.actor ? "By "+o.actor+" · " : "")+"Started "+shortTime(o.created_at)
          +(o.finished_at ? "\nFinished "+shortTime(o.finished_at) : "")+importRestorationDetail(o),
        references:"Runner: "+c.runner_id+"\nOperation: "+o.id+(o.request_id ? "\nRequest: "+o.request_id : "")
          +"\nCreated: "+o.created_at+(o.finished_at ? "\nFinished: "+o.finished_at : "")})
    })
    ;(snapshot.incidents || []).forEach(function(i) {
      if (ship && c.runner_id + "/" + i.instance_id !== ship) return
      if (filter === "operations" || (filter === "attention" && !i.active)) return
      out.push({key: c.runner_id + "/" + i.id, runner: runnerTitle(c,preferences), instance: i.instance_id, subject:subject(i.instance_id),
        kind: i.code, status: i.active ? "incident" : "resolved", time: i.observed_at, message: i.message || "",
        tone: i.active ? "bad" : "muted", detail:"Observed "+shortTime(i.observed_at),
        references:"Runner: "+c.runner_id+"\nIncident: "+i.id+"\nObserved: "+i.observed_at})
    })
  })
  return out.sort(function(a, b) { return Date.parse(b.time) - Date.parse(a.time) || a.key.localeCompare(b.key) }).slice(0, 300)
}

function memorySample(instance, now) {
  var r = instance && instance.resources
  if (!r || r.source !== "docker-stats-v1.47" || r.status !== "fresh" || !fresh(r.observed_at, now, 30000) || !byteCount(r.memory_current_bytes)
      || !byteCount(r.memory_limit_bytes) || r.memory_limit_bytes <= 0 || !/^[0-9a-f]{64}$/.test(r.container_id || "")) return null
  return {time: Date.parse(r.observed_at), value: r.memory_current_bytes, limit: r.memory_limit_bytes, container: r.container_id}
}

function cpuSample(instance,now) {
  var r=instance && instance.resources
  if (!r || r.source !== "docker-stats-v1.47" || r.status !== "fresh" || !fresh(r.observed_at,now,30000)
      || typeof r.cpu_usage_percent !== "number" || !isFinite(r.cpu_usage_percent) || r.cpu_usage_percent<0
      || typeof r.cpu_limit_cores !== "number" || !isFinite(r.cpu_limit_cores) || r.cpu_limit_cores<=0
      || !/^[0-9a-f]{64}$/.test(r.container_id || "")) return null
  return {time:Date.parse(r.observed_at),value:r.cpu_usage_percent,limit:r.cpu_limit_cores*100,container:r.container_id}
}
function cpuView(connection,instance,now,observing) {
  var base=resourceView(connection,instance,now,observing)
  if (base.inactive) return {value:"N/A",note:base.note,sample:null,inactive:true}
  var sample=observing && available(connection,now) && instance && fresh(instance.observed_at,now,30000) ? cpuSample(instance,now) : null
  return {value:sample ? sample.value.toFixed(2)+"%" : "Unknown",sample:sample,inactive:false,
    note:sample ? "100% = one CPU · limit "+sample.limit+"%" : !hasFeature(connection,"container-cpu") ? "CPU metrics unavailable on this runner"
      : instance && instance.resources && instance.resources.status === "fresh" && fresh(instance.resources.observed_at,now,30000) && instance.resources.cpu_limit_cores ? "Waiting for two fresh CPU samples" : "No fresh CPU sample"}
}

function recordSamples(history, connection, now, metric) {
  // Keep the map identity when an observation contains no new samples. QML then
  // avoids notifying every chart binding for empty/stopped/unchanged fleets.
  var original = history || {}, next = original
  function write(key, points) {
    if (next === original) next = Object.assign({}, original)
    next[key] = points
  }
  instances(connection).forEach(function(i) {
    var key = connection.runner_id + "/" + i.id, points = next[key] || [], last = null
    for (var n = points.length-1; n >= 0; n--) { if (points[n] !== null) { last=points[n]; break } }
    var currentContainer=i.resources && i.resources.container_id
    if (last && currentContainer && currentContainer !== last.container) { points=[]; write(key,points); last=null }
    var sample = available(connection, now) && i.observed_state === "running" ? (metric === "cpu" ? cpuSample(i,now) : memorySample(i, now)) : null
    if (!sample) { if (points.length && points[points.length - 1] !== null) write(key,points.concat([null]).slice(-120)); return }
    if (last && last.container !== sample.container) points = []
    else if (last && sample.time <= last.time) return
    write(key,points.concat([sample]).slice(-120))
  })
  var keys=Object.keys(next), excess=Math.max(0,keys.length-256)
  if (excess && next === original) next=Object.assign({},original)
  keys.slice(0,excess).forEach(function(key) { delete next[key] })
  return next
}

function chartRange(samples,metric) {
  var points=samples.filter(function(p){return p !== null}), unit=metric === "cpu" ? 1 : 1048576
  var target=Math.max(1,points.reduce(function(n,p){return Math.max(n,p.value/unit)},0)*1.15)
  var power=Math.pow(10,Math.floor(Math.log10(target))), fraction=target/power
  var rounded=fraction<=1 ? 1 : fraction<=2 ? 2 : fraction<=2.5 ? 2.5 : fraction<=5 ? 5 : 10
  var end=points.length ? points[points.length-1].time : null
  return {maximum:rounded*power*unit,start:points.length ? Math.min(points[0].time,end-10000) : null,end:end}
}
function chartValue(value,metric) {
  if (metric === "cpu") return value.toFixed(value>0 && value<10 ? 1 : 0)+"%"
  var unit=value>=1073741824 ? 1073741824 : 1048576, number=value/unit
  return number.toFixed(number>0 && number<10 ? 1 : 0)+(unit===1048576 ? " MiB" : " GiB")
}
function chartTime(value) {
  if (value === null) return "—"
  var d=new Date(value)
  return [d.getHours(),d.getMinutes(),d.getSeconds()].map(function(n){return String(n).padStart(2,"0")}).join(":")
}

function epochDisplay(instance, now) {
  if (instance && instance.epochs) return {entries: instance.epochs.entries,
    label: fresh(instance.epochs.observed_at, now, 300000) ? "Last inspection" : "Inspection expired", time: instance.epochs.observed_at, measured: true}
  var p = instance && instance.pruning, roll=lastRoll(instance)
  function retained(names) { return (names || []).map(function(name,index){return {name:name,protected:index >= names.length-2}}) }
  if (roll && roll.finished_at && (!p || !p.finished_at || Date.parse(roll.finished_at)>Date.parse(p.finished_at)))
    return {entries:retained(roll.epochs_after),label:"Recorded at last roll",time:roll.finished_at,measured:false}
  if (p && p.finished_at && !p.uncertain) return {entries: retained(p.retained_epochs),
    label: "Retained at last prune", time: p.finished_at, measured: false}
  return {entries: [], label: "Not inspected", time: "", measured: false}
}

function lastRoll(instance) {
  return instance && (instance.last_roll || instance.maintenance && instance.maintenance.kind === "roll" && instance.maintenance.finished_at && instance.maintenance) || null
}
function epochDate(instance,name,now) {
  var evidence=instance && (instance.epoch_history || []).filter(function(e){return e.name === name})[0], roll=lastRoll(instance)
  var time=evidence ? evidence.rolled_at : roll && roll.created_epoch === name ? roll.finished_at : ""
  return time ? "Rolled "+humanTime(time,now) : "Creation time not recorded"
}
function epochBoundary(name) {
  return name === "0i0" ? "Initial event history" : "Event boundary "+String(name).slice(2).replace(/\B(?=(\d{3})+(?!\d))/g,",")
}
function epochLabel(index, count) {
  return "Epoch "+(index+1)+" of "+count
}
function epochHint(instance, name, now) {
  return name+"\n"+epochBoundary(name)+"\n"+epochDate(instance,name,now)
}
function resourceView(connection,instance,now,observing) {
  var current=observing && available(connection,now) && instance && fresh(instance.observed_at,now,30000)
  if (current && !instance.active_operation_id && !instance.recovery_required && instance.desired_state === "stopped" && ["stopped","uninitialized"].indexOf(instance.observed_state)>=0)
    return {value:"N/A",note:instance.observed_state === "uninitialized" ? "Ship has not booted" : "Container stopped",sample:null,inactive:true}
  var sample=current ? memorySample(instance,now) : null
  return {value:sample ? bytesText(sample.value) : "Unknown",note:sample ? "of "+bytesText(sample.limit) : "No fresh sample",sample:sample,inactive:false}
}
function inspectionKey(connection,instance) { return connection && instance ? JSON.stringify([connection.runner_id,connection.name,instance.id]) : "" }
function inspectionPending(target) { return !!target && ["submitting","queued","running","uncertain"].indexOf(target.status)>=0 }
function inspectionStatus(connections,target,now) {
  if (!target) return null
  var c=connections.filter(function(c){return c.name === target.connection && c.runner_id === target.runner})[0]
  if (!available(c,now)) return target
  var op=(c.snapshot.operations || []).filter(function(o){return o.instance_id === target.instance && o.kind === "inspect-epochs" && o.request_id === target.request && o.config_revision === target.revision && (!target.operation || o.id === target.operation)})[0]
  if (!op) return target
  var next=Object.assign({},target,{operation:op.id}), i=instances(c).filter(function(i){return i.id === target.instance})[0]
  if (op.status === "queued" || op.status === "running") {
    next.status=op.status; next.message="Inspecting the stopped pier's event history…"
  } else if (op.status === "succeeded") {
    if (i && i.config_revision === target.revision && canReviewEpochs(c,i,now) && Date.parse(i.epochs.observed_at)>=Date.parse(op.created_at)) {
      next.status="ready"; next.message="Inspection complete · "+i.epochs.entries.length+" retained epochs. No history was changed."
    } else { next.status="unavailable"; next.message="Inspection finished, but the ship state or inventory changed. Stop and inspect again for a fresh review." }
  } else { next.status="failed"; next.message=op.message || "Inspection did not complete. See ship activity for details." }
  return next
}

function shortTime(value) {
  var d = new Date(value)
  if (!isFinite(d.getTime())) return "Unknown time"
  function pad(n) { return (n < 10 ? "0" : "") + n }
  return d.getFullYear() + "-" + pad(d.getMonth()+1) + "-" + pad(d.getDate()) + "  " + pad(d.getHours()) + ":" + pad(d.getMinutes())
}

function humanTime(value, now) {
  var d=new Date(value), today=new Date(now), previous=new Date(now)
  if (!isFinite(d.getTime())) return "Not recorded"
  previous.setDate(previous.getDate()-1)
  var clock=(d.getHours()<10 ? "0" : "")+d.getHours()+":"+(d.getMinutes()<10 ? "0" : "")+d.getMinutes()
  if (d.toDateString() === today.toDateString()) return "Today at "+clock
  if (d.toDateString() === previous.toDateString()) return "Yesterday at "+clock
  return ["Jan","Feb","Mar","Apr","May","Jun","Jul","Aug","Sep","Oct","Nov","Dec"][d.getMonth()]+" "+d.getDate()
    +(d.getFullYear() !== today.getFullYear() ? ", "+d.getFullYear() : "")+" at "+clock
}

function operationTitle(kind) {
  return {"inspect-epochs":"Inspect epochs","prune-epochs":"Prune old epochs","roll":"Roll epoch","pack":"Pack","meld":"Meld",
    "start":"Start","stop":"Stop","startup-resume":"Resume after host startup","register-fake":"Register fake ship","register-comet":"Register comet",
    "configure-routine":"Update maintenance policy","routine-pack":"Scheduled pack","routine-meld":"Scheduled meld","login-code":"Get +code","restore-import":"Restore original source","recover-import":"Finish pier enrollment"}[kind] || String(kind || "Event").replace(/[-_]/g," ")
}

function runtimeActionKey(connection,instance) { return connection && instance ? JSON.stringify([connection.runner_id,connection.name,instance.id,instance.config_revision]) : "" }
function runtimeActionTarget(args) {
  var command=args.indexOf("operate"),runner=args.indexOf("--expected-runner-id"),connection=args.indexOf("--runner"),revision=args.indexOf("--revision")
  if(command<0 || runner<0 || connection<0 || revision<0)return null
  var target={runner_id:args[runner+1],name:args[connection+1]},ship={id:args[command+1],config_revision:Number(args[revision+1])}
  if(!validId(target.runner_id)||!validId(target.name)||!validId(ship.id)||!Number.isSafeInteger(ship.config_revision)||ship.config_revision<1)return null
  return {key:runtimeActionKey(target,ship),title:operationTitle(args[command+2])}
}

function lifecycleTarget(args) {
  function flag(name) { var n=args.indexOf(name);return n<0 ? "" : args[n+1] }
  var command=args.indexOf("operate"), project=args.indexOf("project-operate")
  var kind=command>=0 ? args[command+2] : project>=0 ? args[project+2].replace(/^member-/,"") : ""
  if(["start","stop","pack","meld","roll"].indexOf(kind)<0)return null
  var runner=flag("--expected-runner-id"),name=flag("--runner"),instance=command>=0 ? args[command+1] : flag("--member"),request=flag("--request-id")
  if(!validId(runner)||!validId(name)||!validId(instance)||!request)return null
  return {key:runner+"/"+instance,runner:runner,connection:name,instance:instance,kind:kind,request:request}
}

// Keep catalogue order. Display names may coincide, but identity always comes
// from the selected row (including on a runner with old reservations).
function projectChoices(projects) {
  var labels=projects.map(function(p){return p.label.toLowerCase()})
  return projects.map(function(p,i) {
    var label=p.label
    if (labels.indexOf(labels[i])!==labels.lastIndexOf(labels[i]))
      label+=" · "+(1+labels.slice(0,i).filter(function(s){return s===labels[i]}).length)
    return {label:label,hint:p.label+"\n"+p.id}
  })
}

function runtimeChoices(connection, selected) {
  var official="vere-4.6-5a7614f",profiles=connection && connection.runtime_profiles || []
  var values=[{id:selected===official ? official : "",label:"Official · Vere 4.6",hint:official}]
  profiles.forEach(function(p) {
    var hint=[p.vere_version,p.id,p.binary_sha256].filter(Boolean).join("\n")
    if(p.id===official){values[0].hint=hint;return}
    if(p.channel && connection.runtime_channels && connection.runtime_channels[p.channel]!==p.id && selected!==p.id)return
    if(typeof p.id!=="string" || !/^(vere-[a-zA-Z0-9.-]+|local-[a-f0-9]{56})$/.test(p.id))return
    var label=p.channel ? p.channel.charAt(0).toUpperCase()+p.channel.slice(1) : p.kind==="reviewed" ? "Reviewed" : "Local build"
    var version=String(p.vere_version || "").replace(/-[a-f0-9]{7,}$/i,"")
    var title=p.id==="vere-4.6-jsonfix-0774857c" ? "Reviewed · Vere 4.6 JSON fix" : label+(version ? " · Vere "+version : "")
    values.push({id:p.id,label:title,hint:hint})
  })
  // Older profiles-v1 runners did not include the catalogue in collection rows.
  if(!profiles.length && hasFeature(connection,"runtime-profiles-v1"))values.push({id:"vere-4.6-jsonfix-0774857c",label:"Reviewed · Vere 4.6 JSON fix",hint:"vere-4.6-jsonfix-0774857c"})
  if(selected && !values.some(function(p){return p.id===selected}))values.push({id:selected,label:"Selected build · unavailable in catalogue",hint:selected})
  // Two user builds can share a version. Dropdown positions distinguish them
  // within this catalogue. Selection and review still use the immutable ID.
  var labels=values.map(function(v){return v.label})
  values.forEach(function(v,i) {
    if (labels.indexOf(v.label)!==labels.lastIndexOf(v.label))
      v.label+=" · build "+(1+labels.slice(0,i).filter(function(s){return s===v.label}).length)
  })
  return values
}
function lifecycleKind(requests,connection,instance) {
  if(!connection||!instance)return ""
  var pending=requests[connection.runner_id+"/"+instance.id]
  if(pending && pending.connection===connection.name)return pending.kind
  var ops=connection.snapshot && connection.snapshot.operations || []
  var active=ops.filter(function(o){return o.id===instance.active_operation_id && o.instance_id===instance.id})[0]
  return active ? active.kind.replace(/^member-/,"") : ""
}
function reconcileLifecycle(requests,connections) {
  var next=Object.assign({},requests)
  Object.keys(next).forEach(function(key) {
    var p=next[key],c=connections.filter(function(c){return c.runner_id===p.runner && c.name===p.connection})[0]
    if(!c||!c.snapshot)return
    var ops=(c.snapshot.operations||[]).concat((c.snapshot.instances||[]).filter(function(i){return i.id===p.instance && i.runtime_status && i.runtime_status.last_operation}).map(function(i){return i.runtime_status.last_operation}))
    if(ops.some(function(o){return o.request_id===p.request && o.instance_id===p.instance && ["succeeded","failed","cancelled","interrupted"].indexOf(o.status)>=0}))delete next[key]
  })
  return next
}

function runtimeStage(stage) {
  return {"preparing-runtime":"Preparing runtime","preparing-pill":"Preparing boot pill","starting-runtime":"Starting runtime","waiting-for-identity":"Booting · checking identity","moving-pier":"Moving stopped pier","stopping":"Stopping runtime","stopped":"Stopped","ready":"Ready"}[stage] || ""
}
function runtimeLoom(instance) {
  var d=instance && instance.runtime_status || {}, config=instance && instance.config || {}
  var recorded=d.launch_loom!==undefined, n=Number(recorded ? d.launch_loom : config.loom)
  if (!Number.isInteger(n) || n<20 || n>40) return {label:"Loom unknown",hint:"Loom size has not been reported."}
  var hint=(recorded ? "Recorded launch" : "Configured for the next launch; actual launch size not reported")+": "+loomLabel(n)+" address space. This is not current RAM usage."
  if (recorded && config.loom!==undefined && Number(config.loom)!==n) hint+=" Requested for the next launch: "+loomLabel(config.loom)+"."
  return {label:Math.pow(2,n-(n<30 ? 20 : 30))+(n<30 ? "MB" : "GB")+" Loom",hint:hint}
}
function runtimeNotice(instance) {
  if (!instance) return ""
  var d=instance.runtime_status || {}, parts=[]
  if (instance.observation_error) parts.push("Observation failed: "+instance.observation_error+". Use Stop to reconcile this instance, then refresh before Start.")
  if (instance.active_operation_id) parts.push(runtimeStage(d.stage) || "Runner operation in progress")
  if (d.running===false && d.exit_code!==undefined && (d.exit_code!==0 || d.oom_killed===true || instance.observed_state==="failed"))
    parts.push("Urbit exited with code "+d.exit_code+(d.oom_killed===true ? " · out of memory" : "")+". See Urbit Logs and Technical details.")
  if (d.launch_error) parts.push(d.launch_error)
  if (instance.recovery_required) parts.push("Recovery needs review. Check Urbit Logs and Technical details before restarting.")
  return parts.join("\n")
}
function runtimeDetail(instance) {
  if (!instance) return "Select a ship."
  var d=instance.runtime_status || {}, op=d.last_operation, parts=[]
  if (instance.observation_error) parts.push("Current observation: "+instance.observation_error)
  if (d.launch_loom!==undefined) parts.push("Recorded launch: loom "+loomLabel(d.launch_loom)+" address space · native control "+(d.launch_native_control===true ? "enabled" : "disabled"))
  if (instance.config) parts.push("Requested: loom "+loomLabel(instance.config.loom)+" address space · native control "+(instance.config.native_control===true ? "enabled" : "disabled"))
  if (d.launch_memory_gib!==undefined && d.launch_cpu_cores!==undefined) parts.push("Recorded container limits: "+d.launch_memory_gib+" GiB RAM · "+d.launch_cpu_cores+" CPUs")
  if (instance.config) parts.push("Requested container limits: "+(instance.config.memory_gib || 4)+" GiB RAM · "+(instance.config.cpu_cores || 2)+" CPUs")
  if (d.native_control_socket) parts.push("Host-local socket path: "+d.native_control_socket+" (path only; reachability not verified)")
  if (instance.active_operation_id) parts.push(runtimeStage(d.stage) || "Runner operation in progress")
  var exited=d.running===false && d.exit_code!==undefined
  if (exited) parts.push("Current runtime: container exited with code "+d.exit_code+" · OOM killed: "+(d.oom_killed===true ? "yes" : d.oom_killed===false ? "no" : "unknown"))
  if (op) {
    parts.push("Last operation: "+operationTitle(op.kind)+" · "+op.status)
    if (op.message) parts.push(op.message)
  }
  var laterExit=exited && d.exit_code!==0 && op && op.status==="succeeded" && ["start","startup-resume"].indexOf(op.kind)>=0
  if (laterExit) parts.push("That start completed earlier; the container exited afterward.")
  if (d.launch_error) parts.push(d.launch_error)
  if (d.snapshot_minutes) parts.push("Container snapshot interval: "+d.snapshot_minutes+" minutes."+(d.default_snapshot_minutes && d.snapshot_minutes!==d.default_snapshot_minutes ? " New starts use "+d.default_snapshot_minutes+" minutes." : ""))
  else if (d.default_snapshot_minutes) parts.push("New runtime snapshot interval: "+d.default_snapshot_minutes+" minutes.")
  if (instance.recovery_required) parts.push(laterExit && d.initialized && instance.observed_state==="failed"
    ? "Recovery needs review. After reviewing the logs, use Stop to reconcile the exited container without deleting its pier, then Start when recovery clears."
    : "Recovery needs review. Check the operation and runtime logs. Stop reconciles retained containers; interrupted provisioning or maintenance may need further review.")
  if (maintenanceRecoveryGuidance(instance)) parts.push(maintenanceRecoveryGuidance(instance))
  if (instance.config && loomMemoryWarning(instance.config.loom,instance.config.memory_gib)) parts.push(loomMemoryWarning(instance.config.loom,instance.config.memory_gib))
  return parts.join("\n") || "No lifecycle operation recorded yet."
}
function runtimeNarration(lines) {
  var out=[], previous=""
  ;(lines || []).forEach(function(raw) {
    var line=raw.replace(/^\d{4}-\d\d-\d\dT\S+\s+/,"")
    if (!/^[a-z0-9%]/.test(line)) return
    var match=line.match(/^([a-z-]{2,12}):/),prefix=match ? match[1] : ""
    if (prefix && previous===prefix && out.length) out[out.length-1]=line
    else out.push(line)
    previous=prefix
  })
  return out.slice(-4).join("\n")
}
function priorityRuntimeLogs(lines) {
  // This is only a text filter over the already-redacted tail, not a health or
  // severity report. Keep original timestamps/order and a line of context.
  lines=lines || []
  var selected={}
  lines.forEach(function(line,index) {
    if (!/\b(?:errors?|err|warnings?|warn|fail(?:ed|ure|ures)?|fatal|panic|crash(?:ed)?|exception|timeout|timed out|out of memory|oom|segfault)\b/i.test(line)) return
    for (var n=Math.max(0,index-1);n<=Math.min(lines.length-1,index+1);n++) selected[n]=true
  })
  return lines.filter(function(_,index){return selected[index]===true})
}
// Early display only: the runner still verifies its authoritative identity via
// the pinned runtime's identity endpoint before declaring boot healthy.
function reportedCometName(lines) {
  var name=""
  ;(lines || []).forEach(function(line) {
    var match=line.match(/\bfound comet:?\s+(~[a-z]{6}(?:-[a-z]{6}){3}--[a-z]{6}(?:-[a-z]{6}){3})(?=$|[^a-z-])/)
    if(match)name=match[1]
  })
  return name
}
function validateRuntimeLogs(v,runner,instance,revision) {
  if (!v || v.runner_id!==runner || v.instance_id!==instance || v.config_revision!==revision || !Array.isArray(v.lines) || v.lines.length>200 || !isFinite(Date.parse(v.observed_at)) || ["docker","retained","none"].indexOf(v.source)<0 || typeof v.truncated!=="boolean") throw new Error("Log response does not match the selected ship.")
  var size=0
  if (!v.lines.every(function(line){if(typeof line!=="string")return false;size+=line.length+1;return line.length<=4096}) || size>65536) throw new Error("Log response exceeds the display limit.")
  return v
}
function validateRuntimeLogUpdate(v,runner,instance,revision) {
  if (!v || v.runner_id!==runner || v.instance_id!==instance || v.config_revision!==revision || !!v.logs===!!v.error) throw new Error("Log update does not match the selected ship.")
  if (v.error) {
    if (!validId(v.error.code) || typeof v.error.message!=="string" || v.error.message.length>512 || v.retry_after_ms!==undefined && (!Number.isInteger(v.retry_after_ms) || v.retry_after_ms<1 || v.retry_after_ms>30000)) throw new Error("Invalid log watch error.")
  } else {
    if (v.retry_after_ms!==undefined) throw new Error("Invalid log watch retry.")
    validateRuntimeLogs(v.logs,runner,instance,revision)
  }
  return v
}

function available(connection, now) {
  return !!connection && connection.status === "available" && !!connection.snapshot
    && now - Date.parse(connection.checked_at) >= -5000 && now - Date.parse(connection.checked_at) < 15000
}

function writable(connection, now) {
  var report=liveHostCompatibility(connection,now)
  return available(connection, now) && connection.access_role !== "observer" && (!report || report.can_mutate)
}

function canOperate(connection, instance, kind, now) {
  if (!available(connection, now) || connection.access_role === "observer" || !instance || instance.active_operation_id || instance.delete_pending || handoffFenced(instance)) return false
  if(instance.project_id) return hasFeature(connection,"project-add-member-v1") && fresh(instance.observed_at,now,30000) && !!instance.resources && /^[0-9a-f]{64}$/.test(instance.resources.container_id || "") && (kind==="stop" && instance.observed_state==="running" || kind==="start" && instance.observed_state==="stopped" && writable(connection,now))
  // Unsupported/uncertain engine versions may still permit identity-verified
  // Stop. Never route Stop through the new-runtime-work gate.
  var report=liveHostCompatibility(connection,now)
  if (kind === "stop") return (!report || report.can_stop) && (instance.observed_state === "running" || instance.recovery_required === true)
  if (!writable(connection,now)) return false
  if (instance.recovery_required) return false
  if (kind === "start") return ["stopped", "uninitialized"].indexOf(instance.observed_state) >= 0
  if (instance.identity_pending && kind!=="inspect-epochs") return false
  if (instance.mode === "comet") {
    var cometCapability = {pack:"comet-compaction",meld:"comet-compaction",roll:"comet-epochs","inspect-epochs":"comet-epochs"}[kind]
    if (!cometCapability || !hasFeature(connection,cometCapability)) return false
  }
  var capability = {pack: "offline-pack", meld: "offline-meld", roll: "offline-roll", "inspect-epochs": "epoch-inventory"}[kind]
  return !!capability && connection.access_role === "operator" && hasFeature(connection, capability)
    && stopped(instance, now) && (kind !== "roll" || !instance.roll_requires_run)
}

function handoffFenced(instance) {return !!instance && !!instance.handoff && (instance.handoff.direction!=="in" || instance.handoff.state!=="complete")}
function canMoveHost(connection,instance,now) {
  return available(connection,now) && connection.access_role==="operator" && hasFeature(connection,"host-handoff")
    && !!instance && !instance.active_operation_id && instance.desired_state==="stopped"
    && (!!instance.handoff && instance.handoff.direction==="out" || !handoffFenced(instance) && !instance.recovery_required && stopped(instance,now) && !!instance.runtime_status && instance.runtime_status.initialized===true)
}
function hostMoveProblem(connections,target,destination,name,httpPort,amesPort,now) {
  if (!target || !destination) return "Choose a destination runner."
  var source=connections.filter(function(c){return c.name===target.connection&&c.runner_id===target.runner})[0]
  var ship=instances(source).filter(function(i){return i.id===target.instance&&i.config_revision===target.revision})[0]
  var dest=connections.filter(function(c){return c.name===destination.connection&&c.runner_id===destination.runner})[0]
  if (!canMoveHost(source,ship,now)) return "Source changed or is unavailable. Stop it cleanly and review a fresh selection."
  if (!dest || !available(dest,now) || dest.access_role!=="operator" || !hasFeature(dest,"host-handoff") || source.runner_id===dest.runner_id) return "Choose another available operator runner with host-move support."
  if (ship.config && (ship.config.loom!==31 || ship.config.native_control===true) && (!hasFeature(source,"runtime-settings-handoff") || !hasFeature(dest,"runtime-settings-handoff"))) return "Update both runners for runtime-settings-handoff to preserve this ship's loom and native control."
  if (!validId(name) || !validPierPath("fakeships/"+name+"/pier") || !optionalPort(httpPort) || !optionalPort(amesPort)) return "Choose an alphanumeric-leading destination name and optional ports from 1024 to 65535."
  var h=ship.handoff
  if (h&&h.direction==="out" && (h.destination_runner!==dest.runner_id || h.destination_instance!==name)) return "Continue this ship's already selected move. Its destination is fixed."
  var existing=instances(dest).filter(function(i){return i.id===name || ship.mode!=="fake"&&i.ship===ship.ship})[0]
  if (existing && (!h || !existing.handoff || existing.handoff.id!==h.id)) return "The destination already has this instance or ship identity."
  return ""
}
function hostMoveArgs(target,destination,name,httpPort,amesPort,request) {
  var args=["--runner",target.connection,"--expected-runner-id",target.runner,"move-host",target.instance,"--revision",String(target.revision),"--to-runner",destination.connection,"--to-runner-id",destination.runner,"--to-instance",name,"--request-id",request]
  if (String(httpPort).trim()) args=args.concat(["--http-port",String(httpPort)])
  if (String(amesPort).trim()) args=args.concat(["--ames-port",String(amesPort)])
  return args
}

function routineTarget(connection,instance) {
  if (!connection || !instance) return null
  return {connection:connection.name,runner:connection.runner_id,instance:instance.id,
    instanceRevision:instance.config_revision,revision:instance.schedule ? instance.schedule.revision : 0}
}
function routineTiming(policy) {
  if (!policy || !policy.config) return "No policy saved"
  var c=policy.config, names=["Sun","Mon","Tue","Wed","Thu","Fri","Sat"]
  return c.weekdays.map(function(d){return names[d]}).join(", ")+" at "+String(c.hour_utc).padStart(2,"0")+":"+String(c.minute_utc).padStart(2,"0")+" UTC"
}
function routineBehavior(policy) {
  var c=policy.config
  return (c.stop_running ? "May stop a running ship" : "Runs only when already stopped")
    +" · "+(c.resume ? "resumes it after success" : "leaves it stopped")+" · "+c.window_minutes+" minute dispatch window"
}
function sameRoutineConfig(a,b) {
  return !!a && !!b && ["enabled","action","hour_utc","minute_utc","window_minutes","stop_running","resume"].every(function(k){return a[k] === b[k]})
    && Array.isArray(a.weekdays) && Array.isArray(b.weekdays) && a.weekdays.slice().sort().join(",") === b.weekdays.slice().sort().join(",")
}
function currentRoutineTarget(connections,target,now) {
  return !!target && connections.some(function(c) { return c.name === target.connection && c.runner_id === target.runner
    && available(c,now) && c.access_role === "operator" && hasFeature(c,"maintenance-schedules")
    && c.snapshot.instances.some(function(i) { return i.id === target.instance && (i.mode !== "comet" || hasFeature(c,"comet-compaction")) && !i.active_operation_id
      && i.config_revision === target.instanceRevision && (i.schedule ? i.schedule.revision : 0) === target.revision }) })
}
function routineArgs(target,c) {
  if (!target || ["pack","meld"].indexOf(c.action)<0 || !Array.isArray(c.weekdays) || c.weekdays.length<1 || c.weekdays.length>7
      || c.weekdays.some(function(d,index) { return !Number.isInteger(d) || d<0 || d>6 || c.weekdays.indexOf(d)!==index })
      || !Number.isInteger(c.hour_utc) || c.hour_utc<0 || c.hour_utc>23 || !Number.isInteger(c.minute_utc) || c.minute_utc<0 || c.minute_utc>59
      || !Number.isInteger(c.window_minutes) || c.window_minutes<5 || c.window_minutes>180
      || typeof c.enabled !== "boolean" || typeof c.stop_running !== "boolean" || typeof c.resume !== "boolean" || c.resume && !c.stop_running)
    throw new Error("Choose pack/meld, UTC weekdays/time, a 5–180 minute window and explicit downtime/resume settings.")
  return ["--runner",target.connection,"--expected-runner-id",target.runner,"routine-set",target.instance,
    "--revision",String(target.revision),"--instance-revision",String(target.instanceRevision),"--enabled="+c.enabled,
    "--action",c.action,"--days",c.weekdays.join(","),"--hour-utc",String(c.hour_utc),"--minute-utc",String(c.minute_utc),
    "--window-minutes",String(c.window_minutes),"--stop-running="+c.stop_running,"--resume="+c.resume]
}

function hasFeature(connection, feature) {
  return !!connection && Array.isArray(connection.features) && connection.features.indexOf(feature) >= 0
}

function maintenanceTarget(connection, instance, kind, now) {
  if (["pack", "meld", "roll"].indexOf(kind) < 0 || !canOperate(connection, instance, kind, now))
    throw new Error("Select an available, clean stopped pier for maintenance.")
  return {connection: connection.name, runner: connection.runner_id, instance: instance.id,
    revision: instance.config_revision, kind: kind}
}

function currentMaintenanceTarget(connections, target, now) {
  if (!target || ["pack", "meld", "roll"].indexOf(target.kind) < 0) return false
  return connections.some(function(c) {
    return c.name === target.connection && c.runner_id === target.runner && available(c, now)
      && c.snapshot.instances.some(function(i) {
        return i.id === target.instance && i.config_revision === target.revision && canOperate(c, i, target.kind, now)
      })
  })
}

function maintenanceArgs(target, id) {
  return ["--runner", target.connection, "--expected-runner-id", target.runner,
    "operate", target.instance, target.kind, "--revision", String(target.revision), "--request-id", id]
}

function fresh(time, now, age) {
  var observed = Date.parse(time)
  return typeof time === "string" && isFinite(observed) && now - observed >= -5000 && now - observed <= age
}

function stopped(instance, now) {
  return !!instance && instance.observed_state === "stopped" && instance.desired_state === "stopped"
    && !instance.active_operation_id && !instance.recovery_required && fresh(instance.observed_at, now, 30000)
}

// Preserve full uint64 event names without relying on QML BigInt support.
function validEpoch(name) {
  if (typeof name !== "string" || !/^0i(0|[1-9][0-9]{0,19})$/.test(name)) return false
  var digits = name.slice(2)
  return digits.length < 20 || digits <= "18446744073709551615"
}

function epochLess(a, b) {
  var x = a.slice(2), y = b.slice(2)
  return x.length !== y.length ? x.length < y.length : x < y
}

function validDigest(value) { return typeof value === "string" && /^[0-9a-f]{64}$/.test(value) }
function byteCount(value) { return Number.isSafeInteger(value) && value >= 0 }

function validInventory(inv, now) {
  if (!inv || inv.source !== "vere-4.6-epoch-v2" || !/^[0-9a-f]{32}$/.test(inv.pier_id || "")
      || !validDigest(inv.digest) || !fresh(inv.observed_at, now, 300000)
      || !Array.isArray(inv.entries) || inv.entries.length < 1 || inv.entries.length > 128) return false
  return inv.entries.every(function(e, i) {
    return e && validEpoch(e.name) && (i === 0 || epochLess(inv.entries[i - 1].name, e.name))
      && byteCount(e.logical_bytes) && byteCount(e.allocated_bytes)
      && Number.isInteger(e.file_count) && e.file_count >= 1 && e.file_count <= 32
      && (e.snapshot_bytes === undefined || byteCount(e.snapshot_bytes))
      && typeof e.shared_files === "boolean" && e.protected === (i >= inv.entries.length - 2)
  })
}

function canReviewEpochs(connection, instance, now) {
  return available(connection, now) && !!instance && (instance.mode !== "comet" || hasFeature(connection,"comet-epochs")) && hasFeature(connection, "epoch-inventory")
    && stopped(instance, now) && validInventory(instance.epochs, now)
}

function epochTarget(connection, instance, now) {
  if (!canReviewEpochs(connection, instance, now)) throw new Error("Inspect a fresh, clean stopped pier before reviewing retention.")
  return {connection: connection.name, runner: connection.runner_id, instance: instance.id,
    revision: instance.config_revision, role: connection.access_role, mode: instance.mode || "fake",
    inventory: JSON.parse(JSON.stringify(instance.epochs)), cutoff: ""}
}

function selectedEpochTarget(target, cutoff) {
  if (!target || !validEpoch(cutoff)) throw new Error("Select a listed, unprotected epoch.")
  var found = target.inventory.entries.filter(function(e) { return e.name === cutoff && !e.protected })
  if (found.length !== 1) throw new Error("The selected cutoff includes a protected or absent epoch.")
  var copy = JSON.parse(JSON.stringify(target)); copy.cutoff = cutoff
  return copy
}

function currentEpochTarget(connections, target, now) {
  if (!target) return false
  return connections.some(function(c) {
    return c.name === target.connection && c.runner_id === target.runner && c.access_role === target.role
      && available(c, now) && c.snapshot.instances.some(function(i) {
        return i.id === target.instance && i.config_revision === target.revision && (i.mode || "fake") === target.mode
          && canReviewEpochs(c, i, now) && i.epochs.pier_id === target.inventory.pier_id
          && i.epochs.digest === target.inventory.digest && i.epochs.observed_at === target.inventory.observed_at
          && i.epochs.entries.length === target.inventory.entries.length
          && i.epochs.entries.every(function(e, index) { return sameEpochEntry(e, target.inventory.entries[index]) })
      })
  })
}

function epochPreviewArgs(target) {
  return ["--runner", target.connection, "--expected-runner-id", target.runner,
    "epoch-preview", target.instance, "--revision", String(target.revision),
    "--expected-digest", target.inventory.digest, "--cutoff", target.cutoff]
}

function sameEpochEntry(a, b) {
  return a && b && a.name === b.name && a.digest === b.digest && a.logical_bytes === b.logical_bytes
    && a.allocated_bytes === b.allocated_bytes && a.file_count === b.file_count
    && (a.snapshot_bytes || 0) === (b.snapshot_bytes || 0) && a.protected === b.protected && a.shared_files === b.shared_files
}

function validateEpochPreview(result, target) {
  if (!target || !result || result.runner_id !== target.runner || result.instance_id !== target.instance
      || result.config_revision !== target.revision || result.inventory_digest !== target.inventory.digest
      || result.observed_at !== target.inventory.observed_at || result.cutoff !== target.cutoff
      || typeof result.deletion_supported !== "boolean" || result.requires_stopped_revalidation !== true
      || !Array.isArray(result.selected) || !Array.isArray(result.retained)) throw new Error("Pruning preview identity or selection changed.")
  var entries = target.inventory.entries, index = entries.findIndex(function(e) { return e.name === target.cutoff })
  if (index < 0 || index >= entries.length - 2 || result.selected.length !== index + 1
      || result.retained.length !== entries.length - index - 1) throw new Error("Pruning preview violates the protected prefix policy.")
  var logical = 0, allocated = 0, shared = false
  for (var i = 0; i < entries.length; i++) {
    var actual = i <= index ? result.selected[i] : result.retained[i - index - 1]
    if (!sameEpochEntry(entries[i], actual)) throw new Error("Pruning preview differs from the selected inventory.")
    if (i <= index) { logical += entries[i].logical_bytes; allocated += entries[i].allocated_bytes; shared = shared || entries[i].shared_files }
  }
  if (!byteCount(logical) || !byteCount(allocated) || result.selected_logical_bytes !== logical
      || result.selected_allocated_bytes !== allocated || result.shared_files !== shared)
    throw new Error("Pruning preview size evidence is inconsistent.")
  return result
}

function canPrunePreview(connections, target, preview, now) {
  if (!target || target.role !== "operator" || !currentEpochTarget(connections, target, now)
      || !preview || preview.deletion_supported !== true) return false
  try { validateEpochPreview(preview, target) } catch (_) { return false }
  if (!target.inventory.entries.every(function(e) {
    return validDigest(e.digest) && !e.shared_files && e.file_count === (e.name === "0i0" ? 4 : 5)
      && (e.name === "0i0" ? !e.snapshot_bytes : e.snapshot_bytes > 0)
  })) return false
  return connections.some(function(c) {
    return c.name === target.connection && c.runner_id === target.runner
      && (target.mode === "comet" ? hasFeature(c,"comet-prune-prefix")
        : hasFeature(c, "epoch-prune-prefix") || (hasFeature(c, "epoch-prune-genesis")
          && target.cutoff === "0i0" && preview.selected.length === 1 && preview.retained.length === 3))
  })
}

function epochPruneArgs(target, id) {
  return ["--runner", target.connection, "--expected-runner-id", target.runner,
    "epoch-prune", target.instance, "--revision", String(target.revision), "--cutoff", target.cutoff,
    "--expected-digest", target.inventory.digest, "--request-id", id, "--confirm-history-loss"]
}

function bytesText(value) {
  if (!byteCount(value)) return "unknown"
  if (value >= 1073741824) return Number((value/1073741824).toFixed(2))+" GiB"
  if (value > 0 && value < 1024) return value+" B"
  if (value > 0 && value < 1048576) return Number((value/1024).toFixed(2))+" KiB"
  return (value / 1048576).toFixed(2) + " MiB"
}

function resourceText(instance, now) {
  var r = instance.resources
  if (!r) return "Container resources: not sampled"
  if (r.source !== "docker-stats-v1.47" || !/^[0-9a-f]{64}$/.test(r.container_id || "")
      || ["fresh", "stale"].indexOf(r.status) < 0 || !byteCount(r.memory_current_bytes)
      || !byteCount(r.memory_limit_bytes) || !byteCount(r.pids_current) || !isFinite(Date.parse(r.observed_at)))
    return "Container resources: unavailable"
  var status = r.status === "fresh" && fresh(r.observed_at, now, 30000) ? "fresh" : "stale"
  return "Container RAM (cache included): " + bytesText(r.memory_current_bytes) + " / " + bytesText(r.memory_limit_bytes)
    + " · tasks: " + r.pids_current + " · " + status + "\nSample: " + humanTime(r.observed_at,now) + " · " + r.source
    + (typeof r.cpu_usage_percent === "number" && isFinite(r.cpu_usage_percent) ? "\nContainer CPU: "+r.cpu_usage_percent.toFixed(2)+"% (100% = one CPU)" : "")
}

function maintenanceWaitText(wait, now) {
  if (!wait) return ""
  var states = {"initial-window":"initial wait", "extended-active":"extended wait: recent CPU or disk activity",
    "extended-observing":"extended wait: collecting activity observations", "extended-unknown":"extended wait: activity unknown",
    "completed":"utility exited cleanly", "inactive":"wait ended: inactivity", "deadline":"wait ended: maximum reached",
    "canceled":"wait interrupted", "observation-failed":"wait ended: observation failed", "failed":"utility failed"}
  if (wait.version !== 1 || !states[wait.status] || !isFinite(Date.parse(wait.observed_at))
      || [wait.elapsed_seconds,wait.initial_seconds,wait.idle_seconds,wait.hard_seconds].some(function(v){return typeof v!=="number" || !isFinite(v) || v<0}))
    return "Maintenance wait: observation unavailable"
  var stale = !fresh(wait.observed_at,now || Date.now(),90000)
  return "Last utility observation: " + states[wait.status] + (stale ? " · stale" : "")
    + "\nElapsed at observation: " + (wait.elapsed_seconds/60).toFixed(1) + " min · maximum wait: " + Math.round(wait.hard_seconds/60) + " min"
    + "\nInitial window: " + Math.round(wait.initial_seconds/60) + " min · inactivity window: " + Math.round(wait.idle_seconds/60) + " min"
    + "\nObserved: " + wait.observed_at
    + (wait.last_activity_at && isFinite(Date.parse(wait.last_activity_at)) ? " · last CPU/disk activity: " + wait.last_activity_at : "")
    + "\nActivity is not a completion estimate. Ending the wait does not stop or rerun the utility."
}

function maintenanceText(report, now) {
  if (!report) return ""
  return "Last " + report.kind + ": " + (report.finished_at || "unfinished")
    + "\nPier logical size: " + bytesText(report.before_pier_bytes) + " → " + (report.finished_at ? bytesText(report.after_pier_bytes) : "pending")
    + (report.created_epoch ? " · created " + report.created_epoch : "")
    + (report.wait ? "\n" + maintenanceWaitText(report.wait,now) : "")
}

function pruningText(report) {
  if (!report) return ""
  return "Last prune through " + report.cutoff + ": " + (report.uncertain || !report.finished_at ? "uncertain / incomplete" : "completed " + report.finished_at)
    + "\nRemoved files: " + report.removed_files + "/" + report.expected_files
    + " · removed epochs: " + (report.removed_epochs || []).join(", ")
    + "\nRetained at completion: " + (report.retained_epochs || []).join(", ")
}

function selection(connection) {
  return ["--runner", connection.name, "--expected-runner-id", connection.runner_id]
}

function requestId() {
  return "ui-" + Date.now() + "-" + Math.random().toString(16).slice(2)
}

function operate(connection, instance, kind, id) {
  return selection(connection).concat(["operate", instance.id, kind,
    "--revision", String(instance.config_revision), "--request-id", id])
}

function edit(connection, instance) {
  if (!connection || !instance) return null
  return { connection: connection.name, runner: connection.runner_id, instance: instance.id,
    revision: instance.config_revision, port: instance.config.http_port,
    ames: instance.config.ames_port, loom: instance.config.loom, runtimeProfile:instance.config.runtime_profile || "", nativeControl: instance.config.native_control === true,
    memoryGiB: instance.config.memory_gib || 4, cpuCores: instance.config.cpu_cores || 2,
    containerResources: hasFeature(connection,"container-resources-v1"),
    maxMemoryGiB: maxContainerMemory(connection),
    resourcesEditable: instance.desired_state==="stopped" && ["stopped","uninitialized"].indexOf(instance.observed_state)>=0 && !instance.recovery_required && !instance.active_operation_id,
    mode: instance.mode, runtimeSettings: hasFeature(connection,"runtime-settings"), nativeAllShips: hasFeature(connection,"native-control-all-ships") }
}

function configure(target, port, loom, memory, cpus) {
  if (!Number.isInteger(Number(port)) || Number(port) < 1024 || Number(port) > 65535)
    throw new Error("HTTP port must be 1024–65535")
  loom = loom === undefined ? target.loom : Number(loom)
  var features = target.runtimeSettings ? ["runtime-settings"] : []
  // Pre-settings runners accept the historical 31..33 range for port edits.
  var legacy = !target.runtimeSettings && Number.isInteger(loom) && loom>=31 && loom<=33
  var preserveLocal=target.runtimeSettings && /^local-[a-f0-9]{56}$/.test(target.runtimeProfile || "") && loom===target.loom && Number.isInteger(loom) && loom>34 && loom<=40
  if (!legacy && !preserveLocal) runtimeSettingsArgs({features:features},loom)
  var resources=[]
  if (memory !== undefined || cpus !== undefined) {
    memory=memory===undefined ? target.memoryGiB : Number(memory)
    cpus=cpus===undefined ? target.cpuCores : Number(cpus)
    if (!Number.isInteger(memory) || memory<1 || memory>(target.maxMemoryGiB || 16) || !Number.isInteger(cpus) || cpus<1 || cpus>16) throw new Error("RAM must be whole GiB in 1–"+(target.maxMemoryGiB || 16)+" GiB; CPU must be 1–16 cores")
    if (memory!==target.memoryGiB || cpus!==target.cpuCores) {
      if (!target.containerResources) throw new Error("Update this runner for container-resources-v1")
      if (!target.resourcesEditable) throw new Error("Stop the ship before changing RAM or CPU limits")
      resources=["--memory-gib",String(memory),"--cpus",String(cpus)]
    }
  }
  // Native control is CLI-only. Omitting it preserves any existing CLI choice.
  return ["--runner", target.connection, "--expected-runner-id", target.runner,
    "configure", target.instance, "--revision", String(target.revision),
    "--http-port", String(port), "--ames-port", String(target.ames), "--loom", String(loom)].concat(resources)
}

function loomLabel(exponent) {
  var n=Number(exponent)
  if (!Number.isInteger(n) || n<20 || n>40) return "Unsupported loom"
  return n+" · "+Math.pow(2,n-(n<30 ? 20 : 30))+(n<30 ? " MiB" : " GiB")
}
function maxContainerMemory(connection) { return hasFeature(connection,"container-resources-v2") ? 64 : 16 }
function loomMemoryWarning(loom,memory) {
  memory=Number(memory || 4); loom=Number(loom)
  return loom>=30 && Math.pow(2,loom-30)>memory ? "Loom reserves "+Math.pow(2,loom-30)+" GiB of address space; container RAM stays capped at "+memory+" GiB with no swap. A large checkpoint may need more RAM, especially for pack/meld. Increasing loom does not raise RAM." : ""
}
function maintenanceRecoveryGuidance(instance) {
  var m=instance && instance.maintenance
  if (!instance || !instance.recovery_required || !m || m.finished_at || ["pack","meld"].indexOf(m.kind)<0) return ""
  return "Failed "+m.kind+" needs explicit review. Stop removes its container but does not certify the pier. On the runner, the owner can use urbit-runner recover-maintenance --review after stopping management. Review and acknowledge the unverified pier, then configure RAM and Start. Keep the failed operation ID from Activity; see maintenance-recovery.md. Update older runners to obtain this helper."
}
function creationResourceArgs(connection,memory,cpus) {
  memory=memory===undefined ? 4 : Number(memory)
  cpus=cpus===undefined ? 2 : Number(cpus)
  if (!Number.isInteger(memory) || memory<1 || memory>maxContainerMemory(connection) || !Number.isInteger(cpus) || cpus<1 || cpus>16)
    throw new Error("RAM must be whole GiB in 1–"+maxContainerMemory(connection)+" GiB; CPU must be 1–16 cores")
  if (!hasFeature(connection,"container-resources-v1")) {
    if (memory!==4 || cpus!==2) throw new Error("Update this runner to configure RAM and CPU limits")
    return []
  }
  return ["--memory-gib",String(memory),"--cpus",String(cpus)]
}
function runtimeSettingsArgs(connection,loom) {
  loom=Number(loom)
  if (!Number.isInteger(loom) || loom<30 || loom>34) throw new Error("Loom must be a byte exponent in 30..34 (1–16 GiB)")
  if (!hasFeature(connection,"runtime-settings")) {
    if (loom!==31) throw new Error("Update this runner for runtime-settings")
    return []
  }
  return ["--loom",String(loom)]
}

function localPath(url) {
  var value = String(url)
  return value.indexOf("file://") === 0 ? decodeURIComponent(value.slice(7)) : ""
}

function errorMessage(text) {
  try { var v = JSON.parse(text); if (v.error && typeof v.error.message === "string") return v.error.message }
  catch (_) {}
  return "Collector request failed; inspect a fresh snapshot before retrying."
}

function notices(previous, next) {
  if (!previous || previous.runner_id !== next.runner_id) return []
  var out = []
  if (previous.status === "available" && next.status !== "available")
    out.push({title: "Runner unavailable", body: next.name + ": connection unavailable; ship state is unknown."})
  if (previous.status !== "available" && next.status === "available")
    out.push({title: "Runner reachable", body: next.name + ": connection restored."})
  if (!previous.snapshot || !next.snapshot) return out
  var known = previous.snapshot.operations.map(function(op) { return op.id + ":" + op.status })
  next.snapshot.operations.forEach(function(op) {
    if (["failed", "interrupted"].indexOf(op.status) >= 0 && known.indexOf(op.id + ":" + op.status) < 0)
      out.push({title: "Runner operation " + op.status, body: next.name + "/" + op.instance_id + ": " + op.kind + ". Inspect the operation history."})
  })
  var incidents = previous.snapshot.incidents.filter(function(i) { return i.active }).map(function(i) { return i.id })
  next.snapshot.incidents.forEach(function(i) {
    if (i.active && incidents.indexOf(i.id) < 0)
      out.push({title: "Runner incident", body: next.name + ": " + i.code + ". Inspect the panel."})
  })
  return out.slice(0, 8)
}

// Fleet entries are derived from the current runner observation, never from a
// guessed remote loopback URL. Authentication revalidates these pins in Go.
function applicationShips(service, saved) {
  var result=[], seen={}
  if (!service) return saved || []
  fleet(service.connections || []).forEach(function(row) {
    var c=row.connection, i=row.instance
    var url=shipURL(c,i,service.registrations||[],service.runnerPreferences||{})
    var automatic=c.access_role==="operator" && hasFeature(c,"ship-routes-v1") && hasFeature(c,"ship-route-code-v1")
    if ((!url && !automatic) || !i.ship || i.identity_pending || i.observed_state!=="running" || !i.resources || !i.resources.container_id || i.recovery_required || i.active_operation_id) return
    if (service.observing===false || !available(c,service.now||Date.now())) return
    var old=(saved||[]).filter(function(s){return s.origin===url&&s.ship===i.ship})[0]
    result.push(Object.assign({},old||{name:i.id,origin:url,ship:i.ship,status:"managed"},{label:i.label||i.id,
      managed:{runner:c.name,runner_id:c.runner_id,mode:c.mode,instance:i.id,revision:i.config_revision,container_id:i.resources.container_id,fleet:automatic}}))
    seen[url+"|"+i.ship]=true
  })
  ;(saved||[]).forEach(function(s){if(!seen[s.origin+"|"+s.ship])result.push(s)})
  return result
}

function applicationShipKey(ship) {
  if(!ship)return ""
  var m=ship.managed
  return m ? JSON.stringify([m.runner,m.runner_id,m.mode,m.instance,m.revision,m.container_id,ship.ship,!!m.fleet]) : ship.origin+"|"+ship.ship
}
