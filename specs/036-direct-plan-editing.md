# Direct Plan Editing on the Timeline

**Status:** In Progress (increment 1 built; increments 2 and 3 specified, not built)
**Author(s):** Anoop Gopalakrishnan
**Date:** 2026-12-08
**Story/Ticket:** user-directed, follows spec 008 and spec 035
**Sprint/Cycle:** n/a

---

## 1. Overview

Let a planning manager reshape a plan by hand on the timeline and trust the
result. Work placed by hand keeps the week it was given and the rest of the
team's work flows around it. Before releasing a drag the planner reads what it
would move. Later increments add dragging initiatives to set priority, and a
session view that lists the edits, restores the plan to where the session
started, and saves the result as a named baseline.

Spec 008 built the gestures: move a bar, stretch an edge, choose a track, undo.
This spec changes what a hand placement means and adds what a planner needs to
edit with confidence.

---

## 2. Problem

Dragging exists, but three things make it hard to rely on.

A moved bar is only a request. A pin means "not before this week"; work of
higher priority keeps its place and the dragged bar lands somewhere later. The
planner sees the bar jump away from where it was dropped, with no way to say
"this goes here; move the others".

The effect is invisible until after the save. A drag on one team can delay the
same initiative's later teams and everything that depends on it. The planner
finds out by reading the chart again, and work hidden by a filter moves without
being seen at all.

There is no session. Each drop saves at once. There is no list of what was
changed, no way back to where the session started after a reload, and no
prompt to keep the result under a name. Priority cannot be changed by
dragging: a vertical drag chooses a track, and only on the By team view.

---

## 3. User Stories

### Story 1: Work I place stays where I put it

**As a** planning manager
**I want** a bar I drop on a week to keep that week, with other work moving out of its way
**So that** the chart shows the plan I decided, not the one the priority order prefers

### Story 2: See the effect before I let go

**As a** planning manager
**I want** to read what releasing a drag would move and which commit dates change
**So that** I can decide before the plan changes, including for work I cannot see

### Story 3: Undo a placement as one step

**As a** planning manager
**I want** one undo to return the bar and everything it pushed
**So that** trying a placement costs nothing

### Story 4: Set priority by dragging (increment 2)

**As a** planning manager
**I want** to drag an initiative up or down in the By initiative view
**So that** changing the order is one gesture and the schedule follows it

### Story 5: Keep or discard a session of edits (increment 3)

**As a** planning manager
**I want** a list of this session's edits, a way back to where I started, and a named baseline of the result
**So that** I can explore freely and keep only what I mean to

---

## 4. Acceptance Criteria

### Story 1: Work I place stays where I put it

**AC 1.1: A placed slice keeps its week against higher-priority work**

> Given two initiatives on a team with one track, the higher-priority one scheduled first
> When the planner drags the lower-priority slice to a week the other occupies
> Then the dragged slice starts in that week and is marked as placed by hand

**AC 1.2: Displaced work moves to the earliest place it still fits**

> Given a placed slice now holds weeks other work was using
> When the schedule recomputes
> Then the displaced work takes a free track if the team has one, and otherwise the earliest later weeks, and work on other teams moves only if it depends on something that moved

**AC 1.3: A placement never delays what the slice itself depends on**

> Given a slice is placed in a week before its dependencies finish
> When the schedule recomputes
> Then the slice starts when its dependencies are ready, and this placement does not move those dependencies later (Decision 2 covers the exception when another placement does)

**AC 1.4: Two placements that collide resolve by priority**

> Given two placed slices want the same track in overlapping weeks
> When the schedule recomputes
> Then the higher-priority one keeps its week and the other starts after it

**AC 1.5: Plans without placed work are unchanged**

> Given a plan with no hand-placed slice
> When it is scheduled
> Then the schedule is identical to the one before this change

### Story 2: See the effect before I let go

**AC 2.1: A resting drag states its effect**

> Given the planner is dragging a bar and the pointer rests on a new whole-week position
> When a moment passes
> Then the line above the timeline adds how many other slices move, on how many teams, and which commit dates change, naming first any initiative that would miss its target; nothing is saved

**AC 2.2: The effect says when the slice will not land where asked**

> Given a constraint will hold the slice somewhere other than the dragged week
> When the effect is shown
> Then it names the week the slice will start and the reason in plain words

**AC 2.3: A drop the save would refuse says so before release**

> Given the drag would reserve a track outside the team's tracks or one another reserved slice holds
> When the effect is shown
> Then it reads "Cannot be saved here" with the reason, and releasing changes nothing

**AC 2.4: A failed preview does not block the edit**

> Given the effect cannot be fetched
> When the planner keeps dragging and releases
> Then the plain preview stays, and the release saves or reports as it always did

