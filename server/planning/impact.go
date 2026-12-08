package planning

import (
	"fmt"
	"sort"
	"strings"
)

// MovedSlice is one slice of other work whose weeks changed because of an edit.
type MovedSlice struct {
	Initiative string `json:"initiative"`
	Pod        string `json:"pod"`
	FromStart  int    `json:"fromStart"`
	FromFinish int    `json:"fromFinish"`
	ToStart    int    `json:"toStart"`
	ToFinish   int    `json:"toFinish"`
}

// CommitChange is one initiative whose commit week changed because of an edit.
type CommitChange struct {
	Initiative string `json:"initiative"`
	FromWeek   int    `json:"fromWeek"`
	ToWeek     int    `json:"toWeek"`
	// MissesTarget is true when the initiative met its target before the edit
	// and does not after it; MeetsTarget is the reverse.
	MissesTarget bool `json:"missesTarget,omitempty"`
	MeetsTarget  bool `json:"meetsTarget,omitempty"`
}

// EditImpact says what one timeline edit does to the rest of the plan
// (specs/036-direct-plan-editing.md:210). It is derived from the schedule
// before the edit and the schedule after it, so it reports what the engine
// decided, never what the gesture hoped for.
type EditImpact struct {
	Initiative string `json:"initiative"`
	Pod        string `json:"pod,omitempty"`
	// RequestedStart is the week the planner asked for; LandedStart is where
	// the slice starts. They differ when a constraint held the slice.
	RequestedStart *int   `json:"requestedStart,omitempty"`
	LandedStart    *int   `json:"landedStart,omitempty"`
	HeldBy         string `json:"heldBy,omitempty"`
	// Moved lists the other work that changed weeks; MovedTeams counts the
	// teams it sits on.
	Moved      []MovedSlice   `json:"moved,omitempty"`
	MovedTeams int            `json:"movedTeams,omitempty"`
	Commits    []CommitChange `json:"commits,omitempty"`
	Summary    string         `json:"summary"`
}

// CompareEdit reports the impact of an edit to one initiative. pod and
// requestedStart describe a move; both are empty for an edit that asked for
// no particular week (a resize alone).
func CompareEdit(before, after *Schedule, initiative, pod string, requestedStart *int) EditImpact {
	impact := EditImpact{Initiative: initiative, Pod: pod, RequestedStart: requestedStart}
	if before == nil || after == nil {
		impact.Summary = "The effect on the rest of the plan could not be worked out."
		return impact
	}
	was := map[string]ScheduledInitiative{}
	for _, si := range before.Initiatives {
		was[si.Name] = si
	}
	teams := map[string]bool{}
	for _, si := range after.Initiatives {
		prior, known := was[si.Name]
		if !known {
			continue
		}
		priorSlices := map[string]WorkSlice{}
		for _, sl := range prior.Slices {
			priorSlices[sl.Pod] = sl
		}
		for _, sl := range si.Slices {
			if si.Name == initiative && sl.Pod == pod && pod != "" {
				start := sl.StartWeek
				impact.LandedStart = &start
				if requestedStart != nil && start != *requestedStart {
					// A release gate holds the whole initiative and leaves the
					// slice itself without a reason, so fall back to it.
					impact.HeldBy = sl.BindingConstraint
					if impact.HeldBy == "" || impact.HeldBy == "pinned" {
						impact.HeldBy = si.BindingConstraint
					}
				}
			}
			old, had := priorSlices[sl.Pod]
			if !had || (old.StartWeek == sl.StartWeek && old.FinishWeek == sl.FinishWeek) {
				continue
			}
			if si.Name == initiative {
				continue // the edited initiative's own slices are the edit, not its effect
			}
			impact.Moved = append(impact.Moved, MovedSlice{Initiative: si.Name, Pod: sl.Pod,
				FromStart: old.StartWeek, FromFinish: old.FinishWeek, ToStart: sl.StartWeek, ToFinish: sl.FinishWeek})
			teams[sl.Pod] = true
		}
		if prior.CommitWeek != si.CommitWeek {
			change := CommitChange{Initiative: si.Name, FromWeek: prior.CommitWeek, ToWeek: si.CommitWeek}
			wasOnTime, isOnTime := prior.Verdict == verdictOnTime, si.Verdict == verdictOnTime
			change.MissesTarget = wasOnTime && !isOnTime && si.TargetWeek != nil
			change.MeetsTarget = !wasOnTime && isOnTime && prior.TargetWeek != nil
			impact.Commits = append(impact.Commits, change)
		}
	}
	impact.MovedTeams = len(teams)
	sort.SliceStable(impact.Moved, func(a, b int) bool {
		if impact.Moved[a].Initiative != impact.Moved[b].Initiative {
			return impact.Moved[a].Initiative < impact.Moved[b].Initiative
		}
		return impact.Moved[a].Pod < impact.Moved[b].Pod
	})
	// The largest slips first: they are what the planner must see.
	sort.SliceStable(impact.Commits, func(a, b int) bool {
		da, db := impact.Commits[a].ToWeek-impact.Commits[a].FromWeek, impact.Commits[b].ToWeek-impact.Commits[b].FromWeek
		if impact.Commits[a].MissesTarget != impact.Commits[b].MissesTarget {
			return impact.Commits[a].MissesTarget
		}
		if da != db {
			return da > db
		}
		return impact.Commits[a].Initiative < impact.Commits[b].Initiative
	})
	impact.Summary = impact.summarise()
	return impact
}

