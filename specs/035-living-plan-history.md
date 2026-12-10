# Living plan history

**Status:** In Progress
**Author(s):** Anoop Gopalakrishnan, Claude Code
**Date:** 2026-11-18
**Story/Ticket:** Maintainer request: keep one plan alive through changes and review its journey over a chosen period
**Sprint/Cycle:** Planning and execution

---

## 1. Overview

A plan changes all year: initiatives arrive and leave, priorities move, scope
grows and target dates shift. Conway will keep a history of each plan
automatically and show what changed between any two points in it, so a manager
can maintain one living plan and later review its journey instead of keeping
dated copies.

This spec covers the whole direction and delivers it in increments. Increment 1
is automatic checkpoints plus a readable comparison between any two points.

---

## 2. Problem

The working plan autosaves by overwriting. Nothing records what the plan said
last month, what changed, or why a commitment moved. The only durable record is
an agreement, and saving one is a deliberate step that managers skip while a
plan is still being negotiated.

A review of one deployment found 30 plans and no saved agreement. Managers kept
history by copying plans and putting the date in the name, including eight
copies of one plan in a single day. Copies cannot be compared in the product,
so the question "what changed between these two versions?" is answered by
reading two tables side by side.

Example: a manager maintains a half-year plan for Atlas and Beacon. In week 6 a
new initiative arrives, another drops two places and Beacon's estimate for a
third doubles. At the half-year review somebody asks why the third initiative
finished nine weeks after the date first discussed. Today nobody can answer
from Conway: the working plan shows only the latest inputs.

Without this, Conway describes a plan at one instant. The agreement, execution
review and prediction features all depend on a habit the product does not
support.

---

## 3. User Stories

### Story 1: History without remembering to save

**As a** manager
**I want** Conway to keep earlier states of my plan automatically
**So that** I have a record even when I never saved an agreement

### Story 2: See what changed between two points

**As a** manager
**I want** to choose two points in a plan's history and read what changed
**So that** I can explain movement in scope, priority and commitments

### Story 3: Trust the comparison

**As a** manager preparing a review
**I want** unknown and unscheduled work to stay visibly unknown
**So that** a missing placement is never reported as an improvement

### Story 4: Review the journey over a period (later increment)

**As a** manager at the end of a period
**I want** a summary of the plan's journey between two dates
**So that** I can see how each commitment moved and what was delivered

### Story 5: Explain why a change was made (later increment)

**As a** manager
**I want** each change recorded with its author and an optional reason
**So that** the history explains decisions as well as differences

---

## 4. Acceptance Criteria

### Story 1: History without remembering to save

**AC 1.1: A changed plan keeps its previous day's state**

> Given a plan with teams and initiatives whose inputs last changed on an earlier UTC day
> When any planning input of that plan changes
> Then a checkpoint holding the inputs as they stood before the change exists,
> dated with the time those inputs last changed

**AC 1.2: At most one checkpoint per day of change**

> Given a plan that already changed today
> When its inputs change again today
> Then no further checkpoint is created

**AC 1.3: Saves that change nothing create nothing**

> Given a plan whose inputs last changed on an earlier day
> When a save writes the same teams, initiatives, settings, period length and capacity loss,
> changes only the site table, or only records that the planner dismissed a setup card
> Then no checkpoint is created, and the next real change that day still preserves the earlier state

**AC 1.4: Plans still being set up are not recorded**

> Given a plan with no teams or no initiatives
> When its inputs change
> Then no checkpoint is created

**AC 1.5: Every way of changing a plan is covered**

> Given a populated plan last saved on an earlier day
> When its inputs change through an upload, an in-app edit, a timeline edit, an
> applied remedy, a linked sheet or an assumptions change
> Then AC 1.1 holds without that feature doing anything itself

**AC 1.6: History follows the plan**

> Given a plan with checkpoints
> When the plan is deleted
> Then its checkpoints are deleted

**AC 1.7: A copied plan starts its own history**

> Given a scenario copy of a populated plan
> When the copy is edited on the day it was made
> Then no checkpoint is created, and a change on a later day preserves the copy's
> state dated when it was last changed

### Story 2: See what changed between two points

**AC 2.1: History lists every point**

> Given a plan with checkpoints and agreements
> When the manager opens History
> Then the working plan is listed first as the current state, followed by each
> checkpoint and agreement newest first, every point with its kind and time

**AC 2.2: Initiative changes are itemised**

