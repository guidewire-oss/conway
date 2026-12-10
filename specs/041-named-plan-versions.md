# Named plan versions

**Status:** Implemented (first increment; restoring a version is a later increment; two known gaps are listed in section 10)
**Author(s):** Anoop Gopalakrishnan, Claude Code
**Date:** 2026-12-09
**Story/Ticket:** Maintainer request: let a manager keep a state of the plan on purpose, so two rounds of changes can be compared
**Sprint/Cycle:** Planning and execution

---

## 1. Overview

A manager improving a plan tries several arrangements in one sitting. Conway
will let them keep the plan as it stands under a name of their choosing, and
compare that named version with any other point in the plan's history.

This extends the plan history of `specs/035-living-plan-history.md`. Automatic
checkpoints stay as they are; a named version is a third kind of history point
beside checkpoints and agreements.

---

## 2. Problem

Plan history keeps one automatic checkpoint per day of change
(`specs/035-living-plan-history.md:94`). That is enough to review a plan's
journey across weeks. It is not enough while iterating:

- Two arrangements tried on the same day cannot be compared with each other,
  because only the state before the day's first change is kept.
- A checkpoint has a date and no name. "The plan before the platform work was
  pulled forward" has to be found by remembering when that was.
- An agreement can be saved at will and has a name, but it means a commitment
  and drives execution variance. Saving one as a marker changes what the plan
  is measured against.

The plan score (`specs/039-plan-score.md`) makes this sharper. A manager can
see that the score moved after one change, but cannot hold "Option A" and
"Option B" side by side and see which scores better and why.

---

## 3. User Stories

### Story 1: Keep this state on purpose

As a manager iterating on a plan, I want to save the plan as it stands under a
name, so that I can return to that point in a comparison later.

### Story 2: Compare the options I tried

As a manager, I want to compare a named version with the working plan, with
another named version, or with any checkpoint or agreement, so that I can see
what differs and which state is more deliverable.

### Story 3: Keep the list useful

As a manager, I want to remove versions I no longer need and be told plainly
when one cannot be saved, so that the history stays readable.

### Story 4: Ask the assistant about my versions

As a manager using an assistant, I want it to list my named versions and
compare them, so that I can ask "what changed between Option A and now".

---

## 4. Acceptance Criteria

### Story 1: Keep this state on purpose

**AC 1.1: A version keeps the saved plan under a name**

> Given a plan with teams and initiatives that I may edit
> When I choose Save a version and enter the name "Before moving Atlas"
> Then history lists a version with that name and the time I saved it, holding
> the plan's inputs as they were saved at that moment

**AC 1.2: Several versions on one day**

> Given a plan with a version saved today
> When I change the plan and save another version today
> Then both versions are listed and can be compared with each other

**AC 1.3: A version does not change the plan or its other history**

> Given a plan with checkpoints and an active agreement
> When I save a version
> Then the working plan, its checkpoints, its agreements and the active
> agreement are unchanged, and the next day's automatic checkpoint is still made

**AC 1.4: A version is not a commitment**

> Given a plan with a saved version and no agreement
> When I open the execution review
> Then it reports no agreement, exactly as before the version was saved

**AC 1.5: Unsaved trial changes are not included**

> Given what-if levers applied in the Dependencies view and not saved
> When I choose Save a version
> Then the dialog says the version holds the saved plan and that the trial
> changes on screen are not part of it

### Story 2: Compare the options I tried

**AC 2.1: Versions appear in one history**

> Given a plan with checkpoints, agreements and versions
> When I open History
> Then every point is listed newest first with its kind, and each version shows
> its name

**AC 2.2: Any two points compare**

> Given two versions "Option A" and "Option B"
> When I compare them
> Then I see the same itemised changes and commitment movement as for any other
> two history points, named "Option A" and "Option B"

**AC 2.3: The score movement between versions is shown**

> Given two versions scored under the same scoring rule version
> When I compare them
> Then the comparison shows the plan score at each, the change per component
> and the largest cause, as it does for other points

### Story 3: Keep the list useful

