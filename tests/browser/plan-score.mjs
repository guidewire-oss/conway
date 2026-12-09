// Real-browser journey for specs/039-plan-score.md, launched by
// server/planscore_browser_test.go against an isolated database. The plan
// arrives with one overloaded team and an earlier day when that team had more
// capacity, so the score has something to explain and history has a trend.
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
const schedules = [];
page.on('request', (r) => { if (r.method() === 'POST' && r.url() === `${base}/api/plan/${plan}/schedule`) schedules.push(r.url()); });

const head = page.locator('#plan-score');
const value = () => head.locator('[data-score-value]').textContent().then(Number);
const WORDS = ['On track', 'Needs attention', 'At risk', 'Critical'];

try {
  // Sign in; the announcement names the feature and opens the plan's
  // Dependencies view, where the score sits above the network (FR-012, FR-020).
  await page.goto(`${base}?view=plan&plan=${plan}&planView=order`);
  await page.locator('#login-user').fill(process.env.CONWAY_TEST_USERNAME);
  await page.locator('#login-pass').fill(process.env.CONWAY_TEST_PASSWORD);
  await page.locator('#signin-form button[type=submit]').click();
  await page.locator('#announcements-overlay').waitFor({ state: 'visible' });
  await readAllUpdates(page);
  await chooseUpdate(page, 'See whether a change made your plan better');
  await page.locator('[data-announcement-action="plan-score-v1"]').click();
  await page.locator('#plan-view-network[aria-pressed=true]').waitFor();

  // The number, its word and the scope it describes, together (AC 1.1, AC 1.5).
  await head.locator('[data-score-value]').waitFor();
  const first = await value();
  assert.ok(first >= 0 && first <= 100, `a score from 0 to 100, got ${first}`);
  assert.ok(first < 100, 'an overloaded plan does not score full marks');
  assert.ok(WORDS.includes(await head.locator('[data-score-word]').textContent()));
  assert.match(await head.locator('[data-score-scope]').textContent(), /3 initiatives, 53 weeks of work, 1 left out/);

  // The score is a circle with its word underneath. Keyboard only: focusing
  // it shows the split, and Enter opens what the score is made of.
  const circle = head.locator('[data-score-circle]');
  const size = await circle.boundingBox();
  assert.ok(size.width >= 56 && size.width <= 96 && Math.abs(size.width - size.height) < 1, `a circle that is easy to find and not dominant: ${size.width}x${size.height}`);
  assert.ok(size.x + size.width / 2 > 1280 * 0.75, `the score sits at the right of the screen: x=${size.x}`);
  const word = await head.locator('[data-score-word]').boundingBox();
  assert.ok(word.y >= size.y + size.height, 'the word sits under the circle');
  assert.ok(await head.locator('[data-score-split]').isHidden(), 'the split starts closed');
  await circle.focus();
  const tooltip = page.locator('.tooltip.show');
  await tooltip.waitFor();
  assert.match(await tooltip.textContent(), /^Delivery [\d.]+ of 40 · Capacity [\d.]+ of 30 · Flow [\d.]+ of 15 · Certainty [\d.]+ of 15$/);
  await page.keyboard.press('Enter');
  await head.locator('[data-score-split]').waitFor();
  assert.equal(await circle.getAttribute('aria-expanded'), 'true');
  assert.match(await head.locator('[data-score-drag]').textContent(), /costs the most/);

  // Focusing a component shows the figures behind it (AC 3.3, AC 3.5).
  const capacity = head.locator('[data-score-component="capacity"]');
  await capacity.focus();
  await tooltip.getByText('weeks of work fall on teams with room for them', { exact: false }).waitFor();
  await page.keyboard.press('Escape');

  // Every team says how it was counted and how its capacity was derived,
  // without needing the pointer (AC 3.2, AC 3.5).
  await head.locator('[data-score-teams] > summary').click();
  assert.match(await head.locator('[data-score-teams] tbody tr').filter({ hasText: 'Atlas' }).textContent(),
    /44 weeks asked of [\d.]+ available \(1 track over 26 weeks, less \d+% capacity loss\)\. [\d.]+ weeks have no capacity\./);

  // Each initiative says how it was counted; one with no work is left out (AC 3.1, AC 3.4).
  await head.locator('[data-score-initiatives] > summary').click();
  const rows = head.locator('[data-score-initiatives] tbody tr');
  assert.equal(await rows.count(), 4);
  assert.match(await rows.filter({ hasText: 'Unsized idea' }).textContent(), /Left out.*no work is entered/);
  assert.match(await rows.filter({ hasText: 'Checkout redesign' }).textContent(), /Counted (on time|late)|Not scheduled/);

  // The same number in the health report (AC 1.2), without scheduling again
  // for views that only read the score (NFR-002).
  const afterFirstView = schedules.length;
  assert.ok(afterFirstView >= 1, 'the score came from a computed schedule');
  await page.locator('#view-history').click();
  await page.locator('[data-history-scores]').waitFor();
  assert.match(await page.locator('[data-history-scores] li').first().textContent(), new RegExp(`^${first} · `));
  assert.ok(await page.locator('[data-history-scores] li').count() >= 2, 'the earlier day is scored too (AC 2.3)');
  await page.locator('[data-history-status]').getByText('Comparison ready', { exact: false }).waitFor();
  assert.match(await page.locator('[data-history-score]').textContent(), /Plan score \d+ → \d+ \(-\d+\)\./, 'losing a track lowered the score');
  assert.match(await page.locator('[data-history-score]').textContent(), /Atlas has [\d.]+ more weeks without capacity|commits \d+ weeks? later/);
  await page.locator('#plan-view-network').click();
  await page.locator('#plan-svg').waitFor();
  assert.equal(schedules.length, afterFirstView, 'switching between views that only read the score computes no new schedule');
  assert.equal(await value(), first);

  // A team's inspector says what the team did to the score (AC 3.2).
  await page.locator('#plan-svg g > g').filter({ hasText: 'Atlas' }).locator('circle').first().click();
  assert.match(await page.locator('[data-score-team]').textContent(), /44 weeks asked of [\d.]+ available \(1 track over 26 weeks.*\)\. [\d.]+ weeks have no capacity\./);

  // A what-if says how it would move the score, marked as not saved, and
  // taking it away puts the saved score back (AC 2.2, FR-015).
  await page.locator('#lev-type').selectOption('addCapacity');
  await page.locator('#lev-pod').selectOption('Atlas');
  await page.locator('#lev-n').fill('1');
  await page.locator('#lev-add').click();
  const trying = page.locator('#plan-score-move [data-score-movement]');
  await trying.waitFor();
  assert.match(await trying.textContent(), new RegExp(`^Plan score ${first} → \\d+ \\(\\+\\d+\\)\\.`));
  assert.match(await head.textContent(), /includes the changes you are trying, which are not saved/);
  assert.ok(await value() > first);
  await page.locator('.chip-x').first().click();
  await trying.waitFor({ state: 'detached' });
  assert.equal(await value(), first);
  assert.doesNotMatch(await head.textContent(), /not saved/);

  await page.locator('#view-order').click();
  await page.locator('#view-report').waitFor();
  await page.locator('#view-report').click();
  const card = page.locator('.report-card');
  await card.locator('[data-score-value]').waitFor();
  assert.equal(Number(await card.locator('[data-score-value]').textContent()), first);
  assert.match(await card.textContent(), /3 initiatives, 53 weeks of work/);
  await page.locator('#report-close').click();

  // A timeline edit reports the score beside what it moved (AC 2.2).
  await page.locator('#view-timeline').click();
  await page.locator('[data-select-init]').first().click();
  const start = page.locator('.tl-precise-edit [name=startWeek]').first();
  await start.fill(String(Number(await start.inputValue()) + 1));
  await page.locator('.tl-precise-edit button[type=submit]').click();
  await page.locator('#tl-undo:not([disabled])').waitFor();
  await page.locator('#tl-drag-note').getByText('Plan score', { exact: false }).waitFor();
  await head.locator('[data-score-value]').waitFor();
  const before = await value();

  // A saved change says how the score moved, and why (AC 2.1): less capacity
  // loss means more capacity for the same work.
  await page.locator('.plan-setup > summary').click();
  await page.locator('#plan-loss').fill('0');
  const saved = page.waitForResponse((r) => r.url() === `${base}/api/plan/${plan}` && r.request().method() === 'PATCH' && r.ok());
  await page.locator('#plan-save').click();
  await saved;
  const move = page.locator('#plan-score-move [data-score-movement]');
  await move.waitFor();
  const text = await move.textContent();
  assert.match(text, new RegExp(`^Plan score ${before} → \\d+ \\(\\+\\d+\\)\\.`), text);
  const second = await value();
  assert.ok(second > before, `more capacity raised the score: ${before} → ${second}`);

  // When the score cannot be computed the page says so, and how to retry.
  await page.route(`${base}/api/plan/${plan}/schedule`, (route) => route.fulfill({ status: 503, body: 'unavailable' }));
  await page.reload();
  const absent = head.locator('[data-score-absent]');
  await absent.waitFor();
  assert.equal(await absent.textContent(), 'The plan score could not be loaded. Reload the page to try again.');
  await page.unroute(`${base}/api/plan/${plan}/schedule`);

  assert.deepEqual(errors, []);
  console.log('plan score browser journey passed');
} finally {
  await browser.close();
}
