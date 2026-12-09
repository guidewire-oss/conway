# Plan Score

**Status:** Draft
**Author(s):** Anoop Gopalakrishnan
**Date:** 2026-12-09
**Story/Ticket:** user-directed
**Sprint/Cycle:** n/a

---

## 1. Overview

One number from 0 to 100 that says how deliverable a plan is, shown beside the
team network and wherever the plan is summarised. It combines four measures
the schedule already computes: how much of the work commits on time, how much
of it falls on teams with room, how much is free of dependency problems, and
how much of the plan is specified well enough to trust. Every point of the
score can be traced to the initiative or team that earned or lost it, and
every change to a plan shows how the score moved and why.

---

## 2. Problem

A manager changing a plan cannot tell whether a change made the plan better.
The schedule reports many true things (team load, initiatives beyond the
period, dependency warnings, lateness against target dates) in different
views and in different units, and none of them is a single direction of
travel.

The one score the engine has, weighted lateness, does not serve this purpose.
It is unbounded, lower is better, and it reads zero for a plan with no target
dates.

Concrete example: a 29-initiative reference plan over 26 weeks has no target
dates. Three initiatives commit inside the period, seven are not scheduled at
all, thirteen of 35 teams are over capacity and one team is asked for five
times what it can deliver. Weighted lateness for this plan is zero. A manager
who moves 40 weeks of work off the overloaded team sees the network redraw
and nothing that says "better".

---

## 3. User Stories

### Story 1: See how deliverable my plan is

**As a** manager
**I want** one score for the plan, shown with the team network
**So that** I can tell at a glance whether the plan is in good shape

### Story 2: See whether my change helped

**As a** manager iterating on a plan
**I want** the score to move when I change the plan, with the reason
**So that** I know whether I am making things better or worse before and after I save

### Story 3: Understand what the score is made of

**As a** manager
**I want** to see why each initiative and team counted the way it did
**So that** I trust the number and know what to change next

### Story 4: Ask my assistant about the score

**As a** person using an assistant with the tool server
**I want** the assistant to read the score and its reasons
**So that** it can explain the plan's state in the same terms the page uses

---

## 4. Acceptance Criteria

### Story 1: See how deliverable my plan is

**AC 1.1: The score is shown with the network**

> Given a plan with at least one initiative that has work
> When the manager opens the plan's network view
> Then the score from 0 to 100 is shown beside the network, with its four components and the plan's scope (initiatives and total weeks of work)

**AC 1.2: The same score everywhere**

> Given a plan
> When the score appears in the network view, the plan header, the health report and plan history
> Then it is the same number, computed once with the schedule

**AC 1.3: A plan with nothing to score says so**

> Given a plan with no initiatives, or none that has work
> When the manager opens it
> Then no score is shown and the page says there is no work to score yet

**AC 1.4: The biggest drag is named**

> Given a scored plan
> When the score is shown
> Then the component that costs the most points is named, with the team or initiative that contributes most to it

**AC 1.5: The score carries a word**

> Given a scored plan
> When the score is shown
> Then it carries one word for its range: On track (80 to 100), Needs attention (60 to 79), At risk (40 to 59) or Critical (0 to 39)

### Story 2: See whether my change helped

**AC 2.1: A saved change shows the movement**

> Given a scored plan
> When the manager saves a change
> Then the page shows the score before and after, the points gained or lost per component, and the largest single cause in words

**AC 2.2: A preview shows the movement before saving**

> Given a manager previewing a change (a drag on the timeline, or a what-if)
> When the preview is computed
> Then it includes the score the plan would have and the difference from now, and nothing is saved

**AC 2.3: History shows the trend**

> Given a plan with history
> When the manager opens plan history or compares two points
> Then each point carries its score and the comparison shows the difference per component

**AC 2.4: A scope change is visible as one**

> Given a change that removes initiatives or work
> When the score rises
> Then the movement states the scope removed (initiatives and weeks) beside the points gained

**AC 2.5: An improvement never lowers the score**

> Given two versions of a plan that differ in one component only
> When that component is better in the second
> Then the second version's score is equal or higher

### Story 3: Understand what the score is made of

**AC 3.1: Each initiative states how it was counted**

> Given a scored plan
> When the manager points at or focuses an initiative's contribution
> Then a tooltip states whether it counted as on time, late or not scheduled, the date it was measured against and where that date came from (its target date, or the end of the period because it has none), its commit date, and the credit it earned

**AC 3.2: Each team states how it was counted**

> Given a scored plan
> When the manager points at or focuses a team in the network
> Then a tooltip states the team's demand, its capacity and how capacity was derived, and the weeks of work that have no capacity

**AC 3.3: Each component states its rule**

