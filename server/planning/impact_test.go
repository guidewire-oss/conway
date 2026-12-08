package planning

import (
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

// specs/036-direct-plan-editing.md:210: the impact of an edit is read from the
// schedule before it and the schedule after it.
var _ = Describe("CompareEdit", func() {
	teams := []Team{{Name: "Pod", Tracks: 1}, {Name: "Other", Tracks: 1}}
	sp := SchedulingParams{PeriodStart: specPeriodStart, BufferPct: pctOf(0), WipModel: WipOff}
	params := Params{HorizonWeeks: 40, CapacityLoss: 0}
	work := func(weeks float64) map[string]TeamWork {
		return map[string]TeamWork{"Pod": {Weeks: weeks, Estimated: true, InPath: true}}
	}
	week := func(n int) *int { return &n }
	base := func() []Initiative {
		return []Initiative{
			{Name: "Holder", Work: work(12), TargetDate: weekDate(14)},
			{Name: "Mover", Work: work(6)},
			{Name: "Elsewhere", Work: map[string]TeamWork{"Other": {Weeks: 5, Estimated: true, InPath: true}}},
		}
	}
	schedule := func(inits []Initiative) *Schedule { return ComputeSchedule(teams, inits, params, sp) }

	It("names the work a hand-placed slice pushes and the target it costs", func() {
		before := base()
		after := base()
		after[1].PinnedStarts = map[string]int{"Pod": 2}

		impact := CompareEdit(schedule(before), schedule(after), []string{"Mover"}, "Pod", week(2))

		Expect(*impact.LandedStart).To(Equal(2))
		Expect(impact.HeldBy).To(BeEmpty())
		Expect(impact.Moved).To(Equal([]MovedSlice{{Initiative: "Holder", Pod: "Pod",
			FromStart: 0, FromFinish: 12, ToStart: 8, ToFinish: 20}}))
		Expect(impact.MovedTeams).To(Equal(1))
		Expect(impact.Commits[0]).To(Equal(CommitChange{Initiative: "Holder", FromWeek: 12, ToWeek: 20, MissesTarget: true}))
		Expect(impact.Summary).To(ContainSubstring("Moves 1 other slice on 1 team."))
		Expect(impact.Summary).To(ContainSubstring("Holder commits 8 weeks later and misses its target."))
		Expect(impact.Summary).To(ContainSubstring("Mover commits 10 weeks earlier."))
	})

	It("says why the slice did not land on the week asked for", func() {
		before := base()
		before[1].AfterInitiatives = []string{"Holder"}
		after := base()
		after[1].AfterInitiatives = []string{"Holder"}
		after[1].PinnedStarts = map[string]int{"Pod": 2}

		impact := CompareEdit(schedule(before), schedule(after), []string{"Mover"}, "Pod", week(2))

		Expect(*impact.LandedStart).To(Equal(12))
		Expect(impact.Moved).To(BeEmpty())
		Expect(impact.Summary).To(Equal("Starts in week 12, not week 2: work it depends on is not finished."))
	})

	It("reports a quiet edit plainly", func() {
		before := base()
		after := base()
		after[2].PinnedStarts = map[string]int{"Other": 3}

		impact := CompareEdit(schedule(before), schedule(after), []string{"Elsewhere"}, "Other", week(3))

		Expect(impact.Moved).To(BeEmpty())
		Expect(impact.Summary).To(Equal("Elsewhere commits 3 weeks later."))
	})

	It("counts a stretched estimate's effect without a requested week", func() {
		before := base()
		before[0], before[1] = before[1], before[0] // Mover first, Holder after it
		after := base()
		after[0], after[1] = after[1], after[0]
		after[0].Work = work(9)

		impact := CompareEdit(schedule(before), schedule(after), []string{"Mover"}, "", nil)

		Expect(impact.LandedStart).To(BeNil())
		Expect(impact.Moved).To(HaveLen(1))
		Expect(impact.Moved[0].ToStart - impact.Moved[0].FromStart).To(Equal(3))
	})

	It("caps the commit dates it names", func() {
		impact := EditImpact{Commits: []CommitChange{
			{Initiative: "A", FromWeek: 1, ToWeek: 3}, {Initiative: "B", FromWeek: 1, ToWeek: 2},
			{Initiative: "C", FromWeek: 4, ToWeek: 3}, {Initiative: "D", FromWeek: 1, ToWeek: 2},
			{Initiative: "E", FromWeek: 1, ToWeek: 2}}}
		Expect(impact.summarise()).To(Equal("A commits 2 weeks later. B commits 1 week later. C commits 1 week earlier. 2 more commit dates change."))
	})

	It("counts one hidden commit date in the singular", func() {
		impact := EditImpact{Commits: []CommitChange{
			{Initiative: "A", FromWeek: 1, ToWeek: 3}, {Initiative: "B", FromWeek: 1, ToWeek: 2},
			{Initiative: "C", FromWeek: 4, ToWeek: 3}, {Initiative: "D", FromWeek: 1, ToWeek: 2}}}
		Expect(impact.summarise()).To(HaveSuffix("1 more commit date changes."))
	})

	// Work the period cannot hold has no weeks; its zero commit week is not
	// an earlier date.
	It("says work left the period instead of reading it as an earlier commit", func() {
		before := &Schedule{Initiatives: []ScheduledInitiative{
			{Name: "Mover", CommitWeek: 4, Verdict: verdictOnTime},
			{Name: "Pushed", CommitWeek: 9, Verdict: verdictOnTime, Slices: []WorkSlice{{Pod: "Pod", StartWeek: 5, FinishWeek: 9}}},
			{Name: "Back", Verdict: verdictBeyondHorizon}}}
		after := &Schedule{Initiatives: []ScheduledInitiative{
			{Name: "Mover", CommitWeek: 4, Verdict: verdictOnTime},
			{Name: "Pushed", Verdict: verdictBeyondHorizon},
			{Name: "Back", CommitWeek: 7, Verdict: verdictOnTime},
			{Name: "Slipped", CommitWeek: 6, Verdict: verdictOnTime}}}
		before.Initiatives = append(before.Initiatives, ScheduledInitiative{Name: "Slipped", CommitWeek: 5, Verdict: verdictOnTime})

		impact := CompareEdit(before, after, []string{"Mover"}, "", nil)

		Expect(impact.Commits).To(HaveLen(3))
		Expect(impact.Commits[0]).To(Equal(CommitChange{Initiative: "Pushed", FromWeek: 9, LeavesPeriod: true}))
		Expect(impact.Commits[1].Initiative).To(Equal("Slipped"), "a real slip ranks ahead of work that came back")
		Expect(impact.Commits[2]).To(Equal(CommitChange{Initiative: "Back", ToWeek: 7, EntersPeriod: true}))
		Expect(impact.Summary).To(Equal("Pushed no longer fits in the period. Slipped commits 1 week later. Back now fits in the period."))
	})

	It("leaves every edited initiative out of the work an edit moved", func() {
		before := base()
		after := base()
		after[0].Work = work(8)
		after[1].Work = work(9)

		impact := CompareEdit(schedule(before), schedule(after), []string{"Holder", "Mover"}, "", nil)

		Expect(impact.Initiative).To(Equal("Holder"))
		Expect(impact.Moved).To(BeEmpty(), "Mover moved, and Mover is part of the edit")
	})

	It("answers without a schedule to compare", func() {
		Expect(CompareEdit(nil, nil, []string{"Mover"}, "Pod", nil).Summary).To(ContainSubstring("could not be worked out"))
	})
})
