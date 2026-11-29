import test from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import path from 'node:path';
import { fileURLToPath } from 'node:url';

const __dirname = path.dirname(fileURLToPath(import.meta.url));
const SITE_DIR = path.resolve(__dirname, '..');
// Source page, not site/dist. Do not require a models key in an agents.yaml
// example: docs.test.mjs rejects unknown agent keys.
const PROVIDERS_SOURCE = path.join(SITE_DIR, 'providers', 'index.html');

function fieldLists(html) {
  const lists = [];
  const re = /<dl class="field-list">([\s\S]*?)<\/dl>/g;
  let match = re.exec(html);
  while (match !== null) {
    lists.push(match[1]);
    match = re.exec(html);
  }
  return lists;
}

function agentFieldList(html) {
  const lists = fieldLists(html).filter(
    (list) => list.includes('<dt>command</dt>') && list.includes('<dt>protocol</dt>'),
  );
  assert.equal(lists.length, 1, 'expected one agent field list on the providers page');
  return lists[0];
}

test('agent field list names optional models as the ids that agent provides', () => {
  assert.equal(PROVIDERS_SOURCE.includes(`${path.sep}dist${path.sep}`), false);
  const html = readFileSync(PROVIDERS_SOURCE, 'utf8');
  const agentFields = agentFieldList(html);
  const entry =
    /<dt>\s*(?:<code>)?\s*models\s*(?:<\/code>)?\s*<\/dt>\s*<dd>([\s\S]*?)<\/dd>/i.exec(
      agentFields,
    );
  assert.ok(
    entry,
    'agent field list must name optional models as the ids that agent provides',
  );
  const description = entry[1].replace(/<[^>]+>/g, ' ').replace(/\s+/g, ' ').trim();
  assert.match(description, /optional/i);
  assert.match(
    description,
    /(?:model )?ids? (?:that )?(?:this |the )?agent provides/i,
  );
});
