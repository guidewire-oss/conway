# Plan Score Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Give every plan a 0 to 100 score with a word, reasons for every point, and a visible movement whenever the plan changes.

**Architecture:** The planning engine computes a `PlanScore` from the schedule it has just built and attaches it to `Schedule.Score`; a second pure function compares two scores into a `ScoreMovement`. Handlers that already hold a before and an after schedule attach the movement. The page renders both with pure HTML builders in one new module; the tool server reads `score` from the schedule response.

**Tech Stack:** Go 1.27 (`server/planning`, `server`, `mcpserver`), Ginkgo/Gomega, vanilla JS modules with Bootstrap tooltips, `node --test`, Playwright journeys launched from Go.

**Spec:** `specs/039-plan-score.md`

## Global Constraints

- Weights: Delivery 40, Capacity 30, Flow 15, Certainty 15. The same for every plan (FR-021).
- Words: On track 80 to 100, Needs attention 60 to 79, At risk 40 to 59, Critical 0 to 39 (FR-022). Never shown without the number or by colour alone (FR-023).
- `ruleVersion` is `1`.
- Initiative weight is `initiativeWeight(it)` with no lock multiplier.
- Reasons are engine output; the page and the tool server display them unchanged (Decision 6).
- Scope (initiatives counted, total weeks) appears wherever the score does (Decision 5).
- Tooltips follow `docs/COMPONENTS.md` "Contextual help": `data-bs-toggle="tooltip"`, `data-bs-title`, and a native `title` fallback; focusable.
- Ginkgo/Gomega only for Go behaviour. No new dependencies.
- Generic names in tests and fixtures (Atlas, Beacon). No internal names.
- Commits: conventional subject, at most 6 bullets of 25 words, `Decision N` reference when `specs/` or `scripts/` is touched; run `scripts/hooks/commit-message-lint.sh HEAD` and `scripts/hooks/decision-log-gate.sh origin/main HEAD`.

## Review Focus

1. A plan whose total demand is zero, or whose horizon is zero: Capacity must be 1 and credit must not divide by zero.
2. Work on a team that is not in the roster: all of that work counts as having no capacity, and the team's reason says the team is not in the roster.
3. A plan with no period start: reasons give week numbers, not dates, and say nothing malformed.
4. An initiative present on one side of a movement only (added, removed or renamed): the movement counts it as scope, not as a credit change.
5. An initiative or team name containing HTML: escaped in every tooltip attribute and in the body.

Each is pinned by a test in the task that owns the code (Tasks 1, 1, 1, 2, 3).

---

### Task 1: Compute the score in the engine

**Files:**
- Create: `server/planning/score.go`
- Modify: `server/planning/schedule.go` (add `Score *PlanScore` to `Schedule`; set it in `ComputeScheduleWith` after `sched.Fit`; name the two dependency-warning prefixes as constants and use them where the strings are built near line 1003)
- Test: `server/planning/score_test.go`

**Interfaces:**
- Produces:

