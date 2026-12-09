// Real-browser journey for specs/036-direct-plan-editing.md:83, launched by
// server/timelinepush_browser_test.go against an isolated database. One team
// track holds two initiatives back to back; the script drags the second ahead
// of the first, reads the effect before releasing, and checks the first moved.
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
const base = process.env.CONWAY_TEST_BASE_URL, plan = process.env.CONWAY_TEST_PLAN_ID;
const artifacts = process.env.CONWAY_TEST_ARTIFACT_DIR || tmpdir();
const note = page.locator('#tl-drag-note');
const bar = (initiative, pod) => page.locator(`#tl-main .tl-bar[data-initiative="${initiative}"][data-pod="${pod}"]`).first();
const startOf = async (initiative, pod) => Number(await bar(initiative, pod).getAttribute('data-start-week'));
const weekPx = () => page.locator('#tl-main').evaluate((main) =>
  main.querySelector('.tl-track').getBoundingClientRect().width / Number(main.dataset.horizon));
const rowPx = () => page.locator('#tl-main .tl-lane').first().evaluate((lane) => lane.getBoundingClientRect().height);

// hold drags a bar by whole weeks and rows and keeps the button down.
async function hold(initiative, pod, weeks, rows = 0) {
  const target = bar(initiative, pod);
  await target.scrollIntoViewIfNeeded();
  const box = await target.boundingBox();
  const x = box.x + box.width / 2, y = box.y + box.height / 2;
  await page.mouse.move(x, y);
  await page.mouse.down();
  await page.mouse.move(x + weeks * await weekPx(), y + rows * await rowPx(), { steps: 6 });
}
const moved = 'Moves 1 other slice on 1 team. Checkout redesign commits 6 weeks later and misses its target. Search relevance commits 4 weeks earlier.';

