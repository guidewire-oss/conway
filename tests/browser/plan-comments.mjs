// Real-browser journey for specs/042-plan-sharing.md:213, launched by
// server/plancomments_browser_test.go against an isolated database. A person
// with the comment role writes on the plan and on one initiative; a viewer
// reads; the owner resolves, reopens and deletes; the plan is not changed.
import assert from 'node:assert/strict';
import { chooseUpdate, readAllUpdates } from './announcement-navigation.mjs';

const { chromium } = await import(process.env.PLAYWRIGHT_MODULE || 'playwright');
const browser = await chromium.launch({
  headless: true,
  ...(process.env.PLAYWRIGHT_BROWSER_CHANNEL ? { channel: process.env.PLAYWRIGHT_BROWSER_CHANNEL } : {}),
  ...(process.env.PLAYWRIGHT_EXECUTABLE_PATH ? { executablePath: process.env.PLAYWRIGHT_EXECUTABLE_PATH } : {}),
});
const env = process.env, base = env.CONWAY_TEST_BASE_URL, plan = env.CONWAY_TEST_PLAN_ID;
const link = `${base}/?view=plan&plan=${plan}`;
const errors = [];

// Each person has their own browser profile, as on their own machine.
async function signedIn(user, password) {
  const context = await browser.newContext({ viewport: { width: 1280, height: 960 } });
  const page = await context.newPage();
  page.on('pageerror', (e) => errors.push(`${user}: ${e.message}`));
  page.setDefaultTimeout(10000);
  await page.goto(link);
  await page.locator('#login-user').fill(user);
  await page.locator('#login-pass').fill(password);
  await page.locator('#signin-form button[type=submit]').click();
  return page;
}
async function pastUpdates(page, landmark) {
  const updates = page.locator('#announcements-overlay');
  await Promise.race([updates.waitFor({ state: 'visible' }), page.locator(landmark).first().waitFor()]);
  if (await updates.isVisible()) { await readAllUpdates(page); await page.keyboard.press('Escape'); await updates.waitFor({ state: 'hidden' }); }
  await page.locator(landmark).first().waitFor();
}
const said = (page, id, pattern) => page.waitForFunction(([i, p]) => new RegExp(p).test(document.getElementById(i)?.textContent || ''), [id, pattern.source]);
const noSideScroll = (page) => page.evaluate(() => document.documentElement.scrollWidth > innerWidth);