```go
const ScoreRuleVersion = 1

type PlanScore struct {
    Value        *int              `json:"value"`                  // nil when there is nothing to score
    Word         string            `json:"word,omitempty"`
    AbsentReason string            `json:"absentReason,omitempty"`
    RuleVersion  int               `json:"ruleVersion"`
    Components   []ScoreComponent  `json:"components"`             // delivery, capacity, flow, certainty, in that order
    Scope        ScoreScope        `json:"scope"`
    BiggestDrag  *ScoreDrag        `json:"biggestDrag,omitempty"`
    Initiatives  []ScoreInitiative `json:"initiatives"`
    Teams        []ScoreTeam       `json:"teams"`
}
type ScoreComponent struct {
    Key    string  `json:"key"`
    Label  string  `json:"label"`
    Weight int     `json:"weight"`
    Value  float64 `json:"value"`  // 0..1, 3 decimals
    Points float64 `json:"points"` // weight*value, 1 decimal
    Reason string  `json:"reason"`
}
type ScoreScope struct {
    Counted  int     `json:"counted"`
    Excluded int     `json:"excluded"`
    Weeks    float64 `json:"weeks"`
}
type ScoreDrag struct {
    Component   string  `json:"component"`
    Contributor string  `json:"contributor"`
    PointsLost  float64 `json:"pointsLost"`
    Reason      string  `json:"reason"`
}
type ScoreInitiative struct {
    Name         string   `json:"name"`
    Counted      string   `json:"counted"` // on-time | late | not-scheduled | excluded
    DeadlineWeek int      `json:"deadlineWeek"`
    DeadlineFrom string   `json:"deadlineFrom"` // target-date | period-end
    CommitWeek   int      `json:"commitWeek"`
    WeeksLate    int      `json:"weeksLate"`
    Credit       float64  `json:"credit"`
    Weight       float64  `json:"weight"`
    FlowProblems []string `json:"flowProblems,omitempty"`
    Reason       string   `json:"reason"`
}
type ScoreTeam struct {
    Team          string  `json:"team"`
    DemandWeeks   float64 `json:"demandWeeks"`
    CapacityWeeks float64 `json:"capacityWeeks"`
    ExcessWeeks   float64 `json:"excessWeeks"`
    InRoster      bool    `json:"inRoster"`
    Reason        string  `json:"reason"`
}

func ComputeScore(sched *Schedule, teams []Team, inits []Initiative, params Params, sp SchedulingParams) *PlanScore
```

Rules the signature does not determine:

- Counted initiatives are those with at least one `Work` entry where `InPath` is true. Others are `excluded` and appear in `Initiatives` with the reason below.
- No counted initiative: `Value` nil, `AbsentReason` "There is no work to score yet: add an estimate to at least one initiative."
- Deadline is `TargetWeek` when set (`target-date`), otherwise `HorizonWeeks` (`period-end`).
- Verdicts `beyond-horizon`, `unschedulable` and `structurally-infeasible` are `not-scheduled` with credit 0.
- Otherwise `weeksLate = max(0, CommitWeek - deadline)` and `credit = max(0, 1 - weeksLate/HorizonWeeks)`; a horizon of 0 gives credit 1 when not late and 0 when late.
- Delivery = Σ weight·credit / Σ weight.
- Capacity = 1 − Σ over teams of `max(0, demand − capacity)` / Σ demand, from `Utilization(&Plan{Initiatives: inits}, teams, params)`; total demand 0 gives 1. A team with work that is not in `teams` has capacity 0 and `InRoster` false. Roster teams with no demand are listed with `ExcessWeeks` 0 (FR-025).
- Flow = Σ weight of counted initiatives with no assumption starting with either dependency-warning constant / Σ weight. `FlowProblems` holds those assumptions.
- Certainty = mean of (in-path work entries with `Estimated` / in-path work entries, over counted initiatives) and (Σ weight of counted initiatives with a target week / Σ weight).
- `Value = round(40·D + 30·C + 15·F + 15·K)`.
- Biggest drag is the component with the largest `Weight − Points`; ties go to the earlier component. Contributor: for delivery the initiative with the largest `weight·(1−credit)`; for capacity the team with the largest excess; for flow the heaviest initiative with a flow problem; for certainty `target dates` or `estimates`, whichever share is lower.
- Weeks become dates (`2 Jan 2006`) through `sp.PeriodStart` when it is set, and stay as `week N` when it is not.
- Reason texts, exactly:
  - on time, target date: `Counted on time: commits {commit}, on or before its target date {deadline}.`
  - on time, no target: `Counted on time: commits {commit}, inside the period ending {deadline}. It has no target date, so the end of the period is used.`
  - late, target date: `Counted late: commits {commit}, {n} weeks after its target date {deadline}. Credit {pct}%.`
  - late, no target: `Counted late: commits {commit}, {n} weeks after the period ends {deadline}. It has no target date, so the end of the period is used. Credit {pct}%.`
  - not scheduled: `Not scheduled in this plan ({verdict in words}). No credit.`
  - excluded: `Left out of the score: no work is entered for it.`
  - team with excess: `{demand} weeks asked of {capacity} available. {excess} weeks have no capacity.`
  - team that fits: `{demand} weeks asked of {capacity} available. All of it fits.`
  - team with no work: `No work in this plan. {capacity} weeks unused.`
  - team not in roster: `{demand} weeks asked of a team that is not in the roster, so none of it has capacity.`

