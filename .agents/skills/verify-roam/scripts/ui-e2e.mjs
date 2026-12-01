#!/usr/bin/env node
import { execFileSync, spawn } from "node:child_process";
import fs from "node:fs";
import http from "node:http";
import os from "node:os";
import path from "node:path";
import { fileURLToPath } from "node:url";

const __dirname = path.dirname(fileURLToPath(import.meta.url));
const REPO_ROOT = path.resolve(__dirname, "../../../..");

const MIME_TYPES = {
  ".html": "text/html; charset=utf-8",
  ".js": "text/javascript; charset=utf-8",
  ".mjs": "text/javascript; charset=utf-8",
  ".css": "text/css; charset=utf-8",
  ".json": "application/json; charset=utf-8",
  ".svg": "image/svg+xml",
  ".png": "image/png",
  ".ico": "image/x-icon",
  ".webmanifest": "application/manifest+json; charset=utf-8",
  ".woff2": "font/woff2",
};

function parseArgs(argv) {
  const opts = { target: "all", evidenceDir: "", scratchDir: "" };
  for (let i = 0; i < argv.length; i += 1) {
    const arg = argv[i];
    if (arg === "--target") {
      opts.target = argv[++i] ?? "";
    } else if (arg === "--evidence-dir") {
      opts.evidenceDir = argv[++i] ?? "";
    } else if (arg === "--scratch-dir") {
      opts.scratchDir = argv[++i] ?? "";
    } else {
      throw new Error(`Unknown argument: ${arg}`);
    }
  }
  if (!["site", "web", "all"].includes(opts.target)) {
    throw new Error(`--target must be site, web, or all (got ${opts.target})`);
  }
  if (!opts.evidenceDir) {
    throw new Error("--evidence-dir is required");
  }
  return opts;
}

function findChromeBinary() {
  const candidates = [
    process.env.CHROME_BIN,
    "/usr/bin/google-chrome",
    "/usr/bin/google-chrome-stable",
    "/usr/bin/chromium",
    "/usr/bin/chromium-browser",
  ].filter(Boolean);
  for (const candidate of candidates) {
    if (fs.existsSync(candidate)) {
      return candidate;
    }
  }
  throw new Error("No Chromium/Chrome binary found (set CHROME_BIN or install google-chrome)");
}

function serveStaticDir(distDir, { spaFallback = false, apiHandler = null } = {}) {
  const resolvedDist = path.resolve(distDir);
  return new Promise((resolve, reject) => {
    const server = http.createServer((req, res) => {
      const reqUrl = new URL(req.url ?? "/", "http://127.0.0.1");
      if (apiHandler && reqUrl.pathname.startsWith("/api/")) {
        Promise.resolve(apiHandler(req, res, reqUrl)).catch((err) => {
          res.writeHead(500, { "Content-Type": "application/problem+json" });
          res.end(JSON.stringify({ title: "Internal Error", detail: String(err) }));
        });
        return;
      }

      let relPath;
      try {
        relPath = decodeURIComponent(reqUrl.pathname);
      } catch {
        res.writeHead(400);
        res.end("Bad Request");
        return;
      }
      if (relPath.endsWith("/")) {
        relPath += "index.html";
      }
      let filePath = path.resolve(resolvedDist, "." + relPath);
      if (filePath !== resolvedDist && !filePath.startsWith(resolvedDist + path.sep)) {
        res.writeHead(403);
        res.end("Forbidden");
        return;
      }

      if (fs.existsSync(filePath) && fs.statSync(filePath).isDirectory()) {
        filePath = path.join(filePath, "index.html");
      }
      if (!fs.existsSync(filePath)) {
        if (spaFallback) {
          filePath = path.join(distDir, "index.html");
        } else {
          res.writeHead(404);
          res.end("Not Found");
          return;
        }
      }

      const ext = path.extname(filePath).toLowerCase();
      res.writeHead(200, { "Content-Type": MIME_TYPES[ext] ?? "application/octet-stream" });
      fs.createReadStream(filePath).pipe(res);
    });

    server.on("error", reject);
    server.listen(0, "127.0.0.1", () => {
      const addr = server.address();
      resolve({
        server,
        baseUrl: `http://127.0.0.1:${addr.port}`,
        close: () => new Promise((r) => server.close(() => r())),
      });
    });
  });
}

class CDPClient {
  constructor(ws) {
    this.ws = ws;
    this.nextId = 1;
    this.pending = new Map();
    this.listeners = new Map();

    ws.addEventListener("message", (event) => {
      const msg = JSON.parse(String(event.data));
      if (msg.id !== undefined) {
        const entry = this.pending.get(msg.id);
        if (entry) {
          this.pending.delete(msg.id);
          if (msg.error) {
            entry.reject(new Error(`CDP ${entry.method}: ${msg.error.message}`));
          } else {
            entry.resolve(msg.result);
          }
        }
      } else if (msg.method) {
        const handlers = this.listeners.get(msg.method) ?? [];
        for (const fn of handlers) {
          fn(msg.params ?? {});
        }
      }
    });
  }

  on(method, fn) {
    const list = this.listeners.get(method) ?? [];
    list.push(fn);
    this.listeners.set(method, list);
  }

  send(method, params = {}) {
    const id = this.nextId++;
    return new Promise((resolve, reject) => {
      this.pending.set(id, { resolve, reject, method });
      this.ws.send(JSON.stringify({ id, method, params }));
    });
  }

  close() {
    try {
      this.ws.close();
    } catch {
      // ignore close errors
    }
  }
}

