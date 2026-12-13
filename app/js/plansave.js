// Saving a plan that someone else may be editing (specs/042-plan-sharing.md:538).
// A save names the state of the plan it was made against. The server refuses
// it when the plan has changed since, and says who changed it and when.

export const REVISION_HEADER = 'X-Plan-Revision';
const CHANGED_AT_HEADER = 'X-Plan-Changed-At';

// changesInputs says whether a request changes the plan's own inputs: its name
// and period, teams, initiatives, sites or scheduling policy. The server holds
// the same list (plansave.go). A comment, a version, an agreement or a change
// to sharing overwrites nobody's work and names no state.
function changesInputs(method, sub) {
  if (sub === '') return method === 'PATCH';
  if (sub === 'teams' || sub === 'initiatives') return method === 'POST' || method === 'PATCH';
  if (sub === 'scheduling' || sub === 'sites') return method === 'PATCH';
  // Applying a linked sheet's capture replaces teams or initiatives.
  return (sub === 'roster' || sub === 'schedule/remedies/apply' || /^sources\/[^/]+\/apply$/.test(sub)) && method === 'POST';
}

// savesInputs says whether a request is a save of the open plan's inputs.
export function savesInputs(plan, path, opts = {}) {
  if (!plan?.id) return false;
  const base = '/api/plan/' + plan.id;
  if (path !== base && !path.startsWith(base + '/')) return false;
  return changesInputs(opts.method || 'GET', path.slice(base.length + 1));
}

// writeQueue sends the saves of one page one after another. Each save names
// the state the one before it left, so a person's own back-to-back edits are
// never refused as if someone else had made them. A save that fails does not
// hold up the next, and neither does one that never answers: after holdMs the
// next save is sent anyway. If the stalled one lands later, that next save is
// refused as the person's own change in another window, and nothing is lost.
export const SAVE_HOLD_MS = 30000;
export function writeQueue(holdMs = SAVE_HOLD_MS) {
  let last = Promise.resolve();
  return (task) => {
    let release;
    const held = new Promise((done) => { release = done; });
    // The time a save is given starts when it is sent, not when it is queued,
    // so saves waiting behind a stalled one still go one at a time.
    const send = () => {
      const timer = setTimeout(release, holdMs);
      const done = () => { clearTimeout(timer); release(); };
      const sent = Promise.resolve().then(task);
      sent.then(done, done);
      return sent;
    };
    const run = last.then(send);
    last = held;
    return run;
  };
}

// adoptRevision moves each of the given views of plan id on to the revision
// an answer carried. It only moves a view forward: an answer that arrives
// after the plan was read again never takes it back to an older state.
export function adoptRevision(plans, id, revision) {
  if (!Number.isInteger(revision)) return;
  for (const plan of new Set(plans)) {
    if (plan && plan.id === id && !(plan.revision >= revision)) plan.revision = revision;
  }
}

// saveOptions adds the open plan's revision to a request that changes it. Any
// other request is returned as it came.
export function saveOptions(plan, path, opts = {}) {
  if (!Number.isFinite(plan?.revision) || !savesInputs(plan, path, opts)) return opts;
  return { ...opts, headers: { ...(opts.headers || {}), [REVISION_HEADER]: String(plan.revision) } };
}

// revisionFrom reads the plan's revision from an answer, or null when the
// answer carries none.
export function revisionFrom(response) {
  const n = Number(response?.headers?.get?.(REVISION_HEADER));
  return Number.isInteger(n) && n > 0 ? n : null;
}

// planChanged says whether a save was refused because the plan changed after
// the state it was made against. Other conflicts answer 409 too.
export const planChanged = (response) => response?.status === 409 && !!response.headers?.get?.(CHANGED_AT_HEADER);

// reloadButtonHTML is the button beside the save notice. It is shown only
// after such a refusal: reloading is how the reader sees the other change.
export const reloadButtonHTML = (show) => `<button type="button" class="btn btn-sm btn-warning" id="plan-reload" title="Read the plan again to see what changed. Unsaved schedule settings are kept; other unsaved entries are replaced by the saved plan."${show ? '' : ' hidden'}>Reload plan</button>`;
