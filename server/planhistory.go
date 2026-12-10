package main

// Plan history (specs/035-living-plan-history.md:285): one ordered list of the
// working plan, automatic checkpoints, saved agreements and named versions
// (specs/041-named-plan-versions.md:250), and a comparison between any two of
// them. Read-only: nothing here writes (FR-014).

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"sort"
	"strconv"
	"strings"

	"conway/server/db"
	"conway/server/planning"
)

const (
	historyWorking    = "working"
	historyCheckpoint = "checkpoint"
	historyAgreement  = "agreement"
	historyVersion    = "version"
)

// historyPoint is one entry in a plan's history.
type historyPoint struct {
	Ref    string `json:"ref"`
	Kind   string `json:"kind"`
	At     int64  `json:"at"`
	Name   string `json:"name,omitempty"`
	Active bool   `json:"active,omitempty"`
	// SavedBy is set on a version only: who chose to keep it.
	SavedBy string `json:"savedBy,omitempty"`
	// ChangedBy is set on the working plan only: who last changed it
	// (specs/042-plan-sharing.md:303). It is empty when no person did.
	ChangedBy string `json:"changedBy,omitempty"`
}

var errHistoryRef = errors.New("unknown history point")

func (s *server) handlePlanHistory(w http.ResponseWriter, r *http.Request, p *db.PlanRow, sub string) {
	if r.Method != http.MethodGet {
		methodNotAllowed(w, r)
		return
	}
	switch sub {
	case "history":
		points, err := s.planHistoryPoints(p)
		if err != nil {
			s.logger().Error().Str("path", r.URL.Path).Err(err).Msg("request failed")
			http.Error(w, "The plan history could not be read.", http.StatusInternalServerError)
			return
		}
		writeJSON(w, map[string]any{"points": points})
	case "history/compare":
		s.comparePlanHistory(w, r, p)
	case "history/scores":
		s.planHistoryScores(w, r, p)
	default:
		http.NotFound(w, r)
	}
}

// planHistoryPoints lists metadata only; no stored inputs are read (NFR-002).
func (s *server) planHistoryPoints(p *db.PlanRow) ([]historyPoint, error) {
	points := []historyPoint{{Ref: historyWorking, Kind: historyWorking, At: p.UpdatedAt, ChangedBy: p.UpdatedBy}}
	checkpoints, err := s.db.ListCheckpoints(p.ID)
	if err != nil {
		return nil, err
	}
	for _, c := range checkpoints {
		points = append(points, historyPoint{Ref: historyCheckpoint + ":" + strconv.FormatInt(c.ID, 10),
			Kind: historyCheckpoint, At: c.CapturedAt})
	}
	baselines, err := s.db.ListBaselines(p.ID)
	if err != nil {
		return nil, err
	}
	for _, b := range baselines {
		points = append(points, historyPoint{Ref: historyAgreement + ":" + b.ID, Kind: historyAgreement,
			At: b.CreatedAt, Name: b.Name, Active: b.Active})
	}
	versions, err := s.db.ListVersions(p.ID)
	if err != nil {
		return nil, err
	}
	for _, v := range versions {
		points = append(points, versionPoint(&v))
	}
	// The working plan is always first: it is the current state, whatever its
	// last-saved time (saving an agreement does not move that time). The
	// earlier points follow, newest first.
	sort.SliceStable(points[1:], func(i, j int) bool { return points[1+i].At > points[1+j].At })
	return points, nil
}

// historyScoreLimit is how many earlier points are scored for the trend.
// Each one costs a schedule, so the list stops at the most recent ones.
const historyScoreLimit = 30

// historyScore is a point's score without its reasons: what a trend needs.
// The scope stays, because a score is never shown without it (Decision 5).
type historyScore struct {
	Value       *int                `json:"value"`
	Word        string              `json:"word,omitempty"`
	RuleVersion int                 `json:"ruleVersion"`
	Scope       planning.ScoreScope `json:"scope"`
}

