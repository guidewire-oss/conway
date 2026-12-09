import test from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import {
  esc, zoneOf, weekLabel, verdictView, verdictBadgeHTML, statedCell, objectiveView, wipLimitNote, schedulingDialogHTML,
  orderRows, orderTableHTML, infeasibleNote, heatmapWeeks, overrunNote, feverChartHTML, feverZone, idleNoteHTML,
  initiativeEditDialogHTML, initiativeEditFromBody, quoteName, splitInitiativeNames,
  suggestedCell, orderingBadge, optimizeOfferHTML, setupCardHTML, verdictBannerHTML,
  podHeatmapHTML, podQueueHTML, noticesHTML, orderViewHTML, rowTraceHTML,
  schedulingFormHTML, schedulingFromForm, pctToFraction,
  wipModelsTableHTML, WIP_MODELS, fitNote,
} from '../app/js/order.js';

// The fixture is real output from the Go scheduler for the demo plan, not a
// hand-written guess, so these tests fail if the two sides of the contract drift.
// Regenerate it the way tests/fixtures/README.md describes.
const sched = JSON.parse(readFileSync(new URL('./fixtures/schedule-demo.json', import.meta.url)));

test('the fixture is the shape the view expects', () => {
  assert.ok(sched.initiatives.length > 0);
  assert.ok(sched.podWeeks.length > 0);
  assert.equal(typeof sched.rule, 'string');
  assert.equal(typeof sched.wipLimit.derived, 'boolean');
});

test('zoneOf uses the app-wide utilization thresholds', () => {
  assert.equal(zoneOf(0), 'idle');
  assert.equal(zoneOf(0.5), 'green');
  assert.equal(zoneOf(0.84), 'green');
  assert.equal(zoneOf(0.85), 'amber');
  assert.equal(zoneOf(0.99), 'amber');
  assert.equal(zoneOf(1), 'red');
  assert.equal(zoneOf(2), 'red');
  assert.equal(zoneOf(Infinity), 'red', 'demand with no capacity is the hottest case, not a blank');
});

test('weekLabel is the wireframe form', () => {
  assert.equal(weekLabel(0), 'w0');
  assert.equal(weekLabel(17), 'w17');
});

test('verdictView carries the weeks late, not just the word late', () => {
  assert.deepEqual(verdictView({ verdict: 'late', weeksLate: 7 }),
    { symbol: '▲', text: 'late 7w', zone: 'red' });
  assert.equal(verdictView({ verdict: 'on-time' }).text, 'on time');
  assert.equal(verdictView({ verdict: 'no-date' }).zone, 'idle');
  assert.equal(verdictView({ verdict: 'unschedulable' }).symbol, '⚠');
});

test('verdictView marks a provisional verdict wherever it appears (AC 2.5)', () => {
  const v = verdictView({ verdict: 'on-time', provisional: true });
  assert.match(v.text, /provisional/);
  assert.equal(v.zone, 'green', 'provisional qualifies the verdict, it does not replace it');
});

test('verdictView never leaves colour as the only signal (FR-044)', () => {
  for (const verdict of ['on-time', 'at-risk', 'late', 'no-date', 'structurally-infeasible', 'unschedulable']) {
    const v = verdictView({ verdict, weeksLate: 2 });
    assert.ok(v.symbol && v.symbol.length > 0, `${verdict} has no symbol`);
    assert.ok(v.text && v.text.length > 0, `${verdict} has no text`);
  }
});

test('statedCell shows the move the engine made, and any lock', () => {
  assert.match(statedCell({ statedRank: 2, proposedRank: 1 }), /2 .*→1/);
  assert.match(statedCell({ statedRank: 2, proposedRank: 1 }), /ord-up/);
  assert.match(statedCell({ statedRank: 1, proposedRank: 3 }), /ord-down/);
  assert.equal(statedCell({ statedRank: 4, proposedRank: 4 }), '4', 'no arrow when nothing moved');
  assert.match(statedCell({ statedRank: 0, proposedRank: 2 }), /—/, 'unranked shows a dash');
  assert.match(statedCell({ statedRank: 3, proposedRank: 3, priorityLocked: true }), /locked/);
});

test('objectiveView prices the planner order against the proposal', () => {
  const v = objectiveView({
    statedOrderObjectiveScore: 14,
    objectiveScore: 3.5,
    initiatives: [{ targetWeek: 20, weeksLate: 3 }],
  });
  assert.equal(v.stated, 14);
  assert.equal(v.proposed, 3.5);
  assert.equal(v.delta, -10.5);
  assert.equal(v.better, true);
  assert.equal(v.comparable, true);
  assert.equal(v.allOnTime, false, 'something is late, so the scores are the story');
});

test('objectiveView does not claim a win when there is no order to compare', () => {
  const v = objectiveView({ statedOrderObjectiveScore: 0, objectiveScore: 0, initiatives: [] });
  assert.equal(v.comparable, false, 'a plan with no dates or priorities has nothing to argue about');
  assert.equal(v.delta, 0);
});

// The objective is weighted lateness, so a plan where every date holds scores 0 on
// both runs. Reading that as "no dates set" tells the planner the opposite of what
// just happened: they got everything they asked for.
test('objectiveView treats an all-on-time plan as comparable, not as undated', () => {
  const v = objectiveView({
    statedOrderObjectiveScore: 0,
    objectiveScore: 0,
    initiatives: [{ targetWeek: 12, verdict: 'on-time' }],
  });
  assert.equal(v.comparable, true, 'a date that held is still a date');
  assert.equal(v.allOnTime, true);
});

test('objectiveView is comparable when priorities exist without any dates', () => {
  const v = objectiveView({ initiatives: [{ statedRank: 1 }, { statedRank: 2 }] });
  assert.equal(v.comparable, true, 'a stated order can be argued with even undated');
});

// allOnTime drives a header that makes an absolute claim, so every way of not
// being all-on-time has to defeat it.
test('allOnTime requires dated rows that all actually held', () => {
  const dated = (over) => ({ statedOrderObjectiveScore: 0, objectiveScore: 0, ...over });

  assert.equal(objectiveView(dated({ initiatives: [{ statedRank: 1 }] })).allOnTime, false,
    'priorities without dates: there is no date to hold');

  assert.equal(objectiveView(dated({
    initiatives: [{ targetWeek: 8, verdict: 'unschedulable' }],
  })).allOnTime, false, 'unschedulable is not on time, and it carries no weeksLate');

  assert.equal(objectiveView({
    statedOrderObjectiveScore: 12, objectiveScore: 0,
    initiatives: [{ targetWeek: 8, verdict: 'on-time' }],
  }).allOnTime, false, 'the stated order was late, so not every date holds under either order');

  assert.equal(objectiveView(dated({
    initiatives: [{ targetWeek: 8, verdict: 'on-time' }, { statedRank: 2 }],
  })).allOnTime, true, 'every dated row on time, both orders costing nothing');
});

test('wipLimitNote says whether the limit was derived, and from where (Decision 22)', () => {
  const derived = wipLimitNote({ value: 2, derived: true, fromPod: 'Delta' });
  assert.match(derived, /derived/);
  assert.match(derived, /Delta/);
  const explicit = wipLimitNote({ value: 5, derived: false });
  assert.match(explicit, /set on this plan/);
  assert.doesNotMatch(explicit, /derived/);
});

test('orderRows is sorted by proposed rank and carries each reason', () => {
  const rows = orderRows(sched);
  assert.equal(rows.length, sched.initiatives.length);
  for (let i = 1; i < rows.length; i++) {
    assert.ok(rows[i].si.proposedRank > rows[i - 1].si.proposedRank, 'rows must climb by rank');
  }
  const moved = rows.filter((r) => r.si.statedRank && r.si.statedRank !== r.si.proposedRank);
  assert.ok(moved.length > 0, 'the demo plan reorders something');
  for (const r of moved) {
    assert.ok(r.reason.length > 0, `${r.si.name} moved with no reason attached (FR-012)`);
  }
});

