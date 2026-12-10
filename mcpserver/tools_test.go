package main

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

// #nosec G101 -- a made-up value the specs look for in output, not a credential.
const testToken = "cwy_test-token-that-must-never-be-echoed" //nolint:gosec // G101: made-up test value

// seen is one request the stand-in Conway received.
type seen struct {
	Method, Path, Query, Auth, Body string
}

// fakeConway stands in for the HTTP API. It records every request and answers
// from a table keyed by "METHOD path".
type fakeConway struct {
	mu      sync.Mutex
	seen    []seen
	answers map[string]func(http.ResponseWriter, *http.Request)
	srv     *httptest.Server
}

func newFakeConway() *fakeConway {
	f := &fakeConway{answers: map[string]func(http.ResponseWriter, *http.Request){}}
	f.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		f.mu.Lock()
		f.seen = append(f.seen, seen{r.Method, r.URL.Path, r.URL.RawQuery, r.Header.Get("Authorization"), string(body)})
		answer := f.answers[r.Method+" "+r.URL.Path]
		f.mu.Unlock()
		if answer == nil {
			http.Error(w, "plan not found", http.StatusNotFound)
			return
		}
		answer(w, r)
	}))
	return f
}

func (f *fakeConway) json(route, body string) {
	f.answers[route] = func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, body)
	}
}

func (f *fakeConway) refuse(route string, status int, reason string) {
	f.answers[route] = func(w http.ResponseWriter, _ *http.Request) { http.Error(w, reason, status) }
}

func (f *fakeConway) requests() []seen {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]seen(nil), f.seen...)
}

// connect runs the tool server on an in-memory transport and returns a client
// session, the way an assistant host would hold one.
func connect(c *conway) *mcp.ClientSession {
	ctx := context.Background()
	serverSide, clientSide := mcp.NewInMemoryTransports()
	_, err := newServer(c, "test").Connect(ctx, serverSide, nil)
	Expect(err).NotTo(HaveOccurred())
	session, err := mcp.NewClient(&mcp.Implementation{Name: "spec", Version: "1"}, nil).Connect(ctx, clientSide, nil)
	Expect(err).NotTo(HaveOccurred())
	DeferCleanup(session.Close)
	return session
}

// call runs one tool and returns its text and whether it was an error result.
func call(session *mcp.ClientSession, name string, args map[string]any) (string, bool) {
	res, err := session.CallTool(context.Background(), &mcp.CallToolParams{Name: name, Arguments: args})
	Expect(err).NotTo(HaveOccurred(), "a tool failure must be an error result, not a protocol error")
	Expect(res.Content).NotTo(BeEmpty())
	text, ok := res.Content[0].(*mcp.TextContent)
	Expect(ok).To(BeTrue())
	return text.Text, res.IsError
}

func env(values map[string]string) func(string) string {
	return func(k string) string { return values[k] }
}

