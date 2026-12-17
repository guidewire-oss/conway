package main

// Plan sharing (specs/042-plan-sharing.md:396): who may open a plan, with
// which role, and the routes its owner uses to share it. Every plan request
// is decided here before any plan handler runs.

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"conway/server/auth"
	"conway/server/db"
)

const (
	// planShareLimit is the most named people one plan is shared with
	// (spec 042 NFR-004).
	planShareLimit = 200
	// roleOwner is the plan's owner, or an administrator acting as one.
	roleOwner = "owner"
	// planNotFound is said for a plan that is absent and for one the reader
	// has no access to, so a link tells nothing about a plan (spec 042 NFR-002).
	planNotFound = "This plan does not exist, or it has not been shared with you. Check the link, or ask the plan's owner to share it with you."
)

// What a plan route needs from the reader.
const (
	needView = iota + 1
	needComment
	needEdit
	needOwner
)

// planRank orders roles: a higher rank includes every lower one.
func planRank(role string) int {
	if role == roleOwner {
		return db.RoleRank(db.RoleEdit) + 1
	}
	return db.RoleRank(role)
}

// planRole is the reader's role on a plan: owner, edit, comment, view, or ""
// for none. A person with no named share gets the plan's general access, if
// it is on.
func (s *server) planRole(c auth.Claims, p *db.PlanRow) (string, error) {
	if c.GameID != "" || c.Sub == "" {
		return "", nil
	}
	if c.Has("admin") || p.Owner == c.Sub {
		return roleOwner, nil
	}
	share, err := s.db.PlanShare(p.ID, c.Sub)
	if err != nil {
		return "", err
	}
	named := ""
	if share != nil && share.Via == db.ViaNamed {
		named = share.Role
	}
	return effectiveRole(named, p.LinkRole), nil
}

// effectiveRole is the higher of the role a person was given by name and the
// plan's general access, so turning the link on never takes anything away
// from a person already listed (spec 042 AC 2.3).
func effectiveRole(named, link string) string {
	if link == db.LinkNone {
		link = ""
	}
	return db.HigherRole(named, link)
}

// planViewPosts are the POST routes that calculate and save nothing: a viewer
// may try things out (spec 042 AC 3.6).
var planViewPosts = regexp.MustCompile(`^(schedule|schedule/remedies|schedule/remedies/preview|simulate|score/movement|` +
	`initiatives/impact|initiatives/preview|baseline/[^/]+/compare|baseline/[^/]+/compare-to/[^/]+|forecast|assistant|reviews/preview)$`)

// planViewGets are the reads open to every role, the weekly review, ready
// queue, linked sheets, evidence, forecasts and assistant among them
// (specs/042-plan-sharing.md:182). A forecast's registrations stay with the
// owner: they carry the names of the people who registered.
var planViewGets = regexp.MustCompile(`^(|access|comments|sample/initiatives\.xlsx|history|history/compare|history/scores|sites|baseline|baseline/[^/]+|` +
	`reviews|reviews/[^/]+|decisions|decisions/[^/]+/transitions|actuals|ready-queue|ready-queue/history|` +
	`sources|sources/[^/]+/versions|sources/[^/]+/versions/[^/]+|predictions|predictions/[^/]+|assistant)$`)

// planEditRoutes change the plan's inputs or its versions.
var planEditRoutes = regexp.MustCompile(`^(PATCH |POST versions|DELETE versions/[^/]+|POST teams|PATCH teams|POST roster|` +
	`POST initiatives|PATCH initiatives|PATCH scheduling|PATCH sites|POST schedule/remedies/apply)$`)

// planCommentRoutes add or change a comment. Which comment a person may
// change is decided by the comment handler (spec 042 FR-013).
var planCommentRoutes = regexp.MustCompile(`^(POST comments|PATCH comments/[^/]+|DELETE comments/[^/]+)$`)

// planRouteNeeds says what a request needs. Anything not listed needs the
// owner, so a new route is closed to shared roles until someone lists it.
func planRouteNeeds(method, sub string) int {
	switch {
	case (method == http.MethodGet || method == http.MethodHead) && planViewGets.MatchString(sub):
		return needView
	case method == http.MethodPost && (planViewPosts.MatchString(sub) || sub == "scenario"):
		return needView
	case planCommentRoutes.MatchString(method + " " + sub):
		return needComment
	case planEditRoutes.MatchString(method + " " + sub):
		return needEdit
	}
	return needOwner
}

