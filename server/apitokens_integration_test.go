package main

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"

	"conway/server/auth"
	"conway/server/db"
	"conway/server/planning"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

// specs/037-api-access-tokens.md:64 — a person creates an access token for a
// program; it reads and computes as its owner and can change nothing.
var _ = Describe("API access tokens", Label("database"), func() {
	var database *db.DB
	var srv *server
	var owner, other, admin *auth.User
	var plan db.PlanRow

	session := func(u *auth.User) string { return srv.store.Token(u) }
	call := func(h func(http.ResponseWriter, *http.Request, auth.Claims), method, path, credential, body string) *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(method, path, bytes.NewBufferString(body))
		req.Header.Set("Authorization", "Bearer "+credential)
		srv.withAuth(h, "manager")(rec, req)
		return rec
	}
	tokens := func(method, path, credential, body string) *httptest.ResponseRecorder {
		h := srv.handleTokens
		if strings.HasPrefix(path, "/api/tokens/") {
			h = srv.handleTokenItem
		}
		return call(h, method, path, credential, body)
	}
	planCall := func(method, sub, credential, body string) *httptest.ResponseRecorder {
		return call(srv.handlePlanItem, method, "/api/plan/"+plan.ID+sub, credential, body)
	}
	object := func(rec *httptest.ResponseRecorder) map[string]any {
		GinkgoHelper()
		Expect(rec.Code).To(Equal(200), rec.Body.String())
		var v map[string]any
		Expect(json.Unmarshal(rec.Body.Bytes(), &v)).To(Succeed())
		return v
	}
	create := func(u *auth.User, name string, days int) map[string]any {
		GinkgoHelper()
		body, _ := json.Marshal(map[string]any{"name": name, "expiresInDays": days})
		return object(tokens("POST", "/api/tokens", session(u), string(body)))
	}
	listed := func(u *auth.User, query string) []any {
		GinkgoHelper()
		return object(tokens("GET", "/api/tokens"+query, session(u), ""))["tokens"].([]any)
	}

	BeforeEach(func() {
		url := os.Getenv("CONWAY_TEST_DATABASE_URL")
		if url == "" {
			Skip("Set CONWAY_TEST_DATABASE_URL for isolated PostgreSQL integration.")
		}
		var err error
		database, err = db.Open(context.Background(), url)
		Expect(err).NotTo(HaveOccurred())
		DeferCleanup(database.Close)
		store := auth.NewStore([]byte("token-spec-secret"))
		srv = &server{db: database, store: store, metrics: NewMetrics()}
		add := func(roles ...string) *auth.User {
			u := &auth.User{Username: "token-user-" + newID(), Roles: roles}
			store.Users[u.Username] = u
			DeferCleanup(func() {
				_ = database.DeleteAPITokens(u.Username)
			})
			return u
		}
		owner, other, admin = add("manager"), add("manager"), add("admin")

		encode := func(v any) []byte { raw, _ := json.Marshal(v); return raw }
		plan = db.PlanRow{ID: newID(), Owner: owner.Username, Name: "Atlas half-year", HorizonWeeks: 26, CapacityLoss: 0.1, CreatedAt: 1, UpdatedAt: 1}
		Expect(database.CreatePlan(plan)).To(Succeed())
		DeferCleanup(func() { _ = database.DeletePlan(plan.ID) })
		Expect(database.SavePlanTeams(plan.ID, encode([]planning.Team{{Name: "Atlas", Tracks: 2}}), 2)).To(Succeed())
		Expect(database.SavePlanInitiatives(plan.ID, encode([]planning.Initiative{{Name: "Checkout redesign",
			Work: map[string]planning.TeamWork{"Atlas": {Weeks: 4, Estimated: true, InPath: true}}}}), 3)).To(Succeed())
	})

	Describe("creating a token", func() {
		// AC 1.1, NFR-002
		It("shows the token once and stores only its hash", func() {
			made := create(owner, "report job", 30)
			token := made["token"].(string)
			Expect(token).To(HavePrefix(auth.APITokenPrefix))
			Expect(len(token)).To(BeNumerically(">=", 47), "256 bits, base64url")
			Expect(made["prefix"]).To(Equal(token[:12]))

			entries := listed(owner, "")
			Expect(entries).To(HaveLen(1))
			raw, _ := json.Marshal(entries)
			Expect(string(raw)).NotTo(ContainSubstring(token))
			Expect(string(raw)).NotTo(ContainSubstring("hash"))

			row, err := database.GetAPIToken(int64(made["id"].(float64)))
			Expect(err).NotTo(HaveOccurred())
			Expect(row.Hash).To(Equal(auth.HashAPIToken(token)))
			Expect(row.Prefix).To(Equal(token[:12]))
		})

		// AC 1.3
		DescribeTable("refuses an expiry that is missing or out of range",
			func(days int) {
				body, _ := json.Marshal(map[string]any{"name": "job", "expiresInDays": days})
				rec := tokens("POST", "/api/tokens", session(owner), string(body))
				Expect(rec.Code).To(Equal(400))
				Expect(rec.Body.String()).To(ContainSubstring("1 to 90 days"))
				Expect(listed(owner, "")).To(BeEmpty())
			},
			Entry("missing", 0), Entry("negative", -1), Entry("past the cap", 91))

		It("refuses a blank name and a second live token of the same name", func() {
			Expect(tokens("POST", "/api/tokens", session(owner), `{"name":"  ","expiresInDays":7}`).Code).To(Equal(400))
			create(owner, "report job", 7)
			rec := tokens("POST", "/api/tokens", session(owner), `{"name":"report job","expiresInDays":7}`)
			Expect(rec.Code).To(Equal(409))
			Expect(rec.Body.String()).To(ContainSubstring("already have an access token named"))
		})

		// FR-012
		It("stops at twenty live tokens", func() {
			for i := 0; i < apiTokenMaxLive; i++ {
				_, _, hash := auth.NewAPIToken()
				_, err := database.CreateAPIToken(db.APITokenRow{Owner: owner.Username, Name: newID(), Prefix: "cwy_", Hash: hash, CreatedAt: 1, ExpiresAt: time.Now().Unix() + 3600}, apiTokenMaxLive)
				Expect(err).NotTo(HaveOccurred())
			}
			rec := tokens("POST", "/api/tokens", session(owner), `{"name":"one more","expiresInDays":7}`)
			Expect(rec.Code).To(Equal(409))
			Expect(rec.Body.String()).To(ContainSubstring("the most allowed"))
		})
	})

	Describe("the limits under pressure", func() {
		// FR-012: the count and the insert are one step.
		It("never exceeds twenty when many requests arrive at once", func() {
			var wg sync.WaitGroup
			codes := make([]int, apiTokenMaxLive+10)
			for i := range codes {
				wg.Add(1)
				go func() {
					defer GinkgoRecover()
					defer wg.Done()
					body, _ := json.Marshal(map[string]any{"name": "burst " + strconv.Itoa(i), "expiresInDays": 7})
					codes[i] = tokens("POST", "/api/tokens", session(owner), string(body)).Code
				}()
			}
			wg.Wait()
			Expect(listed(owner, "")).To(HaveLen(apiTokenMaxLive))
			Expect(codes).To(ContainElement(409))
		})

		It("lets a name be used again once the token holding it has expired", func() {
			_, _, hash := auth.NewAPIToken()
			_, err := database.CreateAPIToken(db.APITokenRow{Owner: owner.Username, Name: "report job", Prefix: "cwy_", Hash: hash, CreatedAt: 1, ExpiresAt: time.Now().Unix() - 1}, apiTokenMaxLive)
			Expect(err).NotTo(HaveOccurred())
			create(owner, "report job", 7)
			Expect(listed(owner, "")).To(HaveLen(1), "the expired token is retired, not listed beside its successor")
		})

		It("counts a name's length in characters, not bytes", func() {
			create(owner, strings.Repeat("é", apiTokenMaxName), 7)
			rec := tokens("POST", "/api/tokens", session(owner), `{"name":"`+strings.Repeat("é", apiTokenMaxName+1)+`","expiresInDays":7}`)
			Expect(rec.Code).To(Equal(400))
		})
	})

	Describe("using a token", func() {
		var token string
		var id int64
		BeforeEach(func() {
			made := create(owner, "assistant", 30)
			token, id = made["token"].(string), int64(made["id"].(float64))
		})

		// AC 1.2, AC 2.2
		It("reads and computes as its owner", func() {
			Expect(planCall("GET", "/history", token, "").Code).To(Equal(200))
			scheduled := object(planCall("POST", "/schedule", token, ""))
			Expect(scheduled).To(HaveKey("initiatives"))
		})

		// AC 2.1: a GET is refused outside plans, because some GET handlers save.
		It("is refused on a GET outside plans, with the reason, before the handler runs", func() {
			ran := false
			h := func(http.ResponseWriter, *http.Request, auth.Claims) { ran = true }
			rec := call(h, "GET", "/api/game/new", token, "")
			Expect(rec.Code).To(Equal(403))
			Expect(rec.Body.String()).To(ContainSubstring("access tokens can read their identity, plans, and Conway's guide and glossary only"))
			Expect(ran).To(BeFalse())
			rec = planCall("GET", "/sites", token, "")
			Expect(rec.Code).To(Equal(403))
			Expect(rec.Body.String()).To(ContainSubstring("read-only"))
		})

		// AC 2.1
		DescribeTable("is refused on a request that would change saved data",
			func(method, sub, body string) {
				rec := planCall(method, sub, token, body)
				Expect(rec.Code).To(Equal(403))
				Expect(rec.Body.String()).To(ContainSubstring("access tokens are read-only"))
			},
			Entry("editing initiatives", "PATCH", "/initiatives", `{"initiatives":[{"name":"Checkout redesign","estimateEdits":{"Atlas":9}}]}`),
			Entry("saving a baseline", "POST", "/baseline", `{"name":"agreed"}`),
			Entry("renaming the plan", "PATCH", "", `{"name":"renamed"}`),
			Entry("deleting the plan", "DELETE", "", ""))

		It("leaves the plan as it was after refused writes", func() {
			planCall("PATCH", "/initiatives", token, `{"initiatives":[{"name":"Checkout redesign","estimateEdits":{"Atlas":9}}]}`)
			planCall("DELETE", "", token, "")
			stored, err := database.GetPlan(plan.ID)
			Expect(err).NotTo(HaveOccurred())
			Expect(stored).NotTo(BeNil())
			Expect(string(stored.Initiatives)).To(MatchRegexp(`"weeks":\s*4\b`))
		})

		It("cannot reach another person's plan", func() {
			theirs := create(other, "other", 7)["token"].(string)
			Expect(planCall("GET", "/history", theirs, "").Code).To(Equal(403))
		})

		// AC 3.3
		It("cannot list, create or revoke tokens", func() {
			for _, rec := range []*httptest.ResponseRecorder{
				tokens("GET", "/api/tokens", token, ""),
				tokens("POST", "/api/tokens", token, `{"name":"more","expiresInDays":7}`),
				tokens("DELETE", "/api/tokens/1", token, ""),
			} {
				Expect(rec.Code).To(Equal(403))
				Expect(rec.Body.String()).To(ContainSubstring("managed from a browser session"))
			}
			Expect(listed(owner, "")).To(HaveLen(1))
		})

		// FR-010
		It("records its last use", func() {
			Expect(planCall("GET", "/history", token, "").Code).To(Equal(200))
			row, err := database.GetAPIToken(id)
			Expect(err).NotTo(HaveOccurred())
			Expect(row.LastUsedAt).To(BeNumerically("~", time.Now().Unix(), 5))
		})

		// AC 3.2
		It("stops working on the request after it is revoked", func() {
			Expect(tokens("DELETE", "/api/tokens/"+jsonInt(id), session(owner), "").Code).To(Equal(200))
			rec := planCall("GET", "/history", token, "")
			Expect(rec.Code).To(Equal(401))
			Expect(rec.Body.String()).To(ContainSubstring("revoked"))
			Expect(listed(owner, "")).To(BeEmpty())
		})

		// FR-005
		It("stops working when it expires", func() {
			expired, _, hash := auth.NewAPIToken()
			_, err := database.CreateAPIToken(db.APITokenRow{Owner: owner.Username, Name: "old", Prefix: expired[:12], Hash: hash, CreatedAt: 1, ExpiresAt: time.Now().Unix() - 1}, apiTokenMaxLive)
			Expect(err).NotTo(HaveOccurred())
			rec := planCall("GET", "/history", expired, "")
			Expect(rec.Code).To(Equal(401))
			Expect(rec.Body.String()).To(ContainSubstring("expired"))
		})

		// AC 4.1
		It("stops working when its owner's account ends", func() {
			delete(srv.store.Users, owner.Username)
			rec := planCall("GET", "/history", token, "")
			Expect(rec.Code).To(Equal(401))
			Expect(rec.Body.String()).To(ContainSubstring("account this access token belongs to has ended"))
		})

		// AC 1.2: roles are the account's now, not the token's when made.
		It("loses a role its owner loses", func() {
			owner.Roles = []string{"facilitator"}
			Expect(planCall("GET", "/history", token, "").Code).To(Equal(403))
		})

		It("refuses a token nobody issued", func() {
			forged, _, _ := auth.NewAPIToken()
			rec := planCall("GET", "/history", forged, "")
			Expect(rec.Code).To(Equal(401))
			Expect(rec.Body.String()).To(ContainSubstring("not recognised"))
		})
	})

	Describe("revoking", func() {
		It("hides another person's token from a manager", func() {
			id := int64(create(owner, "assistant", 7)["id"].(float64))
			Expect(tokens("DELETE", "/api/tokens/"+jsonInt(id), session(other), "").Code).To(Equal(404))
			Expect(listed(other, "?all=1")).To(BeEmpty(), "all=1 is an administrator's view")
			Expect(listed(owner, "")).To(HaveLen(1))
		})

		// AC 4.2
		It("lets an administrator see and revoke any token", func() {
			made := create(owner, "assistant", 7)
			id, token := int64(made["id"].(float64)), made["token"].(string)
			var seen bool
			for _, entry := range listed(admin, "?all=1") {
				if entry.(map[string]any)["owner"] == owner.Username {
					seen = true
				}
			}
			Expect(seen).To(BeTrue())
			Expect(tokens("DELETE", "/api/tokens/"+jsonInt(id), session(admin), "").Code).To(Equal(200))
			Expect(planCall("GET", "/history", token, "").Code).To(Equal(401))
			row, err := database.GetAPIToken(id)
			Expect(err).NotTo(HaveOccurred())
			Expect(row.RevokedBy).To(Equal(admin.Username))
		})
	})
})

