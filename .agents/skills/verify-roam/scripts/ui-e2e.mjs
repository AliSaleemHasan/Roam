#!/usr/bin/env node
import { spawn } from "node:child_process";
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

      let relPath = decodeURIComponent(reqUrl.pathname);
      if (relPath.endsWith("/")) {
        relPath += "index.html";
      }
      let filePath = path.resolve(distDir, "." + relPath);
      if (!filePath.startsWith(path.resolve(distDir))) {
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

function readJsonBody(req) {
  return new Promise((resolve, reject) => {
    const chunks = [];
    req.on("data", (chunk) => chunks.push(chunk));
    req.on("end", () => {
      try {
        resolve(JSON.parse(Buffer.concat(chunks).toString("utf8") || "{}"));
      } catch (err) {
        reject(err);
      }
    });
    req.on("error", reject);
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
  const failedResponses = [];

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
  });
  cdp.on("Network.responseReceived", (params) => {
    if (params.response.status >= 400 && !params.response.url.endsWith("/favicon.ico")) {
      failedResponses.push({
        url: params.response.url,
        status: params.response.status,
      });
    }
  });

  function resetTrackers() {
    consoleErrors.length = 0;
    pageExceptions.length = 0;
    requests.length = 0;
    failedResponses.length = 0;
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

async function runWebScenarios(browser, evidenceDir) {
  const distDir = path.join(REPO_ROOT, "web", "dist");
  assert(fs.existsSync(path.join(distDir, "index.html")), "web/dist/index.html missing; build web first");

  // Stand-in boundary for /api/v1/auth/* while `roam up` is stubbed (until issue-035).
  let paired = false;
  let retryAttempts = 0;
  let lastIdempotencyKey = "";

  const srv = await serveStaticDir(distDir, {
    spaFallback: true,
    apiHandler: async (req, res, reqUrl) => {
      if (reqUrl.pathname === "/api/v1/me" && req.method === "GET") {
        if (!paired) {
          res.writeHead(401, { "Content-Type": "application/problem+json" });
          res.end(
            JSON.stringify({
              type: "https://roam.local/problems/unauthorized",
              title: "Unauthorized",
              status: 401,
              detail: "Device session cookie is missing.",
              code: "AUTH_REQUIRED",
              request_id: "req-e2e-me-401",
            }),
          );
          return;
        }
        res.writeHead(200, { "Content-Type": "application/json" });
        res.end(
          JSON.stringify({
            device_id: "dev_e2e_01",
            tailscale_user: "ash@tailnet.ts.net",
            paired_at: "2026-11-27T12:00:00Z",
          }),
        );
        return;
      }

      if (reqUrl.pathname === "/api/v1/pair" && req.method === "POST") {
        const idemKey = req.headers["idempotency-key"];
        if (typeof idemKey !== "string" || idemKey.trim() === "") {
          res.writeHead(400, { "Content-Type": "application/problem+json" });
          res.end(
            JSON.stringify({
              title: "Missing Idempotency-Key",
              status: 400,
              detail: "POST /api/v1/auth/pair requires Idempotency-Key header.",
              code: "MISSING_IDEMPOTENCY_KEY",
            }),
          );
          return;
        }
        lastIdempotencyKey = idemKey;
        const body = await readJsonBody(req);
        if (body.code === "retry-then-ok") {
          retryAttempts += 1;
          if (retryAttempts === 1) {
            res.writeHead(503, { "Content-Type": "application/problem+json" });
            res.end(
              JSON.stringify({
                type: "https://roam.local/problems/unavailable",
                title: "Host temporarily unavailable",
                status: 503,
                detail: "Tailscale handshake timed out. Please retry pairing.",
                code: "HOST_UNAVAILABLE",
                request_id: "req-e2e-503",
              }),
            );
            return;
          }
          paired = true;
          res.writeHead(200, {
            "Content-Type": "application/json",
            "Set-Cookie": "roam_session=e2e-ok; Path=/; HttpOnly; SameSite=Lax",
          });
          res.end(
            JSON.stringify({
              device_id: "dev_e2e_01",
              tailscale_user: "ash@tailnet.ts.net",
            }),
          );
          return;
        }

        res.writeHead(401, { "Content-Type": "application/problem+json" });
        res.end(
          JSON.stringify({
            title: "Pairing code expired",
            status: 401,
            detail: "Run roam up and scan a fresh QR code.",
            code: "PAIR_CODE_EXPIRED",
            request_id: "req-e2e-401",
          }),
        );
        return;
      }

      res.writeHead(404, { "Content-Type": "application/problem+json" });
      res.end(JSON.stringify({ title: "Not Found", status: 404 }));
    },
  });

  const results = [];
  const standInNote = "Stand-in /api/v1/auth/* boundary used because `roam up` is stubbed until issue-035.";

  try {
    // 1. Missing code state on mobile
    browser.resetTrackers();
    await browser.setViewport(390, 844, true);
    await browser.navigate(`${srv.baseUrl}/pair`);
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
      url: `${srv.baseUrl}/pair`,
      viewport: { width: 390, height: 844, mobile: true },
      status: "pass",
      alert: missingText,
      screenshot: missingShot,
      standInNote,
    });

    // 2. Retryable 503 error state -> screenshot -> click Retry -> paired Sessions shell
    browser.resetTrackers();
    await browser.setViewport(390, 844, true);
    await browser.navigate(`${srv.baseUrl}/pair?code=retry-then-ok`);
    const errText = await browser.waitFor(
      `(() => {
        const alert = document.querySelector('[role="alert"]');
        const btn = Array.from(document.querySelectorAll("button")).find((b) => b.textContent.includes("Retry pairing"));
        return alert && btn ? alert.textContent.trim() : null;
      })()`,
      "503 error alert with Retry pairing button",
    );
    assert(errText.includes("HOST_UNAVAILABLE"), `expected HOST_UNAVAILABLE in ${errText}`);
    assert(lastIdempotencyKey.length > 0, "expected Idempotency-Key header on POST /api/v1/auth/pair");
    const errShot = path.join(evidenceDir, "web-pair-error-mobile.png");
    await browser.captureScreenshot(errShot);
    results.push({
      name: "web-pair-error-mobile",
      surface: "web",
      url: `${srv.baseUrl}/pair?code=retry-then-ok`,
      viewport: { width: 390, height: 844, mobile: true },
      status: "pass",
      alert: errText,
      idempotencyKeyPresent: true,
      screenshot: errShot,
      standInNote,
    });

    // Click Retry pairing -> transitions to paired Sessions shell
    browser.resetTrackers();
    await browser.evalJS(`Array.from(document.querySelectorAll("button")).find((b) => b.textContent.includes("Retry pairing")).click()`);
    const sessionsState = await browser.waitFor(
      `(() => {
        const h1 = document.querySelector("h1")?.textContent?.trim();
        return h1 === "Sessions" && location.pathname === "/" ? { h1, path: location.pathname, body: document.body.innerText } : null;
      })()`,
      "transition to paired Sessions shell",
    );
    assert(sessionsState.body.includes("Paired"), "expected Paired status badge");
    assert(sessionsState.body.includes("ash@tailnet.ts.net"), "expected tailscale user");
    const sessionsMobileShot = path.join(evidenceDir, "web-sessions-mobile.png");
    await browser.captureScreenshot(sessionsMobileShot);
    results.push({
      name: "web-sessions-mobile",
      surface: "web",
      url: `${srv.baseUrl}/`,
      viewport: { width: 390, height: 844, mobile: true },
      status: "pass",
      h1: sessionsState.h1,
      screenshot: sessionsMobileShot,
      standInNote,
    });

    // 3. Navigate Projects -> Device on mobile
    await browser.evalJS(`Array.from(document.querySelectorAll("nav button")).find((b) => b.textContent.trim() === "Projects").click()`);
    await browser.waitFor(
      `document.querySelector("h1")?.textContent?.trim() === "Projects" && location.pathname === "/projects"`,
      "Projects tab navigation",
    );
    await browser.evalJS(`Array.from(document.querySelectorAll("nav button")).find((b) => b.textContent.trim() === "Device").click()`);
    const deviceState = await browser.waitFor(
      `(() => {
        const h1 = document.querySelector("h1")?.textContent?.trim();
        return h1 === "Device" && location.pathname === "/device" ? { h1, path: location.pathname, body: document.body.innerText } : null;
      })()`,
      "Device tab navigation",
    );
    assert(deviceState.body.includes("dev_e2e_01"), "expected device_id on Device view");
    const deviceMobileShot = path.join(evidenceDir, "web-device-mobile.png");
    await browser.captureScreenshot(deviceMobileShot);
    results.push({
      name: "web-device-mobile",
      surface: "web",
      url: `${srv.baseUrl}/device`,
      viewport: { width: 390, height: 844, mobile: true },
      status: "pass",
      h1: deviceState.h1,
      screenshot: deviceMobileShot,
      standInNote,
    });

    // 4. Desktop sidebar layout check on Sessions
    await browser.setViewport(1280, 800, false);
    await browser.evalJS(`Array.from(document.querySelectorAll("nav button")).find((b) => b.textContent.trim() === "Sessions").click()`);
    await browser.waitFor(
      `document.querySelector("h1")?.textContent?.trim() === "Sessions" && location.pathname === "/"`,
      "Sessions desktop navigation",
    );
    const desktopOverflow = await browser.evalJS(
      `document.documentElement.scrollWidth > window.innerWidth`,
    );
    assert(!desktopOverflow, "web desktop horizontal overflow");
    assert(browser.pageExceptions.length === 0, `page exceptions: ${browser.pageExceptions.join("; ")}`);
    const sessionsDesktopShot = path.join(evidenceDir, "web-sessions-desktop.png");
    await browser.captureScreenshot(sessionsDesktopShot);
    results.push({
      name: "web-sessions-desktop",
      surface: "web",
      url: `${srv.baseUrl}/`,
      viewport: { width: 1280, height: 800, mobile: false },
      status: "pass",
      h1: "Sessions",
      screenshot: sessionsDesktopShot,
      standInNote,
    });
  } finally {
    await srv.close();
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
      scenarios.push(...(await runWebScenarios(browser, evidenceDir)));
    }
  } finally {
    await browser.close();
    if (!opts.scratchDir) {
      fs.rmSync(scratchDir, { recursive: true, force: true });
    }
  }

  const reportPath = path.join(evidenceDir, "ui-report.json");
  fs.writeFileSync(
    reportPath,
    JSON.stringify(
      {
        timestamp: new Date().toISOString(),
        target: opts.target,
        passed: scenarios.length,
        scenarios,
      },
      null,
      2,
    ),
  );

  for (const s of scenarios) {
    console.log(`[PASS] ${s.name} (${s.viewport.width}x${s.viewport.height}) -> ${s.screenshot}`);
  }
  console.log(`UI E2E report written to ${reportPath} (${scenarios.length} scenarios passed)`);
}

main().catch((err) => {
  console.error(`[FAIL] ${err.stack ?? err.message ?? err}`);
  process.exit(1);
});