async function launchBrowser(profileDir) {
  const chromeBin = findChromeBinary();
  fs.mkdirSync(profileDir, { recursive: true });
  const args = [
    "--headless=new",
    "--remote-debugging-port=0",
    `--user-data-dir=${profileDir}`,
    "--no-first-run",
    "--no-default-browser-check",
    "--disable-gpu",
    "--disable-dev-shm-usage",
    "--disable-background-networking",
    "--window-size=1280,800",
    "about:blank",
  ];

  const proc = spawn(chromeBin, args, { stdio: ["ignore", "pipe", "pipe"] });
  const debugPort = await new Promise((resolve, reject) => {
    let stderrBuf = "";
    const timer = setTimeout(() => {
      reject(new Error(`Timed out waiting for Chrome DevTools port. stderr:\n${stderrBuf}`));
    }, 15_000);

    proc.stderr.on("data", (chunk) => {
      stderrBuf += chunk.toString("utf8");
      const match = stderrBuf.match(/DevTools listening on ws:\/\/127\.0\.0\.1:(\d+)\//);
      if (match) {
        clearTimeout(timer);
        resolve(Number(match[1]));
      }
    });
    proc.on("exit", (code) => {
      clearTimeout(timer);
      reject(new Error(`Chrome exited early with code ${code}. stderr:\n${stderrBuf}`));
    });
  });

  const listRes = await fetch(`http://127.0.0.1:${debugPort}/json/list`);
  const targets = await listRes.json();
  let pageTarget = targets.find((t) => t.type === "page" && t.webSocketDebuggerUrl);
  if (!pageTarget) {
    const newRes = await fetch(`http://127.0.0.1:${debugPort}/json/new?about:blank`, {
      method: "PUT",
    });
    pageTarget = await newRes.json();
  }

  const ws = new WebSocket(pageTarget.webSocketDebuggerUrl);
  await new Promise((resolve, reject) => {
    ws.addEventListener("open", () => resolve(), { once: true });
    ws.addEventListener("error", (err) => reject(err), { once: true });
  });

  const cdp = new CDPClient(ws);
  await cdp.send("Page.enable");
  await cdp.send("Runtime.enable");
  await cdp.send("Network.enable");

  const consoleErrors = [];
  const pageExceptions = [];
  const requests = [];
  const responses = [];
  const failedResponses = [];
  const requestMethods = new Map();

  cdp.on("Runtime.consoleAPICalled", (params) => {
    if (params.type === "error") {
      const text = (params.args ?? [])
        .map((a) => a.value ?? a.description ?? a.type)
        .join(" ");
      consoleErrors.push(text);
    }
  });
  cdp.on("Runtime.exceptionThrown", (params) => {
    const text =
      params.exceptionDetails?.exception?.description ??
      params.exceptionDetails?.text ??
      "Uncaught exception";
    pageExceptions.push(text);
  });
  cdp.on("Network.requestWillBeSent", (params) => {
    requests.push(params.request.url);
    if (params.requestId) {
      requestMethods.set(params.requestId, params.request.method ?? "GET");
    }
  });
  cdp.on("Network.responseReceived", (params) => {
    const method = requestMethods.get(params.requestId) ?? "GET";
    responses.push({
      url: params.response.url,
      method,
      status: params.response.status,
    });
    if (params.response.status >= 400 && !params.response.url.endsWith("/favicon.ico")) {
      failedResponses.push({
        url: params.response.url,
        method,
        status: params.response.status,
      });
    }
  });

  function resetTrackers() {
    consoleErrors.length = 0;
    pageExceptions.length = 0;
    requests.length = 0;
    responses.length = 0;
    failedResponses.length = 0;
    requestMethods.clear();
  }

  async function setViewport(width, height, mobile = false) {
    await cdp.send("Emulation.setDeviceMetricsOverride", {
      width,
      height,
      deviceScaleFactor: mobile ? 2 : 1,
      mobile,
    });
  }

  async function evalJS(expression) {
    const res = await cdp.send("Runtime.evaluate", {
      expression,
      awaitPromise: true,
      returnByValue: true,
      userGesture: true,
    });
    if (res.exceptionDetails) {
      throw new Error(
        `Page eval error: ${res.exceptionDetails.exception?.description ?? res.exceptionDetails.text}`,
      );
    }
    return res.result?.value;
  }

  async function navigate(url) {
    const loaded = new Promise((resolve) => {
      const handler = () => resolve();
      cdp.on("Page.loadEventFired", handler);
      setTimeout(resolve, 5_000);
    });
    await cdp.send("Page.bringToFront");
    await cdp.send("Page.navigate", { url });
    await loaded;
    await new Promise((r) => setTimeout(r, 150));
  }

  async function waitFor(predicateExpr, label, timeoutMs = 5_000) {
    const deadline = Date.now() + timeoutMs;
    while (Date.now() < deadline) {
      const val = await evalJS(predicateExpr);
      if (val) {
        return val;
      }
      await new Promise((r) => setTimeout(r, 75));
    }
    throw new Error(`Timed out waiting for: ${label}`);
  }

  async function captureScreenshot(filePath, { fullPage = false } = {}) {
    fs.mkdirSync(path.dirname(filePath), { recursive: true });
    let params = { format: "png" };
    if (fullPage) {
      const metrics = await cdp.send("Page.getLayoutMetrics");
      const content = metrics.cssContentSize ?? metrics.contentSize;
      params = {
        format: "png",
        captureBeyondViewport: true,
        clip: {
          x: 0,
          y: 0,
          width: Math.ceil(content.width),
          height: Math.min(Math.ceil(content.height), 4000),
          scale: 1,
        },
      };
    }
    const { data } = await cdp.send("Page.captureScreenshot", params);
    fs.writeFileSync(filePath, Buffer.from(data, "base64"));
  }

  async function close() {
    cdp.close();
    if (!proc.killed) {
      proc.kill("SIGTERM");
      await new Promise((r) => {
        proc.once("exit", r);
        setTimeout(() => {
          if (!proc.killed) proc.kill("SIGKILL");
          r();
        }, 2_000);
      });
    }
  }

  return {
    cdp,
    consoleErrors,
    pageExceptions,
    requests,
    responses,
    failedResponses,
    resetTrackers,
    setViewport,
    evalJS,
    navigate,
    waitFor,
    captureScreenshot,
    close,
  };
}

function assert(cond, message) {
  if (!cond) {
    throw new Error(`Assertion failed: ${message}`);
  }
}

async function runSiteScenarios(browser, evidenceDir) {
  const distDir = path.join(REPO_ROOT, "site", "dist");
  assert(fs.existsSync(path.join(distDir, "index.html")), "site/dist/index.html missing; build site first");

  const srv = await serveStaticDir(distDir);
  const results = [];
  const origin = new URL(srv.baseUrl).origin;

  async function recordScenario(name, url, viewport, fn) {
    browser.resetTrackers();
    await browser.setViewport(viewport.width, viewport.height, viewport.mobile);
    const details = await fn();
    const externalReqs = browser.requests.filter(
      (u) => !u.startsWith(origin) && !u.startsWith("data:") && !u.startsWith("about:"),
    );
    assert(browser.consoleErrors.length === 0, `${name}: console errors: ${browser.consoleErrors.join("; ")}`);
    assert(browser.pageExceptions.length === 0, `${name}: page exceptions: ${browser.pageExceptions.join("; ")}`);
    assert(browser.failedResponses.length === 0, `${name}: failed HTTP responses: ${JSON.stringify(browser.failedResponses)}`);
    assert(externalReqs.length === 0, `${name}: air-gap violation, external requests: ${externalReqs.join(", ")}`);
    results.push({
      name,
      surface: "site",
      url,
      viewport,
      status: "pass",
      ...details,
    });
  }

  try {
    await recordScenario(
      "site-landing-desktop",
      `${srv.baseUrl}/`,
      { width: 1280, height: 800, mobile: false },
      async () => {
        await browser.navigate(`${srv.baseUrl}/`);
        await browser.waitFor(`Boolean(document.querySelector("h1"))`, "landing h1");
        const layout = await browser.evalJS(`({
          title: document.title,
          h1: document.querySelector("h1")?.textContent?.trim(),
          overflow: document.documentElement.scrollWidth > window.innerWidth,
          copyCount: document.querySelectorAll("[data-copy]").length,
        })`);
        assert(layout.h1 && layout.h1.length > 0, "landing h1 non-empty");
        assert(!layout.overflow, "landing desktop horizontal overflow");
        assert(layout.copyCount >= 3, `expected >=3 copy buttons, got ${layout.copyCount}`);

        await browser.cdp.send("Browser.grantPermissions", {
          origin,
          permissions: ["clipboardReadWrite", "clipboardSanitizedWrite"],
        });
        await browser.evalJS(`document.querySelector("button[data-copy]").click()`);
        const copyState = await browser.waitFor(
          `(() => {
            const btn = document.querySelector("button[data-copy]");
            const live = document.querySelector("[aria-live]");
            return btn && btn.textContent.includes("Copied") ? { btn: btn.textContent.trim(), live: live?.textContent?.trim() ?? "" } : null;
          })()`,
          "copy button feedback",
        );
        const shot = path.join(evidenceDir, "site-landing-desktop.png");
        await browser.captureScreenshot(shot, { fullPage: true });
        return { h1: layout.h1, copyState, screenshot: shot };
      },
    );

    await recordScenario(
      "site-landing-mobile",
      `${srv.baseUrl}/`,
      { width: 390, height: 844, mobile: true },
      async () => {
        await browser.navigate(`${srv.baseUrl}/`);
        await browser.waitFor(`Boolean(document.querySelector("h1"))`, "mobile landing h1");
        const overflow = await browser.evalJS(
          `document.documentElement.scrollWidth > window.innerWidth`,
        );
        assert(!overflow, "landing mobile horizontal overflow");
        const shot = path.join(evidenceDir, "site-landing-mobile.png");
        await browser.captureScreenshot(shot, { fullPage: false });
        return { overflow, screenshot: shot };
      },
    );

    await recordScenario(
      "site-security-desktop",
      `${srv.baseUrl}/security/`,
      { width: 1280, height: 800, mobile: false },
      async () => {
        await browser.navigate(`${srv.baseUrl}/`);
        await browser.evalJS(`document.querySelector('a[href*="security"]').click()`);
        const info = await browser.waitFor(
          `location.pathname.includes("security") && document.querySelector("h1") ? { path: location.pathname, h1: document.querySelector("h1").textContent.trim() } : null`,
          "security page navigation",
        );
        const shot = path.join(evidenceDir, "site-security-desktop.png");
        await browser.captureScreenshot(shot, { fullPage: true });
        return { ...info, screenshot: shot };
      },
    );

    await recordScenario(
      "site-providers-desktop",
      `${srv.baseUrl}/providers/`,
      { width: 1280, height: 800, mobile: false },
      async () => {
        await browser.evalJS(`document.querySelector('a[href*="providers"]').click()`);
        const info = await browser.waitFor(
          `location.pathname.includes("providers") && document.querySelector("h1") ? { path: location.pathname, h1: document.querySelector("h1").textContent.trim(), codeBlocks: document.querySelectorAll("pre code").length } : null`,
          "providers page navigation",
        );
        assert(info.codeBlocks >= 2, `expected >=2 YAML code blocks, got ${info.codeBlocks}`);
        const shot = path.join(evidenceDir, "site-providers-desktop.png");
        await browser.captureScreenshot(shot, { fullPage: true });
        return { ...info, screenshot: shot };
      },
    );
  } finally {
    await srv.close();
  }
  return results;
}

function hasCommandOnPath(cmd) {
  try {
    execFileSync("which", [cmd], { stdio: "ignore" });
    return true;
  } catch {
    return false;
  }
}

function initTempGitRepo(repoDir) {
  fs.mkdirSync(repoDir, { recursive: true });
  fs.writeFileSync(path.join(repoDir, "README.md"), "# Roam UI E2E Demo\n");
  const gitOpts = { cwd: repoDir, stdio: "ignore" };
  execFileSync("git", ["init"], gitOpts);
  execFileSync("git", ["config", "user.name", "Roam E2E"], gitOpts);
  execFileSync("git", ["config", "user.email", "e2e@roam.local"], gitOpts);
  execFileSync("git", ["add", "README.md"], gitOpts);
  execFileSync("git", ["commit", "-m", "initial commit"], gitOpts);
}

async function waitForResponse(browser, predicate, label, timeoutMs = 15_000) {
  const deadline = Date.now() + timeoutMs;
  while (Date.now() < deadline) {
    const match = browser.responses.find(predicate);
    if (match) {
      return match;
    }
    await new Promise((r) => setTimeout(r, 75));
  }
  throw new Error(
    `Timed out waiting for response: ${label}. Seen: ${JSON.stringify(browser.responses.slice(-10))}`,
  );
}

async function startRealRoamDaemon(scratchDir) {
  const binPath = path.join(REPO_ROOT, "bin", "roam");
  assert(
    fs.existsSync(binPath),
    `Compiled roam binary missing at ${binPath}; build with \`make build-pwa\` first`,
  );

  const daemonDir = path.join(scratchDir, `roam-daemon-${Date.now()}`);
  const configDir = path.join(daemonDir, "config");
  const workspaceRoot = path.join(daemonDir, "workspaces");
  const projectDir = path.join(workspaceRoot, "demo-repo");

  fs.mkdirSync(configDir, { recursive: true });
  initTempGitRepo(projectDir);
  fs.writeFileSync(
    path.join(configDir, "config.yaml"),
    `workspace_roots:\n  - ${JSON.stringify(workspaceRoot)}\n`,
  );

  const proc = spawn(
    binPath,
    ["up", "--lan", "--addr", "127.0.0.1:0", "--owner", "e2e@roam.local", "--config-dir", configDir],
    {
      cwd: REPO_ROOT,
      env: process.env,
      stdio: ["ignore", "pipe", "pipe"],
    },
  );

  let stdoutBuf = "";
  let stderrBuf = "";
  proc.stderr.on("data", (chunk) => {
    stderrBuf += chunk.toString("utf8");
  });

  async function close() {
    if (proc.exitCode !== null || proc.signalCode !== null) {
      return;
    }
    proc.kill("SIGTERM");
    await new Promise((resolve) => {
      const timer = setTimeout(() => {
        if (proc.exitCode === null && proc.signalCode === null) {
          proc.kill("SIGKILL");
        }
        resolve();
      }, 3_000);
      proc.once("exit", () => {
        clearTimeout(timer);
        resolve();
      });
    });
  }

  let pairUrl;
  try {
    pairUrl = await new Promise((resolve, reject) => {
      const timer = setTimeout(() => {
        reject(
          new Error(
            `Timed out waiting for bin/roam up --lan pairing URL.\n--- stdout ---\n${stdoutBuf}\n--- stderr ---\n${stderrBuf}`,
          ),
        );
      }, 45_000);

      proc.stdout.on("data", (chunk) => {
        stdoutBuf += chunk.toString("utf8");
        const match = stdoutBuf.match(/http:\/\/127\.0\.0\.1:\d+\/pair\/[^\s]+/);
        if (match) {
          clearTimeout(timer);
          resolve(match[0]);
        }
      });

      proc.once("error", (err) => {
        clearTimeout(timer);
        reject(err);
      });

      proc.once("exit", (code, signal) => {
        clearTimeout(timer);
        reject(
          new Error(
            `bin/roam up --lan exited early (code=${code}, signal=${signal}).\n--- stdout ---\n${stdoutBuf}\n--- stderr ---\n${stderrBuf}`,
          ),
        );
      });
    });

    const baseUrl = new URL(pairUrl).origin;

    const deadline = Date.now() + 10_000;
    let healthy = false;
    while (Date.now() < deadline) {
      try {
        const res = await fetch(`${baseUrl}/healthz`);
        if (res.ok) {
          healthy = true;
          break;
        }
      } catch {
        // retry until ready
      }
      await new Promise((r) => setTimeout(r, 100));
    }
    assert(healthy, `bin/roam healthz did not become ready at ${baseUrl}/healthz`);

    const rootRes = await fetch(`${baseUrl}/`);
    const rootHtml = await rootRes.text();
    assert(
      rootRes.ok && rootHtml.includes('id="root"'),
      `bin/roam at ${baseUrl}/ did not serve embedded web PWA (rebuild with \`make build-pwa\` / -tags embedweb). Status=${rootRes.status}`,
    );

    return {
      baseUrl,
      pairUrl,
      workspaceRoot,
      projectDir,
      close,
    };
  } catch (err) {
    await close();
    throw err;
  }
}

async function verifySessionsScenario(
  browser,
  { name, baseUrl, viewport, screenshotPath, expectAgy, expectGrok = false },
) {
  await browser.waitFor(
    `document.querySelector("h1")?.textContent?.trim() === "Sessions" && location.pathname === "/"`,
    `${name}: Sessions heading`,
    15_000,
  );

  const readSelectsExpr = `(() => {
    const findSelectByLabel = (text) => {
      const label = Array.from(document.querySelectorAll("label")).find(
        (l) => l.textContent?.trim() === text,
      );
      if (!label || !label.htmlFor) return null;
      return document.getElementById(label.htmlFor);
    };
    const agentSel = findSelectByLabel("Agent");
    const modelSel = findSelectByLabel("Model");
    if (!agentSel || !modelSel) return null;
    const agentOptions = Array.from(agentSel.options)
      .filter((o) => o.value.trim().length > 0)
      .map((o) => o.textContent.trim());
    const modelOptions = Array.from(modelSel.options)
      .filter((o) => o.value.trim().length > 0)
      .map((o) => o.value.trim());
    return {
      agentDisabled: agentSel.disabled,
      modelDisabled: modelSel.disabled,
      agentOptions,
      modelOptions,
      selectedAgent: agentSel.value,
      selectedModel: modelSel.value,
    };
  })()`;

  const initialSelects = await browser.waitFor(
    `(() => {
      const state = ${readSelectsExpr};
      return state && !state.agentDisabled && !state.modelDisabled && state.agentOptions.length > 0 && state.modelOptions.length > 0 ? state : null;
    })()`,
    `${name}: populated Agent and Model selects`,
    20_000,
  );

  if (expectAgy) {
    assert(
      initialSelects.agentOptions.includes("agy (acp)"),
      `${name}: expected agentOptions to include "agy (acp)", got ${JSON.stringify(initialSelects.agentOptions)}`,
    );
  }

  const rescanCountBefore = browser.responses.filter(
    (r) => r.method === "POST" && r.url.includes("/api/v1/capabilities/rescan"),
  ).length;

  const clickedConnect = await browser.evalJS(`(() => {
    const btn = Array.from(document.querySelectorAll("button")).find(
      (b) => b.textContent?.trim() === "Connect / Scan",
    );
    if (!btn) return false;
    btn.click();
    return true;
  })()`);
  assert(clickedConnect, `${name}: expected "Connect / Scan" button`);

  await browser.waitFor(
    `Boolean(Array.from(document.querySelectorAll("button")).find((b) => b.textContent?.trim() === "Scan again"))`,
    `${name}: Scan again button visible`,
    5_000,
  );

  await browser.evalJS(`(() => {
    const btn = Array.from(document.querySelectorAll("button")).find(
      (b) => b.textContent?.trim() === "Scan again",
    );
    if (!btn) throw new Error("Scan again button missing");
    btn.click();
  })()`);

  const rescanResp = await new Promise((resolve, reject) => {
    const deadline = Date.now() + 45_000;
    const poll = () => {
      const matches = browser.responses.filter(
        (r) => r.method === "POST" && r.url.includes("/api/v1/capabilities/rescan"),
      );
      if (matches.length > rescanCountBefore) {
        resolve(matches[matches.length - 1]);
        return;
      }
      if (Date.now() >= deadline) {
        reject(new Error(`${name}: timed out waiting for POST /api/v1/capabilities/rescan`));
        return;
      }
      setTimeout(poll, 75);
    };
    poll();
  });
  assert(
    rescanResp.status === 200,
    `${name}: expected POST /api/v1/capabilities/rescan status 200, got ${rescanResp.status}`,
  );

  await browser.waitFor(
    `!Array.from(document.querySelectorAll("button")).some((b) => b.textContent?.trim() === "Scan again" || b.textContent?.trim() === "Scanning…")`,
    `${name}: setup card closed after rescan`,
    10_000,
  );

  const selectsAfterRescan = await browser.waitFor(
    `(() => {
      const state = ${readSelectsExpr};
      return state && !state.agentDisabled && !state.modelDisabled && state.agentOptions.length > 0 && state.modelOptions.length > 0 ? state : null;
    })()`,
    `${name}: Agent and Model selects populated after rescan`,
    10_000,
  );

  let grokModels;
  if (expectGrok) {
    assert(
      selectsAfterRescan.agentOptions.includes("grok (pty)"),
      `${name}: expected agentOptions to include "grok (pty)", got ${JSON.stringify(selectsAfterRescan.agentOptions)}`,
    );

    const originalAgent = selectsAfterRescan.selectedAgent;
    await browser.evalJS(`(() => {
      const label = Array.from(document.querySelectorAll("label")).find(
        (l) => l.textContent?.trim() === "Agent",
      );
      const agentSel = label && label.htmlFor ? document.getElementById(label.htmlFor) : null;
      if (!agentSel) throw new Error("Agent select missing");
      const grokOpt = Array.from(agentSel.options).find(
        (o) => o.textContent?.trim() === "grok (pty)" || o.value === "grok",
      );
      if (!grokOpt) throw new Error("grok (pty) option missing");
      const setter = Object.getOwnPropertyDescriptor(window.HTMLSelectElement.prototype, "value").set;
      setter.call(agentSel, grokOpt.value);
      agentSel.dispatchEvent(new Event("change", { bubbles: true }));
    })()`);

    const grokState = await browser.waitFor(
      `(() => {
        const state = ${readSelectsExpr};
        return state && !state.modelDisabled && state.modelOptions.some((m) => m.startsWith("grok-")) ? state : null;
      })()`,
      `${name}: grok models populated after selecting grok (pty)`,
      10_000,
    );
    grokModels = grokState.modelOptions;

    if (originalAgent && originalAgent !== grokState.selectedAgent) {
      await browser.evalJS(`(() => {
        const label = Array.from(document.querySelectorAll("label")).find(
          (l) => l.textContent?.trim() === "Agent",
        );
        const agentSel = label && label.htmlFor ? document.getElementById(label.htmlFor) : null;
        if (!agentSel) throw new Error("Agent select missing");
        const setter = Object.getOwnPropertyDescriptor(window.HTMLSelectElement.prototype, "value").set;
        setter.call(agentSel, ${JSON.stringify(originalAgent)});
        agentSel.dispatchEvent(new Event("change", { bubbles: true }));
      })()`);

      await browser.waitFor(
        `(() => {
          const state = ${readSelectsExpr};
          return state && state.selectedAgent === ${JSON.stringify(originalAgent)} && !state.modelDisabled && state.modelOptions.length > 0 ? state : null;
        })()`,
        `${name}: original agent models restored`,
        10_000,
      );
    }
  }

  const targetModel =
    selectsAfterRescan.modelOptions.length > 1
      ? selectsAfterRescan.modelOptions[1]
      : selectsAfterRescan.modelOptions[0];

  const selectedModel = await browser.evalJS(`(() => {
    const label = Array.from(document.querySelectorAll("label")).find(
      (l) => l.textContent?.trim() === "Model",
    );
    const modelSel = label && label.htmlFor ? document.getElementById(label.htmlFor) : null;
    if (!modelSel) throw new Error("Model select missing");
    const setter = Object.getOwnPropertyDescriptor(window.HTMLSelectElement.prototype, "value").set;
    setter.call(modelSel, ${JSON.stringify(targetModel)});
    modelSel.dispatchEvent(new Event("change", { bubbles: true }));
    return modelSel.value;
  })()`);
  assert(
    selectedModel === targetModel,
    `${name}: expected selected model ${targetModel}, got ${selectedModel}`,
  );

  const alertInfo = await browser.evalJS(`(() => {
    const alerts = Array.from(document.querySelectorAll('[role="alert"]')).map((el) =>
      el.textContent?.trim() ?? "",
    );
    const has404 =
      alerts.some((t) => t.includes("404") || /not found/i.test(t)) ||
      alerts.length > 0;
    return { alerts, has404 };
  })()`);
  assert(
    !alertInfo.has404,
    `${name}: unexpected alert/404 banner: ${JSON.stringify(alertInfo.alerts)}`,
  );

  const overflow = await browser.evalJS(
    `document.documentElement.scrollWidth > window.innerWidth`,
  );
  assert(!overflow, `${name}: horizontal overflow detected`);
  assert(
    browser.consoleErrors.length === 0,
    `${name}: console errors: ${browser.consoleErrors.join("; ")}`,
  );
  assert(
    browser.pageExceptions.length === 0,
    `${name}: page exceptions: ${browser.pageExceptions.join("; ")}`,
  );
  assert(
    browser.failedResponses.length === 0,
    `${name}: failed HTTP responses: ${JSON.stringify(browser.failedResponses)}`,
  );

  await browser.captureScreenshot(screenshotPath);

  return {
    name,
    surface: "web",
    url: `${baseUrl}/`,
    viewport,
    status: "pass",
    h1: "Sessions",
    has404Banner: false,
    consoleErrors: [...browser.consoleErrors],
    pageExceptions: [...browser.pageExceptions],
    agentOptions: selectsAfterRescan.agentOptions,
    modelOptions: selectsAfterRescan.modelOptions,
    ...(grokModels !== undefined ? { grokModels } : {}),
    selectedModel,
    rescanClicked: true,
    rescanStatus: rescanResp.status,
    screenshot: screenshotPath,
  };
}

async function runWebScenarios(browser, evidenceDir, scratchDir) {
  const daemon = await startRealRoamDaemon(scratchDir);
  const expectAgy = hasCommandOnPath("agy");
  const expectGrok = hasCommandOnPath("grok");
  const results = [];

  try {
    // 1. Missing code state on mobile
    browser.resetTrackers();
    await browser.setViewport(390, 844, true);
    await browser.navigate(`${daemon.baseUrl}/pair`);
    const missingText = await browser.waitFor(
      `document.querySelector('[role="alert"]')?.textContent?.trim()`,
      "missing-code alert",
    );
    assert(missingText.includes("Missing pairing code"), `unexpected alert: ${missingText}`);
    const missingOverflow = await browser.evalJS(
      `document.documentElement.scrollWidth > window.innerWidth`,
    );
    assert(!missingOverflow, "web /pair missing-code mobile overflow");
    assert(browser.pageExceptions.length === 0, `page exceptions: ${browser.pageExceptions.join("; ")}`);
    const missingShot = path.join(evidenceDir, "web-pair-missing-code-mobile.png");
    await browser.captureScreenshot(missingShot);
    results.push({
      name: "web-pair-missing-code-mobile",
      surface: "web",
      url: `${daemon.baseUrl}/pair`,
      viewport: { width: 390, height: 844, mobile: true },
      status: "pass",
      alert: missingText,
      screenshot: missingShot,
    });

    // 2. Invalid pairing code error state against real bin/roam daemon
    browser.resetTrackers();
    await browser.setViewport(390, 844, true);
    await browser.navigate(`${daemon.baseUrl}/pair/invalid-code`);
    const errText = await browser.waitFor(
      `(() => {
        const alert = document.querySelector('[role="alert"]');
        const text = alert?.textContent?.trim() ?? "";
        return text && !text.includes("Missing pairing code") ? text : null;
      })()`,
      "invalid-code error alert",
      10_000,
    );
    const badPairResp = await waitForResponse(
      browser,
      (r) => r.method === "POST" && r.url.includes("/api/v1/pair"),
      "POST /api/v1/pair invalid-code response",
      10_000,
    );
    assert(
      badPairResp.status === 400 || badPairResp.status === 401,
      `expected 400 or 401 for invalid-code pair, got ${badPairResp.status}`,
    );
    assert(browser.pageExceptions.length === 0, `page exceptions: ${browser.pageExceptions.join("; ")}`);
    const errShot = path.join(evidenceDir, "web-pair-error-mobile.png");
    await browser.captureScreenshot(errShot);
    results.push({
      name: "web-pair-error-mobile",
      surface: "web",
      url: `${daemon.baseUrl}/pair/invalid-code`,
      viewport: { width: 390, height: 844, mobile: true },
      status: "pass",
      alert: errText,
      pairErrorStatus: badPairResp.status,
      screenshot: errShot,
    });

    // 3. Pair via real /pair/<token> URL -> add real project on Projects tab
    browser.resetTrackers();
    await browser.setViewport(390, 844, true);
    await browser.navigate(daemon.pairUrl);
    const pairedState = await browser.waitFor(
      `(() => {
        const h1 = document.querySelector("h1")?.textContent?.trim();
        return h1 === "Sessions" && location.pathname === "/" ? { h1, body: document.body.innerText } : null;
      })()`,
      "real pairing transition to Sessions",
      15_000,
    );
    assert(pairedState.body.includes("Paired"), "expected Paired status badge after real pairing");

    // Navigate via real click to Projects tab
    await browser.evalJS(
      `Array.from(document.querySelectorAll("nav button")).find((b) => b.textContent.trim() === "Projects").click()`,
    );
    await browser.waitFor(
      `document.querySelector("h1")?.textContent?.trim() === "Projects" && location.pathname === "/projects" && document.body.innerText.includes(${JSON.stringify(daemon.workspaceRoot)})`,
      "Projects tab with configured workspace root",
      10_000,
    );

    // Fill project form with real temp git repo path and submit
    await browser.evalJS(`(() => {
      const findInputByLabel = (text) => {
        const label = Array.from(document.querySelectorAll("label")).find(
          (l) => l.textContent?.trim() === text,
        );
        return label && label.htmlFor ? document.getElementById(label.htmlFor) : null;
      };
      const nameInput = findInputByLabel("Name");
      const pathInput = findInputByLabel("Path");
      if (!nameInput || !pathInput) throw new Error("Project form inputs missing");
      const setter = Object.getOwnPropertyDescriptor(window.HTMLInputElement.prototype, "value").set;
      setter.call(nameInput, "demo-repo");
      nameInput.dispatchEvent(new Event("input", { bubbles: true }));
      setter.call(pathInput, ${JSON.stringify(daemon.projectDir)});
      pathInput.dispatchEvent(new Event("input", { bubbles: true }));
    })()`);

    await browser.evalJS(`(() => {
      const btn = Array.from(document.querySelectorAll('form button[type="submit"]')).find(
        (b) => b.textContent?.includes("Add project"),
      );
      if (!btn) throw new Error("Add project button missing");
      btn.click();
    })()`);

    const createProjResp = await waitForResponse(
      browser,
      (r) => r.method === "POST" && r.url.includes("/api/v1/projects"),
      "POST /api/v1/projects response",
      10_000,
    );
    assert(
      createProjResp.status === 201,
      `expected POST /api/v1/projects status 201, got ${createProjResp.status}`,
    );
    await browser.waitFor(
      `document.querySelector('ul[aria-label="Projects"]')?.textContent?.includes("demo-repo")`,
      "demo-repo listed under Configured projects",
      10_000,
    );

    // 3b. Missing-folder UX & non-git project creation on Projects tab
    const plainNotesDir = path.join(daemon.workspaceRoot, "plain-notes");
    assert(!fs.existsSync(plainNotesDir), `expected ${plainNotesDir} not to exist before test`);
    browser.resetTrackers();

    await browser.evalJS(`(() => {
      const findInputByLabel = (text) => {
        const label = Array.from(document.querySelectorAll("label")).find(
          (l) => l.textContent?.trim() === text,
        );
        return label && label.htmlFor ? document.getElementById(label.htmlFor) : null;
      };
      const nameInput = findInputByLabel("Name");
      const pathInput = findInputByLabel("Path");
      const gitCheckbox = Array.from(document.querySelectorAll('input[type="checkbox"]'))[0];
      if (!nameInput || !pathInput) throw new Error("Project form inputs missing");
      const setter = Object.getOwnPropertyDescriptor(window.HTMLInputElement.prototype, "value").set;
      setter.call(nameInput, "plain-notes");
      nameInput.dispatchEvent(new Event("input", { bubbles: true }));
      setter.call(pathInput, ${JSON.stringify(plainNotesDir)});
      pathInput.dispatchEvent(new Event("input", { bubbles: true }));
      if (gitCheckbox && gitCheckbox.checked) {
        gitCheckbox.click();
      }
    })()`);

    await browser.evalJS(`(() => {
      const btn = Array.from(document.querySelectorAll('form button[type="submit"]')).find(
        (b) => b.textContent?.includes("Add project"),
      );
      if (!btn) throw new Error("Add project button missing");
      btn.click();
    })()`);

    const missingDirResp = await waitForResponse(
      browser,
      (r) => r.method === "POST" && r.url.includes("/api/v1/projects"),
      "POST /api/v1/projects missing-dir 404 response",
      10_000,
    );
    assert(
      missingDirResp.status === 404,
      `expected POST /api/v1/projects status 404 for missing dir, got ${missingDirResp.status}`,
    );

    await browser.waitFor(
      `Boolean(document.querySelector('[role="alert"]') && Array.from(document.querySelectorAll("button")).find((b) => b.textContent?.trim() === "Create folder & add project"))`,
      "missing-folder alert and Create folder & add project button",
      10_000,
    );
    const listedBeforeConfirm = await browser.evalJS(
      `Boolean(document.querySelector('ul[aria-label="Projects"]')?.textContent?.includes("plain-notes"))`,
    );
    assert(!listedBeforeConfirm, "plain-notes must not be created before user confirms");
    assert(!fs.existsSync(plainNotesDir), "plain-notes directory must not exist on disk before user confirms");

    const projectPostsBeforeConfirm = browser.responses.filter(
      (r) => r.method === "POST" && r.url.includes("/api/v1/projects"),
    ).length;

    await browser.evalJS(`(() => {
      const btn = Array.from(document.querySelectorAll("button")).find(
        (b) => b.textContent?.trim() === "Create folder & add project",
      );
      if (!btn) throw new Error("Create folder & add project button missing");
      btn.click();
    })()`);

    const createNonGitResp = await new Promise((resolve, reject) => {
      const deadline = Date.now() + 10_000;
      const poll = () => {
        const matches = browser.responses.filter(
          (r) => r.method === "POST" && r.url.includes("/api/v1/projects"),
        );
        if (matches.length > projectPostsBeforeConfirm) {
          resolve(matches[matches.length - 1]);
          return;
        }
        if (Date.now() >= deadline) {
          reject(new Error("Timed out waiting for POST /api/v1/projects create_dir=true response"));
          return;
        }
        setTimeout(poll, 75);
      };
      poll();
    });
    assert(
      createNonGitResp.status === 201,
      `expected POST /api/v1/projects create_dir=true status 201, got ${createNonGitResp.status}`,
    );

    await browser.waitFor(
      `document.querySelector('ul[aria-label="Projects"]')?.textContent?.includes("plain-notes")`,
      "plain-notes listed under Configured projects after creation",
      10_000,
    );
    assert(fs.existsSync(plainNotesDir), `expected ${plainNotesDir} to be created on disk`);
    assert(
      !fs.existsSync(path.join(plainNotesDir, ".git")),
      `expected ${plainNotesDir} to be a plain non-git folder without .git`,
    );
    assert(browser.pageExceptions.length === 0, `page exceptions: ${browser.pageExceptions.join("; ")}`);

    const missingDirFlow = {
      path: plainNotesDir,
      rejectedStatus: missingDirResp.status,
      createdNonGitProject: true,
    };
    const projectsShot = path.join(evidenceDir, "web-projects-mobile.png");
    await browser.captureScreenshot(projectsShot);
    results.push({
      name: "web-projects-missing-dir-mobile",
      surface: "web",
      url: `${daemon.baseUrl}/projects`,
      viewport: { width: 390, height: 844, mobile: true },
      status: "pass",
      h1: "Projects",
      missingDirFlow,
      screenshot: projectsShot,
    });

    // 4. Navigate back to Sessions on mobile, verify populated selects, rescan, select model
    browser.resetTrackers();
    await browser.evalJS(
      `Array.from(document.querySelectorAll("nav button")).find((b) => b.textContent.trim() === "Sessions").click()`,
    );
    results.push(
      await verifySessionsScenario(browser, {
        name: "web-sessions-mobile",
        baseUrl: daemon.baseUrl,
        viewport: { width: 390, height: 844, mobile: true },
        screenshotPath: path.join(evidenceDir, "web-sessions-mobile.png"),
        expectAgy,
        expectGrok,
      }),
    );

    // 5. Navigate to Device tab on mobile
    browser.resetTrackers();
    await browser.evalJS(
      `Array.from(document.querySelectorAll("nav button")).find((b) => b.textContent.trim() === "Device").click()`,
    );
    const deviceState = await browser.waitFor(
      `(() => {
        const h1 = document.querySelector("h1")?.textContent?.trim();
        const dds = Array.from(document.querySelectorAll("dd")).map((el) => el.textContent?.trim() ?? "");
        return h1 === "Device" && location.pathname === "/device" && dds.length >= 2
          ? { h1, path: location.pathname, dds }
          : null;
      })()`,
      "Device tab navigation",
      10_000,
    );
    assert(
      deviceState.dds.every((v) => v.length > 0),
      `expected non-empty device details, got ${JSON.stringify(deviceState.dds)}`,
    );
    assert(browser.consoleErrors.length === 0, `console errors: ${browser.consoleErrors.join("; ")}`);
    assert(browser.pageExceptions.length === 0, `page exceptions: ${browser.pageExceptions.join("; ")}`);
    assert(browser.failedResponses.length === 0, `failed HTTP responses: ${JSON.stringify(browser.failedResponses)}`);
    const deviceMobileShot = path.join(evidenceDir, "web-device-mobile.png");
    await browser.captureScreenshot(deviceMobileShot);
    results.push({
      name: "web-device-mobile",
      surface: "web",
      url: `${daemon.baseUrl}/device`,
      viewport: { width: 390, height: 844, mobile: true },
      status: "pass",
      h1: deviceState.h1,
      screenshot: deviceMobileShot,
    });

    // 6. Desktop sidebar layout check on Sessions, verify populated selects, rescan, select model
    browser.resetTrackers();
    await browser.setViewport(1280, 800, false);
    await browser.evalJS(
      `Array.from(document.querySelectorAll("nav button")).find((b) => b.textContent.trim() === "Sessions").click()`,
    );
    results.push(
      await verifySessionsScenario(browser, {
        name: "web-sessions-desktop",
        baseUrl: daemon.baseUrl,
        viewport: { width: 1280, height: 800, mobile: false },
        screenshotPath: path.join(evidenceDir, "web-sessions-desktop.png"),
        expectAgy,
        expectGrok,
      }),
    );

    // 7. Start a real session on the plain non-git project ("plain-notes")
    browser.resetTrackers();
    await browser.evalJS(`(() => {
      const label = Array.from(document.querySelectorAll("label")).find(
        (l) => l.textContent?.trim() === "Project",
      );
      const projectSel = label && label.htmlFor ? document.getElementById(label.htmlFor) : null;
      if (!projectSel) throw new Error("Project select missing");
      const plainOpt = Array.from(projectSel.options).find(
        (o) => o.textContent?.trim() === "plain-notes",
      );
      if (!plainOpt) throw new Error("plain-notes option missing from Project select");
      const setter = Object.getOwnPropertyDescriptor(window.HTMLSelectElement.prototype, "value").set;
      setter.call(projectSel, plainOpt.value);
      projectSel.dispatchEvent(new Event("change", { bubbles: true }));
    })()`);

    await browser.evalJS(`(() => {
      const btn = Array.from(document.querySelectorAll('form button[type="submit"]')).find(
        (b) => b.textContent?.trim() === "Start session",
      );
      if (!btn) throw new Error("Start session button missing");
      if (btn.disabled) throw new Error("Start session button is disabled");
      btn.click();
    })()`);

    const createSessionResp = await waitForResponse(
      browser,
      (r) => r.method === "POST" && r.url.includes("/api/v1/sessions"),
      "POST /api/v1/sessions for non-git project",
      15_000,
    );
    assert(
      createSessionResp.status === 201,
      `expected POST /api/v1/sessions status 201 for non-git project, got ${createSessionResp.status}`,
    );

    await new Promise((r) => setTimeout(r, 300));
    const nonGitAlerts = await browser.evalJS(`Array.from(document.querySelectorAll('[role="alert"]')).map((el) => el.textContent?.trim() ?? "")`);
    assert(
      nonGitAlerts.length === 0,
      `web-nongit-session-desktop: unexpected alert after starting non-git session: ${JSON.stringify(nonGitAlerts)}`,
    );
    assert(browser.consoleErrors.length === 0, `web-nongit-session-desktop: console errors: ${browser.consoleErrors.join("; ")}`);
    assert(browser.pageExceptions.length === 0, `web-nongit-session-desktop: page exceptions: ${browser.pageExceptions.join("; ")}`);
    assert(browser.failedResponses.length === 0, `web-nongit-session-desktop: failed HTTP responses: ${JSON.stringify(browser.failedResponses)}`);

    const nonGitSessionShot = path.join(evidenceDir, "web-nongit-session-desktop.png");
    await browser.captureScreenshot(nonGitSessionShot);
    results.push({
      name: "web-nongit-session-desktop",
      surface: "web",
      url: `${daemon.baseUrl}/`,
      viewport: { width: 1280, height: 800, mobile: false },
      status: "pass",
      h1: "Sessions",
      nonGitSessionStarted: true,
      sessionCreateStatus: createSessionResp.status,
      screenshot: nonGitSessionShot,
    });
  } finally {
    await daemon.close();
  }
  return results;
}

async function main() {
  const opts = parseArgs(process.argv.slice(2));
  const evidenceDir = path.resolve(opts.evidenceDir);
  const scratchDir = opts.scratchDir
    ? path.resolve(opts.scratchDir)
    : fs.mkdtempSync(path.join(os.tmpdir(), "roam-ui-e2e-"));
  const profileDir = path.join(scratchDir, "chrome-profile");

  fs.mkdirSync(evidenceDir, { recursive: true });
  const browser = await launchBrowser(profileDir);
  const scenarios = [];
  try {
    if (opts.target === "site" || opts.target === "all") {
      scenarios.push(...(await runSiteScenarios(browser, evidenceDir)));
    }
    if (opts.target === "web" || opts.target === "all") {
      scenarios.push(...(await runWebScenarios(browser, evidenceDir, scratchDir)));
    }
  } finally {
    await browser.close();
    if (!opts.scratchDir) {
      fs.rmSync(scratchDir, { recursive: true, force: true });
    }
  }

  const reportPath = path.join(evidenceDir, "ui-report.json");
  const reportPayload = {
    timestamp: new Date().toISOString(),
    target: opts.target,
    ...(opts.target === "web" || opts.target === "all" ? { backendMode: "real-daemon" } : {}),
    passed: scenarios.length,
    scenarios,
  };
  fs.writeFileSync(reportPath, JSON.stringify(reportPayload, null, 2));

  for (const s of scenarios) {
    console.log(`[PASS] ${s.name} (${s.viewport.width}x${s.viewport.height}) -> ${s.screenshot}`);
  }
  console.log(`UI E2E report written to ${reportPath} (${scenarios.length} scenarios passed)`);
}

main().catch((err) => {
  console.error(`[FAIL] ${err.stack ?? err.message ?? err}`);
  process.exit(1);
});
