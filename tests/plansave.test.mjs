import test from 'node:test';
import assert from 'node:assert/strict';
import { REVISION_HEADER, saveOptions, revisionFrom, planChanged, reloadButtonHTML } from '../app/js/plansave.js';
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
  for (const [method, sub] of [['POST', '/baseline'], ['POST', '/versions'], ['POST', '/comments'], ['PUT', '/access/link'], ['POST', '/sources'],
    ['POST', '/schedule'], ['POST', '/simulate'], ['POST', '/initiatives/preview'], ['POST', '/schedule/remedies/preview'], ['DELETE', ''], ['GET', '/sites']]) {
    const o = { method };
    assert.equal(saveOptions(plan, '/api/plan/p1' + sub, o), o, `${method} ${sub || '(the plan)'} overwrites nobody's work`);
  }
  for (const [method, sub] of [['PATCH', ''], ['POST', '/teams'], ['PATCH', '/teams'], ['POST', '/roster'], ['POST', '/initiatives'], ['PATCH', '/initiatives'],
    ['PATCH', '/scheduling'], ['PATCH', '/sites'], ['POST', '/schedule/remedies/apply']]) {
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
