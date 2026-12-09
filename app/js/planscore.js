// The plan score on the page (specs/039-plan-score.md). The engine computes
// the number, the word and every reason; these builders show them unchanged.
// They are pure, so they are tested without a browser.

const esc = (value) => String(value ?? '').replace(/[&<>"']/g, (c) =>
  ({ '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;' }[c]));

const count = (n) => Number(n || 0).toLocaleString('en-US');
const plural = (n, one, many) => `${count(n)} ${n === 1 ? one : many}`;
const signed = (n) => (n > 0 ? `+${n}` : String(n));

// The word carries the meaning; the colour only repeats it (FR-023).
const WORD_STYLE = {
  'On track': 'text-bg-success',
  'Needs attention': 'text-bg-info',
  'At risk': 'text-bg-warning',
  Critical: 'text-bg-danger',
};

const COUNTED = {
  'on-time': 'On time',
  late: 'Late',
  'not-scheduled': 'Not scheduled',
  excluded: 'Left out',
};

// tip is the contextual-help pattern from docs/COMPONENTS.md: a focusable
// control whose explanation is a Bootstrap tooltip, with the native title as
// the fallback.
function tip(label, text, attrs = '') {
  return `<button type="button" class="btn btn-sm btn-outline-secondary" ${attrs} data-bs-toggle="tooltip" data-bs-title="${esc(text)}" title="${esc(text)}">${esc(label)}</button>`;
}

function scopeText(scope) {
  const left = scope?.excluded ? `, ${count(scope.excluded)} left out` : '';
  return `${plural(scope?.counted || 0, 'initiative', 'initiatives')}, ${count(scope?.weeks)} weeks of work${left}`;
}

// scoreBadgeHTML is the number, its word and the scope it describes. The
// scope is never dropped: removing work raises the score (Decision 5).
export function scoreBadgeHTML(score) {
  if (!score) return '';
  if (score.value === null || score.value === undefined) {
    return `<p class="mb-0" data-score-absent>${esc(score.absentReason || 'This plan has no score yet.')}</p>`;
  }
  return `<p class="mb-1 d-flex flex-wrap align-items-center gap-2" data-score-badge>
    <strong>Plan score</strong>
    <span class="badge fs-6 ${WORD_STYLE[score.word] || 'text-bg-secondary'}"><span data-score-value>${esc(score.value)}</span> of 100 · <span data-score-word>${esc(score.word)}</span></span>
    <span class="hint" data-score-scope>${esc(scopeText(score.scope))}</span>
  </p>`;
}

// scoreBreakdownHTML is the four components, each explaining itself, and the
// one that costs the most.
export function scoreBreakdownHTML(score) {
  if (!score || score.value === null || score.value === undefined) return '';
  const parts = (score.components || []).map((c) =>
    tip(`${c.label} ${c.points} of ${c.weight}`, c.reason, `data-score-component="${esc(c.key)}"`)).join(' ');
  const drag = score.biggestDrag?.reason
    ? `<p class="hint mb-1" data-score-drag>${esc(score.biggestDrag.reason)}</p>` : '';
  return `<div class="d-flex flex-wrap gap-1 mb-1" role="group" aria-label="What the plan score is made of">${parts}</div>${drag}`;
}

// scoreInitiativesHTML lists how each initiative was counted, with the reason
// the engine gave.
export function scoreInitiativesHTML(score) {
  const rows = score?.initiatives || [];
  if (!rows.length) return '';
  return `<details data-score-initiatives><summary>How each initiative was counted</summary>
    <div class="table-responsive"><table class="table table-sm align-middle mb-0">
      <thead><tr><th scope="col">Initiative</th><th scope="col">Counted</th><th scope="col">Credit</th><th scope="col">Why</th></tr></thead>
      <tbody>${rows.map((r) => `<tr>
        <th scope="row">${esc(r.name)}</th>
        <td>${esc(COUNTED[r.counted] || r.counted)}</td>
        <td>${r.counted === 'excluded' ? '—' : `${Math.round((r.credit || 0) * 100)}%`}</td>
        <td>${esc(r.reason)}</td></tr>`).join('')}</tbody>
    </table></div></details>`;
}

// scoreTeamReason is why a team counted as it did, for the network inspector.
export function scoreTeamReason(score, team) {
  return (score?.teams || []).find((t) => t.team === team)?.reason || '';
}

// scoreMovementHTML is how a change moved the score: the engine's sentence,
// then each component that shifted.
export function scoreMovementHTML(movement) {
  if (!movement?.summary) return '';
  const shifts = (movement.components || []).filter((c) => c.points)
    .map((c) => `<span class="badge text-bg-light border">${esc(c.label)} ${esc(signed(c.points))}</span>`).join(' ');
  return `<span data-score-movement>${esc(movement.summary)}</span>${shifts ? ` <span class="ms-1">${shifts}</span>` : ''}`;
}

// scoreTrendHTML is a history point's score in one short phrase.
export function scoreTrendHTML(score) {
  if (!score || score.value === null || score.value === undefined) return '';
  return `${esc(score.value)} · ${esc(score.word)}`;
}

// scoreChanged says whether two scores differ in anything a manager would
// see: the number, a component's points or the scope.
export function scoreChanged(before, after) {
  if (!before || !after) return false;
  if (before.value !== after.value) return true;
  if (before.scope?.counted !== after.scope?.counted || before.scope?.weeks !== after.scope?.weeks) return true;
  const points = (s) => (s.components || []).map((c) => c.points).join('|');
  return points(before) !== points(after);
}
