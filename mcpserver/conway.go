package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"
)

const (
	// requestTimeout bounds one call to Conway (specs/038-assistant-tool-server.md:140).
	requestTimeout = 30 * time.Second
	// maxResponseBytes is the most one tool call returns (specs/038-assistant-tool-server.md:141).
	// A larger answer is refused, not cut: half a JSON document reads as a whole one.
	maxResponseBytes = 1 << 20
)

// conway is the HTTP client every tool shares. It holds the only copy of the
// token; nothing it returns, logs or wraps in an error contains it.
type conway struct {
	base    string
	token   string
	client  *http.Client
	maxBody int64
}

// newConway reads the two settings. It never fails: a missing setting is
// reported by ready() on each call, so the reason reaches the conversation
// instead of a start-up log nobody is watching (spec 038 Decision 4).
func newConway(getenv func(string) string) *conway {
	return &conway{
		base:  strings.TrimRight(strings.TrimSpace(getenv("CONWAY_URL")), "/"),
		token: strings.TrimSpace(getenv("CONWAY_TOKEN")),
		client: &http.Client{
			Timeout: requestTimeout,
			// A redirect on an API route means a sign-in page or a wrong address.
			// Following it would hand back HTML where JSON was expected.
			CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		},
		maxBody: maxResponseBytes,
	}
}

// refusal is a reason written for the person asking, shown to them as the
// tool's answer. It is a full sentence on purpose, which is why it is not an
// ordinary lower-case error string.
type refusal string

func (r refusal) Error() string { return string(r) }

func sayf(format string, args ...any) error { return refusal(fmt.Sprintf(format, args...)) }

// #nosec G101 -- a sentence telling the person where to create a token, not a credential.
const tokenHelp = "Create one in Conway from the account menu, under API tokens, and set it as CONWAY_TOKEN where this tool server is configured." //nolint:gosec // G101: help text, not a credential

// ready says why no request can be sent, or nil.
func (c *conway) ready() error {
	if c.base == "" {
		return sayf("%s", "CONWAY_URL is not set. Set it to your Conway address, for example https://conway.example.com, where this tool server is configured.")
	}
	u, err := url.Parse(c.base)
	if err != nil || u.Host == "" || (u.Scheme != "https" && u.Scheme != "http") {
		return sayf("CONWAY_URL is %q, which is not a web address. It should look like https://conway.example.com.", c.base)
	}
	if u.Scheme == "http" && !isLoopback(u.Hostname()) {
		return sayf("CONWAY_URL is %q. The access token is only sent over https, or over http to this machine. Change the address to https.", c.base)
	}
	if c.token == "" {
		return sayf("%s", "CONWAY_TOKEN is not set. "+tokenHelp)
	}
	return nil
}

func isLoopback(host string) bool {
	if strings.EqualFold(host, "localhost") {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

// call sends one request and returns Conway's JSON body. body nil sends none.
func (c *conway) call(ctx context.Context, method, path string, query url.Values, body any) ([]byte, error) {
	if err := c.ready(); err != nil {
		return nil, err
	}
	target := c.base + path
	if len(query) > 0 {
		target += "?" + query.Encode()
	}
	var payload io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return nil, sayf("the request could not be prepared: %v", err)
		}
		payload = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, target, payload)
	if err != nil {
		return nil, sayf("the request could not be prepared: %v", err)
	}
	req.Header.Set("Authorization", "Bearer "+c.token)
	req.Header.Set("Accept", "application/json")
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	res, err := c.client.Do(req)
	if err != nil {
		var timeout interface{ Timeout() bool }
		if errors.As(err, &timeout) && timeout.Timeout() {
			return nil, sayf("Conway at %s did not answer within %s. Try again; if it keeps happening the server may be down.", c.base, requestTimeout)
		}
		return nil, sayf("Conway at %s could not be reached: %s. Check CONWAY_URL and your network.", c.base, c.scrub(err.Error()))
	}
	defer res.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(res.Body, c.maxBody+1))
	if err != nil {
		return nil, sayf("Conway's answer could not be read: %s", c.scrub(err.Error()))
	}
	if res.StatusCode >= 300 {
		return nil, c.refusal(res.StatusCode, raw, path)
	}
	if int64(len(raw)) > c.maxBody {
		return nil, sayf("Conway's answer is larger than this tool returns in one call (%d KiB). Ask for less: a narrower tool, or without detail.", c.maxBody>>10)
	}
	if !json.Valid(raw) {
		return nil, sayf("%s answered, but not with Conway data. CONWAY_URL may point at something other than Conway, or at a sign-in page.", c.base)
	}
	// The answer is scrubbed too: a plan field that happened to hold the token
	// would otherwise carry it into the conversation.
	return []byte(c.scrub(string(raw))), nil
}

