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
  return (sub === 'roster' || sub === 'schedule/remedies/apply') && method === 'POST';
}

// saveOptions adds the open plan's revision to a request that changes it. Any
// other request is returned as it came.
export function saveOptions(plan, path, opts = {}) {
  if (!plan?.id || !Number.isFinite(plan.revision)) return opts;
  const base = '/api/plan/' + plan.id;
  if (path !== base && !path.startsWith(base + '/')) return opts;
  if (!changesInputs(opts.method || 'GET', path.slice(base.length + 1))) return opts;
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
export const reloadButtonHTML = (show) => `<button type="button" class="btn btn-sm btn-warning" id="plan-reload" title="Read the plan again to see what changed. Anything open in a dialog stays as you entered it."${show ? '' : ' hidden'}>Reload plan</button>`;
