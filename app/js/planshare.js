// Plan sharing (specs/042-plan-sharing.md:76): who can open a plan and with
// which role. Rendering is pure and exported for tests; openShare owns the
// dialog and its requests.
import { openModal, closeModal, setModalContent } from './modal.js';

const esc = (value) => String(value ?? '').replace(/[&<>"']/g, (c) => ({ '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;' }[c]));
const when = (at) => (Number.isFinite(at) && at > 0 ? new Date(at * 1000).toISOString().slice(0, 16).replace('T', ' ') + ' UTC' : 'time unknown');

// The roles a person can be given by name, lowest first (spec 042 FR-001).
export const SHARE_ROLES = ['view', 'comment', 'edit'];
const LABELS = { owner: 'Owner', edit: 'Can edit', comment: 'Can comment', view: 'Can view' };
export const roleLabel = (role) => LABELS[role] || 'No access';

// canEditPlan and ownsPlan read the reader's role from a loaded plan. A plan
// with no role comes from a server that predates sharing: its reader owns it.
export const ownsPlan = (plan) => !plan?.access || plan.access === 'owner';
export const canEditPlan = (plan) => ownsPlan(plan) || plan.access === 'edit';
// canCommentOnPlan: every role above view may comment (spec 042 FR-009).
export const canCommentOnPlan = (plan) => canEditPlan(plan) || plan.access === 'comment';

// splitPlans separates a person's own plans from the ones shared with them.
export function splitPlans(plans) {
  const own = [], shared = [];
  for (const p of plans || []) (p.sharedBy ? shared : own).push(p);
  return { own, shared };
}

// planLink is the address to paste to another person: the plan and nothing
// about the sender's current view.
export function planLink(href, id) {
  const url = new URL(href);
  url.search = '';
  url.hash = '';
  url.searchParams.set('view', 'plan');
  url.searchParams.set('plan', id);
  return url.toString();
}

const ALLOWS = {
  edit: 'You can change the plan and save versions. Only the owner can share it, delete it or save an agreement.',
  comment: 'You can read the plan, try changes without saving them, and comment.',
  view: 'You can read the plan and try changes without saving them.',
};

// sharedNoteHTML is the line in the plan head that says a plan is shared with
// the reader, by whom and with what role (AC 3.4).
export function sharedNoteHTML(plan) {
  if (ownsPlan(plan) || !plan.sharedBy) return '';
  return `<p class="alert alert-info py-2 mb-2" data-plan-shared-note><strong>Shared with you by ${esc(plan.sharedBy)}</strong> · <span class="badge text-bg-secondary">${esc(roleLabel(plan.access))}</span> ${esc(ALLOWS[plan.access] || '')} To change your role, ask ${esc(plan.sharedBy)}.</p>`;
}

// sharedPlansHTML lists the plans shared with the reader, apart from their
// own, each with its owner and the reader's role (AC 3.7).
export function sharedPlansHTML(shared) {
  if (!shared.length) return '';
  return `<h2 class="h4 mt-4" id="plans-shared-heading">Shared with you</h2>
    <div class="table-responsive"><table class="table table-sm wip-table" aria-labelledby="plans-shared-heading" data-plans-shared>
      <thead><tr><th scope="col">Name</th><th scope="col">Owner</th><th scope="col">Your role</th><th scope="col">Pods</th><th scope="col">Initiatives</th></tr></thead>
      <tbody>${shared.map((p) => `<tr>
        <td><button type="button" class="btn btn-secondary plan-open" data-id="${esc(p.id)}">${esc(p.name)}</button></td>
        <td class="text-break">${esc(p.sharedBy)}</td><td><span class="badge text-bg-secondary">${esc(roleLabel(p.access))}</span></td>
        <td>${p.teamCount || 0}</td><td>${p.initiativeCount || 0}</td></tr>`).join('')}</tbody></table></div>`;
}

const EVENT_TEXT = {
  shared: (e) => `${e.actor} shared the plan with ${e.person} (${roleLabel(e.role).toLowerCase()})`,
  role_changed: (e) => `${e.actor} changed ${e.person} to ${roleLabel(e.role).toLowerCase()}`,
  removed: (e) => `${e.actor} removed ${e.person}`,
  link_changed: (e) => (e.role === 'none' ? `${e.actor} set general access to Restricted` : `${e.actor} let anyone signed in with the link ${e.role === 'comment' ? 'comment' : 'view'}`),
};
export const accessEventText = (e) => `${when(e.at)}: ${(EVENT_TEXT[e.action] || (() => `${e.actor} changed access`))(e)}`;

const roleSelect = (person, role, id) => {
  const roles = SHARE_ROLES.includes(role) ? SHARE_ROLES : [...SHARE_ROLES, role];
  return `<select class="form-select form-select-sm w-auto" id="${id}" data-share-role="${esc(person)}" aria-label="Role for ${esc(person)}">${roles.map((r) => `<option value="${r}"${r === role ? ' selected' : ''}>${roleLabel(r)}</option>`).join('')}</select>`;
};

// shareDialogHTML is the Share dialog for the plan's owner or an
// administrator (AC 5.1): the owner, named people, people waiting for a first
// sign-in, the link setting and the people who came in by link.
export function shareDialogHTML(access, { planName, link }) {
  const people = access?.people || [];
  const named = people.filter((p) => p.via === 'named'), byLink = people.filter((p) => p.via === 'link');
  const limit = access?.limit || 200, count = access?.named ?? named.length;
  const row = (p, i) => `<li class="list-group-item d-flex flex-wrap justify-content-between align-items-center gap-2" data-share-person="${esc(p.person)}">
      <span class="text-break"><strong>${esc(p.person)}</strong>${p.pending ? ' <span class="badge text-bg-warning" data-share-pending>Waiting for first sign-in</span>' : ''}</span>
      <span class="d-flex flex-wrap align-items-center gap-2">${roleSelect(p.person, p.role, `share-role-${i}`)}
        <button type="button" class="btn btn-sm btn-outline-danger" data-share-remove="${esc(p.person)}" aria-label="Remove ${esc(p.person)}">Remove</button></span></li>`;
  return `<div class="modal-box">
    <div class="modal-head"><h2>Share “${esc(planName)}”</h2><button type="button" class="btn btn-secondary" data-share-close aria-label="Close sharing">✕</button></div>
    <p id="share-status" role="status" aria-live="polite" class="hint mb-2"></p>
    <p id="share-error" role="alert" class="text-danger mb-2" hidden></p>
    <form data-share-form novalidate class="mb-3">
      <label class="form-label" for="share-person">Add a person</label>
      <div class="d-flex flex-wrap gap-2 align-items-start">
        <input class="form-control flex-grow-1 w-auto" id="share-person" type="text" autocomplete="off" autocapitalize="none" spellcheck="false" aria-describedby="share-person-hint share-error">
        <select class="form-select w-auto" id="share-new-role" aria-label="Role for the person you are adding">${SHARE_ROLES.map((r) => `<option value="${r}">${roleLabel(r)}</option>`).join('')}</select>
        <button class="btn btn-primary" type="submit" data-share-add>Share</button>
      </div>
      <div class="form-text" id="share-person-hint">Enter the name the person signs in to Conway with${access?.sso ? ', or their email address if they have not signed in yet. They must be able to sign in to this Conway: a person your organisation has given no Conway role cannot sign in, so cannot open the plan' : ''}. <strong>Can view</strong> reads the plan and tries changes without saving. <strong>Can comment</strong> also adds comments. <strong>Can edit</strong> also changes the plan and saves versions.</div>
    </form>
    <h3 class="h6" tabindex="-1" data-share-heading>People with access (${count} of ${limit} named people)</h3>
    <ul class="list-group mb-3" data-share-list>
      <li class="list-group-item d-flex flex-wrap justify-content-between gap-2"><span class="text-break"><strong>${esc(access?.owner)}</strong></span><span class="badge text-bg-secondary align-self-center">Owner</span></li>
      ${named.map(row).join('')}
    </ul>
    <h3 class="h6">General access</h3>
    <label class="form-label visually-hidden" for="share-link-role">General access</label>
    <select class="form-select mb-1" id="share-link-role" data-share-link aria-describedby="share-link-hint">
      <option value="none"${access?.linkRole === 'none' ? ' selected' : ''}>Restricted: only the people above can open the plan</option>
      <option value="view"${access?.linkRole === 'view' ? ' selected' : ''}>Anyone signed in to this Conway with the link can view</option>
      <option value="comment"${access?.linkRole === 'comment' ? ' selected' : ''}>Anyone signed in to this Conway with the link can comment</option>
    </select>
    <div class="form-text mb-2" id="share-link-hint">The link always asks the person to sign in. It never lets them change the plan: add editors by name.</div>
    ${byLink.length ? `<p class="small mb-1">Opened the plan with the link:</p><ul class="small" data-share-by-link>${byLink.map((p) => `<li class="text-break">${esc(p.person)}</li>`).join('')}</ul>` : ''}
    <div class="d-flex flex-wrap align-items-center gap-2 mb-3">
      <input class="form-control form-control-sm flex-grow-1 w-auto" type="text" readonly value="${esc(link)}" aria-label="Link to this plan" data-share-link-url>
      <button type="button" class="btn btn-sm btn-secondary" data-share-copy>Copy link</button>
    </div>
    <details data-share-events><summary>Access changes (${(access?.events || []).length})</summary>
      ${(access?.events || []).length ? `<ul class="small mt-2">${access.events.map((e) => `<li class="text-break">${esc(accessEventText(e))}</li>`).join('')}</ul>` : '<p class="hint mt-2">No one has changed who can open this plan yet.</p>'}
    </details>
    <div class="mt-3 d-flex flex-wrap gap-2"><button class="btn btn-secondary" type="button" data-share-done>Done</button>
      <a class="btn btn-outline-secondary" href="docs.html#plan-sharing" target="_blank" rel="noopener">Sharing guide</a></div>
  </div>`;
}

let overlay = null, opened = 0;

// openShare shows the Share dialog. Every change is sent at once and the list
// is read again, so the dialog always shows what the server holds. A refusal
// or a failure stays in the dialog and says what to do next.
export function openShare({ plan, request, onChanged }) {
  if (!overlay) {
    overlay = document.createElement('div');
    overlay.id = 'share-overlay';
    document.body.appendChild(overlay);
  }
  const ov = overlay, mine = ++opened;
  const base = `/api/plan/${encodeURIComponent(plan.id)}/access`;
  const live = () => mine === opened && !ov.hidden;
  const close = () => { if (mine === opened) closeModal(ov); };
  const say = (text, error = false) => {
    if (!live()) return;
    const status = ov.querySelector('#share-status'), alert = ov.querySelector('#share-error');
    if (status) status.textContent = error ? '' : text;
    if (alert) { alert.textContent = error ? text : ''; alert.hidden = !error; }
  };
  const reason = async (r, fallback) => ((await r?.text().catch(() => ''))?.trim().slice(0, 400)) || fallback;
  const paint = (access, focus) => {
    setModalContent(ov, shareDialogHTML(access, { planName: plan.name, link: planLink(location.href, plan.id) }));
    ov.querySelector('[data-share-close]').addEventListener('click', close);
    ov.querySelector('[data-share-done]').addEventListener('click', close);
    ov.querySelector('[data-share-form]').addEventListener('submit', add);
    ov.querySelector('[data-share-link]').addEventListener('change', setLink);
    ov.querySelector('[data-share-copy]').addEventListener('click', copy);
    ov.querySelectorAll('[data-share-role]').forEach((el) => el.addEventListener('change', () => setRole(el.dataset.shareRole, el.value)));
    ov.querySelectorAll('[data-share-remove]').forEach((el) => el.addEventListener('click', () => remove(el.dataset.shareRemove)));
    (focus && ov.querySelector(focus))?.focus();
  };
  const load = async (message, focus, problem) => {
    const r = await request(base);
    if (!live()) return;
    if (!r?.ok) { say(await reason(r, 'The access list could not be read: the connection failed. Close this dialog and open Share again.'), true); return; }
    paint(await r.json(), focus);
    if (problem) say(problem, true);
    else if (message) say(message);
  };
  // change sends one change and reads the list again. On a refusal the dialog
  // keeps what was typed and shows the server's reason. A control that already
  // shows the new value (a role, general access) passes revert: the list is
  // read again so it shows what the server holds, with the reason kept and
  // focus back on the control.
  const change = async (path, options, done, focus, fallback, revert = false) => {
    let r = null;
    try { r = await request(base + path, { headers: { 'Content-Type': 'application/json' }, ...options }); } catch { r = null; }
    if (!live()) return false;
    if (!r?.ok) {
      const why = await reason(r, fallback);
      if (revert) await load(undefined, focus, why); else say(why, true);
      return false;
    }
    onChanged?.();
    await load(done, focus);
    return true;
  };
  async function add(event) {
    event.preventDefault();
    const input = ov.querySelector('#share-person'), person = input.value.trim(), role = ov.querySelector('#share-new-role').value;
    if (!person) { say('Enter the sign-in name or email address of the person to share with.', true); input.focus(); return; }
    const button = ov.querySelector('[data-share-add]');
    button.disabled = true;
    const ok = await change(`/people/${encodeURIComponent(person)}`, { method: 'PUT', body: JSON.stringify({ role }) },
      `Shared with ${person}: ${roleLabel(role).toLowerCase()}.`, '#share-person', 'The plan was not shared: the connection failed. Try again.');
    if (!ok && live()) { button.disabled = false; input.focus(); }
  }
  const setRole = (person, role) => change(`/people/${encodeURIComponent(person)}`, { method: 'PUT', body: JSON.stringify({ role }) },
    `${person} is now: ${roleLabel(role).toLowerCase()}. It applies to their next action.`, `[data-share-role="${CSS.escape(person)}"]`, 'The role was not changed: the connection failed. Try again.', true);
  const remove = (person) => change(`/people/${encodeURIComponent(person)}`, { method: 'DELETE' },
    `${person} can no longer open this plan.`, '[data-share-heading]', 'Access was not removed: the connection failed. Try again.');
  function setLink(event) {
    const role = event.target.value;
    change('/link', { method: 'PUT', body: JSON.stringify({ role }) },
      role === 'none' ? 'General access is Restricted: only the people listed can open the plan.'
        : `Anyone signed in to this Conway who has the link can now ${role === 'comment' ? 'view the plan and comment on it' : 'view the plan'}.`,
      '[data-share-link]', 'General access was not changed: the connection failed. Try again.', true);
  }
  async function copy() {
    const field = ov.querySelector('[data-share-link-url]');
    try { await navigator.clipboard.writeText(field.value); say('Link copied. It opens the plan for people who have access, after they sign in.'); }
    catch { field.focus(); field.select(); say('Copying is not allowed here. The link is selected: copy it with your keyboard.'); }
  }
  ov.innerHTML = `<div class="modal-box"><div class="modal-head"><h2>Share “${esc(plan.name)}”</h2><button type="button" class="btn btn-secondary" data-share-close aria-label="Close sharing">✕</button></div><p id="share-status" role="status" class="hint">Loading who can open this plan…</p><p id="share-error" role="alert" class="text-danger" hidden></p></div>`;
  ov.querySelector('[data-share-close]').addEventListener('click', close);
  openModal(ov);
  load('', '#share-person');
}
