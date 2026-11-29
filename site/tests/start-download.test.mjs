import test from 'node:test';
import assert from 'node:assert/strict';
import { execFileSync } from 'node:child_process';
import { existsSync, readFileSync } from 'node:fs';
import path from 'node:path';
import { fileURLToPath } from 'node:url';

const __dirname = path.dirname(fileURLToPath(import.meta.url));
const SITE_DIR = path.resolve(__dirname, '..');
const PACKAGE_JSON = path.join(SITE_DIR, 'package.json');
const DIST_INDEX = path.join(SITE_DIR, 'dist', 'index.html');

const LATEST_RELEASE = 'https://github.com/roam-dev/roam/releases/latest';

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

test('built Start section offers a per-system download instead of curl piped to sh', () => {
  ensureBuilt();

  const html = readFileSync(DIST_INDEX, 'utf8');
  const startHtml = startSectionHtml(html);
  const startText = stripHtmlTags(startHtml);

  assert.doesNotMatch(
    startHtml,
    /\| sh/,
    'built Start section still contains `| sh` from the curl pipe',
  );
  assert.doesNotMatch(
    startHtml,
    /install\.sh/i,
    'built Start section must not contain install.sh',
  );
  assert.doesNotMatch(
    startHtml,
    /\bcurl\b/i,
    'built Start section must not contain curl',
  );
  assert.ok(
    startHtml.includes(LATEST_RELEASE),
    `built Start section must contain ${LATEST_RELEASE}`,
  );
  assert.match(
    startHtml,
    /href\s*=\s*["']https:\/\/github\.com\/roam-dev\/roam\/releases\/latest\/?["']/i,
    `built Start section must link to ${LATEST_RELEASE}`,
  );
  assert.match(
    startText,
    /Windows uses a zip/i,
    'built Start section must say Windows uses a zip',
  );
  assert.match(
    startText,
    /program is roam\.exe/i,
    'built Start section must say the program is roam.exe',
  );
  assert.match(
    startText,
    /macOS and Linux use a tar\.gz/i,
    'built Start section must say macOS and Linux use a tar.gz',
  );
  assert.match(startText, /\broam init\b/, 'built Start section must still contain roam init');
  assert.match(startText, /\broam up\b/, 'built Start section must still contain roam up');
});
