package main

// Plan comments (specs/042-plan-sharing.md:213): a person with the comment
// role or above writes on the plan or on one initiative. The access rules in
// planaccess.go decide who may comment at all; this file decides which comment
// a person may change, and never touches the plan itself.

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
	"conway/server/planning"
)

const (
	// planCommentMaxBody is spec 042 NFR-005.
	planCommentMaxBody = 2000
	// planCommentLimit bounds what one plan stores (spec 042 Decision 9).
	planCommentLimit = 500
)

// planComment is a comment as one reader sees it: the row, and what that
// reader may do with it, so the page offers only what the server will accept.
type planComment struct {
	db.CommentRow
	// InitiativeGone is true when the plan no longer has an initiative with
	// the name the comment was written against (spec 042 AC 4.4).
	InitiativeGone bool `json:"initiativeGone,omitempty"`
	CanEdit        bool `json:"canEdit"`
	CanResolve     bool `json:"canResolve"`
	CanDelete      bool `json:"canDelete"`
}

// Who may do what with one comment (spec 042 FR-013 and its API contract).
// A person who has dropped to the view role keeps none of it.
func mayEditComment(c *db.CommentRow, who, role string) bool {
	return planRank(role) >= planRank(db.RoleComment) && strings.EqualFold(c.Author, who)
}

func mayResolveComment(c *db.CommentRow, who, role string) bool {
	return planRank(role) >= planRank(db.RoleEdit) || mayEditComment(c, who, role)
}

func mayDeleteComment(c *db.CommentRow, who, role string) bool {
	return role == roleOwner || mayEditComment(c, who, role)
}

// planInitiativeNames is the set of initiative names the plan has now.
func planInitiativeNames(p *db.PlanRow) map[string]bool {
	var inits []planning.Initiative
	_ = json.Unmarshal(p.Initiatives, &inits)
	names := make(map[string]bool, len(inits))
	for _, in := range inits {
		names[in.Name] = true
	}
	return names
}

func commentFor(c db.CommentRow, who, role string, names map[string]bool) planComment {
	return planComment{
		CommentRow:     c,
		InitiativeGone: c.Initiative != "" && !names[c.Initiative],
		CanEdit:        mayEditComment(&c, who, role),
		CanResolve:     mayResolveComment(&c, who, role),
		CanDelete:      mayDeleteComment(&c, who, role),
	}
}

// commentBody cleans a comment's text and says what is wrong with it, if
// anything. Line breaks are kept; other control characters are refused.
func commentBody(raw string) (string, string) {
	body := strings.TrimSpace(strings.ReplaceAll(raw, "\r\n", "\n"))
	n := utf8.RuneCountInString(body)
	switch {
	case body == "":
		return "", "Write the comment before adding it."
	case n > planCommentMaxBody:
		return "", fmt.Sprintf("A comment can be at most 2,000 characters; this one has %s. Shorten it and add it again.", thousands(n))
	}
	for _, r := range body {
		if unicode.IsControl(r) && r != '\n' && r != '\t' {
			return "", "A comment cannot contain control characters. Remove them and add it again."
		}
	}
	return body, ""
}

// commentInitiativeGone refuses a comment on an initiative the plan does not
// have, whether the request or the store found that out.
func commentInitiativeGone(initiative string) string {
	return fmt.Sprintf("No initiative named %q is in this plan, so the comment was not added. It may have been renamed or removed; reload the plan, or comment on the plan as a whole.", initiative)
}

// commentUnreadable says why a comment request could not be read. A request
// past the size the server reads is a comment far past the length limit, and
// is told so (NFR-005); verb is "add" or "save".
func commentUnreadable(err error, otherwise, verb string) string {
	var tooLarge *http.MaxBytesError
	if errors.As(err, &tooLarge) {
		return fmt.Sprintf("A comment can be at most 2,000 characters; this one is far longer. Shorten it and %s it again.", verb)
	}
	return otherwise
}

// thousands writes a count with a comma, as the limit itself is written.
func thousands(n int) string {
	if n < 1000 {
		return strconv.Itoa(n)
	}
	return fmt.Sprintf("%s,%03d", thousands(n/1000), n%1000)
}

