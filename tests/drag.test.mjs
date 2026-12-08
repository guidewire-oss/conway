import test from 'node:test';
import assert from 'node:assert/strict';
import { attachDrag, timelineEditFor } from '../app/js/drag.js';
import { podLanesHTML, podLensHTML, portfolioTimelineHTML, releasePlacementEdit, timelineEditsFromRows, timelineInspectorHTML } from '../app/js/timeline.js';

// Spec 008 S4: edge-resize and the drag data contract. These specs stub the
// minimum DOM surface attachDrag touches — a bar-shaped element with a
// bounding rect and captured pointer listeners — because node:test has no
// browser. weekWidth/rowHeight fall back to 12px/week and 22px/row with no
// .tl-track/.tl-lane present, which is what these stubs exercise.

const makeBar = (ds) => {
  const listeners = {};
  return {
    dataset: { ...ds },
    style: {},
    listeners,
    addEventListener: (n, fn) => { listeners[n] = fn; },
    setPointerCapture: () => {},
    getBoundingClientRect: () => ({ left: 0, top: 0, width: 120, height: 22 }),
  };
};

const makeRoot = (bars) => {
  const bySel = {
    '.tl-bar': bars,
    '.tl-track': null, // weekWidth falls back to WEEK_PX_HINT (12px/week)
    '.tl-lane': null,  // rowHeight falls back to 22px/row
  };
  return {
    dataset: {},
    querySelector: (sel) => (sel in bySel ? bySel[sel] : null),
    querySelectorAll: (sel) => bySel[sel] || [],
  };
};

// drag runs one gesture on one bar: pointerdown at (x0,y0), pointerup at (x1,y1).
async function drag(bar, x0, y0, x1, y1) {
  bar.listeners.pointerdown({ button: 0, pointerType: 'mouse', pointerId: 1, clientX: x0, clientY: y0, preventDefault: () => {} });
  await bar.listeners.pointerup({ clientX: x1, clientY: y1 });
}

test('a body drag pins the start week (the pre-S4 contract still holds)', async () => {
  const bar = makeBar({ initiative: 'Big', pod: 'P', startWeek: '2', estimate: '10', lanes: '1', lane: '0' });
  const pins = [];
  attachDrag(makeRoot([bar]), {
    onPin: (i, p, e) => pins.push([i, p, e]),
    onResize: () => {},
  });
  await drag(bar, 60, 5, 73, 27); // dx=13 -> +1 week, dy=22 -> +1 lane
  assert.equal(pins.length, 1);
  assert.deepEqual(pins[0].slice(0, 2), ['Big', 'P']);
  assert.equal(pins[0][2].startWeek, 3, 'start moves by the dragged weeks');
  assert.equal(pins[0][2].laneDelta, 1, 'lane moves by the dragged rows');
  assert.equal(pins[0][2].effort, undefined, 'a move never edits the estimate');
});

test('a track change that cannot move the start places no week', async () => {
  const bar = makeBar({ initiative: 'Big', pod: 'P', startWeek: '0', estimate: '10', lanes: '1', lane: '0' });
  const pins = [];
  attachDrag(makeRoot([bar]), { onPin: (i, p, e) => pins.push(e), onResize: () => {} });
  await drag(bar, 60, 5, 47, 27); // dx=-13 -> one week left of week 0, dy=22 -> +1 lane
  assert.equal(pins.length, 1);
  assert.equal(pins[0].laneDelta, 1, 'the track still changes');
  assert.equal(pins[0].startWeek, null, 'week 0 was not asked for, so it is not placed');
});

test('dragging a later phase preserves the initial phase lane as the pin origin', async () => {
  const bar = makeBar({ initiative: 'Growth', pod: 'Atlas', startWeek: '2', lane: '0', laneOrigin: '3' });
  let pin;
  attachDrag(makeRoot([bar]), {
    onPin: (initiative, pod, edit, origin) => { pin = { initiative, pod, edit, origin }; },
  });
  await drag(bar, 60, 27, 60, 5);
  assert.equal(pin.edit.laneDelta, -1);
  assert.equal(pin.origin.lane, 3);
  assert.equal(pin.origin.lane + pin.edit.laneDelta, 2, 'move up one from the initial phase lane');
});

test('a left resize clamped at week zero preserves the original finish', async () => {
  const bar = makeBar({ initiative: 'Alpha', pod: 'Atlas', startWeek: '2', estimate: '10', lanes: '1' });
  let edit;
  attachDrag(makeRoot([bar]), { lossFactor: 1, onPin: (_i, _p, value) => { edit = value; }, onResize() {} });
  await drag(bar, 2, 5, -58, 5);
  assert.equal(edit.startWeek, 0);
  assert.equal(edit.effort, 12);
  assert.equal(edit.startWeek + edit.effort, 12);
});

