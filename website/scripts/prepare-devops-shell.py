#!/usr/bin/env python3
"""Publishes the app's DevOps shell and labs for the browser terminal.

The iPhone and iPad app bundles packages/devops-shell as shell.wasm (built by
scripts/prepare_devops_shell.py). The /terminal page runs the same binary in a
browser worker, so this gzips it under public/devops/ with its checksums, and
copies the app's DevOps and Kubernetes labs into src/content/devops-labs.json.

Run from website/:  python3 scripts/prepare-devops-shell.py
Add --check to fail when the published copy is out of date.
"""
import gzip
import hashlib
import json
import subprocess
import sys
from pathlib import Path

WEBSITE = Path(__file__).resolve().parent.parent
ROOT = WEBSITE.parent
BUILT = ROOT / "build/Resources/DevOpsShell"
PUBLIC = WEBSITE / "public/devops"
MANIFEST = WEBSITE / "src/lib/devops-shell.json"
LABS = WEBSITE / "src/content/devops-labs.json"


def labs():
    devops = json.loads((ROOT / "GopherForge/Resources/DevOpsLabs.json").read_text())
    kubernetes = json.loads((ROOT / "GopherForge/Resources/KubernetesLabs.json").read_text())
    keep = ("id", "title", "objective", "instructions", "initialFiles", "starter", "checks", "setup")

    def clean(lab, group):
        out = {k: lab[k] for k in keep if lab.get(k) is not None}
        out["checks"] = [{k: v for k, v in c.items() if v is not None} for c in lab["checks"]]
        out["group"] = group
        return out

    return {
        "generatedFrom": "GopherForge/Resources/DevOpsLabs.json and KubernetesLabs.json (scripts/prepare-devops-shell.py)",
        "labs": [clean(l, "devops") for l in devops] + [clean(l, "kubernetes") for l in kubernetes],
    }


def main():
    check = "--check" in sys.argv
    if not check:
        subprocess.run([sys.executable, str(ROOT / "scripts/prepare_devops_shell.py")], check=True)
    built = json.loads((BUILT / "manifest.json").read_text())
    wasm = (BUILT / "shell.wasm").read_bytes()
    assert hashlib.sha256(wasm).hexdigest() == built["sha256"], "shell.wasm does not match its manifest"
    # mtime=0 keeps the archive byte-identical for the same binary.
    packed = gzip.compress(wasm, compresslevel=9, mtime=0)
    digest = hashlib.sha256(packed).hexdigest()
    name = f"shell-{digest[:16]}.gz"
    manifest = {
        "source": "packages/devops-shell (scripts/prepare_devops_shell.py)",
        "go": built["go"],
        "parser": built["parser"],
        "sourceSHA256": built["sourceSHA256"],
        "url": "/devops/" + name,
        "sha256": digest,
        "bytes": len(packed),
        "expandedSHA256": built["sha256"],
        "expandedBytes": len(wasm),
    }
    rendered = json.dumps(manifest, indent=2) + "\n"
    rendered_labs = json.dumps(labs(), indent=2, ensure_ascii=False) + "\n"
    if check:
        stale = []
        if not MANIFEST.exists() or MANIFEST.read_text() != rendered:
            stale.append(str(MANIFEST.relative_to(WEBSITE)))
        if not (PUBLIC / name).exists():
            stale.append("public/devops/" + name)
        if not LABS.exists() or LABS.read_text() != rendered_labs:
            stale.append(str(LABS.relative_to(WEBSITE)))
        if stale:
            raise SystemExit("Out of date: " + ", ".join(stale) + "; run scripts/prepare-devops-shell.py")
        print("The browser DevOps shell matches the app's")
        return
    PUBLIC.mkdir(parents=True, exist_ok=True)
    for old in PUBLIC.glob("shell-*.gz"):
        if old.name != name:
            old.unlink()
    (PUBLIC / name).write_bytes(packed)
    for license_name in ("GO-LICENSE.txt", "PARSER-LICENSE.txt"):
        (PUBLIC / license_name).write_bytes((BUILT / license_name).read_bytes())
    MANIFEST.write_text(rendered)
    LABS.write_text(rendered_labs)
    print(f"Published {name}: {len(packed):,} bytes ({len(wasm):,} expanded) and {len(labs()['labs'])} labs")


if __name__ == "__main__":
    main()
