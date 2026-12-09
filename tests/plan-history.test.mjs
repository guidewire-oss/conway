// specs/035-living-plan-history.md:133 — the History view's pure rendering.
import test from 'node:test';
import assert from 'node:assert/strict';
import {
  pointTime, pointLabel, defaultSelection, changeLabel, changeText, positionText,
  movementView, summaryHTML, comparisonHTML, historyFormHTML, historyScoresHTML,
} from '../app/js/planhistory.js';
import { safeAnnouncementAction } from '../app/js/announcements.js';
import { readRoute } from '../app/js/navigation.js';

const working = { ref: 'working', kind: 'working', at: 1795000000 };
const checkpoint = { ref: 'checkpoint:7', kind: 'checkpoint', at: 1794900000 };
const agreement = { ref: 'agreement:a1', kind: 'agreement', at: 1794800000, name: 'September agreement', active: true };

const summary = (over = {}) => ({
  initiativesFrom: 10, initiativesTo: 11, added: 1, removed: 0, reprioritised: 2, retargeted: 1, rescoped: 1,
  movedLater: 3, movedEarlier: 1, newlyUnscheduled: 1, newlyScheduled: 0, notComparable: 0, unchanged: 4,
  teamsChanged: 1, settingsChanged: 1, estimateWeeksFrom: 120, estimateWeeksTo: 131.25, ...over,
});
const shift = (date, days) => { const d = new Date(`${date}T00:00:00Z`); d.setUTCDate(d.getUTCDate() + days); return d.toISOString().slice(0, 10); };
// Scheduled work that starts three weeks before it commits.
const scheduled = (week, date) => ({ scheduled: true, startWeek: week - 3, startDate: shift(date, -21), commitWeek: week, commitDate: date });
const result = (changes = {}) => ({
  from: checkpoint, to: working,
  changes: { summary: summary(), movementBasis: 'dates', added: [], removed: [], initiatives: [], teams: [], settings: [], ...changes },
});

test('points are labelled by kind with a UTC time', () => {
  assert.equal(pointTime(1795000000), '2026-11-18 11:06 UTC');
  assert.equal(pointTime(0), 'time unknown');
  assert.equal(pointLabel(working), 'Working plan (now) · last saved 2026-11-18 11:06 UTC', 'every point shows its time (AC 2.1)');
  assert.equal(pointLabel(checkpoint), 'Checkpoint · 2026-11-17 07:20 UTC');
  assert.equal(pointLabel(agreement), 'Agreement: September agreement (active) · 2026-11-16 03:33 UTC');
});

test('the default comparison is the latest earlier point against the working plan', () => {
  assert.deepEqual(defaultSelection([working, checkpoint, agreement]), { from: 'checkpoint:7', to: 'working' });
  assert.equal(defaultSelection([working]), null);
});

// AC 2.6
test('a plan with no earlier point explains when history appears and offers no comparison', () => {
  const html = historyFormHTML([working], null);
  assert.match(html, /No earlier point yet/);
  assert.match(html, /first time its inputs change on a later day/);
  assert.doesNotMatch(html, /<form|<select|Compare</);
});

test('the form lists every point and preselects the default', () => {
  const html = historyFormHTML([working, checkpoint, agreement], { from: 'checkpoint:7', to: 'working' });
  assert.equal(html.match(/<option /g).length, 6);
  assert.match(html, /id="history-from">[\s\S]*value="checkpoint:7" selected/);
  assert.match(html, /id="history-to"><option value="working" selected/);
  assert.match(html, /<label class="form-label" for="history-from">From<\/label>/);
});

test('changes read as subject, earlier value and later value', () => {
  assert.equal(changeText({ kind: 'estimate', team: 'Beacon', from: '4 weeks', to: '9 weeks' }), 'Estimate (Beacon): 4 weeks → 9 weeks');
  assert.equal(changeText({ kind: 'priority', from: '2', to: '5' }), 'Stated priority: 2 → 5');
  assert.equal(changeLabel('wipModel'), 'WIP model');
  assert.equal(changeLabel('someFutureSetting'), 'someFutureSetting', 'an unnamed setting stays visible under its stored name');
  // A stored name that is also an Object.prototype member is still only a name.
  assert.equal(changeLabel('constructor'), 'constructor');
  assert.equal(changeText({ kind: 'toString', from: 'a', to: 'b' }), 'toString: a → b');
});