// refusal turns a non-2xx answer into words. Conway writes its reason as the
// plain-text body, so that text is the message (specs/038-assistant-tool-server.md:122).
func (c *conway) refusal(status int, raw []byte, path string) error {
	reason := strings.TrimSpace(string(raw))
	if status == http.StatusNotFound && strings.HasPrefix(path, knowledgePath) {
		return c.knowledgeNotFound(reason)
	}
	if len(reason) > 500 || strings.HasPrefix(reason, "<") {
		reason = "" // a page of HTML is not a reason
	}
	reason = c.scrub(reason)
	switch {
	case status >= 300 && status < 400:
		return sayf("Conway at %s redirected the request (HTTP %d). That usually means CONWAY_URL is not the Conway address itself.", c.base, status)
	case status == http.StatusUnauthorized:
		if reason == "" {
			reason = "the access token was not accepted"
		}
		return sayf("Conway refused the access token (HTTP 401): %s. %s", reason, tokenHelp)
	case status == http.StatusForbidden:
		if reason == "" || reason == "forbidden" {
			reason = "the token's owner may not open this"
		}
		return sayf("Conway refused the request (HTTP 403): %s.", strings.TrimSuffix(reason, "."))
	case status == http.StatusNotFound:
		if reason == "" {
			reason = "not found"
		}
		return sayf("Conway could not find it (HTTP 404): %s. Use list_plans for plan ids, list_history for history points and list_agreements for agreement ids.", strings.TrimSuffix(reason, "."))
	}
	if reason == "" {
		reason = http.StatusText(status)
	}
	return sayf("Conway could not answer (HTTP %d): %s", status, reason)
}

// knowledgePath is where Conway serves its purpose, glossary and guide.
const knowledgePath = "/api/knowledge"

// firstKnowledgeVersion is the first Conway release that serves knowledgePath.
// The tool server never has to ask an older Conway its version: the route
// being absent is the answer (specs/040-assistant-knowledge.md:227).
const firstKnowledgeVersion = "0.4.0"

// knowledgeNotFound words a 404 from the knowledge routes. A Conway from
// before them has no such route, so its file server answers with Go's stock
// "404 page not found", or a proxy answers in its own words. Conway's own 404
// starts with "Conway", names what was not found and the closest things that
// exist, and is passed on as it is.
func (c *conway) knowledgeNotFound(reason string) error {
	const hint = "define_term with no term lists every term, and about_conway lists the guide's sections."
	switch {
	case !strings.HasPrefix(reason, "Conway"):
		// Not Conway's wording: the route is absent, whatever answered instead.
		return sayf("This Conway does not offer its guide and definitions yet. They arrive in Conway %s; "+
			"ask whoever runs this Conway to upgrade. The plan tools still work.", firstKnowledgeVersion)
	case len(reason) > 500:
		return sayf("Conway could not find it (HTTP 404). %s", hint)
	}
	return sayf("%s %s", c.scrub(strings.TrimSuffix(reason, ".")+"."), hint)
}

// scrub removes the token from text that is about to leave the program. No
// path here is known to carry it; this is the guarantee, not a hope
// (specs/038-assistant-tool-server.md:123).
func (c *conway) scrub(s string) string {
	if c.token == "" {
		return s
	}
	return strings.ReplaceAll(s, c.token, "[redacted]")
}
