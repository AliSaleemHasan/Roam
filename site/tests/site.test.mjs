import test from 'node:test';
import assert from 'node:assert/strict';
import { execFileSync } from 'node:child_process';
import { existsSync, readdirSync, readFileSync, statSync } from 'node:fs';
import path from 'node:path';
import vm from 'node:vm';
import { fileURLToPath } from 'node:url';

const __dirname = path.dirname(fileURLToPath(import.meta.url));
const SITE_DIR = path.resolve(__dirname, '..');
const PACKAGE_JSON = path.join(SITE_DIR, 'package.json');
const DIST_DIR = path.join(SITE_DIR, 'dist');
const DIST_INDEX = path.join(DIST_DIR, 'index.html');
const SRC_DIR = path.join(SITE_DIR, 'src');

let buildAttempted = false;
let buildError = null;

function ensureBuilt() {
  assert.ok(
    existsSync(PACKAGE_JSON),
    `Expected ${PACKAGE_JSON} to exist before building the static site`,
  );
  if (!buildAttempted) {
    buildAttempted = true;
    try {
      execFileSync('npm', ['run', 'build'], {
        cwd: SITE_DIR,
        encoding: 'utf8',
        stdio: 'pipe',
      });
    } catch (err) {
      buildError = err;
    }
  }
  if (buildError) {
    assert.fail(
      `npm run build in site/ failed: ${buildError.stderr || buildError.stdout || buildError.message}`,
    );
  }
  assert.ok(
    existsSync(DIST_INDEX),
    `Expected static build output at ${DIST_INDEX}`,
  );
}

function listFilesRecursive(dir) {
  if (!existsSync(dir)) return [];
  const results = [];
  for (const entry of readdirSync(dir)) {
    const full = path.join(dir, entry);
    const stat = statSync(full);
    if (stat.isDirectory()) {
      results.push(...listFilesRecursive(full));
    } else {
      results.push(full);
    }
  }
  return results;
}

function decodeHtmlEntities(value) {
  return value
    .replaceAll('&amp;', '&')
    .replaceAll('&lt;', '<')
    .replaceAll('&gt;', '>')
    .replaceAll('&quot;', '"')
    .replaceAll('&#39;', "'");
}

function parseAttributes(tagSource) {
  const attrs = {};
  const attrRegex = /([a-zA-Z_:][\w:.-]*)(?:\s*=\s*(?:"([^"]*)"|'([^']*)'|([^\s"'=<>`]+)))?/g;
  let match;
  while ((match = attrRegex.exec(tagSource)) !== null) {
    const name = match[1].toLowerCase();
    const raw = match[2] ?? match[3] ?? match[4] ?? '';
    attrs[name] = decodeHtmlEntities(raw);
  }
  return attrs;
}

function resolveDistAsset(ref) {
  const clean = ref.split('#')[0].split('?')[0];
  const relative = clean.startsWith('/') ? clean.slice(1) : clean;
  const resolved = path.resolve(DIST_DIR, relative);
  if (!resolved.startsWith(DIST_DIR + path.sep) && resolved !== DIST_DIR) {
    return null;
  }
  return resolved;
}

function stripHtmlTags(html) {
  return decodeHtmlEntities(
    html
      .replace(/<script\b[^>]*>[\s\S]*?<\/script>/gi, ' ')
      .replace(/<style\b[^>]*>[\s\S]*?<\/style>/gi, ' ')
      .replace(/<[^>]+>/g, ' ')
      .replace(/\s+/g, ' ')
      .trim(),
  );
}

function toCamelCase(dataAttrName) {
  return dataAttrName
    .slice(5)
    .replace(/-([a-z])/g, (_, ch) => ch.toUpperCase());
}

