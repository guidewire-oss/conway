// specs/042-plan-sharing.md:213 — the page side of plan comments: the count in
// the plan head, the mark on an initiative, and the Comments dialog.
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import {
  COMMENT_MAX, commentsButtonHTML, openCommentCounts, initiativeCommentsHTML, commentBodyProblem,
  commentItemHTML, commentsDialogHTML, commentsBodyHTML, commentBodyHTML, countText, commentBodyText, readSequence,
} from '../app/js/plancomments.js';
import { SHARE_ROLES, shareDialogHTML, sharedNoteHTML, canCommentOnPlan } from '../app/js/planshare.js';
import { orderTableHTML } from '../app/js/order.js';

const comment = (extra = {}) => ({
  id: 7, author: 'riley', createdAt: 1796774400, body: 'Beacon looks short.', canEdit: false, canResolve: false, canDelete: false, ...extra,
});
const data = (extra = {}) => ({
  comments: [
    comment({ id: 1, initiative: 'Checkout redesign' }),
    comment({ id: 2, body: 'Done with this.', resolvedBy: 'morgan', resolvedAt: 1796778000 }),
    comment({ id: 3, initiative: 'Old name', initiativeGone: true, author: 'dana', editedAt: 1796779000 }),
  ],
  open: 2, limit: 500, maxLength: 2000, role: 'view', owner: 'morgan', canComment: false, ...extra,
});
const dialog = (d, opts = {}) => commentsDialogHTML(d, { planName: 'Atlas & Beacon', initiatives: ['Checkout redesign', 'Search relevance'], ...opts });

test('the plan head button says how many comments are open', () => {
  assert.match(commentsButtonHTML(null), /Comments <span class="badge text-bg-secondary" data-comments-loading>counting…<\/span>/, 'before the count is known it says so, so no badge always means none are open');
  assert.doesNotMatch(commentsButtonHTML(0), /data-comments-loading|data-comments-open/);
  assert.match(commentsButtonHTML(0), />Comments<\/button>/);
  assert.match(commentsButtonHTML(1), /Comments <span class="badge text-bg-warning" data-comments-open>1 open<\/span>/);
  assert.match(commentsButtonHTML(12), /data-comments-open>12 open</);
});

test('open comments are counted per initiative, as each was named when written', () => {
  const counts = openCommentCounts(data().comments);
  assert.deepEqual([...counts], [['Checkout redesign', 1], ['Old name', 1]], 'a resolved comment and a comment on the plan are not counted');
  assert.equal(initiativeCommentsHTML('Search relevance', counts), '');
  const mark = initiativeCommentsHTML('Checkout <redesign>', new Map([['Checkout <redesign>', 2]]));
  assert.match(mark, /<button type="button" class="btn btn-sm btn-warning ord-comments" data-comments-for="Checkout &lt;redesign&gt;"/);
  assert.match(mark, />2 open comments<\/button>/);
  assert.match(initiativeCommentsHTML('A', new Map([['A', 1]])), />1 open comment<\/button>/);
});

test('the commitments table marks an initiative with open comments', () => {
  const sched = { initiatives: [{ name: 'Checkout redesign', proposedRank: 1, statedRank: 1, startWeek: 0, commitWeek: 4, slices: [] }], periodStart: '2027-01-04' };
  const html = orderTableHTML(sched, { commentCounts: new Map([['Checkout redesign', 3]]) });
  assert.match(html, /data-comments-for="Checkout redesign"[^>]*>3 open comments</);
  assert.doesNotMatch(orderTableHTML(sched, {}), /ord-comments/);
});

test('a comment that cannot be sent says why before it is sent', () => {
  assert.equal(commentBodyProblem('  \n '), 'Write the comment before adding it.');
  assert.equal(commentBodyProblem('é'.repeat(COMMENT_MAX)), '');
  assert.match(commentBodyProblem('é'.repeat(COMMENT_MAX + 1)), /at most 2,000 characters; this one has 2,001/);
  assert.equal(COMMENT_MAX, 2000);
  assert.match(readFileSync(new URL('../server/plancomments.go', import.meta.url), 'utf8'), /planCommentMaxBody = 2000\b/, 'the page and the server agree on the length');
});

test('a comment shows its author, time, where it was written and its text as text', () => {
  const html = commentItemHTML(comment({ body: 'Line one\n<b>two</b>', initiative: 'Checkout redesign' }));
  assert.match(html, /<strong>riley<\/strong>/);
  assert.match(html, /2026-12-0\d \d\d:\d\d UTC/);
  assert.match(html, /On <strong>Checkout redesign<\/strong>/);
  assert.match(html, /Line one\n&lt;b&gt;two&lt;\/b&gt;/, 'markup in a comment is shown, not run');
  assert.match(commentBodyHTML('a\nb'), /class="[^"]*comment-body/, 'line breaks are kept by the style, not by markup');
  assert.match(commentItemHTML(comment()), /On the plan/);
  assert.doesNotMatch(html, /data-comment-(edit|resolve|delete)/, 'nothing the server would refuse is offered');
});

