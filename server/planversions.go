package main

// Named plan versions (specs/041-named-plan-versions.md:263): a manager keeps
// the plan as saved under a name, to compare it later. A version is a history
// point; planhistory.go lists and compares it. This file saves and deletes.

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"conway/server/auth"
	"conway/server/db"
)

const (
	// planVersionLimit bounds what a plan stores on purpose (spec 041 Decision 3).
	planVersionLimit   = 50
	planVersionMaxName = 80
)

func (s *server) handlePlanVersions(w http.ResponseWriter, r *http.Request, p *db.PlanRow, c auth.Claims, sub string) {
	rest := strings.TrimPrefix(strings.TrimPrefix(sub, "versions"), "/")
	switch {
	case rest == "" && r.Method == http.MethodPost:
		s.savePlanVersion(w, r, p, c)
	case rest != "" && !strings.Contains(rest, "/") && r.Method == http.MethodDelete:
		s.deletePlanVersion(w, r, p, c, rest)
	default:
		methodNotAllowed(w, r)
	}
}

// versionName trims a requested name and says what is wrong with it, if anything.
func versionName(raw string) (string, string) {
	name := strings.Join(strings.Fields(raw), " ")
	switch {
	case strings.ContainsFunc(name, unicode.IsControl):
		// Tabs and line breaks are already folded to spaces; what is left
		// cannot be stored or read back as a name.
		return "", "A version name can hold letters, numbers, spaces and punctuation only. Remove the control characters and save again."
	case name == "":
		return "", "Give the version a name, so you can find it later."
	case utf8.RuneCountInString(name) > planVersionMaxName:
		return "", fmt.Sprintf("A version name can be at most %d characters. Shorten it and save again.", planVersionMaxName)
	}
	return name, ""
}

func (s *server) savePlanVersion(w http.ResponseWriter, r *http.Request, p *db.PlanRow, c auth.Claims) {
	var body struct {
		Name string `json:"name"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&body); err != nil {
		http.Error(w, "The version was not saved: the request could not be read. Enter a name and save again.", http.StatusBadRequest)
		return
	}
	name, problem := versionName(body.Name)
	if problem != "" {
		http.Error(w, problem, http.StatusBadRequest)
		return
	}
	v, err := s.db.SaveVersion(p.ID, name, c.Sub, time.Now().Unix(), planVersionLimit)
	var unchanged *db.VersionUnchangedError
	switch {
	case err == nil:
	case errors.Is(err, db.ErrVersionPlanGone):
		http.Error(w, "The version was not saved: this plan no longer exists. Reload the page to see your plans.", http.StatusNotFound)
		return
	case errors.Is(err, db.ErrVersionEmptyPlan):
		http.Error(w, "A version needs at least one team and one initiative. Add them to the plan, then save a version.", http.StatusBadRequest)
		return
	case errors.Is(err, db.ErrVersionNameTaken):
		http.Error(w, fmt.Sprintf("A version named %q already exists in this plan. Choose another name, or delete the earlier version first.", name), http.StatusConflict)
		return
	case errors.Is(err, db.ErrVersionLimit):
		http.Error(w, fmt.Sprintf("This plan holds %d versions, the most allowed. Delete one you no longer need, then save again.", planVersionLimit), http.StatusConflict)
		return
	case errors.As(err, &unchanged):
		http.Error(w, fmt.Sprintf("The plan has not changed since version %q, so there is nothing new to keep. Change the plan first, or compare with that version.", unchanged.Name), http.StatusConflict)
		return
	default:
		s.logger().Error().Str("path", r.URL.Path).Err(err).Msg("request failed")
		http.Error(w, "The version was not saved because of a server problem. Try again.", http.StatusInternalServerError)
		return
	}
	s.metrics.Inc("plan_versions_saved")
	s.recordEvent(c.Sub, "plan_version_saved", p.ID, nil)
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	_ = json.NewEncoder(w).Encode(map[string]any{"point": versionPoint(v)})
}

func (s *server) deletePlanVersion(w http.ResponseWriter, r *http.Request, p *db.PlanRow, c auth.Claims, raw string) {
	missing := "That version does not exist in this plan. It may already have been deleted; reload History to see the current list."
	id, err := strconv.ParseInt(raw, 10, 64)
	if err != nil {
		http.Error(w, missing, http.StatusNotFound)
		return
	}
	ok, err := s.db.DeleteVersion(p.ID, id)
	if err != nil {
		s.logger().Error().Str("path", r.URL.Path).Err(err).Msg("request failed")
		http.Error(w, "The version was not deleted because of a server problem. Try again.", http.StatusInternalServerError)
		return
	}
	if !ok {
		http.Error(w, missing, http.StatusNotFound)
		return
	}
	s.metrics.Inc("plan_versions_deleted")
	s.recordEvent(c.Sub, "plan_version_deleted", p.ID, nil)
	w.WriteHeader(http.StatusNoContent)
}