> Given two points where an initiative's stated priority, target date and one
> team's estimate differ
> When they are compared
> Then that initiative lists each change with its earlier and later value

**AC 2.3: Added and removed initiatives are listed separately**

> Given an initiative present at only one of the two points
> When they are compared
> Then it appears as added or removed, not as movement

**AC 2.4: Team and setting changes are itemised**

> Given two points where a team's tracks and the plan's WIP model differ
> When they are compared
> Then both changes are listed with their earlier and later values

**AC 2.5: Commitment movement is shown for each initiative**

> Given an initiative scheduled at both points
> When they are compared
> Then its start and commitment at each point and the commitment movement are shown

**AC 2.6: A plan with no earlier point says so**

> Given a plan with no checkpoint and no agreement
> When the manager opens History
> Then the view explains when the first checkpoint will appear and offers no comparison

### Story 3: Trust the comparison

**AC 3.1: Unscheduled work has no dates**

> Given an initiative unscheduled at one of the two points
> When they are compared
> Then that point shows "not scheduled", no movement is calculated and the
> initiative is counted as newly unscheduled or newly scheduled

**AC 3.2: A changed period start compares calendar dates**

> Given two points with different period starts
> When they are compared
> Then commitment movement is the difference between calendar dates, not week numbers

**AC 3.3: Movement is withheld without a common basis**

> Given one point with a period start and one without
> When they are compared
> Then movement is reported as not comparable with the reason, and initiatives
> with no input change are not listed as moved

**AC 3.4: No difference goes unreported**

> Given two points whose stored inputs differ in a field that has no named change
> When they are compared
> Then the affected initiative, team or settings group reports an unclassified change,
> also when a named change sits beside it. The three scheduling flags that record
> what the planner has seen (Decision 5) are not inputs and are not reported.

**AC 3.5: Recomputed results are labelled**

> Given any comparison
> When it is displayed
> Then it states that dates were recomputed from the stored inputs by the current scheduler

---

## 5. Functional Requirements

| ID | Requirement | Priority |
|----|------------|----------|
| FR-001 | The system MUST preserve a populated plan's inputs as a checkpoint before the first input change on a later UTC day than their previous change | MUST |
| FR-002 | A checkpoint MUST hold teams, initiatives, scheduling settings, period length and capacity loss, and the time those inputs last changed | MUST |
| FR-003 | Checkpoint creation MUST NOT depend on the feature that changes the plan | MUST |
| FR-004 | Checkpoints MUST be immutable and MUST be deleted with their plan | MUST |
| FR-005 | The system MUST list a plan's working state, checkpoints and agreements as one ordered history | MUST |
| FR-006 | The system MUST compare any two distinct history points of the same plan | MUST |
| FR-007 | A comparison MUST itemise added and removed initiatives, and per-initiative changes to priority, target date, team estimates, participating teams and dependencies | MUST |
| FR-008 | A comparison MUST itemise added, removed and changed teams and changed plan settings | MUST |
| FR-009 | A comparison MUST report an unclassified change whenever stored inputs differ without a named change. The three scheduling flags that record what the planner has seen (Decision 5) are not inputs and are exempt | MUST |
| FR-010 | A comparison MUST show each initiative's start and commitment at both points and MUST NOT calculate movement for unscheduled work | MUST |
| FR-011 | Movement MUST use calendar dates when both points have a period start, week numbers when neither has, and MUST be withheld otherwise | MUST |
| FR-012 | A comparison MUST summarise counts of added, removed, reprioritised, retargeted and rescoped initiatives, and of commitments that moved later, moved earlier, became unscheduled or became scheduled | MUST |
| FR-013 | History access MUST follow the plan's existing access rule | MUST |
| FR-014 | History MUST be read-only: opening or comparing MUST NOT change the plan, an agreement or a checkpoint | MUST |
| FR-015 | The user guide MUST explain checkpoints, the comparison calculations and their limits, and the launch MUST be registered as a feature announcement | MUST |
| FR-016 | The system SHOULD summarise a plan's journey across a chosen period, including each commitment's movement across checkpoints | SHOULD (increment 2) |
| FR-017 | The system SHOULD record each change with its author and an optional reason | SHOULD (increment 3) |
| FR-018 | The system SHOULD let a scenario copy be compared with and promoted into its parent plan | SHOULD (increment 4) |

---

## 6. Non-Functional Requirements