// AC 3.1
test('unscheduled work shows no date and no movement figure', () => {
  assert.equal(positionText({ scheduled: false }), 'Not scheduled');
  assert.equal(positionText(undefined), 'Not scheduled');
  // FR-010: both the start and the commitment are shown at a point.
  assert.equal(positionText(scheduled(7, '2026-10-26')), 'Starts 2026-10-05 (week 4) · commits 2026-10-26 (week 7)');
  assert.equal(positionText({ scheduled: true, startWeek: 0, commitWeek: 0 }), 'Starts week 0 · commits week 0', 'week 0 is a real placement when scheduled');
  assert.deepEqual(movementView({ movement: 'newly-unscheduled' }), { text: 'No longer scheduled', tone: 'danger' });
  assert.deepEqual(movementView({ movement: 'newly-scheduled' }), { text: 'Now scheduled', tone: 'success' });
  assert.deepEqual(movementView({ movement: 'unscheduled' }), { text: 'Not scheduled at either point', tone: 'secondary' });
});

test('movement is worded in weeks, including partial weeks from a moved period start', () => {
  assert.deepEqual(movementView({ movement: 'later', commitShiftDays: 14 }), { text: '2 weeks later', tone: 'danger' });
  assert.deepEqual(movementView({ movement: 'earlier', commitShiftDays: -7 }), { text: '1 week earlier', tone: 'success' });
  assert.deepEqual(movementView({ movement: 'later', commitShiftDays: 10 }), { text: '1.4 weeks later', tone: 'danger' });
  assert.deepEqual(movementView({ movement: 'unchanged', commitShiftDays: 0 }), { text: 'No movement', tone: 'secondary' });
  assert.deepEqual(movementView({ movement: 'not-comparable' }), { text: 'Not comparable', tone: 'warning' });
});

test('the summary rounds estimated work and names every count', () => {
  const html = summaryHTML(summary());
  assert.match(html, /10 → 11/);
  assert.match(html, /120 → 131\.3 weeks/);
  assert.match(html, /3 later · 1 earlier/);
  assert.match(html, /1 no longer scheduled · 0 now scheduled/);
  assert.match(html, /1 target date changed/);
  assert.doesNotMatch(html, /131\.25/);
});

// AC 2.2, 2.3, 2.5
test('the comparison itemises initiatives, edges, teams and settings', () => {
  const html = comparisonHTML(result({
    added: [{ name: 'Audit export', estimateWeeks: 3, position: scheduled(9, '2026-11-09') }],
    removed: [{ name: 'Legacy sync', estimateWeeks: 8, position: { scheduled: false } }],
    initiatives: [
      { name: 'Checkout redesign', changes: [{ kind: 'estimate', team: 'Beacon', from: '4 weeks', to: '9 weeks' }],
        from: scheduled(8, '2026-11-02'), to: scheduled(13, '2026-12-07'), movement: 'later', commitShiftDays: 35 },
      { name: 'Telemetry GA', changes: [], from: scheduled(6, '2026-10-19'), to: { scheduled: false }, movement: 'newly-unscheduled' },
    ],
    teams: [{ name: 'Atlas', status: 'changed', tracksFrom: 2, tracksTo: 1, changes: [{ kind: 'track-override', from: '2', to: '1' }] }],
    settings: [{ kind: 'wipModel', from: 'not set', to: 'drum-gated' }],
  }));
  assert.match(html, /Initiatives added \(1\)[\s\S]*Audit export[\s\S]*Starts 2026-10-19 \(week 6\) · commits 2026-11-09 \(week 9\)/);
  assert.match(html, /Initiatives removed \(1\)[\s\S]*Legacy sync[\s\S]*8 estimated weeks · Not scheduled/);
  assert.match(html, /Estimate \(Beacon\): 4 weeks → 9 weeks/);
  // FR-010: start and commitment at both points, each in its own column.
  assert.match(html, /<th scope="col">Start and commitment before<\/th><th scope="col">Start and commitment after<\/th>/);
  assert.match(html, /<td>Starts 2026-10-12 \(week 5\) · commits 2026-11-02 \(week 8\)<\/td><td>Starts 2026-11-16 \(week 10\) · commits 2026-12-07 \(week 13\)<\/td><td><span class="badge text-bg-danger">5 weeks later/);
  assert.match(html, /No input change; moved by other work/);
  assert.match(html, /No longer scheduled/);
  assert.match(html, /Atlas[\s\S]*2 → 1 tracks[\s\S]*Tracks: 2 → 1/);
  assert.match(html, /WIP model: not set → drum-gated/);
  assert.doesNotMatch(html, /data-history-none/);
});

