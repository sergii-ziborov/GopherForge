import test from "node:test";
import assert from "node:assert/strict";
import { readFile } from "node:fs/promises";
import { createHash } from "node:crypto";
import { execFileSync } from "node:child_process";
import { existsSync } from "node:fs";
import { gunzipSync } from "fflate";
import {
  gradeLab,
  initialState,
  probesOf,
  runShell,
  validState,
  writeFile,
} from "../src/lib/devops-shell.ts";

const site = new URL("..", import.meta.url);
const manifest = JSON.parse(
  await readFile(new URL("src/lib/devops-shell.json", site), "utf8"),
);
const { labs } = JSON.parse(
  await readFile(new URL("src/content/devops-labs.json", site), "utf8"),
);

async function shell() {
  const packed = await readFile(new URL("public" + manifest.url, site));
  assert.equal(packed.length, manifest.bytes);
  assert.equal(createHash("sha256").update(packed).digest("hex"), manifest.sha256);
  const wasm = gunzipSync(packed);
  assert.equal(createHash("sha256").update(wasm).digest("hex"), manifest.expandedSHA256);
  return new WebAssembly.Module(wasm);
}

test("the published shell is the app's and runs prompts against a carried state", async () => {
  if (existsSync(new URL("../packages/devops-shell", site)))
    execFileSync("python3", ["scripts/prepare-devops-shell.py", "--check"], {
      cwd: site,
    });
  const module = await shell();
  let state = initialState({ "README.txt": "hello\n" });
  let r = runShell(module, "printf 'PORT=8080\\n' > service.env && cat README.txt", state);
  assert.equal(r.status, 0, r.stderr);
  assert.equal(r.stdout, "hello\n");
  state = r.state;
  assert.equal(state.files["/lab/service.env"], "PORT=8080\n");
  r = runShell(module, "if true; then", state);
  assert.ok(r.incomplete, "an open block asks for more input");
  r = runShell(module, "kind create cluster", state);
  assert.equal(r.status, 0, r.stderr);
  state = r.state;
  assert.ok(state.sim && state.sim.length > 1000, "the cluster lives in the state");
  r = runShell(module, "kubectl get nodes", state);
  assert.match(r.stdout, /Ready/);
  r = runShell(module, "exit 3", state);
  assert.equal(r.status, 3);
  assert.ok(validState(r.state));
});

test("a Kubernetes lab sets up, grades with probes and passes with its solution", async () => {
  const module = await shell();
  const lab = labs.find((l) => l.id === "k8s-first-deployment");
  assert.ok(lab && lab.setup);
  let state = runShell(module, lab.setup, initialState(lab.initialFiles)).state;
  let r = runShell(module, ":", state, probesOf(lab));
  assert.deepEqual(await gradeLab(lab, r.state, r.probes), [false, false, false]);
  for (const line of [
    "kubectl create deployment web --image=gopherforge/web:v1 --replicas=3 --port=8080",
    "kubectl rollout status deployment/web",
    "kubectl expose deployment web --port=80 --target-port=8080",
  ]) {
    r = runShell(module, line, state, probesOf(lab));
    assert.equal(r.status, 0, line + "\n" + r.stderr);
    state = r.state;
  }
  assert.deepEqual(await gradeLab(lab, state, r.probes), [true, true, true]);
});

test("file labs grade like the app, and the editor writes inside /lab only", async () => {
  const module = await shell();
  const lab = labs.find((l) => l.id === "files-contract");
  let state = initialState(lab.initialFiles);
  assert.deepEqual(await gradeLab(lab, state, []), [false, true]);
  state = writeFile(state, "/lab/service.env", "PORT=8080\nMODE=dev\n");
  assert.deepEqual(await gradeLab(lab, state, []), [true, true]);
  const r = runShell(module, "cat service.env", state);
  assert.equal(r.stdout, "PORT=8080\nMODE=dev\n");
  assert.throws(() => writeFile(state, "/etc/passwd", "x"));
  assert.throws(() => writeFile(state, "/lab/../etc", "x"));
  state = writeFile(state, "/lab/conf/app/settings.yaml", "a: 1\n");
  assert.equal(state.dirs["/lab/conf/app"], true);
  assert.ok(labs.length >= 17);
  for (const l of labs) {
    assert.ok(l.title && l.objective && Array.isArray(l.checks), l.id);
    assert.ok(l.checks.length > 0 || l.id === "k8s-playground", l.id);
    assert.ok(["devops", "kubernetes"].includes(l.group), l.id);
  }
});