// Decision 4 math: the engine's forward direction is
// duration = effort / ((1-loss) x lanes), so the inverse is
// deffort = dduration x lanes x (1-loss). The loss comes from the plan.
test('a right-edge drag resizes the estimate by lanes x lossFactor', async () => {
  const bar = makeBar({ initiative: 'Big', pod: 'P', startWeek: '2', estimate: '10', lanes: '2' });
  const resizes = [];
  attachDrag(makeRoot([bar]), {
    lossFactor: 0.8, // a plan with 20% capacity loss
    onPin: () => assert.fail('resize must not pin'),
    onResize: (i, p, w) => resizes.push([i, p, w]),
  });
  // dx = 50px -> weekDelta 4 (12px/week): deffort = 4 x 2 x 0.8 = 6.4 -> 6
  await drag(bar, 116, 5, 166, 5);
  assert.deepEqual(resizes, [['Big', 'P', 16]]);
});

test('a right-edge drag uses the default 0.9 loss when the plan says nothing', async () => {
  const bar = makeBar({ initiative: 'Big', pod: 'P', startWeek: '2', estimate: '10', lanes: '2' });
  const resizes = [];
  attachDrag(makeRoot([bar]), {
    onPin: () => {},
    onResize: (i, p, w) => resizes.push(w),
  });
  // weekDelta 4: 4 x 2 x 0.9 = 7.2 -> 7
  await drag(bar, 116, 5, 166, 5);
  assert.deepEqual(resizes, [17]);
});

test('a right-edge shrink refuses to go below one week', async () => {
  const bar = makeBar({ initiative: 'Big', pod: 'P', startWeek: '2', estimate: '2', lanes: '2' });
  let fired = 0;
  attachDrag(makeRoot([bar]), {
    onPin: () => { fired++; },
    onResize: () => { fired++; },
  });
  // weekDelta -3: -3 x 2 x 0.9 = -5.4 -> -5; 2 - 5 < 1 -> refused, nothing sent
  await drag(bar, 116, 5, 80, 5);
  assert.equal(fired, 0);
});

test('a left-edge drag moves the start and shrinks the effort so the finish anchors', async () => {
  const bar = makeBar({ initiative: 'Big', pod: 'P', startWeek: '2', estimate: '10', lanes: '1' });
  const pins = [];
  attachDrag(makeRoot([bar]), {
    onPin: (i, p, e) => pins.push([i, p, e]),
    onResize: () => assert.fail('resize-w goes through onPin with an effort'),
  });
  // dx=25 -> weekDelta 2 (later start): effort 10 - round(2 x 1 x 0.9) = 8
  await drag(bar, 2, 5, 27, 5);
  assert.equal(pins.length, 1);
  assert.equal(pins[0][2].startWeek, 4, 'left edge drags the start');
  assert.equal(pins[0][2].effort, 8, 'the estimate shrinks so the finish holds');
  assert.equal(pins[0][2].laneDelta, 0, 'a horizontal resize never changes lanes');
});

test('a left-edge drag that would shrink below one week is refused', async () => {
  const bar = makeBar({ initiative: 'Big', pod: 'P', startWeek: '8', estimate: '2', lanes: '1' });
  let fired = 0;
  attachDrag(makeRoot([bar]), {
    onPin: () => { fired++; },
    onResize: () => { fired++; },
  });
  // weekDelta 3: effort 2 - round(3 x 1 x 0.9) = 2 - 3 < 1 -> refused
  await drag(bar, 2, 5, 38, 5);
  assert.equal(fired, 0);
});

test('a click (no movement) dispatches nothing', async () => {
  const bar = makeBar({ initiative: 'Big', pod: 'P', startWeek: '2', estimate: '10', lanes: '1' });
  let fired = 0;
  attachDrag(makeRoot([bar]), {
    onPin: () => { fired++; },
    onResize: () => { fired++; },
  });
  await drag(bar, 60, 5, 62, 7); // dx=2, dy=2 — under the 3px threshold
  assert.equal(fired, 0);
});

test('a click leaves the bar\'s rendered width intact', async () => {
  // Regression: release() reset the drag preview with style.width = '',
  // wiping the % width barHTML rendered — an absolutely positioned bar then
  // shrank to shrink-to-fit (its label width) on every mere click.
  const bar = makeBar({ initiative: 'Big', pod: 'P', startWeek: '2', estimate: '10', lanes: '1' });
  bar.style.width = '47.87%';
  attachDrag(makeRoot([bar]), { onPin: () => {}, onResize: () => {} });
  await drag(bar, 60, 5, 61, 5); // a click
  assert.equal(bar.style.width, '47.87%', 'the rendered width survives a click');
});

test('a pointercancel restores the rendered width', async () => {
  const bar = makeBar({ initiative: 'Big', pod: 'P', startWeek: '2', estimate: '10', lanes: '2' });
  bar.style.width = '47.87%';
  attachDrag(makeRoot([bar]), { onPin: () => {}, onResize: () => {} });
  bar.listeners.pointerdown({ button: 0, pointerType: 'mouse', pointerId: 1, clientX: 116, clientY: 5, preventDefault: () => {} });
  bar.style.width = '500px'; // the resize preview wrote a px width
  bar.listeners.pointercancel();
  assert.equal(bar.style.width, '47.87%', 'cancel restores the rendered width, not a wipe');
});