// managesPlan says whether the caller may change a plan's reviews, queue,
// linked sheets, evidence and forecasts: the owner or an administrator, with
// manager access (specs/042-plan-sharing.md:182).
func managesPlan(p *db.PlanRow, c auth.Claims) bool {
	return c.GameID == "" && (c.Has("manager") || c.Has("admin")) && (p.Owner == c.Sub || c.Has("admin"))
}

// managesPlanNow is managesPlan checked a second time against the roles
// stored for the account at the time of the request, so a manager or
// administrator role that was removed stops applying at once and not when
// the session ends (specs/042-plan-sharing.md:774). It answers the request
// and reports false when the change may not go ahead. On success it returns
// the claims with the stored roles in place of the session's: the caller uses
// those for every later check in the request, so a removed administrator role
// cannot still open something further down, such as another person's capture.
func (s *server) managesPlanNow(w http.ResponseWriter, r *http.Request, p *db.PlanRow, c auth.Claims) (auth.Claims, bool) {
	if !managesPlan(p, c) {
		http.Error(w, "manager access to this plan is required", http.StatusForbidden)
		return c, false
	}
	if s.db == nil {
		return c, true
	}
	// EvidenceActor answers ErrEvidenceOwner for an account that is missing,
	// expired or holds neither the manager nor the administrator role, so the
	// plan's owner is refused too once that role is gone.
	roles, err := s.db.EvidenceActor(r.Context(), c.Sub, time.Now().Unix())
	if err != nil && !errors.Is(err, db.ErrEvidenceOwner) {
		s.logger().Error().Str("path", r.URL.Path).Err(err).Msg("account lookup failed")
		http.Error(w, "Conway could not check your access. Nothing was saved; try again.", http.StatusInternalServerError)
		return c, false
	}
	if err != nil || (p.Owner != c.Sub && !slices.Contains(roles, "admin")) {
		http.Error(w, staleAccessMessage, http.StatusForbidden)
		return c, false
	}
	c.Roles = append([]string(nil), roles...)
	return c, true
}

// staleAccessMessage tells a person whose stored roles no longer allow a
// change what happened and what to do about it.
const staleAccessMessage = "Your access has changed since you signed in, so this change is not allowed. Nothing was saved. Sign in again to pick up your current roles; if a manager or administrator role was removed by mistake, ask an administrator to restore it."

// sharedRead says whether the request is one every role may make. The
// dispatcher has already checked the reader's role, so the views behind it
// ask for nothing more.
func sharedRead(r *http.Request, sub string) bool { return planRouteNeeds(r.Method, sub) == needView }

// sharedReader says whether the caller reads the plan through a share, not
// as its owner or an administrator.
func sharedReader(p *db.PlanRow, c auth.Claims) bool { return p.Owner != c.Sub && !c.Has("admin") }

// roleAllows says, for a refusal, what the reader's role lets them do.
func roleAllows(role string) string {
	switch role {
	case db.RoleEdit:
		return "which lets you change the plan and save versions"
	case db.RoleComment:
		return "which lets you read the plan, try changes without saving them, and comment"
	default:
		return "which lets you read the plan and try changes without saving them"
	}
}

// ownerOnlyWhat names what an owner-only route does, for the refusal.
func ownerOnlyWhat(method, sub string) string {
	switch {
	case strings.HasPrefix(sub, "access"):
		return "share this plan or change who can open it"
	case sub == "" && method == http.MethodDelete:
		return "delete this plan"
	case strings.HasPrefix(sub, "baseline"):
		return "save, change or delete an agreement"
	case method != http.MethodGet && method != http.MethodHead && strings.HasPrefix(sub, "reviews"):
		return "complete a weekly review"
	case method != http.MethodGet && method != http.MethodHead && strings.HasPrefix(sub, "decisions"):
		return "record or change a review decision"
	case method != http.MethodGet && method != http.MethodHead && strings.HasPrefix(sub, "ready-queue"):
		return "confirm or decide the next work"
	case method != http.MethodGet && method != http.MethodHead && strings.HasPrefix(sub, "sources"):
		return "link, check, apply or change a linked sheet"
	case method != http.MethodGet && method != http.MethodHead && strings.HasPrefix(sub, "predictions"):
		return "record or assess a forecast"
	case strings.HasPrefix(sub, "predictions/") && strings.Contains(sub, "/registrations"):
		return "read who registered for a forecast"
	case method == http.MethodGet || method == http.MethodHead:
		return "open this part of the plan"
	}
	return "do this"
}

