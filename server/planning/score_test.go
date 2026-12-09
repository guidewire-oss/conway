package planning

import (
	"encoding/json"
	"fmt"
	"math"
	"time"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

// Behaviour of the plan score (specs/039-plan-score.md).

func scoreTeams() []Team {
	return []Team{{Name: "Atlas", Devs: 2, Pairs: true}, {Name: "Beacon", Devs: 2, Pairs: true}}
}

func scoreParams() Params { return Params{HorizonWeeks: 26, CapacityLoss: 0.1} }

func scoreSettings() SchedulingParams {
	return SchedulingParams{PeriodStart: specPeriodStart, BufferPct: pctOf(0)}
}

func scoreOf(teams []Team, inits []Initiative, sp SchedulingParams) *PlanScore {
	sched := ComputeSchedule(teams, inits, scoreParams(), sp)
	Expect(sched.Score).NotTo(BeNil())
	return sched.Score
}

func scoreRow(s *PlanScore, name string) ScoreInitiative {
	for _, r := range s.Initiatives {
		if r.Name == name {
			return r
		}
	}
	Fail("no score row for " + name)
	return ScoreInitiative{}
}

func scoreTeam(s *PlanScore, name string) ScoreTeam {
	for _, r := range s.Teams {
		if r.Team == name {
			return r
		}
	}
	Fail("no score team " + name)
	return ScoreTeam{}
}

func scoreComponent(s *PlanScore, key string) ScoreComponent {
	for _, c := range s.Components {
		if c.Key == key {
			return c
		}
	}
	Fail("no score component " + key)
	return ScoreComponent{}
}

// shortDate is how a reason writes the date of a week.
func shortDate(week int) string {
	t0, err := time.Parse("2006-01-02", specPeriodStart)
	Expect(err).NotTo(HaveOccurred())
	return t0.AddDate(0, 0, week*7).Format("2 Jan 2006")
}

// overloaded asks Atlas, one track, for sixty weeks in a 26-week period.
func overloaded() []Initiative {
	return []Initiative{
		{Name: "Harbour", StatedPriority: 1, Work: map[string]TeamWork{"Atlas": podWork(30)}},
		{Name: "Lantern", StatedPriority: 2, Work: map[string]TeamWork{"Atlas": podWork(30)}},
	}
}

var _ = Describe("ComputeScore", func() {
	It("scores a plan that fits, is dated and has no dependency problems at 100", func() {
		inits := []Initiative{{Name: "Harbour", TargetDate: weekDate(20), Work: map[string]TeamWork{"Atlas": podWork(4)}}}
		s := scoreOf(scoreTeams(), inits, scoreSettings())
		Expect(s.Value).NotTo(BeNil())
		Expect(*s.Value).To(Equal(100))
		Expect(s.Word).To(Equal("On track"))
		Expect(s.RuleVersion).To(Equal(ScoreRuleVersion))
		keys, weights := []string{}, []int{}
		for _, c := range s.Components {
			keys = append(keys, c.Key)
			weights = append(weights, c.Weight)
		}
		Expect(keys).To(Equal([]string{"delivery", "capacity", "flow", "certainty"}))
		Expect(weights).To(Equal([]int{40, 30, 15, 15}))
		row := scoreRow(s, "Harbour")
		Expect(row.Counted).To(Equal("on-time"))
		Expect(row.DeadlineFrom).To(Equal("target-date"))
		Expect(row.Reason).To(Equal(fmt.Sprintf("Counted on time: commits %s, on or before its target date %s.",
			shortDate(row.CommitWeek), shortDate(20))))
	})

	It("measures an undated initiative against the end of the period and says so", func() {
		inits := []Initiative{{Name: "Harbour", Work: map[string]TeamWork{"Atlas": podWork(4)}}}
		s := scoreOf(scoreTeams(), inits, scoreSettings())
		row := scoreRow(s, "Harbour")
		Expect(row.Counted).To(Equal("on-time"))
		Expect(row.DeadlineFrom).To(Equal("period-end"))
		Expect(row.DeadlineWeek).To(Equal(26))
		Expect(row.Credit).To(Equal(1.0))
		Expect(row.Reason).To(Equal(fmt.Sprintf(
			"Counted on time: commits %s, inside the period ending %s. It has no target date, so the end of the period is used.",
			shortDate(row.CommitWeek), shortDate(26))))
	})

	DescribeTable("gives a late initiative credit that reaches zero one full period late",
		func(weeksLate, horizon int, want float64) {
			Expect(scoreCredit(weeksLate, horizon)).To(BeNumerically("~", want, 1e-9))
		},
		Entry("on time", 0, 26, 1.0),
		Entry("half a period late", 13, 26, 0.5),
		Entry("a full period late", 26, 26, 0.0),
		Entry("more than a period late", 40, 26, 0.0),
		Entry("no period, on time", 0, 0, 1.0),
		Entry("no period, late", 3, 0, 0.0),
	)

	It("counts an initiative that misses its target date as late, with its credit in the reason", func() {
		inits := []Initiative{{Name: "Harbour", TargetDate: weekDate(2), Work: map[string]TeamWork{"Atlas": podWork(10)}}}
		s := scoreOf(scoreTeams(), inits, scoreSettings())
		row := scoreRow(s, "Harbour")
		Expect(row.Counted).To(Equal("late"))
		Expect(row.WeeksLate).To(Equal(row.CommitWeek - 2))
		Expect(row.Credit).To(BeNumerically("~", 1-float64(row.WeeksLate)/26, 1e-9))
		Expect(row.Reason).To(Equal(fmt.Sprintf("Counted late: commits %s, %d weeks after its target date %s. Credit %d%%.",
			shortDate(row.CommitWeek), row.WeeksLate, shortDate(2), int(row.Credit*100+0.5))))
	})

	It("gives no credit to an initiative that is not scheduled", func() {
		sched := ComputeSchedule(scoreTeams(), overloaded(), scoreParams(), scoreSettings())
		unscheduled := ""
		for _, si := range sched.Initiatives {
			if si.Verdict == verdictBeyondHorizon {
				unscheduled = si.Name
			}
		}
		Expect(unscheduled).NotTo(BeEmpty(), "the overloaded plan should leave one initiative beyond the period")
		row := scoreRow(sched.Score, unscheduled)
		Expect(row.Counted).To(Equal("not-scheduled"))
		Expect(row.Credit).To(Equal(0.0))
		Expect(row.Reason).To(Equal("Not scheduled in this plan (it does not start inside the period). No credit."))
	})

	It("counts the work a team has no capacity for", func() {
		s := scoreOf(scoreTeams(), overloaded(), scoreSettings())
		atlas := scoreTeam(s, "Atlas")
		Expect(atlas.DemandWeeks).To(Equal(60.0))
		Expect(atlas.CapacityWeeks).To(BeNumerically("~", 23.4, 1e-9))
		Expect(atlas.ExcessWeeks).To(BeNumerically("~", 36.6, 1e-9))
		Expect(atlas.InRoster).To(BeTrue())
		Expect(atlas.Reason).To(Equal("60 weeks asked of 23.4 available (1 track over 26 weeks, less 10% capacity loss). 36.6 weeks have no capacity."))
		Expect(scoreComponent(s, "capacity").Value).To(BeNumerically("~", 1-36.6/60, 1e-3))
		beacon := scoreTeam(s, "Beacon")
		Expect(beacon.ExcessWeeks).To(Equal(0.0))
		Expect(beacon.Reason).To(Equal("No work in this plan. 23.4 weeks unused (1 track over 26 weeks, less 10% capacity loss)."))
	})

	It("lowers flow for an initiative with a dependency cycle and lists the problem", func() {
		inits := []Initiative{
			{Name: "Harbour", Work: map[string]TeamWork{"Atlas": podWork(2, "Beacon"), "Beacon": podWork(2, "Atlas")}},
			{Name: "Lantern", Work: map[string]TeamWork{"Atlas": podWork(2)}},
		}
		s := scoreOf(scoreTeams(), inits, scoreSettings())
		Expect(scoreRow(s, "Harbour").FlowProblems).NotTo(BeEmpty())
		Expect(scoreRow(s, "Lantern").FlowProblems).To(BeEmpty())
		flow := scoreComponent(s, "flow").Value
		Expect(flow).To(BeNumerically(">", 0))
		Expect(flow).To(BeNumerically("<", 1))
	})

	It("counts a dependency on a team outside the initiative as a flow problem, by weight", func() {
		inits := []Initiative{
			{Name: "Harbour", Work: map[string]TeamWork{"Atlas": podWork(2, "Beacon")}},
			{Name: "Lantern", Work: map[string]TeamWork{"Atlas": podWork(2)}},
		}
		s := scoreOf(scoreTeams(), inits, scoreSettings())
		Expect(scoreRow(s, "Harbour").FlowProblems).To(ContainElement(ContainSubstring("Beacon")))
		Expect(scoreRow(s, "Lantern").FlowProblems).To(BeEmpty())
		harbour, lantern := scoreRow(s, "Harbour").Weight, scoreRow(s, "Lantern").Weight
		Expect(scoreComponent(s, "flow").Value).To(BeNumerically("~", lantern/(harbour+lantern), 1e-9))
	})

	It("adds the weighted components into the whole-number score", func() {
		s := scoreOf(scoreTeams(), overloaded(), scoreSettings())
		Expect(scoreComponent(s, "capacity").Value).To(BeNumerically("~", 23.4/60, 1e-9))
		Expect(scoreComponent(s, "capacity").Points).To(Equal(11.7))
		sum := 0.0
		for _, c := range s.Components {
			Expect(c.Points).To(BeNumerically("~", float64(c.Weight)*c.Value, 0.05))
			sum += float64(c.Weight) * c.Value
		}
		Expect(*s.Value).To(Equal(int(math.Round(sum))))
		Expect(*s.Value).To(BeNumerically("<", 100))
	})

	It("leaves out an initiative with no work and lists it as excluded", func() {
		inits := []Initiative{
			{Name: "Harbour", Work: map[string]TeamWork{"Atlas": podWork(4)}},
			{Name: "Lantern", Work: map[string]TeamWork{}},
		}
		s := scoreOf(scoreTeams(), inits, scoreSettings())
		Expect(s.Scope.Counted).To(Equal(1))
		Expect(s.Scope.Excluded).To(Equal(1))
		Expect(s.Scope.Weeks).To(Equal(4.0))
		row := scoreRow(s, "Lantern")
		Expect(row.Counted).To(Equal("excluded"))
		Expect(row.Reason).To(Equal("Left out of the score: no work is entered for it."))
	})

	It("has no score, and says why, when no initiative has work", func() {
		inits := []Initiative{{Name: "Lantern", Work: map[string]TeamWork{}}}
		s := scoreOf(scoreTeams(), inits, scoreSettings())
		Expect(s.Value).To(BeNil())
		Expect(s.Word).To(BeEmpty())
		Expect(s.AbsentReason).To(Equal("There is no work to score yet: add an estimate to at least one initiative."))
	})

	DescribeTable("names each range of the score",
		func(value int, word string) { Expect(scoreWord(value)).To(Equal(word)) },
		Entry("100", 100, "On track"), Entry("80", 80, "On track"),
		Entry("79", 79, "Needs attention"), Entry("60", 60, "Needs attention"),
		Entry("59", 59, "At risk"), Entry("40", 40, "At risk"),
		Entry("39", 39, "Critical"), Entry("0", 0, "Critical"),
	)

	It("names the component that costs the most points and its largest contributor", func() {
		// Everything fits and nothing is dated: only certainty loses points.
		inits := []Initiative{{Name: "Harbour", Work: map[string]TeamWork{"Atlas": podWork(4)}}}
		s := scoreOf(scoreTeams(), inits, scoreSettings())
		Expect(s.BiggestDrag).NotTo(BeNil())
		Expect(s.BiggestDrag.Component).To(Equal("certainty"))
		Expect(s.BiggestDrag.Contributor).To(Equal("target dates"))
		Expect(s.BiggestDrag.PointsLost).To(BeNumerically("~", 7.5, 1e-9))

		over := scoreOf(scoreTeams(), overloaded(), scoreSettings())
		Expect(dragContributor("capacity", over)).To(Equal("Atlas"))
	})

	It("has no biggest drag at 100", func() {
		inits := []Initiative{{Name: "Harbour", TargetDate: weekDate(20), Work: map[string]TeamWork{"Atlas": podWork(4)}}}
		Expect(scoreOf(scoreTeams(), inits, scoreSettings()).BiggestDrag).To(BeNil())
	})

	It("gives a plan with no demanded weeks no score, and a result that still encodes", func() {
		inits := []Initiative{{Name: "Harbour", Work: map[string]TeamWork{"Atlas": {InPath: true}}}}
		s := scoreOf(scoreTeams(), inits, scoreSettings())
		Expect(s.Value).To(BeNil())
		Expect(s.Components).To(BeEmpty())
		_, err := json.Marshal(s)
		Expect(err).NotTo(HaveOccurred())
	})

	It("counts work on a team outside the roster as having no capacity", func() {
		inits := []Initiative{{Name: "Harbour", Work: map[string]TeamWork{"Comet": podWork(6)}}}
		s := scoreOf(scoreTeams(), inits, scoreSettings())
		comet := scoreTeam(s, "Comet")
		Expect(comet.InRoster).To(BeFalse())
		Expect(comet.ExcessWeeks).To(Equal(6.0))
		Expect(comet.Reason).To(Equal("6 weeks asked of a team that is not in the roster, so none of it has capacity."))
		Expect(scoreComponent(s, "capacity").Value).To(Equal(0.0))
	})

	It("writes week numbers when the plan has no period start", func() {
		inits := []Initiative{{Name: "Harbour", Work: map[string]TeamWork{"Atlas": podWork(4)}}}
		s := scoreOf(scoreTeams(), inits, SchedulingParams{BufferPct: pctOf(0)})
		row := scoreRow(s, "Harbour")
		Expect(row.Reason).To(Equal(fmt.Sprintf(
			"Counted on time: commits week %d, inside the period ending week 26. It has no target date, so the end of the period is used.",
			row.CommitWeek)))
	})

	It("gives the same score and reasons every time", func() {
		a, err := json.Marshal(scoreOf(scoreTeams(), overloaded(), scoreSettings()))
		Expect(err).NotTo(HaveOccurred())
		b, err := json.Marshal(scoreOf(scoreTeams(), overloaded(), scoreSettings()))
		Expect(err).NotTo(HaveOccurred())
		Expect(string(a)).To(Equal(string(b)))
	})

	It("never falls when a team gains capacity", func() {
		before := scoreOf(scoreTeams(), overloaded(), scoreSettings())
		roomier := []Team{{Name: "Atlas", Tracks: 3}, {Name: "Beacon", Devs: 2, Pairs: true}}
		after := scoreOf(roomier, overloaded(), scoreSettings())
		Expect(*after.Value).To(BeNumerically(">=", *before.Value))
		Expect(scoreComponent(after, "capacity").Value).To(BeNumerically(">", scoreComponent(before, "capacity").Value))
	})
})

func intp(n int) *int { return &n }

// handScore is a score written out by hand, so a movement's wording can be
// pinned without depending on what the scheduler does with a plan.
func handScore(value int, delivery, capacity float64) *PlanScore {
	return &PlanScore{Value: intp(value), Word: scoreWord(value), RuleVersion: ScoreRuleVersion,
		Components: []ScoreComponent{
			{Key: "delivery", Label: "Delivery", Weight: 40, Points: delivery},
			{Key: "capacity", Label: "Capacity", Weight: 30, Points: capacity},
			{Key: "flow", Label: "Flow", Weight: 15, Points: 15},
			{Key: "certainty", Label: "Certainty", Weight: 15, Points: 5},
		},
		Scope: ScoreScope{Counted: 2, Weeks: 60}}
}

var _ = Describe("ComputeScore on thin plans", func() {
	It("gives no score, with the reason, when no work has an estimate", func() {
		inits := []Initiative{{Name: "Harbour", Work: map[string]TeamWork{"Atlas": {InPath: true}}}}
		s := scoreOf(scoreTeams(), inits, scoreSettings())
		Expect(s.Value).To(BeNil())
		Expect(s.AbsentReason).To(Equal("There is no estimated work to score yet: add an estimate to at least one initiative."))
	})

	It("does not round small work on a team without capacity down to nothing", func() {
		inits := []Initiative{
			{Name: "Harbour", Work: map[string]TeamWork{"Atlas": podWork(4)}},
			{Name: "Lantern", Work: map[string]TeamWork{"Comet": podWork(0.04)}},
		}
		s := scoreOf(scoreTeams(), inits, scoreSettings())
		Expect(scoreComponent(s, "capacity").Value).To(BeNumerically("<", 1))
	})

	It("says how a team's capacity was derived", func() {
		s := scoreOf(scoreTeams(), overloaded(), scoreSettings())
		Expect(scoreTeam(s, "Atlas").Reason).To(MatchRegexp(`^[\d.]+ weeks asked of [\d.]+ available \(\d+ tracks? over 26 weeks, less 10% capacity loss\)\. `))
	})
})

var _ = Describe("CompareScores", func() {
	It("is nil when neither side has a score", func() {
		Expect(CompareScores(nil, nil)).To(BeNil())
	})

	It("names the team behind a capacity gain and says when the word changes", func() {
		before, after := handScore(50, 20, 10), handScore(62, 20, 22)
		before.Teams = []ScoreTeam{{Team: "Atlas", ExcessWeeks: 36.6}, {Team: "Beacon", ExcessWeeks: 2}}
		after.Teams = []ScoreTeam{{Team: "Atlas"}, {Team: "Beacon", ExcessWeeks: 2}}
		m := CompareScores(before, after)
		Expect(m.Change).To(Equal(12))
		Expect(*m.Before).To(Equal(50))
		Expect(*m.After).To(Equal(62))
		Expect(m.Cause).To(Equal("Capacity +12: Atlas has 36.6 fewer weeks without capacity."))
		Expect(m.Summary).To(Equal("Plan score 50 → 62 (+12). Now Needs attention, was At risk. " +
			"Capacity +12: Atlas has 36.6 fewer weeks without capacity."))
		shifts := map[string]float64{}
		for _, c := range m.Components {
			shifts[c.Key] = c.Points
		}
		Expect(shifts).To(Equal(map[string]float64{"delivery": 0, "capacity": 12, "flow": 0, "certainty": 0}))
	})

	It("explains a priority change as weight, not as a date", func() {
		before, after := handScore(74, 30, 24), handScore(80, 35.6, 24)
		before.Initiatives = []ScoreInitiative{
			{Name: "Harbour", Counted: "on-time", CommitWeek: 10, DeadlineWeek: 26, Credit: 1, Weight: 1},
			{Name: "Lantern", Counted: "late", CommitWeek: 39, DeadlineWeek: 26, Credit: 0.5, Weight: 1},
		}
		after.Initiatives = []ScoreInitiative{
			{Name: "Harbour", Counted: "on-time", CommitWeek: 10, DeadlineWeek: 26, Credit: 1, Weight: 3},
			{Name: "Lantern", Counted: "late", CommitWeek: 39, DeadlineWeek: 26, Credit: 0.5, Weight: 1},
		}
		Expect(CompareScores(before, after).Cause).To(Equal("Delivery +5.6: Harbour, which earns full credit, now counts for more of the plan."))
	})

	It("keeps a sliver of work without capacity, so a small change can still be named", func() {
		inits := []Initiative{
			{Name: "Harbour", Work: map[string]TeamWork{"Atlas": podWork(6)}},
			{Name: "Lantern", Work: map[string]TeamWork{"Comet": podWork(0.04)}},
		}
		s := scoreOf(scoreTeams(), inits, scoreSettings())
		Expect(scoreTeam(s, "Comet").ExcessWeeks).To(BeNumerically("~", 0.04, 1e-9))

		before, after := handScore(50, 20, 10), handScore(51, 20, 11)
		before.Teams = []ScoreTeam{{Team: "Comet", ExcessWeeks: 0.04}}
		after.Teams = []ScoreTeam{{Team: "Comet"}}
		Expect(CompareScores(before, after).Cause).To(Equal("Capacity +1: Comet has under 0.1 fewer weeks without capacity."))
	})

	It("does not count rounding noise as work without capacity", func() {
		teams := []Team{{Name: "Atlas", Tracks: 1}}
		settings := scoreSettings()
		capacity := Utilization(&Plan{Initiatives: []Initiative{{Name: "Harbour", Work: map[string]TeamWork{"Atlas": podWork(1)}}}}, teams, scoreParams())[0].CapacityWeeks
		inits := []Initiative{{Name: "Harbour", Work: map[string]TeamWork{"Atlas": podWork(capacity + 1e-12)}}}
		atlas := scoreTeam(scoreOf(teams, inits, settings), "Atlas")
		Expect(atlas.ExcessWeeks).To(Equal(0.0))
		Expect(atlas.Reason).NotTo(ContainSubstring("have no capacity"))
	})

	It("names a cause that moved the same way as the score", func() {
		before, after := handScore(50, 20, 10), handScore(52, 15, 14)
		after.Components[3].Points = 8
		before.Teams = []ScoreTeam{{Team: "Atlas", ExcessWeeks: 20}}
		after.Teams = []ScoreTeam{{Team: "Atlas", ExcessWeeks: 4}}
		Expect(CompareScores(before, after).Cause).To(Equal("Capacity +4: Atlas has 16 fewer weeks without capacity."))
	})

	It("names a contributor that moved the same way as its component", func() {
		before, after := handScore(50, 20, 10), handScore(52, 22, 10)
		before.Initiatives = []ScoreInitiative{
			{Name: "Harbour", Counted: "late", CommitWeek: 30, DeadlineWeek: 26, Credit: 0.85, Weight: 1},
			{Name: "Lantern", Counted: "late", CommitWeek: 40, DeadlineWeek: 26, Credit: 0.46, Weight: 1},
			{Name: "Meridian", Counted: "late", CommitWeek: 47, DeadlineWeek: 26, Credit: 0.2, Weight: 1},
		}
		after.Initiatives = []ScoreInitiative{
			{Name: "Harbour", Counted: "late", CommitWeek: 38, DeadlineWeek: 26, Credit: 0.54, Weight: 1},
			{Name: "Lantern", Counted: "late", CommitWeek: 36, DeadlineWeek: 26, Credit: 0.62, Weight: 1},
			{Name: "Meridian", Counted: "late", CommitWeek: 42, DeadlineWeek: 26, Credit: 0.4, Weight: 1},
		}
		Expect(CompareScores(before, after).Cause).To(Equal("Delivery +2: Meridian commits 5 weeks earlier."))
	})

	It("does not name a team that was only added as the cause of a capacity shift", func() {
		before, after := handScore(50, 20, 20), handScore(44, 20, 14)
		before.Teams = []ScoreTeam{{Team: "Atlas", ExcessWeeks: 2}}
		after.Teams = []ScoreTeam{{Team: "Atlas", ExcessWeeks: 5}, {Team: "Comet", ExcessWeeks: 30}}
		Expect(CompareScores(before, after).Cause).To(Equal("Capacity -6: Atlas has 3 more weeks without capacity."))
	})

	It("names the initiative behind a delivery change", func() {
		before, after := handScore(48, 18.4, 10), handScore(42, 12.4, 10)
		before.Initiatives = []ScoreInitiative{{Name: "Harbour", Counted: "late", CommitWeek: 30, Credit: 0.85, Weight: 1}}
		after.Initiatives = []ScoreInitiative{{Name: "Harbour", Counted: "late", CommitWeek: 34, Credit: 0.69, Weight: 1}}
		m := CompareScores(before, after)
		Expect(m.Cause).To(Equal("Delivery -6: Harbour commits 4 weeks later."))
		Expect(m.Summary).To(Equal("Plan score 48 → 42 (-6). Delivery -6: Harbour commits 4 weeks later."))
	})

	It("says when an initiative stops being scheduled", func() {
		before, after := handScore(48, 18, 10), handScore(40, 10, 10)
		before.Initiatives = []ScoreInitiative{{Name: "Harbour", Counted: "on-time", CommitWeek: 20, Credit: 1, Weight: 1}}
		after.Initiatives = []ScoreInitiative{{Name: "Harbour", Counted: "not-scheduled", Weight: 1}}
		Expect(CompareScores(before, after).Cause).To(Equal("Delivery -8: Harbour is no longer scheduled."))
	})

	It("reports removed work as a change of scope, not as that initiative's credit", func() {
		before, after := handScore(40, 10, 10), handScore(60, 30, 10)
		before.Initiatives = []ScoreInitiative{
			{Name: "Harbour", Counted: "on-time", CommitWeek: 20, Credit: 1, Weight: 1},
			{Name: "Lantern", Counted: "not-scheduled", Weight: 1},
		}
		after.Initiatives = []ScoreInitiative{{Name: "Harbour", Counted: "on-time", CommitWeek: 20, Credit: 1, Weight: 1}}
		after.Scope = ScoreScope{Counted: 1, Weeks: 30}
		m := CompareScores(before, after)
		Expect(m.ScopeChange).To(Equal(ScoreScopeChange{Initiatives: -1, Weeks: -30}))
		Expect(m.Cause).To(Equal("Delivery +20."))
		Expect(m.Summary).To(Equal("Plan score 40 → 60 (+20). Now Needs attention, was At risk. Delivery +20. " +
			"Scope changed by -1 initiatives and -30 weeks."))
	})

	It("says so when nothing moved", func() {
		m := CompareScores(handScore(50, 20, 10), handScore(50, 20, 10))
		Expect(m.Change).To(Equal(0))
		Expect(m.Summary).To(Equal("Plan score unchanged at 50."))
	})

	It("says when a plan gains or loses its score", func() {
		none := &PlanScore{AbsentReason: "There is no work to score yet: add an estimate to at least one initiative."}
		Expect(CompareScores(none, handScore(50, 20, 10)).Summary).To(Equal("Plan score is now 50."))
		Expect(CompareScores(handScore(50, 20, 10), none).Summary).To(Equal(
			"The plan no longer has a score. There is no work to score yet: add an estimate to at least one initiative."))
	})

	It("rides on an edit's impact and on a comparison of two points", func() {
		roomier := []Team{{Name: "Atlas", Tracks: 3}, {Name: "Beacon", Devs: 2, Pairs: true}}
		before := ComputeSchedule(scoreTeams(), overloaded(), scoreParams(), scoreSettings())
		after := ComputeSchedule(roomier, overloaded(), scoreParams(), scoreSettings())
		impact := CompareEdit(before, after, []string{"Harbour"}, "", nil)
		Expect(impact.ScoreMovement).NotTo(BeNil())
		Expect(impact.ScoreMovement.Change).To(BeNumerically(">", 0))

		from := BaselineInputs{Teams: scoreTeams(), Initiatives: overloaded(), Params: scoreParams(), Scheduling: scoreSettings()}
		to := from
		to.Teams = roomier
		changes := ComparePlanInputs(from, to)
		Expect(changes.ScoreMovement).NotTo(BeNil())
		Expect(changes.ScoreMovement.Change).To(Equal(impact.ScoreMovement.Change))
	})
})