**AC 3.1: A name is required and readable**

> Given the Save a version dialog
> When I leave the name empty, or enter more than 80 characters
> Then nothing is saved and the dialog says what a name needs

**AC 3.2: A repeated name is refused**

> Given a version named "Option A"
> When I save another version named "option a"
> Then nothing is saved and the message says a version with that name exists
> and to choose another name or delete the earlier one

**AC 3.3: An unchanged plan is not saved twice**

> Given a version "Option A" and no input change since it was saved
> When I choose Save a version
> Then nothing is saved and the message says the plan has not changed since
> "Option A"

**AC 3.4: A plan still being set up cannot be versioned**

> Given a plan with no teams or no initiatives
> When I choose Save a version
> Then nothing is saved and the message says a version needs at least one team
> and one initiative

**AC 3.5: The limit is stated**

> Given a plan with 50 versions
> When I choose Save a version
> Then nothing is saved and the message says the plan holds 50 versions, the
> most allowed, and to delete one first

**AC 3.6: A version can be deleted**

> Given a version I may delete
> When I delete it and confirm
> Then it leaves the history, and the working plan, checkpoints, agreements and
> other versions are unchanged

**AC 3.7: Read-only access cannot save or delete**

> Given a person who may open the plan and may not edit it
> When they open History
> Then they see and can compare versions, the Save a version and delete controls
> are absent, and a direct request is refused with the reason

**AC 3.8: A failed save says so**

> Given the Save a version dialog
> When the request fails
> Then the dialog stays open with the name kept, says the version was not
> saved, and offers to try again

### Story 4: Ask the assistant about my versions

**AC 4.1: The tools list versions**

> Given a plan with versions
> When an assistant calls `list_history`
> Then each version is returned with its kind, name, time and reference

**AC 4.2: The tools compare versions and cannot create them**

> Given an access token
> When an assistant calls `compare_history` with a version reference
> Then the comparison is returned, and no tool or token request can save or
> delete a version

---

## 5. Functional Requirements

| ID | Requirement | Priority |
|----|-------------|----------|
| FR-001 | A person who may edit a plan MUST be able to save its current saved inputs as a named version at any time | MUST |
| FR-002 | A version MUST hold the same inputs a checkpoint holds, its name, the time it was saved and who saved it | MUST |
| FR-003 | Versions MUST be immutable and MUST be deleted with their plan | MUST |
| FR-004 | Saving a version MUST NOT change the working plan, a checkpoint, an agreement or which agreement is active, and MUST NOT count as a commitment anywhere | MUST |
| FR-005 | A version name MUST be 1 to 80 characters after trimming and MUST be unique within the plan without regard to letter case | MUST |
| FR-006 | The system MUST refuse a version whose inputs equal those of the plan's most recent version, naming that version | MUST |
| FR-007 | The system MUST refuse a version of a plan with no teams or no initiatives | MUST |
| FR-008 | A plan MUST hold at most 50 versions | MUST |
| FR-009 | Every refusal MUST state its reason and what the person can do next, in the dialog and in the response | MUST |
| FR-010 | History MUST list versions with checkpoints and agreements in one order, each with its kind and name | MUST |
| FR-011 | A version MUST be comparable with any other history point of the same plan, with the same itemised changes, movement and score movement | MUST |
| FR-012 | A person who may edit the plan MUST be able to delete a version after confirming | MUST |
| FR-013 | Reading versions MUST follow the plan's access rule; saving and deleting MUST follow its edit rule | MUST |
| FR-014 | Access tokens and the assistant tools MUST be able to list and compare versions and MUST NOT be able to save or delete them | MUST |
| FR-015 | The Save a version control MUST be reachable from the plan head and from History, by keyboard, and MUST say when trial changes on screen are not included | MUST |
| FR-016 | The user guide MUST explain versions, how they differ from checkpoints and agreements and when to choose each, and the launch MUST be registered as a feature announcement | MUST |
| FR-017 | The system SHOULD let a version be restored into the working plan | SHOULD (later increment) |

---

## 6. Non-Functional Requirements

