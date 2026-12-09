package planning

import (
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"
	"time"
)

// The plan score (specs/039-plan-score.md): one number from 0 to 100 for how
// deliverable a plan is, derived from the schedule that was just computed.
// Every point is traceable to an initiative or a team, and the reason for
// each is written here so the page and the tool server show the same words.

// ScoreRuleVersion changes whenever the rule below changes what a plan scores.
const ScoreRuleVersion = 2

// The four components and their weights are the same for every plan: a score
// that could be tuned per plan could be raised without changing the plan.
const (
	scoreDelivery  = "delivery"
	scoreCapacity  = "capacity"
	scoreFlow      = "flow"
	scoreCertainty = "certainty"

	scoreDeliveryWeight  = 40
	scoreCapacityWeight  = 30
	scoreFlowWeight      = 15
	scoreCertaintyWeight = 15
)

// How an initiative was counted.
const (
	countedOnTime       = "on-time"
	countedLate         = "late"
	countedNotScheduled = "not-scheduled"
	countedExcluded     = "excluded"

	deadlineFromTarget = "target-date"
	deadlineFromPeriod = "period-end"
)

// PlanScore is the score with everything needed to explain it.
type PlanScore struct {
	Value        *int              `json:"value"` // nil when there is nothing to score
	Word         string            `json:"word,omitempty"`
	AbsentReason string            `json:"absentReason,omitempty"`
	RuleVersion  int               `json:"ruleVersion"`
	Components   []ScoreComponent  `json:"components"`
	Scope        ScoreScope        `json:"scope"`
	BiggestDrag  *ScoreDrag        `json:"biggestDrag,omitempty"`
	Initiatives  []ScoreInitiative `json:"initiatives"`
	Teams        []ScoreTeam       `json:"teams"`
}

// ScoreComponent is one of the four measures: its share from 0 to 1 and the
// points that share earns out of its weight.
type ScoreComponent struct {
	Key    string  `json:"key"`
	Label  string  `json:"label"`
	Weight int     `json:"weight"`
	Value  float64 `json:"value"`
	Points float64 `json:"points"`
	Reason string  `json:"reason"`
}

// ScoreScope is how much plan the score describes. It is shown wherever the
// score is, because removing work raises the score.
type ScoreScope struct {
	Counted  int     `json:"counted"`
	Excluded int     `json:"excluded"`
	Weeks    float64 `json:"weeks"`
}

// ScoreDrag names what costs the most points.
type ScoreDrag struct {
	Component   string  `json:"component"`
	Contributor string  `json:"contributor"`
	PointsLost  float64 `json:"pointsLost"`
	Reason      string  `json:"reason"`
}

// ScoreInitiative is how one initiative was counted, and why.
type ScoreInitiative struct {
	Name         string   `json:"name"`
	Counted      string   `json:"counted"`
	DeadlineWeek int      `json:"deadlineWeek"`
	DeadlineFrom string   `json:"deadlineFrom"`
	CommitWeek   int      `json:"commitWeek"`
	WeeksLate    int      `json:"weeksLate"`
	Credit       float64  `json:"credit"`
	Weight       float64  `json:"weight"`
	FlowProblems []string `json:"flowProblems,omitempty"`
	Reason       string   `json:"reason"`
}

// ScoreTeam is how one team's load was counted, and why.
type ScoreTeam struct {
	Team          string  `json:"team"`
	DemandWeeks   float64 `json:"demandWeeks"`
	DoneWeeks     float64 `json:"doneWeeks"`
	CapacityWeeks float64 `json:"capacityWeeks"`
	ExcessWeeks   float64 `json:"excessWeeks"`
	InRoster      bool    `json:"inRoster"`
	Reason        string  `json:"reason"`
}

