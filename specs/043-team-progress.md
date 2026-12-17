# Progress per team on an initiative

**Status:** Implemented (first increment; team progress in an uploaded sheet is a later increment)
**Author(s):** Anoop Gopalakrishnan, Claude Code
**Date:** 2026-12-17
**Story/Ticket:** Maintainer request: let each team enter how far along it is on an initiative, have that set what the team has left, and roll it up to the whole initiative
**Sprint/Cycle:** Planning and execution

---

## 1. Overview

An initiative in flight carries one percentage done. Conway will also accept a
percentage from each team working on it. A team's own figure decides how much
of that team's work is left; the initiative shows an overall figure worked out
from its teams.

This extends the in-flight progress of `specs/039-plan-score.md` (Decision 8),
which counts only the remaining work of initiatives in flight.

---

## 2. Problem

Teams on one initiative are rarely equally far along. One team may have
finished its part while another has not started. With one percentage for the
whole initiative:

- A team that is finished still shows work left, so its load, its circle in
  the Dependencies view and the plan score's Capacity are too high.
- A team that has not started is credited with progress it has not made, so
  its slice in the schedule is too short and the commit week is too early.
- The person entering the figure has to pick one number that is wrong for
  every team.

---

## 3. User Stories

### Story 1: Enter each team's progress

As someone who can edit a plan, I want to enter a percentage done for each
team on an initiative, so that the plan reflects where each team is.

### Story 2: See what each team has left

As a manager, I want each team's remaining work, load and schedule slice to
follow that team's own progress, so that capacity and dates are believable.

### Story 3: See the initiative as a whole

As a manager, I want one overall figure for the initiative worked out from its
teams, so that I can read progress without adding the teams up myself.

---

## 4. Acceptance Criteria

### Story 1: Enter each team's progress

- AC 1.1: Given an initiative with work on two teams, when I open its edit
  dialog, then I see one progress field per team beside that team's weeks.
- AC 1.2: Given I enter 100 for one team and leave the other blank, when I
  save, then the first team's figure is stored and the second team has none.
- AC 1.3: Given a team has its own figure, when I empty that field and save,
  then the team has no figure of its own again.
- AC 1.4: Given a value below 0, above 100 or not a number, when I save, then
  nothing is stored and the message names the team and the allowed range.
- AC 1.5: Given a team that has no work on the initiative, when a figure is
  sent for it, then nothing is stored and the message says that team has no
  work on the initiative.
- AC 1.6: Given I may not edit the plan, when I open the dialog, then the
  existing access rules apply unchanged; this feature adds no new permission.

### Story 2: See what each team has left

