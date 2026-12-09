package main

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"conway/server/auth"
	"conway/server/db"
)

const (
	apiTokenMaxDays = 90
	apiTokenMaxLive = 20
	apiTokenMaxName = 60
)

// apiTokenComputes lists the plan routes that take a POST and save nothing:
// they compute an answer from the request and the stored plan
// (specs/037-api-access-tokens.md:255).
var apiTokenComputes = regexp.MustCompile(`^/api/plan/[^/]+/(` +
	`schedule|schedule/remedies|schedule/remedies/preview|simulate|forecast|assistant|` +
	`initiatives/impact|initiatives/preview|history/compare|baseline/[^/]+/compare|baseline/[^/]+/compare-to/[^/]+)$`)

// apiTokenSeedsOnRead matches the one plan GET that saves: reading a plan's
// sites seeds them from the roster and stores the result, moving the plan's
// updated time. A read-only token is refused there.
var apiTokenSeedsOnRead = regexp.MustCompile(`^/api/plan/[^/]+/sites$`)

// apiTokenReads lists what a token may GET: who it belongs to, plans, and
// Conway's own guide and glossary (specs/040-assistant-knowledge.md:165).
// It is a list and not "any GET" because a GET is only as safe as its
// handler: the game routes create and change games without checking the
// method, so a method test alone let a read-only token write.
func apiTokenReads(path string) bool {
	if path == "/api/me" || path == "/api/plan" || path == "/api/knowledge" || strings.HasPrefix(path, "/api/knowledge/") {
		return true
	}
	return strings.HasPrefix(path, "/api/plan/") && !apiTokenSeedsOnRead.MatchString(path)
}

// apiTokenMayCall reports whether an access token may make this request. A
// token is served on the reads and the computing routes above and refused
// everywhere else, so a new route is closed to tokens until someone lists it.
func apiTokenMayCall(method, path string) bool {
	switch method {
	case http.MethodGet, http.MethodHead:
		return apiTokenReads(path)
	case http.MethodPost:
		return apiTokenComputes.MatchString(path)
	}
	return false
}

// apiTokenClaims authorises a request that presents an access token. It
// returns the owner's claims, or the status and the reason for refusing
// (specs/037-api-access-tokens.md:139).
func (s *server) apiTokenClaims(token string, r *http.Request) (auth.Claims, int, string) {
	none := auth.Claims{}
	if s.db == nil || s.store == nil {
		return none, http.StatusUnauthorized, "access tokens are not available on this server"
	}
	row, err := s.db.FindAPITokenByHash(auth.HashAPIToken(token))
	if err != nil {
		s.logger().Error().Str("path", r.URL.Path).Err(err).Msg("access token lookup failed")
		return none, http.StatusInternalServerError, "the access token could not be checked"
	}
	now := time.Now().Unix()
	switch {
	case row == nil:
		return none, http.StatusUnauthorized, "access token not recognised"
	case row.RevokedAt != 0:
		return none, http.StatusUnauthorized, "access token revoked"
	case now >= row.ExpiresAt:
		return none, http.StatusUnauthorized, "access token expired"
	}
	// Roles are read from the account now, never from the token, so a token
	// can do no more than its owner can at this moment.
	s.mu.Lock()
	u := s.store.Users[row.Owner]
	var roles []string
	live := u != nil && !s.store.Expired(u)
	if live {
		roles = append(roles, u.Roles...)
	}
	s.mu.Unlock()
	if !live {
		return none, http.StatusUnauthorized, "the account this access token belongs to has ended"
	}
	if !apiTokenMayCall(r.Method, r.URL.Path) {
		if strings.HasPrefix(r.URL.Path, "/api/tokens") {
			return none, http.StatusForbidden, "access tokens are managed from a browser session, not with an access token"
		}
		if (r.Method == http.MethodGet || r.Method == http.MethodHead) && !apiTokenSeedsOnRead.MatchString(r.URL.Path) {
			return none, http.StatusForbidden, "access tokens can read their identity, plans, and Conway's guide and glossary only: this part of Conway needs a browser session"
		}
		return none, http.StatusForbidden, "access tokens are read-only: this request would change saved data"
	}
	if err := s.db.TouchAPIToken(row.ID, now); err != nil {
		s.logger().Warn().Err(err).Msg("access token last use not recorded")
	}
	return auth.Claims{Sub: row.Owner, Roles: roles, Exp: row.ExpiresAt, APIToken: true}, 0, ""
}

// handleTokens lists the caller's access tokens and creates one
// (specs/037-api-access-tokens.md:136).
func (s *server) handleTokens(w http.ResponseWriter, r *http.Request, c auth.Claims) {
	if !s.tokensAvailable(w, c) {
		return
	}
	switch r.Method {
	case http.MethodGet:
		owner := c.Sub
		if r.URL.Query().Get("all") == "1" && c.Has("admin") {
			owner = ""
		}
		rows, err := s.db.ListAPITokens(owner)
		if err != nil {
			s.logger().Error().Str("path", r.URL.Path).Err(err).Msg("request failed")
			http.Error(w, "The access tokens could not be read.", http.StatusInternalServerError)
			return
		}
		if owner != "" {
			for i := range rows {
				rows[i].Owner = "" // the caller's own; the name adds nothing
			}
		}
		writeJSON(w, map[string]any{"tokens": rows, "maxDays": apiTokenMaxDays})
	case http.MethodPost:
		s.createToken(w, r, c)
	default:
		methodNotAllowed(w, r)
	}
}