test('a resize drag restores the original width on release', async () => {
  const bar = makeBar({ initiative: 'Big', pod: 'P', startWeek: '2', estimate: '10', lanes: '2' });
  bar.style.width = '47.87%';
  attachDrag(makeRoot([bar]), { onPin: () => {}, onResize: () => {} });
  await drag(bar, 116, 5, 129, 5);
  assert.equal(bar.style.width, '47.87%', 'the preview\'s px width is undone; the render owns the width');
});

test('an edge gesture with no horizontal movement dispatches nothing', async () => {
  const bar = makeBar({ initiative: 'Big', pod: 'P', startWeek: '2', estimate: '10', lanes: '1' });
  let fired = 0;
  attachDrag(makeRoot([bar]), {
    onPin: () => { fired++; },
    onResize: () => { fired++; },
  });
  await drag(bar, 116, 5, 118, 25); // dx=2 (a click's worth), dy=20 — no weeks
  assert.equal(fired, 0, 'a mostly-vertical edge gesture is not an edit');
});

test('the left edge of a week-0 bar is a move, not a resize-w', async () => {
  const bar = makeBar({ initiative: 'Big', pod: 'P', startWeek: '0', estimate: '10', lanes: '1' });
  const pins = [];
  attachDrag(makeRoot([bar]), {
    onPin: (i, p, e) => pins.push([i, p, e]),
    onResize: () => {},
  });
  await drag(bar, 2, 5, 15, 5); // x=2, but the start cannot move earlier
  assert.equal(pins.length, 1);
  assert.equal(pins[0][2].startWeek, 1, 'acts as a body move off week 0');
  assert.equal(pins[0][2].effort, undefined, 'a move never edits the estimate');
});

test('a bar without data-estimate (in-flight) falls through to a move', async () => {
  const bar = makeBar({ initiative: 'Big', pod: 'P', startWeek: '2', lanes: '2' });
  const pins = [];
  attachDrag(makeRoot([bar]), {
    onPin: (i, p, e) => pins.push([i, p, e]),
    onResize: () => assert.fail('no estimate on the bar means no resize'),
  });
  await drag(bar, 116, 5, 129, 5);
  assert.equal(pins.length, 1);
  assert.equal(pins[0][2].effort, undefined, 'in-flight bars are moved, not resized');
});

test('bars carry the estimate and lanes for the resize gesture', () => {
  const ps = { pod: 'P', tracks: 2, slices: [{
    initiative: 'Big', pod: 'P', startWeek: 3, finishWeek: 9, lanesUsed: 2,
    remainingWeeks: 6, latestStartWeek: 5, slackWeeks: 2,
  }] };
  const html = podLanesHTML(ps, { horizonWeeks: 26 });
  assert.match(html, /data-estimate="6"/, 'duration is the fallback');
  assert.match(html, /data-lanes="2"/);
});

test('the estimate attribute prefers the plan initiative effort over the duration', () => {
  const ps = { pod: 'P', tracks: 2, slices: [{
    initiative: 'Big', pod: 'P', startWeek: 3, finishWeek: 9, lanesUsed: 2,
    remainingWeeks: 6, latestStartWeek: 5, slackWeeks: 2,
  }] };
  // Spec 008 S4: estimateEdits is pod -> ABSOLUTE effort weeks; the slice's
  // remainingWeeks is the post-division duration. A 5-lane slice must not
  // PATCH its duration as if it were effort.
  const html = podLanesHTML(ps, {
    horizonWeeks: 26,
    planInitiatives: [{ name: 'Big', work: { P: { weeks: 200 } } }],
  });
  assert.match(html, /data-estimate="200"/);
});

test('in-flight initiatives carry no estimate attribute', () => {
  const ps = { pod: 'P', tracks: 2, slices: [{
    initiative: 'Big', pod: 'P', startWeek: 3, finishWeek: 9, lanesUsed: 2,
    remainingWeeks: 6, latestStartWeek: 5, slackWeeks: 2,
  }] };
  const html = podLanesHTML(ps, {
    horizonWeeks: 26,
    planInitiatives: [{ name: 'Big', inFlight: true, work: { P: { weeks: 200 } } }],
  });
  assert.ok(!/data-estimate=/.test(html), 'the resize gesture is withheld');
  assert.match(html, /data-lanes="2"/, 'lane geometry still present');
});

test('drag previews name the pending start and lane before any save, then clear on release', async () => {
  const bar = makeBar({ initiative: 'Alpha', pod: 'Atlas', startWeek: '2', lane: '0', estimate: '10', lanes: '1' });
  const previews = [], pins = [];
  attachDrag(makeRoot([bar]), { onPreview: message => previews.push(message), onPin: (_i,_p,edit) => pins.push(edit) });
  bar.listeners.pointerdown({ button: 0, pointerType: 'mouse', pointerId: 1, clientX: 60, clientY: 5, preventDefault() {} });
  bar.listeners.pointermove({ clientX: 73, clientY: 27 });
  assert.match(previews.at(-1), /Start week 2 → 3; lane 1 → 2/);
  assert.match(previews.at(-1), /Release to save the working plan/);
  assert.equal(pins.length, 0, 'preview does not write');
  await bar.listeners.pointerup({ clientX: 73, clientY: 27 });
  assert.equal(previews.at(-1), '');
  assert.equal(pins[0].startWeek, 3);
  assert.equal(pins[0].laneDelta, 1);
});