func jsonInt(n int64) string { raw, _ := json.Marshal(n); return string(raw) }

// specs/037-api-access-tokens.md:255: a token is served on GET and on the
// listed computing routes, and refused everywhere else.
var _ = Describe("what an access token may call", func() {
	DescribeTable("routes",
		func(method, path string, allowed bool) {
			Expect(apiTokenMayCall(method, path)).To(Equal(allowed))
		},
		Entry("read a plan", "GET", "/api/plan/p1", true),
		Entry("list plans", "GET", "/api/plan", true),
		Entry("schedule", "POST", "/api/plan/p1/schedule", true),
		Entry("what-if", "POST", "/api/plan/p1/simulate", true),
		Entry("remedies", "POST", "/api/plan/p1/schedule/remedies", true),
		Entry("remedy preview", "POST", "/api/plan/p1/schedule/remedies/preview", true),
		Entry("edit impact", "POST", "/api/plan/p1/initiatives/impact", true),
		Entry("assistant", "POST", "/api/plan/p1/assistant", true),
		Entry("baseline comparison", "POST", "/api/plan/p1/baseline/b1/compare", true),
		Entry("two baselines", "POST", "/api/plan/p1/baseline/b1/compare-to/b2", true),
		Entry("apply a remedy", "POST", "/api/plan/p1/schedule/remedies/apply", false),
		Entry("save a baseline", "POST", "/api/plan/p1/baseline", false),
		Entry("upload initiatives", "POST", "/api/plan/p1/initiatives", false),
		Entry("edit initiatives", "PATCH", "/api/plan/p1/initiatives", false),
		Entry("create a plan", "POST", "/api/plan", false),
		Entry("delete a plan", "DELETE", "/api/plan/p1", false),
		Entry("a computing name outside a plan", "POST", "/api/schedule", false),
		Entry("a computing name as a prefix", "POST", "/api/plan/p1/schedule/extra", false),
		Entry("who am I", "GET", "/api/me", true),
		Entry("what Conway is", "GET", "/api/knowledge", true),
		Entry("a glossary term", "GET", "/api/knowledge/glossary", true),
		Entry("a guide section", "GET", "/api/knowledge/guide/plan-score", true),
		Entry("head on the guide", "HEAD", "/api/knowledge/guide", true),
		Entry("writing to the guide", "POST", "/api/knowledge", false),
		Entry("a name that only starts like the guide", "GET", "/api/knowledgebase", false),
		Entry("plan history", "GET", "/api/plan/p1/history", true),
		Entry("initiatives preview", "POST", "/api/plan/p1/initiatives/preview", true),
		Entry("plan sites, which seed and save on read", "GET", "/api/plan/p1/sites", false),
		Entry("a new game, which is created on any method", "GET", "/api/game/new", false),
		Entry("a game", "GET", "/api/game", false),
		Entry("the user list", "GET", "/api/admin/users", false),
		Entry("the page itself", "GET", "/", false),
		Entry("head on a plan", "HEAD", "/api/plan/p1", true),
		Entry("head outside plans", "HEAD", "/api/game/new", false),
		Entry("list tokens", "GET", "/api/tokens", false),
		Entry("create a token", "POST", "/api/tokens", false))
})