// refusePlanRole writes the refusal for a request the reader's role does not
// allow: their role, what it allows, and who can change it (spec 042 FR-011).
func refusePlanRole(w http.ResponseWriter, r *http.Request, p *db.PlanRow, role string, need int, sub string) {
	if need == needComment {
		http.Error(w, fmt.Sprintf("You have the %s role on this plan, %s. Commenting needs the comment role. Ask the plan's owner, %s, to change your role.",
			role, roleAllows(role), p.Owner), http.StatusForbidden)
		return
	}
	if need == needEdit {
		http.Error(w, fmt.Sprintf("You have the %s role on this plan, %s. Changing the plan or its versions needs the edit role. Ask the plan's owner, %s, to change your role.",
			role, roleAllows(role), p.Owner), http.StatusForbidden)
		return
	}
	http.Error(w, fmt.Sprintf("Only the plan's owner, %s, or an administrator can %s. You have the %s role on this plan, %s.",
		p.Owner, ownerOnlyWhat(r.Method, sub), role, roleAllows(role)), http.StatusForbidden)
}

// authorizePlan decides a plan request. It returns the reader's role, or ""
// after writing the refusal.
func (s *server) authorizePlan(w http.ResponseWriter, r *http.Request, p *db.PlanRow, c auth.Claims, sub string) string {
	role, err := s.planRole(c, p)
	if err != nil {
		s.logger().Error().Str("path", r.URL.Path).Err(err).Msg("request failed")
		http.Error(w, "Your access to this plan could not be checked because of a server problem. Try again.", http.StatusInternalServerError)
		return ""
	}
	if role == "" {
		http.Error(w, planNotFound, http.StatusNotFound)
		return ""
	}
	// Owning a plan has always needed the manager role; an owner who lost it
	// is told so, and is not treated as a stranger to their own plan.
	if role == roleOwner && !c.Has("manager") && !c.Has("admin") {
		http.Error(w, "Your account no longer has the manager role, which working on your own plans needs. Ask an administrator to restore it.", http.StatusForbidden)
		return ""
	}
	need := planRouteNeeds(r.Method, sub)
	if role == roleOwner || need == needView || (need == needComment && planRank(role) >= planRank(db.RoleComment)) ||
		(need == needEdit && planRank(role) >= planRank(db.RoleEdit)) {
		if sub == "scenario" && !c.Has("manager") && !c.Has("admin") {
			http.Error(w, "Making a copy of a plan needs the manager role, because the copy becomes your own plan. Ask an administrator for the manager role.", http.StatusForbidden)
			return ""
		}
		return role
	}
	refusePlanRole(w, r, p, role, need, sub)
	return ""
}

// accountName finds the account a typed name refers to, whatever its letter
// case, and returns the name as the account spells it.
func (s *server) accountName(typed string) (string, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.store == nil {
		return "", false
	}
	if _, ok := s.store.Users[typed]; ok {
		return typed, true
	}
	for name := range s.store.Users {
		if strings.EqualFold(name, typed) {
			return name, true
		}
	}
	return "", false
}

// sharePerson cleans a typed name and says what is wrong with it, if anything.
func sharePerson(raw string) (string, string) {
	name := strings.TrimSpace(raw)
	switch {
	case name == "":
		return "", "Enter the sign-in name or email address of the person to share with."
	case utf8.RuneCountInString(name) > 254:
		return "", "A sign-in name is at most 254 characters. Check the name and share again."
	}
	for _, r := range name {
		if unicode.IsControl(r) || unicode.IsSpace(r) {
			return "", "A sign-in name cannot contain spaces or control characters. Enter one person's sign-in name or email address."
		}
	}
	return name, ""
}