test('resize preview uses the same team loss and effort rounding as the released edit', async () => {
  const bar = makeBar({ initiative: 'Alpha', pod: 'Atlas', startWeek: '2', estimate: '8', lanes: '2', loss: '30' });
  const previews = [], resizes = [];
  attachDrag(makeRoot([bar]), { onPreview: message => previews.push(message), onPin() {}, onResize: (_i,_p,weeks) => resizes.push(weeks) });
  bar.listeners.pointerdown({ button: 0, pointerType: 'mouse', pointerId: 1, clientX: 116, clientY: 5, preventDefault() {} });
  bar.listeners.pointermove({ clientX: 140, clientY: 5 });
  assert.match(previews.at(-1), /Estimate 8 → 11 weeks/);
  assert.equal(resizes.length, 0);
  await bar.listeners.pointerup({ clientX: 140, clientY: 5 });
  assert.deepEqual(resizes, [11]);
  assert.equal(previews.at(-1), '');
});

test('a cancelled or invalid preview never saves and an in-flight left edge previews a move', async () => {
  const bar = makeBar({ initiative: 'Alpha', pod: 'Atlas', startWeek: '2', lanes: '2' });
  const previews = [], pins = [];
  attachDrag(makeRoot([bar]), { onPreview: message => previews.push(message), onPin: (_i,_p,edit) => pins.push(edit) });
  bar.listeners.pointerdown({ button: 0, pointerType: 'mouse', pointerId: 1, clientX: 2, clientY: 5, preventDefault() {} });
  bar.listeners.pointermove({ clientX: 14, clientY: 5 });
  assert.match(previews.at(-1), /Start week 2 → 3/);
  bar.listeners.pointercancel();
  assert.equal(previews.at(-1), '');
  assert.equal(pins.length, 0);

  const resize = makeBar({ initiative: 'Alpha', pod: 'Atlas', startWeek: '2', estimate: '2', lanes: '2' });
  attachDrag(makeRoot([resize]), { onPreview: message => previews.push(message), onPin: () => assert.fail('invalid resize must not pin'), onResize: () => assert.fail('invalid resize must not save') });
  resize.listeners.pointerdown({ button: 0, pointerType: 'mouse', pointerId: 1, clientX: 116, clientY: 5, preventDefault() {} });
  resize.listeners.pointermove({ clientX: 80, clientY: 5 });
  assert.match(previews.at(-1), /cannot be shorter than one week on the timeline/);
  await resize.listeners.pointerup({ clientX: 80, clientY: 5 });
  assert.match(previews.at(-1), /cannot be shorter than one week on the timeline\. Nothing was changed\.$/, 'the reason stays after release');
});

// specs/036-direct-plan-editing.md:212: while the pointer rests on a new
// whole-week position, the drag asks what releasing there would do.
const tick = (ms = 0) => new Promise((resolve) => setTimeout(resolve, ms));
const down = (bar, x, y) => bar.listeners.pointerdown({ button: 0, pointerType: 'mouse', pointerId: 1, clientX: x, clientY: y, preventDefault: () => {} });
const move = (bar, x, y) => bar.listeners.pointermove({ clientX: x, clientY: y });

test('a resting drag asks for the effect of the edit release would save', async () => {
  const bar = makeBar({ initiative: 'Big', pod: 'P', startWeek: '2', estimate: '10', lanes: '1' });
  const probes = [], notes = [], pins = [];
  attachDrag(makeRoot([bar]), {
    onPin: (i, p, e, origin) => pins.push({ ...e, lane: origin.lane }),
    onResize: () => {},
    onPreview: (text) => notes.push(text),
    onProbe: async (i, p, gesture) => { probes.push(gesture); return 'Moves 2 other slices on 1 team.'; },
    probeDelay: 5,
  });
  down(bar, 60, 5);
  move(bar, 84, 5); // +2 weeks
  await tick(20);
  assert.deepEqual(probes, [{ kind: 'pin', lane: 0, laneDelta: 0, startWeek: 4 }]);
  assert.match(notes.at(-1), /Start week 2 → 4.*Moves 2 other slices on 1 team\.$/);
  move(bar, 85, 5); // same whole-week position: the answer stays, nothing is asked again
  assert.match(notes.at(-1), /Moves 2 other slices on 1 team\.$/);
  await tick(20);
  assert.equal(probes.length, 1);
  await bar.listeners.pointerup({ clientX: 85, clientY: 5 });
  assert.deepEqual(pins, [{ startWeek: 4, laneDelta: 0, lane: 0 }], 'release saves the edit that was asked about');
  assert.equal(notes.at(-1), '', 'release clears the preview');
});

