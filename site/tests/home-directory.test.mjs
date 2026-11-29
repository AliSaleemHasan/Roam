import test from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import path from 'node:path';
import { fileURLToPath } from 'node:url';

const __dirname = path.dirname(fileURLToPath(import.meta.url));
const SITE_DIR = path.resolve(__dirname, '..');

const PAGES = [
  { name: 'Providers', file: 'providers/index.html' },
  { name: 'Security', file: 'security/index.html' },
];

function readPage(page) {
  return readFileSync(path.join(SITE_DIR, page.file), 'utf8');
}

test('providers and security pages do not contain ~/', () => {
  for (const page of PAGES) {
    const html = readPage(page);
    assert.equal(
      html.includes('~/'),
      false,
      `${page.name} (${page.file}) must not contain ~/`,
    );
  }
});

test('providers and security pages say home directory', () => {
  for (const page of PAGES) {
    const html = readPage(page);
    assert.ok(
      html.includes('home directory'),
      `${page.name} (${page.file}) must say home directory`,
    );
  }
});

test('providers and security pages still mention .roam', () => {
  for (const page of PAGES) {
    const html = readPage(page);
    assert.ok(
      html.includes('.roam'),
      `${page.name} (${page.file}) must still mention .roam`,
    );
  }
});