func (s *server) handlePlanAccess(w http.ResponseWriter, r *http.Request, p *db.PlanRow, c auth.Claims, role, sub string) {
	rest := strings.TrimPrefix(strings.TrimPrefix(sub, "access"), "/")
	switch {
	case rest == "" && r.Method == http.MethodGet:
		s.readPlanAccess(w, r, p, role)
	case rest == "link" && r.Method == http.MethodPut:
		s.setPlanLink(w, r, p, c)
	case strings.HasPrefix(rest, "people/") && (r.Method == http.MethodPut || r.Method == http.MethodDelete):
		// The escaped path keeps a name with a slash in it whole.
		raw := strings.TrimPrefix(r.URL.EscapedPath(), "/api/plan/"+url.PathEscape(p.ID)+"/access/people/")
		person, err := url.PathUnescape(raw)
		if err != nil || strings.Contains(raw, "/") {
			http.Error(w, "That sign-in name could not be read. Enter one person's sign-in name or email address.", http.StatusBadRequest)
			return
		}
		if r.Method == http.MethodPut {
			s.putPlanShare(w, r, p, c, person)
		} else {
			s.deletePlanShare(w, r, p, c, person)
		}
	default:
		methodNotAllowed(w, r)
	}
}

type sharedPerson struct {
	db.ShareRow
	// Pending is true until the person first signs in (spec 042 AC 1.2).
	Pending bool `json:"pending"`
}

// readPlanAccess answers who can open the plan. Only the owner and
// administrators see the other people (spec 042 FR-024).
func (s *server) readPlanAccess(w http.ResponseWriter, r *http.Request, p *db.PlanRow, role string) {
	w.Header().Set("Cache-Control", "no-store")
	out := map[string]any{"owner": p.Owner, "role": role, "canShare": role == roleOwner}
	if role != roleOwner {
		writeJSON(w, out)
		return
	}
	shares, err := s.db.ListShares(p.ID)
	if err == nil {
		var events []db.AccessEvent
		if events, err = s.db.ListAccessEvents(p.ID, 100); err == nil {
			out["events"] = events
		}
	}
	if err != nil {
		s.logger().Error().Str("path", r.URL.Path).Err(err).Msg("request failed")
		http.Error(w, "The plan's access list could not be read because of a server problem. Try again.", http.StatusInternalServerError)
		return
	}
	people := make([]sharedPerson, 0, len(shares))
	named := 0
	for _, sh := range shares {
		_, known := s.accountName(sh.Person)
		people = append(people, sharedPerson{ShareRow: sh, Pending: !known})
		if sh.Via == db.ViaNamed {
			named++
		}
	}
	link := p.LinkRole
	if link == "" {
		link = db.LinkNone
	}
	out["people"], out["linkRole"], out["named"], out["limit"] = people, link, named, planShareLimit
	out["sso"] = s.oidcEnabled()
	writeJSON(w, out)
}

