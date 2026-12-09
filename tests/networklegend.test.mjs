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

// Load counts what is left of work in flight (specs/039-plan-score.md,
// Decision 8); where part of a team's estimates was left out, the page says so.
test('a team with work already done in flight shows how much was left out', async () => {
  const { doneWeeksNoteHTML } = await import('../app/js/networklegend.js');
  const html = doneWeeksNoteHTML(30.4);
  assert.match(html, /data-done-weeks/);
  assert.match(html, /30\.4 weeks already done on work in flight are not counted/);
  assert.match(doneWeeksNoteHTML(0.3), /0\.3 weeks already done on work in flight are not counted/);
  assert.match(doneWeeksNoteHTML(0.04), /under 0\.1 weeks already done on work in flight are not counted/);
  assert.match(doneWeeksNoteHTML(29.96), />30 weeks already done/);
  assert.equal(doneWeeksNoteHTML(1), '<span class="hint d-block" data-done-weeks>1 week already done on work in flight is not counted</span>');
});

test('a team with nothing done in flight shows no note', async () => {
  const { doneWeeksNoteHTML } = await import('../app/js/networklegend.js');
  for (const v of [0, undefined, null, -2, Number.NaN]) assert.equal(doneWeeksNoteHTML(v), '');
});

test('the glossary says load, the circle number and capacity count the weeks left', () => {
  for (const id of ['demand-weeks', 'network-node', 'rho', 'score-capacity']) {
    const e = TERMS[id];
    assert.match(`${e.tip} ${e.derived || ''}`, /in flight/, `${id} mentions work in flight`);
  }
  assert.match(TERMS['demand-weeks'].derived, /less the share already done/);
  assert.ok(TERMS['demand-weeks'].aliases.includes('weeks left'));
});
