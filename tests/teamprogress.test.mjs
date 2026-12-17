// Progress per team on an initiative (specs/043-team-progress.md): the dialog
// offers one field per team, the save sends only what changed, and the overall
// figure is worked out the way the server does.
import test from 'node:test';
import assert from 'node:assert/strict';
import {
  initiativeEditDialogHTML, initiativeEditFromBody, overallProgress, overallProgressText, teamProgressRows,
  progressPreview, teamFieldValue,
} from '../app/js/order.js';

const work = (weeks, progressPct) => ({ weeks, estimated: true, inPath: true, ...(progressPct === undefined ? {} : { progressPct }) });
const harbour = (over = {}) => ({
  name: 'Harbour', inFlight: true, progressPct: 0.5,
  work: { Beacon: work(30), Atlas: work(10, 1) }, ...over,
});

// The same example values as server/planning/teamprogress_test.go, so the page
// and the server agree (Decision 2).
test('the overall figure is weeks done over weeks entered', () => {
  assert.equal(overallProgress({ inFlight: true, work: { Atlas: work(10, 1), Beacon: work(30, 0) } }), 0.25);
  assert.equal(overallProgress(harbour()), 0.625);
});

test('the overall figure is the initiative figure when no team has its own, or none has weeks', () => {
  assert.equal(overallProgress({ inFlight: true, progressPct: 0.4, work: { Atlas: work(10), Beacon: work(30) } }), 0.4);
  assert.equal(overallProgress({ inFlight: true, progressPct: 0.4, work: { Atlas: { inPath: true, weeks: 0, progressPct: 1 } } }), 0.4);
  assert.equal(overallProgress({ inFlight: true, progressPct: 0.4 }), 0.4);
});

test('no progress counts when the initiative is not in flight', () => {
  assert.equal(overallProgress(harbour({ inFlight: false })), 0);
});

test('a stored figure outside 0 to 1 is clamped', () => {
  assert.equal(overallProgress({ inFlight: true, work: { Atlas: work(10, 7), Beacon: work(30, -2) } }), 0.25);
});

test('the overall line says how much is done and left, or why nothing counts', () => {
  assert.equal(overallProgressText(harbour()), 'Overall: 63% done. 15 of 40 weeks are left.');
  assert.equal(overallProgressText(harbour({ inFlight: false })),
    'Progress is not counted yet: tick In flight below for it to reduce the work left.');
  assert.equal(overallProgressText({ inFlight: true, progressPct: 0.4, work: {} }), 'Overall: 40% done.');
});

test('the team rows list the teams with work, in name order, with what each has left', () => {
  const rows = teamProgressRows(harbour({ work: { Beacon: work(30), Atlas: work(10, 1), Cascade: { weeks: 0, inPath: false } } }));
  assert.deepEqual(rows, [
    { team: 'Atlas', weeks: 10, own: 1, left: 0 },
    { team: 'Beacon', weeks: 30, own: undefined, left: 15 },
  ]);
});

test('the dialog shows one progress field per team, prefilled only where the team has its own figure', () => {
  const html = initiativeEditDialogHTML(harbour());
  assert.match(html, /<input[^>]*data-team-progress="Atlas"[^>]*value="100"/);
  assert.match(html, /<input[^>]*data-team-progress="Beacon"[^>]*value=""[^>]*placeholder="50"/);
  assert.match(html, /aria-label="Progress % for Atlas"/);
  assert.match(html, /id="ie-overall"[^>]*>Overall: 63% done\. 15 of 40 weeks are left\.</);
  assert.match(html, /Leave a team blank to use the initiative.s figure/);
  assert.ok(html.indexOf('data-team-progress="Atlas"') < html.indexOf('data-team-progress="Beacon"'));
});