test('orderTableHTML renders one row per initiative, each traceable', () => {
  const html = orderTableHTML(sched);
  const rows = html.match(/class="ord-row"/g) || [];
  assert.equal(rows.length, sched.initiatives.length);
  for (const si of sched.initiatives) {
    assert.ok(html.includes(esc(si.name)), `${si.name} missing from the table`);
  }

  // Every row in this fixture carries ranking terms, so every row has a trace line;
  // the ones the engine moved additionally show their reason on it (FR-012).
  const whys = html.match(/class="ord-why"/g) || [];
  assert.equal(whys.length, sched.initiatives.length);
  for (const r of orderRows(sched)) {
    if (r.si.statedRank && r.si.statedRank !== r.si.proposedRank) {
      assert.ok(html.includes(esc(r.reason)), `${r.si.name} moved without its reason shown`);
    }
  }
  const traces = html.match(/class="ord-terms"/g) || [];
  assert.equal(traces.length, sched.initiatives.length, 'the arithmetic is available per row');
});

test('a row with nothing to explain gets no trace line', () => {
  const html = orderTableHTML({
    initiatives: [{ name: 'Bare', proposedRank: 1, startWeek: 0, commitWeek: 2, verdict: 'no-date' }],
  });
  assert.ok(!html.includes('ord-why'), 'no reason, no terms, no assumptions — no extra row');
  assert.equal(rowTraceHTML({ si: { name: 'Bare' }, reason: '' }), '');
});

test('orderTableHTML says something useful for an empty plan', () => {
  assert.match(orderTableHTML({ initiatives: [] }), /No initiatives/);
});

test('infeasibleNote lists the dates no ordering can meet, and only those', () => {
  const note = infeasibleNote(sched);
  const stuck = sched.initiatives.filter((si) => si.verdict === 'structurally-infeasible');
  assert.ok(stuck.length > 0, 'the demo plan has at least one impossible date');
  for (const si of stuck) assert.ok(note.includes(esc(si.name)));
  for (const si of sched.initiatives.filter((s) => s.verdict === 'late')) {
    assert.ok(!note.includes(esc(si.name)), `${si.name} is late, not infeasible (Decision 12)`);
  }
  assert.equal(infeasibleNote({ initiatives: [{ verdict: 'on-time' }] }), '');
});

test('heatmapWeeks bounds the grid to the period, not the whole overrun', () => {
  // The demo plan overruns badly: pods carry ~90 weeks of schedule against a
  // 26-week period, and drawing all of it would make every cell unreadable.
  assert.ok(sched.podWeeks[0].weeks.length > 26, 'fixture should overrun, or this proves nothing');
  assert.equal(heatmapWeeks(sched, 26), 26);
});

test('overrunNote counts what the grid does not show', () => {
  const note = overrunNote(sched, 26);
  assert.match(note, /commit after w26/);
  assert.equal(overrunNote({ initiatives: [{ commitWeek: 4 }] }, 26), '',
    'nothing to say when everything fits');
});