func (s *server) handlePlanComments(w http.ResponseWriter, r *http.Request, p *db.PlanRow, c auth.Claims, role, sub string) {
	rest := strings.TrimPrefix(strings.TrimPrefix(sub, "comments"), "/")
	switch {
	case rest == "" && r.Method == http.MethodGet:
		s.listPlanComments(w, r, p, c, role)
	case rest == "" && r.Method == http.MethodPost:
		s.addPlanComment(w, r, p, c, role)
	case rest != "" && !strings.Contains(rest, "/") && r.Method == http.MethodPatch:
		s.changePlanComment(w, r, p, c, role, rest)
	case rest != "" && !strings.Contains(rest, "/") && r.Method == http.MethodDelete:
		s.deletePlanComment(w, r, p, c, role, rest)
	default:
		methodNotAllowed(w, r)
	}
}

func (s *server) listPlanComments(w http.ResponseWriter, r *http.Request, p *db.PlanRow, c auth.Claims, role string) {
	rows, err := s.db.ListComments(p.ID)
	if err != nil {
		s.logger().Error().Str("path", r.URL.Path).Err(err).Msg("request failed")
		http.Error(w, "The plan's comments could not be read because of a server problem. Try again.", http.StatusInternalServerError)
		return
	}
	names := planInitiativeNames(p)
	out := make([]planComment, 0, len(rows))
	open := 0
	for _, row := range rows {
		if row.ResolvedAt == 0 {
			open++
		}
		out = append(out, commentFor(row, c.Sub, role, names))
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, map[string]any{
		"comments": out, "open": open, "limit": planCommentLimit, "maxLength": planCommentMaxBody,
		"role": role, "owner": p.Owner, "canComment": planRank(role) >= planRank(db.RoleComment),
	})
}