test('a sweep asks once, for the position the pointer rests on', async () => {
  const bar = makeBar({ initiative: 'Big', pod: 'P', startWeek: '2', estimate: '10', lanes: '1' });
  const probes = [];
  attachDrag(makeRoot([bar]), {
    onPin: () => {}, onResize: () => {}, onPreview: () => {},
    onProbe: async (i, p, gesture) => { probes.push(gesture.startWeek); return ''; },
    probeDelay: 15,
  });
  down(bar, 60, 5);
  move(bar, 72, 5);
  move(bar, 84, 5);
  move(bar, 96, 5);
  await tick(40);
  assert.deepEqual(probes, [5]);
});

test('an answer for a position the pointer has left is dropped', async () => {
  const bar = makeBar({ initiative: 'Big', pod: 'P', startWeek: '2', estimate: '10', lanes: '1' });
  const notes = [];
  let answer;
  attachDrag(makeRoot([bar]), {
    onPin: () => {}, onResize: () => {},
    onPreview: (text) => notes.push(text),
    onProbe: () => new Promise((resolve) => { answer = resolve; }),
    probeDelay: 1,
  });
  down(bar, 60, 5);
  move(bar, 72, 5);
  await tick(10);
  move(bar, 96, 5); // moved on before the first answer arrived
  answer('Moves 9 other slices on 4 teams.');
  await tick(5);
  assert.ok(notes.every((text) => !text.includes('Moves 9')), 'the stale answer never shows');
});

test('releasing before the pointer rests asks nothing', async () => {
  const bar = makeBar({ initiative: 'Big', pod: 'P', startWeek: '2', estimate: '10', lanes: '1' });
  const probes = [];
  attachDrag(makeRoot([bar]), {
    onPin: () => {}, onResize: () => {}, onPreview: () => {},
    onProbe: async () => { probes.push(1); return ''; },
    probeDelay: 10,
  });
  down(bar, 60, 5);
  move(bar, 84, 5);
  await bar.listeners.pointerup({ clientX: 84, clientY: 5 });
  await tick(30);
  assert.equal(probes.length, 0);
});

test('a right-edge rest asks about the resize, not a move', async () => {
  const bar = makeBar({ initiative: 'Big', pod: 'P', startWeek: '2', estimate: '10', lanes: '2' });
  const probes = [];
  attachDrag(makeRoot([bar]), {
    onPin: () => {}, onResize: () => {}, onPreview: () => {},
    onProbe: async (i, p, gesture) => { probes.push(gesture); return ''; },
    probeDelay: 1, lossFactor: 1,
  });
  down(bar, 118, 5);
  move(bar, 142, 5); // +2 weeks on 2 lanes
  await tick(10);
  assert.deepEqual(probes, [{ kind: 'resize', effort: 14 }]);
});

test('a gesture becomes the edit and the slice it is about', () => {
  const it = { name: 'Big', pinnedStarts: { Q: 1 }, pinnedLanes: { Q: 0 } };
  assert.deepEqual(timelineEditFor(it, 'P', { kind: 'pin', startWeek: 4, laneDelta: 0, lane: 1 }), {
    edit: { name: 'Big', pinnedStarts: { Q: 1, P: 4 } }, focus: { pod: 'P', startWeek: 4 },
  });
  assert.deepEqual(timelineEditFor(it, 'P', { kind: 'pin', startWeek: null, laneDelta: -3, lane: 1 }), {
    edit: { name: 'Big', pinnedLanes: { Q: 0, P: 0 } }, focus: { pod: 'P' },
  }, 'a lane-only drag asks for no week and floors the offset at the first track');
  assert.deepEqual(timelineEditFor(it, 'P', { kind: 'pin', startWeek: 3, laneDelta: 0, effort: 0.04, lane: 0 }), {
    edit: { name: 'Big', pinnedStarts: { Q: 1, P: 3 }, estimateEdits: { P: 0.1 } }, focus: { pod: 'P', startWeek: 3 },
  }, 'a left-edge resize moves the start and never drops below the smallest estimate');
  assert.deepEqual(timelineEditFor(it, 'P', { kind: 'resize', effort: 14 }), {
    edit: { name: 'Big', estimateEdits: { P: 14 } }, focus: { pod: 'P' },
  });
});

// Spec 036 Story 1: the edges read as handles before anything is dragged, and
// a bar in the By initiative view edits the same slice the By team view does.
test('pointing at an edge marks it as a handle; leaving clears the mark', () => {
  const bar = makeBar({ initiative: 'Big', pod: 'P', startWeek: '2', estimate: '10', lanes: '1' });
  attachDrag(makeRoot([bar]), { onPin: () => {}, onResize: () => {} });
  bar.listeners.pointermove({ clientX: 117, clientY: 5 });
  assert.equal(bar.dataset.edge, 'end');
  assert.equal(bar.style.cursor, 'ew-resize');
  bar.listeners.pointermove({ clientX: 3, clientY: 5 });
  assert.equal(bar.dataset.edge, 'start');
  bar.listeners.pointermove({ clientX: 60, clientY: 5 });
  assert.equal(bar.dataset.edge, undefined);
  assert.equal(bar.style.cursor, 'grab');
  bar.listeners.pointermove({ clientX: 117, clientY: 5 });
  bar.listeners.pointerleave({});
  assert.equal(bar.dataset.edge, undefined);
});

