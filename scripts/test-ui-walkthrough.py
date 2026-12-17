#!/usr/bin/env python3
"""Exercise the native monitor at different widths with inert, synthetic runners."""
import argparse
import importlib.util
import json
from pathlib import Path
import re
import subprocess

ROOT = Path(__file__).resolve().parents[1]
SCRIPTS = ROOT / "scripts"


def module(name, path):
    spec = importlib.util.spec_from_file_location(name, path)
    mod = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(mod)
    return mod


def prepare(out, args):
    budget = module("budget", SCRIPTS / "qualification/issues-recovery/run.py")
    admission = budget.charge(128 << 20, args.storage_budget_gib << 30)
    subprocess.run(["/usr/bin/python3", "-B", SCRIPTS / "prepare-app-development-preview.py",
                    "--output", out], check=True)
    (out / "admission.json").write_text(json.dumps(admission, indent=2) + "\n")
    commons = out / "Commons"
    colors = (["#f5f3ee", "#353b3e", "#346557", "#a53d3d"] if args.palette == "light"
              else ["#101315", "#cacccc", "#94b4a4", "#cc7777"])
    (commons / "Color.qml").write_text("pragma Singleton\nimport QtQuick\nQtObject {\n" +
        "".join(f'  property color {role}: "{color}"\n' for role, color in
                zip(("background", "foreground", "accent", "urgent"), colors)) + "}\n")
    font = {name: round(px * args.font_scale)
            for name, px in (("caption", 10), ("bodySmall", 11), ("body", 12))}
    (commons / "Style.qml").write_text("pragma Singleton\nimport QtQuick\nQtObject {\n"
        "  function space(n) { return Math.round(n) }\n  property var font: (" +
        json.dumps({"family": "monospace", **font}) + ")\n}\n")
    backend = module("projects", SCRIPTS / "test-project-workspace-ui.py").BACKEND
    backend = backend.replace("'profile':'official'", "'image':'docker.io/tloncorp/vere@sha256:'+'a'*64")
    backend = backend.replace("'memory_gib':16", "'memory_gib':3").replace("'alerts':[]", """'alerts':[
   {'code':'configuration','message':m['config']['id']+': loom address space exceeds the 3 GiB container RAM ceiling; loom is not RAM allocation'}
   for m in state['members']]""")
    (out / "workspace-backend.py").write_text(backend)
    service = (out / "PreviewService.qml").read_text()
    service = service.replace('"/preview/backend.py",remoteMode].concat(args)',
                              '(args[0]==="project"?"/preview/workspace-backend.py":"/preview/backend.py"),remoteMode].concat(args)')
    service = service.replace('features:[]', 'features:["create-fake","create-comet","project-workspaces-v1",'
                              '"delete-pier","container-cpu","maintenance-schedules","epoch-inventory","epoch-prune-prefix",'
                              '"runtime-settings","container-resources-v1","runtime-profiles-v1","runtime-transition-v1"]')
    service = service.replace("property bool activationEnabled:true",
                              (SCRIPTS / "ui-walkthrough/fixture.txt").read_text())
    service = service.replace("connections:inventory()", "connections:examples()")
    version = json.loads((ROOT / "plugins/omabit/manifest.json").read_text())["version"]
    service = service.replace('applicationVersion:"0.4.0 preview"', 'applicationVersion:' + json.dumps(version))
    service = service.replace('function suggestPort(){return unavailable()}', 'function suggestPort(){return false}')
    service = re.sub(r"function unavailable\(\)\{[^\n]*\}", "function unavailable(){return false}", service)
    service = service.replace('function canConfigure(){return false}', 'function canConfigure(t){return !!t}')
    service = service.replace('property var bootstrap:null', '''property var bootstrap:({
      diagnostic:function(){return {profile:"preview",phase:"active",loaded_version:root.applicationVersion,
        requested_version:root.applicationVersion,loaded_release:root.digest,source_commit:root.digest.slice(0,40),
        observing:true,runners:2,ships:5,error:""}}
    })''')
    service = service.replace('property var attempts:[]', '''property var attempts:[]
    property var permissions:({entries:[]})
    property var maintenanceStatus:({})
    property var review:null''')
    service = service.replace("function unresolved()", "function targetFor(){return null}\n    function unresolved()")
    (out / "PreviewService.qml").write_text(service)
    launch = out / "launch.py"
    launch.write_text(launch.read_text().replace("timeout=25 if smoke", "timeout=65 if smoke"))
    (out / "Walkthrough.qml").write_text((SCRIPTS / "ui-walkthrough/Walkthrough.qml").read_text())
    shell = (out / "shell.qml").read_text().split("    headerAccessory:")[0]
    shell = shell.replace('setupPane.mode="development"', 'page="overview"')
    shell = shell.replace('width:1360;height:1000', 'width:1100;height:760')
    (out / "shell.qml").write_text(shell + "  }\n  Walkthrough {window:window; widths:" +
                                  json.dumps(args.widths) + "; capture:" +
                                  json.dumps(args.capture) + "}\n}\n")


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--output", type=Path, required=True)
    parser.add_argument("--storage-budget-gib", type=int, choices=(40, 48, 80), default=40)
    parser.add_argument("--capture", action="store_true", help="Retain private full-height screen captures")
    parser.add_argument("--font-scale", type=float, default=1)
    parser.add_argument("--palette", choices=("dark", "light"), default="dark")
    parser.add_argument("--widths", type=int, nargs="+", default=[780, 1100, 1460])
    args = parser.parse_args()
    out = args.output.absolute()
    if out.parent != Path("/tmp") or not re.fullmatch(r"omabit-ui-walk-[a-z0-9-]+", out.name) or out.exists() or out.is_symlink():
        parser.error("Use a fresh /tmp/omabit-ui-walk-NAME directory")
    if len(args.widths) > 3 or not all(780 <= w <= 1600 for w in args.widths):
        parser.error("Choose one to three widths between 780 and 1600")
    if not 1 <= args.font_scale <= 1.5:
        parser.error("Use a font scale between 1 and 1.5")
    prepare(out, args)
    result = subprocess.run(["/usr/bin/python3", "-B", out / "launch.py", "smoke"],
                            capture_output=True, text=True, timeout=80)
    log = (out / "data/state/window.log").read_text()
    issues = [line for line in log.splitlines() if any(x in line for x in (
        "WARN", "ERROR", "Error:", "FAIL:", "ISSUE:", "Binding loop", "Unable to assign"))]
    checks = [line for line in log.splitlines() if "VIEW:" in line]
    print(f"{len(checks)} views, {len(issues)} issues. Evidence in {out}/data/state")
    if result.returncode or "PASS: UI walkthrough" not in log or issues:
        print("\n".join(issues[:30]))
        if result.returncode or "PASS: UI walkthrough" not in log:
            print(result.stdout + result.stderr + log[-1000:])
        raise SystemExit(1)


if __name__ == "__main__":
    main()