// ComputeScore scores the plan behind sched. It reads the schedule and the
// inputs it was computed from; it schedules nothing itself.
func ComputeScore(sched *Schedule, teams []Team, inits []Initiative, params Params, sp SchedulingParams) *PlanScore {
	score := &PlanScore{RuleVersion: ScoreRuleVersion, Components: []ScoreComponent{},
		Initiatives: []ScoreInitiative{}, Teams: []ScoreTeam{}}
	horizon := sched.HorizonWeeks
	when := weekWriter(sp.PeriodStart)
	scheduled := map[string]ScheduledInitiative{}
	for _, si := range sched.Initiatives {
		scheduled[si.Name] = si
	}

	var counted []Initiative
	for _, it := range inits {
		if !hasWork(it) {
			score.Scope.Excluded++
			score.Initiatives = append(score.Initiatives, ScoreInitiative{Name: it.Name, Counted: countedExcluded,
				Reason: "Left out of the score: no work is entered for it."})
			continue
		}
		counted = append(counted, it)
	}
	score.Scope.Counted = len(counted)
	if len(counted) == 0 {
		score.AbsentReason = "There is no work to score yet: add an estimate to at least one initiative."
		return score
	}

	var totalWeight, creditWeight, cleanWeight, datedWeight float64
	var onTime, clean, dated, pieces, estimatedPieces int
	var enteredWeeks float64
	for _, it := range counted {
		weight := initiativeWeight(it)
		row := scoreInitiativeRow(it.Name, weight, scheduled[it.Name], horizon, when)
		score.Initiatives = append(score.Initiatives, row)
		totalWeight += weight
		creditWeight += weight * row.Credit
		if row.Counted == countedOnTime {
			onTime++
		}
		if len(row.FlowProblems) == 0 {
			cleanWeight += weight
			clean++
		}
		if row.DeadlineFrom == deadlineFromTarget {
			datedWeight += weight
			dated++
		}
		for _, w := range it.Work {
			if !w.InPath {
				continue
			}
			pieces++
			enteredWeeks += w.Weeks
			if w.Estimated {
				estimatedPieces++
			}
		}
	}
	// Scope is what the plan contains, not what is left of it: entering
	// progress on work in flight must not read as removing scope
	// (specs/039-plan-score.md, Decision 8).
	score.Scope.Weeks = round1(enteredWeeks)
	if score.Scope.Weeks == 0 && enteredWeeks > 0 {
		score.Scope.Weeks = enteredWeeks // a sliver is still work: never shown as 0 weeks
	}
	// Judged on what was entered, before rounding: a plan whose work is all
	// done in flight, or is a sliver of a week, is estimated and has a score.
	if enteredWeeks <= 0 {
		// Work with no estimate would earn full marks for delivery and
		// capacity: a number that says nothing about the plan.
		score.AbsentReason = "There is no estimated work to score yet: add an estimate to at least one initiative."
		return score
	}

	var demand, excess float64
	score.Teams, demand, excess = scoreTeamRows(teams, counted, params)

	delivery := share(creditWeight, totalWeight)
	capacity := 1.0
	if demand > 0 {
		capacity = 1 - excess/demand
	}
	flow := share(cleanWeight, totalWeight)
	estimatedShare := share(float64(estimatedPieces), float64(pieces))
	certainty := (estimatedShare + share(datedWeight, totalWeight)) / 2

	n := len(counted)
	score.Components = []ScoreComponent{
		component(scoreDelivery, "Delivery", scoreDeliveryWeight, delivery, fmt.Sprintf(
			"%d of %d initiatives commit on time. A late one keeps part of its credit until it is a full period late.", onTime, n)),
		component(scoreCapacity, "Capacity", scoreCapacityWeight, capacity, fmt.Sprintf(
			"%s of %s weeks of work fall on teams with room for them; %s weeks have no capacity.",
			sliverWeeks(demand-excess), sliverWeeks(demand), sliverWeeks(excess))),
		component(scoreFlow, "Flow", scoreFlowWeight, flow, fmt.Sprintf(
			"%d of %d initiatives have no dependency cycle and no unresolved team dependency.", clean, n)),
		component(scoreCertainty, "Certainty", scoreCertaintyWeight, certainty, fmt.Sprintf(
			"%d of %d pieces of team work are estimated, and %d of %d initiatives have a target date.",
			estimatedPieces, pieces, dated, n)),
	}
	value := int(math.Round(scoreDeliveryWeight*delivery + scoreCapacityWeight*capacity +
		scoreFlowWeight*flow + scoreCertaintyWeight*certainty))
	score.Value = &value
	score.Word = scoreWord(value)
	score.BiggestDrag = biggestDrag(score, estimatedShare, share(datedWeight, totalWeight))
	return score
}

// hasWork reports whether any team is on the initiative's path. An initiative
// with none has nothing the schedule could place, so it is not scored.
func hasWork(it Initiative) bool {
	for _, w := range it.Work {
		if w.InPath {
			return true
		}
	}
	return false
}

func share(part, whole float64) float64 {
	if whole <= 0 {
		return 1
	}
	return part / whole
}

