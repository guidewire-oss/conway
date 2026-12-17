package planning

// Plan history: what changed between two frozen sets of inputs
// (specs/035-living-plan-history.md:133).
//
// Both points are recomputed by the current scheduler rather than read from a
// stored schedule, so one comparison never mixes two scheduler versions
// (Decision 4). Named changes cover what a manager asks about; anything else
// that differs is reported as "other" so a new input field cannot change dates
// while the history says nothing moved (Decision 5).

import (
	"bytes"
	"encoding/json"
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"
	"time"
)

// Change kinds. The UI maps these to labels; "other" is the catch-all.
const (
	ChangePriority      = "priority"
	ChangePriorityLock  = "priority-lock"
	ChangeTargetDate    = "target-date"
	ChangeDateLock      = "date-lock"
	ChangeTier          = "tier"
	ChangeCostOfDelay   = "cost-of-delay"
	ChangeEarliestStart = "earliest-start"
	ChangeAfter         = "after-initiatives"
	ChangeReadiness     = "readiness"
	ChangeInFlight      = "in-flight"
	ChangeProgress      = "progress"
	ChangeTeamAdded     = "team-added"
	ChangeTeamRemoved   = "team-removed"
	ChangeEstimate      = "estimate"
	ChangeTeamProgress  = "team-progress"
	ChangeDependency    = "dependency"
	ChangePlacement     = "placement"
	ChangeOwnership     = "ownership"
	ChangeEpicBindings  = "epic-bindings"
	ChangeDescription   = "description"
	ChangeDevelopers    = "developers"
	ChangePairing       = "pairing"
	ChangeTracks        = "track-override"
	ChangeCapacityLoss  = "capacity-loss"
	ChangeSite          = "site"
	ChangeTimezone      = "timezone"
	ChangePeriodLength  = "period-length"
	ChangeOther         = "other"
)

// Movement values for one initiative's commitment between two points.
const (
	MovementLater         = "later"
	MovementEarlier       = "earlier"
	MovementUnchanged     = "unchanged"
	MovementNewlyUnplaced = "newly-unscheduled"
	MovementNewlyPlaced   = "newly-scheduled"
	MovementUnplaced      = "unscheduled"
	MovementNotComparable = "not-comparable"
)

// Movement bases (FR-011).
const (
	BasisDates = "dates"
	BasisWeeks = "weeks"
	BasisNone  = "none"
)

// FieldChange is one named difference, with both values already worded.
type FieldChange struct {
	Kind string `json:"kind"`
	Team string `json:"team,omitempty"`
	From string `json:"from"`
	To   string `json:"to"`
}

// SchedulePosition is where an initiative sat at one point. Weeks and dates are
// absent for unscheduled work: there is no week 0 to mistake for a start (AC 3.1).
type SchedulePosition struct {
	Scheduled   bool   `json:"scheduled"`
	Rank        int    `json:"rank,omitempty"`
	Verdict     string `json:"verdict,omitempty"`
	Provisional bool   `json:"provisional,omitempty"`
	StartWeek   *int   `json:"startWeek,omitempty"`
	CommitWeek  *int   `json:"commitWeek,omitempty"`
	StartDate   string `json:"startDate,omitempty"`
	CommitDate  string `json:"commitDate,omitempty"`
}

// InitiativeChange is one initiative present at both points.
type InitiativeChange struct {
	Name            string           `json:"name"`
	Changes         []FieldChange    `json:"changes"`
	From            SchedulePosition `json:"from"`
	To              SchedulePosition `json:"to"`
	Movement        string           `json:"movement"`
	CommitShiftDays *int             `json:"commitShiftDays,omitempty"`
}

// InitiativeEdge is an initiative present at only one point (AC 2.3).
type InitiativeEdge struct {
	Name          string           `json:"name"`
	EstimateWeeks float64          `json:"estimateWeeks"`
	Position      SchedulePosition `json:"position"`
}

