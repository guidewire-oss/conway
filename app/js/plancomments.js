// Plan comments (specs/042-plan-sharing.md:213): a person with the comment
// role or above writes on the plan or on one initiative. Rendering is pure and
// exported for tests; openComments owns the dialog and its requests. A comment
// never changes the plan, so nothing here touches the plan on screen except
// the open count and the marks that say where comments are.
import { openModal, closeModal, setModalContent } from './modal.js';

const esc = (value) => String(value ?? '').replace(/[&<>"']/g, (c) => ({ '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;' }[c]));
const when = (at) => (Number.isFinite(at) && at > 0 ? new Date(at * 1000).toISOString().slice(0, 16).replace('T', ' ') + ' UTC' : 'time unknown');
const grouped = (n) => String(n).replace(/\B(?=(\d{3})+(?!\d))/g, ',');

// The server holds the same limit (plancomments.go, spec 042 NFR-005).
export const COMMENT_MAX = 2000;

// commentsButtonHTML is the plan head's Comments button. It carries the number
// of open comments once that is known (AC 4.3). While the count is still being
// read, and when it could not be read, it says so: no badge always means none
// are open.
export function commentsButtonHTML(open, failed = false) {
  const badge = failed ? ' <span class="badge text-bg-secondary" data-comments-unknown>count unavailable</span>'
    : open == null ? ' <span class="badge text-bg-secondary" data-comments-loading>counting…</span>'
    : open > 0 ? ` <span class="badge text-bg-warning" data-comments-open>${open} open</span>` : '';
  return `<button class="btn btn-secondary" type="button" id="plan-comments" title="Read and add comments on this plan and its initiatives">Comments${badge}</button>`;
}

// readSequence orders the reads of one plan's comment list, so an answer that
// arrives after a newer read began is not applied over it. next(id) starts a
// read and returns its number; isLatest(id, n) says whether no read of that
// plan began after it.
export function readSequence() {
  const latest = new Map();
  return {
    next(id) { const n = (latest.get(id) || 0) + 1; latest.set(id, n); return n; },
    isLatest: (id, n) => latest.get(id) === n,
  };
}

// openCommentCounts counts open comments per initiative, by the name each
// comment was written against.
export function openCommentCounts(comments) {
  const counts = new Map();
  for (const c of comments || []) {
    if (c.initiative && !c.resolvedAt) counts.set(c.initiative, (counts.get(c.initiative) || 0) + 1);
  }
  return counts;
}

// initiativeCommentsHTML marks an initiative that has open comments. The mark
// is a button: it opens those comments.
export function initiativeCommentsHTML(name, counts) {
  const n = counts?.get?.(name) || 0;
  if (!n) return '';
  return `<button type="button" class="btn btn-sm btn-warning ord-comments" data-comments-for="${esc(name)}" title="Read the open comments on this initiative">${n} open comment${n === 1 ? '' : 's'}</button>`;
}

// commentBodyProblem says why a comment cannot be sent, or '' when it can.
// Length is counted in characters, as the server counts it.
// commentBodyText is a comment as it is sent and stored: without the space
// around it. The check, the running count and the request all use it, so they
// never disagree near the limit.
export const commentBodyText = (raw) => String(raw ?? '').trim();

export function commentBodyProblem(raw) {
  const body = commentBodyText(raw);
  if (!body) return 'Write the comment before adding it.';
  const n = [...body].length;
  if (n > COMMENT_MAX) return `A comment can be at most ${grouped(COMMENT_MAX)} characters; this one has ${grouped(n)}. Shorten it and add it again.`;
  return '';
}

// A comment is shown as the text it is: escaped, with its line breaks kept by
// the style.
export const commentBodyHTML = (body) => `<p class="comment-body mb-1">${esc(body)}</p>`;

const placeHTML = (c) => (c.initiative
  ? `On <strong>${esc(c.initiative)}</strong>${c.initiativeGone ? ' <span class="badge text-bg-secondary" data-comment-gone>no longer in the plan</span>' : ''}`
  : 'On the plan');

// countText is the running count under a text box. Past the limit it says so
// in words, before the comment is sent.
export function countText(text) {
  const n = [...commentBodyText(text)].length;
  return `${grouped(n)} of ${grouped(COMMENT_MAX)} characters${n > COMMENT_MAX ? `: ${grouped(n - COMMENT_MAX)} over the limit` : ''}`;
}

// commentItemHTML is one comment. It offers only what the server said this
// reader may do with it. mode is '', 'edit' (the author is rewriting it) or
// 'delete' (asking before it is removed); editText is what the author has
// typed so far, kept across repaints.
export function commentItemHTML(c, mode = '', editText) {
  const id = esc(c.id);
  const resolved = c.resolvedAt > 0;
  const which = `by ${esc(c.author)} from ${when(c.createdAt)}`;
  const head = `<div class="small"><strong>${esc(c.author)}</strong> · ${when(c.createdAt)}${c.editedAt > 0 ? ` · edited ${when(c.editedAt)}` : ''}</div>
    <div class="small text-body-secondary mb-1">${placeHTML(c)}</div>`;
  if (mode === 'edit') {
    return `<li class="list-group-item" data-comment="${id}">${head}
      <label class="form-label visually-hidden" for="comment-edit-${id}">Your comment</label>
      <textarea class="form-control mb-2" id="comment-edit-${id}" rows="3" data-comment-edit-body="${id}" aria-describedby="comments-error">${esc(editText ?? c.body)}</textarea>
      <div class="d-flex flex-wrap gap-2"><button type="button" class="btn btn-sm btn-primary" data-comment-save="${id}">Save comment</button>
        <button type="button" class="btn btn-sm btn-secondary" data-comment-cancel="${id}">Keep it as it was</button></div></li>`;
  }
  const actions = mode === 'delete'
    ? `<span class="small" id="comment-delete-q-${id}">Delete this comment? It cannot be brought back.</span>
       <button type="button" class="btn btn-sm btn-danger" data-comment-confirm="${id}" aria-describedby="comment-delete-q-${id}">Delete comment</button>
       <button type="button" class="btn btn-sm btn-secondary" data-comment-keep="${id}" aria-describedby="comment-delete-q-${id}">Keep it</button>`
    : `${c.canResolve ? `<button type="button" class="btn btn-sm btn-outline-secondary" data-comment-resolve="${id}" data-resolved="${resolved ? 0 : 1}" aria-label="${resolved ? 'Reopen' : 'Resolve'} the comment ${which}">${resolved ? 'Reopen' : 'Resolve'}</button>` : ''}
       ${c.canEdit ? `<button type="button" class="btn btn-sm btn-outline-secondary" data-comment-edit="${id}" aria-label="Edit your comment from ${when(c.createdAt)}">Edit</button>` : ''}
       ${c.canDelete ? `<button type="button" class="btn btn-sm btn-outline-danger" data-comment-delete="${id}" aria-label="Delete the comment ${which}">Delete</button>` : ''}`;
  return `<li class="list-group-item" data-comment="${id}">${head}${commentBodyHTML(c.body)}
    ${resolved ? `<div class="mb-1"><span class="badge text-bg-success" data-comment-resolved>Resolved by ${esc(c.resolvedBy)} · ${when(c.resolvedAt)}</span></div>` : ''}
    <div class="d-flex flex-wrap align-items-center gap-2" data-comment-actions>${actions}</div></li>`;
}

// commentsBodyHTML is everything in the dialog below its status lines: the
// form, the open comments and the resolved ones. opts.on is what a new comment
// is about; opts.filter, when set, shows one initiative's comments alone.
// opts.modes maps a comment id to 'edit' or 'delete'; opts.edits holds text
// being rewritten; opts.resolvedOpen keeps the resolved group open.
export function commentsBodyHTML(data, opts = {}) {
  const { initiatives = [], on = '', filter = '', modes = {}, edits = {}, draft = '', resolvedOpen = false } = opts;
  const all = data?.comments || [];
  const shown = filter ? all.filter((c) => c.initiative === filter) : all;
  const open = shown.filter((c) => !c.resolvedAt), done = shown.filter((c) => c.resolvedAt > 0);
  const limit = data?.limit || 500, full = all.length >= limit;
  const item = (c) => commentItemHTML(c, modes[c.id] || '', edits[c.id]);
  const form = data?.canComment
    ? `${full ? `<p class="alert alert-warning py-2" data-comments-full>This plan holds ${limit} comments, the most a plan can have. Delete comments that are no longer needed to add another.</p>` : ''}
    <form data-comment-form novalidate class="mb-3">
      <label class="form-label" for="comment-body">Add a comment</label>
      <textarea class="form-control" id="comment-body" rows="3" aria-describedby="comment-hint comments-error">${esc(draft)}</textarea>
      <div class="form-text" id="comment-hint">Everyone who can open the plan sees it. A comment does not change the plan. <span data-comment-count>${countText(draft)}</span></div>
      <div class="d-flex flex-wrap gap-2 align-items-end mt-2">
        <div class="flex-grow-1"><label class="form-label" for="comment-on">Comment on</label>
          <select class="form-select" id="comment-on"><option value="">The plan as a whole</option>${initiatives.map((n) => `<option value="${esc(n)}"${n === on ? ' selected' : ''}>${esc(n)}</option>`).join('')}</select></div>
        <button class="btn btn-primary" type="submit" data-comment-add${full ? ' disabled' : ''}>Add comment</button>
      </div>
    </form>`
    : `<p class="alert alert-secondary py-2" data-comments-readonly>You have the ${esc(data?.role || 'view')} role on this plan, so you can read comments but not add them. Ask the plan’s owner, ${esc(data?.owner)}, for the comment role.</p>`;
  const note = filter
    ? `<p class="small mb-2" data-comments-filter>Showing comments on <strong>${esc(filter)}</strong>. <button type="button" class="btn btn-link p-0 align-baseline" data-comments-all>Show all comments</button></p>` : '';
  const empty = filter ? `No open comments on ${esc(filter)}.` : done.length ? 'No open comments.' : `No comments yet.${data?.canComment ? ' Add the first one above.' : ''}`;
  return `${form}${note}
    <h3 class="h6" tabindex="-1" data-comments-heading>Open (${open.length})</h3>
    ${open.length ? `<ul class="list-group mb-3" data-comments-list>${open.map(item).join('')}</ul>` : `<p class="hint" data-comments-empty>${empty}</p>`}
    ${done.length ? `<details class="mb-3" data-comments-resolved${resolvedOpen ? ' open' : ''}><summary>Resolved (${done.length})</summary><ul class="list-group mt-2">${done.map(item).join('')}</ul></details>` : ''}
    <div class="mt-3 d-flex flex-wrap gap-2"><button class="btn btn-secondary" type="button" data-comments-done>Done</button>
      <a class="btn btn-outline-secondary" href="docs.html#plan-comments" target="_blank" rel="noopener">Comments guide</a></div>`;
}

// commentsDialogHTML is the whole dialog: its heading, the two status lines,
// and the body. The status lines sit outside the body, which is the only part
// repainted, so a message written after a repaint is announced.
export function commentsDialogHTML(data, opts = {}) {
  return `<div class="modal-box">
    <div class="modal-head"><h2>Comments on “${esc(opts.planName)}”</h2><button type="button" class="btn btn-secondary" data-comments-close aria-label="Close comments">✕</button></div>
    <p id="comments-status" role="status" aria-live="polite" class="hint mb-2">${data ? '' : 'Loading comments…'}</p>
    <p id="comments-error" role="alert" class="text-danger mb-2" hidden></p>
    <div data-comments-body>${data ? commentsBodyHTML(data, opts) : ''}</div>
  </div>`;
}

let overlay = null, opened = 0;

// openComments shows the Comments dialog. Every change is sent at once and the
// list is read again, so the dialog shows what the server holds. A refusal or
// a failure stays in the dialog, with what was typed kept, and says what to do
// next. onChanged(data) runs with every list read, also after the dialog was
// closed, so the page's open count and marks never lag behind a saved change.
export function openComments({ plan, request, on = '', only = false, onChanged }) {
  if (!overlay) {
    overlay = document.createElement('div');
    overlay.id = 'comments-overlay';
    document.body.appendChild(overlay);
  }
  const ov = overlay, mine = ++opened;
  const base = `/api/plan/${encodeURIComponent(plan.id)}/comments`;
  const initiatives = (plan.initiatives || []).map((i) => i.name);
  const state = { data: null, on, filter: only ? on : '', modes: {}, edits: {}, resolvedOpen: false, busy: false };
  const live = () => mine === opened && !ov.hidden;
  const close = () => { if (mine === opened) closeModal(ov); };
  const say = (text, error = false) => {
    if (!live()) return;
    const status = ov.querySelector('#comments-status'), alert = ov.querySelector('#comments-error');
    if (status) status.textContent = error ? '' : text;
    if (alert) { alert.textContent = error ? text : ''; alert.hidden = !error; }
  };
  const reason = async (r, fallback) => ((await r?.text().catch(() => ''))?.trim().slice(0, 400)) || fallback;
  const count = () => {
    const box = ov.querySelector('#comment-body'), out = ov.querySelector('[data-comment-count]');
    if (box && out) out.textContent = countText(box.value);
  };
  // keep reads what the person has typed or chosen out of the dialog before
  // it is repainted, so a repaint never loses it.
  const keep = () => {
    const chosen = ov.querySelector('#comment-on');
    if (chosen) {
      state.on = chosen.value;
      // Choosing something else to comment on ends the one-initiative view,
      // so the new comment is in the list it is added to.
      if (state.filter && state.on !== state.filter) state.filter = '';
    }
    const group = ov.querySelector('[data-comments-resolved]');
    if (group) state.resolvedOpen = group.open;
    ov.querySelectorAll('[data-comment-edit-body]').forEach((el) => { state.edits[el.dataset.commentEditBody] = el.value; });
    return ov.querySelector('#comment-body')?.value || '';
  };
  // paint draws the body. The heading and status lines stay as they are.
  const paint = (focus, draft = '') => {
    for (const id of Object.keys(state.edits)) if (state.modes[id] !== 'edit') delete state.edits[id];
    const opts = { planName: plan.name, initiatives, on: state.on, filter: state.filter, modes: state.modes, edits: state.edits, draft, resolvedOpen: state.resolvedOpen };
    const body = ov.querySelector('[data-comments-body]');
    if (body) body.innerHTML = commentsBodyHTML(state.data, opts);
    else { setModalContent(ov, commentsDialogHTML(state.data, opts)); ov.querySelector('[data-comments-close]').addEventListener('click', close); }
    ov.querySelector('[data-comments-done]').addEventListener('click', close);
    ov.querySelector('[data-comment-form]')?.addEventListener('submit', add);
    ov.querySelector('#comment-body')?.addEventListener('input', () => { count(); say(''); });
    ov.querySelector('#comment-on')?.addEventListener('change', () => { if (state.filter && ov.querySelector('#comment-on').value !== state.filter) repaint('#comment-on'); });
    ov.querySelector('[data-comments-all]')?.addEventListener('click', () => { state.filter = ''; repaint('[data-comments-heading]', true); });
    const each = (selector, fn) => ov.querySelectorAll(selector).forEach((el) => el.addEventListener('click', () => { if (!state.busy) fn(el); }));
    each('[data-comment-resolve]', (el) => resolve(el.dataset.commentResolve, el.dataset.resolved === '1'));
    each('[data-comment-edit]', (el) => { state.modes = { ...state.modes, [el.dataset.commentEdit]: 'edit' }; repaint(`#comment-edit-${CSS.escape(el.dataset.commentEdit)}`); });
    each('[data-comment-cancel]', (el) => { delete state.modes[el.dataset.commentCancel]; delete state.edits[el.dataset.commentCancel]; repaint(`[data-comment-edit="${CSS.escape(el.dataset.commentCancel)}"]`, false, true); });
    each('[data-comment-save]', (el) => save(el.dataset.commentSave));
    each('[data-comment-delete]', (el) => { state.modes = { ...state.modes, [el.dataset.commentDelete]: 'delete' }; repaint(`[data-comment-keep="${CSS.escape(el.dataset.commentDelete)}"]`); });
    each('[data-comment-keep]', (el) => { delete state.modes[el.dataset.commentKeep]; repaint(`[data-comment-delete="${CSS.escape(el.dataset.commentKeep)}"]`); });
    each('[data-comment-confirm]', (el) => remove(el.dataset.commentConfirm));
    (focus && ov.querySelector(focus))?.focus();
  };
  // repaint redraws with everything typed kept. keepFilter stops the "Comment
  // on" choice from being read as leaving the one-initiative view; dropped is
  // set when an edit was just cancelled, so its text is not read back.
  const repaint = (focus, keepFilter = false, dropped = false) => {
    const filter = state.filter, edits = dropped ? { ...state.edits } : null;
    const draft = keep();
    if (keepFilter) state.filter = filter;
    if (edits) state.edits = edits;
    paint(focus, draft);
  };
  // refresh reads the list for the page alone, after the dialog has gone.
  const refresh = async () => {
    try { const r = await request(base); if (r?.ok) onChanged?.(await r.json()); } catch { /* the next open reads it */ }
  };
  // load reads the list and repaints. saved is what has just been stored: if
  // the list cannot be read again, the message says the change itself held.
  const load = async (message, focus, { saved = '', clearDraft = false, openResolved = false } = {}) => {
    let r = null;
    try { r = await request(base); } catch { r = null; }
    let data = null;
    if (r?.ok) { try { data = await r.json(); } catch { data = null; } }
    if (data) onChanged?.(data);
    if (!live()) return;
    if (!data) {
      const why = r && !r.ok ? await reason(r, '') : '';
      say(saved ? `${saved}, but the list could not be read again${why ? `: ${why}` : '.'} Close this dialog and open Comments again to see it.`
        : (why || 'The comments could not be read: the connection failed. Close this dialog and open Comments again.'), true);
      return;
    }
    const draft = keep();
    if (openResolved) state.resolvedOpen = true;
    state.data = data;
    paint(focus, clearDraft ? '' : draft);
    say(message || '');
  };
  // send makes one change. On a refusal the dialog stays as it is, with what
  // was typed kept, and shows the server's reason. One change runs at a time.
  const send = async (path, options, fallback) => {
    if (state.busy) return false;
    state.busy = true;
    let r = null;
    try { r = await request(base + path, { headers: { 'Content-Type': 'application/json' }, ...options }); } catch { r = null; }
    state.busy = false;
    if (!live()) { if (r?.ok) refresh(); return false; }
    if (!r?.ok) { say(await reason(r, fallback), true); return false; }
    return true;
  };
  async function add(event) {
    event.preventDefault();
    const box = ov.querySelector('#comment-body'), button = ov.querySelector('[data-comment-add]');
    if (button.disabled || state.busy) return;
    const problem = commentBodyProblem(box.value);
    if (problem) { say(problem, true); box.focus(); return; }
    const initiative = ov.querySelector('#comment-on').value;
    button.disabled = true;
    const ok = await send('', { method: 'POST', body: JSON.stringify({ body: commentBodyText(box.value), initiative }) }, 'The comment was not added: the connection failed. Your text is kept; try again.');
    if (!live()) return;
    if (!ok) { button.disabled = false; box.focus(); return; }
    // The comment is stored: the box is emptied now, so a failed list read
    // cannot lead to it being added twice.
    box.value = ''; count(); button.disabled = false;
    await load(initiative ? `Comment added on ${initiative}.` : 'Comment added on the plan.', '#comment-body', { saved: 'Your comment was added', clearDraft: true });
  }
  async function resolve(id, resolved) {
    if (!await send(`/${encodeURIComponent(id)}`, { method: 'PATCH', body: JSON.stringify({ resolved }) }, `The comment was not ${resolved ? 'resolved' : 'reopened'}: the connection failed. Try again.`)) return;
    await load(resolved ? 'Comment resolved. It is kept under Resolved and can be reopened.' : 'Comment reopened.', `[data-comment-resolve="${CSS.escape(id)}"]`,
      { saved: `The comment was ${resolved ? 'resolved' : 'reopened'}`, openResolved: resolved });
  }
  async function save(id) {
    const box = ov.querySelector(`#comment-edit-${CSS.escape(id)}`);
    const problem = commentBodyProblem(box.value);
    if (problem) { say(problem, true); box.focus(); return; }
    if (!await send(`/${encodeURIComponent(id)}`, { method: 'PATCH', body: JSON.stringify({ body: commentBodyText(box.value) }) }, 'The comment was not changed: the connection failed. Your text is kept; try again.')) { if (live()) box.focus(); return; }
    delete state.modes[id]; delete state.edits[id];
    ov.querySelector(`[data-comment-edit-body="${CSS.escape(id)}"]`)?.removeAttribute('data-comment-edit-body');
    await load('Comment changed.', `[data-comment-edit="${CSS.escape(id)}"]`, { saved: 'Your change was saved' });
  }
  async function remove(id) {
    if (!await send(`/${encodeURIComponent(id)}`, { method: 'DELETE' }, 'The comment was not deleted: the connection failed. Try again.')) return;
    delete state.modes[id];
    await load('Comment deleted.', '[data-comments-heading]', { saved: 'The comment was deleted' });
  }
  setModalContent(ov, commentsDialogHTML(null, { planName: plan.name }));
  ov.querySelector('[data-comments-close]').addEventListener('click', close);
  openModal(ov);
  load('', state.filter ? '[data-comments-heading]' : '#comment-body');
}