try {
  // Sign in; the announcement names the feature and opens the timeline.
  await page.goto(`${base}?view=plan&plan=${plan}&planView=order`);
  await page.locator('#login-user').fill(process.env.CONWAY_TEST_USERNAME);
  await page.locator('#login-pass').fill(process.env.CONWAY_TEST_PASSWORD);
  await page.locator('#signin-form button[type=submit]').click();
  await page.locator('#announcements-overlay').waitFor({ state: 'visible' });
  await readAllUpdates(page);
  await chooseUpdate(page, 'Drag work and see what moves');
  await page.locator('[data-announcement-action="timeline-push-preview-v1"]').click();
  await page.locator('#view-timeline[aria-pressed=true]').waitFor();
  // The announcement advertises placing work by team, so it opens that view.
  await page.locator('#tl-by-pod[aria-pressed=true]').waitFor();
  await bar('Search relevance', 'Atlas').waitFor();
  assert.equal(await startOf('Checkout redesign', 'Atlas'), 0);
  assert.equal(await startOf('Search relevance', 'Atlas'), 6, 'the second initiative waits behind the first');
  assert.equal(await startOf('Audit export', 'Beacon'), 0);

  // AC 2.1: holding the drag says what releasing would do. Nothing is saved yet.
  await hold('Search relevance', 'Atlas', -4);
  await note.getByText(moved, { exact: false }).waitFor();
  assert.match(await note.textContent(), /^Search relevance · Atlas: Start week 6 → 2/);
  const before = await page.evaluate(async (id) => {
    const r = await fetch(`/api/plan/${id}`, { headers: { Authorization: `Bearer ${localStorage.getItem('conway_token') || ''}` } });
    if (!r.ok) throw new Error(`could not read the plan: ${r.status}`);
    return JSON.stringify(await r.json());
  }, plan);
  assert.ok(before.includes('Search relevance'), 'the plan was read');
  assert.ok(!before.includes('pinnedStarts'), 'the preview saved nothing');

  // AC 1.1 and 1.2: release. The placed slice keeps week 2 and the
  // higher-priority work that was there moves out of the way.
  await page.mouse.up();
  await note.getByText(`Saved. ${moved}`, { exact: false }).waitFor();
  assert.equal(await startOf('Search relevance', 'Atlas'), 2);
  assert.equal(await startOf('Checkout redesign', 'Atlas'), 6);
  assert.equal(await startOf('Audit export', 'Beacon'), 0, 'work on another team does not move');
  assert.ok(!(await note.evaluate((el) => el.classList.contains('plan-warn'))), 'a saved edit is not a warning');
  await page.screenshot({ path: join(artifacts, 'conway-timeline-push.png'), fullPage: true });

  // AC 3.1: one undo returns the placed slice and everything it pushed.
  await page.locator('#tl-undo').click();
  await page.waitForFunction(() => document.querySelector('#tl-main .tl-bar[data-initiative="Checkout redesign"]')?.dataset.startWeek === '0');
  assert.equal(await startOf('Search relevance', 'Atlas'), 6);

  // AC 2.4: a failed preview stays quiet and the release still saves.
  await page.route('**/initiatives/impact', (route) => route.fulfill({ status: 500, body: 'unavailable' }));
  await hold('Search relevance', 'Atlas', -4);
  await page.waitForTimeout(600);
  assert.match(await note.textContent(), /Release to save the working plan; the schedule will recalculate\.$/);
  await page.mouse.up();
  await note.getByText(`Saved. ${moved}`, { exact: false }).waitFor();
  assert.equal(await startOf('Search relevance', 'Atlas'), 2);
  await page.unroute('**/initiatives/impact');

  // AC 2.3: a drop the save would refuse says so before release, and
  // releasing it changes nothing.
  await hold('Audit export', 'Beacon', 0, 2);
  await note.getByText('Cannot be saved here: Audit export: track 3 at Beacon is outside its 1 physical tracks', { exact: false }).waitFor();
  await page.mouse.up();
  await note.getByText('Audit export: track 3 at Beacon is outside its 1 physical tracks', { exact: false }).waitFor();
  assert.equal(await startOf('Audit export', 'Beacon'), 0);
  assert.equal(await startOf('Search relevance', 'Atlas'), 2);

  // The other lens draws the same schedule, and says the same about it:
  // the same start week and the same placed-by-hand mark on the same slice.
  const seen = async () => ({
    start: await startOf('Search relevance', 'Atlas'),
    placed: await bar('Search relevance', 'Atlas').getAttribute('data-placed'),
    unplaced: await bar('Checkout redesign', 'Atlas').getAttribute('data-placed'),
    label: (await bar('Search relevance', 'Atlas').textContent()).slice(0, 2),
  });
  const byTeam = await seen();
  assert.deepEqual(byTeam, { start: 2, placed: '2', unplaced: null, label: '⌖ ' });
  await page.locator('#tl-by-initiative').click();
  await page.locator('#tl-by-initiative[aria-pressed=true]').waitFor();
  await bar('Search relevance', 'Atlas').waitFor();
  assert.deepEqual(await seen(), byTeam, 'both views agree on the slice');

  // Story 1 in the default view: a clicked bar shows its edge handles, and
  // dragging the end handle changes that team's estimate.
  const audit = bar('Audit export', 'Beacon');
  await audit.waitFor();
  const gripOf = (target) => target.evaluate((el) => getComputedStyle(el, '::after').opacity);
  const grip = () => gripOf(audit);
  await page.mouse.move(2, 2);
  assert.equal(await gripOf(bar('Checkout redesign', 'Atlas')), '0', 'no handle until a bar is pointed at or selected');
  await audit.click();
  await page.locator('#tl-main .tl-bar[data-initiative="Audit export"][aria-pressed=true]').waitFor();
  await page.mouse.move(2, 2);
  assert.equal(await grip(), '1', 'the selected bar keeps its handles');
  const estimate = Number(await audit.getAttribute('data-estimate'));
  const box = await audit.boundingBox();
  await page.mouse.move(box.x + box.width - 3, box.y + box.height / 2);
  assert.equal(await audit.getAttribute('data-edge'), 'end', 'the edge under the pointer is marked');
  await page.mouse.down();
  await page.mouse.move(box.x + box.width - 3 + 3 * await weekPx(), box.y + box.height / 2 + 40, { steps: 6 });
  await note.getByText('Audit export · Beacon: Estimate', { exact: false }).waitFor();
  await page.mouse.up();
  await note.getByText('Saved.', { exact: false }).waitFor();
  assert.ok(Number(await audit.getAttribute('data-estimate')) > estimate, 'the estimate grew');
  assert.equal(await startOf('Audit export', 'Beacon'), 0, 'the start edge did not move');
  await page.locator('#tl-undo').click();
  await page.waitForFunction((was) => document.querySelector('#tl-main .tl-bar[data-initiative="Audit export"]')?.dataset.estimate === String(was), estimate);

  // A bar already one week long refuses to shrink and keeps saying why.
  // Audit export is shrunk to one drawn week first, then asked for less.
  const shrink = async (weeks) => {
    const b = await audit.boundingBox();
    await page.mouse.move(b.x + b.width - 3, b.y + b.height / 2);
    await page.mouse.down();
    await page.mouse.move(b.x + b.width - 3 - weeks * await weekPx(), b.y + b.height / 2, { steps: 6 });
    await page.mouse.up();
  };
  const drawn = Number(await audit.getAttribute('data-weeks'));
  if (drawn > 1) {
    await shrink(drawn - 1);
    await note.getByText('Saved.', { exact: false }).waitFor();
    await page.waitForFunction(() => document.querySelector('#tl-main .tl-bar[data-initiative="Audit export"]')?.dataset.weeks === '1');
  }
  await shrink(1);
  await note.getByText('Audit export · Beacon cannot be shorter than one week on the timeline. Nothing was changed.', { exact: true }).waitFor();
  assert.equal(await audit.getAttribute('data-weeks'), '1');
  if (drawn > 1) {
    await page.locator('#tl-undo').click();
    await page.waitForFunction((was) => document.querySelector('#tl-main .tl-bar[data-initiative="Audit export"]')?.dataset.weeks === String(was), drawn);
  }

  // A placement can be given back: the schedule places the slice again, the
  // work it pushed returns, and one undo restores the placement.
  await bar('Search relevance', 'Atlas').click();
  const release = page.locator('#tl-inspector [data-release-pod="Atlas"]');
  await release.waitFor();
  assert.equal(await page.locator('#tl-inspector [data-release-pod]').count(), 1, 'only placed work offers it');
  await release.click();
  await note.getByText('Saved.', { exact: false }).waitFor();
  assert.equal(await startOf('Search relevance', 'Atlas'), 6);
  assert.equal(await startOf('Checkout redesign', 'Atlas'), 0);
  assert.equal(await bar('Search relevance', 'Atlas').getAttribute('data-placed'), null);
  assert.equal(await page.locator('#tl-inspector [data-release-pod]').count(), 0);
  await page.locator('#tl-undo').click();
  await page.waitForFunction(() => document.querySelector('#tl-main .tl-bar[data-initiative="Search relevance"]')?.dataset.placed === '2');
  // The same from the keyboard, on the bar itself.
  await bar('Search relevance', 'Atlas').focus();
  await page.keyboard.press('Delete');
  await page.waitForFunction(() => document.querySelector('#tl-main .tl-bar[data-initiative="Search relevance"]')?.dataset.placed === undefined
    && document.querySelector('#tl-main .tl-bar[data-initiative="Search relevance"]')?.dataset.startWeek === '6');
  // Undo once more: the harness checks the placement is what was saved.
  await page.locator('#tl-undo').click();
  await page.waitForFunction(() => document.querySelector('#tl-main .tl-bar[data-initiative="Search relevance"]')?.dataset.placed === '2');
  // The initiative editor fits a short window and a phone: its actions stay on
  // screen and every field can be scrolled to inside the dialog. Nothing is saved.
  for (const [width, height] of [[1024, 560], [390, 760]]) {
    await page.setViewportSize({ width, height });
    await page.goto(`${base}?view=plan&plan=${plan}&planView=order`);
    await page.locator('.ord-edit').last().click();
    const dialog = page.locator('#init-edit-dialog');
    await dialog.waitFor();
    for (const id of ['ie-save', 'ie-cancel']) {
      const b = await page.locator(`#${id}`).boundingBox();
      assert.ok(b.y >= 0 && b.y + b.height <= height && b.x >= 0 && b.x + b.width <= width, `${id} is on screen at ${width}x${height}`);
    }
    for (const id of ['ie-priority', 'ie-after', 'ie-progress', 'ie-inflight', 'ie-date-locked']) {
      await page.locator(`#${id}`).scrollIntoViewIfNeeded();
      const b = await page.locator(`#${id}`).boundingBox();
      const body = await dialog.locator('[data-edit-body]').boundingBox();
      assert.ok(b.y >= body.y - 1 && b.y + b.height <= body.y + body.height + 1, `${id} can be scrolled into the dialog at ${width}x${height}`);
      assert.ok(b.x >= 0 && b.x + b.width <= width, `${id} is not cut off sideways at ${width}x${height}`);
    }
    const box = await page.locator('#ie-inflight').boundingBox();
    assert.ok(box.width <= 24, 'the in-flight control is a checkbox, not a stretched bar');
    await page.locator('#ie-cancel').click();
    await dialog.waitFor({ state: 'detached' }).catch(() => dialog.waitFor({ state: 'hidden' }));
  }
  assert.deepEqual(errors, []);
} catch (error) {
  await page.screenshot({ path: join(artifacts, 'conway-timeline-push-failure.png'), fullPage: true }).catch(() => {});
  console.error(await note.textContent().catch(() => ''));
  throw error;
} finally {
  await browser.close();
}
