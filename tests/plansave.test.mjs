import test from 'node:test';
import assert from 'node:assert/strict';
import { REVISION_HEADER, saveOptions, revisionFrom, planChanged, reloadButtonHTML, savesInputs, writeQueue, adoptRevision } from '../app/js/plansave.js';
import { pointLabel } from '../app/js/planhistory.js';

const plan = { id: 'p1', revision: 7 };
const answer = (status, headers = {}) => ({ status, ok: status < 400, headers: { get: (k) => headers[k] ?? headers[k.toLowerCase()] ?? null } });

test('a save names the state of the plan it was made against', () => {
  const sent = saveOptions(plan, '/api/plan/p1/initiatives', { method: 'PATCH', body: '{}' });
  assert.equal(sent.headers[REVISION_HEADER], '7');
  assert.equal(sent.method, 'PATCH');
  assert.equal(sent.body, '{}');
  const kept = saveOptions(plan, '/api/plan/p1', { method: 'PATCH', headers: { 'X-Other': 'a' } });
  assert.deepEqual(kept.headers, { 'X-Other': 'a', [REVISION_HEADER]: '7' }, 'other headers are kept');
});

test('only a save to the open plan names a state', () => {
  const opts = { method: 'PATCH' };
  assert.equal(saveOptions(plan, '/api/plan/p2/initiatives', opts), opts, 'another plan');
  assert.equal(saveOptions(plan, '/api/plan/p10', opts), opts, 'a plan whose id only starts the same');
  assert.equal(saveOptions(plan, '/api/plan', { method: 'POST' }).headers, undefined, 'creating a plan');
  assert.equal(saveOptions({ id: 'p1' }, '/api/plan/p1', opts), opts, 'a plan opened before revisions existed');
  assert.equal(saveOptions(null, '/api/plan/p1', opts), opts);
  for (const [method, sub] of [['POST', '/baseline'], ['POST', '/versions'], ['POST', '/comments'], ['PUT', '/access/link'], ['POST', '/sources'], ['POST', '/sources/s1/check'], ['PATCH', '/sources/s1'], ['POST', '/sources/s1/apply/more'],
    ['POST', '/schedule'], ['POST', '/simulate'], ['POST', '/initiatives/preview'], ['POST', '/schedule/remedies/preview'], ['DELETE', ''], ['GET', '/sites']]) {
    const o = { method };
    assert.equal(saveOptions(plan, '/api/plan/p1' + sub, o), o, `${method} ${sub || '(the plan)'} overwrites nobody's work`);
  }
  for (const [method, sub] of [['PATCH', ''], ['POST', '/teams'], ['PATCH', '/teams'], ['POST', '/roster'], ['POST', '/initiatives'], ['PATCH', '/initiatives'],
    ['PATCH', '/scheduling'], ['PATCH', '/sites'], ['POST', '/schedule/remedies/apply'], ['POST', '/sources/s1/apply']]) {
    assert.equal(saveOptions(plan, '/api/plan/p1' + sub, { method }).headers[REVISION_HEADER], '7', `${method} ${sub || '(the plan)'} changes the plan's inputs`);
  }
  const read = {};
  assert.equal(saveOptions(plan, '/api/plan/p1', read), read, 'a read is left alone');
  assert.equal(saveOptions(plan, '/api/plan/p1', { method: 'GET' }).headers, undefined);
});

test('the revision an answer carries becomes the state the next save is made against', () => {
  assert.equal(revisionFrom(answer(200, { [REVISION_HEADER]: '8' })), 8);
  assert.equal(revisionFrom(answer(200)), null);
  assert.equal(revisionFrom(answer(200, { [REVISION_HEADER]: 'x' })), null);
  assert.equal(revisionFrom(null), null);
});

test('a refusal because the plan changed is told apart from any other', () => {
  assert.ok(planChanged(answer(409, { 'X-Plan-Changed-At': '1796779000' })));
  assert.ok(!planChanged(answer(409)), 'another conflict, such as a preview that is out of date');
  assert.ok(!planChanged(answer(403, { 'X-Plan-Changed-At': '1' })));
  assert.ok(!planChanged(null));
});

test('the reload button is offered only after such a refusal', () => {
  assert.match(reloadButtonHTML(true), /<button[^>]*id="plan-reload"[^>]*>Reload plan<\/button>/);
  assert.doesNotMatch(reloadButtonHTML(true), /hidden/);
  assert.match(reloadButtonHTML(false), /id="plan-reload"[^>]* hidden/);
});