// TeamChange is one team that was added, removed or changed.
type TeamChange struct {
	Name       string        `json:"name"`
	Status     string        `json:"status"` // added | removed | changed
	TracksFrom int           `json:"tracksFrom"`
	TracksTo   int           `json:"tracksTo"`
	Changes    []FieldChange `json:"changes,omitempty"`
}

// ChangeSummary counts what a period review asks first (FR-012).
type ChangeSummary struct {
	InitiativesFrom   int     `json:"initiativesFrom"`
	InitiativesTo     int     `json:"initiativesTo"`
	Added             int     `json:"added"`
	Removed           int     `json:"removed"`
	Reprioritised     int     `json:"reprioritised"`
	Retargeted        int     `json:"retargeted"`
	Rescoped          int     `json:"rescoped"`
	MovedLater        int     `json:"movedLater"`
	MovedEarlier      int     `json:"movedEarlier"`
	NewlyUnscheduled  int     `json:"newlyUnscheduled"`
	NewlyScheduled    int     `json:"newlyScheduled"`
	NotComparable     int     `json:"notComparable"`
	Unchanged         int     `json:"unchanged"`
	TeamsChanged      int     `json:"teamsChanged"`
	SettingsChanged   int     `json:"settingsChanged"`
	EstimateWeeksFrom float64 `json:"estimateWeeksFrom"`
	EstimateWeeksTo   float64 `json:"estimateWeeksTo"`
}

// PlanChanges is the whole comparison between two points.
type PlanChanges struct {
	Summary       ChangeSummary      `json:"summary"`
	MovementBasis string             `json:"movementBasis"`
	MovementNote  string             `json:"movementNote,omitempty"`
	Added         []InitiativeEdge   `json:"added"`
	Removed       []InitiativeEdge   `json:"removed"`
	Initiatives   []InitiativeChange `json:"initiatives"`
	Teams         []TeamChange       `json:"teams"`
	Settings      []FieldChange      `json:"settings"`
	// ScoreMovement is how the plan score moved between the two points, both
	// scored by the current rule (spec 039 Decision 4).
	ScoreMovement *ScoreMovement `json:"scoreMovement,omitempty"`
}