| ID | Requirement | Threshold | How to Verify |
|----|------------|-----------|---------------|
| NFR-001 | Storage growth per plan | At most one checkpoint per UTC day on which inputs changed | Integration spec for AC 1.2 |
| NFR-002 | Listing cost | The history list reads no stored inputs | Query inspection; list returns metadata only |
| NFR-003 | Comparison cost | Two schedule computations per comparison, none on list | Code inspection |
| NFR-004 | Layout | No horizontal page scroll at 360px width | Browser check |

---

## 7. Data Model

### Entities

**Plan** (one added field)
- inputsChangedAt: unix seconds — when teams, initiatives, scheduling settings,
  period length or capacity loss last changed. Day boundaries for checkpoints
  are read from this field, never from the plan's general update time, which
  site edits and unchanged saves also move (AC 1.3).
  - Existing plans start with their update time; a plan created populated (a
    scenario copy) starts with its creation time. For an existing plan that
    value is an upper bound on its last input change, because the update time
    may have been moved by a site edit or an unchanged save. If that happened
    on the day of the plan's next input change, the checkpoint for the earlier
    state is missed once; later days are unaffected.
  - It moves only when an input changes, and never backwards: a late-arriving
    save carrying an older time leaves it where it is.

**PlanCheckpoint**
- id: integer — identity within the checkpoint table
- planId: text — owning plan
- capturedAt: unix seconds — when the preserved inputs last changed
- horizonWeeks, capacityLoss: numbers — plan period settings
- teams, initiatives, scheduling: JSON — the stored inputs

**HistoryPoint** (read model)
- ref: `working`, `checkpoint:<id>` or `agreement:<id>`
- kind: working | checkpoint | agreement
- at: unix seconds
- name, active: agreement only

### Relationships

- Plan has many PlanCheckpoint; deleting the plan deletes them
- (planId, capturedAt) is unique

---

## 8. API Contract

| Method | Path | Description | Request | Response |
|--------|------|-------------|---------|----------|
| GET | /api/plan/{id}/history | The working plan first, then earlier points newest first | — | `{points: HistoryPoint[]}` |
| GET | /api/plan/{id}/history/compare?from=&to= | What changed from one point to another | two refs | `{from, to, changes: PlanChanges}` |

`PlanChanges` holds a summary, added and removed initiative names, per-initiative
changes with schedule positions at both points, team changes and setting changes.
Errors: 400 for a missing, unknown or repeated ref; 403 and 404 as for the plan.

---

## 9. Out of Scope

- Recording who made a change or why (increment 3)
- A period journey summary and per-initiative drift chart (increment 2)
- Delivered-versus-promised using execution evidence (increment 2)
- Following an initiative into the next period's plan
- Detecting renames: a renamed initiative or team reads as removed and added
- Restoring a checkpoint into the working plan
- Site table changes, which do not affect the schedule
- Retention limits and pruning

---

## 10. Open Questions

| # | Question | Owner | Target Date | Resolution |
|---|----------|-------|-------------|------------|
| Q1 | [NEEDS CLARIFICATION] Should checkpoints be pruned, for example thinning to weekly after 90 days? | Maintainer | Increment 2 | pending |
| Q2 | [NEEDS CLARIFICATION] Should initiatives get a stable identity so renames and period roll-over can be followed? | Maintainer | Increment 2 | pending |
| Q3 | [NEEDS CLARIFICATION] Should day boundaries use the plan's timezone instead of UTC? | Maintainer | Increment 2 | pending |
| Q4 | [NEEDS CLARIFICATION] Where does this sit in the roadmap order relative to items 6 and 8, which it overlaps? | Maintainer | Increment 2 | partly resolved: the maintainer asked on 2026-11-18 for increment 1 to be built and proposed ahead of the listed order; where the remaining increments sit relative to items 6 and 8 is pending |

---

## 11. Decision Record

### Decision 1: Checkpoint automatically, separately from agreements

**Context:** Agreements already freeze inputs and a schedule, but they are a
commitment, they drive execution variance, and managers were not saving them.

**Decision:** We will keep automatic checkpoints in their own table and show
them beside agreements in one history. Agreements keep their meaning.

**Alternatives considered:**
- Save an automatic agreement — rejected because an unreviewed state would
  become the reference for execution variance and crowd the agreement list.
- Prompt the manager to save more often — rejected because the evidence is that
  the prompt-free path is the one people take.

**Consequences:** History exists without effort. Two tables hold frozen inputs.

### Decision 2: Preserve the last state of each day, at the moment of the next change

**Context:** A checkpoint per save would record every drag on the timeline. A
scheduled job would need a worker and would record plans nobody touched.

