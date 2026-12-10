package main

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http/httptest"
	"os"

	"conway/server/auth"
	"conway/server/db"
	"conway/server/planning"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

// specs/035-living-plan-history.md:85 — checkpoints are written by the database
// on any input change, and history compares any two points read-only.
var _ = Describe("living plan history", Label("database"), func() {
	// Fixed instants, so "an earlier UTC day" is a fact of the test and not of
	// the clock it runs on. day(n) is midnight UTC on consecutive days.
	day := func(n int64) int64 { return (20000 + n) * 86400 }

	var database *db.DB
	var srv *server
	var plan db.PlanRow
	var owner auth.Claims

	encode := func(v any) []byte { raw, err := json.Marshal(v); Expect(err).NotTo(HaveOccurred()); return raw }
	teams := func(atlasTracks int) []byte {
		return encode([]planning.Team{{Name: "Atlas", Tracks: atlasTracks}, {Name: "Beacon", Tracks: 2}})
	}
	work := func(weeks float64, deps ...string) planning.TeamWork {
		return planning.TeamWork{Weeks: weeks, Estimated: true, InPath: true, DependsOn: deps}
	}
	initiatives := func(beaconWeeks float64, priority int) []byte {
		return encode([]planning.Initiative{
			{Name: "Checkout redesign", StatedPriority: priority, Work: map[string]planning.TeamWork{"Atlas": work(4), "Beacon": work(beaconWeeks, "Atlas")}},
			{Name: "Audit export", StatedPriority: 3 - priority, Work: map[string]planning.TeamWork{"Atlas": work(3)}},
		})
	}
	scheduling := func() []byte {
		zero := 0.0
		return encode(planning.SchedulingParams{PeriodStart: "2026-09-07", WipModel: planning.WipOff, AcceptedOrdering: "stated", BufferPct: &zero})
	}
	checkpoints := func() []db.CheckpointRow {
		rows, err := database.ListCheckpoints(plan.ID)
		Expect(err).NotTo(HaveOccurred())
		return rows
	}
	get := func(path string, viewer auth.Claims) *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		srv.handlePlanItem(rec, httptest.NewRequest("GET", path, nil), viewer)
		return rec
	}
	object := func(rec *httptest.ResponseRecorder) map[string]any {
		Expect(rec.Code).To(Equal(200), rec.Body.String())
		var v map[string]any
		Expect(json.Unmarshal(rec.Body.Bytes(), &v)).To(Succeed())
		return v
	}
	points := func() []map[string]any {
		out := []map[string]any{}
		for _, raw := range object(get("/api/plan/"+plan.ID+"/history", owner))["points"].([]any) {
			out = append(out, raw.(map[string]any))
		}
		return out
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
		owner = auth.Claims{Sub: "history-owner-" + newID(), Roles: []string{"manager"}}
		srv = &server{db: database}
		plan = db.PlanRow{ID: newID(), Owner: owner.Sub, Name: "Atlas and Beacon half-year", HorizonWeeks: 26, CapacityLoss: 0.1, CreatedAt: day(0), UpdatedAt: day(0)}
		Expect(database.CreatePlan(plan)).To(Succeed())
		DeferCleanup(func() { _ = database.DeletePlan(plan.ID) })
		// Set up on day 0: roster, initiatives and policy all land the same day.
		Expect(database.SavePlanTeams(plan.ID, teams(2), day(0)+10)).To(Succeed())
		Expect(database.SavePlanInitiatives(plan.ID, initiatives(4, 1), day(0)+20)).To(Succeed())
		Expect(database.SavePlanScheduling(plan.ID, scheduling(), day(0)+30)).To(Succeed())
	})

	Describe("automatic checkpoints", func() {
		// AC 1.4 and AC 1.2: setting a plan up is not history.
		It("records nothing while the plan is being set up on one day", func() {
			Expect(checkpoints()).To(BeEmpty())
		})

		// AC 1.1
		It("keeps the previous state when inputs change on a later day", func() {
			Expect(database.SavePlanInitiatives(plan.ID, initiatives(9, 1), day(1)+5)).To(Succeed())

			rows := checkpoints()
			Expect(rows).To(HaveLen(1))
			Expect(rows[0].CapturedAt).To(Equal(day(0)+30), "dated when the preserved inputs last changed")
			kept, err := database.GetCheckpoint(plan.ID, rows[0].ID)
			Expect(err).NotTo(HaveOccurred())
			Expect(kept.Initiatives).To(MatchJSON(initiatives(4, 1)))
			Expect(kept.Teams).To(MatchJSON(teams(2)))
			Expect(kept.Scheduling).To(MatchJSON(scheduling()))
			Expect(kept.HorizonWeeks).To(Equal(26.0))
			Expect(kept.CapacityLoss).To(Equal(0.1))
		})

		// AC 1.2
		It("adds no further checkpoint for more changes the same day", func() {
			Expect(database.SavePlanInitiatives(plan.ID, initiatives(9, 1), day(1)+5)).To(Succeed())
			Expect(database.SavePlanInitiatives(plan.ID, initiatives(12, 1), day(1)+500)).To(Succeed())
			Expect(database.SavePlanTeams(plan.ID, teams(5), day(1)+900)).To(Succeed())

			Expect(checkpoints()).To(HaveLen(1))
		})

		// AC 1.3
		It("ignores unchanged saves and site edits without losing the earlier state", func() {
			Expect(database.SavePlanInitiatives(plan.ID, initiatives(4, 1), day(1)+5)).To(Succeed())
			Expect(database.SavePlanSites(plan.ID, []byte(`[{"name":"Site A","workStart":9,"workEnd":17}]`), day(1)+6)).To(Succeed())
			Expect(checkpoints()).To(BeEmpty())

			// The first real change that day still preserves the day-0 state.
			Expect(database.SavePlanInitiatives(plan.ID, initiatives(9, 1), day(1)+7)).To(Succeed())
			rows := checkpoints()
			Expect(rows).To(HaveLen(1))
			Expect(rows[0].CapturedAt).To(Equal(day(0) + 30))
		})

		// AC 1.5: each statement that updates plan inputs, with no code of its own.
		DescribeTable("covers every way a plan's inputs change",
			func(change func(at int64) error) {
				Expect(change(day(1) + 5)).To(Succeed())
				Expect(checkpoints()).To(HaveLen(1))
			},
			Entry("roster upload", func(at int64) error { return database.SavePlanTeams(plan.ID, teams(5), at) }),
			Entry("attached roster", func(at int64) error { return database.SetPlanRosterTeams(plan.ID, "roster-1", teams(5), at) }),
			Entry("initiatives", func(at int64) error { return database.SavePlanInitiatives(plan.ID, initiatives(9, 1), at) }),
			Entry("assumptions", func(at int64) error {
				return database.SavePlanScheduling(plan.ID, encode(planning.SchedulingParams{PeriodStart: "2026-09-07", WipModel: planning.WipStrict}), at)
			}),
			Entry("period length", func(at int64) error { return database.UpdatePlanMeta(plan.ID, plan.Name, 39, 0.1, at) }),
			Entry("applied linked sheet", func(at int64) error {
				ctx := context.Background()
				current, err := database.GetPlan(plan.ID)
				if err != nil {
					return err
				}
				source := db.PlanSource{ID: newID(), PlanID: plan.ID, Kind: "initiatives", Status: "active"}
				if err := database.CreatePlanSource(ctx, source); err != nil {
					return err
				}
				token := newID()
				leased, err := database.LeasePlanSource(ctx, source.ID, token, at)
				Expect(leased).To(BeTrue())
				if err != nil {
					return err
				}
				version := db.SourceVersion{ID: newID(), SourceID: source.ID, CapturedAt: at, Valid: true}
				captured, err := database.CaptureSourceVersion(ctx, source, version, token)
				Expect(captured).To(BeTrue())
				if err != nil {
					return err
				}
				applied, err := database.ApplySourceVersion(ctx, current, source, current.Teams, initiatives(9, 1),
					db.SourceApplication{ID: newID(), SourceID: source.ID, VersionID: version.ID, AppliedAt: at}, token)
				Expect(applied).To(BeTrue())
				return err
			}),
			Entry("applied remedy", func(at int64) error {
				current, err := database.GetPlan(plan.ID)
				if err != nil {
					return err
				}
				ok, err := database.SavePlanProposalIfUnchanged(current, teams(5), initiatives(9, 1), at)
				Expect(ok).To(BeTrue())
				return err
			}),
		)

		// A scenario copy arrives populated. Its inputs are as old as the copy.
		It("does not invent a checkpoint when a copied plan is edited the same day", func() {
			copyID := newID()
			ok, err := database.ClonePlan(plan.ID, copyID, owner.Sub, "Half-year scenario", day(5)+100)
			Expect(err).NotTo(HaveOccurred())
			Expect(ok).To(BeTrue())
			DeferCleanup(func() { _ = database.DeletePlan(copyID) })

			Expect(database.SavePlanInitiatives(copyID, initiatives(9, 1), day(5)+200)).To(Succeed())
			rows, err := database.ListCheckpoints(copyID)
			Expect(err).NotTo(HaveOccurred())
			Expect(rows).To(BeEmpty())

			// The next day's change keeps the copy's edited state, dated when it was made.
			Expect(database.SavePlanInitiatives(copyID, initiatives(12, 1), day(6)+5)).To(Succeed())
			rows, err = database.ListCheckpoints(copyID)
			Expect(err).NotTo(HaveOccurred())
			Expect(rows).To(HaveLen(1))
			Expect(rows[0].CapturedAt).To(Equal(day(5) + 200))
		})

		// Dismissing a setup card is not a change to the plan (Decision 5).
		It("ignores scheduling flags that only record what the planner has seen", func() {
			zero := 0.0
			seen := encode(planning.SchedulingParams{PeriodStart: "2026-09-07", WipModel: planning.WipOff, AcceptedOrdering: "stated",
				BufferPct: &zero, SetupAcknowledged: true, EstimateAck: true, AcceptedOrderingAt: day(1)})
			Expect(database.SavePlanScheduling(plan.ID, seen, day(1)+5)).To(Succeed())
			Expect(checkpoints()).To(BeEmpty())

			Expect(database.SavePlanInitiatives(plan.ID, initiatives(9, 1), day(1)+6)).To(Succeed())
			rows := checkpoints()
			Expect(rows).To(HaveLen(1))
			Expect(rows[0].CapturedAt).To(Equal(day(0)+30), "the acknowledgement did not move the plan's change time")
		})

		// A delayed save can arrive carrying an older time. The change time
		// must not move back, or the next day's first change would be misdated.
		It("never moves the change time backwards", func() {
			Expect(database.SavePlanInitiatives(plan.ID, initiatives(9, 1), day(2)+500)).To(Succeed())
			Expect(database.SavePlanInitiatives(plan.ID, initiatives(10, 1), day(2)+100)).To(Succeed())

			Expect(database.SavePlanInitiatives(plan.ID, initiatives(11, 1), day(3)+5)).To(Succeed())
			rows := checkpoints()
			Expect(rows[0].CapturedAt).To(Equal(day(2)+500), "dated by the latest change, not the late arrival")
		})

		// A plan saved before the policy column was ever written has no policy;
		// writing the empty policy is not a change.
		It("treats an unset scheduling policy and an empty one as the same", func() {
			bare := db.PlanRow{ID: newID(), Owner: owner.Sub, Name: "No policy yet", HorizonWeeks: 26, CapacityLoss: 0.1, CreatedAt: day(0), UpdatedAt: day(0)}
			Expect(database.CreatePlan(bare)).To(Succeed())
			DeferCleanup(func() { _ = database.DeletePlan(bare.ID) })
			Expect(database.SavePlanTeams(bare.ID, teams(2), day(0)+10)).To(Succeed())
			Expect(database.SavePlanInitiatives(bare.ID, initiatives(4, 1), day(0)+20)).To(Succeed())

			Expect(database.SavePlanScheduling(bare.ID, []byte(`{}`), day(1)+5)).To(Succeed())

			rows, err := database.ListCheckpoints(bare.ID)
			Expect(err).NotTo(HaveOccurred())
			Expect(rows).To(BeEmpty())
		})

		It("keeps one checkpoint per day across several days", func() {
			Expect(database.SavePlanInitiatives(plan.ID, initiatives(9, 1), day(1)+5)).To(Succeed())
			Expect(database.SavePlanInitiatives(plan.ID, initiatives(9, 2), day(4)+5)).To(Succeed())
			Expect(database.SavePlanTeams(plan.ID, teams(5), day(9)+5)).To(Succeed())

			rows := checkpoints()
			Expect(rows).To(HaveLen(3))
			Expect([]int64{rows[0].CapturedAt, rows[1].CapturedAt, rows[2].CapturedAt}).
				To(Equal([]int64{day(4) + 5, day(1) + 5, day(0) + 30}), "newest first")
		})

		// AC 1.6
		It("deletes checkpoints with the plan", func() {
			Expect(database.SavePlanInitiatives(plan.ID, initiatives(9, 1), day(1)+5)).To(Succeed())
			Expect(checkpoints()).To(HaveLen(1))

			Expect(database.DeletePlan(plan.ID)).To(Succeed())

			Expect(checkpoints()).To(BeEmpty())
		})
	})

	Describe("history and comparison", func() {
		// AC 2.6
		It("lists only the working plan before any earlier point exists", func() {
			got := points()

			Expect(got).To(HaveLen(1))
			Expect(got[0]["ref"]).To(Equal("working"))
		})

		// AC 2.1
		It("lists the working plan, checkpoints and agreements newest first", func() {
			Expect(database.SavePlanInitiatives(plan.ID, initiatives(9, 1), day(1)+5)).To(Succeed())
			inputs := encode(planning.BaselineInputs{})
			_, err := database.SaveBaseline(db.BaselineRow{ID: newID(), PlanID: plan.ID, Name: "September agreement",
				CreatedAt: day(2), CreatedBy: owner.Sub, Fingerprint: "f", Inputs: inputs, Schedule: []byte(`{}`)}, true)
			Expect(err).NotTo(HaveOccurred())
			Expect(database.SavePlanInitiatives(plan.ID, initiatives(9, 2), day(3)+5)).To(Succeed())

			got := points()

			kinds := []any{}
			for _, p := range got {
				kinds = append(kinds, p["kind"])
			}
			// The day-3 change preserved the state from day 1, which predates the
			// day-2 agreement: points are ordered by when their state was current.
			Expect(kinds).To(Equal([]any{"working", "agreement", "checkpoint", "checkpoint"}))
			Expect(got[1]["name"]).To(Equal("September agreement"))
			Expect(got[1]["active"]).To(BeTrue())
			Expect(got[2]["at"]).To(BeNumerically("==", day(1)+5))
			Expect(got[3]["at"]).To(BeNumerically("==", day(0)+30))
		})

		// AC 2.2, AC 2.4, AC 2.5 end to end through stored rows.
		It("compares a checkpoint with the working plan", func() {
			Expect(database.SavePlanInitiatives(plan.ID, initiatives(9, 2), day(1)+5)).To(Succeed())
			Expect(database.SavePlanTeams(plan.ID, teams(1), day(1)+6)).To(Succeed())
			ref := points()[1]["ref"].(string)

			body := object(get("/api/plan/"+plan.ID+"/history/compare?from="+ref+"&to=working", owner))

			Expect(body["from"].(map[string]any)["kind"]).To(Equal("checkpoint"))
			Expect(body["to"].(map[string]any)["kind"]).To(Equal("working"))
			changes := body["changes"].(map[string]any)
			summary := changes["summary"].(map[string]any)
			Expect(summary["reprioritised"]).To(BeNumerically("==", 2))
			Expect(summary["rescoped"]).To(BeNumerically("==", 1))
			Expect(summary["teamsChanged"]).To(BeNumerically("==", 1))
			Expect(changes["movementBasis"]).To(Equal("dates"))
			var redesign map[string]any
			for _, raw := range changes["initiatives"].([]any) {
				if ic := raw.(map[string]any); ic["name"] == "Checkout redesign" {
					redesign = ic
				}
			}
			Expect(redesign).NotTo(BeNil())
			Expect(redesign["changes"]).To(ContainElement(map[string]any{"kind": "estimate", "team": "Beacon", "from": "4 weeks", "to": "9 weeks"}))
			Expect(redesign["movement"]).To(Equal("later"))
			Expect(redesign["from"].(map[string]any)["commitDate"]).NotTo(BeEmpty())
		})

		// specs/039-plan-score.md FR-005, Decision 8
		It("counts only what is left of work in flight in a saved plan's loads and Dependencies numbers", func() {
			carried := encode([]planning.Initiative{
				{Name: "Checkout redesign", StatedPriority: 1, InFlight: true, ProgressPct: 0.75,
					Work: map[string]planning.TeamWork{"Atlas": work(40), "Beacon": work(8, "Atlas")}},
				{Name: "Audit export", StatedPriority: 2, Work: map[string]planning.TeamWork{"Atlas": work(3)}},
			})
			Expect(database.SavePlanInitiatives(plan.ID, carried, day(1)+5)).To(Succeed())

			saved := object(get("/api/plan/"+plan.ID, owner))
			var atlas map[string]any
			for _, l := range saved["loads"].([]any) {
				if l.(map[string]any)["team"] == "Atlas" {
					atlas = l.(map[string]any)
				}
			}
			Expect(atlas).NotTo(BeNil())
			Expect(atlas["demandWeeks"]).To(BeNumerically("~", 13, 1e-9), "10 left of 40, plus 3")
			Expect(atlas["doneWeeks"]).To(BeNumerically("~", 30, 1e-9))
			var node map[string]any
			for _, n := range saved["network"].(map[string]any)["nodes"].([]any) {
				if n.(map[string]any)["team"] == "Atlas" {
					node = n.(map[string]any)
				}
			}
			Expect(node).NotTo(BeNil())
			Expect(node["weeks"]).To(BeNumerically("~", 13, 1e-9))
			Expect(node["doneWeeks"]).To(BeNumerically("~", 30, 1e-9))
		})

		// specs/039-plan-score.md FR-013, FR-018
		It("scores the history points with the current rule and reports the movement between two", func() {
			Expect(database.SavePlanTeams(plan.ID, teams(1), day(1)+6)).To(Succeed())
			ref := points()[1]["ref"].(string)

			scores := object(get("/api/plan/"+plan.ID+"/history/scores", owner))["scores"].(map[string]any)
			Expect(scores).To(HaveKey("working"))
			Expect(scores).To(HaveKey(ref))
			working := scores["working"].(map[string]any)
			Expect(working["value"]).To(BeNumerically(">=", 0))
			Expect(working["word"]).NotTo(BeEmpty())
			Expect(working["ruleVersion"]).To(BeNumerically("==", planning.ScoreRuleVersion))
			Expect(working["scope"].(map[string]any)["counted"]).To(BeNumerically("==", 2), "scope travels with every score (Decision 5)")
			Expect(scores[ref].(map[string]any)["scope"].(map[string]any)["counted"]).To(BeNumerically("==", 2))

			changes := object(get("/api/plan/"+plan.ID+"/history/compare?from="+ref+"&to=working", owner))["changes"].(map[string]any)
			movement := changes["scoreMovement"].(map[string]any)
			Expect(movement["before"]).To(Equal(scores[ref].(map[string]any)["value"]))
			Expect(movement["after"]).To(Equal(working["value"]))
			Expect(movement["summary"]).NotTo(BeEmpty())
		})

		// specs/039-plan-score.md FR-014, FR-015
		It("reports how a lever, or a change since a score the page still holds, moves the score", func() {
			post := func(sub string, body any) map[string]any {
				rec := httptest.NewRecorder()
				srv.handlePlanItem(rec, httptest.NewRequest("POST", "/api/plan/"+plan.ID+"/"+sub, bytes.NewReader(encode(body))), owner)
				return object(rec)
			}
			Expect(post("simulate", map[string]any{})).NotTo(HaveKey("scoreMovement"))

			// The score alone, for callers that cannot take a whole schedule.
			only := post("schedule?only=score", map[string]any{})
			Expect(only).To(HaveLen(1))
			Expect(only["score"].(map[string]any)["value"]).To(BeNumerically(">=", 0))

			// FR-018: a score held from before a rule change is not compared.
			stale := map[string]any{"value": 50, "ruleVersion": planning.ScoreRuleVersion + 1}
			rec := httptest.NewRecorder()
			srv.handlePlanItem(rec, httptest.NewRequest("POST", "/api/plan/"+plan.ID+"/score/movement",
				bytes.NewReader(encode(map[string]any{"before": stale}))), owner)
			Expect(rec.Code).To(Equal(409))
			Expect(rec.Body.String()).To(ContainSubstring("The scoring rule has changed since that score was computed, so the two cannot be compared. Reload the plan."))
			levered := post("simulate", map[string]any{"levers": []planning.Lever{{Type: "addCapacity", Pod: "Atlas", N: 1}}})
			Expect(levered).To(HaveKey("scoreMovement"))
			Expect(levered["scoreMovement"].(map[string]any)["summary"]).NotTo(BeEmpty())

			before := post("schedule", map[string]any{})["score"]
			Expect(before).NotTo(BeNil())
			// Far more Beacon work than Beacon can do: the score has to fall, and say why.
			Expect(database.SavePlanInitiatives(plan.ID, initiatives(90, 1), day(0)+40)).To(Succeed())
			moved := post("score/movement", map[string]any{"before": before})["scoreMovement"].(map[string]any)
			Expect(moved["before"]).To(Equal(before.(map[string]any)["value"]))
			Expect(moved["change"]).To(BeNumerically("<", 0))
			Expect(moved["summary"]).To(ContainSubstring("Delivery -"))
			Expect(moved["summary"]).To(ContainSubstring("Scope changed by 0 initiatives and +86 weeks."))

			// FR-015: a preview is compared with the saved score, and saves nothing.
			saved := post("schedule", map[string]any{})["score"]
			unchanged := post("score/movement", map[string]any{"before": saved})["scoreMovement"].(map[string]any)
			Expect(unchanged["summary"]).To(HavePrefix("Plan score unchanged at "))
			trying := post("score/movement", map[string]any{"before": saved,
				"levers": []planning.Lever{{Type: "descope", Initiative: "Checkout redesign", N: 0.5}}})["scoreMovement"].(map[string]any)
			Expect(trying["summary"]).To(ContainSubstring("Scope changed by 0 initiatives and -"))
			Expect(post("schedule", map[string]any{})["score"]).To(Equal(saved))
		})

		// FR-014
		It("changes nothing when history is read", func() {
			Expect(database.SavePlanInitiatives(plan.ID, initiatives(9, 1), day(1)+5)).To(Succeed())
			before, err := database.GetPlan(plan.ID)
			Expect(err).NotTo(HaveOccurred())
			ref := points()[1]["ref"].(string)

			object(get("/api/plan/"+plan.ID+"/history/compare?from="+ref+"&to=working", owner))

			after, err := database.GetPlan(plan.ID)
			Expect(err).NotTo(HaveOccurred())
			Expect(after).To(Equal(before))
			Expect(checkpoints()).To(HaveLen(1))
		})

		It("refuses a missing, repeated or unknown point", func() {
			base := "/api/plan/" + plan.ID + "/history/compare"

			Expect(get(base+"?from=working", owner).Code).To(Equal(400))
			Expect(get(base+"?from=working&to=working", owner).Code).To(Equal(400))
			Expect(get(base+"?from=checkpoint:999999999&to=working", owner).Code).To(Equal(400))
			Expect(get(base+"?from=checkpoint:abc&to=working", owner).Code).To(Equal(400))
			Expect(get(base+"?from=agreement:nope&to=working", owner).Code).To(Equal(400))
			Expect(get(base+"?from=elsewhere&to=working", owner).Code).To(Equal(400))
		})

		It("refuses one checkpoint under two spellings", func() {
			Expect(database.SavePlanInitiatives(plan.ID, initiatives(9, 1), day(1)+5)).To(Succeed())
			ref := points()[1]["ref"].(string) // checkpoint:<id>
			padded := "checkpoint:00" + ref[len("checkpoint:"):]

			rec := get("/api/plan/"+plan.ID+"/history/compare?from="+ref+"&to="+padded, owner)

			Expect(rec.Code).To(Equal(400))
			Expect(rec.Body.String()).To(ContainSubstring("two different history points"))
		})

		It("returns the canonical ref for a padded one", func() {
			Expect(database.SavePlanInitiatives(plan.ID, initiatives(9, 1), day(1)+5)).To(Succeed())
			ref := points()[1]["ref"].(string)
			padded := "checkpoint:00" + ref[len("checkpoint:"):]

			body := object(get("/api/plan/"+plan.ID+"/history/compare?from="+padded+"&to=working", owner))

			Expect(body["from"].(map[string]any)["ref"]).To(Equal(ref))
		})

		It("does not read another plan's checkpoint by its id", func() {
			Expect(database.SavePlanInitiatives(plan.ID, initiatives(9, 1), day(1)+5)).To(Succeed())
			ref := points()[1]["ref"].(string)
			other := db.PlanRow{ID: newID(), Owner: owner.Sub, Name: "Second plan", HorizonWeeks: 26, CreatedAt: day(0), UpdatedAt: day(0)}
			Expect(database.CreatePlan(other)).To(Succeed())
			DeferCleanup(func() { _ = database.DeletePlan(other.ID) })

			Expect(get("/api/plan/"+other.ID+"/history/compare?from="+ref+"&to=working", owner).Code).To(Equal(400))
		})

		// FR-013
		It("follows the plan's access rule", func() {
			stranger := auth.Claims{Sub: "someone-else-" + newID(), Roles: []string{"manager"}}
			admin := auth.Claims{Sub: "admin-" + newID(), Roles: []string{"admin"}}

			Expect(get("/api/plan/"+plan.ID+"/history", stranger).Code).To(Equal(404))
			Expect(get("/api/plan/"+plan.ID+"/history", admin).Code).To(Equal(200))
		})

		It("accepts only GET", func() {
			rec := httptest.NewRecorder()
			srv.handlePlanItem(rec, httptest.NewRequest("POST", "/api/plan/"+plan.ID+"/history", nil), owner)

			Expect(rec.Code).To(Equal(405))
			Expect(rec.Body.String()).To(ContainSubstring("is not a route this server has"), "the shared refusal other plan routes use")
		})
	})
})