test('history says who last changed the working plan', () => {
  assert.match(pointLabel({ kind: 'working', at: 1796779000, changedBy: 'dana' }), /^Working plan \(now\) · last saved .* by dana$/);
  assert.doesNotMatch(pointLabel({ kind: 'working', at: 1796779000 }), / by /, 'nothing is said when no person changed it');
});

test('saves of one plan are sent one after another, so the second names the state the first left', async () => {
  const queue = writeQueue();
  const open = { id: 'p1', revision: 7 };
  const sent = [];
  const save = (label, delay) => queue(async () => {
    sent.push(`${label} against ${saveOptions(open, '/api/plan/p1', { method: 'PATCH' }).headers[REVISION_HEADER]}`);
    await new Promise((done) => setTimeout(done, delay));
    open.revision += 1; // the answer arrives
    return label;
  });
  const [first, second] = await Promise.all([save('first', 20), save('second', 0)]);
  assert.deepEqual([first, second], ['first', 'second'], 'each caller gets its own answer');
  assert.deepEqual(sent, ['first against 7', 'second against 8'], "a person's own back-to-back edits never conflict with each other");
});

test('a save that fails does not hold up the next one', async () => {
  const queue = writeQueue();
  const failed = queue(async () => { throw new Error('network'); });
  const next = queue(async () => 'sent');
  await assert.rejects(failed, /network/);
  assert.equal(await next, 'sent');
});

test('a save that never answers stops holding up the next one after a set time', async () => {
  const queue = writeQueue(20);
  let stalled = false;
  queue(() => { stalled = true; return new Promise(() => {}); });
  const started = Date.now();
  assert.equal(await queue(async () => 'sent'), 'sent', 'the next save is sent although the first never settled');
  assert.ok(stalled, 'the first save was sent');
  assert.ok(Date.now() - started >= 15, 'and it was given its time before the next one went');
});

test('the time a save is given starts when it is sent, so saves behind a stalled one still go one at a time', async () => {
  const queue = writeQueue(30);
  const log = [];
  const pause = (ms) => new Promise((done) => setTimeout(done, ms));
  queue(() => new Promise(() => {})); // never answers
  const second = queue(async () => { log.push('second sent'); await pause(20); log.push('second answered'); });
  const third = queue(async () => { log.push('third sent'); });
  await Promise.all([second, third]);
  assert.deepEqual(log, ['second sent', 'second answered', 'third sent'], 'the third waits for the second, not for a timer set when it was queued');
});

test('a save that answers in time leaves no timer behind', async () => {
  const queue = writeQueue(60000);
  assert.equal(await queue(async () => 'first'), 'first');
  assert.equal(await queue(async () => 'second'), 'second');
  // A pending 60 s timer would keep this test file from finishing.
});

test('which requests are saves of the open plan', () => {
  assert.ok(savesInputs(plan, '/api/plan/p1/initiatives', { method: 'PATCH' }));
  assert.ok(!savesInputs(plan, '/api/plan/p1/comments', { method: 'POST' }));
  assert.ok(!savesInputs(plan, '/api/plan/p2/initiatives', { method: 'PATCH' }));
  assert.ok(!savesInputs(null, '/api/plan/p1/initiatives', { method: 'PATCH' }));
});

test('an answer only ever moves a plan forward', () => {
  const sentFor = { id: 'p1', revision: 7 };
  // The plan was read again while the save was in flight, and came back newer.
  const reloaded = { id: 'p1', revision: 9 };
  adoptRevision([sentFor, reloaded], 'p1', 8);
  assert.equal(sentFor.revision, 8, 'the view the save was made from learns its state');
  assert.equal(reloaded.revision, 9, 'a late answer never takes a reloaded plan back to an older state');
  // Read again before the save landed: the answer is the newer state.
  const early = { id: 'p1', revision: 7 };
  adoptRevision([sentFor, early, early, null], 'p1', 8);
  assert.equal(early.revision, 8);
  const other = { id: 'p2', revision: 3 };
  adoptRevision([other], 'p1', 8);
  assert.equal(other.revision, 3, 'another plan is left alone');
  adoptRevision([early], 'p1', null);
  assert.equal(early.revision, 8, 'an answer without a state changes nothing');
});

test('applying a linked sheet names the state its preview was made against', async () => {
  const { applyHeaders } = await import('../app/js/linksheets.js');
  assert.deepEqual(applyHeaders({ planRevision: 9 }), { [REVISION_HEADER]: '9' });
  assert.deepEqual(applyHeaders({}), {}, 'a preview from an older server names no state');
  assert.deepEqual(applyHeaders(null), {});
});