- [ ] **Step 1: Write the failing specs** in `score_test.go`, `Describe("ComputeScore")`, each building a small plan with Atlas and Beacon and calling `ComputeSchedule` then reading `sched.Score`:
  - a plan where everything fits and is dated scores 100, word `On track`, four components in order with weights 40, 30, 15, 15;
  - an undated initiative that commits inside the period is `on-time` with `DeadlineFrom` `period-end` and the exact undated reason;
  - an initiative committing 13 weeks after a 26-week period has credit 0.5; one a full period late has credit 0;
  - a `beyond-horizon` initiative is `not-scheduled`, credit 0;
  - a team asked for 60 weeks with capacity 23.4 has `ExcessWeeks` 36.6 and the exact excess reason; Capacity equals 1 − 36.6/total demand;
  - an initiative with a dependency cycle lowers Flow and lists the problem;
  - an initiative with no work is `excluded`, not in `Scope.Counted`, counted in `Scope.Excluded`;
  - a plan with no work has nil `Value` and the absent reason;
  - word boundaries: 80, 79, 60, 59, 40, 39 map to the four words (table test over a small unexported `scoreWord(int) string`);
  - biggest drag names the capacity component and the overloaded team when capacity loses the most points;
  - Review Focus 1: zero total demand gives Capacity 1 and no NaN anywhere in the JSON encoding;
  - Review Focus 2: work on a team absent from the roster gives `InRoster` false and the roster reason;
  - Review Focus 3: with no period start, reasons contain `week 30` and no date;
  - determinism: computing twice gives byte-identical JSON (NFR-001);
  - monotone: raising one component input (remove the overload) never lowers `Value` (NFR-003).
- [ ] **Step 2: Run** `go test ./server/planning -run TestPlanningSuite -ginkgo.focus ComputeScore` and see it fail to compile.
- [ ] **Step 3: Implement** `score.go` and the `Schedule.Score` wiring.
- [ ] **Step 4: Run** `go test -count=1 ./server/planning` and see it pass; run `go vet ./server/...`.
- [ ] **Step 5: Commit** `feat(planning): compute a plan score with reasons`.

### Task 2: Movement, and wiring it into the answers that have a before and an after

**Files:**
- Modify: `server/planning/score.go` (movement), `server/planning/impact.go` (`EditImpact.ScoreMovement`, set in `CompareEdit`), `server/planning/history.go` (`PlanChanges.ScoreMovement`, set in `ComparePlanInputs`), `server/planhandlers.go` (`simulatePlan`), `server/planhistory.go` (`historyPoint.Score`)
- Test: `server/planning/score_test.go`, `server/planning/impact_test.go` or the existing edit-impact spec file, `server/planhistory_integration_test.go`

**Interfaces:**
- Consumes: `PlanScore` from Task 1.
- Produces:

```go
type ScoreMovement struct {
    Before      *int             `json:"before"`
    After       *int             `json:"after"`
    Change      int              `json:"change"`
    WordBefore  string           `json:"wordBefore,omitempty"`
    WordAfter   string           `json:"wordAfter,omitempty"`
    Components  []ComponentShift `json:"components"`
    ScopeChange ScoreScopeChange `json:"scopeChange"`
    Cause       string           `json:"cause"`
    Summary     string           `json:"summary"`
}
type ComponentShift struct {
    Key    string  `json:"key"`
    Label  string  `json:"label"`
    Points float64 `json:"points"` // after minus before, 1 decimal
}
type ScoreScopeChange struct {
    Initiatives int     `json:"initiatives"`
    Weeks       float64 `json:"weeks"`
}

func CompareScores(before, after *PlanScore) *ScoreMovement // nil when both are nil
```

