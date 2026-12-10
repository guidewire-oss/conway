// specs/042-plan-sharing.md:76 — the page side of plan sharing: role words,
// the shared list, the note in the plan head and the Share dialog.
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import {
  SHARE_ROLES, roleLabel, ownsPlan, canEditPlan, splitPlans, planLink, sharedNoteHTML, sharedPlansHTML,
  shareDialogHTML, accessEventText,
} from '../app/js/planshare.js';

const readFileSyncText = async (rel) => readFileSync(new URL(rel, import.meta.url), 'utf8');

const access = (extra = {}) => ({
  owner: 'morgan', role: 'owner', canShare: true, linkRole: 'none', named: 2, limit: 200, sso: false, events: [],
  people: [
    { person: 'riley', role: 'view', via: 'named', pending: false },
    { person: 'dana@example.com', role: 'edit', via: 'named', pending: true },
  ], ...extra,
});

test('a role decides what the page offers', () => {
  assert.equal(ownsPlan({}), true, 'a plan with no role comes from before sharing: its reader owns it');
  assert.equal(ownsPlan({ access: 'owner' }), true);
  assert.equal(ownsPlan({ access: 'edit' }), false);
  assert.equal(canEditPlan({ access: 'edit' }), true);
  for (const role of ['view', 'comment']) assert.equal(canEditPlan({ access: role }), false, role);
  assert.deepEqual(SHARE_ROLES, ['view', 'comment', 'edit'], 'the comment role is offered now that comments exist (Decision 7)');
  assert.equal(roleLabel('view'), 'Can view');
  assert.equal(roleLabel('edit'), 'Can edit');
  assert.equal(roleLabel('nonsense'), 'No access');
});

test('shared plans are listed apart from the reader\'s own, with owner and role', () => {
  const { own, shared } = splitPlans([{ id: 'a', name: 'Mine', access: 'owner' }, { id: 'b', name: 'Atlas <half-year>', access: 'view', sharedBy: 'morgan', teamCount: 3, initiativeCount: 5 }]);
  assert.deepEqual(own.map((p) => p.id), ['a']);
  const html = sharedPlansHTML(shared);
  assert.match(html, /Shared with you/);
  assert.match(html, /Atlas &lt;half-year&gt;/, 'a plan name is escaped');
  assert.match(html, /morgan/);
  assert.match(html, /Can view/);
  assert.doesNotMatch(html, /plan-del/, 'a shared plan offers no delete');
  assert.equal(sharedPlansHTML([]), '');
});

test('the plan head says who shared the plan, the role and what it allows', () => {
  assert.equal(sharedNoteHTML({ access: 'owner' }), '');
  const view = sharedNoteHTML({ access: 'view', sharedBy: 'morgan' });
  assert.match(view, /Shared with you by morgan/);
  assert.match(view, /Can view/);
  assert.match(view, /read the plan and try changes without saving them/);
  assert.match(view, /To change your role, ask morgan/);
  const edit = sharedNoteHTML({ access: 'edit', sharedBy: '<b>mo</b>' });
  assert.match(edit, /change the plan and save versions/);
  assert.match(edit, /Only the owner can share it, delete it or save an agreement/);
  assert.doesNotMatch(edit, /<b>mo/, 'the owner name is escaped');
});

test('a plan link carries the plan and nothing of the sender\'s view', () => {
  assert.equal(planLink('https://conway.example/?view=plan&plan=old&planView=timeline&team=Atlas#x', 'p 1'), 'https://conway.example/?view=plan&plan=p+1');
});

test('the Share dialog lists the owner, named people, waiting shares and the link setting', () => {
  const html = shareDialogHTML(access(), { planName: 'Atlas "half-year"', link: 'https://conway.example/?view=plan&plan=p1' });
  assert.match(html, /Share “Atlas &quot;half-year&quot;”/);
  assert.match(html, /People with access \(2 of 200 named people\)/);
  assert.match(html, /<strong>morgan<\/strong>[\s\S]*?Owner/);
  assert.match(html, /data-share-person="riley"/);
  assert.match(html, /dana@example\.com<\/strong> <span[^>]*data-share-pending>Waiting for first sign-in/);
  assert.equal((html.match(/data-share-pending/g) || []).length, 1);
  assert.match(html, /<option value="none" selected>Restricted: only the people above can open the plan/);
  assert.match(html, /It never lets them change the plan: add editors by name/);
  assert.doesNotMatch(html, /<option value="edit"[^>]*>Anyone/, 'the link never gives edit (Decision 4)');
  assert.match(html, /<option value="comment">Can comment<\/option>/, 'the comment role is offered by name');
  assert.match(html, /value="https:\/\/conway\.example\/\?view=plan&amp;plan=p1"/);
  assert.match(html, /No one has changed who can open this plan yet/);
  for (const label of ['aria-label="Role for riley"', 'aria-label="Remove riley"', 'for="share-person"', 'aria-label="Link to this plan"']) assert.ok(html.includes(label), label);
});