test('podHeatmapHTML never draws more tracks busy than a pod has', () => {
  const html = podHeatmapHTML(sched, 26);
  for (const ps of sched.podWeeks) {
    assert.ok(html.includes(`data-pod="${esc(ps.pod)}"`), `${ps.pod} missing from the heatmap`);
    for (const wk of ps.weeks.slice(0, 26)) {
      assert.ok(wk.busy <= ps.tracks,
        `${ps.pod} w${wk.week} shows ${wk.busy} busy on ${ps.tracks} tracks`);
    }
  }
  const cells = html.match(/class="ord-cell/g) || [];
  assert.equal(cells.length, sched.podWeeks.length * 26, 'one cell per pod per week of the period');
});

test('podHeatmapHTML marks the drum and puts the count in the cell (FR-044)', () => {
  const html = podHeatmapHTML(sched, 26);
  assert.match(html, /class="(?:[^"<>]* )?tag(?: [^"<>]*)?">drum/);
  // The regenerated demo fixture has no over-capacity week (critical-path-first
  // spreads work), so prove the red-cell rendering on a synthetic over-capacity
  // week rather than depending on the demo's tuning.
  const hot = { ...sched, podWeeks: sched.podWeeks.map((ps) => ps.pod === sched.drumPods[0]
    ? { ...ps, weeks: ps.weeks.map((w, i) => (i === 0 ? { ...w, busy: w.tracks, utilization: 1 } : w)) }
    : ps) };
  const hotHtml = podHeatmapHTML(hot, 26);
  assert.match(hotHtml, /class="ord-cell ord-red"[^>]*>[1-9]/, 'a red cell still shows its number');
});

test('podQueueHTML lists a pod queue in start order with its waits (AC 4.3)', () => {
  // The regenerated demo spreads work so the drum holds one slice — use a
  // multi-slice pod for the queue test instead of pinning the drum's load.
  const multi = sched.podWeeks.find((p) => (p.slices || []).length > 1);
  const drum = multi.pod;
  const html = podQueueHTML(sched, drum);
  const ps = sched.podWeeks.find((p) => p.pod === drum);
  assert.ok(ps.slices.length > 1, 'the drum should have a queue worth showing');
  let last = -1;
  for (const s of ps.slices.slice().sort((a, b) => a.startWeek - b.startWeek)) {
    assert.ok(html.includes(esc(s.initiative)));
    assert.ok(s.startWeek >= last, 'slices listed in scheduled start order');
    last = s.startWeek;
  }
  assert.equal(podQueueHTML(sched, 'Nonexistent pod'), '', 'an unknown pod renders nothing');
});

test('noticesHTML surfaces warnings and assumptions (FR-021)', () => {
  const html = noticesHTML({ warnings: ['Ghost has no capacity'], assumptions: ['broke a cycle'] });
  assert.match(html, /Ghost has no capacity/);
  assert.match(html, /1 assumption/);
  assert.equal(noticesHTML({}), '', 'a clean schedule adds no noise');
});

test('orderViewHTML composes without leaving undefined in the markup', () => {
  const html = orderViewHTML(sched, { horizonWeeks: 26 });
  assert.ok(!html.includes('undefined'), 'a missing field leaked into the page');
  assert.ok(!html.includes('NaN'));
  assert.match(html, /Execution order/);
  assert.match(html, /Pod load, week by week/);
});

test('orderViewHTML includes the form when given assumptions, and omits it otherwise', () => {
  assert.match(orderViewHTML(sched, { horizonWeeks: 26, scheduling: {} }), /ord-sched/);
  assert.ok(!orderViewHTML(sched, { horizonWeeks: 26 }).includes('ord-sched'),
    'undefined scheduling means the caller does not want the form');
});

test('orderViewHTML shows a pod queue only when a pod is selected', () => {
  assert.ok(!orderViewHTML(sched, { horizonWeeks: 26 }).includes('ord-queue'));
  assert.match(orderViewHTML(sched, { horizonWeeks: 26, pod: 'Delta' }), /ord-queue/);
});

// Initiative names come from a spreadsheet, so they reach this lookup as
// user-controlled keys. A plain object would let "__proto__" reach the prototype.
test('a lookup keyed by initiative name cannot be poisoned', () => {
  const rows = orderRows({
    initiatives: [{ name: '__proto__', proposedRank: 1, statedRank: 2, startWeek: 0, commitWeek: 3, verdict: 'no-date' }],
    reconciliation: [{ initiative: '__proto__', reason: 'moved' }],
  });
  assert.equal(rows.length, 1);
  assert.equal(rows[0].reason, 'moved', 'the reason for a __proto__ row must still be found');
  assert.equal({}.polluted, undefined);
  assert.equal(Object.prototype.polluted, undefined);
});

// AC 2.1 wants both numbers shown: the raw finish is the schedule, the commit is
// the promise, and Decision 9 exists because the two are not the same claim.
test('a row shows the raw finish as well as the buffered commit', () => {
  const html = orderTableHTML({
    initiatives: [{
      name: 'Both numbers', proposedRank: 1, startWeek: 1,
      rawFinishWeek: 14, bufferWeeks: 3, commitWeek: 17, verdict: 'no-date',
    }],
  });
  assert.match(html, /w14/, 'the raw finish week must appear');
  assert.match(html, /w17/, 'so must the buffered commit');
});

// FR-021: the inputs that produced a position have to be reportable, not just the
// binding constraint. Decision 2 chose a formula with named terms for this reason.
test('a row can be traced back to the terms that ranked it', () => {
  const html = orderTableHTML({
    initiatives: [{
      name: 'Traceable', proposedRank: 1, startWeek: 0, rawFinishWeek: 6, commitWeek: 8,
      verdict: 'on-time', targetWeek: 10,
      rankingTerms: { weight: 36, constraintWeeks: 6, slackWeeks: 4, index: 3.2, rule: 'tardiness-cost' },
      assumptions: ['broke a cycle at A -> B'],
      unestimatedPods: ['Delta'],
      provisional: true,
    }],
  });
  assert.match(html, /36/, 'the delay weight');
  assert.match(html, /3\.2/, 'the index that ranked it');
  assert.match(html, /broke a cycle/, 'its assumptions');
  assert.match(html, /Delta/, 'the pods with no estimate behind a provisional verdict');
});

// AC 4.3 is about the rendered order, so assert the rendered order. Sorting the
// input and then checking it is sorted proves nothing about the markup.
test('podQueueHTML renders the queue in start order, checked in the markup', () => {
  const sched = {
    podWeeks: [{
      pod: 'Delta', tracks: 1,
      slices: [
        { initiative: 'Third', startWeek: 9, finishWeek: 12, remainingWeeks: 3, waitWeeks: 4 },
        { initiative: 'First', startWeek: 0, finishWeek: 4, remainingWeeks: 4, waitWeeks: 0 },
        { initiative: 'Second', startWeek: 4, finishWeek: 9, remainingWeeks: 5, waitWeeks: 1 },
      ],
    }],
  };
  const html = podQueueHTML(sched, 'Delta');
  const order = ['First', 'Second', 'Third'].map((n) => html.indexOf(n));
  assert.ok(order.every((i) => i > -1), 'every slice is rendered');
  assert.deepEqual(order.slice().sort((a, b) => a - b), order,
    'rendered rows must climb by start week');
});

// The trace escapes once. Escaping twice shows the reader "R&amp;D".
test('a pod name with markup characters is escaped exactly once', () => {
  const html = rowTraceHTML({
    si: { name: 'x', unestimatedPods: ['R&D', '<Ops>'], rankingTerms: { weight: 4, index: 1 } },
    reason: '',
  });
  assert.match(html, /R&amp;D/);
  assert.ok(!html.includes('&amp;amp;'), 'double-escaped: the entity itself is being displayed');
  assert.match(html, /&lt;Ops&gt;/);
  assert.ok(!html.includes('<Ops>'), 'and it must still be escaped');
});

test('podQueueHTML breaks a start-week tie the way the server does', () => {
  const sched = {
    podWeeks: [{
      pod: 'Delta', tracks: 2,
      slices: [
        { initiative: 'Zulu', startWeek: 3, finishWeek: 6, remainingWeeks: 3, waitWeeks: 0 },
        { initiative: 'Alpha', startWeek: 3, finishWeek: 5, remainingWeeks: 2, waitWeeks: 0 },
      ],
    }],
  };
  const html = podQueueHTML(sched, 'Delta');
  assert.ok(html.indexOf('Alpha') < html.indexOf('Zulu'),
    'ties break on initiative name, matching podSchedules in schedule.go');
});

// Go compares strings byte-wise, so "Zulu" sorts before "alpha" ('Z' is 0x5A,
// 'a' is 0x61). localeCompare would put them the other way round, which is the
// opposite of the server's order the comment claims to mirror.
// JavaScript's `<` compares UTF-16 code units, Go's compares UTF-8 bytes, and they
// disagree wherever a surrogate pair meets a BMP character above U+E000. U+F900
// encodes as EF A4 80 and an emoji as F0 9F 98 80, so Go puts U+F900 first; in
// UTF-16 the emoji is D83D DE00, which sorts before F900. Opposite answers.
test('the tie-break compares UTF-8 bytes, so astral names land where the server put them', () => {
  const html = podQueueHTML({
    podWeeks: [{
      pod: 'Delta', tracks: 2,
      slices: [
        { initiative: 'A\u{1F600} emoji', startWeek: 2, finishWeek: 4, remainingWeeks: 2, waitWeeks: 0 },
        { initiative: 'A\u{F900} compat', startWeek: 2, finishWeek: 5, remainingWeeks: 3, waitWeeks: 0 },
      ],
    }],
  }, 'Delta');
  assert.ok(html.indexOf('compat') < html.indexOf('emoji'),
    'U+F900 precedes an astral character in UTF-8, which is what Go compares');
});

test('the tie-break compares bytes, the way Go does, not by locale', () => {
  const html = podQueueHTML({
    podWeeks: [{
      pod: 'Delta', tracks: 2,
      slices: [
        { initiative: 'alpha release', startWeek: 3, finishWeek: 5, remainingWeeks: 2, waitWeeks: 0 },
        { initiative: 'Zulu release', startWeek: 3, finishWeek: 6, remainingWeeks: 3, waitWeeks: 0 },
      ],
    }],
  }, 'Delta');
  assert.ok(html.indexOf('Zulu release') < html.indexOf('alpha release'),
    'uppercase sorts first byte-wise, matching sort.SliceStable in schedule.go');
});

// A pod selector that only responds to a mouse is unusable by keyboard and opaque
// to assistive tech; an anchor with no href is not focusable at all.
test('the pod selector is a real button', () => {
  const html = podHeatmapHTML(sched, 26);
  assert.match(html, /<button[^>]*class="(?:[^"<>]* )?ord-podlink(?: [^"<>]*)?"[^>]*type="button"|<button[^>]*type="button"[^>]*class="(?:[^"<>]* )?ord-podlink(?: [^"<>]*)?"/,
    'pods must be reachable by keyboard');
  assert.ok(!/<a class="(?:[^"<>]* )?ord-podlink(?: [^"<>]*)?"/.test(html), 'no href-less anchors as controls');
});

test('esc closes the injection hole an initiative name could open', () => {
  const nasty = '<img src=x onerror=alert(1)>';
  const html = orderTableHTML({
    initiatives: [{ name: nasty, proposedRank: 1, startWeek: 0, commitWeek: 3, verdict: 'no-date' }],
  });
  assert.ok(!html.includes('<img'), 'an initiative name is user input from a spreadsheet');
  assert.match(html, /&lt;img/);
});

test('the view survives a schedule with nothing in it', () => {
  const html = orderViewHTML({}, {});
  assert.ok(!html.includes('undefined'));
  assert.match(html, /No initiatives/);
});

// --- scheduling assumptions form ------------------------------------------
// A form reader keyed the way the DOM would answer, so the collection logic is
// testable without a browser.
const reader = (vals) => (id) => (id in vals ? vals[id] : '');

test('the form shows the current assumptions as percentages a person types', () => {
  const html = schedulingFormHTML({
    periodStart: '2026-01-05', bufferPct: 0.25, kitGate: 0.8,
    maxConcurrentInitiatives: 4, maxInitiativesPerPod: 2, maxStartsPerQuarter: 3,
  }, { value: 4, derived: false });
  assert.match(html, /value="2026-01-05"/);
  assert.match(html, /value="25"/, 'a 0.25 fraction is shown as 25%');
  assert.match(html, /value="80"/);
  assert.match(html, /value="4"/);
});

// The one thing a planner cannot recover from on their own: no period start means
// no dates anywhere, and nothing else in the view explains why.
test('the dialog opens itself and says so when the plan has no period start', () => {
  const html = schedulingDialogHTML({}, { value: 2, derived: true, fromPod: 'Delta' });
  assert.match(html, /<div class="ord-sched" id="sched-dialog" role="dialog" aria-modal="true"/); // NOT hidden
  const form = schedulingFormHTML({}, { value: 2, derived: true, fromPod: 'Delta' });
  assert.match(form, /no period start/);
  assert.match(form, /derived: 2 from Delta/, 'the blank WIP field says what blank does');
});

// The panel forces itself open for anything the planner must decide, and there are
// two such things: the period start and the WIP model. Both settled, both quiet.
test('the dialog stays closed once nothing is outstanding', () => {
  const html = schedulingDialogHTML({ periodStart: '2026-01-05', wipModel: 'strict' },
    { value: 2, derived: true, fromPod: 'Delta', model: 'strict' });
  assert.match(html, /hidden/); // not urgent: opens on the ⚙ button only
  assert.ok(!html.includes('no period start'));
  assert.ok(!html.includes('No work-in-progress model chosen'));
});

test('the dialog still opens for a missing period start even with a model chosen', () => {
  const html = schedulingDialogHTML({ wipModel: 'strict' }, { value: 2, model: 'strict' });
  assert.match(html, /<div class="ord-sched" id="sched-dialog" role="dialog" aria-modal="true"/);
});

test('the form offers no knob that does nothing', () => {
  const html = schedulingFormHTML({}, {});
  for (const dead of ['targetUtilization', 'leadCapacity', 'allowTransfers', 'transferRampWeeks', 'lookaheadK']) {
    assert.ok(!html.includes(dead), `${dead} has no implementation behind it yet`);
  }
});

// schedulingFormHTML is exported and takes whatever the stored policy blob holds,
// so its values are not guaranteed to be the numbers §7 describes.
test('a hostile value cannot break out of the value attribute', () => {
  const html = schedulingFormHTML({
    periodStart: '" onfocus=alert(1) x="',
    maxConcurrentInitiatives: '"><img src=x onerror=alert(1)>',
    maxInitiativesPerPod: '"><script>bad()</script>',
  }, {});
  assert.ok(!html.includes('<img'), 'markup injected through a value attribute');
  assert.ok(!html.includes('<script'), 'script injected through a value attribute');
  // The quotes are what would end the attribute early, so the property to assert is
  // that they arrive escaped. The rest of the payload is then inert text.
  assert.match(html, /value="&quot; onfocus=alert\(1\) x=&quot;"/,
    'the quotes must be escaped, so nothing escapes the attribute');
  assert.ok(!/value="[^"]*"[a-z]/i.test(html.replace(/&quot;/g, '')),
    'no attribute begins immediately after a value attribute closes');
});

