import { scoreMovementHTML, scoreTrendHTML } from './planscore.js';
import { openSaveVersion, versionsListHTML, versionDeleteConfirmHTML } from './planversions.js';
// Plan history (specs/035-living-plan-history.md:133): choose two points in a
// plan's history and read what changed. Rendering is pure and exported for
// tests; mountPlanHistory owns fetching. Comparing writes nothing; the only
// writes are saving and deleting a named version
// (specs/041-named-plan-versions.md:68), each asked for by name.

const esc = (value) => String(value ?? '').replace(/[&<>"']/g, (c) => ({ '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;' }[c]));

// When a point's state was current, in UTC so every reader sees the same day
// boundary the checkpoints use.
export function pointTime(at) {
  if (!Number.isFinite(at) || at <= 0) return 'time unknown';
  return new Date(at * 1000).toISOString().slice(0, 16).replace('T', ' ') + ' UTC';
}

export function pointLabel(point) {
  // Who last changed the working plan is said when a person did (specs/042-plan-sharing.md:303).
  if (point.kind === 'working') return `Working plan (now) · last saved ${pointTime(point.at)}${point.changedBy ? ` by ${point.changedBy}` : ''}`;
  if (point.kind === 'agreement') return `Agreement: ${point.name || 'unnamed'}${point.active ? ' (active)' : ''} · ${pointTime(point.at)}`;
  if (point.kind === 'version') return `Version: ${point.name || 'unnamed'} · ${pointTime(point.at)}`;
  return `Checkpoint · ${pointTime(point.at)}`;
}

// The default comparison is the latest earlier point against the working plan:
// "what changed since last time" is the question most visits bring.
export function defaultSelection(points) {
  const earlier = points.filter((p) => p.kind !== 'working');
  return earlier.length ? { from: earlier[0].ref, to: 'working' } : null;
}

const KIND_LABELS = {
  priority: 'Stated priority', 'priority-lock': 'Priority locked', 'target-date': 'Target date',
  'date-lock': 'Date locked', tier: 'Tier', 'cost-of-delay': 'Cost of delay per week',
  'earliest-start': 'Earliest start', 'after-initiatives': 'Must follow', readiness: 'Readiness',
  'in-flight': 'In flight', progress: 'Progress', 'team-progress': 'Team progress', 'team-added': 'Team added', 'team-removed': 'Team removed',
  estimate: 'Estimate', dependency: 'Waits on', placement: 'Timeline pins', ownership: 'Owners',
  'epic-bindings': 'Epic bindings', description: 'Description', developers: 'Developers', pairing: 'Pairing',
  'track-override': 'Tracks', 'capacity-loss': 'Capacity loss', site: 'Site', timezone: 'Timezone',
  'period-length': 'Period length', other: 'Other change',
  // Scheduling settings arrive under their stored names.
  periodStart: 'Period start', maxConcurrentInitiatives: 'Org WIP limit', maxInitiativesPerPod: 'Per-team limit',
  kitGate: 'Full-kit gate', targetUtilization: 'Drum target utilization', bufferPct: 'Buffer',
  feedingBufferPct: 'Feeding buffer', maxStartsPerQuarter: 'Starts per quarter', leadCapacity: 'Lead limits',
  leadCapacityMode: 'Lead limit mode', calendars: 'Calendar windows', wipModel: 'WIP model',
  estimateModel: 'Estimate model', acceptedOrdering: 'Ordering in force', splitTaxWeeks: 'Splitting tax',
  splitMinWeeks: 'Split chunk size', lookaheadK: 'Tardiness lookahead',
};

// An unnamed kind is shown as stored, so a new setting is visible before it has wording.
export const changeLabel = (kind) => (Object.hasOwn(KIND_LABELS, kind) ? KIND_LABELS[kind] : kind);

export function changeText(change) {
  const subject = change.team ? `${changeLabel(change.kind)} (${change.team})` : changeLabel(change.kind);
  return `${subject}: ${change.from} → ${change.to}`;
}

export function positionText(position) {
  if (!position?.scheduled) return 'Not scheduled';
  const at = (date, week) => (date ? `${date} (week ${week})` : `week ${week}`);
  return `Starts ${at(position.startDate, position.startWeek)} · commits ${at(position.commitDate, position.commitWeek)}`;
}

const weeksOf = (days) => {
  const weeks = Math.abs(days) / 7;
  const text = Number.isInteger(weeks) ? String(weeks) : weeks.toFixed(1);
  return `${text} week${weeks === 1 ? '' : 's'}`;
};

// Movement wording and badge. Unscheduled work never gets a figure (AC 3.1).
export function movementView(change) {
  switch (change.movement) {
    case 'later': return { text: `${weeksOf(change.commitShiftDays)} later`, tone: 'danger' };
    case 'earlier': return { text: `${weeksOf(change.commitShiftDays)} earlier`, tone: 'success' };
    case 'unchanged': return { text: 'No movement', tone: 'secondary' };
    case 'newly-unscheduled': return { text: 'No longer scheduled', tone: 'danger' };
    case 'newly-scheduled': return { text: 'Now scheduled', tone: 'success' };
    case 'unscheduled': return { text: 'Not scheduled at either point', tone: 'secondary' };
    default: return { text: 'Not comparable', tone: 'warning' };
  }
}

const badge = (view) => `<span class="badge text-bg-${view.tone}">${esc(view.text)}</span>`;
const trim = (n) => String(Math.round(n * 10) / 10);

const tile = (label, value, detail) => `<div class="col-12 col-sm-6 col-lg"><div class="card h-100"><div class="card-body p-3">
  <div class="small text-body-secondary">${esc(label)}</div><div class="fs-5 fw-semibold">${esc(value)}</div>
  <div class="small text-body-secondary">${esc(detail)}</div></div></div></div>`;

export function summaryHTML(s) {
  return `<div class="row g-2 mb-3" data-history-summary>
    ${tile('Initiatives', `${s.initiativesFrom} → ${s.initiativesTo}`, `${s.added} added · ${s.removed} removed`)}
    ${tile('Estimated work', `${trim(s.estimateWeeksFrom)} → ${trim(s.estimateWeeksTo)} weeks`, `${s.rescoped} rescoped`)}
    ${tile('Priority and dates', `${s.reprioritised} reprioritised`, `${s.retargeted} target date${s.retargeted === 1 ? '' : 's'} changed`)}
    ${tile('Commitments', `${s.movedLater} later · ${s.movedEarlier} earlier`, `${s.newlyUnscheduled} no longer scheduled · ${s.newlyScheduled} now scheduled`)}
    ${tile('Teams and settings', `${s.teamsChanged} team${s.teamsChanged === 1 ? '' : 's'}`, `${s.settingsChanged} setting${s.settingsChanged === 1 ? '' : 's'} changed`)}
  </div>`;
}

const edgeList = (title, rows) => rows.length ? `<h4 class="h6 mt-4">${esc(title)} (${rows.length})</h4>
  <ul class="list-group mb-3">${rows.map((r) => `<li class="list-group-item d-flex flex-wrap justify-content-between gap-2">
    <span>${esc(r.name)}</span><span class="small text-body-secondary">${trim(r.estimateWeeks)} estimated weeks · ${esc(positionText(r.position))}</span></li>`).join('')}</ul>` : '';

function initiativesHTML(rows) {
  if (!rows.length) return '';
  return `<h4 class="h6 mt-4">Changed or moved initiatives (${rows.length})</h4>
  <div class="table-responsive" role="region" aria-label="Changed or moved initiatives" tabindex="0"><table class="table table-sm align-middle">
    <thead><tr><th scope="col">Initiative</th><th scope="col">What changed</th><th scope="col">Start and commitment before</th><th scope="col">Start and commitment after</th><th scope="col">Movement</th></tr></thead>
    <tbody>${rows.map((r) => `<tr>
      <td>${esc(r.name)}</td>
      <td>${r.changes.length ? `<ul class="mb-0 ps-3">${r.changes.map((c) => `<li>${esc(changeText(c))}</li>`).join('')}</ul>` : '<span class="text-body-secondary">No input change; moved by other work</span>'}</td>
      <td>${esc(positionText(r.from))}</td><td>${esc(positionText(r.to))}</td><td>${badge(movementView(r))}</td></tr>`).join('')}</tbody></table></div>`;
}

const TEAM_STATUS = { added: { text: 'Added', tone: 'success' }, removed: { text: 'Removed', tone: 'danger' }, changed: { text: 'Changed', tone: 'secondary' } };

function teamsHTML(rows) {
  if (!rows.length) return '';
  return `<h4 class="h6 mt-4">Teams (${rows.length})</h4>
  <ul class="list-group mb-3">${rows.map((t) => `<li class="list-group-item">
    <div class="d-flex flex-wrap justify-content-between gap-2"><span>${esc(t.name)} ${badge(TEAM_STATUS[t.status] || TEAM_STATUS.changed)}</span>
    <span class="small text-body-secondary">${t.status === 'added' ? `${t.tracksTo} tracks` : t.status === 'removed' ? `had ${t.tracksFrom} tracks` : `${t.tracksFrom} → ${t.tracksTo} tracks`}</span></div>
    ${(t.changes || []).length ? `<ul class="mb-0 ps-3 small">${t.changes.map((c) => `<li>${esc(changeText(c))}</li>`).join('')}</ul>` : ''}</li>`).join('')}</ul>`;
}

const settingsHTML = (rows) => rows.length ? `<h4 class="h6 mt-4">Plan settings (${rows.length})</h4>
  <ul class="list-group mb-3">${rows.map((c) => `<li class="list-group-item">${esc(changeText(c))}</li>`).join('')}</ul>` : '';

// The whole comparison. Every value from the server is escaped: initiative and
// team names are user input.
export function comparisonHTML(result) {
  const c = result.changes;
  const nothing = !c.added.length && !c.removed.length && !c.initiatives.length && !c.teams.length && !c.settings.length;
  return `<p class="mb-2"><strong>From</strong> ${esc(pointLabel(result.from))} <strong>to</strong> ${esc(pointLabel(result.to))}</p>
    <div class="alert alert-info" role="note">Dates are recomputed from each point's stored inputs by the current scheduler, so they can differ from what was shown at the time.
      ${c.movementNote ? ` ${esc(c.movementNote)}` : ''}${c.summary.notComparable ? ` ${c.summary.notComparable} commitment${c.summary.notComparable === 1 ? ' is' : 's are'} not comparable.` : ''}</div>
    ${c.scoreMovement?.summary ? `<p class="mb-3" data-history-score>${scoreMovementHTML(c.scoreMovement)}</p>` : ''}
    ${summaryHTML(c.summary)}
    ${nothing ? '<p data-history-none>No differences between these two points.</p>' : ''}
    ${edgeList('Initiatives added', c.added)}
    ${edgeList('Initiatives removed', c.removed)}
    ${initiativesHTML(c.initiatives)}
    ${teamsHTML(c.teams)}
    ${settingsHTML(c.settings)}
    <p class="small text-body-secondary">${c.summary.unchanged} initiative${c.summary.unchanged === 1 ? '' : 's'} had no input change and no commitment movement. Initiatives and teams are matched by name, so a rename reads as one removed and one added.</p>`;
}

const options = (points, selected) => points.map((p) => `<option value="${esc(p.ref)}"${p.ref === selected ? ' selected' : ''}>${esc(pointLabel(p))}</option>`).join('');

export function historyFormHTML(points, selection) {
  if (!selection) {
    return `<p data-history-empty>No earlier point yet. Conway keeps the previous state of this plan the first time its inputs change on a later day, and lists saved agreements and versions here. Save a version now to compare with it after your next change.</p>`;
  }
  return `<form data-history-form class="row g-3 align-items-end">
    <div class="col-12 col-md-5"><label class="form-label" for="history-from">From</label><select class="form-select" id="history-from">${options(points, selection.from)}</select></div>
    <div class="col-12 col-md-5"><label class="form-label" for="history-to">To</label><select class="form-select" id="history-to">${options(points, selection.to)}</select></div>
    <div class="col-12 col-md-2"><button class="btn btn-primary w-100" type="submit" data-history-run>Compare</button></div>
  </form>`;
}

// historyScoresHTML lists the score of each recent point, newest first, so
// the trend is visible without comparing pairs (specs/039-plan-score.md
// AC 2.3). Every score is computed by the current rule, so they compare.
export function historyScoresHTML(points, scores) {
  const rows = (points || []).filter((p) => scoreTrendHTML(scores?.[p.ref]));
  if (!rows.length) return '';
  return `<h3 class="h6 mt-3">Plan score over time</h3>
    <ul class="list-unstyled mb-0" data-history-scores>${rows.map((p) =>
      `<li><strong>${scoreTrendHTML(scores[p.ref])}</strong> — ${esc(pointLabel(p))}</li>`).join('')}</ul>
    <p class="hint">Each point is scored from what it recorded, by today's rule. The trend covers the working plan and the 30 most recent points.</p>`;
}

// mountPlanHistory renders into host and returns a dispose function. live()
// guards every response: a reply for a plan the manager has left is dropped.
// canEdit hides the save and delete controls from a person who may only read
// (AC 3.7); trialChanges says whether unsaved what-if changes are on screen.
export function mountPlanHistory(host, { plan, request, live, canEdit = true, trialChanges = () => false }) {
  let disposed = false, ticket = 0, loads = 0;
  const section = document.createElement('section');
  section.className = 'card card-body';
  host.replaceChildren(section);
  const current = () => !disposed && section.isConnected && live();
  section.innerHTML = `<div class="d-flex flex-wrap justify-content-between gap-2 mb-3">
      <div><h2 class="h4">Plan history</h2><p class="mb-0">${esc(plan.name)} · what changed between two points</p></div>
      <div class="d-flex flex-wrap gap-2 align-self-start">${canEdit ? '<button class="btn btn-primary" type="button" data-version-open>Save a version</button>' : ''}
        <a class="btn btn-outline-secondary" href="docs.html#plan-history" target="_blank" rel="noopener">History guide</a></div></div>
    <p>Conway keeps this plan's previous state the first time its inputs change each day, alongside your saved agreements and the versions you save by name. Comparing changes nothing.</p>
    <p data-version-status role="status" aria-live="polite" class="mb-2"></p>
    <div data-history-controls><p role="status">Loading history…</p></div>
    <div data-history-versions></div>
    <div data-history-trend></div>
    <p data-history-status role="status" aria-live="polite" class="mt-3 mb-2"></p>
    <div data-history-result></div>`;
  const $ = (sel) => section.querySelector(sel);
  const controls = $('[data-history-controls]'), status = $('[data-history-status]'), result = $('[data-history-result]');
  const say = (text, error = false) => { status.textContent = text; status.setAttribute('role', error ? 'alert' : 'status'); };
  async function json(url) {
    const r = await request(url);
    if (!r?.ok) throw Error((await r?.text())?.trim().slice(0, 300) || 'Connection failed.');
    return r.json();
  }
  const base = `/api/plan/${encodeURIComponent(plan.id)}/history`;
  const versionStatus = $('[data-version-status]'), versionHost = $('[data-history-versions]');
  const sayVersion = (text, error = false) => { versionStatus.textContent = text; versionStatus.setAttribute('role', error ? 'alert' : 'status'); };
  $('[data-version-open]')?.addEventListener('click', () => openSaveVersion({
    plan, request, trialChanges: !!trialChanges(),
    onSaved: (point) => { if (current()) { sayVersion(`Version "${point.name}" saved. The plan is unchanged.`); load(); } },
    onFailed: (why) => { if (current()) sayVersion(why, true); },
  }));
  // One listener on the host, which outlives the list it holds.
  versionHost.addEventListener('click', async (event) => {
    const ask = event.target.closest('[data-version-delete]'), keep = event.target.closest('[data-version-keep]'), go = event.target.closest('[data-version-confirm]');
    const pressed = ask || keep || go;
    if (!pressed || !versionHost.contains(pressed)) return;
    const actions = pressed.closest('[data-version-actions]'), name = pressed.dataset.versionName || '';
    if (ask) {
      actions.innerHTML = versionDeleteConfirmHTML(ask.dataset.versionDelete, name);
      actions.querySelector('[data-version-keep]').focus();
      return;
    }
    const ref = keep ? keep.dataset.versionKeep : go.dataset.versionConfirm;
    const restore = () => {
      actions.innerHTML = `<button type="button" class="btn btn-sm btn-outline-danger" data-version-delete="${esc(ref)}" data-version-name="${esc(name)}" aria-label="Delete version ${esc(name)}">Delete</button>`;
      actions.querySelector('[data-version-delete]').focus();
    };
    if (keep) { restore(); return; }
    go.disabled = true;
    let why = '';
    try {
      const r = await request(`/api/plan/${encodeURIComponent(plan.id)}/versions/${encodeURIComponent(ref.replace(/^version:/, ''))}`, { method: 'DELETE' });
      if (!r?.ok) why = (await r?.text())?.trim().slice(0, 300) || 'The connection failed.';
    } catch { why = 'The connection failed.'; }
    if (!current()) return;
    if (why) {
      if (versionHost.contains(actions)) restore();
      sayVersion(`Version "${name}" was not deleted. ${why}`, true);
      return;
    }
    sayVersion(`Version "${name}" deleted. The plan and its other history are unchanged.`);
    // The pressed button is about to be replaced: put focus on the list again.
    load({ focusVersions: true });
  });

  async function compare() {
    const from = $('#history-from')?.value, to = $('#history-to')?.value, button = $('[data-history-run]');
    if (!from || !to) return;
    const mine = ++ticket;
    result.replaceChildren();
    if (from === to) { say('Choose two different points to compare.', true); return; }
    button.disabled = true;
    say('Comparing…');
    try {
      const value = await json(`${base}/compare?from=${encodeURIComponent(from)}&to=${encodeURIComponent(to)}`);
      if (!current() || mine !== ticket) return;
      result.innerHTML = comparisonHTML(value);
      say('Comparison ready. Your plan, agreements and history are unchanged.');
    } catch (e) {
      if (current() && mine === ticket) say(`${e.message} Retry the comparison.`, true);
    } finally {
      if (current() && mine === ticket) button.disabled = false;
    }
  }

  async function load({ focusVersions = false } = {}) {
    const mine = ++ticket, thisLoad = ++loads;
    try {
      const { points } = await json(base);
      if (!current() || mine !== ticket) return;
      const selection = defaultSelection(points);
      controls.innerHTML = historyFormHTML(points, selection);
      versionHost.innerHTML = versionsListHTML(points, { canEdit });
      if (focusVersions) (versionHost.querySelector('[data-version-delete]') || versionHost.querySelector('[data-version-heading]'))?.focus();
      result.replaceChildren();
      // The trend belongs to the list just read: an earlier list's scores,
      // or those of a point since deleted, must not stay on screen.
      $('[data-history-trend]').replaceChildren();
      const form = $('[data-history-form]');
      if (!form) { say(''); return; }
      // The trend is an addition: if it cannot be read, history still works.
      // Only the latest load's reply is shown; comparing does not cancel it.
      json(`${base}/scores`).then(({ scores }) => {
        if (current() && thisLoad === loads) $('[data-history-trend]').innerHTML = historyScoresHTML(points, scores);
      }).catch(() => {});
      form.addEventListener('submit', (event) => { event.preventDefault(); compare(); });
      form.addEventListener('change', () => { ticket++; result.replaceChildren(); $('[data-history-run]').disabled = false; say('Selection changed. Compare to see these two points.'); });
      compare();
    } catch (e) {
      if (!current() || mine !== ticket) return;
      controls.innerHTML = '<button class="btn btn-secondary" type="button" data-history-retry>Retry loading history</button>';
      $('[data-history-retry]').addEventListener('click', () => { controls.innerHTML = '<p role="status">Loading history…</p>'; say(''); load(); });
      say(`${e.message} The history could not be loaded.`, true);
    }
  }
  load();
  return () => { disposed = true; ticket++; };
}
