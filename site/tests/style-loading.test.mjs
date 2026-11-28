import test from 'node:test';
import assert from 'node:assert/strict';
import { execFileSync } from 'node:child_process';
import { existsSync, readFileSync } from 'node:fs';
import path from 'node:path';
import { fileURLToPath } from 'node:url';

const __dirname = path.dirname(fileURLToPath(import.meta.url));
const SITE_DIR = path.resolve(__dirname, '..');
const DIST_DIR = path.join(SITE_DIR, 'dist');

const ROUTES = [
  { name: 'Landing', src: 'index.html', dist: 'index.html' },
  { name: 'Security', src: 'security/index.html', dist: 'security/index.html' },
  { name: 'Providers', src: 'providers/index.html', dist: 'providers/index.html' },
];

let built = false;
function ensureBuilt() {
  if (!built) {
    execFileSync('npm', ['run', 'build'], {
      cwd: SITE_DIR,
      encoding: 'utf8',
      stdio: 'pipe',
    });
    built = true;
  }
}

function getHeadHtml(html) {
  const match = html.match(/<head\b[^>]*>([\s\S]*?)<\/head>/i);
  assert.ok(match, 'Expected <head> element in HTML');
  return match[1];
}

test('source HTML pages link stylesheet directly in <head> instead of JS-injecting CSS from main.ts', () => {
  for (const route of ROUTES) {
    const html = readFileSync(path.join(SITE_DIR, route.src), 'utf8');
    const head = getHeadHtml(html);
    assert.match(
      head,
      /<link\b[^>]*rel=["']stylesheet["'][^>]*href=["']\/src\/styles\/landing\.css["'][^>]*>/i,
      `${route.name} (${route.src}) must link /src/styles/landing.css in <head> to prevent dev FOUC`,
    );
  }

  const mainTs = readFileSync(path.join(SITE_DIR, 'src/main.ts'), 'utf8');
  assert.doesNotMatch(
    mainTs,
    /import\s+['"][^'"]+\.css['"]/,
    'src/main.ts must not import CSS via JS; CSS must load from <head>',
  );
});

test('built HTML loads CSS before JS, has no runtime @import, and avoids content-visibility on above-the-fold hero', () => {
  ensureBuilt();

  const seenCss = new Set();
  for (const route of ROUTES) {
    const distPath = path.join(DIST_DIR, route.dist);
    assert.ok(existsSync(distPath), `Missing built route ${route.dist}`);
    const html = readFileSync(distPath, 'utf8');
    const head = getHeadHtml(html);

    const cssMatch = head.match(/<link\b[^>]*rel=["']stylesheet["'][^>]*href=["']([^"']+)["'][^>]*>/i);
    assert.ok(cssMatch, `${route.name}: expected built <link rel="stylesheet"> in <head>`);

    const scriptIndex = head.search(/<script\b/i);
    if (scriptIndex !== -1) {
      assert.ok(
        cssMatch.index < scriptIndex,
        `${route.name}: <link rel="stylesheet"> must appear before <script> in <head>`,
      );
    }

    const cssFile = path.resolve(path.dirname(distPath), cssMatch[1]);
    assert.ok(existsSync(cssFile), `${route.name}: referenced stylesheet ${cssMatch[1]} missing`);
    seenCss.add(cssFile);
  }

  for (const cssFile of seenCss) {
    const css = readFileSync(cssFile, 'utf8');
    assert.doesNotMatch(
      css,
      /@import\b/i,
      `Built CSS (${path.basename(cssFile)}) must not contain runtime @import chains`,
    );
    assert.doesNotMatch(
      css,
      /\.hero\s*\{[^}]*content-visibility\s*:\s*auto/i,
      'Above-the-fold .hero must not use content-visibility: auto',
    );
  }
});

test('vite pre-bundles three to prevent dev-mode full-page reload flashes', () => {
  const viteConfig = readFileSync(path.join(SITE_DIR, 'vite.config.ts'), 'utf8');
  assert.match(
    viteConfig,
    /optimizeDeps\s*:\s*\{[\s\S]*include\s*:\s*\[[^\]]*['"]three['"]/,
    'vite.config.ts must pre-include "three" in optimizeDeps to prevent dev-mode reload flashes',
  );
});
