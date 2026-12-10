// Real-browser journey for specs/041-named-plan-versions.md:68, launched by
// server/planversions_browser_test.go against an isolated database. A manager
// saves versions by name, is told why one cannot be saved, recovers from a
// failed request, compares two versions and deletes one.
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
const dialog = page.locator('#version-overlay'), name = page.locator('#version-name'), problem = page.locator('#version-error');
const note = page.locator('[data-version-status]'), list = page.locator('[data-history-versions]');
const versionsURL = `${base}/api/plan/${plan}/versions`;
const noSideScroll = () => page.evaluate(() => document.documentElement.scrollWidth > innerWidth);

try {
  // Sign in; the announcement names the feature and opens History (FR-016).
  await page.goto(`${base}?view=plan&plan=${plan}&planView=order`);
  await page.locator('#login-user').fill(process.env.CONWAY_TEST_USERNAME);
  await page.locator('#login-pass').fill(process.env.CONWAY_TEST_PASSWORD);
  await page.locator('#signin-form button[type=submit]').click();
  await page.locator('#announcements-overlay').waitFor({ state: 'visible' });
  await readAllUpdates(page);
  await chooseUpdate(page, 'Save a version before you try an alternative');
  await page.locator('[data-announcement-action="plan-versions-v1"]').click();
  await page.locator('#view-history[aria-pressed=true]').waitFor();

  // Nothing kept yet: History says so and offers the action.
  await page.locator('[data-history-empty]').waitFor();
  assert.match(await list.textContent(), /Saved versions \(0 of 50\)/);
  assert.match(await list.textContent(), /No version saved yet/);

  // A name is required, and the dialog says so in place (AC 3.1). Keyboard only.
  await page.locator('[data-version-open]').focus();
  await page.keyboard.press('Enter');
  await name.waitFor({ state: 'visible' });
  assert.equal(await page.evaluate(() => document.activeElement?.id), 'version-name', 'the name field has focus');
  assert.equal(await dialog.locator('[data-version-trial]').count(), 0);
  await page.keyboard.press('Enter');
  await problem.waitFor({ state: 'visible' });
  assert.match(await problem.textContent(), /Give the version a name/);

  // Saved: it is named in History and can be compared with the plan (AC 1.1, AC 2.1).
  await name.fill('Option A');
  await page.keyboard.press('Enter');
  await note.getByText('Version "Option A" saved. The plan is unchanged.').waitFor();
  await dialog.waitFor({ state: 'hidden' });
  await list.getByText('Saved versions (1 of 50)').waitFor();
  const from = page.locator('#history-from'), to = page.locator('#history-to');
  await from.waitFor();
  assert.match(await from.locator('option:checked').textContent(), /^Version: Option A · /);

  // The plan has not changed since: nothing is saved and the dialog says which
  // version it equals, keeping the name typed (AC 3.3).
  await page.locator('[data-version-open]').click();
  await name.fill('Option B');
  await dialog.locator('[data-version-save]').click();
  await problem.waitFor({ state: 'visible' });
  assert.match(await problem.textContent(), /has not changed since version "Option A"/);
  assert.equal(await name.inputValue(), 'Option B');
  assert.equal(await dialog.locator('[data-version-save]').textContent(), 'Save version', 'a refusal is not a retry');
  await dialog.locator('[data-version-cancel]').click();
  await dialog.waitFor({ state: 'hidden' });

  // A real change to the plan, then a version from the plan head (FR-015).
  await page.locator('.plan-setup > summary').click();
  await page.locator('#plan-loss').fill('20');
  const patched = page.waitForResponse((r) => r.url() === `${base}/api/plan/${plan}` && r.request().method() === 'PATCH' && r.ok());
  await page.locator('#plan-save').click();
  await patched;
  await list.getByText('Saved versions (1 of 50)').waitFor();

  // A failed request keeps the dialog open with the name, says the version
  // was not saved and offers to try again (AC 3.8).
  await page.route(versionsURL, (route) => route.fulfill({ status: 503, body: 'The version was not saved because of a server problem. Try again.' }));
  await page.locator('#plan-save-version').click();
  await name.fill('Option B');
  await dialog.locator('[data-version-save]').click();
  await problem.waitFor({ state: 'visible' });
  assert.match(await problem.textContent(), /was not saved/);
  assert.equal(await name.inputValue(), 'Option B');
  await dialog.getByRole('button', { name: 'Try again' }).waitFor();
  await page.unroute(versionsURL);
  await dialog.getByRole('button', { name: 'Try again' }).click();
  await dialog.waitFor({ state: 'hidden' });
  await page.locator('#plan-save-status').getByText('Version "Option B" saved. The plan is unchanged; compare it in History.').waitFor();
  await list.getByText('Saved versions (2 of 50)').waitFor();

  // A repeated name is refused whatever its case (AC 3.2).
  await page.locator('#plan-save-version').click();
  await name.fill('option a');
  await dialog.locator('[data-version-save]').click();
  await problem.waitFor({ state: 'visible' });
  assert.match(await problem.textContent(), /"option a" already exists in this plan\. Choose another name, or delete the earlier version/);
  await page.keyboard.press('Escape');
  await dialog.waitFor({ state: 'hidden' });

  // The two versions compare like any two points, by name (AC 1.2, AC 2.2).
  const refOf = async (label) => from.locator('option', { hasText: label }).getAttribute('value');
  await from.selectOption(await refOf('Version: Option A'));
  await to.selectOption(await refOf('Version: Option B'));
  await page.locator('[data-history-run]').click();
  await page.locator('[data-history-status]').getByText('Comparison ready', { exact: false }).waitFor();
  assert.match(await page.locator('[data-history-result]').textContent(), /Capacity loss: 10% → 20%/);

  // No horizontal page scroll on a phone, with the list and with the dialog (NFR-004).
  await page.setViewportSize({ width: 360, height: 800 });
  assert.equal(await noSideScroll(), false);
  await page.locator('[data-version-open]').click();
  await name.waitFor({ state: 'visible' });
  assert.equal(await noSideScroll(), false);
  const saveBox = await dialog.locator('[data-version-save]').boundingBox();
  assert.ok(saveBox && saveBox.x >= 0 && saveBox.x + saveBox.width <= 360, 'the save button is on screen');
  await page.screenshot({ path: join(artifacts, 'conway-version-dialog-mobile.png') });
  await page.keyboard.press('Escape');
  await dialog.waitFor({ state: 'hidden' });
  await page.setViewportSize({ width: 1280, height: 960 });

  // What-if changes on screen are not part of a version, and the dialog says so (AC 1.5).
  await page.locator('#plan-view-network').click();
  await page.locator('#lev-type').selectOption('addCapacity');
  await page.locator('#lev-pod').selectOption('Atlas');
  await page.locator('#lev-n').fill('1');
  await page.locator('#lev-add').click();
  await page.locator('.lever-chips .chip-x').waitFor();
  await page.locator('#plan-save-version').click();
  await dialog.locator('[data-version-trial]').waitFor();
  assert.match(await dialog.locator('[data-version-trial]').textContent(), /not part of this version/);
  await page.keyboard.press('Escape');
  await dialog.waitFor({ state: 'hidden' });

  // Deleting asks first; keeping it changes nothing; confirming removes only
  // that version (AC 3.6).
  await page.locator('#view-history').click();
  await list.getByText('Saved versions (2 of 50)').waitFor();
  const row = list.locator('[data-version-row]', { hasText: 'Option A' });
  await row.getByRole('button', { name: 'Delete version Option A' }).click();
  await row.getByText('Delete this version?').waitFor();
  assert.equal(await page.evaluate(() => document.activeElement?.textContent), 'Keep it', 'focus lands on the safe choice');
  await page.keyboard.press('Enter');
  await row.getByRole('button', { name: 'Delete version Option A' }).waitFor();
  await row.getByRole('button', { name: 'Delete version Option A' }).click();
  await row.getByRole('button', { name: 'Delete version', exact: true }).click();
  await note.getByText('Version "Option A" deleted. The plan and its other history are unchanged.').waitFor();
  await list.getByText('Saved versions (1 of 50)').waitFor();
  assert.equal(await list.locator('[data-version-row]').count(), 1);
  assert.match(await list.textContent(), /Option B/);
  assert.equal(await page.evaluate(() => document.activeElement?.getAttribute('aria-label')), 'Delete version Option B', 'focus moves to the next version, not to the top of the page');
  await page.screenshot({ path: join(artifacts, 'conway-versions.png'), fullPage: true });

  // Deleting the last earlier point leaves nothing of it behind: no row, no
  // comparison form and no score in the trend.
  await page.locator('[data-history-trend]').getByText('Version: Option B').waitFor();
  await page.keyboard.press('Enter');
  await list.getByRole('button', { name: 'Delete version', exact: true }).click();
  await list.getByText('Saved versions (0 of 50)').waitFor();
  await page.locator('[data-history-empty]').waitFor();
  assert.equal(await page.locator('#history-from').count(), 0, 'no comparison form is left');
  assert.equal((await page.locator('[data-history-trend]').textContent()).trim(), '', 'the deleted version is gone from the score trend');
  assert.equal(await page.evaluate(() => document.activeElement?.hasAttribute('data-version-heading')), true, 'focus rests on the list heading');

  assert.deepEqual(errors, []);
  console.log('plan versions browser journey passed');
} finally {
  await browser.close();
}
