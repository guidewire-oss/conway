package planning

import (
	"math"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

// A team's own progress on an initiative in flight decides what that team has
// left; the initiative's figure covers teams without one, and the overall
// figure is weeks done over weeks entered (specs/043-team-progress.md).

func done(f float64) *float64 { return &f }

func withProgress(w TeamWork, f float64) TeamWork {
	w.ProgressPct = done(f)
	return w
}

// split is one initiative in flight: Atlas (10 weeks) has finished and says
// so; Beacon (30 weeks) has no figure of its own and uses the initiative's 50%.
func split() []Initiative {
	return []Initiative{{Name: "Harbour", StatedPriority: 1, InFlight: true, ProgressPct: 0.5,
		Work: map[string]TeamWork{"Atlas": withProgress(podWork(10), 1), "Beacon": podWork(30)}}}
}

func sliceFor(si *ScheduledInitiative, pod string) *WorkSlice {
	for i := range si.Slices {
		if si.Slices[i].Pod == pod {
			return &si.Slices[i]
		}
	}
	return nil
}

var _ = Describe("progress entered per team on an initiative in flight", func() {
	It("uses the team's own figure for that team's load and the initiative's for the others", func() {
		loads := Utilization(&Plan{Initiatives: split()}, scoreTeams(), scoreParams())
		Expect(loadOf(loads, "Atlas").DemandWeeks).To(BeNumerically("~", 0, 1e-9))
		Expect(loadOf(loads, "Atlas").DoneWeeks).To(BeNumerically("~", 10, 1e-9))
		Expect(loadOf(loads, "Beacon").DemandWeeks).To(BeNumerically("~", 15, 1e-9))
		Expect(loadOf(loads, "Beacon").DoneWeeks).To(BeNumerically("~", 15, 1e-9))
	})

	It("uses it in the what-if loads, the Dependencies diagram and the plan score", func() {
		Expect(loadOf(ComputeResult(scoreTeams(), split(), scoreParams(), 0).Loads, "Atlas").DemandWeeks).
			To(BeNumerically("~", 0, 1e-9))
		byTeam := map[string]float64{}
		for _, n := range BuildNetwork(&Plan{Initiatives: split()}).Nodes {
			byTeam[n.Team] = n.Weeks
		}
		Expect(byTeam).To(HaveKeyWithValue("Beacon", BeNumerically("~", 15, 1e-9)))
		Expect(byTeam["Atlas"]).To(BeNumerically("~", 0, 1e-9))
		s := scoreOf(scoreTeams(), split(), scoreSettings())
		Expect(scoreTeam(s, "Beacon").DemandWeeks).To(Equal(15.0))
		Expect(scoreTeam(s, "Beacon").DoneWeeks).To(Equal(15.0))
		Expect(s.Scope.Weeks).To(Equal(40.0))
	})

	It("leaves a finished team no weeks in the schedule and does not move the other team's slice", func() {
		whole := split()
		whole[0].Work["Atlas"] = podWork(10)
		before := scheduledFor(ComputeSchedule(scoreTeams(), whole, scoreParams(), scoreSettings()), "Harbour")
		after := scheduledFor(ComputeSchedule(scoreTeams(), split(), scoreParams(), scoreSettings()), "Harbour")
		Expect(sliceFor(before, "Atlas").RemainingWeeks).To(BeNumerically(">", 0))
		Expect(sliceFor(after, "Atlas").RemainingWeeks).To(Equal(0.0))
		Expect(sliceFor(after, "Atlas").FinishWeek).To(Equal(sliceFor(after, "Atlas").StartWeek))
		Expect(sliceFor(after, "Beacon").RemainingWeeks).To(Equal(sliceFor(before, "Beacon").RemainingWeeks))
		Expect(sliceFor(after, "Beacon").FinishWeek).To(Equal(sliceFor(before, "Beacon").FinishWeek))
	})

	It("lets a team report less progress than the initiative's figure", func() {
		inits := split()
		inits[0].Work["Beacon"] = withProgress(podWork(30), 0)
		Expect(loadOf(Utilization(&Plan{Initiatives: inits}, scoreTeams(), scoreParams()), "Beacon").DemandWeeks).
			To(BeNumerically("~", 30, 1e-9))
	})

	It("counts no progress, the team's or the initiative's, when the initiative is not in flight", func() {
		inits := split()
		inits[0].InFlight = false
		loads := Utilization(&Plan{Initiatives: inits}, scoreTeams(), scoreParams())
		Expect(loadOf(loads, "Atlas").DemandWeeks).To(BeNumerically("~", 10, 1e-9))
		Expect(loadOf(loads, "Beacon").DemandWeeks).To(BeNumerically("~", 30, 1e-9))
		Expect(inits[0].OverallProgress()).To(Equal(0.0))
	})

	It("clamps a stored figure outside 0 to 1", func() {
		inits := split()
		inits[0].Work["Atlas"] = withProgress(podWork(10), 7)
		inits[0].Work["Beacon"] = withProgress(podWork(30), -2)
		loads := Utilization(&Plan{Initiatives: inits}, scoreTeams(), scoreParams())
		Expect(loadOf(loads, "Atlas").DemandWeeks).To(BeNumerically("~", 0, 1e-9))
		Expect(loadOf(loads, "Beacon").DemandWeeks).To(BeNumerically("~", 30, 1e-9))
	})

	Describe("the overall figure for the initiative", func() {
		It("is weeks done over weeks entered", func() {
			it := Initiative{InFlight: true, Work: map[string]TeamWork{
				"Atlas": withProgress(podWork(10), 1), "Beacon": withProgress(podWork(30), 0)}}
			Expect(it.OverallProgress()).To(BeNumerically("~", 0.25, 1e-9))
		})

		It("weights a team using the initiative's figure by its weeks", func() {
			Expect(split()[0].OverallProgress()).To(BeNumerically("~", 0.625, 1e-9))
		})

		It("equals the initiative's figure when no team has its own", func() {
			it := Initiative{InFlight: true, ProgressPct: 0.4, Work: map[string]TeamWork{
				"Atlas": podWork(10), "Beacon": podWork(30)}}
			Expect(it.OverallProgress()).To(BeNumerically("~", 0.4, 1e-9))
		})

		It("is the initiative's figure when no team has entered weeks", func() {
			it := Initiative{InFlight: true, ProgressPct: 0.4, Work: map[string]TeamWork{
				"Atlas": {InPath: true, ProgressPct: done(1)}}}
			Expect(it.OverallProgress()).To(BeNumerically("~", 0.4, 1e-9))
		})

		It("is stated on the schedule result for an initiative in flight, at 0% too, and absent otherwise", func() {
			si := scheduledFor(ComputeSchedule(scoreTeams(), split(), scoreParams(), scoreSettings()), "Harbour")
			Expect(si.ProgressPct).To(HaveValue(BeNumerically("~", 0.625, 1e-9)))
			none := split()
			none[0].ProgressPct = 0
			none[0].Work["Atlas"] = podWork(10)
			si = scheduledFor(ComputeSchedule(scoreTeams(), none, scoreParams(), scoreSettings()), "Harbour")
			Expect(si.ProgressPct).To(HaveValue(Equal(0.0)))
			none[0].InFlight = false
			si = scheduledFor(ComputeSchedule(scoreTeams(), none, scoreParams(), scoreSettings()), "Harbour")
			Expect(si.ProgressPct).To(BeNil())
		})
	})

	Describe("editing", func() {
		edit := func(tp map[string]*float64) ([]Initiative, error) {
			return ApplyInitiativeEdits(split(), []InitiativeEdit{{Name: "Harbour", TeamProgress: tp}},
				scoreSettings(), 26)
		}

		It("sets one team's figure and leaves the teams not named alone", func() {
			out, err := edit(map[string]*float64{"Beacon": done(0.2)})
			Expect(err).NotTo(HaveOccurred())
			Expect(*out[0].Work["Beacon"].ProgressPct).To(Equal(0.2))
			Expect(*out[0].Work["Atlas"].ProgressPct).To(Equal(1.0))
			Expect(out[0].Work["Beacon"].Weeks).To(Equal(30.0))
		})

		It("removes a team's figure when sent as null", func() {
			out, err := edit(map[string]*float64{"Atlas": nil})
			Expect(err).NotTo(HaveOccurred())
			Expect(out[0].Work["Atlas"].ProgressPct).To(BeNil())
		})

		It("does not write into the caller's initiatives", func() {
			inits := split()
			_, err := ApplyInitiativeEdits(inits, []InitiativeEdit{{Name: "Harbour",
				TeamProgress: map[string]*float64{"Beacon": done(0.2)}}}, scoreSettings(), 26)
			Expect(err).NotTo(HaveOccurred())
			Expect(inits[0].Work["Beacon"].ProgressPct).To(BeNil())
		})

		It("refuses a figure outside 0 to 100% and names the team", func() {
			for _, bad := range []float64{-0.01, 1.01, math.NaN(), math.Inf(1)} {
				_, err := edit(map[string]*float64{"Beacon": done(bad)})
				Expect(err).To(MatchError(ContainSubstring("Harbour: progress for Beacon must be between 0% and 100%")))
			}
		})

		It("refuses a team with no work on the initiative", func() {
			_, err := edit(map[string]*float64{"Cascade": done(0.5)})
			Expect(err).To(MatchError(ContainSubstring("Harbour: Cascade has no work on this initiative, so it has no progress to record")))
		})

		It("refuses a team that is listed on the initiative and takes no part in it", func() {
			inits := split()
			inits[0].Work["Cascade"] = TeamWork{}
			_, err := ApplyInitiativeEdits(inits, []InitiativeEdit{{Name: "Harbour",
				TeamProgress: map[string]*float64{"Cascade": done(0.5)}}}, scoreSettings(), 26)
			Expect(err).To(MatchError(ContainSubstring("Harbour: Cascade has no work on this initiative, so it has no progress to record")))
		})

		It("keeps a team's figure when its weeks are resized on the timeline", func() {
			out, err := ApplyInitiativeEdits(split(), []InitiativeEdit{{Name: "Harbour",
				EstimateEdits: map[string]float64{"Atlas": 12}}}, scoreSettings(), 26)
			Expect(err).NotTo(HaveOccurred())
			Expect(out[0].Work["Atlas"].Weeks).To(Equal(12.0))
			Expect(*out[0].Work["Atlas"].ProgressPct).To(Equal(1.0))
		})
	})

	It("reports two team figures that read the same in words and differ in value", func() {
		a, b := split()[0], split()[0]
		b.Work = map[string]TeamWork{"Atlas": withProgress(podWork(10), 0.9999), "Beacon": podWork(30)}
		Expect(initiativeChanges(a, b)).To(ConsistOf(
			FieldChange{Kind: ChangeOther, Team: "Atlas", From: "team-progress: 1", To: "team-progress: 0.9999"}))
	})

	It("is copied, not shared, when a plan's inputs are kept as an agreement", func() {
		src := split()
		kept := copyInitiatives(src)
		Expect(kept[0].Work["Atlas"].ProgressPct).To(HaveValue(Equal(1.0)))
		Expect(kept[0].Work["Atlas"].ProgressPct).NotTo(BeIdenticalTo(src[0].Work["Atlas"].ProgressPct))
		*src[0].Work["Atlas"].ProgressPct = 0.1
		Expect(kept[0].Work["Atlas"].ProgressPct).To(HaveValue(Equal(1.0)))
	})

	It("is named per team when two points in plan history differ", func() {
		a, b := split()[0], split()[0]
		b.Work = map[string]TeamWork{"Atlas": podWork(10), "Beacon": withProgress(podWork(30), 0.2)}
		Expect(initiativeChanges(a, b)).To(ConsistOf(
			FieldChange{Kind: ChangeTeamProgress, Team: "Atlas", From: "100%", To: "none of its own"},
			FieldChange{Kind: ChangeTeamProgress, Team: "Beacon", From: "none of its own", To: "20%"},
		))
	})
})