// ComparePlanInputs reports what changed from one set of inputs to another.
// Initiatives and teams are matched by name; a rename reads as removed and
// added (spec 035 §9).
func ComparePlanInputs(from, to BaselineInputs) PlanChanges {
	fromSched := from.RecomputeWith(ScheduleOptions{})
	toSched := to.RecomputeWith(ScheduleOptions{})
	fromOrigin, fromDated := parseDay(from.Scheduling.PeriodStart)
	toOrigin, toDated := parseDay(to.Scheduling.PeriodStart)

	out := PlanChanges{
		Added: []InitiativeEdge{}, Removed: []InitiativeEdge{},
		Initiatives: []InitiativeChange{}, Teams: []TeamChange{}, Settings: []FieldChange{},
	}
	out.ScoreMovement = CompareScores(fromSched.Score, toSched.Score)
	switch {
	case fromDated && toDated:
		out.MovementBasis = BasisDates
	case !fromDated && !toDated:
		out.MovementBasis = BasisWeeks
		out.MovementNote = "Neither point has a period start, so movement compares relative weeks."
	default:
		out.MovementBasis = BasisNone
		out.MovementNote = "Only one point has a period start, so commitment movement is not comparable."
	}

	fromPos := positions(fromSched, fromOrigin, fromDated)
	toPos := positions(toSched, toOrigin, toDated)
	fromInits := initiativesByName(from.Initiatives)
	toInits := initiativesByName(to.Initiatives)
	out.Summary.InitiativesFrom = len(fromInits)
	out.Summary.InitiativesTo = len(toInits)
	out.Summary.EstimateWeeksFrom = totalEstimate(from.Initiatives)
	out.Summary.EstimateWeeksTo = totalEstimate(to.Initiatives)

	for _, it := range to.Initiatives {
		old, existed := fromInits[it.Name]
		if !existed {
			out.Added = append(out.Added, InitiativeEdge{Name: it.Name, EstimateWeeks: estimateWeeks(it), Position: toPos[it.Name]})
			continue
		}
		ic := InitiativeChange{
			Name: it.Name, Changes: initiativeChanges(old, it),
			From: fromPos[it.Name], To: toPos[it.Name],
		}
		ic.Movement, ic.CommitShiftDays = movement(ic.From, ic.To, out.MovementBasis, fromOrigin, toOrigin)
		countInitiative(&out.Summary, ic)
		if len(ic.Changes) == 0 {
			switch ic.Movement {
			case MovementUnchanged, MovementUnplaced:
				out.Summary.Unchanged++
				continue
			case MovementNotComparable:
				// Nothing is known to have changed or moved. Listing the row would
				// assert movement the comparison cannot establish (AC 3.3); the
				// summary's not-comparable count still includes it.
				continue
			}
		}
		out.Initiatives = append(out.Initiatives, ic)
	}
	for _, it := range from.Initiatives {
		if _, still := toInits[it.Name]; !still {
			out.Removed = append(out.Removed, InitiativeEdge{Name: it.Name, EstimateWeeks: estimateWeeks(it), Position: fromPos[it.Name]})
		}
	}
	out.Summary.Added = len(out.Added)
	out.Summary.Removed = len(out.Removed)
	// Later order first, then name: the list reads like the commitments table.
	sort.SliceStable(out.Initiatives, func(i, j int) bool {
		a, b := out.Initiatives[i], out.Initiatives[j]
		if a.To.Rank != b.To.Rank {
			return rankLess(a.To.Rank, b.To.Rank)
		}
		return a.Name < b.Name
	})

	out.Teams = teamChanges(from.Teams, to.Teams)
	out.Summary.TeamsChanged = len(out.Teams)
	out.Settings = settingChanges(from, to)
	out.Summary.SettingsChanged = len(out.Settings)
	return out
}

func rankLess(a, b int) bool {
	if a == 0 {
		return false // unranked rows sort last
	}
	return b == 0 || a < b
}

func parseDay(s string) (time.Time, bool) {
	t, err := time.Parse("2006-01-02", s)
	return t, err == nil
}

func initiativesByName(inits []Initiative) map[string]Initiative {
	m := make(map[string]Initiative, len(inits))
	for _, it := range inits {
		m[it.Name] = it
	}
	return m
}

func participates(w TeamWork) bool { return w.InPath || w.Estimated || w.Weeks > 0 }

func estimateWeeks(it Initiative) float64 {
	sum := 0.0
	for _, w := range it.Work {
		if participates(w) && w.Estimated && w.Weeks > 0 {
			sum += w.Weeks
		}
	}
	return sum
}

func totalEstimate(inits []Initiative) float64 {
	sum := 0.0
	for _, it := range inits {
		sum += estimateWeeks(it)
	}
	return sum
}

// placed mirrors the rule the timeline and assistant use: a verdict of
// unschedulable or beyond-horizon, or no slices, means there are no dates.
func placed(si ScheduledInitiative) bool {
	return len(si.Slices) > 0 && si.Verdict != verdictBeyondHorizon && si.Verdict != verdictUnschedulable
}

func positions(s *Schedule, origin time.Time, dated bool) map[string]SchedulePosition {
	out := map[string]SchedulePosition{}
	if s == nil {
		return out
	}
	for _, si := range s.Initiatives {
		p := SchedulePosition{Scheduled: placed(si), Rank: si.ProposedRank, Verdict: si.Verdict, Provisional: si.Provisional}
		if p.Scheduled {
			start, commit := si.StartWeek, si.CommitWeek
			p.StartWeek, p.CommitWeek = &start, &commit
			if dated {
				p.StartDate = origin.AddDate(0, 0, 7*start).Format("2006-01-02")
				p.CommitDate = origin.AddDate(0, 0, 7*commit).Format("2006-01-02")
			}
		}
		out[si.Name] = p
	}
	return out
}