try {
  // The commenter signs in on the plan's link and is told their role.
  const writer = await signedIn(env.CONWAY_TEST_WRITER, env.CONWAY_TEST_WRITER_PASSWORD);
  await pastUpdates(writer, '[data-plan-shared-note]');
  const note = await writer.locator('[data-plan-shared-note]').textContent();
  assert.match(note, /Can comment/);
  assert.match(note, /read the plan, try changes without saving them, and comment/);
  await writer.locator('.ord-row').first().waitFor();
  assert.equal(await writer.locator('.ord-edit').first().isVisible(), false, 'a commenter cannot edit the plan');
  assert.equal(await writer.locator('[data-comments-open]').count(), 0, 'no open comments yet');

  // Comments opens by keyboard, with the cursor in the box.
  await writer.locator('#plan-comments').focus();
  await writer.keyboard.press('Enter');
  const dialog = writer.locator('#comments-overlay'), box = writer.locator('#comment-body');
  await box.waitFor();
  await writer.waitForFunction(() => document.activeElement?.id === 'comment-body');
  assert.equal(await writer.locator('#comments-overlay > .modal-dialog > .modal-box.modal-content').count(), 1, 'the loaded dialog keeps the modal wrapper');
  assert.match(await writer.locator('[data-comments-empty]').textContent(), /No comments yet\. Add the first one above\./);

  // An empty comment is refused in place.
  await writer.locator('[data-comment-add]').click();
  await said(writer, 'comments-error', /Write the comment before adding it/);
  // A failed request keeps what was typed and says what to do.
  await box.fill('Is the half-year still the right period?');
  assert.match(await writer.locator('[data-comment-count]').textContent(), /^40 of 2,000 characters$/);
  await writer.route('**/api/plan/*/comments', (route) => (route.request().method() === 'POST' ? route.abort() : route.continue()), { times: 1 });
  await writer.locator('[data-comment-add]').click();
  await said(writer, 'comments-error', /The comment was not added: the connection failed\. Your text is kept; try again\./);
  assert.equal(await box.inputValue(), 'Is the half-year still the right period?');
  // On the plan as a whole (AC 4.1).
  await writer.locator('[data-comment-add]').click();
  await said(writer, 'comments-status', /Comment added on the plan\./);
  // A comment does not change the plan, so the plan head must not report a save (AC 4.5).
  assert.doesNotMatch(await writer.locator('#plan-save-status').textContent(), /Saving|Changes saved|Could not save/, 'adding a comment is not reported as saving the plan');
  assert.equal(await box.inputValue(), '', 'the box is ready for the next comment');
  // On one initiative.
  await box.fill('Beacon looks short for this.');
  await writer.locator('#comment-on').selectOption('Checkout redesign');
  await writer.locator('[data-comment-add]').click();
  await said(writer, 'comments-status', /Comment added on Checkout redesign\./);
  const items = dialog.locator('[data-comments-list] [data-comment]');
  assert.equal(await items.count(), 2);
  assert.match(await items.nth(0).textContent(), new RegExp(env.CONWAY_TEST_WRITER));
  assert.match(await items.nth(0).textContent(), /On the plan/);
  assert.match(await items.nth(1).textContent(), /On Checkout redesign/);
  assert.match(await dialog.locator('[data-comments-heading]').textContent(), /Open \(2\)/);

  // The author rewrites their comment; it is marked as edited (AC 3.2).
  await items.nth(1).locator('[data-comment-edit]').click();
  const editBox = dialog.locator('[data-comment-edit-body]');
  await editBox.waitFor();
  await writer.waitForFunction(() => document.activeElement?.hasAttribute('data-comment-edit-body'));
  await editBox.fill('Beacon looks two weeks short for this.');
  // Something else redraws the list: what was typed is still there.
  await items.nth(0).locator('[data-comment-delete]').click();
  await dialog.locator('[data-comment-keep]').click();
  assert.equal(await editBox.inputValue(), 'Beacon looks two weeks short for this.', 'a redraw keeps an edit in progress');
  await dialog.locator('[data-comment-save]').click();
  await said(writer, 'comments-status', /Comment changed\./);
  assert.match(await items.nth(1).textContent(), /Beacon looks two weeks short for this\./);
  assert.match(await items.nth(1).textContent(), /edited \d{4}-\d\d-\d\d/);

  // Resolving while the resolved group is closed opens it and keeps the
  // keyboard on that comment.
  await items.nth(0).locator('[data-comment-resolve]').click();
  await said(writer, 'comments-status', /Comment resolved/);
  const group = dialog.locator('[data-comments-resolved]');
  await group.locator('summary').click();
  assert.equal(await group.evaluate((el) => el.open), false);
  await items.nth(0).locator('[data-comment-resolve]').click();
  await writer.waitForFunction(() => document.querySelectorAll('#comments-overlay [data-comments-resolved] [data-comment]').length === 2);
  assert.equal(await group.evaluate((el) => el.open), true, 'the group opens to show what was just resolved');
  assert.equal(await writer.evaluate(() => document.activeElement?.dataset.resolved), '0', 'focus is on that comment’s Reopen button');
  assert.equal(await writer.evaluate(() => Boolean(document.activeElement?.closest('[data-comments-resolved]'))), true);
  for (let left = 2; left > 0; left--) {
    await group.locator('[data-comment-resolve]').first().click();
    await said(writer, 'comments-status', /Comment reopened\./);
    await writer.waitForFunction((n) => document.querySelectorAll('#comments-overlay [data-comments-resolved] [data-comment]').length === n, left - 1);
  }
  assert.equal(await items.count(), 2);

  // A comment that was stored while the list could not be read again is
  // reported as stored, and the box is emptied so it is not added twice.
  let failNextRead = false;
  const flaky = (route) => (failNextRead && route.request().method() === 'GET' ? (failNextRead = false, route.abort()) : route.continue());
  await writer.route('**/api/plan/*/comments', flaky);
  await box.fill('A third thought.');
  failNextRead = true;
  await writer.locator('[data-comment-add]').click();
  await said(writer, 'comments-error', /Your comment was added, but the list could not be read again\. Close this dialog and open Comments again to see it\./);
  assert.equal(await box.inputValue(), '');
  await writer.unroute('**/api/plan/*/comments', flaky);
  await writer.keyboard.press('Escape');
  await dialog.waitFor({ state: 'hidden' });
  await writer.locator('#plan-comments').click();
  await writer.waitForFunction(() => document.querySelectorAll('#comments-overlay [data-comments-list] [data-comment]').length === 3);
  // Its author deletes it again.
  await items.nth(2).locator('[data-comment-delete]').click();
  await dialog.locator('[data-comment-confirm]').click();
  await said(writer, 'comments-status', /Comment deleted\./);
  assert.equal(await items.count(), 2);

  // The dialog fits a phone-width window (NFR-006).
  await writer.setViewportSize({ width: 360, height: 760 });
  assert.equal(await noSideScroll(writer), false, 'no sideways scroll at 360px');
  await writer.setViewportSize({ width: 1280, height: 960 });

  // Closing shows the count in the head and the mark on the initiative (AC 4.3).
  await writer.keyboard.press('Escape');
  await dialog.waitFor({ state: 'hidden' });
  assert.match(await writer.locator('#plan-comments').textContent(), /Comments 2 open/);
  const mark = writer.locator('[data-comments-for="Checkout redesign"]');
  await mark.waitFor();
  assert.match(await mark.textContent(), /1 open comment$/);
  assert.equal(await writer.locator('[data-comments-for="Search relevance"]').count(), 0);
  // The mark opens that initiative's comments alone.
  await mark.click();
  await dialog.locator('[data-comments-filter]').waitFor();
  assert.match(await dialog.locator('[data-comments-filter]').textContent(), /Showing comments on Checkout redesign\./);
  assert.equal(await dialog.locator('[data-comments-list] [data-comment]').count(), 1);
  assert.equal(await writer.locator('#comment-on').inputValue(), 'Checkout redesign', 'a new comment goes to the initiative being read');
  await dialog.locator('[data-comments-all]').click();
  assert.equal(await dialog.locator('[data-comments-list] [data-comment]').count(), 2);
  assert.equal(await writer.locator('#comment-on').inputValue(), 'Checkout redesign', 'showing all keeps what the next comment is about');
  await writer.keyboard.press('Escape');
  await dialog.waitFor({ state: 'hidden' });
  // Choosing another initiative to comment on leaves the one-initiative view,
  // so a comment added there would be in the list.
  await mark.click();
  await dialog.locator('[data-comments-filter]').waitFor();
  await writer.locator('#comment-on').selectOption('Search relevance');
  await dialog.locator('[data-comments-filter]').waitFor({ state: 'detached' });
  assert.equal(await dialog.locator('[data-comments-list] [data-comment]').count(), 2);
  assert.equal(await writer.locator('#comment-on').inputValue(), 'Search relevance');
  await writer.keyboard.press('Escape');
  await dialog.waitFor({ state: 'hidden' });
  await writer.close();

  // A viewer reads the comments and is told why they cannot add one (AC 3.1).
  const reader = await signedIn(env.CONWAY_TEST_READER, env.CONWAY_TEST_READER_PASSWORD);
  await pastUpdates(reader, '[data-plan-shared-note]');
  await reader.waitForFunction(() => /2 open/.test(document.getElementById('plan-comments')?.textContent || ''));
  await reader.locator('#plan-comments').click();
  const readonly = reader.locator('[data-comments-readonly]');
  await readonly.waitFor();
  assert.match(await readonly.textContent(), new RegExp(`You have the view role on this plan, so you can read comments but not add them\\. Ask the plan’s owner, ${env.CONWAY_TEST_USERNAME}, for the comment role\\.`));
  assert.equal(await reader.locator('[data-comment-form]').count(), 0);
  assert.equal(await reader.locator('#comments-overlay [data-comments-list] [data-comment]').count(), 2);
  assert.equal(await reader.locator('#comments-overlay [data-comment-actions] button').count(), 0, 'a viewer is offered nothing to do with a comment');
  // A direct request is refused with the role and who can change it.
  const refused = await reader.evaluate(async (id) => {
    const r = await fetch(`/api/plan/${id}/comments`, { method: 'POST', headers: { Authorization: 'Bearer ' + localStorage.getItem('conway_token'), 'Content-Type': 'application/json' }, body: '{"body":"May I?"}' });
    return { status: r.status, text: await r.text() };
  }, plan);
  assert.equal(refused.status, 403);
  assert.match(refused.text, /You have the view role on this plan/);
  assert.match(refused.text, /Commenting needs the comment role/);
  await reader.close();

  // The owner is told about comments and opens them from the announcement (FR-022).
  const owner = await signedIn(env.CONWAY_TEST_USERNAME, env.CONWAY_TEST_PASSWORD);
  await owner.locator('#announcements-overlay').waitFor({ state: 'visible' });
  await readAllUpdates(owner);
  await chooseUpdate(owner, 'Comment on a plan');
  await owner.locator('[data-announcement-action="plan-comments-v1"]').click();
  const mine = owner.locator('#comments-overlay');
  await mine.locator('[data-comments-list] [data-comment]').first().waitFor();
  const first = mine.locator('[data-comments-list] [data-comment]').nth(0);
  // The owner cannot rewrite someone else's comment, and can resolve or delete it.
  assert.equal(await first.locator('[data-comment-edit]').count(), 0);
  await first.locator('[data-comment-delete]').click();
  await mine.locator('[data-comment-confirm]').waitFor();
  assert.match(await first.textContent(), /Delete this comment\? It cannot be brought back\./);
  await owner.waitForFunction(() => document.activeElement?.hasAttribute('data-comment-keep'), null, { timeout: 5000 });
  await mine.locator('[data-comment-keep]').click();
  assert.equal(await mine.locator('[data-comments-list] [data-comment]').count(), 2, 'keeping it removes nothing');
  await first.locator('[data-comment-delete]').click();
  await mine.locator('[data-comment-confirm]').click();
  await said(owner, 'comments-status', /Comment deleted\./);
  assert.equal(await mine.locator('[data-comments-list] [data-comment]').count(), 1);

  // Resolve moves it under Resolved, with who resolved it; it can be reopened (AC 4.2).
  await mine.locator('[data-comment-resolve]').click();
  await said(owner, 'comments-status', /Comment resolved\. It is kept under Resolved and can be reopened\./);
  assert.match(await mine.locator('[data-comments-heading]').textContent(), /Open \(0\)/);
  const resolved = mine.locator('[data-comments-resolved]');
  assert.equal(await resolved.evaluate((el) => el.open), true);
  assert.match(await resolved.locator('[data-comment-resolved]').textContent(), new RegExp(`Resolved by ${env.CONWAY_TEST_USERNAME}`));
  await resolved.locator('[data-comment-resolve]').click();
  await said(owner, 'comments-status', /Comment reopened\./);
  assert.match(await mine.locator('[data-comments-heading]').textContent(), /Open \(1\)/);
  await mine.locator('[data-comments-list] [data-comment-resolve]').click();
  await said(owner, 'comments-status', /Comment resolved/);

  // With nothing open, the head has no count and the initiative no mark.
  await owner.keyboard.press('Escape');
  await mine.waitFor({ state: 'hidden' });
  assert.equal(await owner.locator('[data-comments-open]').count(), 0);
  assert.equal(await owner.locator('[data-comments-for]').count(), 0);
  // Share offers the comment role by name and by link.
  await owner.locator('#plan-share').click();
  await owner.locator('#share-person').waitFor();
  assert.equal(await owner.locator('#share-new-role option[value=comment]').count(), 1);
  assert.equal(await owner.locator('#share-link-role option[value=comment]').count(), 1);
  assert.equal(await owner.locator('#share-link-role option[value=edit]').count(), 0);
  await owner.keyboard.press('Escape');

  assert.deepEqual(errors, []);
  console.log('plan comments browser journey passed');
} finally {
  await browser.close();
}