**AC 2.5: A saved edit reports what it moved**

> Given a drag was released and saved
> When the timeline redraws
> Then the line above it reads "Saved." followed by the same effect, styled as information

**AC 2.6: The effect counts work the view hides**

> Given a filter hides work the edit would move
> When the effect is shown
> Then the hidden slices and their commit changes are counted

### Story 3: Undo a placement as one step

**AC 3.1: One undo restores the placed slice and all it pushed**

> Given a saved placement that moved other work
> When the planner chooses Undo last edit
> Then the placed slice and every slice it displaced return to their earlier weeks

### Story 4: Set priority by dragging (increment 2)

**AC 4.1: Dragging a row changes the order the schedule uses**

> Given the By initiative view of a plan
> When the planner drags an initiative above another and releases
> Then the initiatives are renumbered in the shown order, the plan follows the planner's order, and every view recomputes

**AC 4.2: Limits are named, not silently applied**

> Given a drag across a priority-locked row, or above work the initiative depends on, or in a filtered or re-sorted list
> When the planner drags
> Then the gesture is refused or explained: locked rows keep their rank, a dependency still decides the start, and reordering is offered only when the list shows the plan's own order

### Story 5: Keep or discard a session of edits (increment 3)

**AC 5.1: The session lists its edits**

> Given the planner has made timeline edits since opening the plan
> When they open the session tray
> Then each edit is listed with what it changed and can be reverted on its own

**AC 5.2: Discard returns to the session's start, even after a reload**

> Given edits were made in a session
> When the planner chooses Discard all, before or after reloading the page
> Then the plan's inputs return to the restore point taken before the first edit

**AC 5.3: The result can be saved under a name**

> Given a session with edits
> When the planner chooses Save as baseline and gives a name
> Then a baseline of the edited plan is saved and the session's restore point is released

**AC 5.4: An edit made elsewhere is not silently overwritten**

> Given the plan was changed in another tab or by another person after this one loaded it
> When the planner releases a drag
> Then the save is refused with a prompt to reload, and nothing is overwritten

---

## 5. Functional Requirements

