// Named plan versions (specs/041-named-plan-versions.md:68): keep the plan as
// saved under a name, to compare it later. Rendering and validation are pure
// and exported for tests; openSaveVersion owns the dialog and its request.
import { openModal, closeModal } from './modal.js';

const esc = (value) => String(value ?? '').replace(/[&<>"']/g, (c) => ({ '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;' }[c]));

export const VERSION_NAME_MAX = 80;
export const VERSION_LIMIT = 50;

// cleanVersionName is the name as the server will store it.
export const cleanVersionName = (raw) => String(raw ?? '').trim().split(/\s+/).filter(Boolean).join(' ');

// versionNameProblem says what a name needs, or '' when it is fine. The
// server decides; this only spares a round trip for the two obvious cases.
export function versionNameProblem(raw) {
  const name = cleanVersionName(raw);
  if (/\p{Cc}/u.test(name)) return 'A version name cannot contain control characters. Remove them and save again.';
  if (!name) return 'Give the version a name, so you can find it later.';
  if ([...name].length > VERSION_NAME_MAX) return `A version name can be at most ${VERSION_NAME_MAX} characters. Shorten it and save again.`;
  return '';
}

const when = (at) => (Number.isFinite(at) && at > 0 ? new Date(at * 1000).toISOString().slice(0, 16).replace('T', ' ') + ' UTC' : 'time unknown');

export function saveVersionDialogHTML({ planName, trialChanges }) {
  return `<div class="modal-box">
    <div class="modal-head"><h2>Save a version</h2><button type="button" class="btn btn-secondary" data-version-close aria-label="Close without saving a version">✕</button></div>
    <form data-version-form novalidate>
      <p>Keeps <strong>${esc(planName)}</strong> as it is saved now, under a name, so you can compare it later in History. The plan does not change, and a version is not an agreement.</p>
      ${trialChanges ? `<p class="alert alert-warning" data-version-trial>The what-if changes on screen are not saved to the plan, so they are not part of this version. To keep them, save them to the plan first, then save a version.</p>` : ''}
      <label class="form-label" for="version-name">Name</label>
      <input class="form-control" id="version-name" type="text" autocomplete="off" aria-describedby="version-name-hint version-error">
      <div class="form-text" id="version-name-hint">Up to ${VERSION_NAME_MAX} characters, for example "Before moving Atlas".</div>
      <p id="version-error" role="alert" class="text-danger mt-2 mb-0" hidden></p>
      <div class="d-flex flex-wrap gap-2 mt-3">
        <button class="btn btn-primary" type="submit" data-version-save>Save version</button>
        <button class="btn btn-secondary" type="button" data-version-cancel>Cancel</button>
      </div>
    </form></div>`;
}

// versionsListHTML lists the plan's versions, newest first, with a delete
// control for a person who may edit the plan (AC 3.6, AC 3.7).
export function versionsListHTML(points, { canEdit = true } = {}) {
  const versions = (points || []).filter((p) => p.kind === 'version');
  const head = `<h3 class="h6 mt-4" tabindex="-1" data-version-heading>Saved versions (${versions.length} of ${VERSION_LIMIT})</h3>`;
  if (!versions.length) {
    return `${head}<p class="hint" data-version-none>No version saved yet.${canEdit ? ' Save one before you try an alternative, so you can compare the two.' : ''}</p>`;
  }
  return `${head}<ul class="list-group" data-version-list>${versions.map((v) => `<li class="list-group-item d-flex flex-wrap justify-content-between align-items-center gap-2" data-version-row="${esc(v.ref)}">
      <span><strong class="text-break">${esc(v.name)}</strong><span class="d-block small text-body-secondary">Saved ${esc(when(v.at))}${v.savedBy ? ` by ${esc(v.savedBy)}` : ''}</span></span>
      ${canEdit ? `<span class="d-flex flex-wrap align-items-center gap-2" data-version-actions><button type="button" class="btn btn-sm btn-outline-danger" data-version-delete="${esc(v.ref)}" data-version-name="${esc(v.name)}" aria-label="Delete version ${esc(v.name)}">Delete</button></span>` : ''}
    </li>`).join('')}</ul>`;
}

// versionDeleteConfirmHTML replaces a row's Delete button: the second press
// deletes, so one stray click never removes something kept on purpose.
export function versionDeleteConfirmHTML(ref, name) {
  return `<span class="small">Delete this version? The plan and its other history stay as they are.</span>
    <button type="button" class="btn btn-sm btn-danger" data-version-confirm="${esc(ref)}" data-version-name="${esc(name)}">Delete version</button>
    <button type="button" class="btn btn-sm btn-secondary" data-version-keep="${esc(ref)}" data-version-name="${esc(name)}">Keep it</button>`;
}

let overlay = null, opened = 0;

// savedVersionPoint reads the point from a successful reply. The version is
// stored once the server answers 2xx, so a reply that cannot be read is still
// a save: the name that was sent stands in for it.
export async function savedVersionPoint(reply, name) {
  try {
    const body = await reply.json();
    if (body?.point?.name) return body.point;
  } catch { /* the reply was cut off; the version is stored all the same */ }
  return { kind: 'version', name };
}

// openSaveVersion shows the dialog. onSaved(point) runs after the server has
// stored the version; a refusal or a failure stays in the dialog, with the
// name kept, and says what to do next (AC 3.8). A reply that arrives after
// the dialog was dismissed, or reopened, never touches the dialog on screen:
// a save is still reported through onSaved, a failure through onFailed.
export function openSaveVersion({ plan, request, trialChanges = false, onSaved, onFailed }) {
  if (!overlay) {
    overlay = document.createElement('div');
    overlay.id = 'version-overlay';
    document.body.appendChild(overlay);
  }
  const ov = overlay, mine = ++opened;
  let dismissed = false;
  // Every way of closing ends here or in close(): the buttons, Escape and a
  // click outside.
  ov.addEventListener('hidden.bs.modal', () => { if (mine === opened) dismissed = true; }, { once: true });
  const onScreen = () => mine === opened && !dismissed && !ov.hidden;
  ov.innerHTML = saveVersionDialogHTML({ planName: plan.name, trialChanges });
  const form = ov.querySelector('[data-version-form]'), input = ov.querySelector('#version-name');
  const error = ov.querySelector('#version-error'), button = ov.querySelector('[data-version-save]');
  const fail = (text) => {
    if (!onScreen()) { onFailed?.(text); return; }
    error.textContent = text; error.hidden = false; input.setAttribute('aria-invalid', 'true'); input.focus();
  };
  const close = () => { dismissed = true; closeModal(ov); };
  ov.querySelector('[data-version-close]').addEventListener('click', close);
  ov.querySelector('[data-version-cancel]').addEventListener('click', close);
  input.addEventListener('input', () => { error.hidden = true; input.removeAttribute('aria-invalid'); });
  form.addEventListener('submit', async (event) => {
    event.preventDefault();
    if (button.disabled) return;
    const problem = versionNameProblem(input.value);
    if (problem) { fail(problem); return; }
    button.disabled = true;
    button.textContent = 'Saving…';
    let retry = false;
    let saved = null;
    const sent = cleanVersionName(input.value);
    try {
      const r = await request(`/api/plan/${encodeURIComponent(plan.id)}/versions`, {
        method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ name: sent }),
      });
      if (r?.ok) {
        saved = await savedVersionPoint(r, sent);
        if (onScreen()) close();
      } else {
        const why = (await r?.text())?.trim().slice(0, 300);
        // A refusal names its own next step; anything else is worth another try.
        retry = !r || r.status >= 500;
        fail(why || 'The version was not saved: the connection failed. Try again.');
      }
    } catch {
      retry = true;
      fail('The version was not saved: the connection failed. Try again.');
    } finally {
      if (mine === opened && ov.contains(button)) { button.disabled = false; button.textContent = retry ? 'Try again' : 'Save version'; }
    }
    // Outside the try: the version is stored, so a fault in the caller's
    // follow-up must not be reported as a failed save.
    if (saved) onSaved?.(saved);
  });
  openModal(ov);
  input.focus();
}
