import test from 'node:test';
import assert from 'node:assert/strict';
import { execFileSync } from 'node:child_process';
import { existsSync, readdirSync, readFileSync, statSync } from 'node:fs';
import path from 'node:path';
import { fileURLToPath } from 'node:url';

const __dirname = path.dirname(fileURLToPath(import.meta.url));
const SITE_DIR = path.resolve(__dirname, '..');
const PACKAGE_JSON = path.join(SITE_DIR, 'package.json');
const DIST_DIR = path.join(SITE_DIR, 'dist');
const SRC_DIR = path.join(SITE_DIR, 'src');

const AGENT_ALLOWED_KEYS = new Set([
  'id',
  'protocol',
  'command',
  'args',
  'env_allowlist',
  'prompt_regex',
]);

const PROVIDER_ALLOWED_KEYS = new Set([
  'id',
  'base_url',
  'api_key_env',
  'keychain_key',
  'models',
  'supports_audio',
]);

const VALID_PROTOCOLS = new Set(['acp', 'pty']);
const ENV_VAR_NAME_RE = /^[A-Za-z_][A-Za-z0-9_]*$/;

const REAL_SECRET_PATTERNS = [
  /\bsk-(?:proj-|ant-api\d+-|or-v1-)?[A-Za-z0-9_-]{12,}\b/,
  /\bghp_[A-Za-z0-9]{12,}\b/,
  /\bglpat-[A-Za-z0-9_-]{12,}\b/,
  /\btskey-auth-[A-Za-z0-9_-]{10,}\b/,
  /\bAKIA[0-9A-Z]{12,}\b/,
  /-----BEGIN (?:RSA |EC |OPENSSH |DSA )?PRIVATE KEY-----/,
];

const INLINE_SECRET_VALUE_RE =
  /^(?:sk-|ghp_|glpat-|tskey-auth-|AKIA[0-9A-Z]{8,})/i;

const REAL_INTERNAL_HOST_PATTERNS = [
  /\btail[0-9a-f]{5,}\.ts\.net\b/i,
  /\b100\.(?:6[4-9]|[7-9]\d|1[01]\d|12[0-7])\.\d{1,3}\.\d{1,3}\b/,
];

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
}

function findRouteFile(routeName) {
  const candidates =
    routeName === 'index'
      ? [path.join(DIST_DIR, 'index.html')]
      : [
          path.join(DIST_DIR, routeName, 'index.html'),
          path.join(DIST_DIR, `${routeName}.html`),
        ];
  return candidates.find((candidate) => existsSync(candidate)) ?? null;
}