test('the dialog shows who came in by link, a held comment role, and single sign-on help', () => {
  const html = shareDialogHTML(access({ linkRole: 'view', sso: true,
    people: [{ person: 'sam', role: 'comment', via: 'named' }, { person: 'visitor', role: 'view', via: 'link' }], named: 1,
    events: [{ at: 1796774400, actor: 'morgan', action: 'shared', person: 'sam', role: 'comment' }] }), { planName: 'Atlas', link: 'x' });
  assert.match(html, /Opened the plan with the link:[\s\S]*visitor/);
  assert.doesNotMatch(html, /data-share-person="visitor"/, 'a person who came by link is not a named person');
  assert.match(html, /<option value="comment" selected>Can comment/, 'a role already held stays visible');
  assert.match(html, /or their email address if they have not signed in yet/);
  assert.match(html, /<option value="view" selected>Anyone signed in to this Conway with the link can view/);
  assert.match(html, /Access changes \(1\)/);
});

test('an access change reads as a sentence', () => {
  const at = 1796774400;
  assert.match(accessEventText({ at, actor: 'morgan', action: 'shared', person: 'riley', role: 'view' }), /UTC: morgan shared the plan with riley \(can view\)$/);
  assert.match(accessEventText({ at, actor: 'morgan', action: 'role_changed', person: 'riley', role: 'edit' }), /morgan changed riley to can edit$/);
  assert.match(accessEventText({ at, actor: 'admin', action: 'removed', person: 'riley' }), /admin removed riley$/);
  assert.match(accessEventText({ at, actor: 'morgan', action: 'link_changed', role: 'none' }), /set general access to Restricted$/);
  assert.match(accessEventText({ at, actor: 'morgan', action: 'link_changed', role: 'view' }), /let anyone signed in with the link view$/);
});

test('the page and the server agree on the limit, and the page reads the fields the server sends', () => {
  const go = readFileSync(new URL('../server/planaccess.go', import.meta.url), 'utf8');
  assert.match(go, /planShareLimit = 200\b/);
  for (const field of ['"owner"', '"role"', '"canShare"', '"people"', '"linkRole"', '"named"', '"limit"', '"sso"', '"events"']) assert.ok(go.includes(field), field);
  const rows = readFileSync(new URL('../server/db/shares.go', import.meta.url), 'utf8');
  for (const field of ['json:"person"', 'json:"role"', 'json:"via"', 'json:"at"', 'json:"actor"', 'json:"action"']) assert.ok(rows.includes(field), field);
});

test('controls that change a plan are hidden from a person who can only view it', async () => {
  const { readFile } = await import('node:fs/promises');
  const css = await readFile(new URL('../app/css/style.css', import.meta.url), 'utf8');
  const rule = css.slice(css.indexOf('body.plan-readonly'), css.indexOf('display: none !important', css.indexOf('body.plan-readonly')));
  const hidden = (scope) => rule.split(',').map((s) => s.replace(/[{\s]+$/, '').trim()).filter((s) => s.startsWith(`body.${scope} `)).map((s) => s.slice(`body.${scope} `.length)).sort();
  // Every control the rule hides is named here, so one that stops being
  // hidden, or a new one, fails this test.
  assert.deepEqual(hidden('plan-readonly'), ['#cal-add', '#ord-accept', '#ord-unoptimize', '#remedy-apply', '#sched-save', '#sites-fix', '#unknown-fix',
    '.cal-del', '.ord-edit', '.ord-pin', '.pod-edit', '.setup-apply', '.setup-dismiss', '.setup-keep'].sort());
  assert.deepEqual(hidden('plan-not-owner'), ['.bl-activate', '.bl-delete', '.bl-save']);
  assert.ok(!rule.includes('#ord-optimize,'), 'the optimized-order preview saves nothing, so a viewer may open it');
});

test('a dialog that repaints keeps the wrapper the modal controller made', async () => {
  const modal = await readFileSyncText('../app/js/modal.js');
  assert.match(modal, /export function setModalContent\(ov, html\)/);
  const share = await readFileSyncText('../app/js/planshare.js');
  assert.match(share, /setModalContent\(ov, shareDialogHTML\(/, 'the Share dialog repaints through the controller');
  assert.doesNotMatch(share.slice(share.indexOf('const paint')), /ov\.innerHTML = shareDialogHTML/);
  const body = modal.slice(modal.indexOf('export function setModalContent'), modal.indexOf('function wrapDialog'));
  assert.match(body, /generatedLabels\.get\(ov\)/, 'the heading id the controller generated moves to the new heading');
  assert.match(body, /setAttribute\('aria-labelledby', heading\.id\)/);
});

test('the hint for single sign-on is a whole sentence', () => {
  const html = shareDialogHTML(access({ sso: true }), { planName: 'Atlas', link: 'x' });
  assert.match(html, /a person your organisation has given no Conway role cannot sign in, so cannot open the plan\./);
});

test('a person with no manager role keeps the Plans menu button', async () => {
  const main = await readFileSyncText('../app/js/main.js');
  assert.match(main, /group\?\.querySelectorAll\('\.dropdown-menu \.tab'\)/, 'only the menu entries are narrowed, never the button that opens the menu');
});