- AC 2.1: Given an initiative in flight where a team has its own figure, then
  that team's remaining work is `weeks x (1 - the team's figure)` in the
  schedule, in team load, in the Dependencies view and in the plan score.
- AC 2.2: Given an initiative in flight where a team has no figure of its own,
  then that team's remaining work uses the initiative's figure, as before.
- AC 2.3: Given an initiative not marked in flight, then no progress figure,
  the initiative's or a team's, reduces any work, as before.
- AC 2.4: Given a team at 100, then it has no weeks left in the schedule for
  that initiative and adds nothing to its team's load.
- AC 2.5: Given a plan where no team has a figure of its own, then every
  load, date, verdict and plan score is identical to the result before this
  feature. The one addition is the overall figure on the schedule result
  (FR-009).
- AC 2.6: Given a team's weeks are resized on the timeline, then the team's
  progress figure is kept.

### Story 3: See the initiative as a whole

- AC 3.1: Given teams with weeks 10 and 30 and figures 100 and 0, then the
  overall figure is 25: weeks done divided by weeks entered.
- AC 3.2: Given one team with its own figure and one using the initiative's
  figure, then the overall figure weights each by its weeks.
- AC 3.3: Given no team has a figure of its own, then the overall figure
  equals the initiative's figure.
- AC 3.4: Given the dialog is open, when I change a team's figure, then the
  overall figure shown updates before I save.
- AC 3.5: Given an initiative in flight whose overall figure is 100, then the
  ready queue lists it as declared complete.
- AC 3.6: Given two points in plan history that differ in a team's figure,
  then the comparison names the team and both values.

---

## 5. Functional Requirements

| ID | Requirement | Why |
|---|---|---|
| FR-001 | Each team's work on an initiative MAY carry a progress figure from 0 to 1 | Teams progress at different rates |
| FR-002 | A team's figure, when present, MUST replace the initiative's figure for that team's remaining work | The closer source is the better one |
| FR-003 | A team with no figure MUST use the initiative's figure | Existing plans must not change |
| FR-004 | The overall figure MUST be weeks done divided by weeks entered, across teams with entered weeks | A large team's progress should weigh more than a small team's |
| FR-005 | Progress MUST count only when the initiative is in flight | Same rule as today; the schedule treats in-flight work differently |
| FR-006 | The edit dialog MUST show a field per team and the overall figure | One place to enter and read it |
| FR-007 | A refused value MUST say which team, what was wrong and what is allowed | A refusal must say why |
| FR-008 | Plan history MUST report a change to a team's figure with the team's name | A comparison must not hide it |
| FR-009 | The schedule result MUST state each in-flight initiative's overall figure, including 0 | The assistant and the page read one number from one place |

---

## 6. Non-Functional Requirements

- No migration: the figure is stored inside the plan's existing initiative
  data, and is absent for every existing plan.
- No change to the scoring rule version: a plan without team figures scores
  exactly as before (AC 2.5).

---

## 7. Data Model

### Entities

`TeamWork` (one team's work on one initiative) gains:

| Field | Type | Meaning |
|---|---|---|
| `progressPct` | number 0..1, optional | The share of this team's weeks already done. Absent means the team has no figure of its own. |

`Initiative.progressPct` is unchanged. It is the figure for every team that
has none of its own.

### Relationships

The overall figure is derived, never stored.

---

## 8. API Contract

`PATCH /api/plan/{id}/initiatives`, each initiative edit may carry:

```json
{ "initiatives": [{ "name": "Telemetry GA", "teamProgress": { "Delta": 1, "Granite": null } }] }
```

A number sets the team's figure; `null` removes it. Teams not named are left
alone. A value outside 0 to 1, or a team with no work on the initiative,
refuses the whole request with a message naming the team.

The schedule result adds `progressPct` to each initiative in flight: the
overall figure.

---

## 9. Out of Scope

- Team progress in an uploaded sheet or a linked Google Sheet.
- Reading progress from Jira evidence.
- A permission that limits a person to their own team's figure. Conway does
  not record which people belong to which team.
- Entering a team's figure from the timeline's slice panel.

---

## 10. Open Questions

None open.

| Question | Resolution |
|---|---|
| Should a re-upload of the sheet keep team figures entered in Conway? | Resolved 2026-12-17, out of scope for this increment (section 9): an upload replaces the initiatives, as it does for other attributes edited in Conway. The guide says so. Carrying team figures in a sheet is the later increment named in the Status line. |

---

## 11. Decision Record

### Decision 1: A team's figure overrides; the initiative's figure is the fallback

**Context:** Existing plans hold one figure per initiative.

**Decision:** A team's figure applies to that team only. A team without one
uses the initiative's figure.

**Alternatives rejected:** Replacing the initiative figure with team figures
only would force every team to be filled in before any progress counts, and
would change existing plans.

**Consequence:** The initiative's field keeps its label, "Progress %". Its
help text says it is the figure for any team without its own.

### Decision 2: The overall figure is weighted by weeks, and derived

**Context:** The maintainer asked that team progress "apply as an aggregate to
the entire initiative".

**Decision:** Overall = sum of weeks done / sum of weeks entered, over teams
with entered weeks. With no entered weeks it is the initiative's figure. It is
computed on read and never stored.

**Alternatives rejected:** A plain average of team percentages lets a
two-week team move the figure as much as a forty-week team. Storing the
overall figure would create a second source that can drift from the teams.

**Consequence:** The dialog shows the overall figure as text, not as a field.
The page works it out again while the dialog is open (AC 3.4); the same
example values are tested on the server and on the page so the two agree.

### Decision 3: Anyone who can edit the plan enters any team's figure

**Context:** "Each team could enter it" could mean a permission per team.

**Decision:** No new permission. The plan's edit role covers it.

**Alternatives rejected:** A per-team permission needs a record of which
people belong to which team, which Conway does not have.

**Consequence:** Accepted by the maintainer on 2026-12-17 for this increment.
The intended later step is to read team membership from the plan's roster, so
that a person changes their own team's figure, and a Conway administrator
changes any team's.

### Decision 4: Progress still counts only in flight

**Context:** `specs/039-plan-score.md` Decision 8 and the schedule ignore
progress on an initiative not marked in flight.

**Decision:** Unchanged for team figures. The dialog says so beside the
fields.

**Consequence:** A team figure on an initiative not in flight is stored and
has no effect until the box is ticked.

---

## 12. Success Metrics

- A plan with one finished team and one unstarted team on an in-flight
  initiative shows no load for the first and the full estimate for the second.