// movement applies Decision 6: a figure exists only for work scheduled at both
// points and only on a basis both points share.
func movement(from, to SchedulePosition, basis string, fromOrigin, toOrigin time.Time) (string, *int) {
	switch {
	case !from.Scheduled && !to.Scheduled:
		return MovementUnplaced, nil
	case from.Scheduled && !to.Scheduled:
		return MovementNewlyUnplaced, nil
	case !from.Scheduled && to.Scheduled:
		return MovementNewlyPlaced, nil
	}
	var days int
	switch basis {
	case BasisDates:
		a := fromOrigin.AddDate(0, 0, 7**from.CommitWeek)
		b := toOrigin.AddDate(0, 0, 7**to.CommitWeek)
		days = int(b.Sub(a).Hours() / 24)
	case BasisWeeks:
		days = 7 * (*to.CommitWeek - *from.CommitWeek)
	default:
		return MovementNotComparable, nil
	}
	switch {
	case days > 0:
		return MovementLater, &days
	case days < 0:
		return MovementEarlier, &days
	}
	return MovementUnchanged, &days
}

func countInitiative(s *ChangeSummary, ic InitiativeChange) {
	var prio, target, scope bool
	for _, c := range ic.Changes {
		switch c.Kind {
		case ChangePriority:
			prio = true
		case ChangeTargetDate:
			target = true
		case ChangeEstimate, ChangeTeamAdded, ChangeTeamRemoved:
			scope = true
		}
	}
	if prio {
		s.Reprioritised++
	}
	if target {
		s.Retargeted++
	}
	if scope {
		s.Rescoped++
	}
	switch ic.Movement {
	case MovementLater:
		s.MovedLater++
	case MovementEarlier:
		s.MovedEarlier++
	case MovementNewlyUnplaced:
		s.NewlyUnscheduled++
	case MovementNewlyPlaced:
		s.NewlyScheduled++
	case MovementNotComparable:
		s.NotComparable++
	}
}

// ---- wording helpers -------------------------------------------------------

func weeksText(w TeamWork) string {
	if !w.Estimated || w.Weeks <= 0 {
		return "no estimate"
	}
	return trimFloat(w.Weeks) + " weeks"
}

func trimFloat(f float64) string { return strconv.FormatFloat(f, 'f', -1, 64) }

func orNone(s string) string {
	if strings.TrimSpace(s) == "" {
		return "none"
	}
	return s
}

func yesNo(b bool) string {
	if b {
		return "yes"
	}
	return "no"
}

// pctText words a fraction as a percentage to one decimal place.
func pctText(f float64) string { return trimFloat(math.Round(f*1000)/10) + "%" }

// ownProgressText words a team's own progress figure for a comparison.
func ownProgressText(w TeamWork) string {
	if w.ProgressPct == nil {
		return "none of its own"
	}
	return pctText(*w.ProgressPct)
}

func listText(items []string) string {
	if len(items) == 0 {
		return "none"
	}
	c := append([]string(nil), items...)
	sort.Strings(c)
	return strings.Join(c, ", ")
}

func stringMapText(m map[string]string) string {
	parts := make([]string, 0, len(m))
	for k, v := range m {
		if strings.TrimSpace(v) != "" {
			parts = append(parts, k+": "+v)
		}
	}
	return listText(parts)
}

func pinsText(starts, lanes map[string]int) string {
	parts := []string{}
	for pod, wk := range starts {
		parts = append(parts, fmt.Sprintf("%s starts week %d", pod, wk))
	}
	for pod, lane := range lanes {
		parts = append(parts, fmt.Sprintf("%s lane %d", pod, lane+1))
	}
	return listText(parts)
}

