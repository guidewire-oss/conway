// Real-browser journey for specs/040-assistant-knowledge.md, launched by
// server/knowledge_browser_test.go against an isolated database. The
// Dependencies view explains its own marks from the glossary, and an access
// token reads the same words, and the guide, from Conway.
import assert from 'node:assert/strict';
import { chooseUpdate, readAllUpdates } from './announcement-navigation.mjs';

const { chromium } = await import(process.env.PLAYWRIGHT_MODULE || 'playwright');
const browser = await chromium.launch({
  headless: true,
  ...(process.env.PLAYWRIGHT_BROWSER_CHANNEL ? { channel: process.env.PLAYWRIGHT_BROWSER_CHANNEL } : {}),
  ...(process.env.PLAYWRIGHT_EXECUTABLE_PATH ? { executablePath: process.env.PLAYWRIGHT_EXECUTABLE_PATH } : {}),
});
const page = await browser.newPage({ viewport: { width: 1280, height: 960 } });
const errors = [];
page.on('pageerror', (e) => errors.push(e.message));
page.setDefaultTimeout(10000);
const base = process.env.CONWAY_TEST_BASE_URL, plan = process.env.CONWAY_TEST_PLAN_ID;

const read = async (path, token) => {
  const r = await fetch(`${base}${path}`, { headers: { Authorization: `Bearer ${token}` } });
  return { status: r.status, text: await r.text() };
};
const tipOf = async (name) => {
  const button = page.getByRole('button', { name, exact: true });
  await button.focus();
  const tooltip = page.locator('.tooltip.show');
  await tooltip.waitFor();
  const text = (await tooltip.textContent()).trim();
  await button.blur();
  await tooltip.waitFor({ state: 'detached' });
  return text;
};

try {
  // Sign in; the announcement names the feature and opens the Dependencies view.
  await page.goto(`${base}?view=plan&plan=${plan}&planView=order`);
  await page.locator('#login-user').fill(process.env.CONWAY_TEST_USERNAME);
  await page.locator('#login-pass').fill(process.env.CONWAY_TEST_PASSWORD);
  await page.locator('#signin-form button[type=submit]').click();
  await page.locator('#announcements-overlay').waitFor({ state: 'visible' });
  await readAllUpdates(page);
  await chooseUpdate(page, 'Read the Dependencies diagram with help beside it');
  await page.locator('[data-announcement-action="assistant-knowledge-v1"]').click();
  await page.locator('#plan-view-network[aria-pressed=true]').waitFor();
  await page.locator('#plan-svg circle').first().waitFor();

  // Keyboard only: each mark of the diagram and each load column explains
  // itself (FR-003), and the old unexplained shorthand is gone.
  const ring = await tipOf('What does Ring colour mean?');
  assert.match(ring, /ring shows its load/);
  const node = await tipOf('What does Team node mean?');
  assert.match(node, /number inside is the weeks of work still asked of that team, counting only what is left of work in flight/);
  const nowAfter = await tipOf('What does ρ now and ρ after mean?');
  assert.match(nowAfter, /what-if levers/);
  assert.match(await tipOf('What does Load colours mean?'), /red at 1 or more/);
  const card = await page.locator('.plan-constraints').textContent();
  assert.ok(!/demand\/cap/.test(card), 'the load table names its columns in words');

  // An access token reads the same words from Conway (AC 4.1, AC 4.3): what a
  // tool server gives an assistant is what the page shows.
  const token = await page.evaluate(async () => {
    const r = await fetch('/api/tokens', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json', Authorization: `Bearer ${localStorage.getItem('conway_token')}` },
      body: JSON.stringify({ name: 'guide journey', expiresInDays: 1 }),
    });
    return (await r.json()).token;
  });
  assert.ok(token, 'a token was created');

  const about = await read('/api/knowledge', token);
  assert.equal(about.status, 200, about.text);
  const info = JSON.parse(about.text);
  assert.ok(info.purpose.length > 80 && info.version, 'purpose and version');
  assert.ok(info.sections.some((s) => s.id === 'network-reading'), 'the guide lists the diagram section');

  for (const [asked, shown] of [['red circle', ring], ['P now', nowAfter], ['network-node', node]]) {
    const r = await read(`/api/knowledge/glossary?term=${encodeURIComponent(asked)}`, token);
    assert.equal(r.status, 200, r.text);
    const { entry, version } = JSON.parse(r.text);
    assert.equal(entry.tip, shown, `"${asked}" is defined in the words the page shows`);
    assert.ok(entry.derived.length > 20, `"${asked}" says how it is derived`);
    assert.equal(entry.guide, 'network-reading');
    assert.equal(version, info.version);
  }
  const field = JSON.parse((await read('/api/knowledge/glossary?term=commitWeek', token)).text);
  assert.equal(field.entry.id, 'commit', 'a field name from a tool result finds its entry');

  const unknown = await read('/api/knowledge/glossary?term=utilizaton', token);
  assert.equal(unknown.status, 404);
  assert.match(unknown.text, /has no term "utilizaton"\. Closest: Load ρ \(rho\)/);

  const found = JSON.parse((await read('/api/knowledge/guide?q=ring+colour', token)).text);
  assert.equal(found.matches[0].id, 'network-reading', 'the search finds the section that explains the ring');
  const section = JSON.parse((await read('/api/knowledge/guide/network-reading', token)).text);
  assert.match(section.text, /Mark: Colour of the ring; What it shows: The team's load/);
  assert.equal(section.address, 'docs.html#network-reading');

  // The token still reaches nothing else, and says why (AC 4.3).
  const outside = await read('/api/game/new', token);
  assert.equal(outside.status, 403);
  assert.match(outside.text, /access tokens can read their identity, plans, and Conway's guide and glossary only/);
  const noToken = await fetch(`${base}/api/knowledge`);
  assert.equal(noToken.status, 401, 'the guide routes still need a sign-in or a token');

  assert.deepEqual(errors, []);
  console.log('assistant knowledge browser journey passed');
} finally {
  await browser.close();
}