| ID | Requirement | Threshold | How to verify |
|----|-------------|-----------|---------------|
| NFR-001 | Storage growth per plan | At most 50 versions in addition to automatic checkpoints | Integration spec for AC 3.5 |
| NFR-002 | The limit holds under concurrent saves | Never more than 50 | Integration spec saving in parallel |
| NFR-003 | Listing cost | The history list reads no stored inputs | Query inspection |
| NFR-004 | Layout | The dialog and the history list need no horizontal page scroll at 360px width | Browser check |

---

## 7. Data Model

### Entities

**PlanVersion**
- id: integer — identity within the version table
- planId: text — owning plan
- name: text — 1 to 80 characters, unique per plan ignoring case
- savedAt: unix seconds — when the version was saved
- savedBy: text — the account that saved it
- horizonWeeks, capacityLoss: numbers — plan period settings
- teams, initiatives, scheduling: JSON — the stored inputs

**HistoryPoint** (read model, extended)
- ref: adds `version:<id>`
- kind: adds `version`
- name: agreement and version
- savedBy: version only

### Relationships

- Plan has many PlanVersion; deleting the plan deletes them
- (planId, lower(name)) is unique

---

## 8. API Contract

| Method | Path | Description | Request | Response |
|--------|------|-------------|---------|----------|
| POST | /api/plan/{id}/versions | Save the plan's saved inputs as a named version | `{name}` | `201 {point: HistoryPoint}` |
| DELETE | /api/plan/{id}/versions/{versionId} | Delete one version | — | `204` |
| GET | /api/plan/{id}/history | Unchanged, and now includes versions | — | `{points: HistoryPoint[]}` |
| GET | /api/plan/{id}/history/compare?from=&to= | Unchanged, and accepts `version:<id>` | two refs | as today |

Errors are plain sentences naming the reason and the next step: 400 for a
missing or over-long name and for a plan with no teams or initiatives; 409 for
a repeated name, an unchanged plan and a full plan; 403 for a person or token
that may not edit; 404 as for the plan or an unknown version.

---

## 9. Out of Scope

- Restoring a version into the working plan (FR-017, later increment)
- Renaming a version; delete it and save again
- A prompt after each edit asking whether to save a version (Decision 2)
- Saving trial changes that have not been saved to the plan
- Notes or a description beyond the name
- Sharing a version separately from its plan
- Changing automatic checkpoints or agreements

---

## 10. Open Questions

| # | Question | Owner | Target Date | Resolution |
|---|----------|-------|-------------|------------|
| Q1 | Is 50 versions per plan the right limit? | Maintainer | Before implementation | Resolved 2026-12-09: the maintainer accepted the proposed 50 (Decision 3) |
| Q2 | Should a version be restorable into the working plan in this increment? `specs/035-living-plan-history.md:305` leaves restoring out. | Maintainer | Before implementation | Resolved 2026-12-09: later increment, as proposed (FR-017, Decision 5) |
| Q3 | May anyone who can edit the plan delete any version, or only the person who saved it and the plan's owner? | Maintainer | Before implementation | Resolved 2026-12-09: anyone who may edit the plan, as proposed (Decision 5) |
| G1 | Known gap in FR-005: names are unique without regard to case for ASCII letters everywhere; for other letters only where the database locale folds them. | Maintainer | Later increment | Open: accepted for this increment (Decision 5 notes) |
| G2 | Known gap in AC 3.7: nobody can open a plan without being able to edit it yet, so the read-only view is met for access tokens only. | Maintainer | With plan sharing | Open: the page can hide the controls; plan sharing switches that on |

---

## 11. Decision Record

### Decision 1: A third kind of history point, not a named checkpoint or a light agreement

**Context:** History already has automatic checkpoints and deliberate
agreements. A manager wants a deliberate, named state with no commitment
attached.

**Decision:** We will add versions as their own kind, stored separately, and
list them in the same history.

**Alternatives considered:**
- Let a manager name an automatic checkpoint — rejected because a checkpoint
  holds the state before a day's first change, which is rarely the state the
  manager wants to keep, and at most one exists per day.