// addFraction is add for values worded with rounding. Two different stored
// values that read the same are still reported, as an unclassified change
// naming the field, so a small edit cannot pass as no change (AC 3.4).
func addFraction(cs *[]FieldChange, kind, team string, from, to float64, word func(float64) string) {
	if from == to {
		return
	}
	if a, b := word(from), word(to); a != b {
		*cs = append(*cs, FieldChange{Kind: kind, Team: team, From: a, To: b})
		return
	}
	*cs = append(*cs, FieldChange{Kind: ChangeOther, Team: team,
		From: kind + ": " + trimFloat(from), To: kind + ": " + trimFloat(to)})
}

func add(cs *[]FieldChange, kind, team, from, to string) {
	if from != to {
		*cs = append(*cs, FieldChange{Kind: kind, Team: team, From: from, To: to})
	}
}

// ---- initiatives -----------------------------------------------------------

func initiativeChanges(a, b Initiative) []FieldChange {
	cs := []FieldChange{}
	prio := func(p int) string {
		if p <= 0 {
			return "unranked"
		}
		return strconv.Itoa(p)
	}
	tier := func(t int) string {
		if t <= 0 {
			return "none"
		}
		return "T" + strconv.Itoa(t)
	}
	add(&cs, ChangePriority, "", prio(a.StatedPriority), prio(b.StatedPriority))
	add(&cs, ChangePriorityLock, "", yesNo(a.PriorityLocked), yesNo(b.PriorityLocked))
	add(&cs, ChangeTargetDate, "", orNone(a.TargetDate), orNone(b.TargetDate))
	add(&cs, ChangeDateLock, "", yesNo(a.DateLocked), yesNo(b.DateLocked))
	add(&cs, ChangeTier, "", tier(a.Tier), tier(b.Tier))
	add(&cs, ChangeCostOfDelay, "", trimFloat(a.CostOfDelayPerWeek), trimFloat(b.CostOfDelayPerWeek))
	add(&cs, ChangeEarliestStart, "", orNone(a.EarliestStart), orNone(b.EarliestStart))
	add(&cs, ChangeAfter, "", listText(a.AfterInitiatives), listText(b.AfterInitiatives))
	addFraction(&cs, ChangeReadiness, "", a.KitPct, b.KitPct, pctText)
	add(&cs, ChangeInFlight, "", yesNo(a.InFlight), yesNo(b.InFlight))
	addFraction(&cs, ChangeProgress, "", a.ProgressPct, b.ProgressPct, pctText)

	teams := map[string]bool{}
	for t := range a.Work {
		teams[t] = true
	}
	for t := range b.Work {
		teams[t] = true
	}
	names := make([]string, 0, len(teams))
	for t := range teams {
		names = append(names, t)
	}
	sort.Strings(names)
	for _, t := range names {
		wa, hadA := a.Work[t]
		wb, hadB := b.Work[t]
		inA, inB := hadA && participates(wa), hadB && participates(wb)
		switch {
		case inA && !inB:
			cs = append(cs, FieldChange{Kind: ChangeTeamRemoved, Team: t, From: weeksText(wa), To: "not involved"})
		case !inA && inB:
			cs = append(cs, FieldChange{Kind: ChangeTeamAdded, Team: t, From: "not involved", To: weeksText(wb)})
		case inA && inB:
			before := len(cs)
			add(&cs, ChangeEstimate, t, weeksText(wa), weeksText(wb))
			add(&cs, ChangeDependency, t, listText(wa.DependsOn), listText(wb.DependsOn))
			// Two figures that read the same in words and differ in value are
			// still reported, with the values, as initiative progress is.
			if wa.ProgressPct != nil && wb.ProgressPct != nil {
				addFraction(&cs, ChangeTeamProgress, t, *wa.ProgressPct, *wb.ProgressPct, pctText)
			} else {
				add(&cs, ChangeTeamProgress, t, ownProgressText(wa), ownProgressText(wb))
			}
			// Fields of a team's work with no wording of their own are reported
			// whether or not a named change sits beside them, so an estimate
			// change cannot hide a participation change (AC 3.4).
			for _, c := range unnamedChanges(wa, wb, namedTeamWorkFields) {
				c.Team = t
				cs = append(cs, c)
			}
			// The estimate reads the same in words but its stored value moved.
			if weeksText(wa) == weeksText(wb) && (wa.Weeks != wb.Weeks || wa.Estimated != wb.Estimated) {
				cs = append(cs, FieldChange{Kind: ChangeOther, Team: t, From: "estimate detail", To: "changed"})
			}
			if len(cs) == before && !sameJSON(wa, wb) {
				cs = append(cs, FieldChange{Kind: ChangeOther, Team: t, From: "earlier value", To: "changed"})
			}
		default:
			// Neither side counts as taking part, but the stored entries differ
			// (a dependency note on a team with no work, for example), or an
			// empty entry exists at only one point: a missing key and an empty
			// entry read the same, so presence is compared as well.
			if hadA != hadB || !sameJSON(wa, wb) {
				cs = append(cs, FieldChange{Kind: ChangeOther, Team: t, From: "earlier value", To: "changed"})
			}
		}
	}
	add(&cs, ChangePlacement, "", pinsText(a.PinnedStarts, a.PinnedLanes), pinsText(b.PinnedStarts, b.PinnedLanes))
	add(&cs, ChangeOwnership, "", stringMapText(a.Leads), stringMapText(b.Leads))
	add(&cs, ChangeEpicBindings, "", listText(a.EpicKeys), listText(b.EpicKeys))
	add(&cs, ChangeDescription, "", orNone(a.Description), orNone(b.Description))

	// Decision 5: whatever the named comparisons above did not explain. A field
	// added to Initiative later appears here by its JSON name until it is named.
	cs = append(cs, unnamedChanges(a, b, namedInitiativeFields)...)
	if len(cs) == 0 && !sameJSON(a, b) {
		cs = append(cs, FieldChange{Kind: ChangeOther, From: "earlier value", To: "changed"})
	}
	return cs
}