test('a comment on an initiative that is gone keeps the name it was written against', () => {
  const html = commentItemHTML(data().comments[2]);
  assert.match(html, /On <strong>Old name<\/strong> <span class="badge text-bg-secondary" data-comment-gone>no longer in the plan<\/span>/);
  assert.match(html, /edited 2026-12-0\d/);
});

test('a resolved comment says who resolved it and offers reopening to those who may', () => {
  const resolved = commentItemHTML(comment({ id: 2, resolvedBy: 'morgan', resolvedAt: 1796778000, canResolve: true }));
  assert.match(resolved, /data-comment-resolved>Resolved by morgan/);
  assert.match(resolved, /data-comment-resolve="2" data-resolved="0"[^>]*>Reopen</);
  const open = commentItemHTML(comment({ canEdit: true, canResolve: true, canDelete: true }));
  assert.match(open, /data-comment-resolve="7" data-resolved="1"[^>]*>Resolve</);
  // Two comments by one person are told apart by their time.
  assert.match(open, /data-comment-resolve="7"[^>]*aria-label="Resolve the comment by riley from 2026-12-09 00:00 UTC"/);
  assert.match(open, /data-comment-edit="7"[^>]*aria-label="Edit your comment from 2026-12-09 00:00 UTC"/);
  assert.match(open, /data-comment-delete="7"[^>]*aria-label="Delete the comment by riley from 2026-12-09 00:00 UTC"/);
});

test('the question before a delete is tied to both of its answers', () => {
  const html = commentItemHTML(comment({ canDelete: true }), 'delete');
  assert.match(html, /id="comment-delete-q-7">Delete this comment\? It cannot be brought back\.</);
  assert.match(html, /data-comment-confirm="7" aria-describedby="comment-delete-q-7">Delete comment</);
  assert.match(html, /data-comment-keep="7" aria-describedby="comment-delete-q-7">Keep it</);
});

test('a comment being rewritten keeps what was typed when the list is drawn again', () => {
  const c = comment({ canEdit: true });
  assert.match(commentItemHTML(c, 'edit'), /data-comment-edit-body="7"[^>]*>Beacon looks short\.<\/textarea>/, 'it starts from the stored text');
  assert.match(commentItemHTML(c, 'edit', 'Beacon <is> short'), /data-comment-edit-body="7"[^>]*>Beacon &lt;is&gt; short<\/textarea>/);
  const body = commentsBodyHTML(data({ comments: [c] }), { modes: { 7: 'edit' }, edits: { 7: 'half a thought' } });
  assert.match(body, />half a thought<\/textarea>/);
});

test('the running count says when the text is over the limit, in words', () => {
  assert.equal(countText(''), '0 of 2,000 characters');
  assert.equal(countText('x'.repeat(2000)), '2,000 of 2,000 characters');
  assert.equal(countText('x'.repeat(2003)), '2,003 of 2,000 characters: 3 over the limit');
  assert.equal(countText('😀'.repeat(2)), '2 of 2,000 characters', 'an emoji is one character, as the server counts it');
  // The counter, the check and the request all measure the text as it is sent.
  const padded = '  ' + 'x'.repeat(1999) + '\n\n';
  assert.equal(countText(padded), '1,999 of 2,000 characters');
  assert.equal(commentBodyProblem(padded), '');
  assert.equal(commentBodyText(padded), 'x'.repeat(1999));
  assert.equal(countText('   '), '0 of 2,000 characters');
});