function listFilesRecursive(dir) {
  if (!existsSync(dir)) return [];
  const results = [];
  for (const entry of readdirSync(dir)) {
    const full = path.join(dir, entry);
    if (statSync(full).isDirectory()) {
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
    .replaceAll('&#39;', "'")
    .replaceAll('&#x27;', "'")
    .replaceAll('&nbsp;', ' ');
}

function parseAttributes(tagSource) {
  const attrs = {};
  const attrRegex =
    /([a-zA-Z_:][\w:.-]*)(?:\s*=\s*(?:"([^"]*)"|'([^']*)'|([^\s"'=<>`]+)))?/g;
  let match;
  while ((match = attrRegex.exec(tagSource)) !== null) {
    const name = match[1].toLowerCase();
    const raw = match[2] ?? match[3] ?? match[4] ?? '';
    attrs[name] = decodeHtmlEntities(raw);
  }
  return attrs;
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

function resolveDistTarget(fromHtmlPath, ref) {
  const clean = ref.split('#')[0].split('?')[0];
  if (!clean) return fromHtmlPath;

  const resolved = clean.startsWith('/')
    ? path.resolve(DIST_DIR, clean.slice(1))
    : path.resolve(path.dirname(fromHtmlPath), clean);

  if (!resolved.startsWith(DIST_DIR + path.sep) && resolved !== DIST_DIR) {
    return null;
  }

  if (existsSync(resolved)) {
    if (statSync(resolved).isDirectory()) {
      const dirIndex = path.join(resolved, 'index.html');
      return existsSync(dirIndex) ? dirIndex : null;
    }
    return resolved;
  }

  const withHtml = `${resolved}.html`;
  if (existsSync(withHtml)) return withHtml;

  const asDirIndex = path.join(resolved, 'index.html');
  if (existsSync(asDirIndex)) return asDirIndex;

  return null;
}

function extractNavTargets(htmlPath, html) {
  const targets = new Set();
  for (const navMatch of html.matchAll(/<nav\b[^>]*>([\s\S]*?)<\/nav>/gi)) {
    for (const aMatch of navMatch[1].matchAll(/<a\b([^>]*)>/gi)) {
      const attrs = parseAttributes(aMatch[1]);
      const href = attrs.href;
      if (!href || href.startsWith('#') || /^(https?:|mailto:|tel:|\/\/)/i.test(href)) {
        continue;
      }
      const resolved = resolveDistTarget(htmlPath, href);
      if (resolved) {
        targets.add(path.resolve(resolved));
      }
    }
  }
  return targets;
}

function stripYamlComment(line) {
  let inSingle = false;
  let inDouble = false;
  for (let i = 0; i < line.length; i++) {
    const ch = line[i];
    if (ch === "'" && !inDouble) {
      if (inSingle && line[i + 1] === "'") {
        i++;
        continue;
      }
      inSingle = !inSingle;
    } else if (ch === '"' && !inSingle) {
      if (inDouble && line[i - 1] === '\\') {
        continue;
      }
      inDouble = !inDouble;
    } else if (ch === '#' && !inSingle && !inDouble) {
      if (i === 0 || /\s/.test(line[i - 1])) {
        return line.slice(0, i).trimEnd();
      }
    }
  }
  return line.trimEnd();
}

function splitYamlKeyValue(text) {
  let inSingle = false;
  let inDouble = false;
  for (let i = 0; i < text.length; i++) {
    const ch = text[i];
    if (ch === "'" && !inDouble) {
      inSingle = !inSingle;
    } else if (ch === '"' && !inSingle) {
      if (inDouble && text[i - 1] === '\\') continue;
      inDouble = !inDouble;
    } else if (ch === ':' && !inSingle && !inDouble) {
      const next = text[i + 1];
      if (next === undefined || /\s/.test(next)) {
        return [text.slice(0, i).trim(), text.slice(i + 1).trim()];
      }
    }
  }
  return null;
}

function parseYamlScalar(raw) {
  const value = raw.trim();
  if (value === 'true') return true;
  if (value === 'false') return false;
  if (value === 'null' || value === '~') return null;

  if (value.startsWith('"')) {
    assert.ok(value.endsWith('"') && value.length >= 2, `Unterminated double-quoted YAML scalar: ${raw}`);
    return JSON.parse(value);
  }
  if (value.startsWith("'")) {
    assert.ok(value.endsWith("'") && value.length >= 2, `Unterminated single-quoted YAML scalar: ${raw}`);
    return value.slice(1, -1).replaceAll("''", "'");
  }
  if (value.startsWith('[')) {
    return parseYamlFlowArray(value);
  }
  return value;
}

function parseYamlFlowArray(raw) {
  assert.ok(raw.startsWith('[') && raw.endsWith(']'), `Malformed YAML flow array: ${raw}`);
  const inner = raw.slice(1, -1).trim();
  if (!inner) return [];

  const items = [];
  let current = '';
  let inSingle = false;
  let inDouble = false;

  for (let i = 0; i < inner.length; i++) {
    const ch = inner[i];
    if (ch === "'" && !inDouble) {
      if (inSingle && inner[i + 1] === "'") {
        current += "''";
        i++;
        continue;
      }
      inSingle = !inSingle;
      current += ch;
    } else if (ch === '"' && !inSingle) {
      if (inDouble && inner[i - 1] === '\\') {
        current += ch;
        continue;
      }
      inDouble = !inDouble;
      current += ch;
    } else if (ch === ',' && !inSingle && !inDouble) {
      items.push(parseYamlScalar(current));
      current = '';
    } else {
      current += ch;
    }
  }
  assert.ok(!inSingle && !inDouble, `Unterminated string inside YAML flow array: ${raw}`);
  if (current.trim().length > 0) {
    items.push(parseYamlScalar(current));
  }
  return items;
}

function parseRoamConfigYaml(source) {
  const lines = source
    .replace(/\r\n/g, '\n')
    .split('\n')
    .map((raw, idx) => ({
      lineNo: idx + 1,
      text: stripYamlComment(raw),
    }))
    .filter((entry) => entry.text.trim().length > 0);

  const root = {};
  let i = 0;

  while (i < lines.length) {
    const { lineNo, text } = lines[i];
    const indent = text.length - text.trimStart().length;
    assert.equal(indent, 0, `YAML line ${lineNo}: expected top-level key at indent 0, got "${text}"`);

    const kv = splitYamlKeyValue(text.trim());
    assert.ok(kv, `YAML line ${lineNo}: expected "key: value", got "${text}"`);
    const [topKey, topRest] = kv;
    assert.ok(!(topKey in root), `YAML line ${lineNo}: duplicate top-level key "${topKey}"`);

    if (topRest !== '') {
      root[topKey] = parseYamlScalar(topRest);
      i++;
      continue;
    }

    i++;
    const list = [];
    while (i < lines.length) {
      const cur = lines[i];
      const curIndent = cur.text.length - cur.text.trimStart().length;
      if (curIndent === 0) break;

      const trimmed = cur.text.trimStart();
      assert.ok(
        trimmed.startsWith('- '),
        `YAML line ${cur.lineNo}: expected list item "- ..." under "${topKey}", got "${cur.text}"`,
      );

      const itemIndent = curIndent;
      const item = {};
      const firstEntry = trimmed.slice(2).trim();
      const firstKv = splitYamlKeyValue(firstEntry);
      assert.ok(firstKv, `YAML line ${cur.lineNo}: expected object field after "- ", got "${cur.text}"`);
      const [firstKey, firstVal] = firstKv;
      i++;

      if (firstVal !== '') {
        item[firstKey] = parseYamlScalar(firstVal);
      } else {
        const nested = [];
        while (i < lines.length) {
          const sub = lines[i];
          const subIndent = sub.text.length - sub.text.trimStart().length;
          if (subIndent <= itemIndent + 2) break;
          const subTrimmed = sub.text.trimStart();
          assert.ok(
            subTrimmed.startsWith('- '),
            `YAML line ${sub.lineNo}: expected sequence item under "${firstKey}", got "${sub.text}"`,
          );
          nested.push(parseYamlScalar(subTrimmed.slice(2)));
          i++;
        }
        item[firstKey] = nested;
      }

      while (i < lines.length) {
        const propLine = lines[i];
        const propIndent = propLine.text.length - propLine.text.trimStart().length;
        if (propIndent <= itemIndent) break;

        const propTrimmed = propLine.text.trimStart();
        const propKv = splitYamlKeyValue(propTrimmed);
        assert.ok(propKv, `YAML line ${propLine.lineNo}: expected "key: value", got "${propLine.text}"`);
        const [propKey, propVal] = propKv;
        assert.ok(!(propKey in item), `YAML line ${propLine.lineNo}: duplicate field "${propKey}"`);
        i++;

        if (propVal !== '') {
          item[propKey] = parseYamlScalar(propVal);
        } else {
          const seq = [];
          while (i < lines.length) {
            const seqLine = lines[i];
            const seqIndent = seqLine.text.length - seqLine.text.trimStart().length;
            if (seqIndent <= propIndent) break;
            const seqTrimmed = seqLine.text.trimStart();
            assert.ok(
              seqTrimmed.startsWith('- '),
              `YAML line ${seqLine.lineNo}: expected sequence item under "${propKey}", got "${seqLine.text}"`,
            );
            seq.push(parseYamlScalar(seqTrimmed.slice(2)));
            i++;
          }
          item[propKey] = seq;
        }
      }

      list.push(item);
    }

    root[topKey] = list;
  }

  return root;
}

function assertNoRealSecrets(text, contextLabel) {
  for (const pattern of REAL_SECRET_PATTERNS) {
    const match = text.match(pattern);
    assert.equal(
      match,
      null,
      `Found real secret/token pattern (${match?.[0]}) in ${contextLabel}`,
    );
  }
}

function validateAgentsBlock(parsed, blockLabel) {
  const topKeys = Object.keys(parsed);
  assert.deepEqual(
    topKeys,
    ['agents'],
    `${blockLabel}: agents.yaml must only contain top-level key "agents", got [${topKeys.join(', ')}]`,
  );
  assert.ok(
    Array.isArray(parsed.agents) && parsed.agents.length > 0,
    `${blockLabel}: "agents" must be a non-empty list`,
  );

  const seenIds = new Set();
  for (const [idx, agent] of parsed.agents.entries()) {
    const ctx = `${blockLabel} agents[${idx}]`;
    for (const key of Object.keys(agent)) {
      assert.ok(
        AGENT_ALLOWED_KEYS.has(key),
        `${ctx}: unknown field "${key}" rejected by internal/config KnownFields(true)`,
      );
    }

    assert.equal(typeof agent.id, 'string', `${ctx}: "id" must be a string`);
    assert.ok(agent.id.trim().length > 0, `${ctx}: missing required field "id"`);
    assert.ok(!seenIds.has(agent.id), `${ctx}: duplicate agent id "${agent.id}"`);
    seenIds.add(agent.id);

    assert.equal(typeof agent.protocol, 'string', `${ctx}: "protocol" must be a string`);
    assert.ok(
      VALID_PROTOCOLS.has(agent.protocol),
      `${ctx}: unsupported protocol "${agent.protocol}" (must be "acp" or "pty")`,
    );

    assert.equal(
      typeof agent.command,
      'string',
      `${ctx}: "command" must be a string (use "args" for arguments)`,
    );
    assert.ok(agent.command.trim().length > 0, `${ctx}: missing required field "command"`);

    if ('args' in agent) {
      assert.ok(Array.isArray(agent.args), `${ctx}: "args" must be a list of strings`);
      for (const arg of agent.args) {
        assert.equal(typeof arg, 'string', `${ctx}: every entry in "args" must be a string`);
      }
    }

    if ('env_allowlist' in agent) {
      assert.ok(
        Array.isArray(agent.env_allowlist),
        `${ctx}: "env_allowlist" must be a list of environment variable names`,
      );
      for (const envName of agent.env_allowlist) {
        assert.equal(typeof envName, 'string', `${ctx}: env_allowlist entry must be a string`);
        assert.match(
          envName,
          ENV_VAR_NAME_RE,
          `${ctx}: invalid env_allowlist entry "${envName}" (must be an env var name, not a secret or assignment)`,
        );
        assert.equal(
          INLINE_SECRET_VALUE_RE.test(envName),
          false,
          `${ctx}: env_allowlist entry "${envName}" looks like an inline secret`,
        );
      }
    }

    if ('prompt_regex' in agent) {
      assert.equal(typeof agent.prompt_regex, 'string', `${ctx}: "prompt_regex" must be a string`);
      assert.doesNotThrow(
        () => new RegExp(agent.prompt_regex),
        `${ctx}: invalid prompt_regex "${agent.prompt_regex}"`,
      );
    }
  }

  return parsed.agents;
}

function validateProvidersBlock(parsed, blockLabel) {
  const topKeys = Object.keys(parsed);
  assert.deepEqual(
    topKeys,
    ['providers'],
    `${blockLabel}: providers.yaml must only contain top-level key "providers", got [${topKeys.join(', ')}]`,
  );
  assert.ok(
    Array.isArray(parsed.providers) && parsed.providers.length > 0,
    `${blockLabel}: "providers" must be a non-empty list`,
  );

  const seenIds = new Set();
  for (const [idx, provider] of parsed.providers.entries()) {
    const ctx = `${blockLabel} providers[${idx}]`;
    for (const key of Object.keys(provider)) {
      assert.ok(
        PROVIDER_ALLOWED_KEYS.has(key),
        `${ctx}: unknown field "${key}" rejected by internal/config KnownFields(true)`,
      );
    }

    assert.equal(typeof provider.id, 'string', `${ctx}: "id" must be a string`);
    assert.ok(provider.id.trim().length > 0, `${ctx}: missing required field "id"`);
    assert.ok(!seenIds.has(provider.id), `${ctx}: duplicate provider id "${provider.id}"`);
    seenIds.add(provider.id);

    assert.equal(typeof provider.base_url, 'string', `${ctx}: "base_url" must be a string`);
    let parsedUrl;
    assert.doesNotThrow(
      () => {
        parsedUrl = new URL(provider.base_url);
      },
      `${ctx}: invalid base_url "${provider.base_url}"`,
    );
    assert.ok(
      (parsedUrl.protocol === 'http:' || parsedUrl.protocol === 'https:') && parsedUrl.host.length > 0,
      `${ctx}: base_url "${provider.base_url}" must be an http:// or https:// URL with a host`,
    );

    if ('api_key_env' in provider) {
      assert.equal(typeof provider.api_key_env, 'string', `${ctx}: "api_key_env" must be a string`);
      assert.match(
        provider.api_key_env,
        ENV_VAR_NAME_RE,
        `${ctx}: invalid api_key_env "${provider.api_key_env}" (must be an env var name, not a secret)`,
      );
      assert.equal(
        INLINE_SECRET_VALUE_RE.test(provider.api_key_env),
        false,
        `${ctx}: api_key_env "${provider.api_key_env}" looks like an inline secret`,
      );
    }

    if ('keychain_key' in provider) {
      assert.equal(typeof provider.keychain_key, 'string', `${ctx}: "keychain_key" must be a string`);
      assert.equal(
        /[=\s]/.test(provider.keychain_key),
        false,
        `${ctx}: keychain_key "${provider.keychain_key}" must not contain "=" or whitespace`,
      );
      assert.equal(
        INLINE_SECRET_VALUE_RE.test(provider.keychain_key),
        false,
        `${ctx}: keychain_key "${provider.keychain_key}" looks like an inline secret`,
      );
    }

    if ('models' in provider) {
      assert.ok(Array.isArray(provider.models), `${ctx}: "models" must be a list of strings`);
      for (const model of provider.models) {
        assert.equal(typeof model, 'string', `${ctx}: every entry in "models" must be a string`);
      }
    }

    if ('supports_audio' in provider) {
      assert.equal(
        typeof provider.supports_audio,
        'boolean',
        `${ctx}: "supports_audio" must be a boolean`,
      );
    }
  }

  return parsed.providers;
}

test('static build outputs clean Landing, Security, and Providers routes with cross-page navigation and zero broken links or trackers', () => {
  ensureBuilt();

  const indexPath = findRouteFile('index');
  const securityPath = findRouteFile('security');
  const providersPath = findRouteFile('providers');

  assert.ok(indexPath, 'Expected built Landing route at site/dist/index.html');
  assert.ok(
    securityPath,
    'Expected built Security route at site/dist/security/index.html or site/dist/security.html',
  );
  assert.ok(
    providersPath,
    'Expected built Providers route at site/dist/providers/index.html or site/dist/providers.html',
  );

  const pages = [
    { name: 'Landing', filePath: path.resolve(indexPath) },
    { name: 'Security', filePath: path.resolve(securityPath) },
    { name: 'Providers', filePath: path.resolve(providersPath) },
  ];

  const brokenRefs = [];
  const externalRuntimeDeps = [];

  for (const page of pages) {
    const html = readFileSync(page.filePath, 'utf8');
    assert.ok(html.length > 0, `${page.name} page HTML must not be empty`);
    assert.match(html, /<header\b/i, `${page.name} page missing <header> landmark`);
    assert.match(html, /<nav\b/i, `${page.name} page missing <nav> landmark`);
    assert.match(html, /<main\b/i, `${page.name} page missing <main> landmark`);
    assert.match(html, /<footer\b/i, `${page.name} page missing <footer> landmark`);

    const h1Count = [...html.matchAll(/<h1\b/gi)].length;
    assert.equal(h1Count, 1, `${page.name} page must have exactly one <h1>, found ${h1Count}`);

    // Verify cross-page navigation links to the other two routes.
    const navTargets = extractNavTargets(page.filePath, html);
    for (const other of pages) {
      if (other.filePath === page.filePath) continue;
      assert.ok(
        navTargets.has(other.filePath),
        `${page.name} page <nav> must include a working link to ${other.name} (${path.relative(DIST_DIR, other.filePath)})`,
      );
    }

    // Verify every internal link, fragment, and asset resolves cleanly.
    const ids = new Set();
    for (const match of html.matchAll(/\bid\s*=\s*["']([^"']+)["']/gi)) {
      ids.add(match[1]);
    }

    for (const match of html.matchAll(/<(a|link|script|img|source|iframe)\b([^>]*)>/gi)) {
      const tag = match[1].toLowerCase();
      const attrs = parseAttributes(match[2]);
      const ref = attrs.href ?? attrs.src;
      if (!ref) continue;

      if (ref.startsWith('#')) {
        const fragment = ref.slice(1);
        if (fragment && !ids.has(fragment)) {
          brokenRefs.push(`${page.name}: missing fragment target ${ref}`);
        }
        continue;
      }

      if (/^(mailto:|tel:|data:)/i.test(ref)) continue;

      if (/^https?:\/\//i.test(ref) || ref.startsWith('//')) {
        const rel = (attrs.rel || '').toLowerCase();
        const isRuntimeAsset =
          tag === 'script' ||
          tag === 'iframe' ||
          (tag === 'link' && /(stylesheet|preload|modulepreload|preconnect|dns-prefetch)/.test(rel));
        if (isRuntimeAsset) {
          externalRuntimeDeps.push(`${page.name}: <${tag} ${attrs.href ? 'href' : 'src'}="${ref}">`);
        }
        continue;
      }

      const targetPath = resolveDistTarget(page.filePath, ref);
      if (!targetPath) {
        brokenRefs.push(`${page.name}: missing internal target "${ref}" referenced by <${tag}>`);
      }
    }
  }

  assert.deepEqual(brokenRefs, [], `Broken internal links/assets found: ${brokenRefs.join('; ')}`);
  assert.deepEqual(
    externalRuntimeDeps,
    [],
    `Static docs site must not load external runtime assets: ${externalRuntimeDeps.join('; ')}`,
  );

  // Verify zero external trackers or backend calls across dist/ and src/.
  const trackerPattern =
    /(google-analytics\.com|googletagmanager\.com|gtag\(|plausible\.io|posthog\.com|cdn\.segment\.com|mixpanel\.com|clarity\.ms|hotjar\.com|umami\.is)/i;
  const distBackendPattern = /(\/api\/v1\/|new\s+WebSocket\s*\(|XMLHttpRequest|sendBeacon\s*\()/;
  const srcBackendPattern = /(\bfetch\s*\(|new\s+WebSocket\s*\(|XMLHttpRequest|sendBeacon\s*\(|\/api\/v1\/)/;

  for (const file of listFilesRecursive(DIST_DIR).filter((f) => /\.(html|js|mjs|css)$/i.test(f))) {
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
        `Found forbidden backend call in ${path.relative(SITE_DIR, file)}`,
      );
    }
  }

  for (const file of listFilesRecursive(SRC_DIR).filter((f) => /\.(js|mjs|ts|tsx)$/i.test(f))) {
    const content = readFileSync(file, 'utf8');
    assert.equal(
      srcBackendPattern.test(content),
      false,
      `Found forbidden runtime backend call in ${path.relative(SITE_DIR, file)}`,
    );
  }
});

test('Security page documents 3-layer zero-trust boundary and out-of-scope threats with zero real secrets or internal hostnames', () => {
  ensureBuilt();

  const securityPath = findRouteFile('security');
  assert.ok(
    securityPath,
    'Expected built Security route at site/dist/security/index.html or site/dist/security.html',
  );

  const html = readFileSync(securityPath, 'utf8');
  const text = stripHtmlTags(html);

  // 3-layer zero-trust boundary documentation.
  assert.match(text, /\btsnet\b/i, 'Security page must document Tailscale tsnet transport layer');
  assert.match(
    text,
    /funnel[^.]{0,60}(?:off|disabled|never|not enabled)|(?:disable|no|without)\s+[^.]{0,20}funnel/i,
    'Security page must document that Tailscale Funnel is disabled/off',
  );
  assert.match(text, /\bWhoIs\b/i, 'Security page must document WhoIs identity verification');
  assert.match(
    text,
    /owner(?:_login|\s+lock|\s+identity|\s+only)/i,
    'Security page must document owner lock',
  );
  assert.match(
    text,
    /(?:5[\s-]?min(?:ute)?|five[\s-]?minute)/i,
    'Security page must document 5-minute pairing TTL',
  );
  assert.match(
    text,
    /(?:single[\s-]?use|one[\s-]?time|1[\s-]?time)[^.]{0,40}QR|QR[^.]{0,40}(?:single[\s-]?use|one[\s-]?time|1[\s-]?time)/i,
    'Security page must document single-use QR pairing',
  );
  assert.match(text, /\bHttpOnly\b/i, 'Security page must document HttpOnly session cookie');
  assert.match(
    text,
    /local[\s-]?only[^.]{0,40}YAML|YAML[^.]{0,40}local[\s-]?only|cannot\s+edit[^.]{0,30}YAML/i,
    'Security page must document local-only YAML configuration',
  );
  assert.match(text, /keychain/i, 'Security page must document OS keychain secret storage');

  // Explicit out-of-scope threats.
  assert.match(
    text,
    /out[\s-]of[\s-]scope/i,
    'Security page must include an explicit out-of-scope threats section',
  );
  assert.match(
    text,
    /compromised\s+(?:host|workstation|machine|device|os|tailscale)/i,
    'Security page out-of-scope threats must explicitly call out compromised host/workstation or Tailscale account',
  );

  // Zero real tokens/secrets or internal hostnames (placeholders only).
  assertNoRealSecrets(html, 'Security page HTML');
  for (const hostPattern of REAL_INTERNAL_HOST_PATTERNS) {
    const match = html.match(hostPattern);
    assert.equal(
      match,
      null,
      `Security page must use placeholders only, found real internal host/IP: ${match?.[0]}`,
    );
  }
});

test('Providers & Agents docs page contains copyable YAML examples that validate strictly against internal/config schema', () => {
  ensureBuilt();

  const providersPath = findRouteFile('providers');
  assert.ok(
    providersPath,
    'Expected built Providers route at site/dist/providers/index.html or site/dist/providers.html',
  );

  const html = readFileSync(providersPath, 'utf8');
  const text = stripHtmlTags(html);

  // Security hygiene: no real secrets or internal hostnames in docs examples.
  assertNoRealSecrets(html, 'Providers & Agents page HTML');
  for (const hostPattern of REAL_INTERNAL_HOST_PATTERNS) {
    const match = html.match(hostPattern);
    assert.equal(
      match,
      null,
      `Providers & Agents page must use placeholders only, found real internal host/IP: ${match?.[0]}`,
    );
  }

  // Must document local skills alongside custom agents and providers.
  assert.match(text, /\bskills?\b/i, 'Providers & Agents page must document local skills');
  assert.match(
    text,
    /(?:SKILL\.md|~\/\.roam\/skills|\.agents\/skills|local\s+skills)/i,
    'Providers & Agents page must explain how local skills are structured or loaded',
  );

  // Copy buttons for YAML examples.
  const copyPayloads = [
    ...html.matchAll(/<button\b[^>]*\bdata-copy=["']([^"']+)["'][^>]*>/gi),
  ].map((m) => decodeHtmlEntities(m[1]));
  assert.ok(
    copyPayloads.some((payload) => /^\s*agents:/m.test(payload)),
    'Providers & Agents page must include a copyable agents.yaml example (data-copy)',
  );
  assert.ok(
    copyPayloads.some((payload) => /^\s*providers:/m.test(payload)),
    'Providers & Agents page must include a copyable providers.yaml example (data-copy)',
  );

  // Extract all <pre><code>...</code></pre> blocks and validate every agents.yaml & providers.yaml block.
  const codeBlocks = [
    ...html.matchAll(/<pre\b[^>]*>\s*<code\b[^>]*>([\s\S]*?)<\/code>\s*<\/pre>/gi),
  ].map((m) => decodeHtmlEntities(m[1]).trim());

  assert.ok(codeBlocks.length >= 2, 'Expected at least 2 code blocks on Providers & Agents page');

  const allAgents = [];
  const allProviders = [];
  let agentBlockCount = 0;
  let providerBlockCount = 0;

  for (const [idx, block] of codeBlocks.entries()) {
    const firstNonCommentLine = block
      .split('\n')
      .map((l) => l.trim())
      .find((l) => l.length > 0 && !l.startsWith('#'));

    if (!firstNonCommentLine) continue;

    if (firstNonCommentLine.startsWith('agents:')) {
      agentBlockCount++;
      assertNoRealSecrets(block, `Providers page code block #${idx + 1} (agents.yaml)`);
      const parsed = parseRoamConfigYaml(block);
      const agents = validateAgentsBlock(parsed, `code block #${idx + 1}`);
      allAgents.push(...agents);
    } else if (firstNonCommentLine.startsWith('providers:')) {
      providerBlockCount++;
      assertNoRealSecrets(block, `Providers page code block #${idx + 1} (providers.yaml)`);
      const parsed = parseRoamConfigYaml(block);
      const providers = validateProvidersBlock(parsed, `code block #${idx + 1}`);
      allProviders.push(...providers);
    }
  }

  assert.ok(agentBlockCount >= 1, 'Expected at least one agents.yaml code block on Providers page');
  assert.ok(
    providerBlockCount >= 1,
    'Expected at least one providers.yaml code block on Providers page',
  );

  // Coverage of ACP + CLI/PTY protocols and required agents (claude, codex, agy, t3code, grok).
  assert.ok(
    allAgents.some((a) => a.protocol === 'acp'),
    'agents.yaml examples must include at least one ACP agent (protocol: acp)',
  );
  assert.ok(
    allAgents.some((a) => a.protocol === 'pty'),
    'agents.yaml examples must include at least one CLI/PTY agent (protocol: pty)',
  );

  for (const requiredAgent of ['claude', 'codex', 'agy', 't3code', 'grok']) {
    const re = new RegExp(requiredAgent, 'i');
    assert.ok(
      allAgents.some((a) => re.test(a.id) || re.test(a.command)),
      `agents.yaml examples must include a validated entry for "${requiredAgent}"`,
    );
  }

  // Coverage of OpenAI-compat providers (ollama, openrouter, litellm).
  for (const requiredProvider of ['ollama', 'openrouter', 'litellm']) {
    const re = new RegExp(requiredProvider, 'i');
    assert.ok(
      allProviders.some((p) => re.test(p.id) || re.test(p.base_url)),
      `providers.yaml examples must include a validated entry for "${requiredProvider}"`,
    );
  }
});