func component(key, label string, weight int, value float64, reason string) ScoreComponent {
	return ScoreComponent{Key: key, Label: label, Weight: weight, Value: math.Round(value*1000) / 1000,
		Points: round1(float64(weight) * value), Reason: reason}
}

// scoreWord is the word for a score. The ranges are the same for every plan.
func scoreWord(value int) string {
	switch {
	case value >= 80:
		return "On track"
	case value >= 60:
		return "Needs attention"
	case value >= 40:
		return "At risk"
	default:
		return "Critical"
	}
}

// scoreCredit is what a late initiative keeps: all of it on time, falling in
// a straight line to nothing at one full period late.
func scoreCredit(weeksLate, horizon int) float64 {
	if weeksLate <= 0 {
		return 1
	}
	if horizon <= 0 {
		return 0
	}
	return math.Max(0, 1-float64(weeksLate)/float64(horizon))
}

func scoreInitiativeRow(name string, weight float64, si ScheduledInitiative, horizon int, when func(int) string) ScoreInitiative {
	row := ScoreInitiative{Name: name, Weight: weight, CommitWeek: si.CommitWeek,
		DeadlineWeek: horizon, DeadlineFrom: deadlineFromPeriod}
	if si.TargetWeek != nil {
		row.DeadlineWeek, row.DeadlineFrom = *si.TargetWeek, deadlineFromTarget
	}
	for _, a := range si.Assumptions {
		if strings.HasPrefix(a, assumptionUnresolvedDependency) || strings.HasPrefix(a, assumptionBrokeCycle) {
			row.FlowProblems = append(row.FlowProblems, a)
		}
	}
	switch si.Verdict {
	case verdictBeyondHorizon:
		row.Counted, row.Reason = countedNotScheduled, "Not scheduled in this plan (it does not start inside the period). No credit."
		return row
	case verdictUnschedulable:
		row.Counted, row.Reason = countedNotScheduled, "Not scheduled in this plan (it cannot be placed). No credit."
		return row
	}
	row.WeeksLate = max(0, si.CommitWeek-row.DeadlineWeek)
	row.Credit = scoreCredit(row.WeeksLate, horizon)
	dated := row.DeadlineFrom == deadlineFromTarget
	commit, deadline := when(si.CommitWeek), when(row.DeadlineWeek)
	const undated = " It has no target date, so the end of the period is used."
	switch {
	case row.WeeksLate == 0 && dated:
		row.Counted = countedOnTime
		row.Reason = fmt.Sprintf("Counted on time: commits %s, on or before its target date %s.", commit, deadline)
	case row.WeeksLate == 0:
		row.Counted = countedOnTime
		row.Reason = fmt.Sprintf("Counted on time: commits %s, inside the period ending %s.%s", commit, deadline, undated)
	case dated:
		row.Counted = countedLate
		row.Reason = fmt.Sprintf("Counted late: commits %s, %s after its target date %s. Credit %s.",
			commit, weeksCount(row.WeeksLate), deadline, percent(row.Credit))
	default:
		row.Counted = countedLate
		row.Reason = fmt.Sprintf("Counted late: commits %s, %s after the period ends %s.%s Credit %s.",
			commit, weeksCount(row.WeeksLate), deadline, undated, percent(row.Credit))
	}
	return row
}

// excessNoise is the size below which a difference between demand and
// capacity is arithmetic noise: far smaller than any estimate a person enters.
const excessNoise = 1e-6

