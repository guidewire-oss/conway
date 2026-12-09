package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"time"

	"conway/server/auth"
	"conway/server/db"
	"conway/server/planning"
	"github.com/jackc/pgx/v5/pgxpool"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

// Opt-in real-browser acceptance for specs/040-assistant-knowledge.md: the
// Dependencies view explains its marks from the glossary, and an access token
// reads the same words, and the guide, from Conway.
var _ = Describe("assistant knowledge browser", Label("database", "browser"), func() {
	It("explains the diagram from the glossary and serves the same words to a token", func() {
		if os.Getenv("CONWAY_TEST_BROWSER") != "1" {
			Skip("Set CONWAY_TEST_BROWSER=1 with isolated PostgreSQL and Playwright.")
		}
		url := os.Getenv("CONWAY_TEST_DATABASE_URL")
		Expect(url).NotTo(BeEmpty())
		database, err := db.Open(context.Background(), url)
		Expect(err).NotTo(HaveOccurred())
		DeferCleanup(database.Close)
		st := newMemStore()
		user, password := st.CreateUser("Guide manager "+newID(), []string{"manager"}, 1)
		pool, err := pgxpool.New(context.Background(), url)
		Expect(err).NotTo(HaveOccurred())
		DeferCleanup(pool.Close)
		_, err = pool.Exec(context.Background(), `INSERT INTO accounts(username,display,role,roles,salt,hash,expires_at,created_at) VALUES($1,$2,'manager',$3,$4,$5,$6,$7)`,
			user.Username, user.Display, user.Roles, user.Salt, user.Hash, user.ExpiresAt, time.Now().Unix())
		Expect(err).NotTo(HaveOccurred())
		DeferCleanup(func() {
			_, e := pool.Exec(context.Background(), `DELETE FROM api_tokens WHERE owner=$1`, user.Username)
			Expect(e).NotTo(HaveOccurred())
			_, e = pool.Exec(context.Background(), `DELETE FROM accounts WHERE username=$1`, user.Username)
			Expect(e).NotTo(HaveOccurred())
		})
		srv := &server{db: database, store: st, metrics: NewMetrics()}

		encode := func(v any) []byte { b, e := json.Marshal(v); Expect(e).NotTo(HaveOccurred()); return b }
		work := func(weeks float64) planning.TeamWork {
			return planning.TeamWork{Weeks: weeks, Estimated: true, InPath: true}
		}
		// Atlas is asked for 44 weeks; with one track it has 23.4. An earlier
		// day gave it two tracks, so history has a point with a better score.
		initiatives := encode([]planning.Initiative{
			{Name: "Checkout redesign", StatedPriority: 1, Work: map[string]planning.TeamWork{"Atlas": work(22)}},
			{Name: "Search relevance", StatedPriority: 2, Work: map[string]planning.TeamWork{"Atlas": work(22), "Beacon": work(5)}},
			{Name: "Audit export", StatedPriority: 3, Work: map[string]planning.TeamWork{"Beacon": work(4)}},
			{Name: "Unsized idea", StatedPriority: 4, Work: map[string]planning.TeamWork{}},
		})
		teams := func(atlas int) []byte {
			return encode([]planning.Team{{Name: "Atlas", Tracks: atlas}, {Name: "Beacon", Tracks: 1}})
		}
		zero := 0.0
		scheduling := encode(planning.SchedulingParams{PeriodStart: "2026-09-07", WipModel: planning.WipOff, AcceptedOrdering: "stated", BufferPct: &zero})
		today := time.Now().Unix() / 86400 * 86400
		day := func(n int64) int64 { return today - n*86400 }
		plan := db.PlanRow{ID: newID(), Owner: user.Username, Name: "Atlas and Beacon half-year", HorizonWeeks: 26, CapacityLoss: 0.1, CreatedAt: day(9), UpdatedAt: day(9)}
		Expect(database.CreatePlan(plan)).To(Succeed())
		DeferCleanup(func() { Expect(database.DeletePlan(plan.ID)).To(Succeed()) })
		Expect(database.SavePlanTeams(plan.ID, teams(2), day(9)+10)).To(Succeed())
		Expect(database.SavePlanInitiatives(plan.ID, initiatives, day(9)+20)).To(Succeed())
		Expect(database.SavePlanScheduling(plan.ID, scheduling, day(9)+30)).To(Succeed())
		Expect(database.SavePlanTeams(plan.ID, teams(1), day(3)+5)).To(Succeed())

		mux := http.NewServeMux()
		mux.HandleFunc("/api/config", func(w http.ResponseWriter, _ *http.Request) {
			writeJSON(w, map[string]any{"server": true, "authRequired": true, "serverGame": false, "oidc": false})
		})
		mux.HandleFunc("/api/login", srv.handleLogin)
		mux.HandleFunc("/api/me", srv.withAuth(srv.handleMe, ""))
		mux.HandleFunc("/api/announcements", srv.withAuth(srv.handleAnnouncements, ""))
		mux.HandleFunc("/api/announcements/ack", srv.withAuth(srv.handleAnnouncementAck, ""))
		mux.HandleFunc("/api/tokens", srv.withAuth(srv.handleTokens, "manager"))
		mux.HandleFunc("/api/knowledge", srv.withAuth(srv.handleKnowledge, ""))
		mux.HandleFunc("/api/knowledge/", srv.withAuth(srv.handleKnowledge, ""))
		mux.HandleFunc("/api/game/new", srv.withAuth(func(http.ResponseWriter, *http.Request, auth.Claims) {
			Fail("an access token reached a route outside plans and the guide")
		}, ""))
		mux.HandleFunc("/api/plan", srv.withAuth(srv.handlePlans, "manager"))
		mux.HandleFunc("/api/plan/", srv.withAuth(srv.handlePlanItem, "manager"))
		mux.HandleFunc("/api/snapshots", srv.withAuth(srv.handleSnapshots, ""))
		mux.HandleFunc("/api/rosters", srv.withAuth(srv.handleRosters, "manager"))
		mux.HandleFunc("/api/jira/status", srv.withAuth(srv.handleJiraStatus, "manager"))
		app, err := filepath.Abs("../app")
		Expect(err).NotTo(HaveOccurred())
		srv.appDir = app
		mux.Handle("/", http.FileServer(http.Dir(app)))
		host := httptest.NewServer(mux)
		DeferCleanup(host.Close)

		node := os.Getenv("CONWAY_TEST_NODE")
		if node == "" {
			node = "node"
		}
		script, err := filepath.Abs("../tests/browser/assistant-knowledge.mjs")
		Expect(err).NotTo(HaveOccurred())
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
		defer cancel()
		cmd := browserCommand(ctx, node, script)
		cmd.Env = append(os.Environ(), "CONWAY_TEST_BASE_URL="+host.URL, "CONWAY_TEST_USERNAME="+user.Username,
			"CONWAY_TEST_PASSWORD="+password, "CONWAY_TEST_PLAN_ID="+plan.ID)
		output, err := cmd.CombinedOutput()
		GinkgoWriter.Printf("%s", output)
		Expect(err).NotTo(HaveOccurred(), "%s", output)
	})
})