func (s *server) addPlanComment(w http.ResponseWriter, r *http.Request, p *db.PlanRow, c auth.Claims, role string) {
	var in struct {
		Body       string `json:"body"`
		Initiative string `json:"initiative"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 32<<10)).Decode(&in); err != nil {
		http.Error(w, commentUnreadable(err, "The comment was not added: the request could not be read. Write the comment and add it again.", "add"), http.StatusBadRequest)
		return
	}
	body, problem := commentBody(in.Body)
	if problem != "" {
		http.Error(w, problem, http.StatusBadRequest)
		return
	}
	names := planInitiativeNames(p)
	initiative := strings.TrimSpace(in.Initiative)
	if initiative != "" && !names[initiative] {
		http.Error(w, commentInitiativeGone(initiative), http.StatusBadRequest)
		return
	}
	row, err := s.db.AddComment(p.ID, initiative, c.Sub, body, time.Now().Unix(), planCommentLimit)
	switch {
	case err == nil:
	case errors.Is(err, db.ErrCommentLimit):
		http.Error(w, fmt.Sprintf("This plan holds %d comments, the most a plan can have, so yours was not added. Delete comments that are no longer needed, then add it again.", planCommentLimit), http.StatusConflict)
		return
	case errors.Is(err, db.ErrCommentInitiativeGone):
		http.Error(w, commentInitiativeGone(initiative), http.StatusBadRequest)
		return
	case errors.Is(err, db.ErrCommentPlanGone):
		http.Error(w, "The comment was not added: this plan no longer exists. Reload the page to see your plans.", http.StatusNotFound)
		return
	default:
		s.logger().Error().Str("path", r.URL.Path).Err(err).Msg("request failed")
		http.Error(w, "The comment was not added because of a server problem. Try again.", http.StatusInternalServerError)
		return
	}
	s.metrics.Inc("plan_comments_added")
	s.recordEvent(c.Sub, "plan_comment_added", p.ID, nil)
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	_ = json.NewEncoder(w).Encode(map[string]any{"comment": commentFor(*row, c.Sub, role, names)})
}

const commentMissing = "That comment does not exist in this plan. It may already have been deleted; reopen Comments to see the current list."

// loadComment reads the comment a request names, writing the refusal when
// there is none.
func (s *server) loadComment(w http.ResponseWriter, r *http.Request, p *db.PlanRow, raw, failed string) *db.CommentRow {
	id, err := strconv.ParseInt(raw, 10, 64)
	if err != nil {
		http.Error(w, commentMissing, http.StatusNotFound)
		return nil
	}
	row, err := s.db.PlanComment(p.ID, id)
	if err != nil {
		s.logger().Error().Str("path", r.URL.Path).Err(err).Msg("request failed")
		http.Error(w, failed, http.StatusInternalServerError)
		return nil
	}
	if row == nil {
		http.Error(w, commentMissing, http.StatusNotFound)
	}
	return row
}

func (s *server) changePlanComment(w http.ResponseWriter, r *http.Request, p *db.PlanRow, c auth.Claims, role, raw string) {
	const failed = "The comment was not changed because of a server problem. Try again."
	var in struct {
		Body     *string `json:"body"`
		Resolved *bool   `json:"resolved"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 32<<10)).Decode(&in); err != nil {
		http.Error(w, commentUnreadable(err, "The comment was not changed: the request could not be read. Try again.", "save"), http.StatusBadRequest)
		return
	}
	row := s.loadComment(w, r, p, raw, failed)
	if row == nil {
		return
	}
	now := time.Now().Unix()
	var changed *db.CommentRow
	var err error
	switch {
	case in.Body != nil && in.Resolved != nil:
		http.Error(w, "Change a comment's text or resolve it, one at a time. Nothing was changed.", http.StatusBadRequest)
		return
	case in.Body != nil:
		if !mayEditComment(row, c.Sub, role) {
			http.Error(w, fmt.Sprintf("Only its author, %s, can change a comment's text. You can add a comment of your own.", row.Author), http.StatusForbidden)
			return
		}
		body, problem := commentBody(*in.Body)
		if problem != "" {
			http.Error(w, problem, http.StatusBadRequest)
			return
		}
		changed, err = s.db.SetCommentBody(p.ID, row.ID, body, now)
	case in.Resolved != nil:
		if !mayResolveComment(row, c.Sub, role) {
			http.Error(w, fmt.Sprintf("A comment can be resolved or reopened by its author, a person with the edit role or the plan's owner. This one was written by %s; ask them, or the plan's owner, %s.", row.Author, p.Owner), http.StatusForbidden)
			return
		}
		changed, err = s.db.SetCommentResolved(p.ID, row.ID, *in.Resolved, c.Sub, now)
		if err == nil && changed != nil && *in.Resolved && row.ResolvedAt == 0 {
			s.metrics.Inc("plan_comments_resolved")
			s.recordEvent(c.Sub, "plan_comment_resolved", p.ID, nil)
		}
	default:
		http.Error(w, "There was nothing to change: send the comment's new text, or whether it is resolved.", http.StatusBadRequest)
		return
	}
	if err != nil {
		s.logger().Error().Str("path", r.URL.Path).Err(err).Msg("request failed")
		http.Error(w, failed, http.StatusInternalServerError)
		return
	}
	if changed == nil {
		http.Error(w, commentMissing, http.StatusNotFound)
		return
	}
	writeJSON(w, map[string]any{"comment": commentFor(*changed, c.Sub, role, planInitiativeNames(p))})
}

func (s *server) deletePlanComment(w http.ResponseWriter, r *http.Request, p *db.PlanRow, c auth.Claims, role, raw string) {
	const failed = "The comment was not deleted because of a server problem. Try again."
	row := s.loadComment(w, r, p, raw, failed)
	if row == nil {
		return
	}
	if !mayDeleteComment(row, c.Sub, role) {
		http.Error(w, fmt.Sprintf("Only its author, %s, or the plan's owner, %s, can delete a comment. You can resolve it instead if you have the edit role.", row.Author, p.Owner), http.StatusForbidden)
		return
	}
	ok, err := s.db.DeleteComment(p.ID, row.ID)
	if err != nil {
		s.logger().Error().Str("path", r.URL.Path).Err(err).Msg("request failed")
		http.Error(w, failed, http.StatusInternalServerError)
		return
	}
	if !ok {
		http.Error(w, commentMissing, http.StatusNotFound)
		return
	}
	s.metrics.Inc("plan_comments_deleted")
	s.recordEvent(c.Sub, "plan_comment_deleted", p.ID, nil)
	w.WriteHeader(http.StatusNoContent)
}
