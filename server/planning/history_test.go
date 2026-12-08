package planning

import (
	"reflect"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

// specs/035-living-plan-history.md:133 — the comparison between two history points.
var _ = Describe("ComparePlanInputs", func() {
	var before BaselineInputs

	// after returns an independent copy of the demo plan for one test to change.
	after := func() BaselineInputs {
		return NewBaselineInputs(before.Teams, before.Initiatives, before.Params, before.Scheduling)
	}
	initiative := func(in *BaselineInputs, name string) *Initiative {
		for i := range in.Initiatives {
			if in.Initiatives[i].Name == name {
				return &in.Initiatives[i]
			}
		}
		Fail("no initiative named " + name)
		return nil
	}
	changeFor := func(c PlanChanges, name string) InitiativeChange {
		for _, ic := range c.Initiatives {
			if ic.Name == name {
				return ic
			}
		}
		Fail("no change reported for " + name)
		return InitiativeChange{}
	}
	kinds := func(cs []FieldChange) []string {
		out := []string{}
		for _, c := range cs {
			out = append(out, c.Kind)
		}
		return out
	}

	BeforeEach(func() {
		teams, inits := Demo()
		before = NewBaselineInputs(teams, inits, Params{HorizonWeeks: 26, CapacityLoss: 0.1}, DemoScheduling())
	})

	It("reports nothing when the inputs are identical", func() {
		c := ComparePlanInputs(before, after())

		Expect(c.Initiatives).To(BeEmpty())
		Expect(c.Added).To(BeEmpty())
		Expect(c.Removed).To(BeEmpty())
		Expect(c.Teams).To(BeEmpty())
		Expect(c.Settings).To(BeEmpty())
		Expect(c.Summary.Unchanged).To(Equal(len(before.Initiatives)))
	})

	// AC 2.2
	It("itemises a changed priority, target date and team estimate with both values", func() {
		to := after()
		it := initiative(&to, "Telemetry GA")
		was := *it
		it.StatedPriority = was.StatedPriority + 5
		it.TargetDate = "2026-12-01"
		w := it.Work["Granite"]
		w.Weeks = 9
		it.Work["Granite"] = w

		c := ComparePlanInputs(before, to)
		got := changeFor(c, "Telemetry GA")

		Expect(got.Changes).To(ContainElement(FieldChange{Kind: ChangeEstimate, Team: "Granite", From: "4 weeks", To: "9 weeks"}))
		Expect(kinds(got.Changes)).To(ContainElements(ChangePriority, ChangeTargetDate))
		for _, ch := range got.Changes {
			if ch.Kind == ChangeTargetDate {
				Expect(ch.To).To(Equal("2026-12-01"))
				Expect(ch.From).To(Equal(orNone(was.TargetDate)))
			}
		}
		Expect(c.Summary.Reprioritised).To(Equal(1))
		Expect(c.Summary.Retargeted).To(Equal(1))
		Expect(c.Summary.Rescoped).To(Equal(1))
	})

	// AC 2.3
	It("lists added and removed initiatives separately from movement", func() {
		to := after()
		to.Initiatives = to.Initiatives[1:]
		to.Initiatives = append(to.Initiatives, Initiative{Name: "Audit export",
			Work: map[string]TeamWork{"Atlas": {Weeks: 3, Estimated: true, InPath: true}}})

		c := ComparePlanInputs(before, to)

		Expect(c.Added).To(HaveLen(1))
		Expect(c.Added[0].Name).To(Equal("Audit export"))
		Expect(c.Added[0].EstimateWeeks).To(Equal(3.0))
		Expect(c.Removed).To(HaveLen(1))
		Expect(c.Removed[0].Name).To(Equal(before.Initiatives[0].Name))
		for _, ic := range c.Initiatives {
			Expect(ic.Name).NotTo(BeElementOf("Audit export", before.Initiatives[0].Name))
		}
		Expect(c.Summary.Added).To(Equal(1))
		Expect(c.Summary.Removed).To(Equal(1))
	})

	It("names a team joining and leaving an initiative as scope", func() {
		to := after()
		it := initiative(&to, "Telemetry GA")
		delete(it.Work, "Granite")
		it.Work["Harbor"] = TeamWork{InPath: true}

		got := changeFor(ComparePlanInputs(before, to), "Telemetry GA")

		Expect(got.Changes).To(ContainElements(
			FieldChange{Kind: ChangeTeamRemoved, Team: "Granite", From: "4 weeks", To: "not involved"},
			FieldChange{Kind: ChangeTeamAdded, Team: "Harbor", From: "not involved", To: "no estimate"},
		))
	})

	// AC 3.4: a participation change is reported even when the same team's
	// estimate changes too.
	It("reports a team-work field with no wording beside a named change", func() {
		to := after()
		it := initiative(&to, "Telemetry GA")
		w := it.Work["Granite"]
		w.Weeks = 9
		w.InPath = false
		it.Work["Granite"] = w

		got := changeFor(ComparePlanInputs(before, to), "Telemetry GA")

		Expect(got.Changes).To(ContainElements(
			FieldChange{Kind: ChangeEstimate, Team: "Granite", From: "4 weeks", To: "9 weeks"},
			FieldChange{Kind: ChangeOther, Team: "Granite", From: "inPath: true", To: "inPath: false"},
		))
	})

	It("reports an estimate whose stored value moved but reads the same", func() {
		a := Initiative{Name: "X", Work: map[string]TeamWork{"Atlas": {InPath: true, DependsOn: []string{"Beacon"}}}}
		b := Initiative{Name: "X", Work: map[string]TeamWork{"Atlas": {InPath: true, Weeks: 3}}}

		got := initiativeChanges(a, b)

		Expect(got).To(ContainElements(
			FieldChange{Kind: ChangeDependency, Team: "Atlas", From: "Beacon", To: "none"},
			FieldChange{Kind: ChangeOther, Team: "Atlas", From: "estimate detail", To: "changed"},
		))
	})

	// AC 3.4: wording rounds to a tenth of a percent; the stored value does not.
	It("reports a fraction that changed by less than its wording shows", func() {
		to := after()
		to.Params.CapacityLoss = 0.1002 // from 0.1: both read "10%"
		initiative(&to, "Telemetry GA").KitPct = 0.5004
		from := after()
		initiative(&from, "Telemetry GA").KitPct = 0.5001

		c := ComparePlanInputs(from, to)

		Expect(c.Settings).To(ContainElement(FieldChange{Kind: ChangeOther, From: "capacity-loss: 0.1", To: "capacity-loss: 0.1002"}))
		Expect(changeFor(c, "Telemetry GA").Changes).To(ContainElement(
			FieldChange{Kind: ChangeOther, From: "readiness: 0.5001", To: "readiness: 0.5004"}))
	})

	It("reports a work entry that differs although the team takes no part", func() {
		a := Initiative{Name: "X", Tier: 1, Work: map[string]TeamWork{"Atlas": {DependsOn: []string{"Beacon"}}}}
		b := Initiative{Name: "X", Tier: 2, Work: map[string]TeamWork{"Atlas": {}}}

		got := initiativeChanges(a, b)

		Expect(got).To(ContainElements(
			FieldChange{Kind: ChangeTier, From: "T1", To: "T2"},
			FieldChange{Kind: ChangeOther, Team: "Atlas", From: "earlier value", To: "changed"},
		))
	})

	It("reports an empty work entry that exists at only one point", func() {
		a := Initiative{Name: "X", Tier: 1, Work: map[string]TeamWork{}}
		b := Initiative{Name: "X", Tier: 2, Work: map[string]TeamWork{"Atlas": {}}}

		Expect(initiativeChanges(a, b)).To(ContainElement(
			FieldChange{Kind: ChangeOther, Team: "Atlas", From: "earlier value", To: "changed"}))
		Expect(initiativeChanges(b, a)).To(ContainElement(
			FieldChange{Kind: ChangeOther, Team: "Atlas", From: "earlier value", To: "changed"}))
	})

	// AC 2.4
	It("itemises a changed team and a changed plan setting", func() {
		to := after()
		to.Teams[3].Tracks = 4 // Delta
		to.Scheduling.WipModel = "drum-gated"
		to.Params.HorizonWeeks = 39

		c := ComparePlanInputs(before, to)

		Expect(c.Teams).To(HaveLen(1))
		Expect(c.Teams[0]).To(Equal(TeamChange{Name: "Delta", Status: "changed", TracksFrom: 2, TracksTo: 4,
			Changes: []FieldChange{{Kind: ChangeTracks, From: "2", To: "4"}}}))
		Expect(c.Settings).To(ContainElements(
			FieldChange{Kind: "wipModel", From: "not set", To: "drum-gated"},
			FieldChange{Kind: ChangePeriodLength, From: "26 weeks", To: "39 weeks"},
		))
	})

	It("reports added and removed teams with their tracks", func() {
		to := after()
		to.Teams = append(to.Teams[:9:9], Team{Name: "Kestrel", Devs: 6, Pairs: true})

		c := ComparePlanInputs(before, to)

		Expect(c.Teams).To(ContainElements(
			TeamChange{Name: "Juniper", Status: "removed", TracksFrom: 4},
			TeamChange{Name: "Kestrel", Status: "added", TracksTo: 3},
		))
	})

	// AC 2.5
	It("shows both positions and a later commitment when an estimate grows", func() {
		to := after()
		it := initiative(&to, "Telemetry GA")
		w := it.Work["Delta"]
		w.Weeks *= 3
		it.Work["Delta"] = w

		c := ComparePlanInputs(before, to)
		got := changeFor(c, "Telemetry GA")

		Expect(c.MovementBasis).To(Equal(BasisDates))
		Expect(got.From.Scheduled).To(BeTrue())
		Expect(got.To.Scheduled).To(BeTrue())
		Expect(got.From.CommitDate).NotTo(BeEmpty())
		Expect(got.To.CommitDate > got.From.CommitDate).To(BeTrue(), "ISO dates order as text")
		// The start is part of the position at both points, as a week and a date.
		for _, at := range []SchedulePosition{got.From, got.To} {
			Expect(at.StartWeek).NotTo(BeNil())
			Expect(*at.StartWeek).To(BeNumerically("<=", *at.CommitWeek))
			Expect(at.StartDate).To(MatchRegexp(`^\d{4}-\d{2}-\d{2}$`))
			Expect(at.StartDate <= at.CommitDate).To(BeTrue())
		}
		Expect(got.Movement).To(Equal(MovementLater))
		Expect(*got.CommitShiftDays).To(Equal(7 * (*got.To.CommitWeek - *got.From.CommitWeek)))
		Expect(c.Summary.MovedLater).To(BeNumerically(">=", 1))
	})

	It("lists an initiative that moved only because another one changed", func() {
		to := after()
		it := initiative(&to, "Telemetry GA")
		w := it.Work["Delta"]
		w.Weeks *= 3
		it.Work["Delta"] = w

		c := ComparePlanInputs(before, to)

		knockOn := 0
		for _, ic := range c.Initiatives {
			if ic.Name != "Telemetry GA" && len(ic.Changes) == 0 {
				Expect(ic.Movement).NotTo(Equal(MovementUnchanged))
				knockOn++
			}
		}
		Expect(knockOn).To(BeNumerically(">", 0), "tripling the constraint team's work should displace other work")
	})

	// AC 3.1
	It("gives unscheduled work no dates and no movement figure", func() {
		to := after()
		for i := range to.Teams {
			to.Teams[i].Tracks, to.Teams[i].Devs = 0, 0
		}

		c := ComparePlanInputs(before, to)

		Expect(c.Summary.NewlyUnscheduled).To(BeNumerically(">", 0))
		Expect(c.Summary.MovedEarlier).To(BeZero())
		for _, ic := range c.Initiatives {
			Expect(ic.To.Scheduled).To(BeFalse())
			Expect(ic.To.StartWeek).To(BeNil())
			Expect(ic.To.CommitWeek).To(BeNil())
			Expect(ic.To.CommitDate).To(BeEmpty())
			Expect(ic.CommitShiftDays).To(BeNil())
			Expect(ic.Movement).To(BeElementOf(MovementNewlyUnplaced, MovementUnplaced))
		}
	})

	It("counts work that becomes scheduled again", func() {
		from := after()
		for i := range from.Teams {
			from.Teams[i].Tracks, from.Teams[i].Devs = 0, 0
		}

		c := ComparePlanInputs(from, before)

		Expect(c.Summary.NewlyScheduled).To(BeNumerically(">", 0))
		Expect(c.Summary.MovedLater).To(BeZero())
	})

	// AC 3.2
	It("measures movement in calendar days when the period start moves", func() {
		to := after()
		to.Scheduling.PeriodStart = "2026-01-19" // two weeks after the demo's 2026-01-05

		c := ComparePlanInputs(before, to)

		Expect(c.MovementBasis).To(Equal(BasisDates))
		Expect(c.Settings).To(ContainElement(FieldChange{Kind: "periodStart", From: "2026-01-05", To: "2026-01-19"}))
		moved := 0
		for _, ic := range c.Initiatives {
			if ic.CommitShiftDays == nil {
				continue
			}
			moved++
			weekShift := 7 * (*ic.To.CommitWeek - *ic.From.CommitWeek)
			Expect(*ic.CommitShiftDays).To(Equal(weekShift+14), ic.Name)
		}
		Expect(moved).To(BeNumerically(">", 0))
	})

	// AC 3.3
	It("withholds movement when only one point has a period start", func() {
		to := after()
		to.Scheduling.PeriodStart = ""

		c := ComparePlanInputs(before, to)

		Expect(c.MovementBasis).To(Equal(BasisNone))
		Expect(c.MovementNote).To(ContainSubstring("not comparable"))
		Expect(c.Summary.MovedLater + c.Summary.MovedEarlier).To(BeZero())
		Expect(c.Summary.NotComparable).To(BeNumerically(">", 0))
		// Only the period start changed. Untouched initiatives are not listed as
		// moved: their movement is unknown, and they are not counted unchanged.
		Expect(c.Initiatives).To(BeEmpty())
		// Work unscheduled at both points is known to be unchanged; the rest is unknown.
		Expect(c.Summary.Unchanged + c.Summary.NotComparable).To(Equal(len(before.Initiatives)))
	})

	It("still lists an initiative whose inputs changed when movement is not comparable", func() {
		to := after()
		to.Scheduling.PeriodStart = ""
		initiative(&to, "Telemetry GA").StatedPriority = 9

		c := ComparePlanInputs(before, to)

		Expect(c.Initiatives).To(HaveLen(1))
		Expect(c.Initiatives[0].Name).To(Equal("Telemetry GA"))
		Expect(c.Initiatives[0].Movement).To(Equal(MovementNotComparable))
		Expect(c.Initiatives[0].CommitShiftDays).To(BeNil())
	})

	It("compares relative weeks when neither point has a period start", func() {
		from := after()
		from.Scheduling.PeriodStart = ""
		to := after()
		to.Scheduling.PeriodStart = ""
		it := initiative(&to, "Telemetry GA")
		w := it.Work["Delta"]
		w.Weeks *= 3
		it.Work["Delta"] = w

		c := ComparePlanInputs(from, to)
		got := changeFor(c, "Telemetry GA")

		Expect(c.MovementBasis).To(Equal(BasisWeeks))
		Expect(got.From.CommitDate).To(BeEmpty())
		Expect(*got.CommitShiftDays).To(Equal(7 * (*got.To.CommitWeek - *got.From.CommitWeek)))
	})

	// AC 3.4: every stored field must surface as some change. Walking the struct
	// by reflection means a field added later is covered without editing this test.
	Describe("no difference goes unreported", func() {
		nonZero := func(t reflect.Type) reflect.Value {
			switch t.Kind() {
			case reflect.String:
				return reflect.ValueOf("x").Convert(t)
			case reflect.Bool:
				return reflect.ValueOf(true)
			case reflect.Int, reflect.Int64:
				return reflect.ValueOf(3).Convert(t)
			case reflect.Float64:
				return reflect.ValueOf(0.5)
			case reflect.Pointer:
				p := reflect.New(t.Elem())
				p.Elem().SetFloat(0.5)
				return p
			case reflect.Slice:
				s := reflect.MakeSlice(t, 1, 1)
				if t.Elem().Kind() == reflect.String {
					s.Index(0).SetString("x")
				}
				return s
			case reflect.Map:
				m := reflect.MakeMap(t)
				var v reflect.Value
				switch t.Elem().Kind() {
				case reflect.String:
					v = reflect.ValueOf("v")
				case reflect.Int:
					v = reflect.ValueOf(2)
				default:
					v = reflect.ValueOf(TeamWork{Weeks: 2, Estimated: true, InPath: true})
				}
				m.SetMapIndex(reflect.ValueOf("Atlas"), v)
				return m
			}
			Fail("no test value for " + t.String())
			return reflect.Value{}
		}

		It("reports a change for every initiative field", func() {
			t := reflect.TypeOf(Initiative{})
			for i := 0; i < t.NumField(); i++ {
				if t.Field(i).Name == "Name" {
					continue // identity: a different name is a different initiative
				}
				a := Initiative{Name: "X"}
				b := Initiative{Name: "X"}
				reflect.ValueOf(&b).Elem().Field(i).Set(nonZero(t.Field(i).Type))
				Expect(initiativeChanges(a, b)).NotTo(BeEmpty(), "field %s", t.Field(i).Name)
			}
		})

		It("reports a change for every team-work field", func() {
			t := reflect.TypeOf(TeamWork{})
			for i := 0; i < t.NumField(); i++ {
				base := TeamWork{InPath: true, Estimated: true, Weeks: 1}
				changed := base
				f := reflect.ValueOf(&changed).Elem().Field(i)
				switch f.Kind() {
				case reflect.Bool:
					f.SetBool(!f.Bool())
				case reflect.Float64:
					f.SetFloat(f.Float() + 1)
				default:
					f.Set(nonZero(f.Type()))
				}
				a := Initiative{Name: "X", Work: map[string]TeamWork{"Atlas": base}}
				b := Initiative{Name: "X", Work: map[string]TeamWork{"Atlas": changed}}
				Expect(initiativeChanges(a, b)).NotTo(BeEmpty(), "field %s", t.Field(i).Name)
			}
		})

		It("reports a change for every team field", func() {
			t := reflect.TypeOf(Team{})
			for i := 0; i < t.NumField(); i++ {
				if t.Field(i).Name == "Name" {
					continue
				}
				a := Team{Name: "Atlas"}
				b := Team{Name: "Atlas"}
				reflect.ValueOf(&b).Elem().Field(i).Set(nonZero(t.Field(i).Type))
				Expect(teamChanges([]Team{a}, []Team{b})).To(HaveLen(1), "field %s", t.Field(i).Name)
			}
		})

		It("reports a change for every scheduling setting that is an input", func() {
			t := reflect.TypeOf(SchedulingParams{})
			presentation := []string{"AcceptedOrderingAt", "SetupAcknowledged", "EstimateAck"}
			for i := 0; i < t.NumField(); i++ {
				var from, to BaselineInputs
				reflect.ValueOf(&to.Scheduling).Elem().Field(i).Set(nonZero(t.Field(i).Type))
				got := settingChanges(from, to)
				isPresentation := false
				for _, p := range presentation {
					isPresentation = isPresentation || p == t.Field(i).Name
				}
				if isPresentation {
					Expect(got).To(BeEmpty(), "field %s records what was seen, not an input", t.Field(i).Name)
				} else {
					Expect(got).To(HaveLen(1), "field %s", t.Field(i).Name)
				}
			}
		})

		It("reports a change for every period setting", func() {
			t := reflect.TypeOf(Params{})
			for i := 0; i < t.NumField(); i++ {
				var from, to BaselineInputs
				reflect.ValueOf(&to.Params).Elem().Field(i).Set(nonZero(t.Field(i).Type))
				Expect(settingChanges(from, to)).To(HaveLen(1), "field %s", t.Field(i).Name)
			}
		})

		It("names an initiative field it has no wording for", func() {
			type future struct {
				Name      string `json:"name"`
				RiskClass string `json:"riskClass,omitempty"`
			}
			got := unnamedChanges(future{Name: "X"}, future{Name: "X", RiskClass: "high"}, namedInitiativeFields)

			Expect(got).To(Equal([]FieldChange{{Kind: ChangeOther, From: "riskClass: not set", To: "riskClass: high"}}))
		})
	})
})