> Given the score breakdown
> When the manager points at or focuses a component
> Then a tooltip states what it measures, its weight, and the figures behind its value

**AC 3.4: Excluded items are listed, with the reason**

> Given an initiative with no work entered
> When the score is computed
> Then the initiative is left out of the score and is listed as excluded, with that reason

**AC 3.5: Tooltips work without a mouse**

> Given a keyboard or screen-reader user
> When they focus a scored element
> Then the same explanation is available

### Story 4: Ask my assistant about the score

**AC 4.1: The tool server returns the score with its reasons**

> Given a tool server configured with a valid token
> When the assistant asks for a plan's score
> Then it receives the score, the four components, the scope, and for every initiative and team the same reason the tooltip shows

**AC 4.2: A what-if returns the movement**

> Given a what-if run through the tool server
> When the result is returned
> Then it includes the score before, the score after and the difference per component

---

## 5. Functional Requirements

| ID | Requirement | Priority |
|----|------------|----------|
| FR-001 | The schedule MUST carry a plan score from 0 to 100, a whole number, with its four component values. The weighted sum MUST be rounded to the nearest whole number, halves away from zero, before the word is chosen | MUST |
| FR-002 | Delivery MUST be the weighted share of the credit that initiatives with work earn for committing on time (FR-003, FR-004), using the weight the schedule already gives each initiative, and MUST carry 40 of the 100 points | MUST |
| FR-003 | An initiative MUST count as on time when its commit date is on or before its target date, or on or before the end of the period when it has no target date | MUST |
| FR-004 | A late initiative MUST earn partial credit that falls with the weeks it is late and reaches zero at one full period late; an initiative that is not scheduled MUST earn none | MUST |
| FR-005 | Capacity MUST be the share of all demanded work that falls within its team's capacity, and MUST carry 30 points. Demanded work MUST count only what is left of an initiative in flight (Decision 8), and a team's reason MUST say how much was left out | MUST |
| FR-006 | Flow MUST be the weighted share of initiatives with work that have no broken dependency cycle and no unresolved team dependency, and MUST carry 15 points | MUST |
| FR-007 | Certainty MUST be the mean of the share of team work that is estimated and the weighted share of initiatives that have a target date, and MUST carry 15 points | MUST |
| FR-008 | An initiative with no work MUST be excluded from every component and listed as excluded | MUST |
| FR-009 | A plan with no initiative that has work MUST have no score, with a stated reason | MUST |
| FR-010 | The score MUST carry, for each initiative and each team, how it was counted and a reason in words, including the date measured against and the source of that date | MUST |
| FR-011 | The score MUST name the component that costs the most points and its largest contributor | MUST |
| FR-012 | The network view MUST show the score, its components and the plan's scope | MUST |
| FR-013 | The plan header, the health report and plan history MUST show the same score | MUST |
| FR-014 | Saving a change MUST show the score before and after, the difference per component and the largest cause | MUST |
| FR-015 | Every preview that recomputes the schedule MUST include the resulting score and its difference from the current one | MUST |
| FR-016 | A movement that coincides with a change in scope MUST state the scope added or removed | MUST |
| FR-017 | Scored elements MUST explain themselves in a tooltip reachable by pointer and by keyboard focus | MUST |
| FR-018 | The score MUST carry the version of the rule that produced it, and every score shown for an earlier point in a plan's history MUST be computed with the current rule, so two scores shown together are always comparable | MUST |
| FR-019 | The tool server MUST offer the score with its reasons, and its what-if result MUST include the movement | MUST |
| FR-020 | The user guide MUST explain the score, each component, how on time is decided and the score's limits, and the launch MUST be announced in the app | MUST |
| FR-021 | Component weights MUST be the same for every plan | MUST |
| FR-022 | The score MUST carry a word decided by the number alone, with the same ranges for every plan: On track 80 to 100, Needs attention 60 to 79, At risk 40 to 59, Critical 0 to 39 | MUST |
| FR-023 | The word MUST never be shown without the number, and MUST NOT be conveyed by colour alone | MUST |
| FR-024 | A movement that crosses from one word to another MUST say so | SHOULD |
| FR-025 | The capacity explanation MUST list teams with no work in the plan as unused capacity; they do not change the score | MUST |

---

## 6. Non-Functional Requirements

| ID | Requirement | Threshold | How to Verify |
|----|------------|-----------|---------------|
| NFR-001 | Deterministic | The same saved plan gives the same score and reasons on every computation | Spec computing a plan twice |
| NFR-002 | No second computation | The score of the plan on screen is derived from the schedule already computed; switching between views that read it triggers no extra schedule run. Scoring earlier history points is the exception (Decision 4): each of the 30 most recent points costs one schedule on first request and is then remembered by the server | Request log in a browser journey |
| NFR-003 | Monotone | Raising one component with the others unchanged never lowers the score | Property spec over generated plans |
| NFR-004 | Accessible | Every tooltip's text is reachable by keyboard and exposed to assistive technology | Browser journey using focus only |
| NFR-005 | Readable reasons | Each reason is one sentence a manager can read without the guide | Review against the demo plan |

