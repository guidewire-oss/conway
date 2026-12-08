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

// Opt-in real-browser acceptance for specs/036-direct-plan-editing.md:83: a
// planner drags work on the By team timeline, reads what releasing would move
// before letting go, and finds the hand-placed slice kept its week.
var _ = Describe("timeline push browser", Label("database", "browser"), func() {
	It("previews the effect of a drag, holds the placed week and undoes it as one step", func() {
		if os.Getenv("CONWAY_TEST_BROWSER") != "1" {
			Skip("Set CONWAY_TEST_BROWSER=1 with isolated PostgreSQL and Playwright.")
		}
		url := os.Getenv("CONWAY_TEST_DATABASE_URL")
		Expect(url).NotTo(BeEmpty())
		database, err := db.Open(context.Background(), url)
		Expect(err).NotTo(HaveOccurred())
		DeferCleanup(database.Close)
		st := newMemStore()
		user, password := st.CreateUser("Timeline manager "+newID(), []string{"manager"}, 1)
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
		work := func(pod string, weeks float64) map[string]planning.TeamWork {
			return map[string]planning.TeamWork{pod: {Weeks: weeks, Estimated: true, InPath: true}}
		}
		// One track on Atlas: Checkout redesign runs w0-6 and Search relevance
		// waits behind it, w6-10. Audit export is on another team and must not move.
		inits := []planning.Initiative{
			{Name: "Checkout redesign", StatedPriority: 1, Work: work("Atlas", 6), TargetDate: "2026-10-26"},
			{Name: "Search relevance", StatedPriority: 2, Work: work("Atlas", 4)},
			{Name: "Audit export", StatedPriority: 3, Work: work("Beacon", 5)},
		}
		zero := 0.0
		now := time.Now().Unix()
		row := db.PlanRow{ID: newID(), Owner: user.Username, Name: "Atlas and Beacon half-year", HorizonWeeks: 26, CapacityLoss: 0, CreatedAt: now, UpdatedAt: now}
		Expect(database.CreatePlan(row)).To(Succeed())
		DeferCleanup(func() { Expect(database.DeletePlan(row.ID)).To(Succeed()) })
		Expect(database.SavePlanTeams(row.ID, encode([]planning.Team{{Name: "Atlas", Tracks: 1}, {Name: "Beacon", Tracks: 1}}), now)).To(Succeed())
		Expect(database.SavePlanInitiatives(row.ID, encode(inits), now)).To(Succeed())
		Expect(database.SavePlanScheduling(row.ID, encode(planning.SchedulingParams{PeriodStart: "2026-09-07",
			WipModel: planning.WipOff, AcceptedOrdering: "stated", BufferPct: &zero}), now)).To(Succeed())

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
		script, err := filepath.Abs("../tests/browser/timeline-push.mjs")
		Expect(err).NotTo(HaveOccurred())
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
		defer cancel()
		cmd := browserCommand(ctx, node, script)
		cmd.Env = append(os.Environ(), "CONWAY_TEST_BASE_URL="+host.URL, "CONWAY_TEST_USERNAME="+user.Username,
			"CONWAY_TEST_PASSWORD="+password, "CONWAY_TEST_PLAN_ID="+row.ID)
		output, err := cmd.CombinedOutput()
		GinkgoWriter.Printf("%s", output)
		Expect(err).NotTo(HaveOccurred(), "%s", output)

		// The journey ends with Search relevance hand-placed at week 2 and
		// nothing else pinned: the database, not the page, is the record.
		saved, err := database.GetPlan(row.ID)
		Expect(err).NotTo(HaveOccurred())
		var after []planning.Initiative
		Expect(json.Unmarshal(saved.Initiatives, &after)).To(Succeed())
		pins := map[string]map[string]int{}
		for _, it := range after {
			if len(it.PinnedStarts) > 0 {
				pins[it.Name] = it.PinnedStarts
			}
		}
		Expect(pins).To(Equal(map[string]map[string]int{"Search relevance": {"Atlas": 2}}))
	})
})
