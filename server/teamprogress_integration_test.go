package main

import (
	"context"
	"encoding/json"
	"net/http/httptest"
	"os"
	"strings"

	"conway/server/auth"
	"conway/server/db"
	"conway/server/planning"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

// specs/043-team-progress.md:224 — a team's own progress on an initiative is
// entered through the initiative edit route by anyone who can edit the plan.
var _ = Describe("entering progress per team", Label("database"), func() {
	var database *db.DB
	var srv *server
	var store *auth.Store
	var plan db.PlanRow
	var owner, editor, viewer auth.Claims

	encode := func(v any) []byte { raw, err := json.Marshal(v); Expect(err).NotTo(HaveOccurred()); return raw }
	account := func(prefix string, roles ...string) auth.Claims {
		name := prefix + "-" + newID()
		store.Users[name] = &auth.User{Username: name, Roles: roles}
		return auth.Claims{Sub: name, Roles: roles}
	}
	send := func(method, sub, body string, who auth.Claims) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, "/api/plan/"+plan.ID+sub, strings.NewReader(body))
		rec := httptest.NewRecorder()
		srv.handlePlanItem(rec, req, who)
		return rec
	}
	storedWork := func() map[string]planning.TeamWork {
		row, err := database.GetPlan(plan.ID)
		ExpectWithOffset(1, err).NotTo(HaveOccurred())
		var inits []planning.Initiative
		ExpectWithOffset(1, json.Unmarshal(row.Initiatives, &inits)).To(Succeed())
		ExpectWithOffset(1, inits).To(HaveLen(1))
		return inits[0].Work
	}
	patch := func(teamProgress string, who auth.Claims) *httptest.ResponseRecorder {
		return send("PATCH", "/initiatives", `{"initiatives":[{"name":"Harbour","teamProgress":`+teamProgress+`}]}`, who)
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
		store = auth.NewStore([]byte("team-progress-spec-secret"))
		srv = &server{db: database, store: store, metrics: NewMetrics()}
		owner, editor, viewer = account("progress-owner", "manager"), account("progress-editor"), account("progress-viewer")
		plan = db.PlanRow{ID: newID(), Owner: owner.Sub, Name: "Atlas and Beacon half-year", HorizonWeeks: 26, CapacityLoss: 0.1, CreatedAt: 1, UpdatedAt: 1}
		Expect(database.CreatePlan(plan)).To(Succeed())
		DeferCleanup(func() { _ = database.DeletePlan(plan.ID) })
		Expect(database.SavePlanTeams(plan.ID, encode([]planning.Team{{Name: "Atlas", Tracks: 2}, {Name: "Beacon", Tracks: 2}}), 2)).To(Succeed())
		Expect(database.SavePlanInitiatives(plan.ID, encode([]planning.Initiative{
			{Name: "Harbour", StatedPriority: 1, InFlight: true, ProgressPct: 0.5, Work: map[string]planning.TeamWork{
				"Atlas":  {Weeks: 10, Estimated: true, InPath: true},
				"Beacon": {Weeks: 30, Estimated: true, InPath: true},
			}},
		}), 3)).To(Succeed())
		Expect(send("PUT", "/access/people/"+editor.Sub, `{"role":"edit"}`, owner).Code).To(Equal(200))
		Expect(send("PUT", "/access/people/"+viewer.Sub, `{"role":"view"}`, owner).Code).To(Equal(200))
	})

	It("stores one team's figure for a person with the edit role and returns it", func() {
		rec := patch(`{"Atlas":1}`, editor)
		Expect(rec.Code).To(Equal(200), rec.Body.String())
		var out struct {
			Initiatives []planning.Initiative `json:"initiatives"`
		}
		Expect(json.Unmarshal(rec.Body.Bytes(), &out)).To(Succeed())
		Expect(out.Initiatives).To(HaveLen(1))
		Expect(*out.Initiatives[0].Work["Atlas"].ProgressPct).To(Equal(1.0))
		Expect(*storedWork()["Atlas"].ProgressPct).To(Equal(1.0))
		Expect(storedWork()["Beacon"].ProgressPct).To(BeNil())
		Expect(storedWork()["Beacon"].Weeks).To(Equal(30.0))
	})

	It("removes a team's figure when it is sent as null", func() {
		Expect(patch(`{"Atlas":1,"Beacon":0}`, owner).Code).To(Equal(200))
		Expect(*storedWork()["Beacon"].ProgressPct).To(Equal(0.0))
		Expect(patch(`{"Atlas":null}`, owner).Code).To(Equal(200))
		Expect(storedWork()["Atlas"].ProgressPct).To(BeNil())
		Expect(*storedWork()["Beacon"].ProgressPct).To(Equal(0.0))
	})

	It("refuses a figure above 100% with the team named, and stores nothing", func() {
		rec := patch(`{"Atlas":1,"Beacon":1.5}`, owner)
		Expect(rec.Code).To(Equal(400))
		Expect(rec.Body.String()).To(ContainSubstring("Harbour: progress for Beacon must be between 0% and 100%, got 150%"))
		Expect(storedWork()["Atlas"].ProgressPct).To(BeNil())
	})

	It("refuses a team with no work on the initiative, and stores nothing", func() {
		rec := patch(`{"Cascade":0.5}`, owner)
		Expect(rec.Code).To(Equal(400))
		Expect(rec.Body.String()).To(ContainSubstring("Harbour: Cascade has no work on this initiative, so it has no progress to record"))
		Expect(storedWork()).To(HaveLen(2))
	})

	It("is refused for a person who can only view the plan", func() {
		Expect(patch(`{"Atlas":1}`, viewer).Code).To(Equal(403))
		Expect(storedWork()["Atlas"].ProgressPct).To(BeNil())
	})
})
