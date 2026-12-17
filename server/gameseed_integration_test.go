package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"os"
	"strings"

	"conway/server/auth"
	"conway/server/db"
	"github.com/jackc/pgx/v5/pgxpool"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

// specs/042-plan-sharing.md:739 — Decision 12: a game starts only from a plan or
// a snapshot the person setting it up can open.
var _ = Describe("seeding a game from a plan or a snapshot", Label("database"), func() {
	var database *db.DB
	var srv *server
	var store *auth.Store
	var plan db.PlanRow
	var owner, facilitator, admin auth.Claims

	account := func(prefix string, roles ...string) auth.Claims {
		name := prefix + "-" + newID()
		store.Users[name] = &auth.User{Username: name, Roles: roles}
		return auth.Claims{Sub: name, Roles: roles}
	}
	create := func(who auth.Claims, scenario string) *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		body := fmt.Sprintf(`{"name":%q,"scenario":%q}`, "Game "+newID(), scenario)
		srv.handleGames(rec, httptest.NewRequest("POST", "/api/games", strings.NewReader(body)), who)
		if rec.Code == 200 {
			var made struct{ ID string }
			Expect(json.Unmarshal(rec.Body.Bytes(), &made)).To(Succeed())
			DeferCleanup(func() { _ = database.DeleteGame(made.ID) })
		}
		return rec
	}
	created := func(who auth.Claims, scenario string) string {
		rec := create(who, scenario)
		ExpectWithOffset(1, rec.Code).To(Equal(200), rec.Body.String())
		var made struct{ ID string }
		ExpectWithOffset(1, json.Unmarshal(rec.Body.Bytes(), &made)).To(Succeed())
		return made.ID
	}
	edit := func(who auth.Claims, id, name, scenario string) *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		body := fmt.Sprintf(`{"name":%q,"scenario":%q}`, name, scenario)
		srv.handleGameItem(rec, httptest.NewRequest("PATCH", "/api/games/"+id, strings.NewReader(body)), who)
		return rec
	}
	scenarioOf := func(id string) string {
		g, err := database.GetGame(id)
		ExpectWithOffset(1, err).NotTo(HaveOccurred())
		ExpectWithOffset(1, g).NotTo(BeNil())
		return g.Scenario
	}
	shareWithFacilitator := func() {
		_, err := database.PutShare(plan.ID, facilitator.Sub, db.RoleView, owner.Sub, 1, 200)
		ExpectWithOffset(1, err).NotTo(HaveOccurred())
	}
	snapshot := func(by auth.Claims, public bool) string {
		snap := db.SnapshotRow{ID: newID(), Owner: by.Sub, Name: "Atlas capture", Source: "jira", CreatedAt: 1}
		Expect(database.CreateSnapshot(snap)).To(Succeed())
		DeferCleanup(func() { _ = database.DeleteSnapshot(snap.ID) })
		Expect(database.SetSnapshotPublic(snap.ID, public)).To(Succeed())
		return snap.ID
	}

	BeforeEach(func() {
		dsn := os.Getenv("CONWAY_TEST_DATABASE_URL")
		if dsn == "" {
			Skip("Set CONWAY_TEST_DATABASE_URL for isolated PostgreSQL integration.")
		}
		var err error
		database, err = db.Open(context.Background(), dsn)
		Expect(err).NotTo(HaveOccurred())
		DeferCleanup(database.Close)
		before, err := database.LoadGameState()
		Expect(err).NotTo(HaveOccurred())
		// Creating a game saves the running sessions. Put back what was there,
		// or remove the row when there was none, so no later spec or server
		// start meets a game this spec made.
		pool, err := pgxpool.New(context.Background(), dsn)
		Expect(err).NotTo(HaveOccurred())
		DeferCleanup(pool.Close)
		DeferCleanup(func() {
			if before != nil {
				Expect(database.SaveGameState(before)).To(Succeed())
				return
			}
			_, e := pool.Exec(context.Background(), `DELETE FROM app_kv WHERE key='game_state'`)
			Expect(e).NotTo(HaveOccurred())
		})
		store = auth.NewStore([]byte("game-seed-spec-secret"))
		srv = &server{db: database, store: store, metrics: NewMetrics(), sessions: map[string]*gameSession{}}
		owner = account("seed-owner", "manager", "facilitator")
		facilitator = account("seed-facilitator", "facilitator")
		admin = account("seed-admin", "admin")
		plan = db.PlanRow{ID: newID(), Owner: owner.Sub, Name: "Atlas and Beacon half-year", HorizonWeeks: 26, CapacityLoss: 0.1, CreatedAt: 1, UpdatedAt: 1}
		Expect(database.CreatePlan(plan)).To(Succeed())
		DeferCleanup(func() { _ = database.DeletePlan(plan.ID) })
	})

	Describe("from a plan", func() {
		It("lets the plan's owner and an administrator set the game up", func() {
			Expect(scenarioOf(created(owner, "plan:"+plan.ID))).To(Equal("plan:" + plan.ID))
			created(admin, "plan:"+plan.ID)
		})

		It("lets a person the plan is shared with set the game up, whatever their role", func() {
			shareWithFacilitator()
			created(facilitator, "plan:"+plan.ID)
		})

		It("refuses a person who cannot open the plan, says what to do, and stores no game", func() {
			rec := create(facilitator, "plan:"+plan.ID)
			Expect(rec.Code).To(Equal(404), rec.Body.String())
			Expect(rec.Body.String()).To(And(
				ContainSubstring("not found, or it is not shared with you"),
				ContainSubstring("Choose a plan you can open"),
			))
			Expect(rec.Body.String()).NotTo(ContainSubstring(plan.Name), "a stranger learns nothing about the plan")
			games, err := database.ListGames(facilitator.Sub, false)
			Expect(err).NotTo(HaveOccurred())
			Expect(games).To(BeEmpty())
		})

		It("answers a plan that does not exist the same way", func() {
			rec := create(facilitator, "plan:"+newID())
			Expect(rec.Code).To(Equal(404), rec.Body.String())
			Expect(rec.Body.String()).To(ContainSubstring("not found, or it is not shared with you"))
		})

		It("refuses to point an existing game at a plan its facilitator cannot open, and keeps the game as it was", func() {
			id := created(facilitator, "balanced")
			rec := edit(facilitator, id, "Renamed", "plan:"+plan.ID)
			Expect(rec.Code).To(Equal(404), rec.Body.String())
			Expect(rec.Body.String()).To(ContainSubstring("Choose a plan you can open"))
			g, err := database.GetGame(id)
			Expect(err).NotTo(HaveOccurred())
			Expect(g.Scenario).To(Equal("balanced"))
			Expect(g.Name).NotTo(Equal("Renamed"), "a refused edit stores none of its fields")
		})

		It("still lets a facilitator change other settings after losing access to the plan", func() {
			shareWithFacilitator()
			id := created(facilitator, "plan:"+plan.ID)
			_, err := database.DeleteShare(plan.ID, facilitator.Sub, owner.Sub, 2)
			Expect(err).NotTo(HaveOccurred())
			rec := edit(facilitator, id, "Renamed", "plan:"+plan.ID)
			Expect(rec.Code).To(Equal(200), rec.Body.String())
		})
	})

	Describe("from a snapshot", func() {
		It("lets a facilitator use their own snapshot and a public one", func() {
			created(facilitator, "snap:"+snapshot(facilitator, false))
			created(facilitator, "snap:"+snapshot(owner, true))
		})

		It("refuses another person's private snapshot and says what to choose", func() {
			rec := create(facilitator, "snap:"+snapshot(owner, false))
			Expect(rec.Code).To(Equal(404), rec.Body.String())
			Expect(rec.Body.String()).To(And(
				ContainSubstring("not found, or it is private to someone else"),
				ContainSubstring("Choose a scenario you own or a public one"),
			))
		})

		It("lets an administrator use any snapshot", func() {
			created(admin, "snap:"+snapshot(owner, false))
		})
	})

	It("leaves the difficulty presets open to every facilitator", func() {
		for _, preset := range []string{"", "default", "balanced", "constrained", "crisis"} {
			created(facilitator, preset)
		}
	})
})
