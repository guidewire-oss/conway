// Real-browser journey for specs/042-plan-sharing.md:78, launched by
// server/planaccess_browser_test.go against an isolated database. An owner
// shares a plan by name and by link; a person with no other role opens the
// link and reads the plan; an editor changes it; a person it is not shared
// with is told so and sees nothing of it.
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
const noSideScroll = (page) => page.evaluate(() => document.documentElement.scrollWidth > innerWidth);

try {
  // The owner signs in on the plan's link; the announcement opens Share (FR-022).
  const owner = await signedIn(env.CONWAY_TEST_USERNAME, env.CONWAY_TEST_PASSWORD);
  await owner.locator('#announcements-overlay').waitFor({ state: 'visible' });
  await readAllUpdates(owner);
  await chooseUpdate(owner, 'Share a plan with other people');
  await owner.locator('[data-announcement-action="plan-sharing-v1"]').click();
  const dialog = owner.locator('#share-overlay'), who = owner.locator('#share-person');
  const status = owner.locator('#share-status'), problem = owner.locator('#share-error');
  await who.waitFor({ state: 'visible' });
  await owner.waitForFunction(() => document.activeElement?.id === 'share-person');
  assert.match(await dialog.textContent(), /People with access \(0 of 200 named people\)/);
  assert.equal(await dialog.locator('#share-link-role').inputValue(), 'none', 'a plan starts Restricted (AC 2.4)');
  assert.equal(await owner.locator('#share-overlay > .modal-dialog > .modal-box.modal-content').count(), 1, 'the loaded dialog keeps the modal wrapper');
  assert.match(await owner.evaluate(() => document.getElementById(document.getElementById('share-overlay').getAttribute('aria-labelledby'))?.textContent || ''), /^Share “Atlas and Beacon half-year”$/, 'the repainted dialog is still named by its heading');
  assert.equal(await dialog.locator('#share-link-role option[value=edit]').count(), 0, 'the link never offers edit');

  // A missing name and an unknown name are refused in place, by keyboard (AC 1.3).
  await owner.keyboard.press('Enter');
  await problem.waitFor({ state: 'visible' });
  assert.match(await problem.textContent(), /Enter the sign-in name or email address/);
  await who.fill('nobody-here');
  await owner.keyboard.press('Enter');
  await owner.waitForFunction(() => /No Conway account is named/.test(document.querySelector('#share-error')?.textContent || ''));
  assert.match(await problem.textContent(), /must be given an account first/);
  assert.equal(await who.inputValue(), 'nobody-here', 'what was typed is kept');

  // Share with a person who has no other role, as a viewer (AC 1.1, AC 1.4).
  await who.fill(env.CONWAY_TEST_GUEST.toUpperCase());
  await owner.keyboard.press('Enter');
  await owner.waitForFunction(() => /Shared with .*: can view\./.test(document.querySelector('#share-status')?.textContent || ''));
  await dialog.locator(`[data-share-person="${env.CONWAY_TEST_GUEST}"]`).waitFor();
  assert.match(await dialog.textContent(), /People with access \(1 of 200 named people\)/);
  assert.equal(await problem.isHidden(), true);

  // Share with a second person as an editor.
  await who.fill(env.CONWAY_TEST_EDITOR);
  await dialog.locator('#share-new-role').selectOption('edit');
  await dialog.locator('[data-share-add]').click();
  await dialog.locator(`[data-share-person="${env.CONWAY_TEST_EDITOR}"]`).waitFor();
  assert.equal(await dialog.locator(`[data-share-role="${env.CONWAY_TEST_EDITOR}"]`).inputValue(), 'edit');

  // A change the server does not accept keeps its reason on screen, puts the
  // role back, and leaves focus on the control (AC 1.3).
  const editorRole = dialog.locator(`[data-share-role="${env.CONWAY_TEST_EDITOR}"]`);
  await owner.route('**/access/people/**', (route) => route.request().method() === 'PUT'
    ? route.fulfill({ status: 500, contentType: 'text/plain', body: 'The role could not be stored. Try again in a moment.' }) : route.continue());
  await editorRole.selectOption('view');
  await owner.waitForFunction(() => /could not be stored/.test(document.querySelector('#share-error')?.textContent || ''));
  await owner.unroute('**/access/people/**');
  await owner.waitForFunction((who) => document.querySelector(`[data-share-role="${who}"]`)?.value === 'edit', env.CONWAY_TEST_EDITOR);
  assert.match(await problem.textContent(), /The role could not be stored\. Try again in a moment\./, 'the reason survives the list being read again');
  assert.equal(await problem.isVisible(), true);
  assert.equal(await owner.evaluate(() => document.activeElement?.getAttribute('data-share-role')), env.CONWAY_TEST_EDITOR);
  assert.doesNotMatch(await owner.locator('#plan-save-status').textContent(), /Saving|Changes saved|Could not save/, 'sharing is not reported as saving the plan');

  // The dialog fits a phone-width window (NFR-006).
  await owner.setViewportSize({ width: 360, height: 760 });
  assert.equal(await noSideScroll(owner), false, 'no sideways scrolling at 360px');
  await owner.screenshot({ path: join(artifacts, 'conway-share-360.png') });
  await owner.setViewportSize({ width: 1280, height: 960 });

  // A person it is not shared with is told so and sees nothing of the plan (AC 2.2).
  const stranger = await signedIn(env.CONWAY_TEST_STRANGER, env.CONWAY_TEST_STRANGER_PASSWORD);
  await pastUpdates(stranger, '[data-plan-unavailable]');
  const refusal = await stranger.locator('[data-plan-unavailable]').textContent();
  assert.match(refusal, /has not been shared with you/);
  assert.match(refusal, /ask the plan's owner/);
  assert.doesNotMatch(await stranger.locator('#plan-root, body').first().textContent(), /Atlas and Beacon half-year/);

  // General access by link: the same person can now view it (AC 2.3).
  await dialog.locator('#share-link-role').selectOption('view');
  await owner.waitForFunction(() => /Anyone signed in to this Conway who has the link can now view/.test(document.querySelector('#share-status')?.textContent || ''));
  await stranger.reload();
  await stranger.locator('[data-plan-shared-note]').waitFor();
  assert.match(await stranger.locator('[data-plan-shared-note]').textContent(), /Can view/);
  await dialog.locator('#share-link-role').selectOption('none');
  await owner.waitForFunction(() => /General access is Restricted/.test(document.querySelector('#share-status')?.textContent || ''));
  await stranger.reload();
  await stranger.locator('[data-plan-unavailable]').waitFor();
  await stranger.close();

  // The guest signs in on the link and lands on the plan (AC 2.1), as a viewer.
  const guest = await signedIn(env.CONWAY_TEST_GUEST, env.CONWAY_TEST_GUEST_PASSWORD);
  await pastUpdates(guest, '[data-plan-shared-note]');
  const note = await guest.locator('[data-plan-shared-note]').textContent();
  assert.match(note, new RegExp(`Shared with you by ${env.CONWAY_TEST_USERNAME}`));
  assert.match(note, /Can view/);
  assert.match(note, /read the plan and try changes without saving them/);
  await guest.locator('#plan-dash').waitFor();
  assert.match(await guest.locator('#plan-save-status').textContent(), /Shared plan · nothing you try here is saved/);
  // No control that changes the plan is offered (AC 3.1).
  for (const gone of ['#plan-share', '#plan-save-version', '#plan-scenario']) {
    assert.equal(await guest.locator(gone).count(), 0, `${gone} is not offered to a viewer`);
  }
  assert.equal(await guest.locator('.plan-setup').isVisible(), false, 'plan setup is not offered to a viewer');
  await guest.locator('.ord-edit').first().waitFor({ state: 'attached' });
  assert.equal(await guest.locator('.ord-edit').first().isVisible(), false, 'editing an initiative is not offered to a viewer');
  assert.equal(await guest.locator('#plan-btn').isVisible(), true, 'the Plans menu stays reachable for a person with no manager role');
  // Assumptions can be read, and say why they cannot be changed here.
  await guest.locator('#sched-open').click();
  await guest.locator('[data-sched-readonly]').waitFor();
  assert.match(await guest.locator('[data-sched-readonly]').textContent(), /You have the view role on this plan, so these assumptions are shown for reading/);
  assert.equal(await guest.locator('#sched-dialog input:not([disabled]), #sched-dialog select:not([disabled])').count(), 0);
  await guest.locator('#sched-cancel').click();
  // The timeline reads without its editing controls.
  await guest.locator('#view-timeline').click();
  await guest.locator('[data-timeline-readonly]').waitFor();
  assert.equal(await guest.locator('#tl-undo').count(), 0, 'Undo is not offered to a viewer');
  // The other views read normally, and History offers no saving.
  await guest.locator('#plan-view-network').click();
  await guest.locator('#plan-view-network[aria-pressed=true]').waitFor();
  await guest.locator('#view-history').click();
  await guest.locator('[data-history-versions]').waitFor();
  assert.equal(await guest.locator('[data-version-open]').count(), 0);
  // The weekly review, the queue, forecasts, the assistant and linked sheets
  // are read by every role; what only the owner can do is not shown, and each
  // says so (AC 3.3a).
  const reads = async (button, landmark, says, hidden) => {
    await guest.locator(button).click();
    await guest.locator(landmark).first().waitFor();
    const readerNote = guest.locator('#plan-dash [data-reader-note]').first();
    await readerNote.waitFor();
    assert.match(await readerNote.textContent(), says, button);
    assert.match(await readerNote.textContent(), /Only its owner or an administrator can /, button);
    for (const control of hidden) assert.equal(await guest.locator(control).filter({ visible: true }).count(), 0, `${control} is not shown to a viewer in ${button}`);
  };
  await reads('#view-ready', '.ready-heading', /confirm full kit or record a release or deferral/, ['[data-ready-write]']);
  await reads('#view-execution', '.execution-review', /import evidence for this plan or record an action/, ['#execution-import', '.weekly-new-action', '#weekly-completion']);
  // A viewer can prepare a review preview, which saves nothing (FR-008).
  await guest.locator('[data-weekly-preview]:not([disabled])').waitFor();
  const [previewed] = await Promise.all([
    guest.waitForResponse((r) => r.url().endsWith('/reviews/preview') && r.request().method() === 'POST'),
    guest.locator('[data-weekly-preview]').click(),
  ]);
  assert.equal(previewed.status(), 200, 'the preview is not refused to a viewer');
  await guest.locator('#weekly-summary .weekly-context').waitFor();
  assert.equal(await guest.locator('#weekly-completion').filter({ visible: true }).count(), 0, 'completing the review is still not offered');
  await reads('#view-forecast', '[data-forecast-form]', /record a prediction or compare one with outcomes/, ['[data-prediction-save]']);
  // Each answer is awaited from before the click, so a fast one is not missed.
  const answered = (path) => guest.waitForResponse((r) => r.url().endsWith(path) && r.request().method() === 'POST' && r.status() === 200);
  await Promise.all([answered('/forecast'), guest.locator('[data-forecast-run]').click()]);
  await reads('#view-assistant', '[data-assistant-form]', /ask in their own words, because that question is sent to an outside provider/, []);
  await guest.locator('[data-assistant-ask]:not([disabled])').waitFor();
  assert.equal(await guest.locator('#assistant-task option[value="question"]').count(), 0, 'a free-text question is not offered to a reader');
  await Promise.all([answered('/assistant'), guest.locator('[data-assistant-ask]').click()]);
  await guest.locator('#plan-linked-sheets').click();
  const sheets = guest.locator('#linked-sheets-overlay');
  await sheets.locator('[data-reader-note]').waitFor();
  assert.match(await sheets.locator('[data-reader-note]').textContent(), /Only its owner or an administrator can link, check, apply or change a linked sheet/);
  assert.equal(await sheets.locator('[data-link]').filter({ visible: true }).count(), 0, 'linking a sheet is not offered to a viewer');
  await sheets.locator('[data-close]').click();
  await sheets.waitFor({ state: 'hidden' });
  await guest.locator('#view-history').click();
  await guest.locator('[data-history-versions]').waitFor();
  // A direct request is refused with the role and who can change it (AC 3.5).
  const refused = await guest.evaluate(async (id) => {
    const r = await fetch(`/api/plan/${id}`, { method: 'PATCH', headers: { Authorization: 'Bearer ' + localStorage.getItem('conway_token'), 'Content-Type': 'application/json' }, body: '{"name":"Renamed"}' });
    return { status: r.status, text: await r.text() };
  }, plan);
  assert.equal(refused.status, 403);
  assert.match(refused.text, /You have the view role on this plan/);
  assert.match(refused.text, /Ask the plan's owner/);
  // The plan is listed apart from the person's own, with owner and role (AC 3.7).
  await guest.locator('.plan-back').click();
  const shared = guest.locator('[data-plans-shared]');
  await shared.waitFor();
  assert.match(await shared.textContent(), /Atlas and Beacon half-year/);
  assert.match(await shared.textContent(), new RegExp(env.CONWAY_TEST_USERNAME));
  assert.match(await shared.textContent(), /Can view/);
  assert.equal(await guest.locator('#plan-new').count(), 0, 'a person with no manager role is not offered a new plan');
  await guest.screenshot({ path: join(artifacts, 'conway-shared-list.png'), fullPage: true });

  // The editor changes the plan, and cannot share it (AC 3.3, AC 1.5).
  const editor = await signedIn(env.CONWAY_TEST_EDITOR, env.CONWAY_TEST_EDITOR_PASSWORD);
  await pastUpdates(editor, '[data-plan-shared-note]');
  assert.match(await editor.locator('[data-plan-shared-note]').textContent(), /Can edit/);
  assert.equal(await editor.locator('#plan-share').count(), 0);
  await editor.locator('#plan-save-version').waitFor();
  await editor.locator('.plan-setup summary').click();
  await editor.locator('#plan-loss').fill('20');
  await editor.locator('#plan-save').click();
  await editor.waitForFunction(() => /Changes saved/.test(document.querySelector('#plan-save-status')?.textContent || ''));
  await editor.close();

  // The owner removes the guest; their next request is refused (AC 5.3).
  await dialog.locator(`[data-share-remove="${env.CONWAY_TEST_GUEST}"]`).click();
  await owner.waitForFunction(() => /can no longer open this plan/.test(document.querySelector('#share-status')?.textContent || ''));
  assert.match(await dialog.textContent(), /People with access \(1 of 200 named people\)/);
  await dialog.locator('[data-share-events] summary').click();
  assert.match(await dialog.locator('[data-share-events]').textContent(), new RegExp(`removed ${env.CONWAY_TEST_GUEST}`));
  await owner.screenshot({ path: join(artifacts, 'conway-share.png') });
  await guest.goto(link);
  await guest.locator('[data-plan-unavailable]').waitFor();
  await guest.locator('.plan-back').click();
  await guest.locator('[data-plans-none]').waitFor();
  await guest.close();

  // Escape closes the dialog and the owner's plan is as it was.
  await owner.keyboard.press('Escape');
  await dialog.waitFor({ state: 'hidden' });
  await owner.locator('#plan-share').waitFor();
  assert.equal(await owner.locator('[data-plan-shared-note]').count(), 0);

  assert.deepEqual(errors, []);
  console.log('plan sharing browser journey passed');
} finally {
  await browser.close();
}