test('the status lines sit outside the part that is drawn again', () => {
  const html = dialog(data());
  const at = html.indexOf('data-comments-body');
  assert.ok(at > 0);
  assert.ok(html.indexOf('id="comments-status"') < at && html.indexOf('id="comments-error"') < at, 'a repaint of the body leaves the live regions in place');
  const body = commentsBodyHTML(data());
  assert.doesNotMatch(body, /comments-status"|id="comments-error"/);
  assert.match(dialog(null), /id="comments-status"[^>]*>Loading comments…</);
});

test('the resolved group stays open when it is asked to', () => {
  assert.match(commentsBodyHTML(data(), { resolvedOpen: true }), /<details class="mb-3" data-comments-resolved open>/);
  assert.match(commentsBodyHTML(data()), /<details class="mb-3" data-comments-resolved>/);
});

test('the dialog lists open comments first and keeps resolved ones apart', () => {
  const html = dialog(data());
  assert.match(html, /<h2>Comments on “Atlas &amp; Beacon”<\/h2>/);
  assert.match(html, /Open \(2\)/);
  assert.match(html, /<details[^>]*data-comments-resolved><summary>Resolved \(1\)<\/summary>/);
  assert.ok(html.indexOf('data-comment="1"') < html.indexOf('data-comments-resolved'), 'open comments come before the resolved group');
  assert.ok(html.indexOf('data-comment="2"') > html.indexOf('data-comments-resolved'));
  assert.match(html, /role="status"/);
  assert.match(html, /role="alert"/);
});

test('a viewer is told why they cannot comment and who to ask', () => {
  const html = dialog(data());
  assert.doesNotMatch(html, /<form[^>]*data-comment-form/);
  assert.match(html, /data-comments-readonly>You have the view role on this plan, so you can read comments but not add them\. Ask the plan’s owner, morgan, for the comment role\./);
});

test('a commenter gets a form with the place to comment on, a length limit and a label', () => {
  const html = dialog(data({ role: 'comment', canComment: true }), { on: 'Search relevance' });
  assert.match(html, /<form[^>]*data-comment-form/);
  assert.match(html, /<label class="form-label" for="comment-body">Add a comment<\/label>/);
  assert.match(html, /<textarea[^>]*id="comment-body"/);
  assert.doesNotMatch(html, /maxlength/, 'a pasted comment is never cut short silently: the limit is said, with a count');
  assert.match(html, /data-comment-count>0 of 2,000 characters</);
  assert.match(html, /<option value="">The plan as a whole<\/option>/);
  assert.match(html, /<option value="Search relevance" selected>Search relevance<\/option>/);
  assert.match(html, /<label class="form-label" for="comment-on">Comment on<\/label>/);
});

test('an empty list says so, and a full plan says how to make room', () => {
  assert.match(dialog(data({ comments: [], open: 0, canComment: true })), /data-comments-empty>No comments yet\./);
  const full = dialog(data({ comments: Array.from({ length: 500 }, (_, i) => comment({ id: i + 1 })), open: 500, canComment: true }));
  assert.match(full, /data-comments-full>This plan holds 500 comments, the most a plan can have\. Delete comments that are no longer needed to add another\./);
  assert.match(full, /data-comment-add[^>]*disabled/);
});

test('the dialog can show one initiative’s comments and says how to see the rest', () => {
  const html = dialog(data(), { on: 'Checkout redesign', filter: 'Checkout redesign' });
  assert.match(html, /data-comment="1"/);
  assert.doesNotMatch(html, /data-comment="3"/);
  assert.match(html, /Showing comments on <strong>Checkout redesign<\/strong>\./);
  assert.match(html, /<button type="button" class="btn btn-link p-0 align-baseline" data-comments-all>Show all comments<\/button>/);
});

test('what a new comment is about is kept apart from which comments are shown', () => {
  const d = data({ canComment: true, role: 'comment' });
  // All comments shown, with an initiative already chosen for the next one.
  const all = commentsBodyHTML(d, { initiatives: ['Checkout redesign', 'Search relevance'], on: 'Search relevance' });
  assert.match(all, /<option value="Search relevance" selected>/);
  assert.match(all, /data-comment="1"/);
  assert.match(all, /data-comment="3"/);
  assert.doesNotMatch(all, /data-comments-filter/);
});

test('the plan head button says when the count could not be read', () => {
  assert.match(commentsButtonHTML(null, true), /Comments <span class="badge text-bg-secondary" data-comments-unknown>count unavailable<\/span>/);
  assert.doesNotMatch(commentsButtonHTML(3), /data-comments-unknown/);
});

test('the comment role is offered by name and by link, and says what it allows', () => {
  assert.deepEqual(SHARE_ROLES, ['view', 'comment', 'edit']);
  const html = shareDialogHTML({ owner: 'morgan', people: [], linkRole: 'comment', named: 0, limit: 200, events: [] }, { planName: 'Atlas', link: 'x' });
  assert.match(html, /<option value="comment">Can comment<\/option>/);
  assert.match(html, /<option value="comment" selected>Anyone signed in to this Conway with the link can comment<\/option>/);
  assert.match(shareDialogHTML({ owner: 'morgan', people: [], linkRole: 'none', named: 0, limit: 200, events: [] }, { planName: 'Atlas', link: 'x' }),
    /<option value="comment">Anyone signed in to this Conway with the link can comment<\/option>/);
  assert.doesNotMatch(html, /<option value="edit"[^>]*>Anyone/, 'the link never gives edit');
  assert.match(html, /<strong>Can comment<\/strong> also adds comments/);
  assert.match(sharedNoteHTML({ access: 'comment', sharedBy: 'morgan' }), /You can read the plan, try changes without saving them, and comment\./);
  assert.equal(canCommentOnPlan({ access: 'view' }), false);
  for (const role of ['comment', 'edit', 'owner', undefined]) assert.equal(canCommentOnPlan({ access: role }), true, String(role));
});

test('a comment’s text keeps its line breaks and wraps long words', () => {
  const css = readFileSync(new URL('../app/css/style.css', import.meta.url), 'utf8');
  assert.match(css, /\.comment-body\s*\{[^}]*white-space:\s*pre-wrap[^}]*overflow-wrap:\s*anywhere/);
});

test('a comment list read that a newer read overtook is not applied', () => {
  const reads = readSequence();
  const opening = reads.next('plan-a');
  assert.ok(reads.isLatest('plan-a', opening));
  const dialog = reads.next('plan-a');
  assert.ok(!reads.isLatest('plan-a', opening), 'the read begun when the plan opened is dropped once the dialog has read');
  assert.ok(reads.isLatest('plan-a', dialog));
  assert.ok(reads.isLatest('plan-b', reads.next('plan-b')), 'each plan is ordered on its own');
  assert.ok(reads.isLatest('plan-a', dialog));
});
