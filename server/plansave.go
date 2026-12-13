package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"reflect"
	"regexp"
	"strconv"
	"time"

	"conway/server/auth"
	"conway/server/db"
)

// A save carries the revision it was made against in planRevisionHeader, and
// every answer to a change carries the plan's revision after it in the same
// header (specs/042-plan-sharing.md:413). A refusal carries who changed the
// plan and when in headers too; planChangedAtHeader is how a caller tells this
// refusal from any other 409.
const (
	planRevisionHeader  = "X-Plan-Revision"
	planChangedByHeader = "X-Plan-Changed-By"
	planChangedAtHeader = "X-Plan-Changed-At"
)

// planInputRoute says whether a request changes the plan's own inputs: its
// name and period, teams, initiatives, sites or scheduling policy. Only those
// are saves in the sense of Decision 6. A comment, a version, an agreement or
// a change to who the plan is shared with overwrites nobody's work, and is
// never refused for being made against an older state.
func planInputRoute(method, sub string) bool {
	switch sub {
	case "":
		return method == http.MethodPatch
	case "teams", "initiatives":
		return method == http.MethodPost || method == http.MethodPatch
	case "scheduling", "sites":
		return method == http.MethodPatch
	case "roster", "schedule/remedies/apply":
		return method == http.MethodPost
	}
	// Applying a linked sheet's capture replaces teams or initiatives.
	return method == http.MethodPost && linkedSheetApply.MatchString(sub)
}

var linkedSheetApply = regexp.MustCompile(`^sources/[^/]+/apply$`)

// sameJSON says whether two JSON documents hold the same value. The database
// returns jsonb re-spaced and with its keys reordered, so the bytes of a
// stored document never match the bytes Go would write for it.
func sameJSON(a, b []byte) bool {
	var x, y any
	if json.Unmarshal(a, &x) != nil || json.Unmarshal(b, &y) != nil {
		return false
	}
	return reflect.DeepEqual(x, y)
}

// planSaveIsCurrent checks the revision a change names against the plan's. It
// returns false after writing the refusal. A change that names no revision is
// let through: it is still applied only if the plan has not changed since
// this request loaded it.
func (s *server) planSaveIsCurrent(w http.ResponseWriter, r *http.Request, p *db.PlanRow, c auth.Claims) bool {
	sent := r.Header.Get(planRevisionHeader)
	if sent == "" {
		return true
	}
	against, err := strconv.ParseInt(sent, 10, 64)
	if err != nil || against < 1 {
		http.Error(w, "This save did not say which state of the plan it was made against. Reload the plan and make the change again.", http.StatusBadRequest)
		return false
	}
	if against != p.Revision {
		planChanged(w, p, c.Sub)
		return false
	}
	p.Against = against
	return true
}

// planWriteFailed answers a change the store did not apply.
func (s *server) planWriteFailed(w http.ResponseWriter, r *http.Request, p *db.PlanRow, err error) {
	if !errors.Is(err, db.ErrPlanChanged) {
		s.logger().Error().Str("path", r.URL.Path).Err(err).Msg("request failed")
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	// The plan changed between this request loading it and saving to it: read
	// who did that and when.
	editor := p.Editor
	latest, readErr := s.db.GetPlan(p.ID)
	switch {
	case readErr != nil:
		// Who changed it could not be read: say so without naming the person
		// this request happened to load, who may not be the one.
		s.logger().Error().Str("path", r.URL.Path).Err(readErr).Msg("request failed")
		planChanged(w, nil, editor)
	case latest == nil:
		http.Error(w, planNotFound, http.StatusNotFound)
	default:
		planChanged(w, latest, editor)
	}
}

// planChanged refuses a save made against an older state of p, which is the
// plan as it now stands (specs/042-plan-sharing.md:296). A nil p means the
// plan could not be read again: the refusal then says only what is known.
func planChanged(w http.ResponseWriter, p *db.PlanRow, reader string) {
	// The newer revision is not handed over: the reader gets it by reading the
	// plan again, which is also how they see what changed.
	w.Header().Del(planRevisionHeader)
	if p == nil {
		// The page tells this refusal from other conflicts by the header, so
		// it is still sent; no time is invented for it.
		w.Header().Set(planChangedAtHeader, "unknown")
		http.Error(w, "Not saved: this plan changed after you opened it, and who changed it could not be read. Reload the plan and make your change again; your entry is still on screen.", http.StatusConflict)
		return
	}
	w.Header().Set(planChangedByHeader, p.UpdatedBy)
	w.Header().Set(planChangedAtHeader, strconv.FormatInt(p.UpdatedAt, 10))
	http.Error(w, planChangedMessage(p.UpdatedBy, p.UpdatedAt, reader), http.StatusConflict)
}

// planChangedMessage says who changed the plan and when, and what to do. It
// is kept short: the page shows the first 200 characters of a refusal, which
// holds the whole message for a name of up to 64 characters.
func planChangedMessage(by string, at int64, reader string) string {
	when := time.Unix(at, 0).UTC().Format("2 Jan 2006, 15:04 UTC")
	const then = "Reload the plan and make your change again; your entry is still on screen."
	switch by {
	case "":
		return fmt.Sprintf("Not saved: this plan was changed on %s. %s", when, then)
	case reader:
		return fmt.Sprintf("Not saved: you changed this plan in another window on %s. %s", when, then)
	}
	return fmt.Sprintf("Not saved: %s changed this plan on %s. %s", by, when, then)
}

// planRevisionWriter adds the plan's revision to the answer to a change, as it
// stands when the answer is written: after the change, when one was stored.
type planRevisionWriter struct {
	http.ResponseWriter
	plan  *db.PlanRow
	wrote bool
}

func (w *planRevisionWriter) stamp() {
	if w.wrote {
		return
	}
	w.wrote = true
	if w.Header().Get(planChangedAtHeader) == "" {
		w.Header().Set(planRevisionHeader, strconv.FormatInt(w.plan.Revision, 10))
	}
}

func (w *planRevisionWriter) WriteHeader(code int) { w.stamp(); w.ResponseWriter.WriteHeader(code) }

func (w *planRevisionWriter) Write(b []byte) (int, error) {
	w.stamp()
	return w.ResponseWriter.Write(b)
}

// Flush and Unwrap keep streaming answers working through the wrapper.
func (w *planRevisionWriter) Flush() {
	w.stamp()
	if f, ok := w.ResponseWriter.(http.Flusher); ok {
		f.Flush()
	}
}

func (w *planRevisionWriter) Unwrap() http.ResponseWriter { return w.ResponseWriter }