// scoreTeamRows lists every team in the roster or in the counted work, heaviest
// overload first, with the total demand and the part of it beyond capacity.
func scoreTeamRows(teams []Team, counted []Initiative, params Params) ([]ScoreTeam, float64, float64) {
	inRoster := map[string]bool{}
	for _, t := range teams {
		inRoster[t.Name] = true
	}
	var rows []ScoreTeam
	var demand, excess float64
	for _, load := range Utilization(&Plan{Initiatives: counted}, teams, params) {
		row := ScoreTeam{Team: load.Team, DemandWeeks: round1(load.DemandWeeks), DoneWeeks: round1(load.DoneWeeks), InRoster: inRoster[load.Team]}
		// With work in flight the demand is what is left, and the reason says
		// how much was left out, so the number can be checked against the estimates.
		asked, left := "asked", ""
		if load.DoneWeeks > 0 {
			asked = "left to do"
			left = fmt.Sprintf(" %s weeks already done on work in flight are not counted.", sliverWeeks(load.DoneWeeks))
		}
		derived := fmt.Sprintf("%s over %s weeks, less %s%% capacity loss", tracksCount(load.Tracks), scoreWeeks(params.HorizonWeeks),
			strconv.FormatFloat(round1(load.LossPct), 'f', -1, 64))
		// The arithmetic keeps full precision; only what is shown is rounded,
		// so a sliver of work on a team with no capacity still counts.
		capacityWeeks := 0.0
		if row.InRoster {
			capacityWeeks = load.CapacityWeeks
			row.CapacityWeeks = round1(capacityWeeks)
		}
		rawExcess := math.Max(0, load.DemandWeeks-capacityWeeks)
		if rawExcess < excessNoise {
			rawExcess = 0 // floating-point noise, not work
		}
		// Kept unrounded: a movement names the team whose excess changed, and
		// a change under a tenth of a week can still move the score.
		row.ExcessWeeks = rawExcess
		switch {
		case !row.InRoster:
			row.Reason = fmt.Sprintf("%s weeks %s of a team that is not in the roster, so none of it has capacity.%s",
				sliverWeeks(load.DemandWeeks), asked, left)
		case load.DemandWeeks == 0 && load.DoneWeeks > 0:
			row.Reason = fmt.Sprintf("No work left in this plan. %s weeks unused (%s).%s", scoreWeeks(row.CapacityWeeks), derived, left)
		case load.DemandWeeks == 0:
			row.Reason = fmt.Sprintf("No work in this plan. %s weeks unused (%s).", scoreWeeks(row.CapacityWeeks), derived)
		case rawExcess > 0:
			row.Reason = fmt.Sprintf("%s weeks %s of %s available (%s). %s weeks have no capacity.%s",
				sliverWeeks(load.DemandWeeks), asked, scoreWeeks(row.CapacityWeeks), derived, sliverWeeks(row.ExcessWeeks), left)
		default:
			row.Reason = fmt.Sprintf("%s weeks %s of %s available (%s). All of it fits.%s",
				sliverWeeks(load.DemandWeeks), asked, scoreWeeks(row.CapacityWeeks), derived, left)
		}
		demand += load.DemandWeeks
		excess += rawExcess
		rows = append(rows, row)
	}
	sort.SliceStable(rows, func(i, j int) bool {
		if rows[i].ExcessWeeks != rows[j].ExcessWeeks {
			return rows[i].ExcessWeeks > rows[j].ExcessWeeks
		}
		if rows[i].DemandWeeks != rows[j].DemandWeeks {
			return rows[i].DemandWeeks > rows[j].DemandWeeks
		}
		return rows[i].Team < rows[j].Team
	})
	return rows, demand, excess
}

// biggestDrag is the component that loses the most points, with whatever
// contributes most to that loss. A plan at full marks has none.
func biggestDrag(score *PlanScore, estimatedShare, datedShare float64) *ScoreDrag {
	var worst *ScoreComponent
	lost := 0.0
	for i := range score.Components {
		c := &score.Components[i]
		if l := round1(float64(c.Weight) - c.Points); l > lost {
			worst, lost = c, l
		}
	}
	if worst == nil {
		return nil
	}
	who := dragContributor(worst.Key, score)
	if worst.Key == scoreCertainty {
		who = "target dates"
		if estimatedShare < datedShare {
			who = "estimates"
		}
	}
	drag := &ScoreDrag{Component: worst.Key, Contributor: who, PointsLost: lost}
	drag.Reason = fmt.Sprintf("%s costs the most: %s of %d points lost.", worst.Label, pointsText(lost), worst.Weight)
	if who != "" {
		drag.Reason += " Largest contributor: " + who + "."
	}
	return drag
}

// dragContributor names the initiative or team behind a component's loss.
func dragContributor(key string, score *PlanScore) string {
	best, most := "", 0.0
	switch key {
	case scoreCapacity:
		for _, t := range score.Teams {
			if t.ExcessWeeks > most {
				best, most = t.Team, t.ExcessWeeks
			}
		}
	case scoreDelivery:
		for _, it := range score.Initiatives {
			if it.Counted == countedExcluded {
				continue
			}
			if l := it.Weight * (1 - it.Credit); l > most {
				best, most = it.Name, l
			}
		}
	case scoreFlow:
		for _, it := range score.Initiatives {
			if len(it.FlowProblems) > 0 && it.Weight > most {
				best, most = it.Name, it.Weight
			}
		}
	}
	return best
}