test('a bar that cannot be resized offers no edge handle', () => {
  const bar = makeBar({ initiative: 'Running', pod: 'P', startWeek: '2' });
  attachDrag(makeRoot([bar]), { onPin: () => {}, onResize: () => {} });
  bar.listeners.pointermove({ clientX: 117, clientY: 5 });
  assert.equal(bar.dataset.edge, undefined);
  assert.equal(bar.style.cursor, 'grab');
});

test('a bar with no track moves in time only, however far it is dragged down', async () => {
  const bar = makeBar({ initiative: 'Big', pod: 'P', startWeek: '2', estimate: '10', lanes: '1' });
  const pins = [];
  const notes = [];
  attachDrag(makeRoot([bar]), { onPin: (i, p, e) => pins.push(e), onResize: () => {}, onPreview: (m) => notes.push(m) });
  bar.listeners.pointerdown({ button: 0, pointerType: 'mouse', pointerId: 1, clientX: 60, clientY: 5, preventDefault: () => {} });
  bar.listeners.pointermove({ clientX: 84, clientY: 49 });
  assert.match(notes.at(-1), /Start week 2 → 4\./);
  assert.doesNotMatch(notes.at(-1), /lane/);
  await bar.listeners.pointerup({ clientX: 84, clientY: 49 });
  assert.deepEqual(pins, [{ startWeek: 4, laneDelta: 0 }]);
});

test('a purely vertical drag on a bar with no track saves nothing', async () => {
  const bar = makeBar({ initiative: 'Big', pod: 'P', startWeek: '2', estimate: '10', lanes: '1' });
  const pins = [];
  attachDrag(makeRoot([bar]), { onPin: (i, p, e) => pins.push(e), onResize: () => {} });
  await drag(bar, 60, 5, 60, 60);
  assert.deepEqual(pins, []);
});

const editSched = {
  horizonWeeks: 26,
  podWeeks: [{ pod: 'Atlas', lossPct: 30 }, { pod: 'Beacon', lossPct: 10 }],
  initiatives: [
    { name: 'Solo', proposedRank: 1, startWeek: 2, rawFinishWeek: 6, commitWeek: 7, bufferWeeks: 1,
      slices: [{ pod: 'Atlas', startWeek: 2, finishWeek: 6, remainingWeeks: 4, lanesUsed: 1 }] },
    { name: 'Pair', proposedRank: 2, startWeek: 0, rawFinishWeek: 9, commitWeek: 10, bufferWeeks: 1,
      slices: [{ pod: 'Atlas', startWeek: 6, finishWeek: 9, remainingWeeks: 3 }, { pod: 'Beacon', startWeek: 0, finishWeek: 5, remainingWeeks: 5 }] },
  ],
};
const editPlan = [
  { name: 'Solo', work: { Atlas: { weeks: 3 } } },
  { name: 'Pair', work: { Atlas: { weeks: 2 }, Beacon: { weeks: 5 } } },
];

test('By initiative: a one-team initiative is edited on its own bar', () => {
  const html = portfolioTimelineHTML(editSched, { planInitiatives: editPlan });
  assert.match(html, /data-initiative="Solo" data-pod="Atlas" data-start-week="2" data-estimate="3" data-lanes="1" data-loss="30"/);
  assert.doesNotMatch(html, /data-lane=/, 'no track to move between in this view');
});

test('By initiative: a several-team bar opens the team rows, whose bars are edited', () => {
  const closed = portfolioTimelineHTML(editSched, { planInitiatives: editPlan });
  assert.match(closed, /data-expand-init="Pair"/);
  assert.doesNotMatch(closed, /data-initiative="Pair"/);
  const open = portfolioTimelineHTML(editSched, { planInitiatives: editPlan, expand: 'Pair' });
  assert.match(open, /data-initiative="Pair" data-pod="Atlas" data-start-week="6" data-estimate="2"/);
  assert.match(open, /data-initiative="Pair" data-pod="Beacon" data-start-week="0" data-estimate="5"[^>]*data-loss="10"/);
});

test('By initiative: work in flight keeps the move and loses the resize', () => {
  const html = portfolioTimelineHTML(editSched, { planInitiatives: [{ ...editPlan[0], inFlight: true }, editPlan[1]] });
  assert.match(html, /data-initiative="Solo" data-pod="Atlas" data-start-week="2" data-lanes/);
});

test('By initiative: without the plan at hand the bars stay read-only', () => {
  const html = portfolioTimelineHTML(editSched, {});
  assert.doesNotMatch(html, /data-initiative=|data-expand-init=/);
});