// The JSON names the comparisons above account for.
var namedInitiativeFields = map[string]bool{
	"name": true, "statedPriority": true, "priorityLocked": true, "targetDate": true,
	"dateLocked": true, "tier": true, "costOfDelayPerWeek": true, "earliestStart": true,
	"afterInitiatives": true, "kitPct": true, "inFlight": true, "progressPct": true,
	"work": true, "pinnedStarts": true, "pinnedLanes": true, "leads": true,
	"epicKeys": true, "description": true,
}

// The parts of one team's work the comparisons above word: the estimate and
// what the team waits on. Anything else, such as inPath, is reported by name.
var namedTeamWorkFields = map[string]bool{"weeks": true, "estimated": true, "dependsOn": true, "progressPct": true}

var namedTeamFields = map[string]bool{
	"name": true, "devs": true, "pairs": true, "tracks": true, "site": true,
	"timezone": true, "capacityLoss": true,
}

// unnamedChanges reports top-level JSON fields that differ and are not in named.
func unnamedChanges(a, b any, named map[string]bool) []FieldChange {
	x, y := jsonObject(a), jsonObject(b)
	keys := map[string]bool{}
	for k := range x {
		keys[k] = true
	}
	for k := range y {
		keys[k] = true
	}
	names := make([]string, 0, len(keys))
	for k := range keys {
		if !named[k] && !bytes.Equal(x[k], y[k]) {
			names = append(names, k)
		}
	}
	sort.Strings(names)
	out := []FieldChange{}
	for _, k := range names {
		out = append(out, FieldChange{Kind: ChangeOther, From: k + ": " + settingText(x[k]), To: k + ": " + settingText(y[k])})
	}
	return out
}

func jsonObject(v any) map[string]json.RawMessage {
	m := map[string]json.RawMessage{}
	blob, err := json.Marshal(v)
	if err != nil {
		return m
	}
	_ = json.Unmarshal(blob, &m) // a struct marshals to an object; this cannot fail
	return m
}

