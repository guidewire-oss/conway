// Real-browser journey for specs/042-plan-sharing.md:296, launched by
// server/plansaveconflict_browser_test.go against an isolated database. Two
// people have one plan open. The owner saves a change; the editor's save,
// made against the older state, is refused with who changed the plan and
// when. What the editor entered stays on screen, and after a reload they make
// the change again and it is saved.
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
const env = process.env, base = env.CONWAY_TEST_BASE_URL, plan = env.CONWAY_TEST_PLAN_ID;
const artifacts = env.CONWAY_TEST_ARTIFACT_DIR || tmpdir();
const link = `${base}/?view=plan&plan=${plan}`;
const errors = [];

// Each person has their own browser profile, as on their own machine.
async function signedIn(user, password, url = link) {
  const context = await browser.newContext({ viewport: { width: 1280, height: 960 } });
  const page = await context.newPage();
  page.on('pageerror', (e) => errors.push(`${user}: ${e.message}`));
  page.setDefaultTimeout(10000);
  await page.goto(url);
  await page.locator('#login-user').fill(user);
  await page.locator('#login-pass').fill(password);
  await page.locator('#signin-form button[type=submit]').click();
  return page;
}
// A person with updates to read is shown them first; reading them is not what
// this journey is about.
async function pastUpdates(page, landmark) {
  const updates = page.locator('#announcements-overlay');
  await Promise.race([updates.waitFor({ state: 'visible' }), page.locator(landmark).first().waitFor()]);
  if (await updates.isVisible()) { await readAllUpdates(page); await page.keyboard.press('Escape'); await updates.waitFor({ state: 'hidden' }); }
  await page.locator(landmark).first().waitFor();
}
const setup = async (page) => {
  if (!await page.locator('#plan-loss').isVisible()) await page.locator('.plan-setup summary').click();
  await page.locator('#plan-loss').waitFor();
};
const status = (page) => page.locator('#plan-save-status').textContent();
const said = (page, pattern) => page.waitForFunction((src) => new RegExp(src).test(document.querySelector('#plan-save-status')?.textContent || ''), pattern.source);

try {
  const owner = await signedIn(env.CONWAY_TEST_USERNAME, env.CONWAY_TEST_PASSWORD);
  await pastUpdates(owner, '#plan-share');
  const editor = await signedIn(env.CONWAY_TEST_EDITOR, env.CONWAY_TEST_EDITOR_PASSWORD);
  await pastUpdates(editor, '[data-plan-shared-note]');
  assert.equal(await editor.locator('#plan-reload').isVisible(), false, 'no reload is offered until a save is refused');

  // Both have the plan open at the same state. The owner saves first.
  await setup(owner);
  await setup(editor);
  await owner.locator('#plan-loss').fill('30');
  await owner.locator('#plan-save').click();
  await said(owner, /Changes saved/);
  // The owner's page reads the plan again after its save. That read must be
  // over before the editor saves, or the owner could pick up the editor's
  // later state and not be refused at the end of this journey.
  await owner.waitForLoadState('networkidle');

  // An entry the editor has made in the schedule settings and not saved.
  await editor.locator('#plan-strict-deps').check();

  // The editor's save was made against the older state: it is refused, with
  // who changed the plan and when, and what to do (AC 6.1).
  await editor.locator('#plan-horizon').fill('30');
  await editor.locator('#plan-save').click();
  await said(editor, /Could not save/);
  const refusal = await status(editor);
  assert.match(refusal, new RegExp(`${env.CONWAY_TEST_USERNAME} changed this plan on \\d+ \\w+ \\d{4}, \\d\\d:\\d\\d UTC`), refusal);
  assert.match(refusal, /Not saved: /, refusal);
  assert.match(refusal, /Reload the plan and make your change again; your entry is still on screen\./, refusal);
  assert.equal(await editor.locator('#plan-save-status').getAttribute('role'), 'alert');
  const reload = editor.locator('#plan-reload');
  await reload.waitFor();
  // What the editor entered is still there, and the owner's change was not undone.
  assert.equal(await editor.locator('#plan-horizon').inputValue(), '30');
  assert.equal(await editor.locator('#plan-loss').inputValue(), '10', 'the editor still sees the older state until they reload');
  assert.equal(await editor.evaluate(() => document.documentElement.scrollWidth > innerWidth), false, 'the refusal does not widen the page');

  // Typing in a setting does not take the refusal or the reload away.
  await editor.locator('#plan-horizon').fill('31');
  assert.match(await status(editor), /Not saved: /);
  assert.equal(await reload.isVisible(), true);
  await editor.locator('#plan-horizon').fill('30');

  // Saving again without reloading is refused again: nothing is overwritten.
  await editor.locator('#plan-save').click();
  await said(editor, /Saving/).catch(() => {});
  await said(editor, /Could not save/);
  await reload.waitFor();

  // Reload is reachable by keyboard and shows the owner's change.
  await reload.focus();
  await editor.keyboard.press('Enter');
  await said(editor, /Plan reloaded\. Make your change again to save it\./);
  assert.equal(await editor.locator('#plan-reload').isVisible(), false);
  await setup(editor);
  assert.equal(await editor.locator('#plan-loss').inputValue(), '30', "the owner's change is shown after the reload");
  assert.equal(await editor.locator('#plan-horizon').inputValue(), '26');
  assert.equal(await editor.locator('#plan-strict-deps').isChecked(), true, 'an unsaved schedule setting is carried across the reload');

  // Made again against the newer state, the change is saved, and so is the next one.
  await editor.locator('#plan-horizon').fill('30');
  await editor.locator('#plan-save').click();
  await said(editor, /Changes saved/);
  assert.equal(await editor.locator('#plan-reload').isVisible(), false);

  // The owner, now behind, is refused in turn and told it was the editor.
  await setup(owner);
  await owner.locator('#plan-loss').fill('40');
  await owner.locator('#plan-save').click();
  await said(owner, /Could not save/);
  assert.match(await status(owner), new RegExp(`${env.CONWAY_TEST_EDITOR} changed this plan on `));
  await owner.locator('#plan-reload').waitFor();

  assert.deepEqual(errors, []);
  console.log('plan save conflict browser journey passed');
} finally {
  await browser.close();
}
