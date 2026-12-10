// Named plan versions (specs/041-named-plan-versions.md:68): what the page
// says and offers. The server decides; these pin the wording and the controls.
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import {
  VERSION_LIMIT, VERSION_NAME_MAX, cleanVersionName, versionNameProblem,
  saveVersionDialogHTML, versionsListHTML, versionDeleteConfirmHTML, savedVersionPoint,
} from '../app/js/planversions.js';
import { pointLabel, historyFormHTML, historyScoresHTML } from '../app/js/planhistory.js';

const version = (id, name, extra = {}) => ({ ref: `version:${id}`, kind: 'version', at: 1796774400, name, savedBy: 'manager', ...extra });

test('a name is trimmed, and an empty or over-long one is refused with what to do', () => {
  assert.equal(cleanVersionName('  Before   moving Atlas '), 'Before moving Atlas');
  assert.match(versionNameProblem('   '), /Give the version a name/);
  assert.match(versionNameProblem('é'.repeat(VERSION_NAME_MAX + 1)), /at most 80 characters\. Shorten it/);
  assert.equal(versionNameProblem('é'.repeat(VERSION_NAME_MAX)), '', 'length is counted in characters');
  assert.equal(versionNameProblem('\u{1F600}'.repeat(VERSION_NAME_MAX)), '', 'a character outside the basic plane counts once');
  assert.match(versionNameProblem('\u{1F600}'.repeat(VERSION_NAME_MAX + 1)), /at most 80 characters/);
  assert.equal(versionNameProblem('Option A'), '');
  for (const bad of ['a\u0000b', 'bell\u0007']) assert.match(versionNameProblem(bad), /cannot contain control characters\. Remove them/);
});

test('the page and the server agree on the limits', () => {
  const go = readFileSync(new URL('../server/planversions.go', import.meta.url), 'utf8');
  assert.equal(Number(go.match(/planVersionLimit\s*=\s*(\d+)/)[1]), VERSION_LIMIT);
  assert.equal(Number(go.match(/planVersionMaxName\s*=\s*(\d+)/)[1]), VERSION_NAME_MAX);
});

test('the dialog says what a version is, and has a labelled name field and an error region', () => {
  const html = saveVersionDialogHTML({ planName: 'Atlas & Beacon', trialChanges: false });
  assert.match(html, /<h2>Save a version<\/h2>/);
  assert.match(html, /Atlas &amp; Beacon/);
  assert.match(html, /The plan does not change, and a version is not an agreement/);
  assert.match(html, /<label class="form-label" for="version-name">Name<\/label>/);
  assert.match(html, /id="version-error" role="alert"[^>]*hidden/);
  assert.doesNotMatch(html, /data-version-trial/);
});

test('the dialog says when what-if changes on screen are not part of the version', () => {
  const html = saveVersionDialogHTML({ planName: 'Atlas', trialChanges: true });
  assert.match(html, /data-version-trial/);
  assert.match(html, /not saved to the plan, so they are not part of this version/);
  assert.match(html, /save them to the plan first/);
});

test('history lists versions by name with who saved them and a delete control', () => {
  const html = versionsListHTML([{ ref: 'working', kind: 'working', at: 1 }, version(7, 'Option <A>'), { ref: 'checkpoint:3', kind: 'checkpoint', at: 2 }]);
  assert.match(html, /Saved versions \(1 of 50\)/);
  assert.match(html, /<h3[^>]*tabindex="-1"[^>]*data-version-heading/, 'the heading can take focus after a delete');
  assert.match(html, /Option &lt;A&gt;/);
  assert.match(html, /Saved 2026-12-0\d \d\d:\d\d UTC by manager/);
  assert.match(html, /data-version-delete="version:7"[^>]*aria-label="Delete version Option &lt;A&gt;"/);
  assert.equal((html.match(/data-version-row/g) || []).length, 1, 'only versions are listed');
});

test('a person who may only read sees versions without save or delete controls', () => {
  const html = versionsListHTML([version(7, 'Option A')], { canEdit: false });
  assert.match(html, /Option A/);
  assert.doesNotMatch(html, /data-version-delete/);
  assert.doesNotMatch(versionsListHTML([], { canEdit: false }), /Save one/);
});

test('with no version yet the list says so and what to do', () => {
  const html = versionsListHTML([{ ref: 'working', kind: 'working', at: 1 }]);
  assert.match(html, /Saved versions \(0 of 50\)/);
  assert.match(html, /No version saved yet\. Save one before you try an alternative/);
});

test('deleting asks first, and says the plan stays as it is', () => {
  const html = versionDeleteConfirmHTML('version:7', 'Option "A"');
  assert.match(html, /Delete this version\? The plan and its other history stay as they are\./);
  assert.match(html, /data-version-confirm="version:7"/);
  assert.match(html, /data-version-keep="version:7"/);
  assert.match(html, /data-version-name="Option &quot;A&quot;"/);
});

test('the score trend says how many points it covers', () => {
  const html = historyScoresHTML([{ ref: 'working', kind: 'working', at: 1 }, version(7, 'Option A')], { working: { value: 62, word: 'Needs attention' }, 'version:7': { value: 48, word: 'At risk' } });
  assert.match(html, /Version: Option A/);
  assert.match(html, /the 30 most recent points/);
});

test('a version is named in the comparison lists, and the empty history points at saving one', () => {
  assert.equal(pointLabel(version(7, 'Option A')), 'Version: Option A · 2026-12-09 00:00 UTC');
  assert.match(historyFormHTML([{ ref: 'working', kind: 'working', at: 1 }], null), /Save a version now to compare with it after your next change/);
});

test('a stored version is reported as saved even when its reply cannot be read', async () => {
  const good = await savedVersionPoint({ json: async () => ({ point: { ref: 'version:7', kind: 'version', name: 'Option A' } }) }, 'Option A');
  assert.equal(good.ref, 'version:7');
  for (const reply of [{ json: async () => { throw new Error('cut off'); } }, { json: async () => ({}) }, { json: async () => null }]) {
    const point = await savedVersionPoint(reply, 'Option A');
    assert.deepEqual(point, { kind: 'version', name: 'Option A' }, 'the name that was sent stands in for the unread reply');
  }
});