func sameJSON(a, b any) bool {
	x, errA := json.Marshal(a)
	y, errB := json.Marshal(b)
	return errA == nil && errB == nil && bytes.Equal(x, y)
}

// ---- teams -----------------------------------------------------------------

func teamChanges(from, to []Team) []TeamChange {
	was := map[string]Team{}
	for _, t := range from {
		was[t.Name] = t
	}
	now := map[string]bool{}
	out := []TeamChange{}
	for _, t := range to {
		now[t.Name] = true
		old, existed := was[t.Name]
		if !existed {
			out = append(out, TeamChange{Name: t.Name, Status: "added", TracksTo: t.EffectiveTracks()})
			continue
		}
		cs := []FieldChange{}
		add(&cs, ChangeDevelopers, "", strconv.Itoa(old.Devs), strconv.Itoa(t.Devs))
		add(&cs, ChangePairing, "", yesNo(old.Pairs), yesNo(t.Pairs))
		add(&cs, ChangeTracks, "", trackOverride(old.Tracks), trackOverride(t.Tracks))
		addFraction(&cs, ChangeCapacityLoss, "", old.CapacityLoss, t.CapacityLoss, teamLoss)
		add(&cs, ChangeSite, "", orNone(old.Site), orNone(t.Site))
		add(&cs, ChangeTimezone, "", orNone(old.Timezone), orNone(t.Timezone))
		cs = append(cs, unnamedChanges(old, t, namedTeamFields)...)
		if len(cs) == 0 && !sameJSON(old, t) {
			cs = append(cs, FieldChange{Kind: ChangeOther, From: "earlier value", To: "changed"})
		}
		if len(cs) > 0 {
			out = append(out, TeamChange{Name: t.Name, Status: "changed",
				TracksFrom: old.EffectiveTracks(), TracksTo: t.EffectiveTracks(), Changes: cs})
		}
	}
	for _, t := range from {
		if !now[t.Name] {
			out = append(out, TeamChange{Name: t.Name, Status: "removed", TracksFrom: t.EffectiveTracks()})
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

func trackOverride(n int) string {
	if n <= 0 {
		return "derived"
	}
	return strconv.Itoa(n)
}

func teamLoss(f float64) string {
	if f <= 0 {
		return "plan default"
	}
	return pctText(f)
}

// ---- settings --------------------------------------------------------------

// Fields that record what the planner has seen, not what the schedule is given.
var presentationSettings = map[string]bool{
	"acceptedOrderingAt": true, "setupAcknowledged": true, "estimateAck": true,
}

// settingChanges compares the period settings by name and the scheduling policy
// key by key, so a policy field added later is reported without a code change.
func settingChanges(from, to BaselineInputs) []FieldChange {
	cs := []FieldChange{}
	add(&cs, ChangePeriodLength, "", trimFloat(from.Params.HorizonWeeks)+" weeks", trimFloat(to.Params.HorizonWeeks)+" weeks")
	addFraction(&cs, ChangeCapacityLoss, "", from.Params.CapacityLoss, to.Params.CapacityLoss, pctText)

	a, b := jsonObject(from.Scheduling), jsonObject(to.Scheduling)
	keys := map[string]bool{}
	for k := range a {
		keys[k] = true
	}
	for k := range b {
		keys[k] = true
	}
	names := make([]string, 0, len(keys))
	for k := range keys {
		if !presentationSettings[k] {
			names = append(names, k)
		}
	}
	sort.Strings(names)
	for _, k := range names {
		add(&cs, k, "", settingText(a[k]), settingText(b[k]))
	}
	return cs
}

func settingText(raw json.RawMessage) string {
	if len(raw) == 0 {
		return "not set"
	}
	var s string
	if json.Unmarshal(raw, &s) == nil {
		return s
	}
	return string(raw)
}