// These are controls, not submitters. Inside a <form> a bare button defaults to
// type="submit" and would navigate.
test('the form controls are explicitly type=button', () => {
  const html = schedulingFormHTML({ periodStart: '2026-01-05' }, {});
  const buttons = html.match(/<button[^>]*>/g) || [];
  // save, cancel, the calendar windows' add button (FR-018), the
  // work-in-progress model's ?, the estimate model's ?, and the
  // splitting tax's ? (terms.js).
  assert.equal(buttons.length, 6);
  for (const b of buttons) {
    assert.match(b, /type="button"/, `missing type: ${b}`);
  }
});

test('a blank field is omitted so the server default applies', () => {
  const body = schedulingFromForm(reader({ 'sched-period-start': '2026-01-05' }));
  assert.deepEqual(body, { periodStart: '2026-01-05' });
  assert.ok(!('bufferPct' in body), 'absent bufferPct is how the 25% default is chosen');
  assert.ok(!('maxConcurrentInitiatives' in body), 'absent WIP is how the drum derivation is chosen');
});

// Decision 20 left an explicit 0 meaning "commit on the raw finish". Collapsing it
// into blank would silently remove that choice.
test('an explicit zero buffer is sent, unlike a blank one', () => {
  const zero = schedulingFromForm(reader({ 'sched-buffer': '0' }));
  assert.equal(zero.bufferPct, 0);
  assert.ok('bufferPct' in zero);

  const blank = schedulingFromForm(reader({ 'sched-buffer': '' }));
  assert.ok(!('bufferPct' in blank));
});

test('percentages become the 0..1 fractions §7 stores', () => {
  const body = schedulingFromForm(reader({ 'sched-buffer': '25', 'sched-kit': '80' }));
  assert.equal(body.bufferPct, 0.25);
  assert.equal(body.kitGate, 0.8);
  assert.equal(pctToFraction('150'), 1, 'clamped, not stored as 1.5');
  assert.equal(pctToFraction('-5'), 0);
  assert.equal(pctToFraction('abc'), null, 'unreadable is absent, never zero');
});

test('a zero or blank limit is omitted, because §7 spells no-limit as absent', () => {
  for (const v of ['', '0']) {
    const body = schedulingFromForm(reader({ 'sched-wip': v, 'sched-pod-wip': v, 'sched-quarter': v }));
    assert.ok(!('maxConcurrentInitiatives' in body), `wip "${v}" should be absent`);
    assert.ok(!('maxInitiativesPerPod' in body), `per-pod "${v}" should be absent`);
    assert.ok(!('maxStartsPerQuarter' in body), `quarter "${v}" should be absent`);
  }
});

test('limits are rounded to whole initiatives', () => {
  const body = schedulingFromForm(reader({ 'sched-wip': '3.6' }));
  assert.equal(body.maxConcurrentInitiatives, 4, 'you cannot run 3.6 initiatives');
});

test('the form round-trips through its own reader', () => {
  const saved = {
    periodStart: '2026-02-02', bufferPct: 0.3, kitGate: 0.75,
    maxConcurrentInitiatives: 5, maxInitiativesPerPod: 2, maxStartsPerQuarter: 4,
  };
  const html = schedulingFormHTML(saved, { value: 5, derived: false });
  // Read the values back out of the rendered markup, the way the DOM would.
  const valueOf = (id) => {
    const m = html.match(new RegExp(`id="${id}"[^>]*value="([^"]*)"`));
    return m ? m[1] : '';
  };
  assert.deepEqual(schedulingFromForm(valueOf), saved, 'what it renders is what it sends');
});

// --- the WIP model choice (§11 D22 amended) --------------------------------
const modelsFixture = {
  wipLimit: { value: 2, derived: true, fromPod: 'Delta', model: 'unchosen' },
  wipModels: [
    { model: 'strict', limit: 2, lastCommitWeek: 96, datesMissed: 5, late: 2, infeasible: 3, podsIdleAllPeriod: 3, objective: 4673 },
    { model: 'drum-gated', limit: 2, lastCommitWeek: 55, datesMissed: 5, late: 2, infeasible: 3, podsIdleAllPeriod: 1, objective: 1466 },
    { model: 'off', limit: 0, lastCommitWeek: 43, datesMissed: 5, late: 2, infeasible: 3, podsIdleAllPeriod: 1, objective: 1155 },
  ],
};

test('the comparison shows every model with its cost for this plan', () => {
  const html = wipModelsTableHTML(modelsFixture);
  for (const o of modelsFixture.wipModels) {
    assert.ok(html.includes(o.model), `${o.model} missing`);
    assert.ok(html.includes(String(o.objective)), `objective for ${o.model} missing`);
    assert.ok(html.includes(`w${o.lastCommitWeek}`), `end week for ${o.model} missing`);
  }
  assert.match(html, /none/, 'off has no limit, shown as none rather than 0');
});

// Unchosen still produced the order on screen. Marking nothing would leave the
// reader unable to tell which row made the table in front of them.
test('the comparison marks strict as the one being read when nothing is chosen', () => {
  const html = wipModelsTableHTML(modelsFixture); // fixture model is "unchosen"
  const strictRow = html.split('<tr').find((r) => r.includes('strict'));
  assert.match(strictRow, /reading as this/);
  assert.ok(!html.includes('in force'), 'nothing is in force until someone chooses');
});

test('the comparison marks which model is in force', () => {
  const inForce = { ...modelsFixture, wipLimit: { ...modelsFixture.wipLimit, model: 'drum-gated' } };
  const html = wipModelsTableHTML(inForce);
  const row = html.split('<tr').find((r) => r.includes('drum-gated'));
  assert.match(row, /in force/);
  assert.ok(!html.includes('reading as this'), 'a real choice is in force, not merely being read');
  assert.ok(!html.split('<tr').find((r) => r.includes('>off<'))?.includes('in force'));
});

// The table must not read as "pick the smallest number": on most plans the same
// dates are missed either way, and the objective is biased by construction.
test('the comparison says what the numbers do not mean', () => {
  const html = wipModelsTableHTML(modelsFixture);
  // The response carries counts, not which dates, so the claim is about the number.
  assert.match(html, /same number of dates/);
  assert.ok(!/same 5 dates are missed/.test(html),
    'identical counts are not identical dates, and the response cannot tell them apart');
  assert.match(html, /charges nothing for multitasking/);
  for (const m of WIP_MODELS) assert.ok(html.includes(m.blurb), `${m.id} blurb missing`);
});