// AC 3.5 and AC 3.3
test('the comparison states that dates are recomputed and why movement is withheld', () => {
  const html = comparisonHTML(result({
    movementBasis: 'none', movementNote: 'Only one point has a period start, so commitment movement is not comparable.',
    summary: summary({ notComparable: 2 }),
  }));
  assert.match(html, /recomputed from each point's stored inputs by the current scheduler/);
  assert.match(html, /Only one point has a period start/);
  assert.match(html, /2 commitments are not comparable/);
});

test('identical points say there are no differences', () => {
  const html = comparisonHTML(result({ summary: summary({ unchanged: 10 }) }));
  assert.match(html, /data-history-none>No differences between these two points/);
  assert.match(html, /10 initiatives had no input change/);
  assert.match(html, /a rename reads as one removed and one added/);
});

test('names and values from the plan are escaped', () => {
  const html = comparisonHTML({
    from: { ...agreement, name: '<img src=x onerror=1>' }, to: working,
    changes: {
      summary: summary(), movementBasis: 'dates', movementNote: '<b>note</b>',
      added: [{ name: '<script>a</script>', estimateWeeks: 1, position: { scheduled: false } }], removed: [],
      initiatives: [{ name: '"><svg>', changes: [{ kind: '<i>', team: '<u>', from: '<s>', to: '&' }], from: { scheduled: false }, to: { scheduled: false }, movement: 'unscheduled' }],
      teams: [{ name: '<Atlas>', status: 'added', tracksFrom: 0, tracksTo: 2 }],
      settings: [{ kind: 'x', from: '<a>', to: '<b>' }],
    },
  });
  assert.doesNotMatch(html, /<img|<script|<svg|<i>|<u>|<s>|<Atlas>|<a>|<b>/);
  assert.match(html, /&lt;script&gt;a&lt;\/script&gt;/);
  assert.match(html, /&lt;Atlas&gt;/);
});

// FR-015: the announcement can only route to the History tab of a plan.
test('the history announcement uses the explicit plan route', () => {
  assert.equal(safeAnnouncementAction({ type: 'route', parent: 'plan-btn', target: 'view-history', route: '?view=plan&planView=history' }), true);
  assert.equal(safeAnnouncementAction({ type: 'route', parent: 'plan-btn', target: 'view-history', route: '?view=plan&planView=order' }), false);
  assert.equal(safeAnnouncementAction({ type: 'route', parent: 'help-btn', target: 'view-history', route: '?view=plan&planView=history' }), false);
});

test('a history link restores the History tab', () => {
  assert.equal(readRoute('https://example.test/?view=plan&plan=p1&planView=history').planView, 'history');
});

// specs/039-plan-score.md AC 2.3
test('a comparison says how the plan score moved between the two points', () => {
  const html = comparisonHTML(result({ scoreMovement: { summary: 'Plan score 50 → 62 (+12). Capacity +12.', components: [{ key: 'capacity', label: 'Capacity', points: 12 }] } }));
  assert.match(html, /data-history-score/);
  assert.match(html, /Plan score 50 → 62 \(\+12\)\./);
  assert.doesNotMatch(comparisonHTML(result()), /data-history-score/);
});

test('recent points list their score with its word, newest first, and unscored points are left out', () => {
  const html = historyScoresHTML([working, checkpoint], { working: { value: 62, word: 'Needs attention' } });
  assert.match(html, /62 · Needs attention/);
  assert.match(html, /Working plan/);
  assert.doesNotMatch(html, /Checkpoint ·/);
  assert.equal(historyScoresHTML([working], {}), '');
  const both = historyScoresHTML([working, checkpoint], { working: { value: 62, word: 'Needs attention' }, 'checkpoint:7': { value: 48, word: 'At risk' } });
  assert.ok(both.indexOf('62 · Needs attention') < both.indexOf('48 · At risk'), 'points keep the order given, newest first');
});