- Save an agreement and mark it as not a commitment — rejected because every
  reader of agreements, including execution variance, would need to learn the
  exception.

**Consequences:** One more kind to explain in the guide. Checkpoints and
agreements keep their meaning unchanged.

### Decision 2: An explicit action, not a prompt on each edit

**Context:** The maintainer asked whether Conway should ask, when a change is
saved, whether to keep it as a version.

**Decision:** We will offer Save a version as an action the manager chooses,
in the plan head and in History, and will not prompt after edits.

**Alternatives considered:**
- Ask after each save — rejected because an iteration is many small saves from
  several places (the initiative editor, timeline drags, priority pins,
  uploads), so the question would be dismissed by habit and would fill history
  with near-identical versions.
- Ask only in the initiative editor — rejected because it would cover one of
  several ways to change a plan and would suggest the others are not kept.

**Consequences:** A manager has to remember to save a version before trying an
alternative. The automatic checkpoint remains the safety net for the day
before.

### Decision 3: Bound growth with a per-plan limit and refuse duplicates

**Context:** Automatic checkpoints are bounded to one per day
(`specs/035-living-plan-history.md:240`). Versions are saved at will.

**Decision:** We will allow at most 50 versions per plan, refuse a version
identical to the most recent one, and require names to be unique within the
plan.

**Alternatives considered:**
- No limit — rejected because each version stores the plan's full inputs.
- Drop the oldest version when the limit is reached — rejected because it
  deletes something a manager kept on purpose without asking.

**Consequences:** A manager at the limit must delete a version first. The
refusal says so.

### Decision 4: Versions hold the saved plan only

**Context:** The Dependencies view applies what-if levers that are not saved.

**Decision:** A version holds the plan as saved. The dialog says when trial
changes on screen are not part of it.

**Alternatives considered:**
- Save the trial state as the version — rejected because the version would
  hold a state the plan never had, and comparisons with it would not match
  anything a manager can reopen.

**Consequences:** To keep a trial arrangement, a manager saves it to the plan
first, then saves a version.

### Decision 5: Anyone who may edit may delete; restoring waits

**Context:** Two questions were open before implementation: who may delete a
version, and whether a version can be put back as the working plan. Today
the people who may edit a plan are its owner and administrators.

**Decision:** We will let anyone who may edit the plan delete any of its
versions, after confirming, and will not offer restoring in this increment.
A version records who saved it, so the list shows whose it is.

**Alternatives considered:**
- Only the person who saved a version, and the plan's owner, may delete it —
  rejected because the limit is per plan, so one person's forgotten versions
  would block everyone else from saving.
- Restore now — rejected because restoring overwrites the working plan, and
  plan history leaves restoring out for the same reason; it needs its own
  design for what happens to the state being replaced.

**Consequences:** A deleted version cannot be recovered. To return to a
version's arrangement today, a manager compares it with the working plan and
re-enters the differences.

**Implementation notes (not requirements):** a save is refused for the first
of these that applies, so each case has one message: the name is not valid;
the plan has no teams or no initiatives; the plan holds 50 versions; the name
is already used; the plan equals its most recent version. A repeated name is
therefore always reported as that, and a full plan is told to delete a version
before it is told anything else it would also need to change. The usage event for a comparison that includes a version
(section 12) is not recorded yet; saves and deletes are. Today everyone who
may open a plan may edit it, so the read-only half of AC 3.7 is met for access
tokens only; the page has the switch that hides the controls, and nothing
turns it yet; plan sharing, specified separately, will. Name uniqueness without
regard to case relies on the database's `lower()`, which folds non-ASCII
letters only when the database locale does.

---

## 12. Success Metrics

| Metric | Current | Target | How to Measure |
|--------|---------|--------|----------------|
| Plans with at least one version | 0 | Plans under active iteration | Count plans with versions |
| Comparisons that include a version | 0 | Used when choosing between arrangements | Usage analytics event |
| Dated or lettered copies of a plan | Common | Declining | Plans per owner created by scenario copy |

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