test('the comparison is nothing at all when the server sent none', () => {
  assert.equal(wipModelsTableHTML({}), '');
  assert.equal(wipModelsTableHTML({ wipModels: [] }), '');
});

test('the dialog opens itself and explains when no model is chosen', () => {
  const dialog = schedulingDialogHTML({ periodStart: '2026-01-05' }, modelsFixture.wipLimit, modelsFixture);
  assert.match(dialog, /<div class="ord-sched" id="sched-dialog" role="dialog" aria-modal="true"/);
  const html = schedulingFormHTML({ periodStart: '2026-01-05' }, modelsFixture.wipLimit, modelsFixture);
  assert.match(html, /No work-in-progress model chosen/);
  assert.match(html, /computed\s+as <b>strict<\/b> so nothing moves under you/);
  assert.match(html, /<option value=""\s*selected>— not chosen —<\/option>/);
});

// A stored model this build does not implement is scheduled as unchosen by the
// server, so the form must not go quiet as though a choice had been made.
test('an unsupported stored model still counts as unchosen', () => {
  const dialog = schedulingDialogHTML({ periodStart: '2026-01-05', wipModel: 'wishful' },
    { value: 2, derived: true, fromPod: 'Delta', model: 'unchosen' }, modelsFixture);
  assert.match(dialog, /<div class="ord-sched" id="sched-dialog" role="dialog" aria-modal="true"/);
  const html = schedulingFormHTML({ periodStart: '2026-01-05', wipModel: 'wishful' },
    { value: 2, derived: true, fromPod: 'Delta', model: 'unchosen' }, modelsFixture);
  assert.match(html, /No work-in-progress model chosen/);
  assert.match(html, /<option value=""\s*selected>/, 'the selector falls back to not-chosen');
});

test('the header says no org limit under off, rather than a limit of zero', () => {
  const off = wipLimitNote({ value: 0, derived: false, model: 'off' });
  assert.match(off, /no org WIP limit/);
  assert.ok(!/WIP limit 0/.test(off), 'a limit of 0 reads as a setting nobody chose');
  assert.match(off, /off/);
  // The other models still report their number the way they always did.
  assert.match(wipLimitNote({ value: 2, derived: true, fromPod: 'Delta', model: 'strict' }), /derived from Delta/);
});

test('the form marks the chosen model as selected and stops nagging', () => {
  const html = schedulingFormHTML(
    { periodStart: '2026-01-05', wipModel: 'drum-gated' },
    { value: 2, derived: true, fromPod: 'Delta', model: 'drum-gated' }, modelsFixture);
  assert.match(html, /<option value="drum-gated" selected>/);
  assert.ok(!html.includes('No work-in-progress model chosen'));
  assert.ok(!html.includes('ord-sched" open'), 'a configured plan does not force the panel open');
});

test('the model is sent only when it is one the server implements', () => {
  const readerOf = (v) => (id) => (id === 'sched-wip-model' ? v : '');
  assert.equal(schedulingFromForm(readerOf('drum-gated')).wipModel, 'drum-gated');
  assert.ok(!('wipModel' in schedulingFromForm(readerOf(''))), 'unchosen stays unchosen');
  assert.ok(!('wipModel' in schedulingFromForm(readerOf('wishful'))), 'no inventing models');
});

// The [options ▾] expander (§13.2, AC 5.1): a missed date's row carries it,
// an on-time one does not, and it never appears without the trace row that
// holds it — the wiring in planui.js depends on that shape.
test('a missed date gets an options expander on its trace row', () => {
  // Start from a clean board: the raw fixture already carries misses, so
  // mutating it alone would not demarcate anything.
  const missed = structuredClone(sched);
  missed.initiatives.forEach((si) => { si.verdict = 'on-time'; });
  assert.ok(!orderTableHTML(missed).includes('ord-options'), 'clean board has no expanders');
  missed.initiatives[1].verdict = 'late';
  const html = orderTableHTML(missed);
  const expanders = html.match(/ord-options/g) || [];
  assert.equal(expanders.length, 1, 'exactly the missed date gets an expander');
  assert.match(html, /<tr class="ord-why"><td><\/td><td colspan="7">[^]*?ord-options/);
});

test('a plan with no misses renders no expanders', () => {
  const fine = structuredClone(sched);
  fine.initiatives.forEach((si) => { si.verdict = 'on-time'; });
  assert.ok(!orderTableHTML(fine).includes('ord-options'));
});

// FR-018's editor: the assumptions form lists the saved calendar windows with
// their fields filled, offers an add button, and reads them back on save.
test('the assumptions form lists saved calendar windows', () => {
  const html = schedulingFormHTML({
    periodStart: '2026-01-05',
    calendars: [
      { kind: 'change-freeze', scope: 'org', fromDate: '2026-02-02', toDate: '2026-02-16', effect: 'block-start' },
    ],
  }, { value: 2, derived: true, fromPod: 'Delta', model: 'strict' }, modelsFixture);
  assert.match(html, /calendar windows/i);
  assert.match(html, /value="change-freeze" selected/);
  assert.match(html, /value="block-start" selected/);
  assert.match(html, /2026-02-02/);
  // One row per saved window plus the add control.
  assert.equal((html.match(/class="cal-win"/g) || []).length, 1);
  assert.match(html, /add a window/i);
});

test('a plan with no windows shows the add control and an explanation, not a blank', () => {
  const html = schedulingFormHTML({ periodStart: '2026-01-05' },
    { value: 2, derived: true, fromPod: 'Delta', model: 'strict' }, modelsFixture);
  assert.match(html, /add a window/i);
  assert.match(html, /non-working|blocks starts|blocks completions/i,
    'what a window is for is stated (not just the button label)');
  assert.ok(!html.includes('undefined'));
});

test('calendar window fields are escaped, not interpolated raw', () => {
  const nasty = '<img src=x onerror=alert(1)>';
  const html = schedulingFormHTML({
    periodStart: '2026-01-05',
    calendars: [{ kind: 'event', scope: nasty, fromDate: '2026-02-02', toDate: '2026-02-09', effect: 'reduce-capacity' }],
  }, { value: 2, derived: true, fromPod: 'Delta', model: 'strict' }, modelsFixture);
  assert.ok(!html.includes(`<img src=x`), 'the scope is escaped in the value attribute');
  assert.match(html, /&lt;img/, 'escaped, not dropped');
});

test('the form reads windows back with only complete rows kept', () => {
  // schedulingFromForm takes a reader; the window rows are numbered, so the
  // reader answers by suffix. A row missing its dates is dropped rather than
  // sent — the server would refuse it anyway, and the planner should not have
  // to re-type the good rows.
  const rows = [
    { kind: 'change-freeze', scope: 'org', from: '2026-02-02', to: '2026-02-16', effect: 'block-start' },
    { kind: 'event', scope: '', from: '', to: '', effect: '' }, // half-filled
  ];
  const read = (id) => {
    const m = id.match(/^cal-(kind|scope|from|to|effect)-(\d+)$/);
    if (!m) return '';
    const row = rows[Number(m[2])];
    return row ? (row[m[1]] ?? '') : '';
  };
  const out = schedulingFromForm(read);
  assert.ok(Array.isArray(out.calendars));
  assert.equal(out.calendars.length, 1);
  assert.equal(out.calendars[0].fromDate, '2026-02-02');
  assert.equal(out.calendars[0].effect, 'block-start');
}
);

// The verdict badge (UX-audit polish): tinted pill, symbol + text survive.
test('the verdict badge keeps symbol and text with a zone class (FR-044)', () => {
  const html = verdictBadgeHTML({ verdict: 'late', weeksLate: 5 });
  assert.match(html, /class="(?:[^"<>]* )?vbadge v-red(?: [^"<>]*)?"/);
  assert.match(html, /▲ late 5w/);
  assert.ok(html.includes('>▲'), 'symbol inside the pill, not just text');
});