test('the dialog escapes a team name and omits the team table when no team has work', () => {
  const html = initiativeEditDialogHTML({ name: 'X', work: { 'A"<b>': work(4) } });
  assert.ok(html.includes('data-team-progress="A&quot;&lt;b&gt;"'));
  assert.ok(!initiativeEditDialogHTML({ name: 'X' }).includes('data-team-progress'));
  assert.match(initiativeEditDialogHTML({ name: 'X' }), /id="ie-progress"/);
});

const base = { 'ie-priority': '1', 'ie-inflight': true };
const read = (id) => base[id] ?? '';

test('the save sends a team figure that was entered or changed, as a fraction', () => {
  const { body } = initiativeEditFromBody(read, 'Harbour', {}, [
    { team: 'Atlas', value: '100', had: 1 }, { team: 'Beacon', value: '20', had: undefined },
  ]);
  assert.deepEqual(body.teamProgress, { Beacon: 0.2 });
});

test('the save removes a team figure that was emptied, and says nothing of teams left blank', () => {
  const { body } = initiativeEditFromBody(read, 'Harbour', {}, [
    { team: 'Atlas', value: ' ', had: 1 }, { team: 'Beacon', value: '', had: undefined },
  ]);
  assert.deepEqual(body.teamProgress, { Atlas: null });
  assert.equal('teamProgress' in initiativeEditFromBody(read, 'Harbour', {}, [{ team: 'Beacon', value: '', had: undefined }]).body, false);
  assert.equal('teamProgress' in initiativeEditFromBody(read, 'Harbour').body, false);
});

test('the save sends an entered zero, which differs from having no figure', () => {
  const { body } = initiativeEditFromBody(read, 'Harbour', {}, [{ team: 'Beacon', value: '0', had: undefined }]);
  assert.deepEqual(body.teamProgress, { Beacon: 0 });
});

test('a team figure outside 0 to 100 is refused with the team named', () => {
  for (const value of ['101', '-1', 'half']) {
    const out = initiativeEditFromBody(read, 'Harbour', {}, [{ team: 'Beacon', value, had: undefined }]);
    assert.equal(out.error, 'Progress for Beacon must be a number from 0 to 100. Nothing was saved.');
    assert.equal(out.body, undefined);
  }
});

// A number field reports "" for text it cannot read, which must not be taken
// for an emptied field: that would remove the team's saved figure.
test('a team field holding text the browser cannot read is refused, not treated as emptied', () => {
  assert.equal(teamFieldValue({ value: '', validity: { badInput: true } }), 'not a number');
  assert.equal(teamFieldValue({ value: '40', validity: { badInput: false } }), '40');
  assert.equal(teamFieldValue({ value: '' }), '');
  const out = initiativeEditFromBody(read, 'Harbour', {}, [
    { team: 'Atlas', value: teamFieldValue({ value: '', validity: { badInput: true } }), had: 1 }]);
  assert.equal(out.error, 'Progress for Atlas must be a number from 0 to 100. Nothing was saved.');
});

test('the preview keeps a stored figure exactly when its shown value was not changed', () => {
  const it = harbour({ work: { Atlas: work(30, 0.333), Beacon: work(10) } });
  const same = progressPreview(it, { inFlight: true, progress: '50', teams: [{ team: 'Atlas', value: '33', had: 0.333 }] });
  assert.equal(same.work.Atlas.progressPct, 0.333);
  const changed = progressPreview(it, { inFlight: true, progress: '50', teams: [{ team: 'Atlas', value: '34', had: 0.333 }] });
  assert.equal(changed.work.Atlas.progressPct, 0.34);
  const cleared = progressPreview(it, { inFlight: true, progress: '50', teams: [{ team: 'Atlas', value: '', had: 0.333 }] });
  assert.equal('progressPct' in cleared.work.Atlas, false);
});

test('the dialog shows the overall line when no team has weeks', () => {
  const html = initiativeEditDialogHTML({ name: 'X', inFlight: true, progressPct: 0.4 });
  assert.match(html, /id="ie-overall"[^>]*>Overall: 40% done\.</);
  assert.ok(!html.includes('<table'));
});
