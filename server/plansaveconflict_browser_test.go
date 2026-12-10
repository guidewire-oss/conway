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

// Opt-in real-browser acceptance for specs/042-plan-sharing.md:296: two
// people have one plan open; the second save, made against the older state,
// is refused with who changed the plan and when, what was entered stays on
// screen, and after a reload the change can be made again.
var _ = Describe("plan save conflict browser", Label("database", "browser"), func() {
	It("refuses a save over a newer change, keeps what was entered and lets it be made again", func() {
		if os.Getenv("CONWAY_TEST_BROWSER") != "1" {
			Skip("Set CONWAY_TEST_BROWSER=1 with isolated PostgreSQL and Playwright.")
		}
		url := os.Getenv("CONWAY_TEST_DATABASE_URL")
		Expect(url).NotTo(BeEmpty())
		database, err := db.Open(context.Background(), url)
		Expect(err).NotTo(HaveOccurred())
		DeferCleanup(database.Close)
		pool, err := pgxpool.New(context.Background(), url)
		Expect(err).NotTo(HaveOccurred())
		DeferCleanup(pool.Close)
		st := newMemStore()
		person := func(display string, roles ...string) (*auth.User, string) {
			user, password := st.CreateUser(display+" "+newID(), roles, 1)
			role := "player"
			if len(roles) > 0 {
				role = roles[0]
			}
			_, err := pool.Exec(context.Background(), `INSERT INTO accounts(username,display,role,roles,salt,hash,expires_at,created_at) VALUES($1,$2,$3,$4,$5,$6,$7,$8)`,
				user.Username, user.Display, role, user.Roles, user.Salt, user.Hash, user.ExpiresAt, time.Now().Unix())
			Expect(err).NotTo(HaveOccurred())
			DeferCleanup(func() {
				_, e := pool.Exec(context.Background(), `DELETE FROM accounts WHERE username=$1`, user.Username)
				Expect(e).NotTo(HaveOccurred())
			})
			return user, password
		}
		owner, ownerPass := person("Conflict owner", "manager")
		editor, editorPass := person("Conflict editor", "manager")
		srv := &server{db: database, store: st, metrics: NewMetrics()}

		encode := func(v any) []byte { b, e := json.Marshal(v); Expect(e).NotTo(HaveOccurred()); return b }
		work := func(weeks float64, deps ...string) planning.TeamWork {
			return planning.TeamWork{Weeks: weeks, Estimated: true, InPath: true, DependsOn: deps}
		}
		zero := 0.0
		now := time.Now().Unix()
		plan := db.PlanRow{ID: newID(), Owner: owner.Username, Name: "Atlas and Beacon half-year", HorizonWeeks: 26, CapacityLoss: 0.1, CreatedAt: now - 30, UpdatedAt: now - 30}
		Expect(database.CreatePlan(plan)).To(Succeed())
		DeferCleanup(func() { Expect(database.DeletePlan(plan.ID)).To(Succeed()) })
		Expect(database.SavePlanTeams(plan.ID, encode([]planning.Team{{Name: "Atlas", Tracks: 2}, {Name: "Beacon", Tracks: 1}}), now-20)).To(Succeed())
		Expect(database.SavePlanInitiatives(plan.ID, encode([]planning.Initiative{
			{Name: "Checkout redesign", StatedPriority: 1, Work: map[string]planning.TeamWork{"Atlas": work(4), "Beacon": work(9, "Atlas")}},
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
		mux.HandleFunc("/api/plan", srv.withAuth(srv.handlePlans, ""))
		mux.HandleFunc("/api/plan/", srv.withAuth(srv.handlePlanItem, ""))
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
		_, err = database.PutShare(plan.ID, editor.Username, db.RoleEdit, owner.Username, time.Now().Unix(), 200)
		Expect(err).NotTo(HaveOccurred())
		script, err := filepath.Abs("../tests/browser/plan-save-conflict.mjs")
		Expect(err).NotTo(HaveOccurred())
		ctx, cancel := context.WithTimeout(context.Background(), 4*time.Minute)
		defer cancel()
		cmd := browserCommand(ctx, node, script)
		cmd.Env = append(os.Environ(), "CONWAY_TEST_BASE_URL="+host.URL, "CONWAY_TEST_PLAN_ID="+plan.ID,
			"CONWAY_TEST_USERNAME="+owner.Username, "CONWAY_TEST_PASSWORD="+ownerPass,
			"CONWAY_TEST_EDITOR="+editor.Username, "CONWAY_TEST_EDITOR_PASSWORD="+editorPass)
		output, err := cmd.CombinedOutput()
		GinkgoWriter.Printf("%s", output)
		Expect(err).NotTo(HaveOccurred(), "%s", output)

		// What the page reported is what the database holds: the owner's change,
		// then the editor's, made again after the reload; nothing was overwritten.
		after, err := database.GetPlan(plan.ID)
		Expect(err).NotTo(HaveOccurred())
		Expect(after.CapacityLoss).To(Equal(0.3))
		Expect(after.HorizonWeeks).To(Equal(30.0))
		Expect(after.UpdatedBy).To(Equal(editor.Username))
	})
})