// The two views must say the same thing about the same slice (spec 036).
const placedPlan = [
  { name: 'Solo', work: { Atlas: { weeks: 3 } }, pinnedStarts: { Atlas: 2 } },
  { name: 'Pair', work: { Atlas: { weeks: 2 }, Beacon: { weeks: 5 } }, pinnedStarts: { Atlas: 4 } },
];
const teamSched = { ...editSched, podWeeks: [
  { pod: 'Atlas', tracks: 1, lossPct: 30, weeks: [], slices: [
    { initiative: 'Solo', pod: 'Atlas', startWeek: 2, finishWeek: 6, remainingWeeks: 4, lanesUsed: 1 },
    { initiative: 'Pair', pod: 'Atlas', startWeek: 6, finishWeek: 9, remainingWeeks: 3 }] },
  { pod: 'Beacon', tracks: 1, lossPct: 10, weeks: [], slices: [{ initiative: 'Pair', pod: 'Beacon', startWeek: 0, finishWeek: 5, remainingWeeks: 5 }] },
] };
const sliceAttrs = (html) => Object.fromEntries([...html.matchAll(/<div class="tl-bar[^>]*data-initiative="[^>]*>/g)].map(([tag]) => {
  const attr = (name) => tag.match(new RegExp(` data-${name}="([^"]*)"`))?.[1] ?? '';
  return [`${attr('initiative')}|${attr('pod')}`, ['start-week', 'estimate', 'lanes', 'loss', 'placed'].map(attr).join(',')];
}));

test('both views give every slice the same start, estimate, loss and hand-placed mark', () => {
  const byInitiative = { ...sliceAttrs(portfolioTimelineHTML(teamSched, { planInitiatives: placedPlan, expand: 'Pair' })) };
  const byTeam = sliceAttrs(podLensHTML(teamSched, { planInitiatives: placedPlan }));
  assert.deepEqual(Object.keys(byTeam).sort(), ['Pair|Atlas', 'Pair|Beacon', 'Solo|Atlas']);
  assert.deepEqual(byInitiative, byTeam);
  assert.equal(byTeam['Solo|Atlas'], '2,3,1,30,2');
  assert.equal(byTeam['Pair|Beacon'], '0,5,1,10,', 'work nobody placed carries no mark');
});

test('a hand-placed slice is marked in text, and says so when it could not land where asked', () => {
  for (const html of [portfolioTimelineHTML(teamSched, { planInitiatives: placedPlan, expand: 'Pair' }), podLensHTML(teamSched, { planInitiatives: placedPlan })]) {
    assert.match(html, /title="[^"]*placed by hand at week 2 · [^"]*"[^>]*data-initiative="Solo"[^>]*>⌖ /);
    assert.match(html, /title="[^"]*placed by hand at week 4; starts in week 6 · [^"]*"[^>]*data-initiative="Pair" data-pod="Atlas"/);
    assert.match(html, /⌖ was placed by hand/);
  }
});

test('the inspector places only the rows the planner changed', () => {
  const pi = { name: 'Pair', work: { Atlas: { weeks: 2 }, Beacon: { weeks: 5 } }, pinnedStarts: { Atlas: 4 } };
  const rows = [
    { pod: 'Atlas', shownStart: '6', shownLane: '1', startWeek: '6', lane: '1', estimateWeeks: '2' },
    { pod: 'Beacon', shownStart: '0', shownLane: '1', startWeek: '3', lane: '1', estimateWeeks: '5' },
  ];
  const edit = timelineEditsFromRows(pi, rows);
  assert.deepEqual(edit.pinnedStarts, { Atlas: 4, Beacon: 3 }, 'the untouched row keeps the week it was given, not the week it landed on');
  assert.deepEqual(edit.pinnedLanes, {});
  const untouched = timelineEditsFromRows({ ...pi, pinnedStarts: {} }, rows.map((r) => ({ ...r, startWeek: r.shownStart })));
  assert.deepEqual(untouched.pinnedStarts, {}, 'applying without a change places nothing');
});

test('releasing a placement drops that team\'s week and lane and keeps the others', () => {
  const pi = { name: 'Pair', work: { Atlas: { weeks: 2 }, Beacon: { weeks: 5 } }, pinnedStarts: { Atlas: 4, Beacon: 1 }, pinnedLanes: { Atlas: 1 } };
  assert.deepEqual(releasePlacementEdit(pi, 'Atlas'), { name: 'Pair', pinnedStarts: { Beacon: 1 }, pinnedLanes: {} });
  assert.deepEqual(releasePlacementEdit({ name: 'Bare' }, 'Atlas'), { name: 'Bare', pinnedStarts: {}, pinnedLanes: {} });
});

test('the details panel offers release only for work placed by hand', () => {
  const html = timelineInspectorHTML(teamSched.initiatives[1], teamSched, { planInitiatives: placedPlan });
  assert.match(html, /data-release-pod="Atlas"[^>]*>Let the schedule place it</);
  assert.doesNotMatch(html, /data-release-pod="Beacon"/);
  const running = timelineInspectorHTML(teamSched.initiatives[1], teamSched, { planInitiatives: [placedPlan[0], { ...placedPlan[1], inFlight: true }] });
  assert.doesNotMatch(running, /data-release-pod/);
});