// weekWriter writes a week as a date when the plan says when week 0 is, and
// as a week number when it does not.
func weekWriter(periodStart string) func(int) string {
	start, err := time.Parse("2006-01-02", periodStart)
	if err != nil {
		return func(week int) string { return "week " + strconv.Itoa(week) }
	}
	return func(week int) string { return start.AddDate(0, 0, week*7).Format("2 Jan 2006") }
}

func scoreWeeks(weeks float64) string { return strconv.FormatFloat(round1(weeks), 'f', -1, 64) }

// sliverWeeks writes a positive number of weeks that would round to nothing as
// "under 0.1", so a sentence never says that 0 weeks changed.
func sliverWeeks(weeks float64) string {
	if weeks > 0 && round1(weeks) == 0 {
		return "under 0.1"
	}
	return scoreWeeks(weeks)
}

func pointsText(points float64) string { return strconv.FormatFloat(round1(points), 'f', -1, 64) }

func weeksCount(n int) string {
	if n == 1 {
		return "1 week"
	}
	return strconv.Itoa(n) + " weeks"
}

func percent(share float64) string { return strconv.Itoa(int(math.Round(share*100))) + "%" }

// ScoreMovement is how a change moved the score, and the largest cause.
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

// ComponentShift is the points one component gained or lost.
type ComponentShift struct {
	Key    string  `json:"key"`
	Label  string  `json:"label"`
	Points float64 `json:"points"`
}

// ScoreScopeChange is the work added to or removed from what is scored. A
// score that rose because work was removed has to say so.
type ScoreScopeChange struct {
	Initiatives int     `json:"initiatives"`
	Weeks       float64 `json:"weeks"`
}

// CompareScores reports the movement from one score to another. It is nil
// when there is no score on either side to compare.
func CompareScores(before, after *PlanScore) *ScoreMovement {
	if before == nil && after == nil {
		return nil
	}
	if before == nil {
		before = &PlanScore{}
	}
	if after == nil {
		after = &PlanScore{}
	}
	m := &ScoreMovement{Before: before.Value, After: after.Value, WordBefore: before.Word, WordAfter: after.Word,
		Components: []ComponentShift{},
		ScopeChange: ScoreScopeChange{Initiatives: after.Scope.Counted - before.Scope.Counted,
			Weeks: round1(after.Scope.Weeks - before.Scope.Weeks)}}
	switch {
	case before.Value == nil && after.Value == nil:
		m.Summary = "The plan has no score. " + after.AbsentReason
		return m
	case before.Value == nil:
		m.Summary = fmt.Sprintf("Plan score is now %d.", *after.Value)
		return m
	case after.Value == nil:
		m.Summary = "The plan no longer has a score. " + after.AbsentReason
		return m
	}
	m.Change = *after.Value - *before.Value

	was := map[string]float64{}
	for _, c := range before.Components {
		was[c.Key] = c.Points
	}
	var largest *ComponentShift
	for _, c := range after.Components {
		m.Components = append(m.Components, ComponentShift{Key: c.Key, Label: c.Label, Points: round1(c.Points - was[c.Key])})
	}
	// The cause has to point the way the score went: a component that fell
	// cannot explain a score that rose. With no change in the total, the
	// largest shift in either direction is named.
	for i := range m.Components {
		shift := &m.Components[i]
		if shift.Points == 0 || float64(m.Change)*shift.Points < 0 {
			continue
		}
		if largest == nil || math.Abs(shift.Points) > math.Abs(largest.Points) {
			largest = shift
		}
	}
	if largest != nil {
		m.Cause = largest.Label + " " + signed(largest.Points)
		if detail := shiftDetail(largest.Key, largest.Points, before, after); detail != "" {
			m.Cause += ": " + detail
		}
		m.Cause += "."
	}

	if m.Change == 0 {
		m.Summary = fmt.Sprintf("Plan score unchanged at %d.", *after.Value)
	} else {
		m.Summary = fmt.Sprintf("Plan score %d → %d (%s).", *before.Value, *after.Value, signed(float64(m.Change)))
		if before.Word != after.Word {
			m.Summary += fmt.Sprintf(" Now %s, was %s.", after.Word, before.Word)
		}
		if m.Cause != "" {
			m.Summary += " " + m.Cause
		}
	}
	if m.ScopeChange.Initiatives != 0 || m.ScopeChange.Weeks != 0 {
		m.Summary += fmt.Sprintf(" Scope changed by %s initiatives and %s weeks.",
			signed(float64(m.ScopeChange.Initiatives)), signed(m.ScopeChange.Weeks))
	}
	return m
}