test('each verdict zone gets its own badge class', () => {
  for (const [verdict, zone, tone] of [
    ['on-time', 'green', 'success'], ['at-risk', 'amber', 'warning'],
    ['late', 'red', 'danger'], ['structurally-infeasible', 'red', 'danger'],
    ['unschedulable', 'red', 'danger'], ['beyond-horizon', 'red', 'danger'],
    ['no-date', 'idle', 'secondary'], ['unknown', 'idle', 'secondary'],
  ]) {
    const html = verdictBadgeHTML({ verdict, weeksLate: 8 });
    assert.ok(html.includes('v-' + zone), verdict + ' keeps its semantic zone');
    assert.ok(html.includes('bg-' + tone + '-subtle') && html.includes('text-' + tone + '-emphasis'), verdict + ' communicates the appropriate status tone');
  }
});

test('the badge escapes hostile verdict text', () => {
  const html = verdictBadgeHTML({ verdict: '<img src=x>' });
  assert.ok(!html.includes('<img'), 'unknown verdicts are escaped, not raw');
});

// Numeric alignment: the row markup carries the num class on week columns.
test('order rows right-align the week columns', () => {
  const row = orderRows(sched).find((r) => r.si.targetWeek !== null);
  const html = orderTableHTML(sched);
  assert.match(html, /<td class="num"><time datetime="[0-9-]+"/);
  assert.ok(html.includes('class="num"'), 'numeric cells are marked');
});

// Spec 004 Story 1: pin/unpin rides the Stated cell as a toggle; drafts get none.
test('the order table offers a pin toggle per row, suppressed on drafts', () => {
  const html = orderTableHTML(sched);
  assert.match(html, /class="(?:[^"<>]* )?ord-pin(?: [^"<>]*)?"/);
  assert.equal((html.match(/class="(?:[^"<>]* )?ord-pin(?: [^"<>]*)?"/g) || []).length, sched.initiatives.length,
    'one toggle per initiative row');
  const locked = sched.initiatives.find((si) => si.priorityLocked);
  if (locked) {
    assert.match(html, new RegExp(`data-pin="${locked.name.replace(/[.*+?^${}()|[\]\\]/g, '\\$&')}" data-locked="1"`));
    assert.match(html, /title="release this priority back to the engine">Unpin priority</);
  }
  const draft = orderTableHTML(sched, { noPin: true });
  assert.doesNotMatch(draft, /ord-pin/);
});

// Spec 004 Story 2 (FR-024): the plan-time fever chart. Zones match the Observe
// fever chart, undated plans render nothing, and meaning is never color-only.
test('fever chart zones follow the Observe thresholds', () => {
  assert.equal(feverZone(0), 'green');
  assert.equal(feverZone(0.49), 'green');
  assert.equal(feverZone(0.5), 'amber');
  assert.equal(feverZone(0.99), 'amber');
  assert.equal(feverZone(1), 'red');
  assert.equal(feverZone(12), 'red');
});

