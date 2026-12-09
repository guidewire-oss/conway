// Plan score rendering (specs/039-plan-score.md): the page shows the engine's
// number, word, scope and reasons unchanged.
import test from 'node:test';
import assert from 'node:assert/strict';
import {
  scoreBadgeHTML, scoreBreakdownHTML, scoreInitiativesHTML, scoreTeamReason,
  scoreMovementHTML, scoreTrendHTML, scoreChanged,
} from '../app/js/planscore.js';

const score = {
  value: 42, word: 'At risk', ruleVersion: 1,
  components: [
    { key: 'delivery', label: 'Delivery', weight: 40, value: 0.11, points: 4.4, reason: '3 of 28 initiatives commit on time.' },
    { key: 'capacity', label: 'Capacity', weight: 30, value: 0.73, points: 21.9, reason: '1579 of 2173 weeks of work fall on teams with room for them; 594 weeks have no capacity.' },
    { key: 'flow', label: 'Flow', weight: 15, value: 0.38, points: 5.7, reason: '11 of 29 initiatives have no dependency cycle.' },
    { key: 'certainty', label: 'Certainty', weight: 15, value: 0.5, points: 7.5, reason: 'No initiative has a target date.' },
  ],
  scope: { counted: 29, excluded: 1, weeks: 2173 },
  biggestDrag: { component: 'delivery', contributor: 'Harbour', pointsLost: 35.6, reason: 'Delivery costs the most: 35.6 of 40 points lost. Largest contributor: Harbour.' },
  initiatives: [
    { name: 'Harbour', counted: 'late', credit: 0.5, reason: 'Counted late: commits 1 Jul 2027, 13 weeks after the period ends 1 Apr 2027. Credit 50%.' },
    { name: '<img src=x onerror=1>', counted: 'on-time', credit: 1, reason: 'Counted on time: commits "soon" & early.' },
    { name: 'Lantern', counted: 'excluded', credit: 0, reason: 'Left out of the score: no work is entered for it.' },
  ],
  teams: [{ team: 'Atlas', reason: '60 weeks asked of 23.4 available. 36.6 weeks have no capacity.' }],
};

test('the badge shows the number, the word and the scope together', () => {
  const html = scoreBadgeHTML(score);
  assert.match(html, />42</);
  assert.match(html, /At risk/);
  assert.match(html, /29 initiatives, 2,173 weeks of work/);
  assert.match(html, /1 left out/);
});

test('a plan with nothing to score says why and shows no number', () => {
  const html = scoreBadgeHTML({ value: null, absentReason: 'There is no work to score yet: add an estimate to at least one initiative.', components: [], scope: { counted: 0, excluded: 2, weeks: 0 } });
  assert.match(html, /There is no work to score yet/);
  assert.doesNotMatch(html, /data-score-value/);
});

test('no score at all renders nothing', () => {
  assert.equal(scoreBadgeHTML(null), '');
  assert.equal(scoreBreakdownHTML(undefined), '');
  assert.equal(scoreMovementHTML(null), '');
});

test('each component shows its points and explains itself to pointer and keyboard', () => {
  const html = scoreBreakdownHTML(score);
  for (const c of score.components) {
    assert.ok(html.includes(`${c.label} ${c.points} of ${c.weight}`), c.label);
  }
  const tips = [...html.matchAll(/<button[^>]*data-score-component[^>]*>/g)].map((m) => m[0]);
  assert.equal(tips.length, 4);
  for (const tip of tips) {
    assert.match(tip, /data-bs-toggle="tooltip"/);
    const bs = /data-bs-title="([^"]*)"/.exec(tip)[1];
    const native = / title="([^"]*)"/.exec(tip)[1];
    assert.equal(bs, native);
    assert.ok(bs.length > 0);
  }
  assert.match(html, /Delivery costs the most: 35\.6 of 40 points lost\. Largest contributor: Harbour\./);
});

test('each initiative states how it was counted, with its reason, and names are escaped', () => {
  const html = scoreInitiativesHTML(score);
  assert.match(html, /Late/);
  assert.match(html, /50%/);
  assert.match(html, /Left out/);
  assert.ok(html.includes('Counted late: commits 1 Jul 2027'));
  assert.ok(!html.includes('<img src=x'), 'a name must not become markup');
  assert.ok(html.includes('&lt;img src=x onerror=1&gt;'));
  assert.ok(html.includes('&quot;soon&quot; &amp; early'));
});

test('a team reason is the engine text, or nothing for an unknown team', () => {
  assert.equal(scoreTeamReason(score, 'Atlas'), '60 weeks asked of 23.4 available. 36.6 weeks have no capacity.');
  assert.equal(scoreTeamReason(score, 'Comet'), '');
  assert.equal(scoreTeamReason(null, 'Atlas'), '');
});

test('a movement shows the engine summary and the shift of each component', () => {
  const html = scoreMovementHTML({
    before: 50, after: 62, change: 12,
    summary: 'Plan score 50 → 62 (+12). Capacity +12: Atlas has 36.6 fewer weeks without capacity.',
    components: [{ key: 'delivery', label: 'Delivery', points: 0 }, { key: 'capacity', label: 'Capacity', points: 12 }, { key: 'flow', label: 'Flow', points: -1.5 }],
  });
  assert.match(html, /Plan score 50 → 62 \(\+12\)\./);
  assert.match(html, /Capacity \+12/);
  assert.match(html, /Flow -1\.5/);
  assert.doesNotMatch(html, /Delivery/);
});

