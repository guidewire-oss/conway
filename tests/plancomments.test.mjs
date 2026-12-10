// specs/042-plan-sharing.md:211 — the page side of plan comments: the count in
// the plan head, the mark on an initiative, and the Comments dialog.
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import {
  COMMENT_MAX, commentsButtonHTML, openCommentCounts, initiativeCommentsHTML, commentBodyProblem,
  commentItemHTML, commentsDialogHTML, commentBodyHTML,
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
  assert.match(commentsButtonHTML(null), /id="plan-comments"[^>]*>Comments<\/button>/, 'before the count is known it says nothing about it');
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
  assert.match(open, /data-comment-edit="7"[^>]*aria-label="Edit your comment"/);
  assert.match(open, /data-comment-delete="7"[^>]*aria-label="Delete the comment by riley"/);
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
  const html = dialog(data(), { on: 'Checkout redesign', only: true });
  assert.match(html, /data-comment="1"/);
  assert.doesNotMatch(html, /data-comment="3"/);
  assert.match(html, /Showing comments on <strong>Checkout redesign<\/strong>\./);
  assert.match(html, /<button type="button" class="btn btn-link p-0 align-baseline" data-comments-all>Show all comments<\/button>/);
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