test('fever chart renders one dot per dated initiative and none without dates', () => {
  const html = feverChartHTML(sched);
  const dated = sched.initiatives.filter((si) => si.targetWeek !== null && si.targetWeek !== undefined);
  assert.equal((html.match(/<circle /g) || []).length, dated.length);
  assert.match(html, /aria-label="buffer fever chart/);
  assert.match(html, /fever-dot fever-/);
  assert.ok(html.includes('Zones match the Measure fever chart'), 'caption names the zones');

  const undated = { initiatives: [{ name: 'A', targetWeek: null }] };
  assert.equal(feverChartHTML(undated), '');
});

test('a late initiative lands in the red zone, an on-time one at the origin', () => {
  const late = sched.initiatives.find((si) => si.verdict === 'late');
  const onTime = sched.initiatives.find((si) => si.verdict === 'on-time');
  if (late && onTime) {
    const html = feverChartHTML(sched);
    // the late row's ratio exceeds 1: it must be zoned red wherever its dot sits
    assert.ok(late.burnRatio >= 1 || late.targetBurn > 0, 'fixture late row burns buffer');
    assert.ok(onTime.targetBurn === 0, 'fixture on-time row burns nothing');
    assert.match(html, /fever-red/);
  }
});

// Spec 004: the initiative editor dialog. Built from the STORED initiative,
// every edit-API field prefilled; the body parser maps the DOM 1:1 and refuses
// out-of-range numbers instead of sending them.
test('the initiative edit dialog prefills from the stored initiative', () => {
  const html = initiativeEditDialogHTML({
    name: 'SPIRE', statedPriority: 2, targetDate: '2027-02-26', tier: 1,
    costOfDelayPerWeek: 8, earliestStart: '2026-10-01', kitPct: 0.5,
    afterInitiatives: ['Aurora', 'Payments'], progressPct: 0.25, inFlight: true,
    priorityLocked: false, dateLocked: true,
  });
  assert.match(html, /id="ie-priority" type="number"[^>]*value="2"/);
  assert.match(html, /id="ie-target" type="date" value="2027-02-26"/);
  assert.match(html, /id="ie-tier"[^>]*value="1"/);
  assert.match(html, /id="ie-cod"[^>]*value="8"/);
  assert.match(html, /id="ie-kit"[^>]*value="50"/);
  assert.match(html, /id="ie-after" value="Aurora, Payments"/);
  assert.match(html, /id="ie-progress"[^>]*value="25"/);
  assert.match(html, /id="ie-inflight" type="checkbox" checked/);
  assert.match(html, /id="ie-date-locked"[^>]*checked/);
  assert.match(html, /role="dialog" aria-modal="true"/);
});

test('the initiative edit dialog lays every field out to be read and reached', () => {
  const html = initiativeEditDialogHTML({ name: 'Checkout redesign', afterInitiatives: ['Search relevance', 'Audit export'] });
  // Fields scroll; Save and Cancel sit outside the scrolling part, so they
  // are on screen however short the window is.
  const body = html.indexOf('data-edit-body'), actions = html.indexOf('data-edit-actions');
  assert.ok(body > 0 && actions > body, 'a scrolling body, then the actions');
  const scrolling = html.slice(body, actions);
  for (const id of ['ie-priority', 'ie-target', 'ie-tier', 'ie-cod', 'ie-earliest', 'ie-kit', 'ie-after', 'ie-progress', 'ie-inflight', 'ie-priority-locked', 'ie-date-locked']) {
    assert.ok(scrolling.includes(`id="${id}"`), `${id} is in the scrolling body`);
    assert.match(html, new RegExp(`<label[^>]*for="${id}"`), `${id} has its own label`);
  }
  assert.ok(html.slice(actions).includes('id="ie-save"') && html.slice(actions).includes('id="ie-cancel"'));
  // Inputs fill their column instead of being capped narrower than their label.
  assert.doesNotMatch(html, /class="(?:[^"]*\s)?sched-f(?:\s[^"]*)?"/, 'no capped field wrapper');
  // A blank readiness is saved as 0, which a full-kit gate holds: the hint says so.
  assert.doesNotMatch(html, /Blank means 100/);
  assert.match(html, /id="ie-kit"[^>]*placeholder="not entered"/);
  assert.match(html, /Blank counts as 0/);
  // The list of initiatives gets a full row: it holds names.
  assert.match(html, /<div class="col-12">\s*<label[^>]*for="ie-after"/);
  // Yes/no choices are checkboxes with their words beside them, not a stretched control.
  for (const id of ['ie-inflight', 'ie-priority-locked', 'ie-date-locked']) {
    assert.match(html, new RegExp(`<div class="form-check[^"]*">\\s*<input class="form-check-input" id="${id}" type="checkbox"`));
  }
});

test('initiativeEditFromBody maps the dialog fields to the PATCH shape', () => {
  const vals = {
    'ie-priority': '3', 'ie-target': '2027-01-15', 'ie-tier': '2', 'ie-cod': '5',
    'ie-earliest': '2026-10-01', 'ie-kit': '40', 'ie-after': '"Payments, phase 2", Aurora',
    'ie-progress': '10', 'ie-inflight': true, 'ie-priority-locked': true, 'ie-date-locked': false,
  };
  const read = (id) => vals[id] ?? '';
  const { body } = initiativeEditFromBody(read, 'SPIRE');
  assert.equal(body.name, 'SPIRE');
  assert.equal(body.statedPriority, 3);
  assert.equal(body.targetDate, '2027-01-15');
  assert.equal(body.tier, 2);
  assert.equal(body.costOfDelayPerWeek, 5);
  assert.equal(body.kitPct, 0.4);
  assert.deepEqual(body.afterInitiatives, ['Payments, phase 2', 'Aurora']);
  assert.equal(body.progressPct, 0.1);
  assert.equal(body.inFlight, true);
  assert.equal(body.priorityLocked, true);
  assert.equal(body.dateLocked, false);
});

test('initiativeEditFromBody refuses out-of-range numbers; blanks clear explicitly', () => {
  const bad = { 'ie-tier': '9' };
  const { error } = initiativeEditFromBody((id) => bad[id] ?? '', 'X');
  assert.match(error, /tier/);
  // The clear contract (review fix): blanks are explicit clears, not omissions.
  const blank = initiativeEditFromBody(() => '', 'X').body;
  assert.equal(blank.statedPriority, 0);
  assert.equal(blank.tier, 0);
  assert.equal(blank.kitPct, undefined); // no prior value: nothing to clear
  assert.equal(blank.clearDate, undefined);
  assert.deepEqual(blank.afterInitiatives, []);
});

// Spec 004 Story 4 (AC 4.1/4.2): the idle-attribution sentence appears only
// where the scheduled mean diverges from flat rho by more than 2 points, and
// states both numbers plus the idle causes.
test('idleNoteHTML stays silent within 2 points and speaks beyond it', () => {
  const quiet = [{ pod: 'A', meanUtil: 0.50, flatRho: 0.51, idle: {}, weeks: [] }];
  assert.equal(idleNoteHTML(quiet), '');
  const loud = [{ pod: 'A', meanUtil: 0.30, flatRho: 0.90, tracks: 2,
    weeks: Array.from({ length: 10 }, () => ({})),
    idle: { calendar: 4, upstream: 6, heldForRelease: 10 } }];
  const html = idleNoteHTML(loud);
  assert.match(html, /1 pod where the schedule runs lighter/);
  assert.match(html, /scheduled 30% vs flat ρ 90%/);
  assert.match(html, /calendar/);
  assert.match(html, /waiting upstream/);
  assert.match(html, /held for a release slot/);
  // gaps list only pods actually diverging: same name would collide, so a
  // second, differently-named diverging pod plus the quiet one
  const second = { ...loud[0], pod: 'B' };
  const mixed = [...quiet, ...loud, second];
  const mixedHtml = idleNoteHTML(mixed);
  assert.match(mixedHtml, /2 pods/);
  assert.ok(!mixedHtml.includes('scheduled 50%'), 'the quiet pod is not listed');
});

// Spec 004 Story 5: the drum-stagger knob round-trips through the form.
test('schedulingFromForm reads the drum target utilization', () => {
  // The DOM reader returns undefined for absent ids; a stub returning a value
  // for EVERY id (including calendar rows) sends the row loop to infinity.
  const read = (id) => (id === 'sched-stagger' ? '80' : undefined);
  const body = schedulingFromForm(read);
  assert.equal(body.targetUtilization, 0.8);
  for (const v of ['', '100', '0', '150']) {
    const b = schedulingFromForm((id) => (id === 'sched-stagger' ? v : undefined));
    assert.equal(b.targetUtilization, undefined, `value ${v} should mean off`);
  }
});

// Review fixes: quoting round-trips through the after-initiatives field.
test('quoteName wraps names with commas or quotes, splitInitiativeNames undoes it', () => {
  assert.equal(quoteName('Payments'), 'Payments');
  assert.equal(quoteName('Payments, phase 2'), '"Payments, phase 2"');
  const round = splitInitiativeNames(quoteName('Payments, phase 2') + ', Aurora');
  assert.deepEqual(round, ['Payments, phase 2', 'Aurora']);
  const quoted = splitInitiativeNames(quoteName('Say "hi"') + ', B');
  assert.deepEqual(quoted, ['Say "hi"', 'B']);
});

// Review fix: emptied fields send explicit clears, not "not mentioned" nulls.
test('initiativeEditFromBody clears explicitly what the dialog emptied', () => {
  const read = () => '';
  const { body } = initiativeEditFromBody(read, 'X', {
    targetDate: '2027-01-15', costOfDelayPerWeek: 5, kitPct: 0.4, progressPct: 0.2,
  });
  assert.equal(body.statedPriority, 0); // unranked, not "not mentioned"
  assert.equal(body.tier, 0);
  assert.equal(body.clearDate, true); // had a date, now empty
  assert.equal(body.targetDate, undefined);
  assert.equal(body.costOfDelayPerWeek, 0);
  assert.equal(body.kitPct, 0);
  assert.equal(body.progressPct, 0);
  // nothing existed and nothing entered: no clear flags at all
  const fresh = initiativeEditFromBody(() => '', 'Y', {}).body;
  assert.equal(fresh.clearDate, undefined);
  assert.equal(fresh.costOfDelayPerWeek, undefined);
  assert.equal(fresh.kitPct, undefined);
});

// Review fix: the pin toggle renders only for ranked (or already locked) rows.
test('unranked initiatives get no pin toggle', () => {
  const html = orderTableHTML({ initiatives: [
    { name: 'Ranked', statedRank: 1, proposedRank: 2, verdict: 'on-time' },
    { name: 'Unranked', proposedRank: 3, verdict: 'no-date' },
    { name: 'Locked', statedRank: 2, proposedRank: 5, priorityLocked: true, verdict: 'on-time' },
  ] });
  const rankedRow = html.slice(html.indexOf('Ranked'), html.indexOf('Unranked'));
  const unrankedRow = html.slice(html.indexOf('Unranked'), html.indexOf('Locked'));
  assert.match(rankedRow, /ord-pin/);
  assert.doesNotMatch(unrankedRow, /ord-pin/);
  assert.match(html.slice(html.indexOf('Locked')), /ord-pin/); // locked rows can unpin
});

// Review fix: idle percentages use the PERIOD horizon as denominator.
test('idleNoteHTML divides by the period track-weeks, not the overrun span', () => {
  // 2 tracks x 26-week period; the pod's weeks array stretches to 50 with overrun
  const ps = { pod: 'A', meanUtil: 0.2, flatRho: 0.9, tracks: 2,
    weeks: Array.from({ length: 50 }, () => ({})),
    idle: { calendar: 26, upstream: 0, heldForRelease: 0 } };
  const html = idleNoteHTML([ps], 26);
  assert.match(html, /50% calendar/); // 26 / (2*26) — not 26 / (2*50) = 26%
});

// Decision 28: an initiative that could not begin inside the period. It falls
// through verdictView's default without this, rendering the raw enum value
// "beyond-horizon" at the reader.
test('verdictView names an initiative that does not fit the period', () => {
  const v = verdictView({ verdict: 'beyond-horizon' });
  assert.match(v.text, /period/i, 'say what did not fit, not the enum name');
  assert.ok(!v.text.includes('beyond-horizon'), 'the wire value is not reader copy');
  assert.equal(v.zone, 'red', 'not fitting at all is not a neutral outcome');
  assert.equal(v.symbol, '⚠');
});

test('a beyond-horizon verdict can still be provisional', () => {
  const v = verdictView({ verdict: 'beyond-horizon', provisional: true });
  assert.match(v.text, /provisional/);
});

// The aggregate that explains the shortfall. A week number a decade out was the
// old answer; "you are asking for 125% of what these pods can absorb" is one a
// planner can act on.
test('fitNote states the shortfall in demand against capacity', () => {
  const html = fitNote({ podWeeksDemanded: 2418, trackWeeksAvailable: 1934, beyondHorizon: 28 }, 26);
  assert.match(html, /28/, 'how many did not fit');
  assert.match(html, /125%/, 'the load as a percentage of what fits');
  assert.match(html, /26/, 'against which period');
});

// At 14% load a WIP limit, not the pods, is what held the work out. Reporting
// demand-vs-capacity alone would point the planner at the wrong lever.
test('fitNote names the constraint when capacity is not the reason', () => {
  const html = fitNote({
    podWeeksDemanded: 158, trackWeeksAvailable: 1123, beyondHorizon: 6,
    heldBy: [{ constraint: 'wip-limit', count: 6 }],
  }, 26);
  assert.match(html, /wip-limit|WIP limit/i);
  assert.ok(!/1[0-9][0-9]%/.test(html), 'must not imply the pods are over capacity');
});

test('fitNote is silent when everything fits', () => {
  assert.equal(fitNote({ podWeeksDemanded: 70, trackWeeksAvailable: 1123, beyondHorizon: 0 }, 26), '');
  assert.equal(fitNote(null, 26), '');
  assert.equal(fitNote(undefined, 26), '');
});

// The comparison table is fetched lazily and dropped into place, so the dialog
// must always carry a container to drop it into -- including on the auto-open
// path, where the table is empty precisely because the fetch has not happened.
test('the assumptions form always carries a slot for the comparison table', () => {
  const without = schedulingFormHTML({ periodStart: '2026-08-31' }, undefined, { wipModels: [] });
  assert.match(without, /id="wip-models"/, 'planui fills this in place');
  const withRows = schedulingFormHTML({ periodStart: '2026-08-31' }, undefined, {
    wipModels: [{ model: 'strict', limit: 5, datesMissed: 1, lastCommitWeek: 20, podsIdle: 0 }],
    wipLimit: { model: 'strict' },
  });
  assert.match(withRows, /id="wip-models"/);
  assert.match(withRows, /strict/);
});

// A roster with no tracks at all: the load fraction is undefined, and the old
// fallback quietly reported "0% of capacity is used" and blamed the release
// rules — sending a planner to look at limits when the answer is that there is
// nobody to do the work.
test('fitNote says there is no capacity rather than blaming the release rules', () => {
  const html = fitNote({ podWeeksDemanded: 40, trackWeeksAvailable: 0, beyondHorizon: 3 }, 26);
  assert.match(html, /no capacity|no tracks/i);
  assert.ok(!/release rules/.test(html), 'the rules are not why nothing fits');
  assert.ok(!/0%/.test(html), '0% of nothing is not a useful number');
});

// Spec 006: your order first + the estimate-model knob.
test('suggestedCell shows the engine rank only when it differs', () => {
  const ranks = { A: 3, B: 2 };
  // rank 1 -> suggested 3 is a demotion (down); 3 -> 1 would be ord-up
  const html = suggestedCell({ name: 'A', proposedRank: 1 }, ranks);
  assert.match(html, /ord-down/);
  assert.match(html, /↳3/);
  const up = suggestedCell({ name: 'A', proposedRank: 4 }, { A: 1 });
  assert.match(up, /ord-up/);
  assert.equal(suggestedCell({ name: 'B', proposedRank: 2 }, ranks), '', 'matching rank renders nothing');
  assert.equal(suggestedCell({ name: 'C', proposedRank: 1 }, ranks), '', 'unknown to the engine renders nothing');
  assert.equal(suggestedCell({ name: 'A', proposedRank: 1 }, undefined), '', 'no engine ranks (engine in force) renders nothing');
});

test('the ordering badge labels whose order is in force', () => {
  assert.match(orderingBadge({}), /your order/);
  assert.match(orderingBadge({ acceptedOrdering: 'engine' }), /engine's order/);
  assert.match(orderingBadge({ acceptedOrdering: 'engine', acceptedOrderingAt: 1787623830 }), /accepted/);
});

test('the estimate model knob round-trips: only explicit effort is sent', () => {
  const read = (id) => (id === 'sched-estimate-model' ? 'effort' : undefined);
  assert.equal(schedulingFromForm(read).estimateModel, 'effort');
  const readWC = (id) => (id === 'sched-estimate-model' ? 'wall-clock' : undefined);
  assert.equal(schedulingFromForm(readWC).estimateModel, undefined);
});

test('optimizeOfferHTML prices the better rule when one exists', () => {
  const html = optimizeOfferHTML({ rule: 'stated-priority', objectiveScore: 60,
    rulesTried: [{ rule: 'stated-priority', objective: 60 }, { rule: 'tardiness-cost', objective: 25 }] });
  assert.match(html, /tardiness-cost/);
  assert.match(html, /35 less/);
  assert.equal(optimizeOfferHTML({ rule: 'stated-priority', objectiveScore: 10,
    rulesTried: [{ rule: 'stated-priority', objective: 10 }, { rule: 'tardiness-cost', objective: 40 }] }), '',
    'no offer when the working order is already best');
});

// Spec 007: the splitting-tax knob round-trips; 0/blank disables.
test('schedulingFromForm reads the splitting tax only when positive', () => {
  const read = (id) => (id === 'sched-split-tax' ? '2' : undefined);
  assert.equal(schedulingFromForm(read).splitTaxWeeks, 2);
  for (const v of ['', '0', '-1']) {
    const b = schedulingFromForm((id) => (id === 'sched-split-tax' ? v : undefined));
    assert.equal(b.splitTaxWeeks, undefined, `value ${v} must disable splitting`);
  }
});

// Spec 007 amendment: the chunking MODE gates the threshold — only "chunk"
// sends a cap; "spread" sends nothing and the server spreads evenly.
test('schedulingFromForm reads the chunk cap only in chunk mode', () => {
  const chunk = schedulingFromForm((id) => (id === 'sched-chunking' ? 'chunk' : (id === 'sched-split-min' ? '20' : undefined)));
  assert.equal(chunk.splitMinWeeks, 20);
  // spread mode: the number is ignored even if filled
  const spread = schedulingFromForm((id) => (id === 'sched-chunking' ? 'spread' : (id === 'sched-split-min' ? '20' : undefined)));
  assert.equal(spread.splitMinWeeks, undefined);
  for (const v of ['', '0', '-5']) {
    const b = schedulingFromForm((id) => (id === 'sched-chunking' ? 'chunk' : (id === 'sched-split-min' ? v : undefined)));
    assert.equal(b.splitMinWeeks, undefined, `value ${v} means no cap`);
  }
});

// Spec 009: the setup card lists only unchosen models; acknowledgment hides it.
test('setupCardHTML lists unchosen models and respects acknowledgment', () => {
  const html = setupCardHTML({}, 0);
  assert.match(html, /Work-in-progress model/);
  assert.match(html, /Estimate model/);
  assert.match(html, /use recommended/);

  const one = setupCardHTML({ wipModel: 'strict' }, 0);
  assert.doesNotMatch(one, /Work-in-progress model/, 'chosen model drops off');
  assert.match(one, /Estimate model/);

  const done = setupCardHTML({ wipModel: 'strict', estimateModel: 'effort' }, 0);
  assert.equal(done, '', 'nothing left to choose');

  const dismissed = setupCardHTML({ setupAcknowledged: true }, 0);
  assert.equal(dismissed, '', 'acknowledged plans never see the card');
});

// Spec 009 AC 3.1: the empty verdict names the fix.
test('the no-dates banner teaches the fix', () => {
  const html = verdictBannerHTML({ initiatives: [{ verdict: 'no-date' }] });
  assert.match(html, /No target dates yet/);
  assert.match(html, /✎/);
  assert.match(html, /Target Date column/);
});

// Spec 009 review fix: a deliberate wall-clock keep is recorded, so the card
// stops asking without forcing effort.
test('estimateAck suppresses the estimate item like an explicit effort choice', () => {
  assert.match(setupCardHTML({}, 0), /Estimate model/, 'fresh plans see it');
  assert.doesNotMatch(setupCardHTML({ estimateAck: true }, 0), /Estimate model/,
    'a deliberate wall-clock keep stops the asking');
  assert.match(setupCardHTML({ estimateAck: true }, 0), /Work-in-progress model/,
    'other items unaffected');
  // the keep-wall-clock link rides the estimate item only
  assert.match(setupCardHTML({}, 0), /keep wall-clock/);
  assert.doesNotMatch(setupCardHTML({ estimateModel: 'effort' }, 0), /keep wall-clock/,
    'no link when only the WIP item shows');
});

// Spec 009 review fix: dates-on-sheet-but-no-period-start gets its own fix.
test('the banner names the period start when the sheet has dates', () => {
  const html = verdictBannerHTML({ initiatives: [{ verdict: 'no-date' }] }, { sheetHasDates: true });
  assert.match(html, /no period start/);
  assert.match(html, /Assumptions/);
  assert.doesNotMatch(html, /✎/);
  // and the plain no-dates copy is unchanged
  const plain = verdictBannerHTML({ initiatives: [{ verdict: 'no-date' }] });
  assert.match(plain, /✎/);
});
