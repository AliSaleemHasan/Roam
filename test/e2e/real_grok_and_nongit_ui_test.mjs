import assert from "node:assert/strict";
import { execFileSync, spawnSync } from "node:child_process";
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

function buildEnv() {
  const pathEntries = (process.env.PATH ?? "")
    .split(path.delimiter)
    .filter(Boolean);
  const goBinDir = "/home/ash/.local/go/bin";
  if (
    fs.existsSync(path.join(goBinDir, "go")) &&
    !pathEntries.includes(goBinDir)
  ) {
    pathEntries.unshift(goBinDir);
  }
  return {
    ...process.env,
    PATH: pathEntries.join(path.delimiter),
  };
}

function hasCommandOnPath(cmd, env) {
  try {
    execFileSync("which", [cmd], { env, stdio: "ignore" });
    return true;
  } catch {
    return false;
  }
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
  const embedDistIndex = path.join(
    REPO_ROOT,
    "internal",
    "webui",
    "dist",
    "index.html",
  );
  const binPath = path.join(REPO_ROOT, "bin", "roam");

  if (!fs.existsSync(webDistIndex)) {
    const nodeModulesPath = path.join(REPO_ROOT, "web", "node_modules");
    if (!fs.existsSync(nodeModulesPath)) {
      runChecked("npm", ["--prefix", "web", "ci"], { env });
    }
    runChecked("npm", ["--prefix", "web", "run", "build"], { env });
    runChecked("node", ["web/scripts/precompress.mjs", "web/dist/assets"], {
      env,
    });
  }

  if (!fs.existsSync(embedDistIndex)) {
    const embedDir = path.join(REPO_ROOT, "internal", "webui", "dist");
    fs.rmSync(embedDir, { recursive: true, force: true });
    fs.mkdirSync(embedDir, { recursive: true });
    fs.cpSync(path.join(REPO_ROOT, "web", "dist"), embedDir, {
      recursive: true,
    });
  }

  if (!fs.existsSync(binPath)) {
    runChecked(
      "go",
      ["build", "-tags", "embedweb", "-o", "bin/roam", "./cmd/roam"],
      { env: { ...env, CGO_ENABLED: "0" } },
    );
  }
}

function findField(report, key) {
  if (report[key] !== undefined) {
    return report[key];
  }
  if (Array.isArray(report.scenarios)) {
    for (const scenario of report.scenarios) {
      if (scenario && scenario[key] !== undefined) {
        return scenario[key];
      }
    }
  }
  return undefined;
}

test("real UI E2E verifies grok models, missing-folder creation, and non-git session start", () => {
  const env = buildEnv();
  ensureEmbedWebBinary(env);

  const tmpRoot = fs.mkdtempSync(
    path.join(os.tmpdir(), "roam-grok-nongit-ui-test-"),
  );
  const evidenceDir = path.join(tmpRoot, "evidence");
  const scratchDir = path.join(tmpRoot, "scratch");

  try {
    runChecked(
      "bash",
      [CONTROL_SCRIPT, "ui", "--evidence-dir", evidenceDir, "--", "web"],
      {
        env: {
          ...env,
          ROAM_VERIFY_RUN_ID: `grok-nongit-${process.pid}`,
          ROAM_VERIFY_SCRATCH: scratchDir,
          ROAM_VERIFY_EVIDENCE: evidenceDir,
        },
        timeout: 180_000,
      },
    );

    const reportPath = path.join(evidenceDir, "ui-report.json");
    assert.ok(
      fs.existsSync(reportPath),
      `Expected ui-report.json at ${reportPath}`,
    );
    const report = JSON.parse(fs.readFileSync(reportPath, "utf8"));

    assert.equal(
      report.backendMode,
      "real-daemon",
      `Expected backendMode === "real-daemon", got ${JSON.stringify(report.backendMode)}`,
    );
    assert.ok(
      Array.isArray(report.scenarios) && report.scenarios.length > 0,
      "Expected non-empty report.scenarios array",
    );

    if (hasCommandOnPath("grok", env)) {
      const grokModels = findField(report, "grokModels");
      assert.ok(
        Array.isArray(grokModels) && grokModels.length > 0,
        `Expected non-empty grokModels when grok is on PATH, got ${JSON.stringify(grokModels)}`,
      );
      assert.ok(
        grokModels.some((m) => typeof m === "string" && m.startsWith("grok-")),
        `Expected grokModels to include real grok-* model IDs, got ${JSON.stringify(grokModels)}`,
      );
    }

    const missingDirFlow = findField(report, "missingDirFlow");
    assert.ok(
      missingDirFlow && typeof missingDirFlow === "object",
      `Expected missingDirFlow object in ui-report.json, got ${JSON.stringify(missingDirFlow)}`,
    );
    assert.equal(
      missingDirFlow.rejectedStatus,
      404,
      `Expected missingDirFlow.rejectedStatus === 404, got ${JSON.stringify(missingDirFlow.rejectedStatus)}`,
    );
    assert.equal(
      missingDirFlow.createdNonGitProject,
      true,
      `Expected missingDirFlow.createdNonGitProject === true, got ${JSON.stringify(missingDirFlow.createdNonGitProject)}`,
    );

    const nonGitSessionStarted = findField(report, "nonGitSessionStarted");
    assert.equal(
      nonGitSessionStarted,
      true,
      `Expected nonGitSessionStarted === true, got ${JSON.stringify(nonGitSessionStarted)}`,
    );
  } finally {
    fs.rmSync(tmpRoot, { recursive: true, force: true });
  }
});
