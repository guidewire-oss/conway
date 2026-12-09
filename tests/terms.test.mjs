import test from 'node:test';
import assert from 'node:assert/strict';
import { TERMS, term, helpButton } from '../app/js/terms.js';

test('every glossary entry has a label and a plain-language first sentence', () => {
  for (const [id, t] of Object.entries(TERMS)) {
    assert.ok(t.label, `${id} has a label`);
    assert.ok(t.tip.length > 40, `${id} tip is substantial`);
    // First sentence must be understandable without the theory credit.
    const first = t.tip.split('. ')[0];
    assert.ok(first.length > 20, `${id} first sentence explains, not name-drops`);
  }
});

test('the affordance is a real button with a complete accessible name (WCAG 1.3.1 / F111)', () => {
  const html = term('rho');
  assert.match(html, /<button[^>]*class="(?:[^"<>]* )?help term-tip(?: [^"<>]*)?"/);
  assert.match(html, /aria-label="What does Load ρ mean\?"/);
  assert.match(html, /data-bs-title="/);
});

test('the term label renders beside the affordance when given', () => {
  const html = term('wip', 'WIP');
  assert.match(html, /WIP<button/);
  assert.ok(!term('wip').includes('WIP<'), 'no label by default — the term is already on screen');
});

test('unknown ids render nothing, never a broken affordance', () => {
  assert.equal(term('nonexistent'), '');
});

test('tooltip text stays a well-formed attribute value', () => {
  // Definitions are literals today, but the affordance interpolates them into
  // a double-quoted attribute — a raw double quote would break out of it.
  const html = term('weighted-late');
  const m = html.match(/data-bs-title="([^"]*)"/); // the regex only matches if no raw " inside
  assert.ok(m, 'data-bs-title value contains no raw double quote');
  assert.ok(!/undefined|NaN/.test(html), 'no leaked undefined');
});

test('inherited keys (toString, constructor) render nothing', () => {
  assert.equal(term('toString'), '');
  assert.equal(term('constructor'), '');
});

test('contextual help escapes topic names and explanations in their attributes', () => {
  const html = helpButton('An "estimate" <script>alert(1)</script>', 'Team "A" <img src=x>');
  assert.match(html, /aria-label="Explain Team &quot;A&quot; &lt;img src=x&gt;"/);
  assert.match(html, /data-bs-title="An &quot;estimate&quot; &lt;script&gt;alert\(1\)&lt;\/script&gt;"/);
  assert.doesNotMatch(html, /<script|<img/);
  assert.equal(helpButton('', 'missing explanation'), '');
  assert.ok(html.startsWith('<button'), 'Framework margin owns the contextual help gap');
});

test('glossary explanations preserve special characters without creating markup', () => {
  TERMS['acceptance-fixture']={label:'Atlas & "Beacon"',tip:'Use <accepted> evidence & "confirm" scope'};
  try {
    const html=term('acceptance-fixture','A & B');
    assert.match(html,/A &amp; B<button/);
    assert.match(html,/aria-label="What does Atlas &amp; &quot;Beacon&quot; mean\?"/);
    for(const attribute of ['title','data-bs-title'])assert.ok(html.includes(attribute+'="Use &lt;accepted&gt; evidence &amp; &quot;confirm&quot; scope"'));
    assert.doesNotMatch(html,/<accepted>/);
  } finally { delete TERMS['acceptance-fixture']; }
});

// specs/040-assistant-knowledge.md FR-001, FR-003: one glossary file that the
// page imports and the server reads.
test('the glossary file is one strict-JSON object the server can read without running it', async () => {
  const { readFileSync } = await import('node:fs');
  const source = readFileSync(new URL('../app/js/glossary.js', import.meta.url), 'utf8');
  assert.ok(source.startsWith('export default '), 'a module whose whole body is one default export');
  const parsed = JSON.parse(source.slice('export default '.length));
  assert.deepEqual(Object.keys(parsed), ['purpose', 'model', 'terms']);
  assert.deepEqual(Object.keys(parsed.terms), Object.keys(TERMS), 'the page shows exactly these entries');
});

test('entries that point at the guide name a section that exists, and no name is claimed twice', async () => {
  const { readFileSync } = await import('node:fs');
  const guide = readFileSync(new URL('../app/docs.html', import.meta.url), 'utf8');
  const claimed = new Map();
  for (const [id, t] of Object.entries(TERMS)) {
    if (t.guide) assert.ok(guide.includes(`id="${t.guide}"`), `${id} points at guide section ${t.guide}`);
    for (const name of [id, t.label, ...(t.aliases || []), ...(t.fields || [])]) {
      const key = String(name).toLowerCase().replace(/[^a-z0-9ρ]+/g, '');
      assert.ok(!claimed.has(key) || claimed.get(key) === id, `"${name}" names both ${claimed.get(key)} and ${id}`);
      claimed.set(key, id);
    }
  }
});

test('the Dependencies diagram and its load columns are defined, with how each is derived', () => {
  for (const id of ['rho', 'rho-now-after', 'network-node', 'network-ring', 'load-colours', 'demand-weeks', 'capacity-weeks']) {
    assert.ok(TERMS[id], `${id} is defined`);
    assert.ok(TERMS[id].derived?.length > 20, `${id} says how it is derived`);
    assert.equal(TERMS[id].guide, 'network-reading');
  }
  assert.match(TERMS['network-ring'].derived, /green at load 0\.3 or below/);
  assert.match(TERMS['network-ring'].derived, /red at load 0\.95 or above/);
  assert.match(TERMS['capacity-weeks'].derived, /tracks × weeks in the period × \(1 − capacity loss\)/);
  assert.deepEqual(TERMS.rho.fields, ['rho']);
});