// shiftDetail names the team or initiative that moved a component most in
// the direction the component went. Only something present on both sides can
// be named: work that was added or removed is reported as scope, not as a
// change to that work.
func shiftDetail(key string, shift float64, before, after *PlanScore) string {
	// sameWay reports whether a change of d helps explain the shift; for
	// capacity a rise in weeks without capacity lowers the component.
	sameWay := func(d float64) bool { return d*shift > 0 }
	switch key {
	case scoreCapacity:
		was := map[string]float64{}
		for _, t := range before.Teams {
			was[t.Team] = t.ExcessWeeks
		}
		name, most := "", 0.0
		for _, t := range after.Teams {
			old, both := was[t.Team]
			if !both {
				continue // a team that was only added is scope, not a cause
			}
			if d := t.ExcessWeeks - old; sameWay(-d) && math.Abs(d) > math.Abs(most) {
				name, most = t.Team, d
			}
		}
		if name == "" {
			return ""
		}
		direction := "more"
		if most < 0 {
			direction = "fewer"
		}
		return fmt.Sprintf("%s has %s %s weeks without capacity", name, sliverWeeks(math.Abs(most)), direction)
	case scoreDelivery:
		// Each initiative's part of the delivery share is weight x credit over
		// the total weight, so a change of priority moves it as a date does.
		was := map[string]ScoreInitiative{}
		var wasTotal, nowTotal float64
		for _, it := range before.Initiatives {
			if it.Counted != countedExcluded {
				was[it.Name] = it
				wasTotal += it.Weight
			}
		}
		for _, it := range after.Initiatives {
			if it.Counted != countedExcluded {
				nowTotal += it.Weight
			}
		}
		var from, to ScoreInitiative
		most := 0.0
		for _, it := range after.Initiatives {
			old, both := was[it.Name]
			if !both || it.Counted == countedExcluded {
				continue
			}
			if old.Weight == it.Weight && old.Credit == it.Credit && old.Counted == it.Counted {
				continue // unchanged itself: its share moved only because scope did
			}
			d := share(it.Weight*it.Credit, nowTotal) - share(old.Weight*old.Credit, wasTotal)
			if sameWay(d) && math.Abs(d) > math.Abs(most) {
				from, to, most = old, it, d
			}
		}
		switch {
		case most == 0:
			return ""
		case to.Counted == countedNotScheduled && from.Counted != countedNotScheduled:
			return to.Name + " is no longer scheduled"
		case from.Counted == countedNotScheduled && to.Counted != countedNotScheduled:
			return to.Name + " is now scheduled"
		case to.Credit > from.Credit && to.CommitWeek < from.CommitWeek:
			return fmt.Sprintf("%s commits %s earlier", to.Name, weeksCount(from.CommitWeek-to.CommitWeek))
		case to.Credit < from.Credit && to.CommitWeek > from.CommitWeek:
			return fmt.Sprintf("%s commits %s later", to.Name, weeksCount(to.CommitWeek-from.CommitWeek))
		case to.Credit != from.Credit:
			return to.Name + " is measured against a different date"
		default:
			// Same credit, so its weight in the plan is what changed.
			return fmt.Sprintf("%s, which earns %s, now counts for %s of the plan", to.Name, creditText(to.Credit),
				moreOrLess(share(to.Weight, nowTotal) > share(from.Weight, wasTotal)))
		}
	}
	return ""
}

func creditText(credit float64) string {
	switch {
	case credit >= 1:
		return "full credit"
	case credit <= 0:
		return "no credit"
	}
	return percent(credit) + " credit"
}

func moreOrLess(more bool) string {
	if more {
		return "more"
	}
	return "less"
}

func tracksCount(n int) string {
	if n == 1 {
		return "1 track"
	}
	return strconv.Itoa(n) + " tracks"
}

// signed writes a number with its sign, so a gain reads as a gain.
func signed(n float64) string {
	text := strconv.FormatFloat(round1(n), 'f', -1, 64)
	if n > 0 {
		return "+" + text
	}
	return text
}