test('a history point shows its score with its word', () => {
  assert.match(scoreTrendHTML({ value: 62, word: 'Needs attention' }), /62 · Needs attention/);
  assert.equal(scoreTrendHTML(undefined), '');
  assert.equal(scoreTrendHTML({ value: null }), '');
});

test('two scores differ when the number, a component or the scope moved', () => {
  const copy = JSON.parse(JSON.stringify(score));
  assert.equal(scoreChanged(score, copy), false);
  copy.components[1].points = 22;
  assert.equal(scoreChanged(score, copy), true);
  const fewer = JSON.parse(JSON.stringify(score));
  fewer.scope.counted = 28;
  assert.equal(scoreChanged(score, fewer), true);
  assert.equal(scoreChanged(null, score), false);
});

test('the plan score announcement may open the Dependencies view, and nothing near it', async () => {
  const { safeAnnouncementAction } = await import('../app/js/announcements.js');
  const action = { type: 'route', parent: 'plan-btn', target: 'plan-view-network', route: '?view=plan&planView=network' };
  assert.equal(safeAnnouncementAction(action), true);
  assert.equal(safeAnnouncementAction({ ...action, route: '?view=plan&planView=network&plan=other' }), false);
  assert.equal(safeAnnouncementAction({ ...action, parent: 'help-btn' }), false);
});

test('the badge is a coloured circle with the word under it, and its split on hover or focus', () => {
  const html = scoreBadgeHTML(score, { split: 'plan-score-split' });
  assert.match(html, /<button type="button" class="plan-score-circle [^"]*text-bg-warning[^"]*"/);
  assert.match(html, /aria-controls="plan-score-split" aria-expanded="false"/);
  assert.match(html, /data-bs-title="Delivery 4\.4 of 40 · Capacity 21\.9 of 30 · Flow 5\.7 of 15 · Certainty 7\.5 of 15"/);
  assert.match(html, /aria-label="Plan score 42 of 100, At risk\. Show what it is made of"/);
  assert.ok(html.indexOf('data-score-value') < html.indexOf('data-score-word'), 'the word sits under the number');
  assert.match(html, /<div[^>]*data-score-word>At risk<\/div>/);
});

test('without a panel to open, the circle is not a control', () => {
  const html = scoreBadgeHTML(score);
  assert.doesNotMatch(html, /<button/);
  assert.match(html, /class="plan-score-circle [^"]*text-bg-warning/);
});

test('every team says how it was counted, including teams with no work', async () => {
  const { scoreTeamsHTML } = await import('../app/js/planscore.js');
  const html = scoreTeamsHTML({ teams: [
    { team: 'Atlas', demandWeeks: 60, capacityWeeks: 23.4, reason: '60 weeks asked of 23.4 available (1 track over 26 weeks, less 10% capacity loss). 36.6 weeks have no capacity.' },
    { team: 'Beacon <b>', demandWeeks: 0, capacityWeeks: 23.4, reason: 'No work in this plan. 23.4 weeks unused (1 track over 26 weeks, less 10% capacity loss).' },
  ] });
  assert.match(html, /<details data-score-teams>/);
  assert.match(html, /Beacon &lt;b&gt;/);
  assert.match(html, /No work in this plan\. 23\.4 weeks unused/);
  assert.equal(scoreTeamsHTML({ teams: [] }), '');
});

test('a history point shows its scope beside its score', () => {
  assert.equal(scoreTrendHTML({ value: 62, word: 'Needs attention', scope: { counted: 3, excluded: 0, weeks: 53 } }),
    '62 · Needs attention <span class="hint">(3 initiatives, 53 weeks of work)</span>');
});

test('the plan head can place the score at the right edge, text beside it', () => {
  const html = scoreBadgeHTML(score, { split: 'plan-score-split', align: 'end' });
  assert.match(html, /class="d-flex justify-content-end align-items-center gap-3 mb-2" data-score-badge/);
  assert.match(html, /<div class="text-end">/);
  assert.ok(html.indexOf('data-score-scope') < html.indexOf('data-score-circle'), 'reading order matches the order on screen');
  const left = scoreBadgeHTML(score, { split: 'plan-score-split' });
  assert.ok(left.indexOf('data-score-circle') < left.indexOf('data-score-scope'));
  assert.doesNotMatch(left, /justify-content-end/);
});

test('a change in what is left out counts as a change', () => {
  assert.equal(scoreChanged(score, { ...score, scope: { ...score.scope, excluded: 2 } }), true);
  assert.equal(scoreChanged(score, { ...score, value: 43 }), true);
  assert.equal(scoreChanged(score, { ...score }), false);
});

test('each component shows its own reason', () => {
  const html = scoreBreakdownHTML(score);
  for (const c of score.components) {
    const button = html.split('<button').find((part) => part.includes(`data-score-component="${c.key}"`));
    assert.ok(button.includes(`data-bs-title="${c.reason.replace(/&/g, '&amp;')}"`), c.key);
  }
});