function createFakeElement(tagName, attrs, innerHtml = '') {
  const attributes = { ...attrs };
  const listeners = new Map();
  const classes = new Set((attributes.class || '').split(/\s+/).filter(Boolean));
  let text = stripHtmlTags(innerHtml);

  const children = [];
  const childSpanRegex = /<span\b([^>]*)>([\s\S]*?)<\/span>/gi;
  let spanMatch;
  while ((spanMatch = childSpanRegex.exec(innerHtml)) !== null) {
    children.push(createFakeElement('span', parseAttributes(spanMatch[1]), spanMatch[2]));
  }

  const dataset = new Proxy(
    {},
    {
      get(_, prop) {
        if (typeof prop !== 'string') return undefined;
        const kebab = prop.replace(/[A-Z]/g, (m) => `-${m.toLowerCase()}`);
        return attributes[`data-${kebab}`];
      },
      set(_, prop, value) {
        if (typeof prop === 'string') {
          const kebab = prop.replace(/[A-Z]/g, (m) => `-${m.toLowerCase()}`);
          attributes[`data-${kebab}`] = String(value);
        }
        return true;
      },
      deleteProperty(_, prop) {
        if (typeof prop === 'string') {
          const kebab = prop.replace(/[A-Z]/g, (m) => `-${m.toLowerCase()}`);
          delete attributes[`data-${kebab}`];
        }
        return true;
      },
      ownKeys() {
        return Object.keys(attributes)
          .filter((k) => k.startsWith('data-'))
          .map(toCamelCase);
      },
      getOwnPropertyDescriptor(_, prop) {
        if (typeof prop !== 'string') return undefined;
        const kebab = prop.replace(/[A-Z]/g, (m) => `-${m.toLowerCase()}`);
        if (`data-${kebab}` in attributes) {
          return { enumerable: true, configurable: true, value: attributes[`data-${kebab}`] };
        }
        return undefined;
      },
    },
  );

  const el = {
    tagName: tagName.toUpperCase(),
    dataset,
    children,
    classList: {
      add(...names) {
        for (const n of names) classes.add(n);
        attributes.class = [...classes].join(' ');
      },
      remove(...names) {
        for (const n of names) classes.delete(n);
        attributes.class = [...classes].join(' ');
      },
      contains(name) {
        return classes.has(name);
      },
      toggle(name, force) {
        const shouldAdd = force ?? !classes.has(name);
        if (shouldAdd) classes.add(name);
        else classes.delete(name);
        attributes.class = [...classes].join(' ');
        return shouldAdd;
      },
    },
    get textContent() {
      if (children.length > 0 && text === stripHtmlTags(innerHtml)) {
        return children.map((c) => c.textContent).join(' ').trim() || text;
      }
      return text;
    },
    set textContent(value) {
      text = String(value);
      children.length = 0;
    },
    get innerText() {
      return el.textContent;
    },
    set innerText(value) {
      el.textContent = value;
    },
    getAttribute(name) {
      const key = name.toLowerCase();
      return key in attributes ? attributes[key] : null;
    },
    setAttribute(name, value) {
      const key = name.toLowerCase();
      attributes[key] = String(value);
      if (key === 'class') {
        classes.clear();
        for (const c of String(value).split(/\s+/).filter(Boolean)) classes.add(c);
      }
    },
    removeAttribute(name) {
      delete attributes[name.toLowerCase()];
    },
    hasAttribute(name) {
      return name.toLowerCase() in attributes;
    },
    addEventListener(type, fn) {
      if (!listeners.has(type)) listeners.set(type, []);
      listeners.get(type).push(fn);
    },
    removeEventListener(type, fn) {
      const list = listeners.get(type) || [];
      listeners.set(
        type,
        list.filter((f) => f !== fn),
      );
    },
    matches(selector) {
      return matchesSimpleSelector(el, selector);
    },
    closest(selector) {
      return matchesSimpleSelector(el, selector) ? el : null;
    },
    querySelector(selector) {
      return children.find((c) => matchesSimpleSelector(c, selector)) || null;
    },
    querySelectorAll(selector) {
      return children.filter((c) => matchesSimpleSelector(c, selector));
    },
    _dispatch(type, event) {
      for (const fn of listeners.get(type) || []) {
        fn.call(el, event);
      }
    },
  };

  return el;
}

