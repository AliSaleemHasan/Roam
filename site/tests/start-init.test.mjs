import test from 'node:test';
import assert from 'node:assert/strict';
import { execFileSync } from 'node:child_process';
import { existsSync, readFileSync } from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import { fileURLToPath } from 'node:url';

const __dirname = path.dirname(fileURLToPath(import.meta.url));
const SITE_DIR = path.resolve(__dirname, '..');
const PACKAGE_JSON = path.join(SITE_DIR, 'package.json');
const DIST_INDEX = path.join(SITE_DIR, 'dist', 'index.html');
const SOURCE_INDEX = path.join(SITE_DIR, 'index.html');
const PLACEHOLDER_ROOT = '/home/you/code';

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
  assert.ok(existsSync(DIST_INDEX), `Expected static build output at ${DIST_INDEX}`);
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

function startSectionHtml(html) {
  const match = html.match(/<section\b[^>]*\bid=["']start["'][^>]*>[\s\S]*?<\/section>/i);
  assert.ok(match, 'Built page must include <section id="start">');
  return match[0];
}

function copyButtonValues(html) {
  const values = [];
  for (const match of html.matchAll(/<button\b([^>]*)>/gi)) {
    const attrs = parseAttributes(match[1]);
    if ('data-copy' in attrs) values.push(attrs['data-copy']);
  }
  return values;
}

test('site/index.html source does not call fetch', () => {
  const source = readFileSync(SOURCE_INDEX, 'utf8');
  assert.doesNotMatch(
    source,
    /\bfetch\s*\(/,
    'site/index.html must stay static and must not call fetch(',
  );
});

test('built Start section shows roam init, a workspace_roots example, and keeps roam up', () => {
  ensureBuilt();

  const html = readFileSync(DIST_INDEX, 'utf8');
  const startHtml = startSectionHtml(html);
  const startText = stripHtmlTags(startHtml);
  const home = os.homedir();

  assert.match(startText, /\broam up\b/, 'Start section must still show roam up');
  assert.match(startText, /\bQR\b/, 'Start section must still show the QR step');

  if (home && !PLACEHOLDER_ROOT.startsWith(home)) {
    assert.equal(
      startText.includes(home),
      false,
      `Start section must use a placeholder path such as ${PLACEHOLDER_ROOT}, not this machine's home directory`,
    );
  }

  assert.match(
    startText,
    /\broam init\b/,
    'Start section must show the command `roam init`',
  );

  const copyValues = copyButtonValues(startHtml);
  assert.ok(
    copyValues.includes('roam init'),
    `Start section must include a copy button whose data-copy is \`roam init\` (found: ${copyValues.join(' | ') || 'none'})`,
  );

  assert.match(
    startText,
    /\bworkspace_roots\b/,
    'Start section must show the workspace_roots key',
  );
  assert.match(
    startText,
    /config\.yaml/,
    'Start section must show a config.yaml example',
  );
  assert.match(
    startText,
    /project path must be inside one of those directories/i,
    'Start section must say a project path must be inside one of those directories',
  );
  assert.ok(
    startText.includes(PLACEHOLDER_ROOT),
    `Start section example path must be the placeholder ${PLACEHOLDER_ROOT}`,
  );
});