| ID | Requirement | Priority |
|----|------------|----------|
| FR-001 | A slice with a pinned start MUST hold its weeks on its team before any other work is placed, so work of any priority flows around it | MUST |
| FR-002 | A hold MUST start no earlier than the week the slice's own dependencies free it, so a placement cannot delay its predecessors | MUST |
| FR-003 | Where two holds collide, the higher-priority initiative MUST keep its week | MUST |
| FR-004 | The server MUST report the effect of an initiative edit: other slices moved, teams affected, commit dates changed, targets newly missed or met, and whether the edited slice landed on the week asked for, with the reason when it did not | MUST |
| FR-005 | The effect MUST be available without saving, with the same validation as a save | MUST |
| FR-006 | The timeline MUST ask for the effect when a drag rests on a new whole-week position and show it with the preview; an answer for a position the pointer has left MUST be dropped | MUST |
| FR-007 | The preview and the save MUST send the same edit for the same gesture | MUST |
| FR-008 | A saved timeline edit MUST show its effect after the redraw | MUST |
| FR-009 | A preview failure other than a refusal MUST leave the gesture usable | MUST |
| FR-010 | Schedules of plans with no pinned start MUST NOT change | MUST |
| FR-011 | In-flight work MUST NOT hold weeks; it is already running | MUST |
| FR-012 | Dragging an initiative row in the By initiative view MUST renumber stated priority and put the planner's order in force (increment 2) | MUST |
| FR-013 | A restore point of the plan's inputs MUST be taken before the first edit of a session and survive a reload (increment 3) | MUST |
| FR-014 | A save MUST be refused when the plan changed since it was loaded (increment 3) | MUST |
| FR-015 | Every drag gesture SHOULD have a keyboard and form equivalent (increment 3; the inspector's start, estimate and lane fields cover moves and resizes today) | SHOULD |

---

## 6. Non-Functional Requirements

| ID | Requirement | Threshold | How to Verify |
|----|------------|-----------|---------------|
| NFR-001 | No regression | suites green | `go test ./...`, `node --test tests/*.test.mjs` |
| NFR-002 | Effect of a drag on a 29×35 reference plan | under 500 ms from the pointer resting | in-browser; not yet measured |
| NFR-003 | Determinism | identical inputs give identical schedules with pins in force | Ginkgo spec |

---

## 7. Data Model

No stored fields change in increment 1. `Initiative.PinnedStarts` (spec 008)
keeps its shape; its meaning changes from "not before this week" to "holds
these weeks".

### Entities

**EditImpact** (computed, not stored)
| Field | Type | Description |
|-------|------|-------------|
| initiative, pod | string | the slice the edit is about |
| requestedStart, landedStart | week, optional | the week asked for and the week the slice starts |
| heldBy | string | the binding constraint when they differ |
| moved | list | other slices whose weeks changed, with from and to |
| movedTeams | number | teams those slices sit on |
| commits | list | initiatives whose commit week changed, with target newly missed or met |
| summary | string | the same in one or two sentences |

---

## 8. API Contract

| Method | Path | Description |
|--------|------|-------------|
| PATCH | `/api/plan/{id}/initiatives` | unchanged request, plus optional `focus: {pod, startWeek}`; the response adds `impact` |
| POST | `/api/plan/{id}/initiatives/impact` | same body; validates and returns `{impact}` without saving. 400 and 409 carry the reason a save would give |

---

## 9. Out of Scope

- Sub-week dragging, moving work to another team, and multi-select drags (as spec 008)
- Outlines on the chart of where displaced work will land; the effect is stated in words in increment 1
- Making the most recently placed slice win over an older placement; priority decides (Decision 3)
- Resizing in-flight or split bars (spec 008's open question stands)
- Live refresh of other people's open tabs; increment 3 refuses a stale save but does not push changes

---

## 10. Open Questions

| # | Question | Owner | Target Date | Resolution |
|---|----------|-------|-------------|------------|
| Q1 | Should displaced work prefer to stay on its track and slip, or take a free track? | Anoop | Increment 2 | pending; built as "earliest place it fits", which takes a free track first |
| Q2 | Should a placement be able to push another hand-placed slice, with the newest winning? | Anoop | Increment 2 | pending; needs a time on each pin [NEEDS CLARIFICATION] |
| Q3 | A plan fed by a linked sheet loses hand placements on refresh if the sheet replaces the initiatives. Warn, or carry pins across? | Anoop | Increment 3 | [NEEDS CLARIFICATION] |
| Q4 | Under a strict work-in-progress limit a placed slice can still be held by the limit. Should a placement be exempt? | Anoop | Increment 2 | pending; the effect names the limit today |

---

## 11. Decision Record

### Decision 1: A hand placement reserves capacity before anything is placed

**Context:** The schedule places initiatives in priority order, each slice at
the earliest week its team has room. A pin was applied inside that walk, so a
pinned slice of a lower-priority initiative met a calendar already filled by
everything above it.

**Decision:** Before the walk, reserve each pinned slice's weeks on its team.
Other work is then placed around the reservation. When the walk reaches the
pinned initiative its reservation is released and the slice is placed
normally, where it finds the room it reserved.

**Alternatives considered:**
- Move pinned initiatives to the front of the order: rejected, it would
  promote every slice of the initiative, including teams the planner did not touch.
- Have the client write pins onto the displaced work: rejected, each drag
  would leave pins the planner never made, and undo would have to track them.

**Consequences:** A placement changes the schedule of higher-priority work,
which is the point. Undo needs nothing new: restoring the one initiative's
pins restores everything that flowed around it.

### Decision 2: A reservation starts where the slice's dependencies free it

**Context:** A slice placed before its predecessor finishes cannot start
there. A reservation at the dragged week would hold weeks the predecessor
needs and push it later, which delays the slice it was meant to help.

**Decision:** Schedule once without reservations to learn when each pinned
slice is ready, then schedule again with each reservation starting at the
later of its pin and that week. Reservations can move a predecessor, which
changes when a pinned slice is ready, so the schedule repeats from the
readiness it produced until the reservations start where the slices were
ready (at most six passes).

**Alternatives considered:**
- Reserve at the pin regardless: rejected, an existing test caught it delaying
  a predecessor by four weeks.
- Release a reservation while predecessors are placed: rejected, it needs the
  dependency graph inside the calendar bookkeeping for the same result.

**Consequences:** Plans with pins schedule at least twice. Plans without pins
are untouched. A slice's own reservation does not delay its predecessors once
the passes settle. Another placement can still move a predecessor later than
it was before that placement; the slice then starts when its predecessor
finishes. A plan whose reservations have not settled after six passes keeps
the last schedule.

### Decision 3: Priority decides between two placements

**Context:** Two hand placements can ask for the same track and weeks. A pin
carries no time, so "the newest wins" cannot be known.

**Decision:** Reserve in priority order. The higher-priority placement keeps
its week and the other starts after it; the effect says so before release.

**Alternatives considered:**
- Record a time on each pin: deferred to Q2, it changes the stored shape.
- Refuse the second placement: rejected, a refusal hides where the slice can go.

**Consequences:** A planner who wants the lower-priority slice first releases
the other pin or changes priority.

### Decision 4: The effect is computed by the server from two schedules

**Context:** The browser holds the current schedule but none of the rules that
produced it.

**Decision:** The server schedules the plan before and after the edit and
compares them. The same code answers a dry run and annotates a save.

**Alternatives considered:**
- Estimate the effect in the browser: rejected, it would restate the engine's rules.
- Return the whole new schedule and compare in the browser: rejected, the
  wording would then live in two places and hidden work would be easy to miss.

**Consequences:** A preview costs two schedule runs, asked only when the
pointer rests. A save costs two more than before.

### Decision 5: Edits stay live; a restore point makes them safe (increment 3)

**Context:** Edits could be held as a draft until applied, or saved as made.
The owner chose live edits with a restore point on 2026-12-08.

**Decision:** Each drop saves, as today. The first edit of a session keeps a
restore point so Discard all works after a reload, and Save as baseline names
the result.

**Alternatives considered:**
- A private draft applied on save: rejected for now, it needs draft storage
  and delays what other views show; scenario copies already serve exploration.

**Consequences:** Other people see edits as they are made. Plan history
(spec 035) still records the day's earlier state.

---

### Decision 6: Handles show on the bar; both views edit the same slice

**Context:** The first build could be dragged only in the By team view, and
nothing on a bar said so. A planner on the default By initiative view saw bars
that did nothing, found on 2026-12-08 by trying it.

**Decision:** A bar that can be resized shows a grip on each edge when it is
pointed at, focused or selected, and the edge under the pointer is marked. The
By initiative view edits the same slices: a one-team initiative on its own
bar, a several-team initiative on its team rows, which a click on its bar
opens. Bars there move in time only; choosing a track stays in the By team
view, where tracks are drawn.

**Alternatives considered:** Dragging a several-team bar as a whole would move
every team's slice at once, which hides which team's dates changed and cannot
express a resize. Sending planners to the By team view leaves the default view
looking broken.

### Decision 7: Both views read one description of a slice

**Context:** By initiative and By team draw the same schedule, so their weeks
agreed. What they said about a slice did not have one source: nothing marked
hand-placed work in either view, selecting a bar marked every team's bar for
that initiative, and applying the inspector wrote the scheduled week back as
a placement for every team, including rows the planner had not touched.

**Decision:** One function supplies a bar's start, estimate, loss rate and
placed-by-hand mark to both views. A placed slice carries a mark in its label
and the week asked for in its title. Selection is one slice, kept when the
view changes. The inspector places only the rows whose week or lane the
planner changed.

**Alternatives considered:** Leaving the inspector as it was would let a
planner who only changed an estimate hold every team's weeks against the rest
of the plan without seeing why later work stopped moving.

### Decision 8: A placement can be given back

**Context:** Once a slice was placed by hand, only Undo in the same session
removed the placement. After a reload the slice held its weeks for good.

**Decision:** The details panel offers "Let the schedule place it" on each
team placed by hand, and Delete does the same on a selected placed bar. It
removes that team's chosen week and lane and nothing else, saves like a drag,
reports what moved, and one Undo restores the placement.

**Alternatives considered:** Dragging the bar back to where it was looks
like a release but saves a new placement at that week. A plan-wide "clear
all placements" is left to the restore point in increment 3.

### Decision 9: A gesture that changes nothing says why

**Context:** Shrinking a bar whose estimate was already one week snapped it
back with no word after release. The reason showed only while the pointer was
down. Such a bar also drew two weeks wide, because capacity loss turns one
week of effort into more than one week of time, so it looked shrinkable.

**Decision:** Every drag that is refused, or that does something other than
what the press suggests, states the reason in the line above the timeline and
keeps it there after release. The cases: a bar already one week long, work
already in week 0, a track change in the By initiative view, an edge on work
in flight or drawn in phases, a bar that stands for several teams, an unsaved
import, and an edit made while the last one is still saving. The end handle
can now take a bar down to one drawn week by saving the estimate that fills
exactly that week.

**Alternatives considered:** Hiding the handles on bars at their shortest
would remove the question but not answer it for someone who expects to
shrink further.

## 12. Success Metrics

| Metric | Current | Target | How to Measure |
|--------|---------|--------|----------------|
| Drops that land on the dropped week when capacity is the only obstacle | only when no higher-priority work is there | all | Ginkgo and browser journey |
| Steps to learn what a drag moved | re-read the chart | read one line before release | browser journey |

---

## Review Checklist

- [x] Problem stated before solution
- [x] Stories have acceptance criteria
- [x] Requirements say what and why; choices are in §11
- [x] Unknowns marked in §10
- [ ] Increment 2 and 3 acceptance criteria reviewed by the product owner