// planHistoryScores scores the working plan and its most recent earlier
// points from their recorded inputs, with the current rule
// (specs/039-plan-score.md Decision 4). It is a separate request so that
// listing history still reads no stored inputs.
func (s *server) planHistoryScores(w http.ResponseWriter, r *http.Request, p *db.PlanRow) {
	points, err := s.planHistoryPoints(p)
	if err != nil {
		s.logger().Error().Str("path", r.URL.Path).Err(err).Msg("request failed")
		http.Error(w, "The plan history could not be read.", http.StatusInternalServerError)
		return
	}
	if len(points) > historyScoreLimit+1 {
		points = points[:historyScoreLimit+1]
	}
	scores := map[string]historyScore{}
	for _, point := range points {
		if score, ok := s.historyPointScore(p, point.Ref); ok {
			scores[point.Ref] = score
		}
	}
	writeJSON(w, map[string]any{"scores": scores})
}

// historyPointScore scores one point. An earlier point never changes, so its
// score is kept for the life of the process; the working plan is always
// computed. A point whose inputs cannot be read is left out.
func (s *server) historyPointScore(p *db.PlanRow, ref string) (historyScore, bool) {
	key := p.ID + "|" + ref + "|" + strconv.Itoa(planning.ScoreRuleVersion)
	if ref != historyWorking {
		s.mu.Lock()
		score, ok := s.historyScores[key]
		s.mu.Unlock()
		if ok {
			return score, true
		}
	}
	_, inputs, err := s.historyInputs(p, ref)
	if err != nil {
		// The point is listed without a score; the reason belongs in the log.
		s.logger().Error().Str("plan", p.ID).Str("ref", ref).Err(err).Msg("history score: the point could not be scored")
		return historyScore{}, false
	}
	full := inputs.RecomputeWith(planning.ScheduleOptions{}).Score
	if full == nil {
		return historyScore{}, false
	}
	score := historyScore{Value: full.Value, Word: full.Word, RuleVersion: full.RuleVersion, Scope: full.Scope}
	if ref != historyWorking {
		s.mu.Lock()
		if s.historyScores == nil || len(s.historyScores) >= 4096 {
			s.historyScores = map[string]historyScore{}
		}
		s.historyScores[key] = score
		s.mu.Unlock()
	}
	return score, true
}

func (s *server) comparePlanHistory(w http.ResponseWriter, r *http.Request, p *db.PlanRow) {
	fromRef, toRef := r.URL.Query().Get("from"), r.URL.Query().Get("to")
	if fromRef == "" || toRef == "" {
		http.Error(w, "Choose two history points to compare.", http.StatusBadRequest)
		return
	}
	if fromRef == toRef {
		http.Error(w, "Choose two different history points.", http.StatusBadRequest)
		return
	}
	from, fromInputs, err := s.historyInputs(p, fromRef)
	if err == nil {
		var to historyPoint
		var toInputs planning.BaselineInputs
		to, toInputs, err = s.historyInputs(p, toRef)
		if err == nil {
			// Resolved points carry a canonical ref, so two spellings of one
			// checkpoint ("checkpoint:7" and "checkpoint:007") are caught here.
			if from.Ref == to.Ref {
				http.Error(w, "Choose two different history points.", http.StatusBadRequest)
				return
			}
			writeJSON(w, map[string]any{"from": from, "to": to,
				"changes": planning.ComparePlanInputs(fromInputs, toInputs)})
			return
		}
	}
	if errors.Is(err, errHistoryRef) {
		http.Error(w, "That history point does not exist in this plan.", http.StatusBadRequest)
		return
	}
	// The working plan's own inputs can be invalid (duplicate names, a bad
	// calendar window). That is the plan's state, not a server fault.
	if msg, bad := windowError(err); bad {
		http.Error(w, "The working plan cannot be compared: "+msg, http.StatusBadRequest)
		return
	}
	s.logger().Error().Str("path", r.URL.Path).Err(err).Msg("request failed")
	http.Error(w, "A stored history point could not be read.", http.StatusInternalServerError)
}

