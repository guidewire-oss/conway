package planning

import (
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

// Load and the plan score count what is left of work already in flight, the
// same amount the schedule places (specs/039-plan-score.md, Decision 8).

// carried is one 40-week initiative on Atlas, three quarters done when the
// period starts, beside 8 weeks of new work.
func carried() []Initiative {
	return []Initiative{
		{Name: "Harbour", StatedPriority: 1, InFlight: true, ProgressPct: 0.75, Work: map[string]TeamWork{"Atlas": podWork(40)}},
		{Name: "Lantern", StatedPriority: 2, Work: map[string]TeamWork{"Atlas": podWork(8)}},
	}
}

func loadOf(loads []PodLoad, team string) PodLoad {
	for _, l := range loads {
		if l.Team == team {
			return l
		}
	}
	Fail("no load for " + team)
	return PodLoad{}
}

var _ = Describe("work already done on an initiative in flight", func() {
	It("is left out of a team's load", func() {
		atlas := loadOf(Utilization(&Plan{Initiatives: carried()}, scoreTeams(), scoreParams()), "Atlas")
		Expect(atlas.DemandWeeks).To(BeNumerically("~", 18, 1e-9))
		Expect(atlas.DoneWeeks).To(BeNumerically("~", 30, 1e-9))
		Expect(atlas.Rho).To(BeNumerically("~", 18/23.4, 1e-9))
		Expect(atlas.Constraint).To(BeFalse())
	})

	It("is left out of the what-if loads and lead times, before and after", func() {
		atlas := loadOf(ComputeResult(scoreTeams(), carried(), scoreParams(), 0).Loads, "Atlas")
		Expect(atlas.DemandWeeks).To(BeNumerically("~", 18, 1e-9))
		Expect(atlas.DoneWeeks).To(BeNumerically("~", 30, 1e-9))
		full := carried()
		full[0].InFlight = false
		Expect(ComputeResult(scoreTeams(), carried(), scoreParams(), 0).Initiatives[0].LeadWeeks).
			To(BeNumerically("<", ComputeResult(scoreTeams(), full, scoreParams(), 0).Initiatives[0].LeadWeeks))
	})

	It("is left out of the number on a team in the Dependencies diagram", func() {
		net := BuildNetwork(&Plan{Initiatives: carried()})
		Expect(net.Nodes).To(HaveLen(1))
		Expect(net.Nodes[0].Weeks).To(BeNumerically("~", 18, 1e-9))
		Expect(net.Nodes[0].DoneWeeks).To(BeNumerically("~", 30, 1e-9))
		Expect(net.Nodes[0].Initiatives).To(Equal(2))
	})

	It("is left out of the plan score's capacity, and the reason says so, while scope stays what was entered", func() {
		s := scoreOf(scoreTeams(), carried(), scoreSettings())
		atlas := scoreTeam(s, "Atlas")
		Expect(atlas.DemandWeeks).To(Equal(18.0))
		Expect(atlas.DoneWeeks).To(Equal(30.0))
		Expect(atlas.ExcessWeeks).To(Equal(0.0))
		Expect(atlas.Reason).To(Equal("18 weeks left to do of 23.4 available (1 track over 26 weeks, less 10% capacity loss). All of it fits. " +
			"30 weeks already done on work in flight are not counted."))
		Expect(scoreComponent(s, "capacity").Value).To(Equal(1.0))
		Expect(scoreComponent(s, "capacity").Reason).To(ContainSubstring("18 of 18 weeks of work"))
		Expect(s.Scope.Weeks).To(Equal(48.0))
	})

	It("still reports what has no capacity when the remainder does not fit", func() {
		inits := carried()
		inits[0].ProgressPct = 0.25 // 30 weeks left, plus 8
		atlas := scoreTeam(scoreOf(scoreTeams(), inits, scoreSettings()), "Atlas")
		Expect(atlas.Reason).To(Equal("38 weeks left to do of 23.4 available (1 track over 26 weeks, less 10% capacity loss). 14.6 weeks have no capacity. " +
			"10 weeks already done on work in flight are not counted."))
	})

	It("counts the full estimate when progress is entered without marking the work in flight", func() {
		inits := carried()
		inits[0].InFlight = false
		atlas := loadOf(Utilization(&Plan{Initiatives: inits}, scoreTeams(), scoreParams()), "Atlas")
		Expect(atlas.DemandWeeks).To(BeNumerically("~", 48, 1e-9))
		Expect(atlas.DoneWeeks).To(Equal(0.0))
		Expect(scoreTeam(scoreOf(scoreTeams(), inits, scoreSettings()), "Atlas").Reason).To(HavePrefix("48 weeks asked of 23.4 available"))
	})

	It("counts nothing for work that is finished", func() {
		inits := carried()
		inits[0].ProgressPct = 1
		atlas := loadOf(Utilization(&Plan{Initiatives: inits}, scoreTeams(), scoreParams()), "Atlas")
		Expect(atlas.DemandWeeks).To(BeNumerically("~", 8, 1e-9))
		Expect(atlas.DoneWeeks).To(BeNumerically("~", 40, 1e-9))
	})

	It("still scores a plan whose estimated work is all done, and does not call it unestimated", func() {
		inits := []Initiative{{Name: "Harbour", StatedPriority: 1, InFlight: true, ProgressPct: 1, Work: map[string]TeamWork{"Atlas": podWork(40)}}}
		s := scoreOf(scoreTeams(), inits, scoreSettings())
		Expect(s.AbsentReason).To(BeEmpty())
		Expect(s.Value).NotTo(BeNil())
		Expect(s.Scope.Weeks).To(Equal(40.0))
		Expect(scoreComponent(s, "capacity").Value).To(Equal(1.0))
		Expect(scoreTeam(s, "Atlas").Reason).To(Equal("No work left in this plan. 23.4 weeks unused (1 track over 26 weeks, less 10% capacity loss). " +
			"40 weeks already done on work in flight are not counted."))
	})

	It("does not read as removed scope when progress is entered", func() {
		fresh := carried()
		fresh[0].InFlight, fresh[0].ProgressPct = false, 0
		before := scoreOf(scoreTeams(), fresh, scoreSettings())
		after := scoreOf(scoreTeams(), carried(), scoreSettings())
		Expect(after.Scope).To(Equal(before.Scope))
	})

	It("says so when the work already done is too small to round to a tenth of a week", func() {
		inits := []Initiative{{Name: "Harbour", StatedPriority: 1, InFlight: true, ProgressPct: 0.004, Work: map[string]TeamWork{"Atlas": podWork(10)}}}
		atlas := scoreTeam(scoreOf(scoreTeams(), inits, scoreSettings()), "Atlas")
		Expect(atlas.Reason).To(ContainSubstring("10 weeks left to do of 23.4 available"))
		Expect(atlas.Reason).To(HaveSuffix("under 0.1 weeks already done on work in flight are not counted."))
	})

	It("scores a plan whose whole estimate is under a tenth of a week", func() {
		inits := []Initiative{{Name: "Harbour", StatedPriority: 1, Work: map[string]TeamWork{"Atlas": podWork(0.04)}}}
		s := scoreOf(scoreTeams(), inits, scoreSettings())
		Expect(s.AbsentReason).To(BeEmpty())
		Expect(s.Value).NotTo(BeNil())
		// It is scored, so nothing may present it as a plan with no work.
		Expect(s.Scope.Weeks).To(BeNumerically("~", 0.04, 1e-9))
		Expect(scoreTeam(s, "Atlas").Reason).To(HavePrefix("under 0.1 weeks asked of 23.4 available"))
		Expect(scoreComponent(s, "capacity").Reason).To(ContainSubstring("under 0.1 of under 0.1 weeks of work"))
	})

	It("names an overload under a tenth of a week in the capacity reason", func() {
		// Atlas has 23.4 weeks; 23.44 asked leaves 0.04 without capacity.
		inits := []Initiative{{Name: "Harbour", StatedPriority: 1, Work: map[string]TeamWork{"Atlas": podWork(23.44)}}}
		s := scoreOf(scoreTeams(), inits, scoreSettings())
		Expect(scoreComponent(s, "capacity").Reason).To(HaveSuffix("under 0.1 weeks have no capacity."))
	})

	It("leaves a negative estimate on work not in flight counted as it was", func() {
		inits := []Initiative{
			{Name: "Harbour", StatedPriority: 1, Work: map[string]TeamWork{"Atlas": podWork(8)}},
			{Name: "Lantern", StatedPriority: 2, Work: map[string]TeamWork{"Atlas": podWork(-3)}},
		}
		atlas := loadOf(Utilization(&Plan{Initiatives: inits}, scoreTeams(), scoreParams()), "Atlas")
		Expect(atlas.DemandWeeks).To(BeNumerically("~", 5, 1e-9))
		Expect(atlas.DoneWeeks).To(BeZero())
	})

	It("is a new scoring rule, so scores from before it are not compared with scores after", func() {
		Expect(ScoreRuleVersion).To(Equal(2))
	})
})
