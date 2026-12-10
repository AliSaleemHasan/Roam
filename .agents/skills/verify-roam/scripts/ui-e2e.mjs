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
    "--window-size=1440,900",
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
  const wsUrls = new Map();
  const wsFrames = [];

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
  cdp.on("Network.webSocketCreated", (params) => {
    if (params.requestId) {
      wsUrls.set(params.requestId, params.url ?? "");
    }
  });
  cdp.on("Network.webSocketFrameReceived", (params) => {
    const requestId = params.requestId ?? "";
    wsFrames.push({
      requestId,
      url: wsUrls.get(requestId) ?? "",
      opcode: params.response?.opcode,
      payload: params.response?.payloadData ?? "",
    });
  });

  function resetTrackers() {
    consoleErrors.length = 0;
    pageExceptions.length = 0;
    requests.length = 0;
    responses.length = 0;
    failedResponses.length = 0;
    requestMethods.clear();
    wsUrls.clear();
    wsFrames.length = 0;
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
    wsUrls,
    wsFrames,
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

  const daemonPath = [
    "/home/ash/.local/go/bin",
    "/home/ash/.grok/bin",
    "/home/ash/.local/bin",
    process.env.PATH ?? "",
  ].join(":");
  const proc = spawn(
    binPath,
    ["up", "--lan", "--addr", "127.0.0.1:0", "--owner", "e2e@roam.local", "--config-dir", configDir],
    {
      cwd: REPO_ROOT,
      env: {
        ...process.env,
        PATH: daemonPath,
        TERM: process.env.TERM && process.env.TERM !== "dumb" ? process.env.TERM : "xterm-256color",
      },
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
      logs() {
        return {
          stdout: stdoutBuf.slice(-4000),
          stderr: stderrBuf.slice(-4000),
        };
      },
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
    `(() => {
      const menu = Array.from(document.querySelectorAll("button")).some(
        (node) => node.getAttribute("aria-label") === "Menu" && !node.closest("dialog") && !node.closest("nav"),
      );
      const heading = document.querySelector("#section-heading")?.textContent?.trim() ?? "";
      const onSessions = heading === "Sessions" && location.pathname === "/";
      return menu && !document.querySelector("nav") && (onSessions || heading === "Projects" || heading === "Device" || heading === "")
        ? true
        : null;
    })()`,
    `${name}: Sessions menu`,
    15_000,
  );

  // The start form lives in the create dialog, opened from the Welcome menu.
  await ensureStartForm(browser);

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
    const dialog = document.querySelector('dialog[open][aria-label="Create or update session"]');
    const btn = dialog && Array.from(dialog.querySelectorAll("button")).find(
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
  await closeTopDialog(browser);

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

const DESKTOP_VIEWPORT = { width: 1440, height: 900, mobile: false };
const MOBILE_VIEWPORT = { width: 390, height: 844, mobile: true };
const GROK_REPLY_MARKERS = ["Waiting for response", "Worked for", "Responding", "Thinking", "Thought"];

function sleep(ms) {
  return new Promise((resolve) => setTimeout(resolve, ms));
}

function countResponses(browser, predicate) {
  return browser.responses.filter(predicate).length;
}

async function waitForNewResponse(browser, predicate, previousCount, label, timeoutMs) {
  const deadline = Date.now() + timeoutMs;
  while (Date.now() < deadline) {
    const matches = browser.responses.filter(predicate);
    if (matches.length > previousCount) {
      return matches[matches.length - 1];
    }
    await sleep(75);
  }
  throw new Error(`Timed out waiting for ${label}`);
}

function visibleTerminalText(raw) {
  return String(raw)
    .replace(/\u001b\[[0-?]*[ -/]*[@-~]/g, "")
    .replace(/\u001b\][^\u0007\u001b]*(?:\u0007|\u001b\\)/g, "")
    .replace(/\u001b/g, "");
}

function roamWsPayload(browser, startIndex) {
  return browser.wsFrames
    .slice(startIndex)
    .filter((frame) => {
      const url = frame.url || browser.wsUrls.get(frame.requestId) || "";
      if (url.includes("/ws")) {
        return true;
      }
      return url.length === 0 && String(frame.payload).includes("session_id");
    })
    .map((frame) => frame.payload)
    .join("\n");
}

async function pageAlerts(browser) {
  return browser.evalJS(
    `Array.from(document.querySelectorAll('[role="alert"]')).map((el) => el.textContent?.trim() ?? "").filter((text) => text.length > 0)`,
  );
}

function sessionsSurfaceReady() {
  return `(() => {
    const sessionMenu = Array.from(document.querySelectorAll("button")).some((node) => {
      const namedMenu = node.getAttribute("aria-label") === "Menu" || node.textContent?.trim() === "Sessions";
      return namedMenu && node.hasAttribute("aria-expanded") && !node.closest("nav");
    });
    if (sessionMenu) return true;
    return document.querySelector("h1")?.textContent?.trim() === "Sessions";
  })()`;
}

function startFormLabelSource(labelText) {
  return `const createDialog = document.querySelector('dialog[open][aria-label="Create or update session"]');
    const root = createDialog || document;
    const label = Array.from(root.querySelectorAll("label")).find((node) => {
      if ((node.textContent?.trim() ?? "") !== ${JSON.stringify(labelText)}) return false;
      if (createDialog) return node.closest('dialog[aria-label="Create or update session"]') === createDialog;
      return !node.closest("dialog");
    });`;
}

async function closeTopDialog(browser) {
  return browser.evalJS(`(() => {
    const dialogs = Array.from(document.querySelectorAll("dialog[open]"));
    const dialog = dialogs[dialogs.length - 1];
    if (!dialog) return false;
    const button = Array.from(dialog.querySelectorAll("button")).find(
      (node) => node.textContent?.trim() === "Close",
    );
    if (button) button.click();
    else dialog.close();
    return true;
  })()`);
}

async function dismissBlockingDialogs(browser) {
  for (let attempt = 0; attempt < 4; attempt += 1) {
    const closed = await browser.evalJS(`(() => {
      const dialog = Array.from(document.querySelectorAll("dialog[open]")).find(
        (node) => node.getAttribute("aria-label") !== "Sessions",
      );
      if (!dialog) return false;
      const button = Array.from(dialog.querySelectorAll("button")).find(
        (node) => node.textContent?.trim() === "Close",
      );
      if (button) button.click();
      else dialog.close();
      return true;
    })()`);
    if (!closed) {
      return;
    }
    await sleep(50);
  }
}

async function selectLabeledOption(browser, labelText, optionText) {
  return browser.evalJS(`(() => {
    ${startFormLabelSource(labelText)}
    const select = label && label.htmlFor ? document.getElementById(label.htmlFor) : null;
    if (!select) throw new Error("select missing for " + ${JSON.stringify(labelText)});
    const option = Array.from(select.options).find(
      (item) => item.textContent?.trim() === ${JSON.stringify(optionText)} || item.value === ${JSON.stringify(optionText)},
    );
    if (!option) {
      throw new Error(
        "option " + ${JSON.stringify(optionText)} + " missing; have " +
        Array.from(select.options).map((item) => item.textContent?.trim() ?? "").join(" | "),
      );
    }
    const setter = Object.getOwnPropertyDescriptor(window.HTMLSelectElement.prototype, "value").set;
    setter.call(select, option.value);
    select.dispatchEvent(new Event("change", { bubbles: true }));
    return select.value;
  })()`);
}

async function clickNamedButton(browser, label) {
  const clicked = await browser.evalJS(`(() => {
    const button = Array.from(document.querySelectorAll("button")).find(
      (node) => node.textContent?.trim() === ${JSON.stringify(label)} && !node.disabled,
    );
    if (!button) return false;
    button.click();
    return true;
  })()`);
  assert(clicked, `expected an enabled "${label}" button`);
}

async function openSessionsMenu(browser) {
  const opened = await browser.evalJS(`(() => {
    const dialog = document.querySelector('dialog[open][aria-label="Sessions"]');
    if (dialog) return "open";
    const menu = Array.from(document.querySelectorAll("button")).find(
      (node) => node.getAttribute("aria-label") === "Menu" && !node.closest("dialog"),
    );
    if (!menu) return "missing-menu";
    menu.click();
    return document.querySelector('dialog[open][aria-label="Sessions"]') ? "open" : "opening";
  })()`);
  assert(opened !== "missing-menu", "Sessions menu trigger is missing");
  if (opened !== "open") {
    await browser.waitFor(
      `Boolean(document.querySelector('dialog[open][aria-label="Sessions"]'))`,
      "Sessions dialog",
      5_000,
    );
  }
}

async function openCreateSessionDialog(browser) {
  const state = await browser.evalJS(`(() => {
    if (document.querySelector('dialog[open][aria-label="Create or update session"]')) return "open";
    const menuDialog = document.querySelector('dialog[open][aria-label="Sessions"]');
    if (!menuDialog) return "closed";
    const key = Array.from(menuDialog.querySelectorAll("button")).find(
      (node) => node.textContent?.trim() === "Create or update session",
    );
    if (!key) return "missing-key";
    key.click();
    return "opening";
  })()`);
  assert(state !== "missing-key", "Create or update session key is missing from the Welcome menu");
  if (state === "closed") {
    await openSessionsMenu(browser);
    const clicked = await browser.evalJS(`(() => {
      const dialog = document.querySelector('dialog[open][aria-label="Sessions"]');
      const key = dialog && Array.from(dialog.querySelectorAll("button")).find(
        (node) => node.textContent?.trim() === "Create or update session",
      );
      if (!key) return false;
      key.click();
      return true;
    })()`);
    assert(clicked, "Create or update session key is missing from the Welcome menu");
  }
  if (state !== "open") {
    await browser.waitFor(
      `Boolean(document.querySelector('dialog[open][aria-label="Create or update session"]'))`,
      "Create or update session dialog",
      5_000,
    );
  }
}

async function clickMenuAction(browser, label) {
  if (label === "Diff" || label === "Stop") {
    const clicked = await browser.evalJS(`(() => {
      const button = Array.from(document.querySelectorAll("button")).find(
        (node) =>
          node.textContent?.trim() === ${JSON.stringify(label)} &&
          !node.disabled &&
          !node.closest("dialog"),
      );
      if (!button) return "missing-action";
      button.click();
      return "clicked";
    })()`);
    assert(clicked === "clicked", `expected "${label}" on the open conversation, got ${clicked}`);
    return;
  }
  if (label === "Switch Model") {
    await openCreateSessionDialog(browser);
    const clicked = await browser.evalJS(`(() => {
      const dialog = document.querySelector('dialog[open][aria-label="Create or update session"]');
      const button = dialog && Array.from(dialog.querySelectorAll("button")).find(
        (node) => node.textContent?.trim() === "Switch Model" && !node.disabled,
      );
      if (!button) return false;
      button.click();
      return true;
    })()`);
    assert(clicked, "expected Switch Model inside Create or update session");
    return;
  }
  const clicked = await browser.evalJS(`(() => {
    const menu = Array.from(document.querySelectorAll("button")).find(
      (node) => node.getAttribute("aria-label") === "Menu" && !node.closest("dialog"),
    );
    if (!menu) return "missing-menu";
    if (menu.getAttribute("aria-expanded") !== "true") menu.click();
    const dialog = document.querySelector('dialog[open][aria-label="Sessions"]');
    if (!dialog) return "missing-dialog";
    const button = Array.from(dialog.querySelectorAll("button")).find(
      (node) => node.textContent?.trim() === ${JSON.stringify(label)} && !node.disabled,
    );
    if (!button) return "missing-action";
    button.click();
    return "clicked";
  })()`);
  assert(clicked === "clicked", `expected "${label}" inside the Sessions menu, got ${clicked}`);
}

async function clickNav(browser, label) {
  await dismissBlockingDialogs(browser);
  const clicked = await browser.evalJS(`(() => {
    const navButton = Array.from(document.querySelectorAll("nav button")).find(
      (node) => node.textContent?.trim() === ${JSON.stringify(label)},
    );
    if (navButton) {
      navButton.click();
      return "nav";
    }
    const pageHeading = document.querySelector("#section-heading")?.textContent?.trim() ?? "";
    const onSessionsHome =
      ${JSON.stringify(label)} === "Sessions" &&
      (pageHeading === "Sessions" || (pageHeading === "" && location.pathname === "/"));
    if (onSessionsHome) return "already-sessions";
    const menu = Array.from(document.querySelectorAll("button")).find(
      (node) => node.getAttribute("aria-label") === "Menu" && !node.closest("dialog") && !node.closest("nav"),
    );
    if (!menu) return "missing";
    if (menu.getAttribute("aria-expanded") !== "true") menu.click();
    const dialog = document.querySelector('dialog[open][aria-label="Sessions"]');
    if (!dialog) return "missing-dialog";
    if (${JSON.stringify(label)} === "Sessions") {
      const row = dialog.querySelector('ul[aria-label="Sessions"] button');
      if (row) {
        row.click();
        return "session";
      }
      history.pushState({}, "", "/");
      window.dispatchEvent(new PopStateEvent("popstate"));
      const close = Array.from(dialog.querySelectorAll("button")).find(
        (node) => node.textContent?.trim() === "Close",
      );
      close?.click();
      return "path";
    }
    const menuLabel = ${JSON.stringify(label)} === "Projects" ? "Create project" : ${JSON.stringify(label)};
    const choice = Array.from(dialog.querySelectorAll("button")).find(
      (node) => node.textContent?.trim() === menuLabel,
    );
    if (!choice) return "missing-choice";
    choice.click();
    return "menu";
  })()`);
  assert(
    clicked === "nav" ||
      clicked === "menu" ||
      clicked === "already-sessions" ||
      clicked === "session" ||
      clicked === "path",
    `expected nav button "${label}", got ${clicked}`,
  );
}

async function readTerminal(browser) {
  return browser.evalJS(`(() => {
    const terminal = document.querySelector('[aria-label="Terminal"]');
    if (!terminal) return null;
    const pre = terminal.querySelector("pre")?.textContent ?? "";
    const rows = terminal.querySelector(".xterm-rows")?.innerText ?? "";
    return {
      xterm: Boolean(terminal.querySelector(".xterm")),
      text: pre + rows,
    };
  })()`);
}

async function fillVoiceComposer(browser, prompt) {
  const value = await browser.evalJS(`(() => {
    const form = Array.from(document.querySelectorAll("form")).find((candidate) =>
      Array.from(candidate.querySelectorAll("button")).some((button) => {
        const label = button.textContent?.trim() ?? "";
        return label === "Send" || label === "Sending…";
      }),
    );
    if (!form) throw new Error("VoiceInputBar form missing");
    const textarea = form.querySelector("textarea");
    if (!textarea) throw new Error("VoiceInputBar composer missing");
    const setter = Object.getOwnPropertyDescriptor(window.HTMLTextAreaElement.prototype, "value").set;
    setter.call(textarea, ${JSON.stringify(prompt)});
    textarea.dispatchEvent(new Event("input", { bubbles: true }));
    return textarea.value;
  })()`);
  assert(value === prompt, `composer did not accept the prompt (got ${JSON.stringify(value)})`);
}

async function voiceComposerValue(browser) {
  return browser.evalJS(`(() => {
    const form = Array.from(document.querySelectorAll("form")).find((candidate) =>
      Array.from(candidate.querySelectorAll("button")).some((button) => {
        const label = button.textContent?.trim() ?? "";
        return label === "Send" || label === "Sending…";
      }),
    );
    return form?.querySelector("textarea")?.value ?? null;
  })()`);
}

async function clickVoiceSend(browser) {
  const clicked = await browser.evalJS(`(() => {
    const form = Array.from(document.querySelectorAll("form")).find((candidate) =>
      Array.from(candidate.querySelectorAll("button")).some((button) => {
        const label = button.textContent?.trim() ?? "";
        return label === "Send" || label === "Sending…";
      }),
    );
    const button = form?.querySelector('button[type="submit"]');
    if (!button || button.disabled) return false;
    button.click();
    return true;
  })()`);
  assert(clicked, "VoiceInputBar Send button was missing or disabled");
}

async function clickAllows(browser) {
  return browser.evalJS(`(() => {
    const buttons = Array.from(document.querySelectorAll("button")).filter(
      (button) => button.textContent?.trim() === "Allow" && !button.disabled,
    );
    for (const button of buttons) button.click();
    return buttons.length;
  })()`);
}

async function activeSessionLine(browser) {
  const urls = [...browser.wsUrls.values()];
  for (let index = urls.length - 1; index >= 0; index -= 1) {
    const raw = urls[index];
    if (typeof raw !== "string" || raw.length === 0) {
      continue;
    }
    try {
      const id = new URL(raw).searchParams.get("session_id");
      if (id) {
        return { id, status: "", line: id };
      }
    } catch {
      // A socket URL that is not absolute does not name a session.
    }
  }
  return null;
}

async function ensureStartForm(browser) {
  await openCreateSessionDialog(browser);
  await browser.waitFor(
    `(() => {
      ${startFormLabelSource("Project")}
      return Boolean(label);
    })()`,
    "Create or update session form",
    5_000,
  );
}

async function startNamedSession(browser, { project, agentLabel, modelPrefix, timeoutMs }) {
  await ensureStartForm(browser);
  await selectLabeledOption(browser, "Project", project);
  await selectLabeledOption(browser, "Agent", agentLabel);
  await browser.waitFor(
    `(() => {
      ${startFormLabelSource("Model")}
      const select = label && label.htmlFor ? document.getElementById(label.htmlFor) : null;
      if (!select || select.disabled) return null;
      const models = Array.from(select.options).map((option) => option.value).filter((value) => value.length > 0);
      if (models.length === 0) return null;
      if (${JSON.stringify(modelPrefix)} && !models.some((model) => model.startsWith(${JSON.stringify(modelPrefix)}))) return null;
      return models;
    })()`,
    `${agentLabel} models`,
    15_000,
  );
  const before = countResponses(browser, isSessionCreate);
  await clickNamedButton(browser, "Start session");
  const created = await waitForNewResponse(
    browser,
    isSessionCreate,
    before,
    `POST /api/v1/sessions for ${agentLabel}`,
    timeoutMs,
  );
  return created;
}

function isSessionCreate(response) {
  if (response.method !== "POST") return false;
  let pathname = "";
  try {
    pathname = new URL(response.url).pathname;
  } catch {
    return false;
  }
  return pathname === "/api/v1/sessions";
}

async function runLiveMvpScenario(browser, evidenceDir, daemon) {
  assert(fs.existsSync("/home/ash/.grok/bin/grok"), "real grok binary missing at /home/ash/.grok/bin/grok");
  assert(fs.existsSync("/home/ash/.local/bin/agy"), "real agy binary missing at /home/ash/.local/bin/agy");

  browser.resetTrackers();
  await browser.setViewport(DESKTOP_VIEWPORT.width, DESKTOP_VIEWPORT.height, false);
  await clickNav(browser, "Sessions");
  await browser.waitFor(
    sessionsSurfaceReady(),
    "Sessions heading before live agents",
    10_000,
  );

  const grokFramesBefore = browser.wsFrames.length;
  const grokCreate = await startNamedSession(browser, {
    project: "demo-repo",
    agentLabel: "grok (pty)",
    modelPrefix: "grok-",
    timeoutMs: 30_000,
  });
  assert(
    grokCreate.status === 201,
    `expected grok session 201, got ${grokCreate.status}; alerts=${JSON.stringify(await pageAlerts(browser))} logs=${JSON.stringify(daemon.logs())}`,
  );

  const grokReadyDeadline = Date.now() + 25_000;
  let grokTerminal = null;
  while (Date.now() < grokReadyDeadline) {
    grokTerminal = await readTerminal(browser);
    const headingIsGrok = await browser.evalJS(
      `Array.from(document.querySelectorAll("button")).some((node) => node.getAttribute("aria-current") === "true" && (node.textContent ?? "").toLowerCase().includes("grok"))`,
    );
    const payload = visibleTerminalText(roamWsPayload(browser, grokFramesBefore));
    const screen = visibleTerminalText(grokTerminal?.text ?? "");
    if (headingIsGrok && grokTerminal?.xterm && screen.includes("Grok Build") && payload.includes("Grok Build")) {
      break;
    }
    await sleep(100);
  }
  const grokScreen = visibleTerminalText(grokTerminal?.text ?? "");
  const grokPayload = visibleTerminalText(roamWsPayload(browser, grokFramesBefore));
  assert(grokTerminal?.xterm, "grok output did not mount in the xterm.js TerminalView");
  assert(grokScreen.includes("Grok Build"), `xterm did not render a Grok Build frame: ${grokScreen.slice(0, 400)}`);
  assert(
    grokPayload.includes("Grok Build"),
    `no /ws frame carried the Grok Build frame: ${grokPayload.slice(0, 400)}`,
  );

  await browser.evalJS(`document.querySelector('[aria-label="Terminal"]')?.scrollIntoView({ block: "center" })`);
  await sleep(150);
  const grokDesktopShot = path.join(evidenceDir, "web-grok-terminal-desktop.png");
  await browser.captureScreenshot(grokDesktopShot);
  await browser.setViewport(MOBILE_VIEWPORT.width, MOBILE_VIEWPORT.height, true);
  await browser.evalJS(`document.querySelector('[aria-label="Terminal"]')?.scrollIntoView({ block: "center" })`);
  await sleep(150);
  const grokMobileOverflow = await browser.evalJS(`document.documentElement.scrollWidth > window.innerWidth`);
  assert(!grokMobileOverflow, "grok terminal mobile horizontal overflow");
  const grokMobileShot = path.join(evidenceDir, "web-grok-terminal-mobile.png");
  await browser.captureScreenshot(grokMobileShot);
  await browser.setViewport(DESKTOP_VIEWPORT.width, DESKTOP_VIEWPORT.height, false);

  const grokPrompt = "ping from roam";
  await fillVoiceComposer(browser, grokPrompt);
  const grokReplyFrames = browser.wsFrames.length;
  await clickVoiceSend(browser);
  const composerClearedDeadline = Date.now() + 20_000;
  let composerCleared = false;
  while (Date.now() < composerClearedDeadline) {
    if ((await voiceComposerValue(browser)) === "") {
      composerCleared = true;
      break;
    }
    await sleep(75);
  }
  assert(
    composerCleared,
    `VoiceInputBar composer did not clear after sending to grok; alerts=${JSON.stringify(await pageAlerts(browser))}`,
  );

  const grokReplyDeadline = Date.now() + 35_000;
  let grokReply = "";
  while (Date.now() < grokReplyDeadline) {
    await clickAllows(browser);
    const screen = visibleTerminalText((await readTerminal(browser))?.text ?? "");
    const payload = visibleTerminalText(roamWsPayload(browser, grokReplyFrames));
    grokReply = `${screen}\n${payload}`;
    if (GROK_REPLY_MARKERS.some((marker) => grokReply.includes(marker))) {
      break;
    }
    await sleep(150);
  }
  assert(
    GROK_REPLY_MARKERS.some((marker) => grokReply.includes(marker)),
    `grok did not stream a reply over /ws into the terminal: ${grokReply.slice(-500)}`,
  );
  await browser.evalJS(`document.querySelector('[aria-label="Terminal"]')?.scrollIntoView({ block: "center" })`);
  await sleep(150);
  const grokReplyShot = path.join(evidenceDir, "web-grok-reply-desktop.png");
  await browser.captureScreenshot(grokReplyShot);

  const agyFramesBefore = browser.wsFrames.length;
  const agyCreate = await startNamedSession(browser, {
    project: "demo-repo",
    agentLabel: "agy (acp)",
    modelPrefix: "",
    timeoutMs: 60_000,
  });
  assert(
    agyCreate.status === 201,
    `expected agy session 201, got ${agyCreate.status}; alerts=${JSON.stringify(await pageAlerts(browser))} logs=${JSON.stringify(daemon.logs())}`,
  );
  await browser.waitFor(
    `Array.from(document.querySelectorAll("button")).some((node) => node.getAttribute("aria-current") === "true" && (node.textContent ?? "").includes("agy")) && Boolean(document.querySelector('[aria-label="Press to speak"]'))`,
    "active agy session",
    15_000,
  );

  const agyPrompt = "Reply with only the word hi. Do not use tools.";
  await fillVoiceComposer(browser, agyPrompt);
  const agyStreamFrames = browser.wsFrames.length;
  await clickVoiceSend(browser);
  const agyDeadline = Date.now() + 90_000;
  let agyCleared = false;
  let agyStream = "";
  while (Date.now() < agyDeadline) {
    await clickAllows(browser);
    if ((await voiceComposerValue(browser)) === "") {
      agyCleared = true;
    }
    agyStream = roamWsPayload(browser, agyStreamFrames);
    const chunked = agyStream.includes("event.chunk") && /"text"\s*:\s*"/.test(agyStream);
    if (agyCleared && chunked) {
      break;
    }
    await sleep(200);
  }
  assert(
    agyCleared,
    `VoiceInputBar composer did not clear after sending to agy; alerts=${JSON.stringify(await pageAlerts(browser))}`,
  );
  assert(
    agyStream.includes("event.chunk") && /"text"\s*:\s*"/.test(agyStream),
    `agy did not stream a chunk over /ws: ${agyStream.slice(-500)}`,
  );
  await browser.evalJS(`document.querySelector('[aria-label="Session stream"]')?.scrollIntoView({ block: "center" })`);
  await sleep(150);
  const agyDesktopShot = path.join(evidenceDir, "web-agy-stream-desktop.png");
  await browser.captureScreenshot(agyDesktopShot);
  await browser.setViewport(MOBILE_VIEWPORT.width, MOBILE_VIEWPORT.height, true);
  await browser.evalJS(`document.querySelector('[aria-label="Session stream"]')?.scrollIntoView({ block: "center" })`);
  await sleep(150);
  const agyMobileOverflow = await browser.evalJS(`document.documentElement.scrollWidth > window.innerWidth`);
  assert(!agyMobileOverflow, "agy stream mobile horizontal overflow");
  const agyMobileShot = path.join(evidenceDir, "web-agy-stream-mobile.png");
  await browser.captureScreenshot(agyMobileShot);
  await browser.setViewport(DESKTOP_VIEWPORT.width, DESKTOP_VIEWPORT.height, false);

  await browser.evalJS(`document.querySelector("button") && Array.from(document.querySelectorAll("button")).find((node) => node.getAttribute("aria-label") === "Press to speak" || node.textContent?.trim() === "Press to speak")?.scrollIntoView({ block: "center" })`);
  await browser.evalJS(`(() => {
    const button = Array.from(document.querySelectorAll("button")).find(
      (node) => node.getAttribute("aria-label") === "Press to speak" || node.textContent?.trim() === "Press to speak",
    );
    if (!button) throw new Error("Press to speak missing");
    button.dispatchEvent(new PointerEvent("pointerdown", {
      bubbles: true,
      cancelable: true,
      button: 0,
      pointerId: 1,
      pointerType: "mouse",
      isPrimary: true,
    }));
  })()`);
  const dictationDeadline = Date.now() + 8_000;
  let dictation = null;
  while (Date.now() < dictationDeadline) {
    dictation = await browser.evalJS(`(() => {
      const text = document.body.innerText;
      if (text.includes("Speech recognition is unavailable.")) return "unavailable";
      if (text.includes("Speech recognition failed.")) return "failed";
      if (text.includes("Microphone permission denied")) return "denied";
      if (text.includes("Listening…")) return "listening";
      if (document.querySelector('[role="timer"]')) return "recording";
      return null;
    })()`);
    if (dictation) {
      break;
    }
    await sleep(75);
  }
  await browser.evalJS(`(() => {
    const button = Array.from(document.querySelectorAll("button")).find(
      (node) => node.getAttribute("aria-label") === "Press to speak" || node.textContent?.trim() === "Press to speak",
    );
    button?.dispatchEvent(new PointerEvent("pointerup", {
      bubbles: true,
      cancelable: true,
      button: 0,
      pointerId: 1,
      pointerType: "mouse",
      isPrimary: true,
    }));
  })()`);
  if (!dictation) {
    const visible = await browser.evalJS(`document.body.innerText.slice(0, 1200)`);
    throw new Error(`dictation control did not react. page=${visible}`);
  }

  const session = await activeSessionLine(browser);
  assert(session?.id, "active session id missing before audio validation");
  const failedBeforeAudio = browser.failedResponses.length;
  const audioResult = await browser.evalJS(`(async () => {
    const blob = new Blob(["roam-mvp"], { type: "audio/wav" });
    const form = new FormData();
    form.append("audio", blob, "clip.wav");
    const response = await fetch(${JSON.stringify("/api/v1/sessions/") } + ${JSON.stringify(session.id)} + "/input", {
      method: "POST",
      body: form,
      credentials: "same-origin",
    });
    const body = await response.text();
    return { status: response.status, body: body.slice(0, 500) };
  })()`);
  assert(
    audioResult.status === 400 && /audio/i.test(audioResult.body),
    `multipart audio endpoint did not validate unsupported audio (status=${audioResult.status} body=${audioResult.body})`,
  );
  const ignoredFailureIndexes = new Set();
  for (let index = failedBeforeAudio; index < browser.failedResponses.length; index += 1) {
    ignoredFailureIndexes.add(index);
  }

  await clickMenuAction(browser, "Diff");
  const diffText = await browser.waitFor(
    `(() => {
      const region = document.querySelector('[aria-label="Project diff"]');
      if (!region) return null;
      const text = region.textContent?.trim() ?? "";
      if (text.includes("Loading diff")) return null;
      return text;
    })()`,
    "Diff drawer",
    15_000,
  );
  assert(
    /No changed files|additions/.test(diffText),
    `Diff drawer did not show a stat result: ${diffText}`,
  );
  const diffShot = path.join(evidenceDir, "web-diff-desktop.png");
  await browser.captureScreenshot(diffShot);

  const stopsBefore = countResponses(
    browser,
    (response) => response.method === "POST" && response.url.includes("/stop"),
  );
  await clickMenuAction(browser, "Stop");
  const stopResponse = await waitForNewResponse(
    browser,
    (response) => response.method === "POST" && response.url.includes("/stop"),
    stopsBefore,
    "POST session stop",
    20_000,
  );
  assert(stopResponse.status === 200, `expected stop status 200, got ${stopResponse.status}`);
  await browser.waitFor(
    `document.body.textContent.includes("Paused") && Array.from(document.querySelectorAll("button")).some((button) => (button.textContent?.trim() ?? "").startsWith("Resume"))`,
    "Paused session with Resume",
    15_000,
  );
  const handoffShot = path.join(evidenceDir, "web-handoff-desktop.png");
  await browser.captureScreenshot(handoffShot);
  await clickMenuAction(browser, "Switch Model");
  await browser.waitFor(
    `Boolean(Array.from(document.querySelectorAll("dialog[open]")).find((dialog) => dialog.querySelector('[aria-label="Note"]')))`,
    "handoff dialog",
    5_000,
  );
  const handoffsBefore = countResponses(
    browser,
    (response) => response.method === "POST" && response.url.includes("/handoff"),
  );
  await browser.evalJS(`(() => {
    const dialog = Array.from(document.querySelectorAll("dialog[open]")).find(
      (node) => node.querySelector('[aria-label="Note"]'),
    );
    if (!dialog) throw new Error("handoff dialog missing");
    const note = dialog.querySelector('[aria-label="Note"]');
    if (!note) throw new Error("handoff note missing");
    const setter = Object.getOwnPropertyDescriptor(window.HTMLTextAreaElement.prototype, "value").set;
    setter.call(note, "issue-089 live handoff");
    note.dispatchEvent(new Event("input", { bubbles: true }));
    const submit = Array.from(dialog.querySelectorAll("button")).find((node) => node.textContent?.trim() === "Handoff");
    if (!submit || submit.disabled) throw new Error("Handoff button missing");
    submit.click();
  })()`);
  const handoffResponse = await waitForNewResponse(
    browser,
    (response) => response.method === "POST" && response.url.includes("/handoff"),
    handoffsBefore,
    "POST session handoff",
    45_000,
  );
  assert(
    handoffResponse.status === 202,
    `expected handoff status 202, got ${handoffResponse.status}; alerts=${JSON.stringify(await pageAlerts(browser))}`,
  );

  await browser.setViewport(MOBILE_VIEWPORT.width, MOBILE_VIEWPORT.height, true);
  await clickNav(browser, "Projects");
  await browser.waitFor(
    `document.querySelector("h1")?.textContent?.trim() === "Projects" && document.body.innerText.includes("demo-repo") && document.body.innerText.includes("plain-notes")`,
    "Projects tab still lists git and non-git projects",
    10_000,
  );
  await clickNav(browser, "Sessions");
  await browser.waitFor(
    sessionsSurfaceReady(),
    "Sessions tab after live agents",
    10_000,
  );
  await clickNav(browser, "Device");
  await browser.waitFor(
    `document.querySelector("h1")?.textContent?.trim() === "Device" && location.pathname === "/device"`,
    "Device tab after live agents",
    10_000,
  );
  const tabsOverflow = await browser.evalJS(`document.documentElement.scrollWidth > window.innerWidth`);
  assert(!tabsOverflow, "mobile tabs horizontal overflow after live agents");
  const ignored = ignoredFailureIndexes;
  const unexpected = browser.failedResponses.filter((_, index) => !ignored.has(index));
  assert(browser.consoleErrors.length === 0, `live MVP console errors: ${browser.consoleErrors.join("; ")}`);
  assert(browser.pageExceptions.length === 0, `live MVP page exceptions: ${browser.pageExceptions.join("; ")}`);
  assert(unexpected.length === 0, `live MVP failed HTTP responses: ${JSON.stringify(unexpected)}`);
  const tabsShot = path.join(evidenceDir, "web-device-after-agents-mobile.png");
  await browser.captureScreenshot(tabsShot);

  return [
    {
      name: "web-grok-pty-desktop",
      surface: "web",
      url: `${daemon.baseUrl}/`,
      viewport: DESKTOP_VIEWPORT,
      status: "pass",
      sessionCreateStatus: grokCreate.status,
      composerCleared: true,
      screenshot: grokReplyShot,
    },
    {
      name: "web-grok-pty-mobile",
      surface: "web",
      url: `${daemon.baseUrl}/`,
      viewport: MOBILE_VIEWPORT,
      status: "pass",
      screenshot: grokMobileShot,
    },
    {
      name: "web-agy-acp-desktop",
      surface: "web",
      url: `${daemon.baseUrl}/`,
      viewport: DESKTOP_VIEWPORT,
      status: "pass",
      sessionCreateStatus: agyCreate.status,
      composerCleared: agyCleared,
      screenshot: agyDesktopShot,
    },
    {
      name: "web-live-controls-desktop",
      surface: "web",
      url: `${daemon.baseUrl}/`,
      viewport: DESKTOP_VIEWPORT,
      status: "pass",
      dictation,
      audioStatus: audioResult.status,
      diff: diffText,
      stopStatus: stopResponse.status,
      handoffStatus: handoffResponse.status,
      screenshot: handoffShot,
    },
    {
      name: "web-tabs-after-agents-mobile",
      surface: "web",
      url: `${daemon.baseUrl}/device`,
      viewport: MOBILE_VIEWPORT,
      status: "pass",
      screenshot: tabsShot,
    },
  ];
}

const WELCOME_PROOF_VIEWPORTS = [
  { width: 390, height: 844, mobile: true, tag: "390x844" },
  { width: 1280, height: 800, mobile: false, tag: "1280x800" },
];

async function conversationControl(browser) {
  return browser.evalJS(`(() => {
    const labeled = (name) =>
      Array.from(document.querySelectorAll("button")).some(
        (node) => node.textContent?.trim() === name && !node.closest("dialog"),
      );
    if (labeled("Diff")) return "Diff";
    if (labeled("Stop")) return "Stop";
    return null;
  })()`);
}

async function captureWelcomeMenuProof(browser, evidenceDir, baseUrl) {
  const shots = [];
  for (const viewport of WELCOME_PROOF_VIEWPORTS) {
    await browser.setViewport(viewport.width, viewport.height, viewport.mobile);
    await dismissBlockingDialogs(browser);
    await clickNav(browser, "Sessions");
    await browser.waitFor(
      sessionsSurfaceReady(),
      `sessions before ${viewport.tag} proof`,
      10_000,
    );

    let shown = null;
    const controlDeadline = Date.now() + 8_000;
    while (Date.now() < controlDeadline && shown === null) {
      shown = await conversationControl(browser);
      if (shown === null) {
        await sleep(100);
      }
    }
    if (shown === null) {
      await openCreateSessionDialog(browser);
      await selectLabeledOption(browser, "Project", "demo-repo");
      const before = countResponses(browser, isSessionCreate);
      await clickNamedButton(browser, "Start session");
      await waitForNewResponse(
        browser,
        isSessionCreate,
        before,
        `git session for ${viewport.tag} proof`,
        30_000,
      );
      const gitDeadline = Date.now() + 15_000;
      while (Date.now() < gitDeadline && shown === null) {
        shown = await conversationControl(browser);
        if (shown === null) {
          await sleep(100);
        }
      }
    }
    assert(shown === "Diff" || shown === "Stop", `open conversation at ${viewport.tag} has neither Diff nor Stop`);
    const conversationShot = path.join(evidenceDir, `welcome-conversation-${viewport.tag}.png`);
    await browser.captureScreenshot(conversationShot);
    shots.push({
      name: `welcome-conversation-${viewport.tag}`,
      surface: "web",
      url: `${baseUrl}/`,
      viewport,
      status: "pass",
      control: shown,
      screenshot: conversationShot,
    });

    await openSessionsMenu(browser);
    await sleep(300);
    const menu = await browser.evalJS(`(() => {
      const dialog = document.querySelector('dialog[open][aria-label="Sessions"]');
      if (!dialog) return null;
      const footer = dialog.querySelector(".sessions-menu-footer");
      const labels = footer
        ? Array.from(footer.querySelectorAll("button")).map((node) => node.textContent?.trim() ?? "")
        : [];
      const settings = Array.from(dialog.querySelectorAll("button, a")).some(
        (node) => (node.textContent?.trim() ?? "") === "Settings",
      );
      const welcome = dialog.querySelector("h1")?.textContent?.trim() === "Welcome";
      const dialogRect = dialog.getBoundingClientRect();
      const footerRect = footer ? footer.getBoundingClientRect() : null;
      const pinned = Boolean(
        footerRect &&
          Math.abs(footerRect.bottom - dialogRect.bottom) <= 16 &&
          footerRect.top > dialogRect.top + 80,
      );
      return { labels, settings, welcome, pinned };
    })()`);
    assert(menu?.welcome === true, `Welcome heading missing at ${viewport.tag}`);
    assert(
      Array.isArray(menu.labels) &&
        menu.labels.join("|") === "Create or update session|Create project|Device",
      `footer keys at ${viewport.tag}: ${JSON.stringify(menu?.labels)}`,
    );
    assert(menu.settings === false, `Settings key is present at ${viewport.tag}`);
    assert(menu.pinned === true, `footer keys are not pinned at ${viewport.tag}`);
    const menuShot = path.join(evidenceDir, `welcome-menu-${viewport.tag}.png`);
    await browser.captureScreenshot(menuShot);
    shots.push({
      name: `welcome-menu-${viewport.tag}`,
      surface: "web",
      url: `${baseUrl}/`,
      viewport,
      status: "pass",
      h1: "Welcome",
      screenshot: menuShot,
    });

    await openCreateSessionDialog(browser);
    await browser.waitFor(
      `(() => {
        const dialog = document.querySelector('dialog[open][aria-label="Create or update session"]');
        return dialog?.querySelector("h2")?.textContent?.trim() === "Create or update session" ? true : null;
      })()`,
      `create dialog at ${viewport.tag}`,
      5_000,
    );
    const createShot = path.join(evidenceDir, `welcome-create-${viewport.tag}.png`);
    await browser.captureScreenshot(createShot);
    shots.push({
      name: `welcome-create-${viewport.tag}`,
      surface: "web",
      url: `${baseUrl}/`,
      viewport,
      status: "pass",
      h1: "Create or update session",
      screenshot: createShot,
    });
    await closeTopDialog(browser);

    await clickNav(browser, "Projects");
    await browser.waitFor(
      `document.querySelector("h1")?.textContent?.trim() === "Projects" && Array.from(document.querySelectorAll("h2")).some((node) => node.textContent?.trim() === "New project") && !document.querySelector('dialog[open][aria-label="Sessions"]')`,
      `Projects page at ${viewport.tag}`,
      10_000,
    );
    const projectsShot = path.join(evidenceDir, `welcome-projects-${viewport.tag}.png`);
    await browser.captureScreenshot(projectsShot);
    shots.push({
      name: `welcome-projects-${viewport.tag}`,
      surface: "web",
      url: `${baseUrl}/projects`,
      viewport,
      status: "pass",
      h1: "Projects",
      screenshot: projectsShot,
    });
  }
  await clickNav(browser, "Sessions");
  await dismissBlockingDialogs(browser);
  return shots;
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

    const closedShot = path.join(evidenceDir, "web-closed-sessions-mobile.png");
    await browser.captureScreenshot(closedShot);
    results.push({
      name: "web-closed-sessions-mobile",
      surface: "web",
      url: `${daemon.baseUrl}/`,
      viewport: { width: 390, height: 844, mobile: true },
      status: "pass",
      h1: "Sessions",
      screenshot: closedShot,
    });

    // Projects lives in the menu. The closed sessions page has no tab bar.
    await clickNav(browser, "Projects");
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

    // 4. Sessions returns through a session row or /. Projects and Device are menu keys.
    browser.resetTrackers();
    await clickNav(browser, "Sessions");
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

    // 5. Open Device from the menu on mobile
    browser.resetTrackers();
    await clickNav(browser, "Device");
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

    // 6. Desktop sessions check. The start form is in the create dialog.
    browser.resetTrackers();
    await browser.setViewport(1440, 900, false);
    await clickNav(browser, "Sessions");
    results.push(
      await verifySessionsScenario(browser, {
        name: "web-sessions-desktop",
        baseUrl: daemon.baseUrl,
        viewport: { width: 1440, height: 900, mobile: false },
        screenshotPath: path.join(evidenceDir, "web-sessions-desktop.png"),
        expectAgy,
        expectGrok,
      }),
    );

    // 7. Start a real session on the plain non-git project ("plain-notes")
    browser.resetTrackers();
    await ensureStartForm(browser);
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
      viewport: { width: 1440, height: 900, mobile: false },
      status: "pass",
      h1: "Sessions",
      nonGitSessionStarted: true,
      sessionCreateStatus: createSessionResp.status,
      screenshot: nonGitSessionShot,
    });

    results.push(...(await captureWelcomeMenuProof(browser, evidenceDir, daemon.baseUrl)));
    results.push(...(await runLiveMvpScenario(browser, evidenceDir, daemon)));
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
