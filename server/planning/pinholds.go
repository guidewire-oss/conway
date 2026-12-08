package planning

import "sort"

// weekLanes is one week of a slice's occupancy: the tracks it holds that week.
type weekLanes struct {
	week  int
	lanes int
}

// sliceOccupancy lists the weeks a placed slice occupies on its pod and how
// many tracks it holds in each. Waiting is not occupancy: weeks past the
// estimated work (a block-finish or reduce-capacity window stretches the span
// without adding work) and weeks a calendar window leaves with no capacity
// are left out, so a holiday never reads as work.
func sliceOccupancy(s WorkSlice, tracks int, rules *calendarRules, teams map[string]Team) []weekLanes {
	if tracks <= 0 || s.FinishWeek <= s.StartWeek {
		return nil // unknown pods consume nothing; zero-length slices occupy nothing
	}
	site := siteOf(teams, s.Pod)
	working := func(w int) bool {
		return rules == nil || rules.reducedTracks(s.Pod, site, tracks, w) > 0
	}
	// Count working weeks to find where the estimated work actually ends.
	workEnd, worked := s.StartWeek, 0
	for workEnd < s.FinishWeek && worked < int(s.RemainingWeeks) {
		if working(workEnd) {
			worked++
		}
		workEnd++
	}
	// Split slices (spec 007) occupy their phase lanes each week, and the
	// phases already encode exactly the consuming weeks; flat slices keep
	// LanesUsed up to the end of the estimated work.
	if len(s.Phases) > 0 {
		workEnd = s.FinishWeek
	}
	lanesAt := func(w int) int {
		if len(s.Phases) == 0 {
			return s.LanesUsed
		}
		for _, ph := range s.Phases {
			if w >= ph.FromWeek && w < ph.ToWeek {
				return ph.Lanes
			}
		}
		return 0
	}
	var out []weekLanes
	for w := s.StartWeek; w < workEnd; w++ {
		if !working(w) {
			continue
		}
		if lanes := lanesAt(w); lanes > 0 {
			out = append(out, weekLanes{week: w, lanes: lanes})
		}
	}
	return out
}

// pinHold is the capacity reserved on one pod for a hand-placed slice until
// that slice is placed for real.
type pinHold struct {
	pod   string
	weeks []weekLanes
}

// reservePins holds each hand-placed slice's weeks on its pod before any work
// is placed, so a pin keeps its place against work of any rank and the rest
// of the pod flows around it (specs/036-direct-plan-editing.md:207). Holds
// are taken in rank order, so where two pins want the same tracks the
// higher-ranked one keeps its week and the other is held after it.
//
// A hold starts at the pinned week, or at the week the slice's dependencies
// free it when that is later (ready, from a run without holds), so a pin
// never reserves weeks its own predecessors still need. The slice itself is
// placed by the ordinary walk once its hold is released.
func reservePins(seq []*schedInput, ready map[string]map[string]int, calendarFor func(string) *podCalendar,
	teams map[string]Team, tracks map[string]int, perPodCap int, rules *calendarRules) map[string][]pinHold {

	holds := map[string][]pinHold{}
	for _, in := range seq {
		if in == nil || in.init.InFlight || len(in.init.PinnedStarts) == 0 {
			continue // carryover already runs; it has no start left to hold
		}
		pods := make([]string, 0, len(in.init.PinnedStarts))
		for pod := range in.init.PinnedStarts {
			pods = append(pods, pod)
		}
		sort.Strings(pods)
		for _, pod := range pods {
			pin, d := in.init.PinnedStarts[pod], in.durations[pod]
			if !holdsPin(in, pod, tracks) {
				continue
			}
			at, known := ready[in.init.Name][pod]
			if !known {
				continue // the slice was never placed, so there is nothing to hold
			}
			if at > pin {
				pin = at // its dependencies free it later than the pin asks
			}
			c := calendarFor(pod)
			lanes := in.lanes[pod]
			begin, finish, _ := contiguousPlacement(c, tracks[pod], pin, d, lanes, in.init.Name, perPodCap,
				rules, pod, siteOf(teams, pod), false, in.laneBudgets[pod], "")
			held := sliceOccupancy(WorkSlice{Pod: pod, StartWeek: begin, FinishWeek: finish,
				RemainingWeeks: float64(d), LanesUsed: lanes}, tracks[pod], rules, teams)
			if len(held) == 0 {
				continue
			}
			for _, wl := range held {
				bumpInt(&c.busy, wl.week, wl.lanes)
				markWeek(&c.byWeek, wl.week, in.init.Name)
			}
			holds[in.init.Name] = append(holds[in.init.Name], pinHold{pod: pod, weeks: held})
		}
	}
	return holds
}

// releaseHolds gives an initiative's reserved weeks back just before it is
// placed, so its own slices can take them.
func releaseHolds(holds map[string][]pinHold, name string, calendarFor func(string) *podCalendar) {
	for _, hold := range holds[name] {
		c := calendarFor(hold.pod)
		for _, wl := range hold.weeks {
			bumpInt(&c.busy, wl.week, -wl.lanes)
			if wl.week < len(c.byWeek) {
				delete(c.byWeek[wl.week], name)
			}
		}
	}
	delete(holds, name)
}

// maxPinPasses bounds the runs that settle where holds start. Readiness
// usually settles on the first; the bound keeps a plan whose holds chase each
// other from scheduling without end.
const maxPinPasses = 6

// holdsPin reports whether the initiative's pin on a pod reserves weeks: the
// pin is a real week, the slice has work, and the pod has tracks.
func holdsPin(in *schedInput, pod string, tracks map[string]int) bool {
	return in.init.PinnedStarts[pod] >= 0 && in.durations[pod] > 0 && tracks[pod] > 0
}

// samePinReadiness reports whether every slice that takes a hold is ready in
// the same week in both readings, so holds taken from either are the same.
func samePinReadiness(all []*schedInput, tracks map[string]int, a, b map[string]map[string]int) bool {
	for _, in := range all {
		if in == nil || in.init.InFlight {
			continue
		}
		for pod := range in.init.PinnedStarts {
			if !holdsPin(in, pod, tracks) {
				continue
			}
			wa, oka := a[in.init.Name][pod]
			wb, okb := b[in.init.Name][pod]
			if oka != okb || wa != wb {
				return false
			}
		}
	}
	return true
}

// anyPinned reports whether any new work carries a hand-placed start.
func anyPinned(all []*schedInput) bool {
	for _, in := range all {
		if in != nil && !in.init.InFlight && len(in.init.PinnedStarts) > 0 {
			return true
		}
	}
	return false
}

// pinReadiness reads, from a finished run, the week each pinned slice was
// ready to start: its start less the weeks it waited for capacity.
func pinReadiness(run *runResult) map[string]map[string]int {
	ready := map[string]map[string]int{}
	for _, si := range run.initiatives {
		for _, sl := range si.Slices {
			if ready[si.Name] == nil {
				ready[si.Name] = map[string]int{}
			}
			ready[si.Name][sl.Pod] = sl.StartWeek - int(sl.WaitWeeks)
		}
	}
	return ready
}
