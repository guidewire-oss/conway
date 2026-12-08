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

// Opt-in real-browser acceptance for specs/035-living-plan-history.md:85. The
// plan's earlier days are seeded through the same save functions the app uses,
// with fixed past times, so the browser meets real checkpoints without waiting.
var _ = Describe("living plan history browser", Label("database", "browser"), func() {
	It("compares history points, recovers from failure and records a new day's change", func() {
		if os.Getenv("CONWAY_TEST_BROWSER") != "1" {
			Skip("Set CONWAY_TEST_BROWSER=1 with isolated PostgreSQL and Playwright.")
		}
		url := os.Getenv("CONWAY_TEST_DATABASE_URL")
		Expect(url).NotTo(BeEmpty())
		database, err := db.Open(context.Background(), url)
		Expect(err).NotTo(HaveOccurred())
		DeferCleanup(database.Close)
		st := newMemStore()
		user, password := st.CreateUser("History manager "+newID(), []string{"manager"}, 1)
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
		initiatives := func(beaconWeeks float64, withAudit bool) []byte {
			out := []planning.Initiative{
				{Name: "Checkout redesign", StatedPriority: 1, Work: map[string]planning.TeamWork{"Atlas": work(4), "Beacon": work(beaconWeeks, "Atlas")}},
				{Name: "Search relevance", StatedPriority: 2, Work: map[string]planning.TeamWork{"Beacon": work(5)}},
			}
			if withAudit {
				out = append(out, planning.Initiative{Name: "Audit export", StatedPriority: 3, Work: map[string]planning.TeamWork{"Atlas": work(3)}})
			}
			return encode(out)
		}
		zero := 0.0
		scheduling := encode(planning.SchedulingParams{PeriodStart: "2026-09-07", WipModel: planning.WipOff, AcceptedOrdering: "stated", BufferPct: &zero})
		// Whole days before today, so the script's own edit lands on a later day.
		today := time.Now().Unix() / 86400 * 86400
		day := func(n int64) int64 { return today - n*86400 }

		seed := func(name string) db.PlanRow {
			row := db.PlanRow{ID: newID(), Owner: user.Username, Name: name, HorizonWeeks: 26, CapacityLoss: 0.1, CreatedAt: day(9), UpdatedAt: day(9)}
			Expect(database.CreatePlan(row)).To(Succeed())
			DeferCleanup(func() { Expect(database.DeletePlan(row.ID)).To(Succeed()) })
			Expect(database.SavePlanTeams(row.ID, encode([]planning.Team{{Name: "Atlas", Tracks: 2}, {Name: "Beacon", Tracks: 1}}), day(9)+10)).To(Succeed())
			Expect(database.SavePlanInitiatives(row.ID, initiatives(4, false), day(9)+20)).To(Succeed())
			Expect(database.SavePlanScheduling(row.ID, scheduling, day(9)+30)).To(Succeed())
			return row
		}
		// A plan with a journey: scope grew on day 6, an initiative arrived on day 3.
		plan := seed("Atlas and Beacon half-year")
		Expect(database.SavePlanInitiatives(plan.ID, initiatives(9, false), day(6)+5)).To(Succeed())
		Expect(database.SavePlanInitiatives(plan.ID, initiatives(9, true), day(3)+5)).To(Succeed())
		rows, err := database.ListCheckpoints(plan.ID)
		Expect(err).NotTo(HaveOccurred())
		Expect(rows).To(HaveLen(2), "the seeded days must have produced two checkpoints")
		// A plan nobody has changed since it was set up.
		untouched := seed("Untouched plan")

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
		script, err := filepath.Abs("../tests/browser/plan-history.mjs")
		Expect(err).NotTo(HaveOccurred())
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
		defer cancel()
		cmd := browserCommand(ctx, node, script)
		cmd.Env = append(os.Environ(), "CONWAY_TEST_BASE_URL="+host.URL, "CONWAY_TEST_USERNAME="+user.Username,
			"CONWAY_TEST_PASSWORD="+password, "CONWAY_TEST_PLAN_ID="+plan.ID, "CONWAY_TEST_EMPTY_PLAN_ID="+untouched.ID)
		output, err := cmd.CombinedOutput()
		GinkgoWriter.Printf("%s", output)
		Expect(err).NotTo(HaveOccurred(), "%s", output)

		// The script's settings change happened today, after the day-3 state: the
		// database, not the page, must have preserved it (AC 1.5).
		rows, err = database.ListCheckpoints(plan.ID)
		Expect(err).NotTo(HaveOccurred())
		Expect(rows).To(HaveLen(3))
		Expect(rows[0].CapturedAt).To(Equal(day(3) + 5))
	})
})
