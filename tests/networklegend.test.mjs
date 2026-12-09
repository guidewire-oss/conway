// The Dependencies view explains its own marks from the glossary
// (specs/040-assistant-knowledge.md:284): the same text the assistant reads.
import test from 'node:test';
import assert from 'node:assert/strict';
import { networkLegendHTML, loadTableHeadHTML, loadColoursHTML } from '../app/js/networklegend.js';
import { TERMS } from '../app/js/terms.js';

const tipOf = (id) => TERMS[id].tip.replace(/&/g, '&amp;').replace(/</g, '&lt;').replace(/>/g, '&gt;').replace(/"/g, '&quot;');

test('the network legend explains the node and the ring from the glossary', () => {
  const html = networkLegendHTML('before');
  assert.ok(html.includes(tipOf('network-node')), 'node number and size');
  assert.ok(html.includes(tipOf('network-ring')), 'ring colour');
  assert.ok(html.includes('aria-label="What does Ring colour mean?"'));
  assert.ok(html.includes('showing <b>current inputs</b>'));
  assert.ok(networkLegendHTML('after').includes('showing <b>with levers</b>'));
});

test('the load table names its columns and explains now and after', () => {
  const html = loadTableHeadHTML();
  assert.ok(html.startsWith('<thead>') && html.endsWith('</thead>'));
  for (const heading of ['Pod', 'ρ now', 'ρ after', 'Weeks asked', '/ available', 'Tracks']) {
    assert.ok(html.includes(heading), heading);
  }
  for (const id of ['rho-now-after', 'demand-weeks', 'capacity-weeks', 'tracks']) {
    assert.ok(html.includes(tipOf(id)), id);
  }
  assert.equal((html.match(/scope="col"/g) || []).length, 5);
});

test('the colour key explains load and its colours from the glossary', () => {
  const html = loadColoursHTML();
  assert.ok(html.includes(tipOf('rho')));
  assert.ok(html.includes(tipOf('load-colours')));
  assert.ok(!/0\.85|1 or more/.test(html.replace(/(data-bs-title|title)="[^"]*"/g, '')), 'the thresholds are written once, in the glossary');
});