function matchesSimpleSelector(el, selector) {
  const parts = selector.split(',').map((s) => s.trim());
  return parts.some((part) => {
    const tagMatch = part.match(/^([a-zA-Z][\w-]*)/);
    if (tagMatch && el.tagName !== tagMatch[1].toUpperCase()) return false;

    const idMatch = part.match(/#([\w-]+)/);
    if (idMatch && el.getAttribute('id') !== idMatch[1]) return false;

    const classMatches = [...part.matchAll(/\.([\w-]+)/g)];
    for (const m of classMatches) {
      if (!el.classList.contains(m[1])) return false;
    }

    const attrMatches = [...part.matchAll(/\[([\w-]+)(?:=["']?([^"'\]]+)["']?)?\]/g)];
    for (const m of attrMatches) {
      const attrName = m[1].toLowerCase();
      if (!el.hasAttribute(attrName)) return false;
      if (m[2] !== undefined && el.getAttribute(attrName) !== m[2]) return false;
    }
    return true;
  });
}

test('builds static site with zero broken internal links and zero external trackers or backend calls', () => {
  ensureBuilt();

  const html = readFileSync(DIST_INDEX, 'utf8');
  assert.ok(html.length > 0, 'site/dist/index.html must not be empty');

  // Collect all element IDs for internal #fragment verification.
  const ids = new Set();
  for (const match of html.matchAll(/\bid\s*=\s*["']([^"']+)["']/gi)) {
    ids.add(match[1]);
  }

  // Verify every internal href/src resolves cleanly and no external scripts/stylesheets/iframes exist.
  const brokenRefs = [];
  const externalRuntimeDeps = [];

  for (const match of html.matchAll(/<(a|link|script|img|source|iframe)\b([^>]*)>/gi)) {
    const tag = match[1].toLowerCase();
    const attrs = parseAttributes(match[2]);
    const ref = attrs.href ?? attrs.src;
    if (!ref) continue;

    if (ref.startsWith('#')) {
      const fragment = ref.slice(1);
      if (fragment && !ids.has(fragment)) {
        brokenRefs.push(`Missing fragment target ${ref}`);
      }
      continue;
    }

    if (/^(mailto:|tel:|data:)/i.test(ref)) {
      continue;
    }

    if (/^https?:\/\//i.test(ref) || ref.startsWith('//')) {
      const rel = (attrs.rel || '').toLowerCase();
      const isRuntimeAsset =
        tag === 'script' ||
        tag === 'iframe' ||
        (tag === 'link' && /(stylesheet|preload|modulepreload|preconnect|dns-prefetch)/.test(rel));
      if (isRuntimeAsset) {
        externalRuntimeDeps.push(`<${tag} ${attrs.href ? 'href' : 'src'}="${ref}">`);
      }
      continue;
    }

    const targetPath = resolveDistAsset(ref);
    if (!targetPath || !existsSync(targetPath)) {
      brokenRefs.push(`Missing asset ${ref} referenced by <${tag}>`);
    }
  }

  assert.deepEqual(brokenRefs, [], `Broken internal links/assets found: ${brokenRefs.join('; ')}`);
  assert.deepEqual(
    externalRuntimeDeps,
    [],
    `Air-gapped site must not load external scripts/stylesheets/iframes: ${externalRuntimeDeps.join('; ')}`,
  );

  // Verify zero tracker domains across all built files and zero backend API calls.
  const trackerPattern =
    /(google-analytics\.com|googletagmanager\.com|gtag\(|plausible\.io|posthog\.com|cdn\.segment\.com|mixpanel\.com|clarity\.ms|hotjar\.com|umami\.is)/i;
  const distBackendPattern = /(\/api\/v1\/|new\s+WebSocket\s*\(|XMLHttpRequest|sendBeacon\s*\()/;
  const srcBackendPattern = /(\bfetch\s*\(|new\s+WebSocket\s*\(|XMLHttpRequest|sendBeacon\s*\(|\/api\/v1\/)/;

  const distFiles = listFilesRecursive(DIST_DIR).filter((f) => /\.(html|js|mjs|css)$/i.test(f));
  assert.ok(distFiles.length >= 2, 'Expected built HTML plus static CSS/JS assets in site/dist/');

  for (const file of distFiles) {
    const content = readFileSync(file, 'utf8');
    assert.equal(
      trackerPattern.test(content),
      false,
      `Found forbidden tracker reference in ${path.relative(SITE_DIR, file)}`,
    );
    if (/\.(js|mjs)$/i.test(file)) {
      assert.equal(
        distBackendPattern.test(content),
        false,
        `Found forbidden backend/network call in ${path.relative(SITE_DIR, file)}`,
      );
    }
  }

  const srcFiles = listFilesRecursive(SRC_DIR).filter((f) => /\.(js|mjs|ts|tsx)$/i.test(f));
  for (const file of srcFiles) {
    const content = readFileSync(file, 'utf8');
    assert.equal(
      srcBackendPattern.test(content),
      false,
      `Found forbidden runtime network/backend call in ${path.relative(SITE_DIR, file)}`,
    );
  }
});

test('renders responsive accessible landing page with 4 differentiators and 3-step quickstart', () => {
  ensureBuilt();

  const html = readFileSync(DIST_INDEX, 'utf8');
  const cssFiles = listFilesRecursive(DIST_DIR).filter((f) => f.endsWith('.css'));
  assert.ok(cssFiles.length > 0, 'Expected at least one built CSS asset in site/dist/');
  const combinedCss = cssFiles.map((f) => readFileSync(f, 'utf8')).join('\n');

  // Viewport & responsive CSS breakpoints (390px mobile to 1440px desktop).
  assert.match(
    html,
    /<meta\b[^>]*name=["']viewport["'][^>]*width=device-width/i,
    'Missing responsive viewport meta tag',
  );
  assert.match(
    combinedCss,
    /@media\s*\([^)]*(?:min-width|width\s*>=)/i,
    'Built CSS must include responsive media-query breakpoints for mobile and desktop viewports',
  );

  // Semantic landmarks & keyboard accessibility.
  assert.match(html, /<html\b[^>]*\blang=["'][a-z-]+["']/i, 'Missing lang attribute on <html>');
  assert.match(html, /<header\b/i, 'Missing semantic <header> landmark');
  assert.match(html, /<nav\b/i, 'Missing semantic <nav> landmark');
  assert.match(html, /<main\b/i, 'Missing semantic <main> landmark');
  assert.match(html, /<footer\b/i, 'Missing semantic <footer> landmark');

  const h1Count = [...html.matchAll(/<h1\b/gi)].length;
  assert.equal(h1Count, 1, `Expected exactly one <h1> heading, found ${h1Count}`);

  assert.match(
    html,
    /<a\b[^>]*href=["']#main[^"']*["'][^>]*>[\s\S]*?skip/i,
    'Missing keyboard skip-to-content link targeting #main',
  );
  assert.match(
    combinedCss,
    /focus-visible/i,
    'Built CSS must define :focus-visible styles for keyboard navigation',
  );

  // 4 core differentiators.
  const pageText = stripHtmlTags(html);
  assert.match(pageText, /single\s+binary/i, 'Missing differentiator: single binary');
  assert.match(pageText, /tsnet/i, 'Missing differentiator: tsnet');
  assert.match(pageText, /cross-model/i, 'Missing differentiator: cross-model');
  assert.match(pageText, /checkpoint/i, 'Missing differentiator: checkpoint resume');
  assert.match(pageText, /\bagent/i, 'Missing differentiator: any agent');
  assert.match(pageText, /\bLLM\b/i, 'Missing differentiator: any LLM');
  assert.match(pageText, /\bvoice/i, 'Missing differentiator: voice-first control');
  assert.match(pageText, /\bMCP\b/, 'Missing differentiator: MCP tool integration');
  assert.match(pageText, /mobile/i, 'Missing differentiator: mobile-native experience');
  assert.match(pageText, /rich\s+block|diff\s+card|interactive\s+block/i, 'Missing differentiator: rich blocks');

  // 3-step quickstart: download -> roam up -> scan QR over Tailscale.
  assert.match(pageText, /download/i, 'Missing quickstart step 1: download');
  assert.match(pageText, /\broam up\b/, 'Missing quickstart step 2: roam up');
  assert.match(pageText, /QR/i, 'Missing quickstart step 3: scan QR');
  assert.match(pageText, /Tailscale/i, 'Missing quickstart step 3: over Tailscale');

  // Copy buttons present for install/CLI commands.
  const copyButtons = [...html.matchAll(/<button\b[^>]*\bdata-copy=["']([^"']+)["'][^>]*>/gi)].map(
    (m) => decodeHtmlEntities(m[1]),
  );
  assert.ok(
    copyButtons.length >= 2,
    `Expected at least 2 copyable command buttons (data-copy), found ${copyButtons.length}`,
  );
  assert.ok(
    copyButtons.some((cmd) => cmd.includes('roam up')),
    'Expected a copy button for the `roam up` command',
  );
});

test('copy buttons copy install and CLI commands to clipboard with visible confirmation', async () => {
  ensureBuilt();

  const html = readFileSync(DIST_INDEX, 'utf8');

  // Find built JS entry script referenced by site/dist/index.html.
  const scriptSrcs = [...html.matchAll(/<script\b[^>]*\bsrc=["']([^"']+)["'][^>]*>/gi)].map(
    (m) => m[1],
  );
  assert.ok(scriptSrcs.length > 0, 'Expected at least one built <script src="..."> in site/dist/index.html');

  const scriptPaths = scriptSrcs.map((src) => resolveDistAsset(src)).filter(Boolean);
  assert.ok(scriptPaths.length > 0, 'Expected script src to resolve inside site/dist/');

  // Parse all [data-copy] buttons and any [aria-live] status regions from built HTML.
  const buttons = [];
  for (const match of html.matchAll(/<button\b([^>]*)>([\s\S]*?)<\/button>/gi)) {
    const attrs = parseAttributes(match[1]);
    if ('data-copy' in attrs) {
      buttons.push(createFakeElement('button', attrs, match[2]));
    }
  }
  assert.ok(buttons.length >= 2, `Expected at least 2 [data-copy] buttons in built HTML, found ${buttons.length}`);

  const liveRegions = [];
  for (const match of html.matchAll(/<([a-z]+)\b([^>]*\baria-live=["'][^"']+["'][^>]*)>([\s\S]*?)<\/\1>/gi)) {
    liveRegions.push(createFakeElement(match[1], parseAttributes(match[2]), match[3]));
  }

  const allElements = [...buttons, ...liveRegions];
  const docListeners = new Map();
  const scheduledTimers = [];
  const copiedCommands = [];

  const documentShim = {
    readyState: 'interactive',
    querySelectorAll(selector) {
      return allElements.filter((el) => matchesSimpleSelector(el, selector));
    },
    querySelector(selector) {
      return allElements.find((el) => matchesSimpleSelector(el, selector)) || null;
    },
    getElementById(id) {
      return allElements.find((el) => el.getAttribute('id') === id) || null;
    },
    addEventListener(type, fn) {
      if (!docListeners.has(type)) docListeners.set(type, []);
      docListeners.get(type).push(fn);
    },
    removeEventListener(type, fn) {
      const list = docListeners.get(type) || [];
      docListeners.set(
        type,
        list.filter((f) => f !== fn),
      );
    },
  };

  const sandbox = {
    document: documentShim,
    navigator: {
      clipboard: {
        async writeText(value) {
          copiedCommands.push(value);
        },
      },
    },
    setTimeout(fn, delay) {
      const id = scheduledTimers.length + 1;
      scheduledTimers.push({ id, fn, delay, cleared: false });
      return id;
    },
    clearTimeout(id) {
      const timer = scheduledTimers.find((t) => t.id === id);
      if (timer) timer.cleared = true;
    },
    console,
    URL,
    Promise,
  };
  sandbox.window = sandbox;
  sandbox.globalThis = sandbox;
  sandbox.self = sandbox;

  // Execute the real built client script(s).
  for (const scriptPath of scriptPaths) {
    const code = readFileSync(scriptPath, 'utf8');
    vm.runInNewContext(code, sandbox, { filename: scriptPath });
  }

  // Fire DOMContentLoaded in case the script registered a listener.
  for (const fn of docListeners.get('DOMContentLoaded') || []) {
    fn({ target: documentShim, currentTarget: documentShim });
  }

  // Click each copy button and verify clipboard write + visible confirmation + reset.
  for (const button of buttons) {
    const expectedCommand = button.getAttribute('data-copy');
    const initialLabel = button.textContent;
    const beforeCount = copiedCommands.length;

    const event = {
      target: button,
      currentTarget: button,
      preventDefault() {},
      stopPropagation() {},
    };
    button._dispatch('click', event);
    for (const fn of docListeners.get('click') || []) {
      fn(event);
    }

    // Flush async clipboard promise microtasks.
    await new Promise((resolve) => setImmediate(resolve));

    assert.equal(
      copiedCommands.length,
      beforeCount + 1,
      `Clicking copy button for "${expectedCommand}" must write to navigator.clipboard`,
    );
    assert.equal(
      copiedCommands.at(-1),
      expectedCommand,
      'Clipboard must receive the exact install/CLI command',
    );

    const visibleStatus = [button.textContent, ...liveRegions.map((r) => r.textContent)].join(' ');
    assert.match(
      visibleStatus,
      /copied/i,
      `Clicking copy button for "${expectedCommand}" must show visible "Copied" confirmation (got: "${visibleStatus}")`,
    );

    // Flush pending confirmation reset timers and verify label recovers.
    const activeTimers = scheduledTimers.filter((t) => !t.cleared);
    assert.ok(activeTimers.length > 0, 'Expected a timeout to reset the copy confirmation state');
    for (const timer of activeTimers) {
      timer.cleared = true;
      timer.fn();
    }
    assert.equal(
      button.textContent,
      initialLabel,
      'Copy button label should reset to its initial state after confirmation timeout',
    );
  }
});