**Decision:** We will write a checkpoint of the previous state when a populated
plan's inputs first change on a later UTC day than their previous change. The
plan row records when its inputs last changed, separately from its general
update time, so a site edit or an unchanged save cannot hide a day's state. The working plan is
always available as the newest point.

**Alternatives considered:**
- Checkpoint on a timer — rejected because it adds a background worker and
  stores unchanged plans.
- Checkpoint every save — rejected because of volume and noise.
- Checkpoint the new state after a change — rejected because the last edit of a
  session would be missed until the next one.

**Consequences:** History has day granularity. Several changes in one day merge
into one step. A plan that never changes again has no checkpoint for its final
state, which is the working plan.

### Decision 3: Enforce checkpoints in the database

**Context:** Seven statements in three files update plan inputs today, and new
features keep adding more. A helper each one must call can be forgotten, and
the failure is silent missing history.

**Decision:** We will create checkpoints with a `BEFORE UPDATE` trigger on the
plans table that compares the old and new input columns.

**Alternatives considered:**
- A Go helper called by each update — rejected because coverage would depend on
  every future author remembering it.
- Wrapping all plan writes in one Go function — rejected for this increment as
  a larger refactor of working code; it remains possible later.

**Consequences:** No write path can skip history, and unchanged saves are
detected for free. The behaviour is less visible in Go code, so the migration
and the DB access file document it and an integration spec pins it.

### Decision 4: Store inputs and recompute the schedule when comparing

**Context:** The trigger sees stored inputs, not a computed schedule. The
scheduler is deterministic for given inputs.

**Decision:** We will store inputs only and recompute both schedules at
comparison time, for checkpoints and agreements alike, and label the result.

**Alternatives considered:**
- Store the schedule in each checkpoint — rejected because the database cannot
  compute it and a second write path would reintroduce the coverage problem.
- Use an agreement's stored schedule but recompute checkpoints — rejected
  because one comparison would mix two scheduler versions.

**Consequences:** A scheduler change can alter the dates shown for an old
point. The view states that dates are recomputed. An agreement's own stored
schedule remains the record of what was agreed.

### Decision 5: Compare typed fields and catch everything else

**Context:** A hand-written field list rots: a new input field would change
schedules while the history reported no change.

**Decision:** We will name the changes managers ask about and add an
unclassified change whenever the stored JSON of an initiative, team or settings
group differs with no named change. Settings are compared key by key. Three
stored flags that record what the planner has seen, not what the scheduler is
given, are excluded: the time an ordering was accepted and the two setup-card
acknowledgements.

**Alternatives considered:**
- A generic JSON diff only — rejected because "work.Beacon.weeks: 4 → 8" is not
  how a manager reads scope.
- Named fields only — rejected for the reason in the context.

**Consequences:** New fields surface as unclassified until they are named.

### Decision 6: Refuse movement without a common basis

**Context:** The agreement comparison documents two limits: unplaced work can
read as week 0 and look like an improvement, and a changed period start hides
calendar movement.

**Decision:** We will calculate movement only for work scheduled at both
points, in calendar days when both have a period start and in weeks when
neither has, and withhold it otherwise with a reason.

**Alternatives considered:**
- Reuse the existing agreement comparator — rejected because it has both limits.

**Consequences:** Some rows show no movement figure. The existing comparator is
unchanged; replacing it is a later decision.

### Decision 7: Named versions are specified separately

**Context:** Checkpoints are automatic and at most one per day, so two
arrangements tried on the same day cannot be compared, and a checkpoint has no
name.

**Decision:** We will add deliberate, named versions as a third kind of
history point, specified in `specs/041-named-plan-versions.md`. This spec's
checkpoints and their one-per-day bound (NFR-001) are unchanged.

**Alternatives considered:**
- Relax the one-per-day rule — rejected because it bounds automatic storage
  and no automatic rule can tell which intermediate state a manager wants.

**Consequences:** History lists three kinds of point. Storage per plan is
bounded by this spec's NFR-001 plus the version limit in spec 041.

---

## 12. Success Metrics

| Metric | Current | Target | How to Measure |
|--------|---------|--------|----------------|
| Plans with at least two history points | 0 | Most plans edited on more than one day | Count plans with checkpoints |
| Dated copies of a plan | Common | Declining | Plans per owner created by scenario copy or with dates in the name |
| History comparisons opened | 0 | Used in period reviews | Usage analytics event |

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