- `Summary`, exactly: `Plan score {before} → {after} ({signed change}).` then, when the word changed, ` Now {WordAfter}, was {WordBefore}.`, then ` {Cause}`, then, when scope changed, ` Scope changed by {signed n} initiatives and {signed w} weeks.` No change gives `Plan score unchanged at {n}.`
- `Cause` names the component with the largest absolute point shift and its contributor: for capacity the team whose `ExcessWeeks` changed most (`{Label} {signed points}: {team} has {n} fewer|more weeks without capacity.`); for delivery the initiative, present on both sides, whose `weight·credit` changed most (`{Label} {signed points}: {initiative} commits {n} weeks earlier|later.`); for flow and certainty `{Label} {signed points}.`
- `historyPoint` gains `Score *int` and `ScoreWord string` (`json:"score,omitempty"`, `json:"scoreWord,omitempty"`), computed by recomputing the point's inputs without the work-in-progress model comparison, for the 30 most recent points only, memoised in the server process by point ref and `ScoreRuleVersion`.
- `simulatePlan` adds `scoreMovement` to its response only when the request carries at least one lever, from the unlevered and levered schedules built the way `planScheduleFor` builds them.
- `planEditImpact` and `editPlanInitiatives` need no handler change: the movement rides inside `impact`.

- [ ] **Step 1: Write the failing specs:** movement between a plan and the same plan with the overload removed has a positive `Change`, a capacity `Cause` naming the team, and the exact `Summary`; identical scores give the unchanged summary; crossing 59 to 60 states both words; removing an initiative reports `ScopeChange` and does not name it in `Cause` (Review Focus 4); both nil gives nil; `CompareEdit` sets `ScoreMovement`; `ComparePlanInputs` sets it. In the integration file: the history list carries `score` on its points, the history comparison carries `scoreMovement`, and `simulate` carries `scoreMovement` with a lever and omits it without.
- [ ] **Step 2: Run** the planning suite and see the new specs fail.
- [ ] **Step 3: Implement.**
- [ ] **Step 4: Run** `go test -count=1 ./server/planning` and the database suite (`CONWAY_TEST_DATABASE_URL` set, label `database`) and see them pass.
- [ ] **Step 5: Commit** `feat(planning): report how a change moves the plan score`.

### Task 3: Show the score on the page

**Files:**
- Create: `app/js/planscore.js`, `tests/planscore.test.mjs`
- Modify: `app/js/planui.js` (`renderPlan` head, `showPlanPodPanel`, `applyTimelineEdit`, `onProbe` text is already the impact summary so it changes only by appending `impact.scoreMovement.summary`, the non-timeline save paths, `openHealthReport`), `app/js/report.js` (`healthReportHTML`), `app/js/planhistory.js` (`comparisonHTML`, the points list), `app/js/terms.js` (`TERMS` entries `plan-score`, `score-delivery`, `score-capacity`, `score-flow`, `score-certainty`), `app/css` only if a Bootstrap utility cannot express it (record the gap in `docs/COMPONENTS.md`)
- Test: `tests/planscore.test.mjs`, `tests/report.test.mjs`, `tests/plan-history.test.mjs`

**Interfaces:**
- Consumes: `score` and `scoreMovement` JSON from Tasks 1 and 2.
- Produces, all pure and exported from `planscore.js`:

```js
scoreBadgeHTML(score)        // number, word, scope line; "no work to score yet" text when score.value is null
scoreBreakdownHTML(score)    // four components with points, each a focusable tooltip carrying component.reason; biggest drag sentence
scoreInitiativesHTML(score)  // one row per initiative: counted state in words, credit, focusable tooltip carrying its reason
scoreTeamReason(score, team) // the team's reason string, or ''
scoreMovementHTML(movement)  // movement.summary with per-component shifts; '' when movement is null
```

- The badge and breakdown sit in the plan head, so every plan view, including Dependencies, shows them (FR-012, FR-013). They read `current.schedule.score`; when `current.schedule` is null the head fetches the schedule once through the existing fetch path and caches it in `current.schedule`.
- The Dependencies inspector (`showPlanPodPanel`) shows `scoreTeamReason` for the selected team.
- After a timeline save, `dragNote` shows `Saved. {impact.summary} {impact.scoreMovement.summary}`.
- After any other save that changes the plan (plan settings, scheduling settings, an upload), the page requests the history comparison from the most recent recorded point to the working plan and shows its `scoreMovement` beside the badge in a `role="status"` element.
- The word is text; colour is an addition (Bootstrap `text-bg-*` badge), never the only signal.