---

## 7. Data Model

### Entities

**PlanScore** (part of the computed schedule; nothing new is stored for the live plan)
- value: whole number 0 to 100, or absent
- word: On track, Needs attention, At risk or Critical
- absentReason: text, when there is no score
- ruleVersion: whole number
- components: Delivery, Capacity, Flow, Certainty, each with weight, value from 0 to 1, points, and the figures behind it
- scope: initiatives counted, initiatives excluded, total weeks of work
- biggestDrag: component, contributor, points lost
- initiatives: for each, how it was counted (on time, late, not scheduled, excluded), measured-against date, the source of that date, commit date, weeks late, credit, flow problems, reason
- teams: for each, demand weeks, capacity weeks, weeks without capacity, reason

**ScoreMovement** (part of a save result, a preview and a history comparison)
- before, after, difference per component, scope change, largest cause

### Relationships

- A history point's score is computed from the inputs that point recorded, with the current rule.

---

## 8. API Contract

- The schedule response gains `score`.
- The timeline edit preview, the timeline save result, the history comparison and a simulate request that carries levers gain `scoreMovement`.
- `GET /api/plan/{plan}/history/scores` returns the score of the working plan and of its most recent earlier points. Listing history itself still reads no recorded inputs.
- `POST /api/plan/{plan}/score/movement` takes a score the page still holds from before a save and returns the movement to the plan as it is now. Nothing is stored.
- The tool server gains `get_plan_score` (`plan`), which returns `score` from the schedule; `what_if` returns `scoreMovement` with its result.

---

## 9. Out of Scope

- Comparing scores between different plans or managers. The score is for one plan over time.
- Per-plan or per-organisation weights.
- Using delivery progress or forecasts. The score describes the plan, not execution against it.
- Replacing weighted lateness inside the scheduler. Ordering rules keep their own objective.

---

## 10. Open Questions

| # | Question | Owner | Target Date | Resolution |
|---|----------|-------|-------------|------------|
| Q1 | Should the score carry a word (for example "at risk") as well as a number? | maintainer | before implementation | resolved 2026-12-09: yes, a word decided by the number (Decision 7) |
| Q2 | Should teams with no work in the plan appear in the capacity explanation as unused capacity? | maintainer | before implementation | resolved 2026-12-09: yes, listed and not scored (FR-025) |

---

## 11. Decision Record

### Decision 1: A weighted sum of four components

**Context:** The score has to move when a manager makes a small improvement,
stay readable, and never fall when something gets better.

**Decision:** We will compute the score as a weighted sum: Delivery 40,
Capacity 30, Flow 15, Certainty 15.

**Alternatives considered:**
- Grade by the worst component: rejected, it does not move until the worst
  problem is solved, so most improvements are invisible.
- Reuse weighted lateness: rejected, it is zero without target dates,
  unbounded and lower-is-better.
- Multiply the components: rejected, one component at zero hides progress in
  the others.

**Consequences:** A plan can score moderately while one team is severely
overloaded. Naming the biggest drag beside the number is what keeps that
visible.

### Decision 2: Without a target date, the end of the period is the date

**Context:** Many plans carry no target dates, and the score must still mean
something for them.

**Decision:** We will measure an initiative with no target date against the
end of the plan's period, and say so in its reason.

**Alternatives considered:**
- Leave undated initiatives out of Delivery: rejected, a plan with no dates
  would score full marks for delivery.
- Count them as late: rejected, it punishes a plan for a missing input the
  Certainty component already accounts for.

**Consequences:** Setting a target date later than the period can raise
Delivery. The tooltip states which date was used and why, so that is visible.

### Decision 3: Partial credit for late initiatives

**Context:** With on time as yes or no, pulling an initiative from a year late
to a month late would not move the score.

**Decision:** We will give a late initiative credit that falls in a straight
line with the weeks it is late and reaches zero at one full period late.

**Alternatives considered:**
- Yes or no: rejected for the reason above.
- No lower bound: rejected, one very late initiative would dominate.

**Consequences:** Delivery is not the plain "share on time" figure. The count
of initiatives on time is shown beside it.

### Decision 4: Fixed weights, a rule version, and history scored by the current rule

**Context:** A score that can be tuned per plan cannot be trusted as a trend,
and the rule will change as it is used. Plan history records a plan's inputs,
not its computed schedule.

