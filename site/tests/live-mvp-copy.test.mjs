import test from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import path from 'node:path';
import { fileURLToPath } from 'node:url';

const __dirname = path.dirname(fileURLToPath(import.meta.url));
const SITE_INDEX = path.resolve(__dirname, '..', 'index.html');
const PROVIDERS_INDEX = path.resolve(__dirname, '..', 'providers', 'index.html');

function stripHtmlTags(html) {
  return html
    .replace(/<script\b[^>]*>[\s\S]*?<\/script>/gi, ' ')
    .replace(/<style\b[^>]*>[\s\S]*?<\/style>/gi, ' ')
    .replace(/<[^>]+>/g, ' ')
    .replace(/\s+/g, ' ')
    .trim();
}

function readPage(file) {
  const html = readFileSync(file, 'utf8');
  return { html, text: stripHtmlTags(html) };
}

function assertNoForge(fileLabel, html, text) {
  assert.doesNotMatch(
    text,
    /\bforges?\b/i,
    `${fileLabel} must not advertise forge integrations`,
  );
  assert.doesNotMatch(
    html,
    /\bforges?\b/i,
    `${fileLabel} markup must not reference forge integrations`,
  );
}

test('overview describes a CLI terminal and a local-model scan or connect', () => {
  const { html, text } = readPage(SITE_INDEX);

  assertNoForge('site/index.html', html, text);
  assert.doesNotMatch(
    text,
    /not a narrow terminal/i,
    'site/index.html must not say the phone view is "not a narrow terminal"',
  );
  assert.doesNotMatch(
    text,
    /(?:mobile|phone) view\b[^.]{0,180}\bnot\b[^.]{0,60}\bterminal\b/i,
    'site/index.html must not claim the mobile view is not a terminal',
  );
  assert.match(
    text,
    /(?:\bCLI sessions?\b[^.]{0,160}\bterminal\b|\bterminal\b[^.]{0,160}\bCLI sessions?\b)/i,
    'site/index.html must mention a terminal for a CLI session',
  );
  assert.match(
    text,
    /(?:(?:\b(?:re)?scan(?:ning)?\b|\bconnect(?:ing)?\b)[^.]{0,200}(?:\bOllama\b|\bLM Studio\b|\bOpenAI-compatible\b)|(?:\bOllama\b|\bLM Studio\b|\bOpenAI-compatible\b)[^.]{0,200}(?:\b(?:re)?scan(?:ning)?\b|\bconnect(?:ing)?\b))/i,
    'site/index.html must mention scanning or connecting Ollama, LM Studio, or another OpenAI-compatible address',
  );
});

test('providers describes supports_audio as an audio turn', () => {
  const { html, text } = readPage(PROVIDERS_INDEX);

  assertNoForge('site/providers/index.html', html, text);
  assert.doesNotMatch(
    text,
    /transcrib/i,
    'site/providers/index.html must not say transcribe',
  );
  assert.doesNotMatch(
    html,
    /transcrib/i,
    'site/providers/index.html markup must not say transcribe',
  );

  const defined = html.match(/<dt>\s*supports_audio\s*<\/dt>\s*<dd>([\s\S]*?)<\/dd>/i);
  assert.ok(defined, 'site/providers/index.html must define supports_audio');
  const description = stripHtmlTags(defined[1]);
  assert.match(
    description,
    /accept(?:s|ing)? an audio turn/i,
    'supports_audio must be described as accepting an audio turn',
  );
});