- [ ] **Step 1: Write the failing tests** in `tests/planscore.test.mjs` against literal score objects: the badge shows `42`, `At risk` and `29 initiatives, 2,173 weeks`; a null value shows the absent reason and no number; the breakdown lists the four labels with points and each tooltip has both `data-bs-title` and `title` equal to the reason; the movement shows the summary; a name `<img src=x>` appears escaped in body and attributes (Review Focus 5). Extend `report.test.mjs` (the card contains the badge) and `plan-history.test.mjs` (the comparison contains the movement; a point shows its score).
- [ ] **Step 2: Run** `node --test tests/planscore.test.mjs tests/report.test.mjs tests/plan-history.test.mjs` and see them fail.
- [ ] **Step 3: Implement.**
- [ ] **Step 4: Run** `node --test tests/*.test.mjs` and see it pass.
- [ ] **Step 5: Commit** `feat(plan): show the plan score, its reasons and its movement`.

### Task 4: Tool server

**Files:**
- Modify: `mcpserver/tools.go`, `mcpserver/tools_test.go`, `docs/ASSISTANT-TOOLS.md`, `specs/038-assistant-tool-server.md` (tool table and count)

**Interfaces:**
- Consumes: `score` in the schedule response; `scoreMovement` in the simulate response.
- Produces: tool `get_plan_score` with argument `plan`, registered through `add`, which POSTs `/schedule` with an empty body and returns only the `score` member; when the response has no `score` member it returns the refusal `This Conway does not compute a plan score yet; it needs a newer version.`

- [ ] **Step 1: Write the failing specs:** the tool list has eleven tools including `get_plan_score`; it returns the fake Conway's `score` object and nothing else; a schedule with no `score` returns the refusal as a tool error; `what_if` passes `scoreMovement` through.
- [ ] **Step 2: Run** `go test -count=1 ./mcpserver` and see them fail.
- [ ] **Step 3: Implement**, and update the tool table in the guide and spec 038.
- [ ] **Step 4: Run** `go test -count=1 -race ./mcpserver` and see it pass.
- [ ] **Step 5: Commit** `feat(mcp): add a tool that reads the plan score` with a `spec 039 Decision 6` reference.

### Task 5: Guide, announcement and the browser journey

**Files:**
- Modify: `app/docs.html` (an `h3 id="plan-score"` under the plan dependencies section and a link in `nav#manual-contents`), `server/announcements.go` (`plan-score-v1`, route `?view=plan&planView=network`, target `plan-view-network`, parent `plan-btn`), `docs/README.md`
- Create: `tests/browser/plan-score.mjs`, `server/planscore_browser_test.go` (modelled on `server/planhistory_browser_test.go`)

- The guide section covers: what the score is for, the four components and their weights, how on time is decided with and without a target date, partial credit, the four words and their ranges, why scope is shown, that history is scored by the current rule (version 1), and what the score does not measure (execution progress, comparison between plans).
- The journey: open the demo plan; the head shows a number and a word; focusing a component by keyboard exposes its reason (NFR-004); the Dependencies inspector shows a team's reason; a timeline edit shows a movement sentence in the status note; the health report and plan history show the same number; no second `/schedule` request is made when switching between views (NFR-002).

- [ ] **Step 1: Write** the journey and its Go launcher.
- [ ] **Step 2: Run** it (`CONWAY_TEST_BROWSER=1`, database URL set) and see it fail on the first missing element if Tasks 1 to 3 left a gap; fix the gap in the owning module.
- [ ] **Step 3: Write** the guide section and the announcement.
- [ ] **Step 4: Run** `node --test tests/*.test.mjs` (the guide link check), `go test -count=1 ./...`, the database and browser suites, and `golangci-lint run`.
- [ ] **Step 5: Commit** `docs(plan): explain the plan score and announce it`.
