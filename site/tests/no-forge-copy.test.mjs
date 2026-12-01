import test from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import path from 'node:path';
import { fileURLToPath } from 'node:url';

const __dirname = path.dirname(fileURLToPath(import.meta.url));
const SITE_INDEX = path.resolve(__dirname, '..', 'index.html');

function stripHtmlTags(html) {
  return html
    .replace(/<script\b[^>]*>[\s\S]*?<\/script>/gi, ' ')
    .replace(/<style\b[^>]*>[\s\S]*?<\/style>/gi, ' ')
    .replace(/<[^>]+>/g, ' ')
    .replace(/\s+/g, ' ')
    .trim();
}

test('site/index.html contains no custom forge integration claims', () => {
  const html = readFileSync(SITE_INDEX, 'utf8');
  const pageText = stripHtmlTags(html);

  assert.doesNotMatch(
    pageText,
    /\bforges?\b/i,
    'site/index.html must not advertise forge integrations',
  );
  assert.doesNotMatch(
    html,
    /\bforges?\b/i,
    'site/index.html markup must not reference forge integrations',
  );
});

test('site/index.html highlights voice-first local agent control with MCP', () => {
  const html = readFileSync(SITE_INDEX, 'utf8');
  const pageText = stripHtmlTags(html);

  assert.match(
    pageText,
    /\bvoice\b/i,
    'site/index.html must highlight voice-first control',
  );
  assert.match(
    pageText,
    /\bMCP\b/,
    'site/index.html must highlight MCP support',
  );
  assert.match(
    pageText,
    /\bagent/i,
    'site/index.html must describe local agent control',
  );
});
