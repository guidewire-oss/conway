// Real-browser journey for specs/035-living-plan-history.md:85, launched by
// server/planhistory_browser_test.go against an isolated database. The plan
// arrives with two seeded checkpoints; this script reads them, recovers from a
// failed request, then makes one real edit and finds the new checkpoint.
import assert from 'node:assert/strict';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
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
const base = process.env.CONWAY_TEST_BASE_URL, plan = process.env.CONWAY_TEST_PLAN_ID, empty = process.env.CONWAY_TEST_EMPTY_PLAN_ID;
const artifacts = process.env.CONWAY_TEST_ARTIFACT_DIR || tmpdir();
const result = page.locator('[data-history-result]'), status = page.locator('[data-history-status]');
const ready = () => status.getByText('Comparison ready', { exact: false }).waitFor();

try {
  // Sign in on the plan. The announcement names the feature and its action
  // opens the History tab of the open plan (FR-015).
  await page.goto(`${base}?view=plan&plan=${plan}&planView=order`);
  await page.locator('#login-user').fill(process.env.CONWAY_TEST_USERNAME);
  await page.locator('#login-pass').fill(process.env.CONWAY_TEST_PASSWORD);
  await page.locator('#signin-form button[type=submit]').click();
  await page.locator('#announcements-overlay').waitFor({ state: 'visible' });
  await readAllUpdates(page);
  await chooseUpdate(page, 'See how your plan changed');
  await page.locator('[data-announcement-action="plan-history-v1"]').click();
  await page.locator('#view-history[aria-pressed=true]').waitFor();
  assert.equal(new URL(page.url()).searchParams.get('planView'), 'history', 'the link restores the tab (AC 2.1)');
  await ready();
  const from = page.locator('#history-from'), to = page.locator('#history-to');
  assert.equal(await from.locator('option').count(), 3, 'working plan and two checkpoints');
  assert.equal(await to.inputValue(), 'working');
  const latest = await from.inputValue();
  assert.match(latest, /^checkpoint:\d+$/);

  // Default: latest checkpoint to now. Only the added initiative separates them (AC 2.3).
  assert.match(await result.textContent(), /Initiatives added \(1\)/);
  assert.match(await result.textContent(), /Audit export/);
  assert.match(await result.textContent(), /recomputed from each point's stored inputs/);

  // Oldest checkpoint to now also shows the scope growth and its later date (AC 2.2, 2.5).
  const oldest = await from.locator('option').last().getAttribute('value');
  await from.selectOption(oldest);
  assert.equal(await result.textContent(), '', 'a changed selection clears the previous comparison');
  await page.locator('[data-history-run]').click();
  await ready();
  const row = result.getByRole('row', { name: /Checkout redesign/ });
  assert.match(await row.textContent(), /Estimate \(Beacon\): 4 weeks → 9 weeks/);
  assert.match(await row.textContent(), /5 weeks later/);
  assert.match(await page.locator('[data-history-summary]').textContent(), /2 → 3/);
  assert.equal(await result.getByRole('columnheader').count(), 5);

  // Keyboard: the comparison runs from the form without a pointer.
  await from.focus();
  await page.keyboard.press('Enter');
  await ready();

  // The same point twice is refused in place.
  await to.selectOption(oldest);
  await page.locator('[data-history-run]').click();
  await page.locator('[data-history-status][role=alert]').waitFor();
  assert.match(await status.textContent(), /two different points/);
  assert.equal(await result.textContent(), '');
  await to.selectOption('working');

  // A failed request keeps the selection and can be retried.
  const compareURL = `${base}/api/plan/${plan}/history/compare?*`;
  await page.route(compareURL, (route) => route.fulfill({ status: 503, body: 'History is unavailable' }));
  await page.locator('[data-history-run]').click();
  await page.locator('[data-history-status][role=alert]').waitFor();
  assert.match(await status.textContent(), /History is unavailable Retry the comparison/);
  assert.equal(await from.inputValue(), oldest);
  await page.unroute(compareURL);
  await page.locator('[data-history-run]').click();
  await ready();

  // A reply that lands while another top-level tab is in front still renders.
  // The history list is held until the manager has left the Plan tab, so the
  // reply provably arrives while Plan is not in front.
  const historyURL = `${base}/api/plan/${plan}/history`;
  let releaseHistory, historyFetched;
  const historyHeld = new Promise((resolve) => { releaseHistory = resolve; });
  const historyReached = new Promise((resolve) => { historyFetched = resolve; });
  await page.route(historyURL, async (route) => {
    const response = await route.fetch();
    historyFetched();
    await historyHeld;
    await route.fulfill({ response });
  });
  await page.reload();
  await historyReached;
  await page.locator('.tab[data-view="home"]').click();
  await page.locator('#view-home.active').waitFor();
  releaseHistory();
  await page.waitForFunction(() => document.querySelectorAll('#history-from option').length === 3);
  await page.unroute(historyURL);
  await page.locator('#plan-btn').click();
  await page.locator('.tab[data-view="plan"]').click();
  await ready();
  assert.equal(await from.locator('option').count(), 3);

  // No horizontal page scroll on a phone (NFR-004).
  await page.setViewportSize({ width: 360, height: 800 });
  assert.equal(await page.evaluate(() => document.documentElement.scrollWidth > innerWidth), false);
  await page.screenshot({ path: join(artifacts, 'conway-history-mobile.png'), fullPage: true });
  await page.setViewportSize({ width: 1280, height: 960 });
  await page.screenshot({ path: join(artifacts, 'conway-history.png'), fullPage: true });

  // A real edit today: the earlier state becomes a checkpoint with no help from
  // the page, and the setting change is itemised (AC 1.5, AC 2.4).
  await page.locator('.plan-setup > summary').click();
  await page.locator('#plan-loss').fill('20');
  const saved = page.waitForResponse((r) => r.url() === `${base}/api/plan/${plan}` && r.request().method() === 'PATCH' && r.ok());
  await page.locator('#plan-save').click();
  await saved;
  // The save reloads the plan and remounts History. Wait for what the reload
  // must produce, not for a status line the reload replaces.
  await page.locator('#history-from option').nth(3).waitFor({ state: 'attached' });
  await ready();
  assert.equal(await from.locator('option').count(), 4, 'the edit preserved the earlier state');
  assert.match(await result.textContent(), /Plan settings \(1\)/);
  assert.match(await result.textContent(), /Capacity loss: 10% → 20%/);

  // A plan with no earlier point explains itself and offers no comparison (AC 2.6).
  await page.goto(`${base}?view=plan&plan=${empty}&planView=history`);
  await page.locator('[data-history-empty]').waitFor();
  assert.match(await page.locator('[data-history-empty]').textContent(), /No earlier point yet/);
  assert.equal(await page.locator('[data-history-form]').count(), 0);

  assert.deepEqual(errors, []);
  console.log('plan history browser journey passed');
} finally {
  await browser.close();
}