// historyInputs resolves a ref to the inputs stored at that point.
func (s *server) historyInputs(p *db.PlanRow, ref string) (historyPoint, planning.BaselineInputs, error) {
	kind, id, _ := strings.Cut(ref, ":")
	switch {
	case ref == historyWorking:
		inputs, err := s.planScheduleFor(p, scheduleRequest{})
		return historyPoint{Ref: ref, Kind: historyWorking, At: p.UpdatedAt, ChangedBy: p.UpdatedBy}, inputs, err
	case kind == historyCheckpoint:
		n, err := strconv.ParseInt(id, 10, 64)
		if err != nil {
			return historyPoint{}, planning.BaselineInputs{}, errHistoryRef
		}
		c, err := s.db.GetCheckpoint(p.ID, n)
		if err != nil {
			return historyPoint{}, planning.BaselineInputs{}, err
		}
		if c == nil {
			return historyPoint{}, planning.BaselineInputs{}, errHistoryRef
		}
		canonical := historyCheckpoint + ":" + strconv.FormatInt(c.ID, 10)
		inputs, err := storedInputs(canonical, c.Teams, c.Initiatives, c.Scheduling, c.HorizonWeeks, c.CapacityLoss)
		return historyPoint{Ref: canonical, Kind: historyCheckpoint, At: c.CapturedAt}, inputs, err
	case kind == historyVersion:
		n, err := strconv.ParseInt(id, 10, 64)
		if err != nil {
			return historyPoint{}, planning.BaselineInputs{}, errHistoryRef
		}
		v, err := s.db.GetVersion(p.ID, n)
		if err != nil {
			return historyPoint{}, planning.BaselineInputs{}, err
		}
		if v == nil {
			return historyPoint{}, planning.BaselineInputs{}, errHistoryRef
		}
		point := versionPoint(v)
		inputs, err := storedInputs(point.Ref, v.Teams, v.Initiatives, v.Scheduling, v.HorizonWeeks, v.CapacityLoss)
		return point, inputs, err
	case kind == historyAgreement && id != "":
		b, err := s.db.GetBaseline(p.ID, id)
		if err != nil {
			return historyPoint{}, planning.BaselineInputs{}, err
		}
		if b == nil {
			return historyPoint{}, planning.BaselineInputs{}, errHistoryRef
		}
		var inputs planning.BaselineInputs
		if err := json.Unmarshal(b.Inputs, &inputs); err != nil {
			return historyPoint{}, planning.BaselineInputs{}, fmt.Errorf("agreement %s inputs: %w", b.ID, err)
		}
		return historyPoint{Ref: ref, Kind: historyAgreement, At: b.CreatedAt, Name: b.Name, Active: b.Active}, inputs, nil
	}
	return historyPoint{}, planning.BaselineInputs{}, errHistoryRef
}

// versionPoint is a version as history lists it, with its canonical ref.
func versionPoint(v *db.VersionRow) historyPoint {
	return historyPoint{Ref: historyVersion + ":" + strconv.FormatInt(v.ID, 10), Kind: historyVersion,
		At: v.SavedAt, Name: v.Name, SavedBy: v.SavedBy}
}

// storedInputs turns the plan columns a checkpoint or a version stored into
// scheduler inputs, the same way planScheduleFor reads the live plan row.
// ref names the point in an error.
func storedInputs(ref string, teamsRaw, initsRaw, schedulingRaw []byte, horizonWeeks, capacityLoss float64) (planning.BaselineInputs, error) {
	var teams []planning.Team
	var inits []planning.Initiative
	var sp planning.SchedulingParams
	if err := json.Unmarshal(teamsRaw, &teams); err != nil {
		return planning.BaselineInputs{}, fmt.Errorf("%s teams: %w", ref, err)
	}
	if err := json.Unmarshal(initsRaw, &inits); err != nil {
		return planning.BaselineInputs{}, fmt.Errorf("%s initiatives: %w", ref, err)
	}
	if len(schedulingRaw) > 0 {
		if err := json.Unmarshal(schedulingRaw, &sp); err != nil {
			return planning.BaselineInputs{}, fmt.Errorf("%s scheduling: %w", ref, err)
		}
	}
	return planning.NewBaselineInputs(teams, inits,
		planning.Params{HorizonWeeks: horizonWeeks, CapacityLoss: capacityLoss}, sp), nil
}
