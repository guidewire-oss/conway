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

// splitText is the score's make-up in one line, for the circle's tooltip.
function splitText(score) {
  return (score.components || []).map((c) => `${c.label} ${c.points} of ${c.weight}`).join(' · ');
}

// scoreBadgeHTML is the number in a coloured circle with its word beneath,
// and beside them the scope the score describes. The scope is never dropped:
// removing work raises the score (Decision 5). The word carries the meaning
// and the colour only repeats it (FR-023). With opts.split, the id of a panel
// holding the breakdown, the circle is a button: hovering or focusing it
// shows the split, and activating it opens the panel.
export function scoreBadgeHTML(score, opts = {}) {
  if (!score) return '';
  if (score.value === null || score.value === undefined) {
    return `<p class="mb-0" data-score-absent>${esc(score.absentReason || 'This plan has no score yet.')}</p>`;
  }
  const look = `plan-score-circle rounded-circle border-0 d-inline-flex align-items-center justify-content-center fw-bold ${WORD_STYLE[score.word] || 'text-bg-secondary'}`;
  const number = `<span data-score-value>${esc(score.value)}</span>`;
  const split = splitText(score);
  const circle = opts.split
    ? `<button type="button" class="${look}" data-score-circle aria-controls="${esc(opts.split)}" aria-expanded="false" data-bs-toggle="tooltip" data-bs-title="${esc(split)}" title="${esc(split)}" aria-label="Plan score ${esc(score.value)} of 100, ${esc(score.word)}. Show what it is made of">${number}</button>`
    : `<div class="${look}">${number}</div>`;
  // align 'end' puts the circle at the right edge with its text to the left.
  // The text then comes first in the document too, so the reading order a
  // screen reader follows is the order on screen.
  const end = opts.align === 'end';
  const mark = `<div class="text-center flex-shrink-0">${circle}
      <div class="small fw-semibold mt-1" data-score-word>${esc(score.word)}</div></div>`;
  const text = `<div${end ? ' class="text-end"' : ''}><div><strong>Plan score</strong> <span class="hint">out of 100</span></div>
      <div class="hint" data-score-scope>${esc(scopeText(score.scope))}</div></div>`;
  return `<div class="d-flex${end ? ' justify-content-end' : ''} align-items-center gap-3 mb-2" data-score-badge>
    ${end ? text + mark : mark + text}
  </div>`;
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

// scoreTeamsHTML lists how each team was counted, including teams with no
// work in the plan, which are unused capacity and do not change the score
// (FR-025). It is reachable by keyboard, which the network's nodes are not.
export function scoreTeamsHTML(score) {
  const rows = score?.teams || [];
  if (!rows.length) return '';
  return `<details data-score-teams><summary>How each team was counted</summary>
    <div class="table-responsive"><table class="table table-sm align-middle mb-0">
      <thead><tr><th scope="col">Team</th><th scope="col">Weeks asked</th><th scope="col">Weeks available</th><th scope="col">Why</th></tr></thead>
      <tbody>${rows.map((t) => `<tr>
        <th scope="row">${esc(t.team)}</th>
        <td>${esc(count(t.demandWeeks))}</td>
        <td>${esc(count(t.capacityWeeks))}</td>
        <td>${esc(t.reason)}</td></tr>`).join('')}</tbody>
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

// scoreTrendHTML is a history point's score in one short phrase, with the
// scope it describes when the point carries one (Decision 5).
export function scoreTrendHTML(score) {
  if (!score || score.value === null || score.value === undefined) return '';
  const scope = score.scope ? ` <span class="hint">(${esc(scopeText(score.scope))})</span>` : '';
  return `${esc(score.value)} · ${esc(score.word)}${scope}`;
}

// scoreChanged says whether two scores differ in anything a manager would
// see: the number, a component's points or the scope, what is left out included.
export function scoreChanged(before, after) {
  if (!before || !after) return false;
  if (before.value !== after.value) return true;
  if (before.scope?.counted !== after.scope?.counted || before.scope?.weeks !== after.scope?.weeks
    || before.scope?.excluded !== after.scope?.excluded) return true;
  const points = (s) => (s.components || []).map((c) => c.points).join('|');
  return points(before) !== points(after);
}
