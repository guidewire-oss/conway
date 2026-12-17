// Real-browser journey for specs/043-team-progress.md:61, launched by
// server/teamprogress_browser_test.go against an isolated database. A manager
// enters progress per team on an initiative in flight, watches the overall
// figure follow, is told why a value is refused, and removes a team's figure.
import assert from 'node:assert/strict';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import { readAllUpdates } from './announcement-navigation.mjs';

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
const dialog = page.locator('#init-edit-dialog'), overall = page.locator('#ie-overall');
const team = (name) => dialog.locator(`[data-team-progress="${name}"]`);
const left = (name) => dialog.locator(`[data-team-left="${name}"]`);
const open = async () => {
  await page.locator('.ord-edit[data-edit="Harbour"]').click();
  await dialog.waitFor({ state: 'visible' });
};
const saved = async () => {
  await page.locator('#ie-save').click();
  await dialog.waitFor({ state: 'detached' });
  await page.locator('.ord-edit[data-edit="Harbour"]').waitFor();
};

try {
  await page.goto(`${base}?view=plan&plan=${plan}&planView=order`);
  await page.locator('#login-user').fill(process.env.CONWAY_TEST_USERNAME);
  await page.locator('#login-pass').fill(process.env.CONWAY_TEST_PASSWORD);
  await page.locator('#signin-form button[type=submit]').click();
  await page.locator('#announcements-overlay').waitFor({ state: 'visible' });
  assert.match(await page.locator('#announcements-overlay').textContent(), /Enter progress for each team on an initiative/);
  await readAllUpdates(page);
  await page.keyboard.press('Escape');
  await page.locator('#announcements-overlay').waitFor({ state: 'hidden' });

  // One field per team, blank where the team has no figure of its own; the
  // overall line starts at the initiative's figure (AC 1.1, AC 3.3).
  await open();
  assert.equal(await team('Atlas').inputValue(), '');
  assert.equal(await team('Atlas').getAttribute('placeholder'), '50');
  assert.equal(await team('Beacon').inputValue(), '');
  assert.equal(await overall.textContent(), 'Overall: 50% done. 20 of 40 weeks are left.');
  assert.equal((await left('Atlas').textContent()).trim(), '5');

  // A blank team field shows the figure it would use as the initiative's changes.
  await page.locator('#ie-progress').fill('80');
  await overall.getByText('Overall: 80% done. 8 of 40 weeks are left.').waitFor();
  assert.equal(await team('Beacon').getAttribute('placeholder'), '80');
  await page.locator('#ie-progress').fill('50');
  await overall.getByText('Overall: 50% done. 20 of 40 weeks are left.').waitFor();
  assert.equal(await team('Beacon').getAttribute('placeholder'), '50');

  // Text a number field cannot read is refused, and is not taken for an
  // emptied field.
  await team('Atlas').focus();
  await page.keyboard.type('e');
  await page.locator('#ie-save').click();
  await page.locator('#ie-error').getByText('Progress for Atlas must be a number from 0 to 100. Nothing was saved.').waitFor();

  // The overall figure and the weeks left follow the field before saving (AC 3.4).
  await team('Atlas').fill('100');
  await overall.getByText('Overall: 63% done. 15 of 40 weeks are left.').waitFor();
  assert.equal((await left('Atlas').textContent()).trim(), '0');
  assert.equal((await left('Beacon').textContent()).trim(), '15');

  // A value out of range is refused in place, with the team named (AC 1.4).
  await team('Beacon').fill('150');
  await page.locator('#ie-save').click();
  await page.locator('#ie-error').getByText('Progress for Beacon must be a number from 0 to 100. Nothing was saved.').waitFor();
  assert.ok(await dialog.isVisible(), 'the dialog stays open with the entries');
  assert.equal(await team('Atlas').inputValue(), '100');

  // A team may report nothing done while the initiative says half (AC 3.1).
  await team('Beacon').fill('0');
  await overall.getByText('Overall: 25% done. 30 of 40 weeks are left.').waitFor();
  await saved();

  // Saved figures come back, and clearing the box says progress is not counted.
  await open();
  assert.equal(await team('Atlas').inputValue(), '100');
  assert.equal(await team('Beacon').inputValue(), '0');
  assert.equal(await overall.textContent(), 'Overall: 25% done. 30 of 40 weeks are left.');
  await page.locator('#ie-inflight').uncheck();
  await overall.getByText('Progress is not counted yet: tick In flight below for it to reduce the work left.').waitFor();
  await page.locator('#ie-inflight').check();

  // Emptying a team's field removes its figure (AC 1.3).
  await team('Atlas').fill('');
  await overall.getByText('Overall: 13% done. 35 of 40 weeks are left.').waitFor();
  await saved();
  await open();
  assert.equal(await team('Atlas').inputValue(), '');
  assert.equal(await team('Beacon').inputValue(), '0');

  // On a phone-sized screen every team field stays inside the dialog.
  await page.locator('#ie-cancel').click();
  await page.setViewportSize({ width: 390, height: 780 });
  await open();
  for (const name of ['Atlas', 'Beacon']) {
    await team(name).scrollIntoViewIfNeeded();
    const b = await team(name).boundingBox();
    assert.ok(b.x >= 0 && b.x + b.width <= 390, `${name}'s field is not cut off sideways`);
  }
  assert.equal(await page.evaluate(() => document.documentElement.scrollWidth > innerWidth), false, 'no sideways scroll');
  await page.locator('#ie-cancel').click();

  assert.deepEqual(errors, [], 'no page errors');
  console.log('team progress journey passed');
} catch (e) {
  await page.screenshot({ path: join(artifacts, 'team-progress-failure.png'), fullPage: true }).catch(() => {});
  throw e;
} finally {
  await browser.close();
}