func (s *server) createToken(w http.ResponseWriter, r *http.Request, c auth.Claims) {
	var body struct {
		Name          string `json:"name"`
		ExpiresInDays int    `json:"expiresInDays"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 4<<10)).Decode(&body); err != nil {
		http.Error(w, "could not read the token request: "+err.Error(), http.StatusBadRequest)
		return
	}
	name := strings.TrimSpace(body.Name)
	if name == "" || utf8.RuneCountInString(name) > apiTokenMaxName {
		http.Error(w, "Give the token a name of 1 to "+strconv.Itoa(apiTokenMaxName)+" characters, such as the program that will use it.", http.StatusBadRequest)
		return
	}
	if body.ExpiresInDays < 1 || body.ExpiresInDays > apiTokenMaxDays {
		http.Error(w, "Choose an expiry of 1 to "+strconv.Itoa(apiTokenMaxDays)+" days.", http.StatusBadRequest)
		return
	}
	now := time.Now().Unix()
	token, prefix, hash := auth.NewAPIToken()
	row := db.APITokenRow{Owner: c.Sub, Name: name, Prefix: prefix, Hash: hash, CreatedAt: now, ExpiresAt: now + int64(body.ExpiresInDays)*86400}
	// The limit and the insert are one step in the database, so two requests
	// at once cannot both pass the count (specs/037-api-access-tokens.md:147).
	id, err := s.db.CreateAPIToken(row, apiTokenMaxLive)
	if errors.Is(err, db.ErrAPITokenLimit) {
		http.Error(w, "You have "+strconv.Itoa(apiTokenMaxLive)+" access tokens, the most allowed. Revoke one you no longer use first.", http.StatusConflict)
		return
	}
	if errors.Is(err, db.ErrAPITokenName) {
		http.Error(w, "You already have an access token named "+strconv.Quote(name)+". Choose another name or revoke that one first.", http.StatusConflict)
		return
	}
	if err != nil {
		s.logger().Error().Str("path", r.URL.Path).Err(err).Msg("request failed")
		http.Error(w, "The access token could not be created.", http.StatusInternalServerError)
		return
	}
	s.recordEvent(c.Sub, "api_token_created", "", map[string]any{"id": id, "days": body.ExpiresInDays})
	w.Header().Set("Cache-Control", "no-store")
	// The only response that ever carries the token (spec 037 FR-002).
	writeJSON(w, map[string]any{"token": token, "id": id, "name": name, "prefix": prefix, "expiresAt": row.ExpiresAt})
}

// handleTokenItem revokes one access token: the caller's own, or any for an
// administrator (specs/037-api-access-tokens.md:144).
func (s *server) handleTokenItem(w http.ResponseWriter, r *http.Request, c auth.Claims) {
	if !s.tokensAvailable(w, c) {
		return
	}
	if r.Method != http.MethodDelete {
		methodNotAllowed(w, r)
		return
	}
	id, err := strconv.ParseInt(strings.TrimPrefix(r.URL.Path, "/api/tokens/"), 10, 64)
	if err != nil {
		http.Error(w, "no such access token", http.StatusNotFound)
		return
	}
	row, err := s.db.GetAPIToken(id)
	if err != nil {
		s.logger().Error().Str("path", r.URL.Path).Err(err).Msg("request failed")
		http.Error(w, "The access token could not be revoked.", http.StatusInternalServerError)
		return
	}
	// Someone else's token answers as a missing one, so ids cannot be probed.
	if row == nil || row.RevokedAt != 0 || (row.Owner != c.Sub && !c.Has("admin")) {
		http.Error(w, "no such access token", http.StatusNotFound)
		return
	}
	if _, err := s.db.RevokeAPIToken(id, c.Sub, time.Now().Unix()); err != nil {
		s.logger().Error().Str("path", r.URL.Path).Err(err).Msg("request failed")
		http.Error(w, "The access token could not be revoked.", http.StatusInternalServerError)
		return
	}
	s.recordEvent(c.Sub, "api_token_revoked", "", map[string]any{"id": id, "owner": row.Owner})
	writeJSON(w, map[string]any{"ok": true})
}

// tokensAvailable refuses token management without a database, with an
// access token, or for a game join token (spec 037 FR-008, FR-015).
func (s *server) tokensAvailable(w http.ResponseWriter, c auth.Claims) bool {
	switch {
	case s.db == nil:
		http.Error(w, "Access tokens need the database backend.", http.StatusServiceUnavailable)
	case c.APIToken:
		http.Error(w, "access tokens are managed from a browser session, not with an access token", http.StatusForbidden)
	case c.GameID != "":
		http.Error(w, "forbidden", http.StatusForbidden)
	default:
		return true
	}
	return false
}