var _ = Describe("the assistant tool server", func() {
	var (
		fake    *fakeConway
		session *mcp.ClientSession
	)

	BeforeEach(func() {
		fake = newFakeConway()
		DeferCleanup(fake.srv.Close)
		session = connect(newConway(env(map[string]string{"CONWAY_URL": fake.srv.URL + "/", "CONWAY_TOKEN": testToken})))
	})

	Describe("the tool list", func() {
		It("offers exactly the specified tools, each advertised read-only", func() {
			list, err := session.ListTools(context.Background(), nil)
			Expect(err).NotTo(HaveOccurred())
			var names []string
			for _, t := range list.Tools {
				names = append(names, t.Name)
				Expect(t.Annotations).NotTo(BeNil(), t.Name)
				Expect(t.Annotations.ReadOnlyHint).To(BeTrue(), t.Name)
				Expect(t.Description).NotTo(BeEmpty(), t.Name)
			}
			Expect(names).To(ConsistOf("whoami", "list_plans", "get_plan", "get_schedule", "ask_plan",
				"what_if", "list_history", "compare_history", "list_agreements", "compare_to_agreement", "get_plan_score",
				"about_conway", "define_term", "search_guide", "read_guide"))
		})

		It("takes no token argument on any tool", func() {
			list, err := session.ListTools(context.Background(), nil)
			Expect(err).NotTo(HaveOccurred())
			for _, t := range list.Tools {
				schema, err := json.Marshal(t.InputSchema)
				Expect(err).NotTo(HaveOccurred())
				Expect(strings.ToLower(string(schema))).NotTo(ContainSubstring("token"), t.Name)
			}
		})
	})

	Describe("reading", func() {
		It("lists plans as the token's owner", func() {
			fake.json("GET /api/plan", `[{"id":"p1","name":"Atlas H1"}]`)
			text, isErr := call(session, "list_plans", nil)
			Expect(isErr).To(BeFalse())
			Expect(text).To(MatchJSON(`[{"id":"p1","name":"Atlas H1"}]`))
			Expect(fake.requests()).To(ConsistOf(seen{Method: "GET", Path: "/api/plan", Auth: "Bearer " + testToken}))
		})

		It("identifies the owner", func() {
			fake.json("GET /api/me", `{"username":"dana","roles":["manager"]}`)
			text, isErr := call(session, "whoami", nil)
			Expect(isErr).To(BeFalse())
			Expect(text).To(ContainSubstring("dana"))
		})

		It("reads a plan by id", func() {
			fake.json("GET /api/plan/p1", `{"id":"p1","teams":[]}`)
			text, isErr := call(session, "get_plan", map[string]any{"plan": "p1"})
			Expect(isErr).To(BeFalse())
			Expect(text).To(MatchJSON(`{"id":"p1","teams":[]}`))
		})

		It("computes the schedule from the saved plan and leaves the grid out", func() {
			fake.json("POST /api/plan/p1/schedule",
				`{"initiatives":[{"name":"Beacon"}],"warnings":["w"],"podWeeks":[1,2],"rulesTried":[3],"wipModels":[4]}`)
			text, isErr := call(session, "get_schedule", map[string]any{"plan": "p1"})
			Expect(isErr).To(BeFalse())
			Expect(text).To(MatchJSON(`{"initiatives":[{"name":"Beacon"}],"warnings":["w"]}`))
			Expect(fake.requests()[0].Body).To(MatchJSON(`{}`), "an empty body schedules what is saved")
		})

		// specs/039-plan-score.md FR-019
		It("reads the plan score with its reasons, and nothing else of the schedule", func() {
			fake.json("POST /api/plan/p1/schedule",
				`{"initiatives":[{"name":"Beacon"}],"score":{"value":42,"word":"At risk","teams":[{"team":"Atlas","reason":"60 weeks asked of 23.4 available."}]}}`)
			text, isErr := call(session, "get_plan_score", map[string]any{"plan": "p1"})
			Expect(isErr).To(BeFalse())
			Expect(text).To(MatchJSON(`{"value":42,"word":"At risk","teams":[{"team":"Atlas","reason":"60 weeks asked of 23.4 available."}]}`))
			Expect(fake.requests()[0].Body).To(MatchJSON(`{}`), "an empty body scores what is saved")
			Expect(fake.requests()[0].Query).To(Equal("only=score"), "a large plan's schedule would exceed the answer size limit")
		})

		It("says so when this Conway does not compute a score", func() {
			fake.json("POST /api/plan/p1/schedule", `{"initiatives":[]}`)
			text, isErr := call(session, "get_plan_score", map[string]any{"plan": "p1"})
			Expect(isErr).To(BeTrue())
			Expect(text).To(ContainSubstring("This Conway does not compute a plan score yet; it needs a newer version."))
		})

		It("leaves the score's detail out of the schedule, where it has its own tool", func() {
			fake.json("POST /api/plan/p1/schedule", `{"initiatives":[],"score":{"value":42}}`)
			text, _ := call(session, "get_schedule", map[string]any{"plan": "p1"})
			Expect(text).To(MatchJSON(`{"initiatives":[]}`))
		})

		It("passes a what-if's score movement through", func() {
			fake.json("POST /api/plan/p1/simulate", `{"before":{},"after":{},"scoreMovement":{"summary":"Plan score 50 → 62 (+12)."}}`)
			text, isErr := call(session, "what_if", map[string]any{"plan": "p1",
				"levers": []any{map[string]any{"type": "addCapacity", "pod": "Atlas", "n": 1}}})
			Expect(isErr).To(BeFalse())
			Expect(text).To(ContainSubstring(`"summary":"Plan score 50 → 62 (+12)."`))
		})

		It("returns the grid when detail is asked for", func() {
			fake.json("POST /api/plan/p1/schedule", `{"initiatives":[],"podWeeks":[1,2],"wipModels":[4]}`)
			text, _ := call(session, "get_schedule", map[string]any{"plan": "p1", "detail": true})
			Expect(text).To(MatchJSON(`{"initiatives":[],"podWeeks":[1,2],"wipModels":[4]}`))
			Expect(fake.requests()[0].Body).To(MatchJSON(`{"wipModels":true}`), "the model comparison is computed only on request")
		})

		It("asks a guided question without ever allowing an external model", func() {
			fake.json("POST /api/plan/p1/assistant", `{"task":"changes","summary":"nothing moved"}`)
			text, isErr := call(session, "ask_plan", map[string]any{"plan": "p1", "task": "changes", "team": "Atlas"})
			Expect(isErr).To(BeFalse())
			Expect(text).To(ContainSubstring("nothing moved"))
			var sent map[string]any
			Expect(json.Unmarshal([]byte(fake.requests()[0].Body), &sent)).To(Succeed())
			Expect(sent).To(HaveKeyWithValue("task", "changes"))
			Expect(sent).To(HaveKeyWithValue("team", "Atlas"))
			Expect(sent).NotTo(HaveKey("allowExternal"))
			Expect(sent).NotTo(HaveKey("question"))
		})

		It("asks for the weekly review as a manual review", func() {
			fake.json("POST /api/plan/p1/assistant", `{"task":"review"}`)
			_, isErr := call(session, "ask_plan", map[string]any{"plan": "p1", "task": "review", "reviewDate": "2026-09-14"})
			Expect(isErr).To(BeFalse())
			var sent map[string]any
			Expect(json.Unmarshal([]byte(fake.requests()[0].Body), &sent)).To(Succeed())
			Expect(sent).To(HaveKeyWithValue("snapshotId", "manual"))
			Expect(sent).To(HaveKeyWithValue("reviewDate", "2026-09-14"))
			Expect(sent).To(HaveKeyWithValue("timezone", "UTC"))
		})

		It("fills in today and a usable time zone when the review is asked for without them", func() {
			fake.json("POST /api/plan/p1/assistant", `{"task":"review"}`)
			call(session, "ask_plan", map[string]any{"plan": "p1", "task": "review", "timezone": "Not/AZone"})
			var sent map[string]string
			Expect(json.Unmarshal([]byte(fake.requests()[0].Body), &sent)).To(Succeed())
			Expect(sent["reviewDate"]).To(MatchRegexp(`^\d{4}-\d{2}-\d{2}$`))
			Expect(sent["timezone"]).To(Equal("UTC"))
		})

		It("refuses a free-text task before sending anything", func() {
			text, isErr := call(session, "ask_plan", map[string]any{"plan": "p1", "task": "question"})
			Expect(isErr).To(BeTrue())
			Expect(text).To(ContainSubstring("task must be schedule, changes or review"))
			Expect(fake.requests()).To(BeEmpty())
		})

		It("runs a what-if with the levers given", func() {
			fake.json("POST /api/plan/p1/simulate", `{"before":{},"after":{}}`)
			_, isErr := call(session, "what_if", map[string]any{"plan": "p1",
				"levers": []any{map[string]any{"type": "addCapacity", "pod": "Atlas", "n": 1}}})
			Expect(isErr).To(BeFalse())
			Expect(fake.requests()[0].Body).To(MatchJSON(`{"levers":[{"type":"addCapacity","pod":"Atlas","n":1}]}`))
		})

		It("refuses a what-if with nothing to try", func() {
			text, isErr := call(session, "what_if", map[string]any{"plan": "p1", "levers": []any{}})
			Expect(isErr).To(BeTrue())
			Expect(text).To(ContainSubstring("levers is empty"))
			Expect(fake.requests()).To(BeEmpty())
		})

		// specs/041-named-plan-versions.md:193
		It("says that history includes named versions, which it cannot save or delete", func() {
			list, err := session.ListTools(context.Background(), nil)
			Expect(err).NotTo(HaveOccurred())
			for _, t := range list.Tools {
				Expect(t.Name).NotTo(ContainSubstring("version"), "no tool saves or deletes a version")
				if t.Name == "list_history" {
					Expect(t.Description).To(And(ContainSubstring("named versions"), ContainSubstring("cannot be saved or deleted from here")))
				}
			}
			fake.json("GET /api/plan/p1/history", `{"points":[{"ref":"version:7","kind":"version","name":"Option A","at":5,"savedBy":"manager"}]}`)
			fake.json("GET /api/plan/p1/history/compare", `{"changes":[]}`)
			text, isErr := call(session, "list_history", map[string]any{"plan": "p1"})
			Expect(isErr).To(BeFalse())
			Expect(text).To(And(ContainSubstring(`"kind":"version"`), ContainSubstring("Option A"), ContainSubstring("version:7")))
			_, isErr = call(session, "compare_history", map[string]any{"plan": "p1", "from": "version:7", "to": "working"})
			Expect(isErr).To(BeFalse())
			Expect(fake.requests()[1].Query).To(Equal("from=version%3A7&to=working"))
		})

		It("lists and compares history points", func() {
			fake.json("GET /api/plan/p1/history", `{"points":[{"ref":"working"}]}`)
			fake.json("GET /api/plan/p1/history/compare", `{"changes":[]}`)
			_, isErr := call(session, "list_history", map[string]any{"plan": "p1"})
			Expect(isErr).To(BeFalse())
			_, isErr = call(session, "compare_history", map[string]any{"plan": "p1", "from": "agreement:b 1", "to": "working"})
			Expect(isErr).To(BeFalse())
			Expect(fake.requests()[1].Query).To(Equal("from=agreement%3Ab+1&to=working"))
		})

		It("lists agreements and compares the plan to one", func() {
			fake.json("GET /api/plan/p1/baseline", `[{"id":"b1","name":"Q1 agreement"}]`)
			fake.json("POST /api/plan/p1/baseline/b1/compare", `{"moved":[]}`)
			_, isErr := call(session, "list_agreements", map[string]any{"plan": "p1"})
			Expect(isErr).To(BeFalse())
			_, isErr = call(session, "compare_to_agreement", map[string]any{"plan": "p1", "agreement": "b1"})
			Expect(isErr).To(BeFalse())
			Expect(fake.requests()[1].Body).To(MatchJSON(`{}`))
		})
	})

	// specs/040-assistant-knowledge.md:166: the assistant reads what Conway is
	// for, its terms and its guide from the Conway it is connected to.
	Describe("knowing Conway", func() {
		It("tells the assistant to look a term up before explaining it", func() {
			Expect(session.InitializeResult().Instructions).To(And(
				ContainSubstring("define_term"), ContainSubstring("search_guide"), ContainSubstring("about_conway")))
		})

		It("reads what Conway is for, with its version and guide sections", func() {
			fake.json("GET /api/knowledge", `{"purpose":"Plans what teams can deliver.","version":"0.4.0","sections":[{"id":"plan-score","title":"Plan score"}]}`)
			text, isErr := call(session, "about_conway", nil)
			Expect(isErr).To(BeFalse())
			Expect(text).To(MatchJSON(`{"purpose":"Plans what teams can deliver.","version":"0.4.0","sections":[{"id":"plan-score","title":"Plan score"}]}`))
			Expect(fake.requests()).To(ConsistOf(seen{Method: "GET", Path: "/api/knowledge", Auth: "Bearer " + testToken}))
		})

		It("looks a term up as it was asked", func() {
			fake.json("GET /api/knowledge/glossary", `{"version":"0.4.0","entry":{"id":"commit","label":"Buffered finish"}}`)
			text, isErr := call(session, "define_term", map[string]any{"term": " commit week "})
			Expect(isErr).To(BeFalse())
			Expect(text).To(ContainSubstring("Buffered finish"))
			Expect(fake.requests()).To(ConsistOf(seen{Method: "GET", Path: "/api/knowledge/glossary", Query: "term=commit+week", Auth: "Bearer " + testToken}))
		})

		It("lists every term when none is named", func() {
			fake.json("GET /api/knowledge/glossary", `{"version":"0.4.0","terms":[]}`)
			_, isErr := call(session, "define_term", nil)
			Expect(isErr).To(BeFalse())
			Expect(fake.requests()).To(ConsistOf(seen{Method: "GET", Path: "/api/knowledge/glossary", Auth: "Bearer " + testToken}))
		})

		It("searches the guide", func() {
			fake.json("GET /api/knowledge/guide", `{"version":"0.4.0","matches":[{"id":"plan-network","title":"Plan Dependencies"}]}`)
			text, isErr := call(session, "search_guide", map[string]any{"query": "ring colour"})
			Expect(isErr).To(BeFalse())
			Expect(text).To(ContainSubstring("plan-network"))
			Expect(fake.requests()).To(ConsistOf(seen{Method: "GET", Path: "/api/knowledge/guide", Query: "q=ring+colour", Auth: "Bearer " + testToken}))
		})

		It("refuses an empty search before sending anything", func() {
			text, isErr := call(session, "search_guide", map[string]any{"query": "  "})
			Expect(isErr).To(BeTrue())
			Expect(text).To(ContainSubstring("query is empty"))
			Expect(text).To(ContainSubstring("about_conway"))
			Expect(fake.requests()).To(BeEmpty())
		})

		It("reads one guide section", func() {
			fake.json("GET /api/knowledge/guide/plan-score", `{"id":"plan-score","title":"Plan score","text":"Every plan has a score.","version":"0.4.0"}`)
			text, isErr := call(session, "read_guide", map[string]any{"section": "plan-score"})
			Expect(isErr).To(BeFalse())
			Expect(text).To(ContainSubstring("Every plan has a score."))
		})

		It("refuses a section name that could not be one, before sending anything", func() {
			text, isErr := call(session, "read_guide", map[string]any{"section": "../plan"})
			Expect(isErr).To(BeTrue())
			Expect(text).To(ContainSubstring("not an id"))
			Expect(text).To(ContainSubstring("about_conway"))
			Expect(fake.requests()).To(BeEmpty())
		})

		It("passes on Conway's own answer for an unknown term, without pointing at plans", func() {
			fake.refuse("GET /api/knowledge/glossary", 404, `Conway's glossary has no term "utilizaton". Closest: Load ρ (rho).`)
			text, isErr := call(session, "define_term", map[string]any{"term": "utilizaton"})
			Expect(isErr).To(BeTrue())
			Expect(text).To(ContainSubstring(`Conway's glossary has no term "utilizaton". Closest: Load ρ (rho).`))
			Expect(text).To(ContainSubstring("define_term with no term lists every term"))
			Expect(text).NotTo(ContainSubstring("list_plans"))
		})

		It("passes on Conway's own answer for an unknown section", func() {
			fake.refuse("GET /api/knowledge/guide/plan-scores", 404, `Conway's guide has no section "plan-scores". Closest: Plan score (plan-score).`)
			text, isErr := call(session, "read_guide", map[string]any{"section": "plan-scores"})
			Expect(isErr).To(BeTrue())
			Expect(text).To(ContainSubstring("Closest: Plan score (plan-score)."))
			Expect(text).NotTo(ContainSubstring("list_plans"))
		})

		DescribeTable("says which release brings the guide when this Conway is older",
			func(tool string, args map[string]any, route string) {
				fake.refuse(route, 404, "404 page not found")
				text, isErr := call(session, tool, args)
				Expect(isErr).To(BeTrue())
				Expect(text).To(Equal("This Conway does not offer its guide and definitions yet. They arrive in Conway 0.3.3; ask whoever runs this Conway to upgrade. The plan tools still work."))
			},
			Entry("about_conway", "about_conway", nil, "GET /api/knowledge"),
			Entry("define_term", "define_term", map[string]any{"term": "load"}, "GET /api/knowledge/glossary"),
			Entry("search_guide", "search_guide", map[string]any{"query": "load"}, "GET /api/knowledge/guide"),
			Entry("read_guide", "read_guide", map[string]any{"section": "plan-score"}, "GET /api/knowledge/guide/plan-score"))

		It("does not pass on a not-found that is not Conway's own wording", func() {
			fake.refuse("GET /api/knowledge", 404, "default backend - 404")
			text, _ := call(session, "about_conway", nil)
			Expect(text).To(ContainSubstring("does not offer its guide and definitions yet"))
			Expect(text).NotTo(ContainSubstring("default backend"))
		})

		It("does not call a current Conway older because its answer was long", func() {
			fake.refuse("GET /api/knowledge/glossary", 404, "Conway's glossary has no term "+strings.Repeat("x", 600))
			text, isErr := call(session, "define_term", map[string]any{"term": "x"})
			Expect(isErr).To(BeTrue())
			Expect(text).NotTo(ContainSubstring("does not offer its guide"))
			Expect(text).To(ContainSubstring("Conway could not find it (HTTP 404)"))
			Expect(text).To(ContainSubstring("define_term with no term lists every term"))
		})

		It("keeps the token out of a not-found answer", func() {
			fake.refuse("GET /api/knowledge/glossary", 404, "Conway's glossary has no term \""+testToken+"\".")
			text, _ := call(session, "define_term", map[string]any{"term": "x"})
			Expect(text).NotTo(ContainSubstring(testToken))
		})

		It("passes on the reason when Conway cannot read its guide", func() {
			fake.refuse("GET /api/knowledge", 503, "Conway could not read its guide and glossary on this server, so it cannot answer.")
			text, isErr := call(session, "about_conway", nil)
			Expect(isErr).To(BeTrue())
			Expect(text).To(ContainSubstring("HTTP 503"))
			Expect(text).To(ContainSubstring("could not read its guide and glossary"))
		})
	})

	Describe("never saving", func() {
		// AC 2.1: every request any tool can send is a GET, or a POST to a route
		// that computes and discards. This list is the tool server's whole reach.
		It("sends only reading and computing requests across every tool", func() {
			for route := range map[string]bool{"GET /api/me": true, "GET /api/plan": true, "GET /api/plan/p1": true,
				"POST /api/plan/p1/schedule": true, "POST /api/plan/p1/assistant": true, "POST /api/plan/p1/simulate": true,
				"GET /api/plan/p1/history": true, "GET /api/plan/p1/history/compare": true, "GET /api/plan/p1/baseline": true,
				"POST /api/plan/p1/baseline/b1/compare": true, "GET /api/knowledge": true, "GET /api/knowledge/glossary": true,
				"GET /api/knowledge/guide": true, "GET /api/knowledge/guide/plan-score": true} {
				fake.json(route, `{}`)
			}
			call(session, "whoami", nil)
			call(session, "list_plans", nil)
			call(session, "get_plan", map[string]any{"plan": "p1"})
			call(session, "get_schedule", map[string]any{"plan": "p1"})
			call(session, "get_plan_score", map[string]any{"plan": "p1"})
			call(session, "ask_plan", map[string]any{"plan": "p1", "task": "review"})
			call(session, "what_if", map[string]any{"plan": "p1", "levers": []any{map[string]any{"type": "defer", "initiative": "Beacon"}}})
			call(session, "list_history", map[string]any{"plan": "p1"})
			call(session, "compare_history", map[string]any{"plan": "p1", "from": "a", "to": "b"})
			call(session, "list_agreements", map[string]any{"plan": "p1"})
			call(session, "compare_to_agreement", map[string]any{"plan": "p1", "agreement": "b1"})
			call(session, "about_conway", nil)
			call(session, "define_term", map[string]any{"term": "load"})
			call(session, "search_guide", map[string]any{"query": "ring colour"})
			call(session, "read_guide", map[string]any{"section": "plan-score"})

			computes := []string{"/schedule", "/assistant", "/simulate", "/compare"}
			got := fake.requests()
			Expect(got).To(HaveLen(15))
			for _, r := range got {
				if r.Method == http.MethodGet {
					continue
				}
				Expect(r.Method).To(Equal(http.MethodPost), r.Path)
				Expect(computes).To(ContainElement(WithTransform(func(s string) bool { return strings.HasSuffix(r.Path, s) }, BeTrue())), r.Path)
			}
		})
	})

	Describe("saying why", func() {
		It("passes on Conway's reason for refusing a token and says where to get one", func() {
			fake.refuse("GET /api/plan", http.StatusUnauthorized, "access token expired")
			text, isErr := call(session, "list_plans", nil)
			Expect(isErr).To(BeTrue())
			Expect(text).To(ContainSubstring("HTTP 401"))
			Expect(text).To(ContainSubstring("access token expired"))
			Expect(text).To(ContainSubstring("API tokens"))
		})

		It("explains a plan the owner cannot open", func() {
			fake.refuse("GET /api/plan/p9", http.StatusForbidden, "forbidden")
			text, isErr := call(session, "get_plan", map[string]any{"plan": "p9"})
			Expect(isErr).To(BeTrue())
			Expect(text).To(ContainSubstring("HTTP 403"))
			Expect(text).To(ContainSubstring("may not open this"))
		})

		It("points at the listing tools when something is not found", func() {
			text, isErr := call(session, "get_plan", map[string]any{"plan": "missing"})
			Expect(isErr).To(BeTrue())
			Expect(text).To(ContainSubstring("HTTP 404"))
			Expect(text).To(ContainSubstring("plan not found"))
			Expect(text).To(ContainSubstring("list_plans"))
		})

		It("passes on any other refusal with its status", func() {
			fake.refuse("POST /api/plan/p1/schedule", http.StatusBadRequest, "two initiatives are both named Beacon")
			text, isErr := call(session, "get_schedule", map[string]any{"plan": "p1"})
			Expect(isErr).To(BeTrue())
			Expect(text).To(ContainSubstring("HTTP 400"))
			Expect(text).To(ContainSubstring("two initiatives are both named Beacon"))
		})

		It("refuses an id that could not be one, before sending anything", func() {
			for _, bad := range []string{"", "  ", "a/b", "..", "p1?x=1"} {
				text, isErr := call(session, "get_plan", map[string]any{"plan": bad})
				Expect(isErr).To(BeTrue(), bad)
				Expect(text).To(ContainSubstring("list_plans"), bad)
			}
			Expect(fake.requests()).To(BeEmpty())
		})

		It("says the address is wrong when the answer is not Conway data", func() {
			fake.answers["GET /api/plan"] = func(w http.ResponseWriter, _ *http.Request) {
				_, _ = io.WriteString(w, "<html>Sign in</html>")
			}
			text, isErr := call(session, "list_plans", nil)
			Expect(isErr).To(BeTrue())
			Expect(text).To(ContainSubstring("not with Conway data"))
		})

		It("reports a redirect instead of following it", func() {
			fake.answers["GET /api/plan"] = func(w http.ResponseWriter, r *http.Request) {
				http.Redirect(w, r, "/login", http.StatusFound)
			}
			text, isErr := call(session, "list_plans", nil)
			Expect(isErr).To(BeTrue())
			Expect(text).To(ContainSubstring("redirected"))
			Expect(fake.requests()).To(HaveLen(1))
		})

		It("refuses an answer over the size limit instead of cutting it", func() {
			c := newConway(env(map[string]string{"CONWAY_URL": fake.srv.URL, "CONWAY_TOKEN": testToken}))
			c.maxBody = 64
			small := connect(c)
			fake.json("GET /api/plan/p1", `{"pad":"`+strings.Repeat("x", 200)+`"}`)
			text, isErr := call(small, "get_plan", map[string]any{"plan": "p1"})
			Expect(isErr).To(BeTrue())
			Expect(text).To(ContainSubstring("larger than this tool returns"))
			Expect(text).NotTo(ContainSubstring("xxxx"))
		})

		It("gives up on a server that does not answer", func() {
			c := newConway(env(map[string]string{"CONWAY_URL": fake.srv.URL, "CONWAY_TOKEN": testToken}))
			c.client.Timeout = 50 * time.Millisecond
			slow := connect(c)
			release := make(chan struct{})
			DeferCleanup(func() { close(release) })
			fake.answers["GET /api/plan"] = func(http.ResponseWriter, *http.Request) { <-release }
			text, isErr := call(slow, "list_plans", nil)
			Expect(isErr).To(BeTrue())
			Expect(text).To(ContainSubstring("did not answer"))
		})

		It("never puts the token in a successful answer either", func() {
			fake.json("GET /api/plan/p1", `{"id":"p1","name":"pasted `+testToken+` by mistake"}`)
			text, isErr := call(session, "get_plan", map[string]any{"plan": "p1"})
			Expect(isErr).To(BeFalse())
			Expect(text).NotTo(ContainSubstring(testToken))
			Expect(text).To(ContainSubstring("[redacted]"))
		})

		It("never puts the token in a result", func() {
			fake.refuse("GET /api/plan", http.StatusUnauthorized, "access token "+testToken+" not recognised")
			text, _ := call(session, "list_plans", nil)
			Expect(text).NotTo(ContainSubstring(testToken))
			Expect(text).To(ContainSubstring("[redacted]"))
		})
	})

	Describe("configuration", func() {
		DescribeTable("explains what is missing in the tool's own answer and sends nothing",
			func(values map[string]string, want string) {
				for k, v := range values {
					values[k] = strings.ReplaceAll(v, "FAKE", strings.TrimPrefix(fake.srv.URL, "http://"))
				}
				text, isErr := call(connect(newConway(env(values))), "list_plans", nil)
				Expect(isErr).To(BeTrue())
				Expect(text).To(ContainSubstring(want))
				Expect(text).NotTo(ContainSubstring(testToken))
				Expect(fake.requests()).To(BeEmpty())
			},
			Entry("no address", map[string]string{"CONWAY_TOKEN": testToken}, "CONWAY_URL is not set"),
			Entry("no token", map[string]string{"CONWAY_URL": "http://FAKE"}, "CONWAY_TOKEN is not set"),
			Entry("no token names where to create one", map[string]string{"CONWAY_URL": "http://FAKE"}, "API tokens"),
			Entry("not an address", map[string]string{"CONWAY_URL": "conway", "CONWAY_TOKEN": testToken}, "not a web address"),
			Entry("plain http to another machine", map[string]string{"CONWAY_URL": "http://conway.example.com", "CONWAY_TOKEN": testToken}, "only sent over https"),
		)

		It("allows plain http to this machine", func() {
			Expect(isLoopback("localhost")).To(BeTrue())
			Expect(isLoopback("127.0.0.1")).To(BeTrue())
			Expect(isLoopback("::1")).To(BeTrue())
			Expect(isLoopback("conway.example.com")).To(BeFalse())
			Expect(isLoopback("10.0.0.5")).To(BeFalse())
		})
	})

	Describe("the command line", func() {
		run := func(values map[string]string, args ...string) (int, bool, string, string) {
			var out, errOut strings.Builder
			code, handled := command(args, newConway(env(values)), &out, &errOut)
			return code, handled, out.String(), errOut.String()
		}
		good := func() map[string]string {
			return map[string]string{"CONWAY_URL": fake.srv.URL, "CONWAY_TOKEN": testToken}
		}

		It("serves the protocol when given no arguments", func() {
			_, handled, _, _ := run(good())
			Expect(handled).To(BeFalse())
		})

		It("explains itself, its settings and how to register it", func() {
			code, handled, out, _ := run(nil, "--help")
			Expect(handled).To(BeTrue())
			Expect(code).To(Equal(0))
			Expect(out).To(ContainSubstring("CONWAY_URL"))
			Expect(out).To(ContainSubstring("CONWAY_TOKEN"))
			Expect(out).To(ContainSubstring("install script"))
			Expect(out).To(ContainSubstring("https://github.com/guidewire-oss/conway/blob/main/docs/ASSISTANT-TOOLS.md"))
			Expect(out).To(ContainSubstring("--check"))
		})

		It("prints its version", func() {
			code, _, out, _ := run(nil, "--version")
			Expect(code).To(Equal(0))
			Expect(out).To(Equal("conway-mcp dev\n"))
		})

		It("refuses an argument it does not know and shows the usage", func() {
			code, handled, _, errOut := run(nil, "--serve")
			Expect(handled).To(BeTrue())
			Expect(code).To(Equal(2))
			Expect(errOut).To(ContainSubstring(`"--serve" is not something conway-mcp understands`))
			Expect(errOut).To(ContainSubstring("Usage:"))
		})

		It("refuses more than one argument instead of ignoring the rest", func() {
			fake.json("GET /api/me", `{"username":"dana","roles":["manager"]}`)
			code, handled, out, errOut := run(good(), "--check", testToken)
			Expect(handled).To(BeTrue())
			Expect(code).To(Equal(2))
			Expect(out).To(BeEmpty())
			Expect(errOut).To(ContainSubstring("one argument at most"))
			Expect(errOut).NotTo(ContainSubstring(testToken), "a token typed as an argument is not echoed")
			Expect(fake.requests()).To(BeEmpty())
		})

		It("keeps the token out of the check's output", func() {
			fake.json("GET /api/me", `{"username":"`+testToken+`","roles":["manager"]}`)
			code, _, out, _ := run(good(), "--check")
			Expect(code).To(Equal(0))
			Expect(out).NotTo(ContainSubstring(testToken))
		})

		It("checks the connection and names who the token belongs to", func() {
			fake.json("GET /api/me", `{"username":"dana","roles":["manager"]}`)
			code, _, out, errOut := run(good(), "--check")
			Expect(code).To(Equal(0))
			Expect(out).To(ContainSubstring("as dana (roles: manager)"))
			Expect(errOut).To(BeEmpty())
			Expect(out).NotTo(ContainSubstring(testToken))
		})

		It("fails the check with the reason when the token is refused", func() {
			fake.refuse("GET /api/me", http.StatusUnauthorized, "access token expired")
			code, _, out, errOut := run(good(), "--check")
			Expect(code).To(Equal(1))
			Expect(out).To(BeEmpty())
			Expect(errOut).To(ContainSubstring("access token expired"))
			Expect(errOut).To(ContainSubstring("API tokens"))
		})

		It("fails the check with the reason when a setting is missing", func() {
			code, _, _, errOut := run(map[string]string{"CONWAY_URL": fake.srv.URL}, "--check")
			Expect(code).To(Equal(1))
			Expect(errOut).To(ContainSubstring("CONWAY_TOKEN is not set"))
		})
	})
})
