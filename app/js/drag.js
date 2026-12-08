// Drag-to-edit for timeline bars (spec 008): a released drag persists a PIN
// (initiative + pod + start week) and the server recomputes the schedule —
// never client geometry, so both lenses and the Order table agree by
// construction (Decision 1).
//
// Whole weeks only: the model is weekly, and a fractional drag would promise
// precision the schedule cannot keep.
//
// Spec 008 S4 adds edge-resize (Decision 4): the right edge edits the pod's
// estimate; the left edge moves the start AND shrinks/grows the estimate by
// the same duration so the finish stays anchored (Q2). The body drag moves
// the whole bar (start-week pin). Effort math: the engine's forward direction
// is duration = effort / ((1−loss) × lanes), so the inverse is
// Δeffort = Δduration × lanes × (1−loss) — the plan's capacity loss, never a
// hardcoded default.

const WEEK_PX_HINT = 12; // px around an edge that counts as the resize zone
// How long the pointer rests on a position before its effect is asked for: long
// enough that a sweep across ten weeks asks once, short enough to feel live.
const PROBE_DELAY_MS = 180;

// attachDrag makes every bar in `root` draggable. callbacks:
//   onPin(initiative, pod, { startWeek, laneDelta, effort }, { lane }) — async PATCH +
//   recompute. startWeek null = time unchanged; laneDelta 0 = lane unchanged;
//   effort (weeks, optional) = the new estimate when the gesture resized.
//   lane is the slice's original first-lane offset, independent of which
//   phase or continuation row was grabbed.
//   onResize(initiative, pod, newEffortWeeks) — async PATCH estimateEdits.
//   onPreview(message) — transient text before release; empty clears it.
//   onProbe(initiative, pod, gesture) — optional; resolves to a sentence saying
//   what releasing here would do to the rest of the plan, asked once the
//   pointer rests on a new whole-week position (spec 036 Story 2). gesture is
//   what release would send: { kind: 'pin', startWeek, laneDelta, effort, lane }
//   or { kind: 'resize', effort }.
//   lossFactor = 1 − capacityLoss of the plan (default 0.9).
export function attachDrag(root, { onPin, onResize, onPreview, onProbe, probeDelay = PROBE_DELAY_MS, span, horizon, periodStart, readOnly, lossFactor = 0.9 }) {
  if (!root || readOnly) return;
  // Touch/coarse-pointer devices never attach drag handlers (cubic P2): a
  // swipe over a bar is a scroll, not a pin.
  if (typeof matchMedia === 'function' && matchMedia('(pointer: coarse)').matches) return;
  root.querySelectorAll('.tl-bar').forEach((bar) => {
    if (bar.dataset.draggable) return; // re-attach safe on repaint
    bar.dataset.draggable = '1';
    const initiative = bar.dataset.initiative;
    const pod = bar.dataset.pod;
    if (!initiative || !pod) return; // continuation bars carry the same data attrs
    const laneOrigin = Number(bar.dataset.laneOrigin ?? bar.dataset.lane ?? 0);
    // Only a bar drawn on a team's tracks can change track. A bar in the By
    // initiative view has no track to move between, so it moves in time only.
    const canLane = bar.dataset.lane !== undefined;

    let startX = 0;
    let startY = 0;
    let startW = 0; // width at pointerdown — resize previews grow from it
    let savedWidth = null; // the bar's rendered inline width, restored on release
    let dragging = false;
    let mode = 'move';
    // The effect of releasing at the current position (spec 036 Story 2).
    // probeKey names the position asked about; an answer for any other
    // position, or one that arrives after release, is dropped.
    let probeKey = '';
    let probeTimer = null;
    let probeText = '';
    const stopProbe = () => { clearTimeout(probeTimer); probeTimer = null; probeKey = ''; probeText = ''; };

    // Edge-zone detection: the cursor position within the bar determines the
    // drag mode. 12px zones on each edge, grab on the body. Narrow bars
    // shrink the zones (a third of the width each) so they never overlap —
    // an 8px bar would otherwise be all edge and the left zone would win.
    const EDGE = 12;
    const detectMode = (ev) => {
      const rect = bar.getBoundingClientRect();
      const edge = Math.min(EDGE, rect.width / 3);
      const x = ev.clientX - rect.left;
      if (bar.dataset.estimate === undefined) return 'move';
      if (x < edge && Number(bar.dataset.startWeek || 0) > 0) return 'resize-w';
      if (x > rect.width - edge) return 'resize-e';
      return 'move';
    };
    // specs/017-planning-and-execution-usability.md:86: show the exact edit
    // before release. Preview and persistence share the same rounded values.
    const valuesFor = (dx, dy) => {
      const laneDelta = canLane ? Math.round(dy / rowHeight(root)) : 0;
      // specs/019-scheduling-audit-and-gantt-integrity.md:172: a left edge
      // stops at week zero; effort must use that same effective movement.
      const rounded = Math.round(dx / weekWidth(root));
      const weekDelta = mode === 'resize-w' ? Math.max(-Number(bar.dataset.startWeek || 0), rounded) : rounded;
      const estimate = Number(bar.dataset.estimate);
      const lanes = Number(bar.dataset.lanes || 1);
      const lossPct = Number(bar.dataset.loss);
      const factor = Number.isFinite(lossPct) && lossPct > 0 ? 1 - lossPct / 100 : lossFactor;
      const delta = Math.round(weekDelta * lanes * factor);
      return { laneDelta, weekDelta, estimate, delta };
    };
    // gestureFor is what releasing at (dx, dy) would send, or null when it
    // would send nothing. Release and the probe share it, so the effect shown
    // is the effect of the edit that will be saved.
    const gestureFor = (dx, dy) => {
      if (Math.abs(dx) < 3 && Math.abs(dy) < 3) return null; // a click, not a drag
      const { laneDelta, weekDelta, estimate, delta } = valuesFor(dx, dy);
      if (weekDelta === 0 && laneDelta === 0) return null;
      if (mode === 'resize-w') {
        // Left edge (Q2): the dragged edge moves, the finish anchors. The
        // start moves AND the estimate shrinks by the same duration, so the
        // finish holds instead of sliding with the start.
        if (weekDelta === 0) return null;
        if (!Number.isFinite(estimate) || estimate - delta < 1) return null; // cannot shrink below one week
        const curStart = Number(bar.dataset.startWeek || 0);
        return { kind: 'pin', startWeek: Math.max(0, curStart + weekDelta), laneDelta: 0, effort: estimate - delta, lane: laneOrigin };
      }
      if (mode === 'resize-e' && onResize && bar.dataset.estimate !== undefined) {
        // Right edge: more/less duration = more/less effort; the engine
        // re-divides by lanes on the server. In-flight bars carry no
        // data-estimate (their remaining effort is progress-adjusted and the
        // absolute estimate cannot be derived) and fall through to a move.
        if (weekDelta === 0) return null;
        if (!Number.isFinite(estimate) || estimate + delta < 1) return null; // cannot shrink below one week
        return { kind: 'resize', effort: estimate + delta };
      }
      return {
        kind: 'pin', lane: laneOrigin, laneDelta,
        startWeek: weekDelta ? Math.max(0, Number(bar.dataset.startWeek || 0) + weekDelta) : null,
      };
    };
    const probe = (dx, dy) => {
      if (!onProbe) return;
      const gesture = gestureFor(dx, dy);
      const key = gesture ? JSON.stringify(gesture) : '';
      if (key === probeKey) return;
      stopProbe();
      if (!gesture) return;
      probeKey = key;
      probeTimer = setTimeout(async () => {
        let text = '';
        try { text = await onProbe(initiative, pod, gesture) || ''; } catch { text = ''; }
        if (!dragging || probeKey !== key) return; // moved on, or released
        probeText = text;
        const base = preview(dx, dy);
        if (base) onPreview?.(`${base} ${probeText}`.trim());
      }, probeDelay);
    };
    const preview = (dx, dy) => {
      const { laneDelta, weekDelta, estimate, delta } = valuesFor(dx, dy);
      if ((Math.abs(dx) < 3 && Math.abs(dy) < 3) || (!weekDelta && !laneDelta)) return '';
      const start = Number(bar.dataset.startWeek || 0);
      const lane = laneOrigin + 1;
      let change;
      if (mode === 'resize-w' || (mode === 'resize-e' && onResize && bar.dataset.estimate !== undefined)) {
        if (!weekDelta) return '';
        const effort = estimate + (mode === 'resize-w' ? -delta : delta);
        if (!Number.isFinite(effort) || effort < 1) return `${initiative} · ${pod}: cannot resize below one estimate week. Release keeps the current estimate.`;
        change = `Estimate ${estimate} → ${effort} weeks`;
        if (mode === 'resize-w') change += `; start week ${start} → ${Math.max(0, start + weekDelta)}`;
      } else {
        change = `Start week ${start} → ${Math.max(0, start + weekDelta)}`;
        if (canLane) change += `; lane ${lane} → ${Math.max(1, lane + laneDelta)}`;
      }
      return `${initiative} · ${pod}: ${change}. Release to save the working plan; the schedule will recalculate.`;
    };

    // The cursor and data-edge say which gesture a press here would start, so
    // the edges read as handles before anything is dragged.
    const CURSOR = { move: 'grab', 'resize-w': 'ew-resize', 'resize-e': 'ew-resize' };
    const showEdge = (m) => {
      if (m === 'resize-w') bar.dataset.edge = 'start';
      else if (m === 'resize-e') bar.dataset.edge = 'end';
      else delete bar.dataset.edge;
    };
    const rest = () => { bar.style.cursor = 'grab'; showEdge('move'); };
    bar.style.cursor = 'grab';
    bar.addEventListener('pointerleave', () => { if (!dragging) rest(); });
    bar.addEventListener('pointerdown', (ev) => {
      if (ev.button !== 0) return;
      if (ev.pointerType !== 'mouse') return; // coarse pointers scroll, never pin
      dragging = true;
      mode = detectMode(ev);
      startX = ev.clientX;
      startY = ev.clientY;
      startW = bar.getBoundingClientRect().width;
      // The preview writes px widths over the rendered % width; release and
      // cancel must restore THIS, not clear it — clearing collapses an
      // absolutely positioned bar to shrink-to-fit, and every click on a bar
      // wiped its width (the "shrinking timeline").
      savedWidth = bar.style.width;
      bar.setPointerCapture(ev.pointerId);
      bar.style.cursor = mode === 'move' ? 'grabbing' : 'ew-resize';
      showEdge(mode);
      ev.preventDefault();
    });
    bar.addEventListener('pointermove', (ev) => {
      if (!dragging) {
        const hover = detectMode(ev);
        bar.style.cursor = CURSOR[hover];
        showEdge(hover);
        return;
      }
      const dx = ev.clientX - startX;
      const dy = ev.clientY - startY;
      probe(dx, dy);
      const base = preview(dx, dy);
      onPreview?.(base && probeText ? `${base} ${probeText}` : base);
      bar.style.opacity = '0.75';
      // preview per mode: resize-e grows the width, resize-w moves the left
      // edge (translate + shrink), move translates the whole bar
      if (mode === 'resize-e') {
        bar.style.width = `${Math.max(2, startW + dx)}px`;
      } else if (mode === 'resize-w') {
        const movement = Math.min(startW - 2, Math.max(-Number(bar.dataset.startWeek || 0) * weekWidth(root), dx));
        bar.style.transform = `translateX(${movement}px)`;
        bar.style.width = `${Math.max(2, startW - movement)}px`;
      } else {
        const rowH = rowHeight(root);
        bar.style.transform = `translate(${dx}px, ${canLane ? Math.round(dy / rowH) * rowH : 0}px)`;
      }
    });
    const release = async (ev) => {
      if (!dragging) return;
      dragging = false;
      stopProbe();
      onPreview?.('');
      rest();
      bar.style.transform = '';
      bar.style.width = savedWidth ?? '';
      bar.style.opacity = '';
      const gesture = gestureFor(ev.clientX - startX, ev.clientY - startY);
      if (!gesture) return;
      // Spec 014: the pod's effective loss rides the bar (data-loss, percent)
      // — a 30%-loss pod converts duration to effort at 0.7, not at the plan
      // global. The opts.lossFactor (the plan global) is the fallback for a
      // schedule rendered before the pod carried the field.
      if (gesture.kind === 'resize') {
        await onResize(initiative, pod, gesture.effort);
        return;
      }
      const edit = { startWeek: gesture.startWeek, laneDelta: gesture.laneDelta };
      if (gesture.effort !== undefined) edit.effort = gesture.effort;
      await onPin(initiative, pod, edit, { lane: gesture.lane });
    };
    bar.addEventListener('pointerup', release);
    bar.addEventListener('pointercancel', () => {
      dragging = false;
      stopProbe();
      onPreview?.('');
      rest();
      bar.style.transform = '';
      bar.style.width = savedWidth ?? '';
      bar.style.opacity = '';
    });
  });
}

