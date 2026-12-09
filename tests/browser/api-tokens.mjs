// Real-browser journey for specs/037-api-access-tokens.md:64, launched by
// server/apitokens_browser_test.go against an isolated database. A manager
// creates an access token, a program uses it to read and is refused a write,
// and revoking it cuts the program off.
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

// What a program does with the token: only the header. Conway keeps a
// session in the page's storage, not in a cookie, so this fetch carries no
// session; credentials are omitted as well so that stays true.
const asProgram = (token, method, path, body) => page.evaluate(async ({ token, method, path, body }) => {
  const r = await fetch(path, { method, credentials: 'omit', headers: { Authorization: `Bearer ${token}`, 'Content-Type': 'application/json' }, body });
  const text = await r.text();
  let json = null;
  try { json = JSON.parse(text); } catch { /* a refusal is plain text */ }
  return { status: r.status, text: text.slice(0, 300), json };
}, { token, method, path, body });

try {
  await page.goto(`${base}?view=plan&plan=${plan}`);
  await page.locator('#login-user').fill(process.env.CONWAY_TEST_USERNAME);
  await page.locator('#login-pass').fill(process.env.CONWAY_TEST_PASSWORD);
  await page.locator('#signin-form button[type=submit]').click();
  await page.locator('#announcements-overlay').waitFor({ state: 'visible' });
  await readAllUpdates(page);
  // The announcement names the feature and opens the guide (FR-013).
  await chooseUpdate(page, 'Read your plans from a program');
  await page.getByText('Create a read-only access token', { exact: false }).waitFor();
  await page.keyboard.press('Escape');
  await page.locator('#announcements-overlay').waitFor({ state: 'hidden' });

  // The panel opens from beside the person's name and starts empty.
  await page.locator('#auth-tokens').click();
  const panel = page.locator('#tokens-overlay');
  await panel.getByRole('heading', { name: 'API access tokens' }).waitFor();
  await panel.getByText('No access tokens yet.').waitFor();
  assert.match(await panel.textContent(), /read-only/);

  // A name is required: the browser holds the form.
  await panel.locator('#token-create').click();
  assert.equal(await panel.locator('#token-new-value').count(), 0, 'no token without a name');

  // AC 1.1: the token is shown once, with that said.
  await panel.locator('#token-name').fill('report job');
  await panel.locator('#token-days').selectOption('7');
  await panel.locator('#token-create').click();
  const shown = panel.locator('#token-new-value');
  await shown.waitFor();
  const token = await shown.inputValue();
  assert.match(token, /^cwy_[A-Za-z0-9_-]{43}$/);
  await panel.getByText('It is not stored and will not be shown again', { exact: false }).waitFor();
  await panel.locator('#token-status').getByText('Created "report job".').waitFor();

  // AC 3.1: the list identifies it by name and prefix, never by the token.
  const row = panel.locator('#token-list tbody tr');
  await row.waitFor();
  assert.equal(await row.count(), 1);
  const listed = await panel.locator('#token-list').innerHTML();
  assert.ok(listed.includes('report job') && listed.includes(token.slice(0, 12)));
  assert.ok(!listed.includes(token), 'the list never carries the token');
  assert.match(await row.textContent(), /never/, 'not used yet');

  // The same name again is refused, and says why.
  await panel.locator('#token-name').fill('report job');
  await panel.locator('#token-create').click();
  await panel.locator('#token-status[role=alert]').getByText('already have an access token named', { exact: false }).waitFor();

  // AC 1.2, 2.2: the program reads and computes as its owner.
  const read = await asProgram(token, 'GET', `/api/plan/${plan}`);
  assert.equal(read.status, 200);
  assert.equal(read.json.id, plan, 'the token read its owner\'s plan, not just any answer');
  assert.equal(read.json.owner, process.env.CONWAY_TEST_USERNAME);
  const scheduled = await asProgram(token, 'POST', `/api/plan/${plan}/schedule`, '{}');
  assert.equal(scheduled.status, 200);
  assert.ok(Array.isArray(scheduled.json.initiatives), 'the schedule was computed');
  // A read that saves is refused too: opening a plan's sites seeds and stores them.
  const seeding = await asProgram(token, 'GET', `/api/plan/${plan}/sites`);
  assert.equal(seeding.status, 403);
  assert.match(seeding.text, /access tokens are read-only/);
  // AC 2.1: and is refused a write, with the reason.
  const write = await asProgram(token, 'PATCH', `/api/plan/${plan}`, JSON.stringify({ name: 'renamed by a program' }));
  assert.equal(write.status, 403);
  assert.match(write.text, /access tokens are read-only/);
  // AC 3.3: a token cannot manage tokens.
  assert.equal((await asProgram(token, 'GET', '/api/tokens')).status, 403);

  // Closing the panel forgets the token, by Escape as much as by the button;
  // reopening shows the list and its use.
  await page.keyboard.press('Escape');
  await panel.waitFor({ state: 'hidden' });
  assert.ok(!(await panel.innerHTML()).includes(token), 'Escape forgets the token too');
  await page.locator('#auth-tokens').click();
  await row.waitFor();
  assert.equal(await panel.locator('#token-new-value').count(), 0, 'the token is not shown again');
  assert.ok(!(await panel.innerHTML()).includes(token));
  assert.doesNotMatch(await row.textContent(), /never/, 'the use was recorded');

  // AC 3.2: revoking asks once more, then cuts the program off at once.
  const revoke = row.getByRole('button', { name: 'Revoke the access token report job' });
  await revoke.click();
  assert.equal(await revoke.textContent(), 'Revoke now?');
  assert.equal((await asProgram(token, 'GET', `/api/plan/${plan}`)).status, 200, 'one press revokes nothing');
  await revoke.click();
  await panel.locator('#token-status').getByText('Token revoked.', { exact: false }).waitFor();
  await panel.getByText('No access tokens yet.').waitFor();
  const after = await asProgram(token, 'GET', `/api/plan/${plan}`);
  assert.equal(after.status, 401);
  assert.match(after.text, /revoked/);

  assert.deepEqual(errors, []);
  console.log('api tokens browser journey passed');
} finally {
  await browser.close();
}