func (s *server) putPlanShare(w http.ResponseWriter, r *http.Request, p *db.PlanRow, c auth.Claims, typed string) {
	var body struct {
		Role string `json:"role"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&body); err != nil {
		http.Error(w, "The plan was not shared: the request could not be read. Choose a role and share again.", http.StatusBadRequest)
		return
	}
	if body.Role != db.RoleView && body.Role != db.RoleComment && body.Role != db.RoleEdit {
		http.Error(w, "The plan was not shared: choose the role the person gets: view, comment or edit.", http.StatusBadRequest)
		return
	}
	name, problem := sharePerson(typed)
	if problem != "" {
		http.Error(w, problem, http.StatusBadRequest)
		return
	}
	person, known := s.accountName(name)
	// A person already listed can have their role changed whether or not
	// their account exists yet.
	var listed *db.ShareRow
	if !known {
		var err error
		if listed, err = s.db.PlanShare(p.ID, name); err != nil {
			s.logger().Error().Str("path", r.URL.Path).Err(err).Msg("request failed")
			http.Error(w, "The plan was not shared because of a server problem. Try again.", http.StatusInternalServerError)
			return
		}
	}
	switch {
	case known:
	case listed != nil:
		person = listed.Person
	case s.oidcEnabled() && strings.Contains(name, "@"):
		// The share waits for this person's first sign-in (spec 042 AC 1.2).
		person = strings.ToLower(name)
	case s.oidcEnabled():
		http.Error(w, fmt.Sprintf("No Conway account is named %q. Enter the person's email address to share before their first sign-in, or the sign-in name of an existing account.", name), http.StatusBadRequest)
		return
	default:
		http.Error(w, fmt.Sprintf("No Conway account is named %q, so nothing was shared. The person must be given an account first; ask an administrator, then share again.", name), http.StatusBadRequest)
		return
	}
	if strings.EqualFold(person, p.Owner) {
		http.Error(w, fmt.Sprintf("%s owns this plan and already has full access to it.", p.Owner), http.StatusBadRequest)
		return
	}
	created, err := s.db.PutShare(p.ID, person, body.Role, c.Sub, time.Now().Unix(), planShareLimit)
	switch {
	case err == nil:
	case errors.Is(err, db.ErrShareLimit):
		http.Error(w, fmt.Sprintf("This plan is already shared with %d named people, the most a plan can have, so %s was not added. Remove someone under Share first, or set general access so anyone signed in with the link can view it.", planShareLimit, person), http.StatusConflict)
		return
	case errors.Is(err, db.ErrSharePlanGone):
		http.Error(w, "The plan was not shared: it no longer exists. Reload the page to see your plans.", http.StatusNotFound)
		return
	default:
		s.logger().Error().Str("path", r.URL.Path).Err(err).Msg("request failed")
		http.Error(w, "The plan was not shared because of a server problem. Try again.", http.StatusInternalServerError)
		return
	}
	if created {
		s.metrics.Inc("plan_shares_added")
		s.recordEvent(c.Sub, "plan_shared", p.ID, nil)
	}
	writeJSON(w, map[string]any{"person": person, "role": body.Role, "pending": !known})
}

func (s *server) deletePlanShare(w http.ResponseWriter, r *http.Request, p *db.PlanRow, c auth.Claims, typed string) {
	name, problem := sharePerson(typed)
	if problem != "" {
		http.Error(w, problem, http.StatusBadRequest)
		return
	}
	ok, err := s.db.DeleteShare(p.ID, name, c.Sub, time.Now().Unix())
	if err != nil {
		s.logger().Error().Str("path", r.URL.Path).Err(err).Msg("request failed")
		http.Error(w, "Access was not removed because of a server problem. Try again.", http.StatusInternalServerError)
		return
	}
	if !ok {
		http.Error(w, fmt.Sprintf("%s has no access to this plan to remove. It may already have been removed; reopen Share to see the current list.", name), http.StatusNotFound)
		return
	}
	s.metrics.Inc("plan_shares_removed")
	s.recordEvent(c.Sub, "plan_share_removed", p.ID, nil)
	w.WriteHeader(http.StatusNoContent)
}

func (s *server) setPlanLink(w http.ResponseWriter, r *http.Request, p *db.PlanRow, c auth.Claims) {
	var body struct {
		Role string `json:"role"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&body); err != nil {
		http.Error(w, "General access was not changed: the request could not be read. Choose a setting and save again.", http.StatusBadRequest)
		return
	}
	switch body.Role {
	case db.LinkNone, db.RoleView, db.RoleComment:
	case db.RoleEdit:
		http.Error(w, "General access cannot give the edit role, so that everyone who can change this plan is listed by name. Add editors by name instead.", http.StatusBadRequest)
		return
	default:
		http.Error(w, "General access was not changed: choose Restricted, or anyone signed in with the link can view or comment.", http.StatusBadRequest)
		return
	}
	if err := s.db.SetPlanLinkRole(p.ID, body.Role, c.Sub, time.Now().Unix()); err != nil {
		if errors.Is(err, db.ErrSharePlanGone) {
			http.Error(w, "General access was not changed: this plan no longer exists. Reload the page to see your plans.", http.StatusNotFound)
			return
		}
		s.logger().Error().Str("path", r.URL.Path).Err(err).Msg("request failed")
		http.Error(w, "General access was not changed because of a server problem. Try again.", http.StatusInternalServerError)
		return
	}
	s.metrics.Inc("plan_link_access_changed")
	s.recordEvent(c.Sub, "plan_link_access_changed", p.ID, nil)
	writeJSON(w, map[string]any{"linkRole": body.Role})
}