// A one-week estimate draws two weeks once capacity loss is applied. The
// handle must still take it down to one drawn week instead of snapping back.
test('the end handle shrinks a two-week bar with a one-week estimate to one drawn week', async () => {
  const bar = makeBar({ initiative: 'Short', pod: 'P', startWeek: '3', estimate: '1', lanes: '1', loss: '10', weeks: '2' });
  const saved = [], notes = [];
  attachDrag(makeRoot([bar]), { onPin: () => {}, onResize: (i, p, effort) => saved.push(effort), onPreview: (m) => notes.push(m) });
  bar.listeners.pointerdown({ button: 0, pointerType: 'mouse', pointerId: 1, clientX: 117, clientY: 5, preventDefault: () => {} });
  bar.listeners.pointermove({ clientX: 105, clientY: 5 });
  assert.match(notes.at(-1), /Estimate 1 → 0\.9 weeks/);
  await bar.listeners.pointerup({ clientX: 105, clientY: 5 });
  assert.deepEqual(saved, [0.9]);
  assert.deepEqual(timelineEditFor({ name: 'Short' }, 'P', { kind: 'resize', effort: 0.9 }).edit.estimateEdits, { P: 0.9 });
});

test('a bar already one week long refuses to shrink and keeps saying why', async () => {
  const bar = makeBar({ initiative: 'Short', pod: 'P', startWeek: '3', estimate: '0.9', lanes: '1', loss: '10', weeks: '1' });
  const notes = [];
  attachDrag(makeRoot([bar]), { onPin: () => assert.fail('must not save'), onResize: () => assert.fail('must not save'), onPreview: (m) => notes.push(m) });
  await drag(bar, 117, 5, 93, 5);
  assert.equal(notes.at(-1), 'Short · P cannot be shorter than one week on the timeline. Nothing was changed.');
});

test('shrinking past the bar\'s own start is refused, not rounded to one week', async () => {
  const bar = makeBar({ initiative: 'Short', pod: 'P', startWeek: '3', estimate: '1', lanes: '1', loss: '10', weeks: '2' });
  attachDrag(makeRoot([bar]), { onPin: () => assert.fail('must not save'), onResize: () => assert.fail('must not save') });
  await drag(bar, 117, 5, 81, 5); // three weeks left on a two-week bar
});

// Every drag that changes nothing says why, and keeps saying it after release.
test('dragging work that starts in week 0 earlier is refused with the reason', async () => {
  const bar = makeBar({ initiative: 'First', pod: 'P', startWeek: '0', estimate: '4', lanes: '1', lane: '0' });
  const notes = [];
  attachDrag(makeRoot([bar]), { onPin: () => assert.fail('must not save'), onResize: () => {}, onPreview: (m) => notes.push(m) });
  await drag(bar, 60, 5, 24, 5);
  assert.equal(notes.at(-1), 'First · P already starts in week 0, the first week of the plan, and cannot start earlier. Nothing was changed.');
});

test('dragging a bar with no track up or down says where tracks are chosen', async () => {
  const bar = makeBar({ initiative: 'Big', pod: 'P', startWeek: '2', estimate: '10', lanes: '1' });
  const notes = [];
  attachDrag(makeRoot([bar]), { onPin: () => assert.fail('must not save'), onResize: () => {}, onPreview: (m) => notes.push(m) });
  await drag(bar, 60, 5, 60, 60);
  assert.equal(notes.at(-1), 'Big · P moves in time only in this view. Choose its track in the By team view. Nothing was changed.');
});

test('pressing the edge of a bar that cannot be resized says why it will move instead', () => {
  for (const [fixed, reason] of [['in-flight', /because the work is in flight/], ['phased', /drawn in separate phases; change it in the details panel/]]) {
    const bar = makeBar({ initiative: 'Running', pod: 'P', startWeek: '2', lane: '0', fixed });
    const notes = [];
    attachDrag(makeRoot([bar]), { onPin: () => {}, onResize: () => {}, onPreview: (m) => notes.push(m) });
    bar.listeners.pointerdown({ button: 0, pointerType: 'mouse', pointerId: 1, clientX: 117, clientY: 5, preventDefault: () => {} });
    bar.listeners.pointermove({ clientX: 141, clientY: 5 });
    assert.match(notes.at(-1), /^Running · P: Start week 2 → 4/);
    assert.match(notes.at(-1), reason);
  }
  const body = makeBar({ initiative: 'Running', pod: 'P', startWeek: '2', lane: '0', fixed: 'in-flight' });
  const quiet = [];
  attachDrag(makeRoot([body]), { onPin: () => {}, onResize: () => {}, onPreview: (m) => quiet.push(m) });
  body.listeners.pointerdown({ button: 0, pointerType: 'mouse', pointerId: 1, clientX: 60, clientY: 5, preventDefault: () => {} });
  body.listeners.pointermove({ clientX: 84, clientY: 5 });
  assert.doesNotMatch(quiet.at(-1), /cannot be changed/, 'a press on the body is an ordinary move');
});

test('bars say why they have no resize handles', () => {
  const html = portfolioTimelineHTML(editSched, { planInitiatives: [{ ...editPlan[0], inFlight: true }, editPlan[1]] });
  assert.match(html, /data-initiative="Solo"[^>]*data-fixed="in-flight"/);
  assert.doesNotMatch(html, /data-initiative="Pair"[^>]*data-fixed/);
});