**Decision:** We will fix the weights for every plan, stamp each score with
the version of the rule, and compute the score of an earlier point from its
recorded inputs with the current rule.

**Alternatives considered:**
- Configurable weights: rejected, a manager could raise a score without
  changing the plan.
- Store each point's score when it is recorded and refuse to compare across
  rule versions: rejected, history points are written without a schedule, so
  nothing could compute the score at that moment, and a trend that breaks at
  every rule change is less useful than one that is always comparable.

**Consequences:** After a rule change, the score shown for an old point can
differ from the number someone quoted at the time. The rule version is shown
in the guide's account of the score so that is explainable.

### Decision 5: Scope is shown, not scored

**Context:** Removing work raises the score. That is sometimes the right fix
and sometimes a way to flatter the number.

**Decision:** We will not penalise scope changes, and will always state scope
beside the score and scope change beside a movement.

**Alternatives considered:**
- Penalise removed scope: rejected, descoping is a legitimate remedy the
  product already recommends.

**Consequences:** Reading the score honestly needs the scope line; it must
never be dropped from a place the score appears.

### Decision 6: Reasons are produced with the score

**Context:** The page, the tool server and the guide must explain a result in
the same words.

**Decision:** We will have the engine produce each reason with the score, and
have tooltips and the tool server display it unchanged.

**Alternatives considered:**
- Compose reasons in the page: rejected, the tool server would need a second
  copy that drifts.

**Consequences:** Reason wording is part of the engine's tested output.

### Decision 7: A word for each range of the score

**Context:** A number alone does not tell a manager whether 55 is acceptable.

**Decision:** We will show one word with the number, decided by the number
alone: On track from 80, Needs attention from 60, At risk from 40, Critical
below 40. The ranges are the same for every plan.

**Alternatives considered:**
- Number only: rejected by the product owner, the word is what a manager
  repeats in a meeting.
- Decide the word from the worst component: rejected, the word and the number
  could then disagree.
- Ranges set per organisation: rejected for the reason weights are fixed
  (Decision 4).

**Consequences:** A plan one point either side of a boundary reads
differently, so a movement that changes the word says so. The ranges are part
of the rule version.

### Decision 8: Capacity and load count what is left of work in flight

**Context:** An initiative can be marked in flight with a percentage done.
The schedule places only what is left. The Capacity component, the load in
the Dependencies view and the number in a team's circle counted the full
estimate, so a team three quarters through a 40-week initiative read as
asked for 40 weeks, not 10. A plan with carryover scored lower than its
schedule justified, and the diagram and the timeline disagreed.

**Decision:** We will count, for an initiative in flight, each team's
estimate less the share already done, everywhere a team's demand is totalled:
the plan score's Capacity, the load in the Dependencies view, its what-if
loads and the lead times and "fits" verdicts the what-if derives from them,
and the number and size of a team's circle. A team's reason and the diagram
say how many weeks were left out. Scope beside the score stays the weeks
entered, so entering progress never reads as scope removed (Decision 5).
This is scoring rule version 2.

**Alternatives considered:**
- Change the plan score only: rejected, the diagram and the score would then
  disagree about the same team.
- Keep the full estimate and explain it: rejected, a manager reading "5 times
  capacity" for a nearly finished team acts on a wrong number.
- Progress per team, not per initiative: out of scope; Conway records one
  percentage per initiative, entered by hand.

**Consequences:** Plans with work in flight score higher and show lower
loads and shorter what-if lead times; plans without are unchanged. Earlier
points in history are rescored under version 2 (Decision 4, FR-018), so
history stays comparable. Only a score a page still holds from before the
change can be on version 1, and the movement route refuses to compare it. The
numbers are only
as accurate as the percentage a person entered, and it applies to every team
on the initiative alike. Progress entered on an initiative not marked in
flight is ignored, as it is by the schedule.

---

## 12. Success Metrics

| Metric | Current | Target | How to Measure |
|--------|---------|--------|----------------|
| Plan changes that show whether the plan got better | none | every save and preview | Browser journey over save, drag preview and what-if |
| Score points traceable to a named initiative or team | n/a | all | Spec summing contributions to the component values |
| Places the score appears without its scope | n/a | zero | Browser journey over each view |

---

## Review Checklist

- [x] Problem is clearly stated and justified
- [x] User stories represent real user value
- [x] Acceptance criteria are in Given/When/Then format
- [x] Edge cases and error scenarios are covered
- [x] Requirements use MUST/SHOULD/MAY language
- [x] Non-functional requirements have measurable thresholds
- [x] Out of Scope is explicit
- [x] Open questions are marked, owned, and time-bound
- [x] No implementation details in the requirements (WHAT/WHY, not HOW)
- [x] AI can read this spec (markdown, in the repo)
