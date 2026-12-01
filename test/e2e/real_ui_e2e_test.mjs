import assert from "node:assert/strict";
import { spawnSync } from "node:child_process";
import fs from "node:fs";
import os from "node:os";
import path from "node:path";
import test from "node:test";
import { fileURLToPath } from "node:url";

const __dirname = path.dirname(fileURLToPath(import.meta.url));
const REPO_ROOT = path.resolve(__dirname, "../..");
const CONTROL_SCRIPT = path.join(
  REPO_ROOT,
  ".agents",
  "skills",
  "verify-roam",
  "scripts",
  "control-roam.sh",
);
const PNG_MAGIC = Buffer.from([0x89, 0x50, 0x4e, 0x47, 0x0d, 0x0a, 0x1a, 0x0a]);

function buildEnv() {
  const pathEntries = (process.env.PATH ?? "").split(path.delimiter).filter(Boolean);
  const goBinDir = "/home/ash/.local/go/bin";
  if (fs.existsSync(path.join(goBinDir, "go")) && !pathEntries.includes(goBinDir)) {
    pathEntries.unshift(goBinDir);
  }
  return {
    ...process.env,
    PATH: pathEntries.join(path.delimiter),
  };
}

function runChecked(cmd, args, opts = {}) {
  const res = spawnSync(cmd, args, {
    cwd: REPO_ROOT,
    env: opts.env ?? buildEnv(),
    encoding: "utf8",
    timeout: opts.timeout ?? 180_000,
  });
  if (res.error) {
    throw res.error;
  }
  if (res.status !== 0) {
    throw new Error(
      `Command failed (exit ${res.status}): ${cmd} ${args.join(" ")}\n--- stdout ---\n${res.stdout}\n--- stderr ---\n${res.stderr}`,
    );
  }
  return res;
}

function ensureEmbedWebBinary(env) {
  const webDistIndex = path.join(REPO_ROOT, "web", "dist", "index.html");
  const embedDistIndex = path.join(REPO_ROOT, "internal", "webui", "dist", "index.html");
  const binPath = path.join(REPO_ROOT, "bin", "roam");

  if (!fs.existsSync(webDistIndex)) {
    const nodeModulesPath = path.join(REPO_ROOT, "web", "node_modules");
    if (!fs.existsSync(nodeModulesPath)) {
      runChecked("npm", ["--prefix", "web", "ci"], { env });
    }
    runChecked("npm", ["--prefix", "web", "run", "build"], { env });
    runChecked("node", ["web/scripts/precompress.mjs", "web/dist/assets"], { env });
  }

  if (!fs.existsSync(embedDistIndex)) {
    const embedDir = path.join(REPO_ROOT, "internal", "webui", "dist");
    fs.rmSync(embedDir, { recursive: true, force: true });
    fs.mkdirSync(embedDir, { recursive: true });
    fs.cpSync(path.join(REPO_ROOT, "web", "dist"), embedDir, { recursive: true });
  }

  if (!fs.existsSync(binPath)) {
    runChecked(
      "go",
      ["build", "-tags", "embedweb", "-o", "bin/roam", "./cmd/roam"],
      { env: { ...env, CGO_ENABLED: "0" } },
    );
  }
}

function assertValidPng(filePath) {
  assert.ok(fs.existsSync(filePath), `Expected screenshot to exist: ${filePath}`);
  const buf = fs.readFileSync(filePath);
  assert.ok(buf.length > PNG_MAGIC.length, `Expected non-empty PNG file: ${filePath}`);
  assert.deepEqual(
    buf.subarray(0, PNG_MAGIC.length),
    PNG_MAGIC,
    `Expected valid PNG header in ${filePath}`,
  );
}

test("real UI E2E drives bin/roam up --lan and verifies populated Agent/Model selects", () => {
  const env = buildEnv();
  ensureEmbedWebBinary(env);

  const tmpRoot = fs.mkdtempSync(path.join(os.tmpdir(), "roam-real-ui-e2e-test-"));
  const evidenceDir = path.join(tmpRoot, "evidence");
  const scratchDir = path.join(tmpRoot, "scratch");

  try {
    runChecked(
      "bash",
      [CONTROL_SCRIPT, "ui", "--evidence-dir", evidenceDir, "--", "web"],
      {
        env: {
          ...env,
          ROAM_VERIFY_RUN_ID: `test-${process.pid}`,
          ROAM_VERIFY_SCRATCH: scratchDir,
          ROAM_VERIFY_EVIDENCE: evidenceDir,
        },
        timeout: 180_000,
      },
    );

    const reportPath = path.join(evidenceDir, "ui-report.json");
    assert.ok(fs.existsSync(reportPath), `Expected ui-report.json at ${reportPath}`);
    const report = JSON.parse(fs.readFileSync(reportPath, "utf8"));

    assert.equal(
      report.backendMode,
      "real-daemon",
      `Expected ui-report.json backendMode === "real-daemon", got ${JSON.stringify(report.backendMode)}`,
    );

    assert.ok(Array.isArray(report.scenarios), "Expected report.scenarios array");

    for (const scenarioName of ["web-sessions-mobile", "web-sessions-desktop"]) {
      const scenario = report.scenarios.find((s) => s.name === scenarioName);
      assert.ok(scenario, `Expected scenario "${scenarioName}" in ui-report.json`);
      assert.equal(scenario.status, "pass", `${scenarioName}: expected status === "pass"`);
      assert.equal(
        scenario.standInNote,
        undefined,
        `${scenarioName}: must not use a stand-in static server`,
      );
      assert.deepEqual(
        scenario.consoleErrors ?? [],
        [],
        `${scenarioName}: expected zero console errors`,
      );
      assert.deepEqual(
        scenario.pageExceptions ?? [],
        [],
        `${scenarioName}: expected zero page exceptions`,
      );
      assert.equal(
        scenario.has404Banner,
        false,
        `${scenarioName}: expected has404Banner === false`,
      );
      assert.ok(
        Array.isArray(scenario.agentOptions) && scenario.agentOptions.length > 0,
        `${scenarioName}: expected agentOptions.length > 0, got ${JSON.stringify(scenario.agentOptions)}`,
      );
      assert.ok(
        Array.isArray(scenario.modelOptions) && scenario.modelOptions.length > 0,
        `${scenarioName}: expected modelOptions.length > 0, got ${JSON.stringify(scenario.modelOptions)}`,
      );
      assert.equal(
        scenario.rescanClicked,
        true,
        `${scenarioName}: expected rescanClicked === true`,
      );
      assert.equal(
        scenario.rescanStatus,
        200,
        `${scenarioName}: expected rescanStatus === 200`,
      );
    }

    assertValidPng(path.join(evidenceDir, "web-sessions-mobile.png"));
    assertValidPng(path.join(evidenceDir, "web-sessions-desktop.png"));
  } finally {
    fs.rmSync(tmpRoot, { recursive: true, force: true });
  }
});
