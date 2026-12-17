// Presentation only. Keep the original value for selections, confirmations,
// requests and evidence. Never pass a secret here, even for a tooltip.
function string(value) { return value == null ? "" : String(value) }

// Keep the leading and trailing syllables of a comet. Moons and shorter
// names stay whole. Identity checks and irreversible reviews use the full @p.
function shipName(value) {
  return string(value).replace(/(~[a-z]{6})(?:-[a-z]{6}){3}--[a-z]{6}(?:-[a-z]{6}){2}-([a-z]{6})\b/g, "$1…$2")
}

function localTime(value) {
  // Some Qt versions only parse the first three fractional digits.
  var d = new Date(string(value).replace(/(\.\d{3})\d+/, "$1"))
  if (!isFinite(d.getTime())) return "Time unavailable"
  function pad(n) { return (n < 10 ? "0" : "") + n }
  return ["Jan","Feb","Mar","Apr","May","Jun","Jul","Aug","Sep","Oct","Nov","Dec"][d.getMonth()]
    + " " + d.getDate() + ", " + d.getFullYear() + " · " + pad(d.getHours()) + ":" + pad(d.getMinutes())
}

// Last resort for unstructured messages from helpers. Prefer meaningful
// alternatives for known fields (e.g. a profile name or checkpoint name).
function summary(value) {
  return shipName(value)
    .replace(/\b\d{4}-\d\d-\d\dT\d\d:\d\d:\d\d(?:\.\d+)?(?:Z|[+-]\d\d:\d\d)/g, localTime)
    .replace(/\b0i\d{12,}\b/g, "epoch")
    .replace(/\bui-\d{11,}-[a-f0-9]+\b/gi, "…")
    .replace(/@sha(?:256|384|512):[a-f0-9]{16,}/gi, " (pinned)")
    .replace(/\b(?:sha(?:-?1|256|384|512)|md5):[a-z0-9+/=_-]{12,}/gi, "digest")
    .replace(/\b(op|req|runner|project|incident|job|recording|import|run|attempt|session|action|client|request|connection|release|key|build)-[a-f0-9]{12,}\b/gi, "$1…")
    .replace(/\b[a-f0-9]{8}-(?:[a-f0-9]{4}-){3}[a-f0-9]{12}\b/gi, "…")
    .replace(/\b[a-f0-9]{12,}\b/gi, function(id) { return /^\d{12,15}$/.test(id) ? id : "…" })
    .replace(/[a-f0-9]{16,}/gi, "…")
    .replace(/[a-zA-Z0-9]{32,}={0,2}/g, "…")
}

function logLine(value) {
  // Logs need second-level ordering. Preserve the source zone on a shorter
  // timestamp and make the original, already-redacted line available on hover.
  var stamp = /^(\d{4}-\d\d-\d\dT\d\d:\d\d:\d\d)(?:\.\d+)?(Z|[+-]\d\d:\d\d)(\s)/.exec(value)
  return stamp ? stamp[1]+stamp[2]+stamp[3]+summary(value.slice(stamp[0].length)) : summary(value)
}

// Index the already-redacted originals by their line starts in the short
// view. Wrapping changes screen rows, but never these document positions.
function logView(source) {
  var original={}, at=0
  var lines=string(source).split("\n").map(function(line) {
    var display=logLine(line)
    if (display!==line) original[at]=line
    at+=display.length+1
    return display
  })
  return {text:lines.join("\n"),original:original}
}
function logHint(view, at) {
  if (!view || at<0 || at>view.text.length) return ""
  var start=at===0 ? 0 : view.text.lastIndexOf("\n",at-1)+1
  return view.original[start] || ""
}

function imageName(value) {
  var full = string(value)
  if (!full) return "Unknown"
  if (/^(?:sha(?:256|384|512):)?[a-f0-9]{16,}$/i.test(full)) return "Custom image"
  var name = full.split("@")[0].split("/").pop()
  if (name === "vere") return "Vere"
  if (name.indexOf("vere:")===0) return summary("Vere "+name.slice(5))
  return summary(name) || "Custom image"
}

function runtimeName(profile) {
  if (!profile) return "Unavailable"
  if (profile==="vere-4.6-5a7614f") return "Official · Vere 4.6"
  if (profile==="vere-4.6-jsonfix-0774857c") return "Reviewed · Vere 4.6 JSON fix"
  if (/^local-/.test(profile)) return "Local build"
  if (/^vere-/.test(profile)) return summary(profile.replace(/^vere-/, "Vere ").replace(/-[a-f0-9]{7,}$/i, ""))
  return summary(profile)
}

function path(value) {
  var s = summary(value)
  if (s.length <= 46) return s
  var parts = s.replace(/\/+$/, "").split("/")
  var short = parts.length > 2 ? "…/" + parts.slice(-2).join("/") : s
  if (short.length <= 46) return short
  var leaf = parts[parts.length-1]
  if (leaf.length > 44) leaf = leaf.slice(0,19)+"…"+leaf.slice(-24)
  return (parts.length > 1 ? "…/" : "") + leaf
}

function count(n, singular, plural) {
  return n + " " + (n === 1 ? singular : plural || singular + "s")
}

function amount(n, unit) {
  if (typeof n !== "number" || !isFinite(n) || n < 0) return "Unknown"
  return (n > 0 && n < 0.01 ? "<0.01" : String(Number(n.toFixed(2)))) + (unit ? " "+unit : "")
}

function bytes(n) {
  if (typeof n !== "number" || !isFinite(n) || n < 0) return "Unknown"
  if (!n) return "0 B"
  var units = ["B", "KiB", "MiB", "GiB", "TiB", "PiB"]
  var i = 0
  while (n >= 1024 && i < units.length - 1) { n /= 1024; i++ }
  return amount(n, units[i])
}