// timelineEditFor turns a timeline gesture into the initiative edit it saves
// and the slice it is about. The drag preview and the save both use it, so the
// effect shown before release is the effect of the edit that is then saved
// (specs/036-direct-plan-editing.md:210).
export function timelineEditFor(it, pod, gesture) {
  const edit = { name: it.name };
  const focus = { pod };
  if (gesture.kind === 'resize') {
    edit.estimateEdits = { [pod]: Math.max(1, gesture.effort) };
    return { edit, focus };
  }
  if (gesture.startWeek !== null && gesture.startWeek !== undefined) {
    edit.pinnedStarts = { ...(it.pinnedStarts || {}), [pod]: gesture.startWeek };
    focus.startWeek = gesture.startWeek;
  }
  if (gesture.laneDelta) {
    // The new pod-relative offset: current packed lane + delta, floored at 0.
    // The server refuses drops that overlap other reserved work (409).
    const offset = Math.max(0, Number(gesture.lane ?? 0) + gesture.laneDelta);
    edit.pinnedLanes = { ...(it.pinnedLanes || {}), [pod]: offset };
  }
  // A left-edge drag (Q2): the estimate shrinks so the finish anchors.
  if (gesture.effort !== undefined && Number.isFinite(gesture.effort)) {
    edit.estimateEdits = { [pod]: Math.max(1, gesture.effort) };
  }
  return { edit, focus };
}

// weekWidth derives one week's pixel width from the axis the bars sit in —
// the bars are percentage-positioned inside .tl-track, so measure that.
function weekWidth(root) {
  const track = root.querySelector('.tl-track');
  if (!track) return WEEK_PX_HINT;
  const w = track.getBoundingClientRect().width;
  const horizon = Number(root.dataset.horizon || 26);
  return w / Math.max(1, horizon);
}

// rowHeight is one lane row's pixel height — vertical drags snap to rows.
function rowHeight(root) {
  const lane = root.querySelector('.tl-lane');
  return lane ? lane.getBoundingClientRect().height : 22;
}