// heldByText puts a binding constraint in the planner's words.
func heldByText(constraint string) string {
	switch constraint {
	case bindDependency, bindPredecessor:
		return "work it depends on is not finished"
	case bindPodCapacity:
		return "the team has no free track"
	case bindFreeze:
		return "a calendar window blocks that week"
	case bindEarliestStart:
		return "its earliest start is later"
	case bindWipLimit, bindPodWipLimit, bindStartsCap:
		return "a work-in-progress limit is full"
	case bindKitGate:
		return "its preparation is not complete"
	case bindLead:
		return "its lead is busy"
	case bindStagger:
		return "the constraint team is held under its load target"
	case "", "pinned":
		return "the schedule could not place it there"
	}
	return constraint
}

const impactNamesShown = 3

func impactWeeks(n int) string {
	if n == 1 || n == -1 {
		return "1 week"
	}
	if n < 0 {
		n = -n
	}
	return fmt.Sprintf("%d weeks", n)
}

func (impact EditImpact) summarise() string {
	var parts []string
	if impact.RequestedStart != nil && impact.LandedStart != nil && *impact.LandedStart != *impact.RequestedStart {
		parts = append(parts, fmt.Sprintf("Starts in week %d, not week %d: %s.",
			*impact.LandedStart, *impact.RequestedStart, heldByText(impact.HeldBy)))
	}
	if n := len(impact.Moved); n > 0 {
		slices, teams := "slices", "teams"
		if n == 1 {
			slices = "slice"
		}
		if impact.MovedTeams == 1 {
			teams = "team"
		}
		parts = append(parts, fmt.Sprintf("Moves %d other %s on %d %s.", n, slices, impact.MovedTeams, teams))
	}
	for i, change := range impact.Commits {
		if i == impactNamesShown {
			parts = append(parts, fmt.Sprintf("%d more commit dates change.", len(impact.Commits)-impactNamesShown))
			break
		}
		delta := change.ToWeek - change.FromWeek
		direction := "later"
		if delta < 0 {
			direction = "earlier"
		}
		text := fmt.Sprintf("%s commits %s %s", change.Initiative, impactWeeks(delta), direction)
		switch {
		case change.MissesTarget:
			text += " and misses its target"
		case change.MeetsTarget:
			text += " and now meets its target"
		}
		parts = append(parts, text+".")
	}
	if len(parts) == 0 {
		return "No other work moves and no commit date changes."
	}
	return strings.Join(parts, " ")
}
