package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"time"

	"conway/server/db"
	"conway/server/planning"
	"github.com/jackc/pgx/v5/pgxpool"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

// Opt-in real-browser acceptance for specs/043-team-progress.md:61: a manager
// enters progress per team in the initiative's edit dialog.
var _ = Describe("team progress browser", Label("database", "browser"), func() {
	It("enters a figure per team, shows the overall figure while typing, refuses a bad value and removes a figure", func() {
		if os.Getenv("CONWAY_TEST_BROWSER") != "1" {
			Skip("Set CONWAY_TEST_BROWSER=1 with isolated PostgreSQL and Playwright.")
		}
		url := os.Getenv("CONWAY_TEST_DATABASE_URL")
		Expect(url).NotTo(BeEmpty())
		database, err := db.Open(context.Background(), url)
		Expect(err).NotTo(HaveOccurred())
		DeferCleanup(database.Close)
		st := newMemStore()
		user, password := st.CreateUser("Progress manager "+newID(), []string{"manager"}, 1)
		pool, err := pgxpool.New(context.Background(), url)
		Expect(err).NotTo(HaveOccurred())
		DeferCleanup(pool.Close)
		_, err = pool.Exec(context.Background(), `INSERT INTO accounts(username,display,role,roles,salt,hash,expires_at,created_at) VALUES($1,$2,'manager',$3,$4,$5,$6,$7)`,
			user.Username, user.Display, user.Roles, user.Salt, user.Hash, user.ExpiresAt, time.Now().Unix())
		Expect(err).NotTo(HaveOccurred())
		DeferCleanup(func() {
			_, e := pool.Exec(context.Background(), `DELETE FROM accounts WHERE username=$1`, user.Username)
			Expect(e).NotTo(HaveOccurred())
		})
		srv := &server{db: database, store: st, metrics: NewMetrics()}

		encode := func(v any) []byte { b, e := json.Marshal(v); Expect(e).NotTo(HaveOccurred()); return b }
		work := func(weeks float64, deps ...string) planning.TeamWork {
			return planning.TeamWork{Weeks: weeks, Estimated: true, InPath: true, DependsOn: deps}
		}
		zero := 0.0
		now := time.Now().Unix()
		plan := db.PlanRow{ID: newID(), Owner: user.Username, Name: "Atlas and Beacon half-year", HorizonWeeks: 26, CapacityLoss: 0.1, CreatedAt: now - 30, UpdatedAt: now - 30}
		Expect(database.CreatePlan(plan)).To(Succeed())
		DeferCleanup(func() { Expect(database.DeletePlan(plan.ID)).To(Succeed()) })
		Expect(database.SavePlanTeams(plan.ID, encode([]planning.Team{{Name: "Atlas", Tracks: 2}, {Name: "Beacon", Tracks: 2}}), now-20)).To(Succeed())
		Expect(database.SavePlanInitiatives(plan.ID, encode([]planning.Initiative{
			{Name: "Harbour", StatedPriority: 1, InFlight: true, ProgressPct: 0.5, Work: map[string]planning.TeamWork{"Atlas": work(10), "Beacon": work(30)}},
			{Name: "Search relevance", StatedPriority: 2, Work: map[string]planning.TeamWork{"Beacon": work(5)}},
		}), now-10)).To(Succeed())
		Expect(database.SavePlanScheduling(plan.ID, encode(planning.SchedulingParams{PeriodStart: "2026-09-07", WipModel: planning.WipOff, AcceptedOrdering: "stated", BufferPct: &zero}), now-5)).To(Succeed())

		mux := http.NewServeMux()
		mux.HandleFunc("/api/config", func(w http.ResponseWriter, _ *http.Request) {
			writeJSON(w, map[string]any{"server": true, "authRequired": true, "serverGame": false, "oidc": false})
		})
		mux.HandleFunc("/api/login", srv.handleLogin)
		mux.HandleFunc("/api/me", srv.withAuth(srv.handleMe, ""))
		mux.HandleFunc("/api/announcements", srv.withAuth(srv.handleAnnouncements, ""))
		mux.HandleFunc("/api/announcements/ack", srv.withAuth(srv.handleAnnouncementAck, ""))
		mux.HandleFunc("/api/plan", srv.withAuth(srv.handlePlans, "manager"))
		mux.HandleFunc("/api/plan/", srv.withAuth(srv.handlePlanItem, "manager"))
		mux.HandleFunc("/api/snapshots", srv.withAuth(srv.handleSnapshots, ""))
		mux.HandleFunc("/api/rosters", srv.withAuth(srv.handleRosters, "manager"))
		mux.HandleFunc("/api/jira/status", srv.withAuth(srv.handleJiraStatus, "manager"))
		app, err := filepath.Abs("../app")
		Expect(err).NotTo(HaveOccurred())
		mux.Handle("/", http.FileServer(http.Dir(app)))
		host := httptest.NewServer(mux)
		DeferCleanup(host.Close)

		node := os.Getenv("CONWAY_TEST_NODE")
		if node == "" {
			node = "node"
		}
		script, err := filepath.Abs("../tests/browser/team-progress.mjs")
		Expect(err).NotTo(HaveOccurred())
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
		defer cancel()
		cmd := browserCommand(ctx, node, script)
		cmd.Env = append(os.Environ(), "CONWAY_TEST_BASE_URL="+host.URL, "CONWAY_TEST_USERNAME="+user.Username,
			"CONWAY_TEST_PASSWORD="+password, "CONWAY_TEST_PLAN_ID="+plan.ID)
		output, err := cmd.CombinedOutput()
		GinkgoWriter.Printf("%s", output)
		Expect(err).NotTo(HaveOccurred(), "%s", output)

		// What the page left is what the database holds: Atlas has no figure
		// of its own again and Beacon reports none of its work done.
		after, err := database.GetPlan(plan.ID)
		Expect(err).NotTo(HaveOccurred())
		var inits []planning.Initiative
		Expect(json.Unmarshal(after.Initiatives, &inits)).To(Succeed())
		Expect(inits[0].Name).To(Equal("Harbour"))
		Expect(inits[0].Work["Atlas"].ProgressPct).To(BeNil())
		Expect(inits[0].Work["Beacon"].ProgressPct).To(HaveValue(Equal(0.0)))
		Expect(inits[0].ProgressPct).To(Equal(0.5))
	})
})
