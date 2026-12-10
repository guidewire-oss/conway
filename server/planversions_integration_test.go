package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"os"
	"strings"
	"sync"

	"conway/server/auth"
	"conway/server/db"
	"conway/server/planning"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

// specs/041-named-plan-versions.md:45 — Story 1: a manager saves the plan as
// it stands under a name, to return to that point in a comparison later.
var _ = Describe("named plan versions", Label("database"), func() {
	day := func(n int64) int64 { return (21000 + n) * 86400 }

	var database *db.DB
	var srv *server
	var plan db.PlanRow
	var owner auth.Claims

	encode := func(v any) []byte { raw, err := json.Marshal(v); Expect(err).NotTo(HaveOccurred()); return raw }
	work := func(weeks float64) planning.TeamWork {
		return planning.TeamWork{Weeks: weeks, Estimated: true, InPath: true}
	}
	initiatives := func(beaconWeeks float64) []byte {
		return encode([]planning.Initiative{
			{Name: "Checkout redesign", StatedPriority: 1, Work: map[string]planning.TeamWork{"Atlas": work(4), "Beacon": work(beaconWeeks)}},
			{Name: "Audit export", StatedPriority: 2, Work: map[string]planning.TeamWork{"Atlas": work(3)}},
		})
	}
	call := func(method, path, body string, viewer auth.Claims) *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		srv.handlePlanItem(rec, httptest.NewRequest(method, path, strings.NewReader(body)), viewer)
		return rec
	}
	save := func(name string) *httptest.ResponseRecorder {
		return call("POST", "/api/plan/"+plan.ID+"/versions", string(encode(map[string]string{"name": name})), owner)
	}
	saved := func(name string) map[string]any {
		rec := save(name)
		Expect(rec.Code).To(Equal(201), rec.Body.String())
		var v map[string]map[string]any
		Expect(json.Unmarshal(rec.Body.Bytes(), &v)).To(Succeed())
		return v["point"]
	}
	object := func(rec *httptest.ResponseRecorder) map[string]any {
		Expect(rec.Code).To(Equal(200), rec.Body.String())
		var v map[string]any
		Expect(json.Unmarshal(rec.Body.Bytes(), &v)).To(Succeed())
		return v
	}
	points := func() []map[string]any {
		out := []map[string]any{}
		for _, raw := range object(call("GET", "/api/plan/"+plan.ID+"/history", "", owner))["points"].([]any) {
			out = append(out, raw.(map[string]any))
		}
		return out
	}
	versions := func() []db.VersionRow {
		rows, err := database.ListVersions(plan.ID)
		Expect(err).NotTo(HaveOccurred())
		return rows
	}
	// change gives the plan different inputs, so the next version is not a repeat.
	change := func(n int) {
		Expect(database.SavePlanInitiatives(plan.ID, initiatives(float64(5+n)), day(0)+100+int64(n))).To(Succeed())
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
		owner = auth.Claims{Sub: "version-owner-" + newID(), Roles: []string{"manager"}}
		srv = &server{db: database}
		plan = db.PlanRow{ID: newID(), Owner: owner.Sub, Name: "Atlas and Beacon half-year", HorizonWeeks: 26, CapacityLoss: 0.1, CreatedAt: day(0), UpdatedAt: day(0)}
		Expect(database.CreatePlan(plan)).To(Succeed())
		DeferCleanup(func() { _ = database.DeletePlan(plan.ID) })
		Expect(database.SavePlanTeams(plan.ID, encode([]planning.Team{{Name: "Atlas", Tracks: 2}, {Name: "Beacon", Tracks: 2}}), day(0)+10)).To(Succeed())
		Expect(database.SavePlanInitiatives(plan.ID, initiatives(4), day(0)+20)).To(Succeed())
	})

	Describe("saving", func() {
		// AC 1.1, AC 2.1
		It("keeps the saved plan under a name and lists it in history", func() {
			point := saved("  Before   moving Atlas ")

			Expect(point["kind"]).To(Equal("version"))
			Expect(point["name"]).To(Equal("Before moving Atlas"), "surrounding and repeated spaces are trimmed")
			Expect(point["savedBy"]).To(Equal(owner.Sub))
			Expect(point["ref"]).To(HavePrefix("version:"))
			listed := points()
			Expect(listed).To(HaveLen(2))
			Expect(listed[0]["kind"]).To(Equal("working"))
			Expect(listed[1]).To(Equal(point))
			stored, err := database.GetVersion(plan.ID, versions()[0].ID)
			Expect(err).NotTo(HaveOccurred())
			Expect(stored.Initiatives).To(MatchJSON(initiatives(4)))
			Expect(stored.HorizonWeeks).To(Equal(26.0))
		})

		// AC 1.2, AC 2.2
		It("keeps several versions on one day and compares them with each other", func() {
			a := saved("Option A")
			change(4)
			b := saved("Option B")

			body := object(call("GET", fmt.Sprintf("/api/plan/%s/history/compare?from=%s&to=%s", plan.ID, a["ref"], b["ref"]), "", owner))

			Expect(body["from"].(map[string]any)["name"]).To(Equal("Option A"))
			Expect(body["to"].(map[string]any)["name"]).To(Equal("Option B"))
			changes := body["changes"].(map[string]any)
			Expect(changes["summary"].(map[string]any)["rescoped"]).To(BeNumerically("==", 1))
			// AC 2.3: the plan score at each version and what moved it.
			movement := changes["scoreMovement"].(map[string]any)
			Expect(movement).To(HaveKey("before"))
			Expect(movement).To(HaveKey("after"))
			Expect(points()).To(HaveLen(3))
		})

		// AC 1.3, AC 1.4
		It("changes neither the plan nor its checkpoints and agreements, and is not a commitment", func() {
			// A plan with a history: one checkpoint and one active agreement.
			Expect(database.SavePlanInitiatives(plan.ID, initiatives(6), day(1)+5)).To(Succeed())
			_, err := database.SaveBaseline(db.BaselineRow{ID: newID(), PlanID: plan.ID, Name: "September agreement",
				CreatedAt: day(1) + 9, CreatedBy: owner.Sub, Fingerprint: "f", Inputs: encode(planning.BaselineInputs{}), Schedule: []byte(`{}`)}, true)
			Expect(err).NotTo(HaveOccurred())
			before, err := database.GetPlan(plan.ID)
			Expect(err).NotTo(HaveOccurred())
			baselinesBefore, err := database.ListBaselines(plan.ID)
			Expect(err).NotTo(HaveOccurred())
			checkpointsBefore, err := database.ListCheckpoints(plan.ID)
			Expect(err).NotTo(HaveOccurred())
			Expect(checkpointsBefore).To(HaveLen(1))

			saved("Option A")

			after, err := database.GetPlan(plan.ID)
			Expect(err).NotTo(HaveOccurred())
			Expect(after).To(Equal(before))
			baselines, err := database.ListBaselines(plan.ID)
			Expect(err).NotTo(HaveOccurred())
			Expect(baselines).To(Equal(baselinesBefore), "a version is not an agreement, and the active one stays active")
			Expect(baselines[0].Active).To(BeTrue())
			checkpoints, err := database.ListCheckpoints(plan.ID)
			Expect(err).NotTo(HaveOccurred())
			Expect(checkpoints).To(Equal(checkpointsBefore))
			// The next day's automatic checkpoint is still made.
			Expect(database.SavePlanInitiatives(plan.ID, initiatives(9), day(2)+5)).To(Succeed())
			checkpoints, err = database.ListCheckpoints(plan.ID)
			Expect(err).NotTo(HaveOccurred())
			Expect(checkpoints).To(HaveLen(2))
		})

		// AC 2.3
		It("scores a version with the other history points", func() {
			point := saved("Option A")

			scores := object(call("GET", "/api/plan/"+plan.ID+"/history/scores", "", owner))["scores"].(map[string]any)

			Expect(scores).To(HaveKey(point["ref"].(string)))
			Expect(scores[point["ref"].(string)].(map[string]any)["ruleVersion"]).To(BeNumerically("==", planning.ScoreRuleVersion))
		})

		It("returns the canonical ref for a padded one, and refuses an unknown version", func() {
			point := saved("Option A")
			id := strings.TrimPrefix(point["ref"].(string), "version:")

			body := object(call("GET", "/api/plan/"+plan.ID+"/history/compare?from=version:00"+id+"&to=working", "", owner))
			Expect(body["from"].(map[string]any)["ref"]).To(Equal(point["ref"]))

			rec := call("GET", "/api/plan/"+plan.ID+"/history/compare?from=version:999999999&to=working", "", owner)
			Expect(rec.Code).To(Equal(400))
			Expect(rec.Body.String()).To(ContainSubstring("does not exist in this plan"))
		})
	})

	Describe("refusals that say why", func() {
		// AC 3.1
		It("needs a name of 1 to 80 characters", func() {
			for _, name := range []string{"", "   "} {
				rec := save(name)
				Expect(rec.Code).To(Equal(400))
				Expect(rec.Body.String()).To(ContainSubstring("Give the version a name"))
			}
			rec := save(strings.Repeat("é", 81))
			Expect(rec.Code).To(Equal(400))
			Expect(rec.Body.String()).To(ContainSubstring("at most 80 characters"))
			Expect(save(strings.Repeat("é", 80)).Code).To(Equal(201), "length is counted in characters, not bytes")
			for _, name := range []string{"a\x00b", "bell\x07"} {
				rec = save(name)
				Expect(rec.Code).To(Equal(400), name)
				Expect(rec.Body.String()).To(ContainSubstring("cannot contain control characters. Remove them"))
			}
			rec = call("POST", "/api/plan/"+plan.ID+"/versions", "not json", owner)
			Expect(rec.Code).To(Equal(400))
			Expect(rec.Body.String()).To(ContainSubstring("was not saved"))
			Expect(versions()).To(HaveLen(1))
		})

		// AC 3.2
		It("refuses a repeated name whatever its letter case", func() {
			saved("Option A")
			change(1)

			rec := save("option a")

			Expect(rec.Code).To(Equal(409))
			Expect(rec.Body.String()).To(And(ContainSubstring(`"option a" already exists`), ContainSubstring("Choose another name, or delete the earlier version")))
			Expect(versions()).To(HaveLen(1))
		})

		// AC 3.3
		It("does not keep an unchanged plan twice, and names the version it equals", func() {
			saved("Option A")

			rec := save("Option B")

			Expect(rec.Code).To(Equal(409))
			Expect(rec.Body.String()).To(ContainSubstring(`has not changed since version "Option A"`))
			Expect(versions()).To(HaveLen(1))
			// A different state, then back to the first: only the latest version counts.
			change(1)
			saved("Option B")
			Expect(database.SavePlanInitiatives(plan.ID, initiatives(4), day(0)+300)).To(Succeed())
			saved("Back to the start")
		})

		// AC 3.4
		It("refuses a plan with no teams or no initiatives", func() {
			Expect(database.SavePlanInitiatives(plan.ID, []byte(`[]`), day(0)+50)).To(Succeed())

			rec := save("Too early")

			Expect(rec.Code).To(Equal(400))
			Expect(rec.Body.String()).To(ContainSubstring("needs at least one team and one initiative"))
			Expect(versions()).To(BeEmpty())
		})

		// AC 3.5, NFR-002
		It("holds at most 50 versions, also when several are saved at once", func() {
			for i := 0; i < planVersionLimit-1; i++ {
				change(i)
				_, err := database.SaveVersion(plan.ID, fmt.Sprintf("Option %d", i), owner.Sub, day(0)+1000+int64(i), planVersionLimit)
				Expect(err).NotTo(HaveOccurred())
			}
			change(planVersionLimit)

			var wg sync.WaitGroup
			codes := make([]int, 8)
			for i := range codes {
				wg.Add(1)
				go func(i int) {
					defer GinkgoRecover()
					defer wg.Done()
					codes[i] = save(fmt.Sprintf("Racing %d", i)).Code
				}(i)
			}
			wg.Wait()

			Expect(versions()).To(HaveLen(planVersionLimit))
			created := 0
			for _, code := range codes {
				if code == 201 {
					created++
				} else {
					Expect(code).To(Equal(409))
				}
			}
			Expect(created).To(Equal(1))
			change(planVersionLimit + 1)
			rec := save("One too many")
			Expect(rec.Code).To(Equal(409))
			Expect(rec.Body.String()).To(And(ContainSubstring("holds 50 versions, the most allowed"), ContainSubstring("Delete one")))
		})
	})

	Describe("deleting", func() {
		// AC 3.6
		It("removes one version and leaves the rest of the plan as it was", func() {
			a := saved("Option A")
			change(1)
			b := saved("Option B")
			before, err := database.GetPlan(plan.ID)
			Expect(err).NotTo(HaveOccurred())

			rec := call("DELETE", "/api/plan/"+plan.ID+"/versions/"+strings.TrimPrefix(a["ref"].(string), "version:"), "", owner)

			Expect(rec.Code).To(Equal(204), rec.Body.String())
			listed := points()
			Expect(listed).To(HaveLen(2))
			Expect(listed[1]["ref"]).To(Equal(b["ref"]))
			after, err := database.GetPlan(plan.ID)
			Expect(err).NotTo(HaveOccurred())
			Expect(after).To(Equal(before))
			// The name is free again.
			change(2)
			saved("Option A")
		})

		It("says so when the version is not in this plan", func() {
			other := db.PlanRow{ID: newID(), Owner: owner.Sub, Name: "Another plan", HorizonWeeks: 26, CapacityLoss: 0.1, CreatedAt: day(0), UpdatedAt: day(0)}
			Expect(database.CreatePlan(other)).To(Succeed())
			DeferCleanup(func() { _ = database.DeletePlan(other.ID) })
			a := saved("Option A")
			id := strings.TrimPrefix(a["ref"].(string), "version:")

			for _, path := range []string{"/api/plan/" + other.ID + "/versions/" + id, "/api/plan/" + plan.ID + "/versions/999999999", "/api/plan/" + plan.ID + "/versions/abc"} {
				rec := call("DELETE", path, "", owner)
				Expect(rec.Code).To(Equal(404), path)
				Expect(rec.Body.String()).To(ContainSubstring("does not exist in this plan"))
			}
			Expect(versions()).To(HaveLen(1))
		})

		// FR-003
		It("goes with its plan", func() {
			saved("Option A")
			Expect(database.DeletePlan(plan.ID)).To(Succeed())

			Expect(versions()).To(BeEmpty())
		})
	})

	// AC 3.7, FR-013
	It("follows the plan's access rule for saving and deleting", func() {
		a := saved("Option A")
		id := strings.TrimPrefix(a["ref"].(string), "version:")
		stranger := auth.Claims{Sub: "someone-else-" + newID(), Roles: []string{"manager"}}
		admin := auth.Claims{Sub: "admin-" + newID(), Roles: []string{"admin"}}

		// A person the plan is not shared with learns nothing about it; a
		// viewer is told what their role allows (specs/042-plan-sharing.md:194).
		viewer := auth.Claims{Sub: "viewer-" + newID(), Roles: []string{"manager"}}
		_, err := database.PutShare(plan.ID, viewer.Sub, db.RoleView, owner.Sub, day(0)+50, 200)
		Expect(err).NotTo(HaveOccurred())
		for _, tc := range []struct {
			who  auth.Claims
			code int
			why  string
		}{
			{stranger, 404, "has not been shared with you"},
			{viewer, 403, "Changing the plan or its versions needs the edit role. Ask the plan's owner"},
		} {
			for _, rec := range []*httptest.ResponseRecorder{
				call("POST", "/api/plan/"+plan.ID+"/versions", `{"name":"Mine"}`, tc.who),
				call("DELETE", "/api/plan/"+plan.ID+"/versions/"+id, "", tc.who),
			} {
				Expect(rec.Code).To(Equal(tc.code))
				Expect(rec.Body.String()).To(ContainSubstring(tc.why), "the refusal says why and what to do (FR-009)")
			}
		}
		Expect(versions()).To(HaveLen(1))
		change(1)
		Expect(call("POST", "/api/plan/"+plan.ID+"/versions", `{"name":"Admin's"}`, admin).Code).To(Equal(201))
		Expect(call("GET", "/api/plan/"+plan.ID+"/versions", "", owner).Code).To(Equal(405))
	})
})

// AC 4.2, FR-014: an access token reads and compares, and never saves or deletes.
var _ = Describe("named plan versions and access tokens", func() {
	It("lets a token list and compare history and nothing else", func() {
		Expect(apiTokenMayCall("GET", "/api/plan/p1/history")).To(BeTrue())
		Expect(apiTokenMayCall("GET", "/api/plan/p1/history/compare")).To(BeTrue())
		Expect(apiTokenMayCall("POST", "/api/plan/p1/versions")).To(BeFalse())
		Expect(apiTokenMayCall("DELETE", "/api/plan/p1/versions/7")).To(BeFalse())
	})
})
