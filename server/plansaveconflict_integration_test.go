package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"os"
	"strconv"
	"strings"

	"conway/server/auth"
	"conway/server/db"
	"conway/server/planning"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

// specs/042-plan-sharing.md:292 — Story 6: two people editing one plan. A save
// names the state it was made against and is refused when the plan has changed
// since, saying who changed it and when (Decision 6).
var _ = Describe("saving over a newer change", Label("database"), func() {
	var database *db.DB
	var srv *server
	var store *auth.Store
	var plan db.PlanRow
	var owner, first, second auth.Claims

	encode := func(v any) []byte { raw, err := json.Marshal(v); Expect(err).NotTo(HaveOccurred()); return raw }
	account := func(prefix string, roles ...string) auth.Claims {
		name := prefix + "-" + newID()
		store.Users[name] = &auth.User{Username: name, Roles: roles}
		return auth.Claims{Sub: name, Roles: roles}
	}
	at := func(sub string) string { return "/api/plan/" + plan.ID + sub }
	// send makes a request; against is the revision the save was made against,
	// or "" to send none.
	send := func(method, sub, body, against string, who auth.Claims) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, at(sub), strings.NewReader(body))
		if against != "" {
			req.Header.Set(planRevisionHeader, against)
		}
		rec := httptest.NewRecorder()
		srv.handlePlanItem(rec, req, who)
		return rec
	}
	opened := func(who auth.Claims) (map[string]any, string) {
		rec := send("GET", "", "", "", who)
		ExpectWithOffset(1, rec.Code).To(Equal(200), rec.Body.String())
		var v map[string]any
		ExpectWithOffset(1, json.Unmarshal(rec.Body.Bytes(), &v)).To(Succeed())
		return v, strconv.FormatInt(int64(v["revision"].(float64)), 10)
	}
	stored := func() *db.PlanRow {
		row, err := database.GetPlan(plan.ID)
		ExpectWithOffset(1, err).NotTo(HaveOccurred())
		return row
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
		store = auth.NewStore([]byte("conflict-spec-secret"))
		srv = &server{db: database, store: store, metrics: NewMetrics()}
		owner, first, second = account("conflict-owner", "manager"), account("conflict-first", "manager"), account("conflict-second", "manager")
		plan = db.PlanRow{ID: newID(), Owner: owner.Sub, Name: "Atlas and Beacon half-year", HorizonWeeks: 26, CapacityLoss: 0.1, CreatedAt: 1, UpdatedAt: 1}
		Expect(database.CreatePlan(plan)).To(Succeed())
		DeferCleanup(func() { _ = database.DeletePlan(plan.ID) })
		work := planning.TeamWork{Weeks: 4, Estimated: true, InPath: true}
		Expect(database.SavePlanTeams(plan.ID, encode([]planning.Team{{Name: "Atlas", Tracks: 2}, {Name: "Beacon", Tracks: 2}}), 2)).To(Succeed())
		Expect(database.SavePlanInitiatives(plan.ID, encode([]planning.Initiative{
			{Name: "Checkout redesign", StatedPriority: 1, Work: map[string]planning.TeamWork{"Atlas": work, "Beacon": work}},
		}), 3)).To(Succeed())
		for _, person := range []auth.Claims{first, second} {
			rec := send("PUT", "/access/people/"+person.Sub, `{"role":"edit"}`, "", owner)
			Expect(rec.Code).To(Equal(200), rec.Body.String())
		}
	})

	// AC 6.1
	It("refuses the second of two saves made against the same state, and says who and when", func() {
		_, seenByFirst := opened(first)
		_, seenBySecond := opened(second)
		Expect(seenBySecond).To(Equal(seenByFirst))

		saved := send("PATCH", "", `{"name":"Atlas and Beacon, first"}`, seenByFirst, first)
		Expect(saved.Code).To(Equal(200), saved.Body.String())
		Expect(saved.Header().Get(planRevisionHeader)).NotTo(Equal(seenByFirst))

		refused := send("PATCH", "", `{"name":"Atlas and Beacon, second"}`, seenBySecond, second)
		Expect(refused.Code).To(Equal(409))
		Expect(refused.Body.String()).To(HavePrefix("Not saved: " + first.Sub + " changed this plan on "))
		Expect(refused.Body.String()).To(ContainSubstring("Reload the plan"))
		Expect(refused.Body.String()).To(HaveSuffix("your entry is still on screen.\n"))
		// The page shows the first 200 characters of a refusal: a 64-character
		// name, such as a long email address, must leave the whole instruction readable.
		long := planChangedMessage(strings.Repeat("n", 51)+"@example.test", 1796779000, "someone-else")
		Expect(len(long)).To(BeNumerically("<=", 200), long)
		Expect(long).To(HaveSuffix("still on screen."))
		// The refusal does not hand over the newer revision: only reading the plan
		// again does, so a save repeated without a reload is refused again.
		Expect(refused.Header().Get(planRevisionHeader)).To(BeEmpty())
		Expect(send("PATCH", "", `{"name":"Atlas and Beacon, second"}`, seenBySecond, second).Code).To(Equal(409))
		Expect(refused.Header().Get(planChangedByHeader)).To(Equal(first.Sub))
		Expect(refused.Header().Get(planChangedAtHeader)).To(Equal(strconv.FormatInt(stored().UpdatedAt, 10)))
		Expect(stored().Name).To(Equal("Atlas and Beacon, first"))
	})

	It("accepts the refused save once it is made against the newer state", func() {
		_, seen := opened(second)
		Expect(send("PATCH", "", `{"name":"Atlas and Beacon, first"}`, seen, first).Code).To(Equal(200))
		Expect(send("PATCH", "", `{"capacityLoss":0.2}`, seen, second).Code).To(Equal(409))
		_, now := opened(second)
		Expect(send("PATCH", "", `{"capacityLoss":0.2}`, now, second).Code).To(Equal(200))
		Expect(stored().CapacityLoss).To(BeNumerically("~", 0.2))
		Expect(stored().Name).To(Equal("Atlas and Beacon, first"))
	})

	It("tells a person their own other window made the change", func() {
		_, seen := opened(first)
		Expect(send("PATCH", "", `{"name":"From one window"}`, seen, first).Code).To(Equal(200))
		refused := send("PATCH", "", `{"name":"From the other"}`, seen, first)
		Expect(refused.Code).To(Equal(409))
		Expect(refused.Body.String()).To(HavePrefix("Not saved: you changed this plan in another window on "))
	})

	It("gives every save a new revision the next save can be made against", func() {
		_, seen := opened(first)
		one := send("PATCH", "", `{"name":"One"}`, seen, first)
		Expect(one.Code).To(Equal(200))
		two := send("PATCH", "", `{"name":"Two"}`, one.Header().Get(planRevisionHeader), first)
		Expect(two.Code).To(Equal(200), two.Body.String())
		_, now := opened(second)
		Expect(now).To(Equal(two.Header().Get(planRevisionHeader)))
	})

	It("refuses a stale save on every route that changes the plan", func() {
		_, seen := opened(second)
		Expect(send("PATCH", "", `{"name":"Newer"}`, seen, first).Code).To(Equal(200))
		before := stored()
		for _, req := range [][3]string{
			{"PATCH", "", `{"name":"Stale"}`}, {"PATCH", "/initiatives", `{"initiatives":[]}`}, {"PATCH", "/scheduling", `{}`},
			{"PATCH", "/sites", `{}`}, {"PATCH", "/teams", `{}`}, {"POST", "/roster", `{}`}, {"POST", "/schedule/remedies/apply", `{}`},
		} {
			rec := send(req[0], req[1], req[2], seen, second)
			Expect(rec.Code).To(Equal(409), req[0]+" "+req[1]+": "+rec.Body.String())
			Expect(rec.Body.String()).To(ContainSubstring(first.Sub+" changed this plan"), req[0]+" "+req[1])
		}
		after := stored()
		Expect(after.Revision).To(Equal(before.Revision))
		Expect(after.Name).To(Equal("Newer"))
	})

	It("still accepts a save that names no state, and counts it as a change", func() {
		_, seen := opened(first)
		Expect(send("PATCH", "", `{"name":"No state named"}`, "", second).Code).To(Equal(200))
		row := stored()
		Expect(row.UpdatedBy).To(Equal(second.Sub))
		Expect(strconv.FormatInt(row.Revision, 10)).NotTo(Equal(seen))
		Expect(send("PATCH", "", `{"name":"Stale"}`, seen, first).Code).To(Equal(409))
	})

	It("refuses a state that is not a number and says what to do", func() {
		rec := send("PATCH", "", `{"name":"x"}`, "latest", first)
		Expect(rec.Code).To(Equal(400))
		Expect(rec.Body.String()).To(ContainSubstring("Reload the plan"))
		Expect(stored().Name).To(Equal(plan.Name))
	})

	It("does not count comments, versions or sharing as a change to the plan", func() {
		_, seen := opened(first)
		Expect(send("POST", "/comments", `{"body":"Is Beacon staffed for this?"}`, "", second).Code).To(Equal(201))
		Expect(send("POST", "/versions", `{"name":"Before the move"}`, "", second).Code).To(Equal(201))
		Expect(send("PUT", "/access/link", `{"role":"view"}`, "", owner).Code).To(Equal(200))
		Expect(send("PATCH", "", `{"capacityLoss":0.3}`, seen, first).Code).To(Equal(200))
		// And none of them is refused for being made against an older state.
		late := send("POST", "/comments", `{"body":"Seen."}`, seen, second)
		Expect(late.Code).To(Equal(201), late.Body.String())
		late = send("POST", "/versions", `{"name":"After the move"}`, seen, second)
		Expect(late.Code).To(Equal(201), late.Body.String())
		late = send("PUT", "/access/link", `{"role":"none"}`, seen, owner)
		Expect(late.Code).To(Equal(200), late.Body.String())
	})

	DescribeTable("which requests are saves of the plan's inputs",
		func(method, sub string, save bool) { Expect(planInputRoute(method, sub)).To(Equal(save)) },
		Entry(nil, "PATCH", "", true), Entry(nil, "DELETE", "", false), Entry(nil, "GET", "", false),
		Entry(nil, "POST", "teams", true), Entry(nil, "PATCH", "teams", true), Entry(nil, "POST", "roster", true),
		Entry(nil, "POST", "initiatives", true), Entry(nil, "PATCH", "initiatives", true),
		Entry(nil, "PATCH", "scheduling", true), Entry(nil, "PATCH", "sites", true), Entry(nil, "GET", "sites", false),
		Entry(nil, "POST", "schedule/remedies/apply", true), Entry(nil, "POST", "schedule/remedies/preview", false),
		Entry(nil, "POST", "initiatives/preview", false), Entry(nil, "POST", "initiatives/impact", false),
		Entry(nil, "POST", "schedule", false), Entry(nil, "POST", "simulate", false), Entry(nil, "POST", "baseline", false),
		Entry(nil, "POST", "versions", false), Entry(nil, "POST", "comments", false), Entry(nil, "PUT", "access/link", false),
		Entry(nil, "POST", "sources", false), Entry(nil, "POST", "scenario", false),
		Entry(nil, "POST", "sources/s1/apply", true), Entry(nil, "POST", "sources/s1/check", false),
		Entry(nil, "PATCH", "sources/s1", false), Entry(nil, "GET", "sources/s1/versions", false),
	)

	// An editor with no manager role is the one most likely to have a save refused.
	It("announces refused saves and comments to people without the manager role, once each", func() {
		ids := func(c auth.Claims) []string {
			out := []string{}
			for _, f := range srv.announcementCatalog(c) {
				out = append(out, f.ID)
			}
			return out
		}
		for _, who := range []auth.Claims{{Sub: "shared-editor"}, {Sub: "a-manager", Roles: []string{"manager"}}, {Sub: "an-admin", Roles: []string{"admin"}}} {
			seen := ids(who)
			Expect(seen).To(ContainElements("plan-save-conflict-v1", "plan-comments-v1"), who.Sub)
			Expect(seen).To(HaveLen(len(uniqueStrings(seen))), "no entry is listed twice")
		}
		Expect(ids(auth.Claims{Sub: "a-player", GameID: "g1"})).To(BeEmpty(), "a game sign-in is told nothing")
	})

	It("gives a plan in a list no state to save against", func() {
		Expect(stored().Revision).To(BeNumerically(">", 0), "the plan itself has a revision")
		listed := func(rows []db.PlanRow, err error) db.PlanRow {
			ExpectWithOffset(1, err).NotTo(HaveOccurred())
			for _, row := range rows {
				if row.ID == plan.ID {
					return row
				}
			}
			Fail("the plan is not in the list", 1)
			return db.PlanRow{}
		}
		for where, row := range map[string]db.PlanRow{
			"the owner's list": listed(database.ListPlans(owner.Sub, false)),
			"the shared list":  listed(database.ListSharedPlans(first.Sub)),
		} {
			Expect(row.Revision).To(BeZero(), where)
			raw, err := json.Marshal(row)
			Expect(err).NotTo(HaveOccurred())
			Expect(string(raw)).NotTo(ContainSubstring(`"revision"`), where+": a list row is read without its revision, and 0 would look like one")
		}
	})

	It("says only what is known when who changed the plan could not be read", func() {
		rec := httptest.NewRecorder()
		planChanged(rec, nil, first.Sub)
		Expect(rec.Code).To(Equal(409))
		Expect(strings.TrimSpace(rec.Body.String())).To(Equal("Not saved: this plan changed after you opened it, and who changed it could not be read. Reload the plan and make your change again; your entry is still on screen."))
		Expect(rec.Header().Get(planChangedAtHeader)).To(Equal("unknown"), "the page still offers Reload, and no time is invented")
		Expect(rec.Header().Get(planChangedByHeader)).To(BeEmpty())
	})

	// AC 6.2
	It("says who last changed the plan, on the plan and in its history", func() {
		_, seen := opened(first)
		Expect(send("PATCH", "", `{"name":"Renamed by the first editor"}`, seen, first).Code).To(Equal(200))
		view, _ := opened(second)
		Expect(view["updatedBy"]).To(Equal(first.Sub))

		rec := send("GET", "/history", "", "", second)
		Expect(rec.Code).To(Equal(200), rec.Body.String())
		var history struct {
			Points []map[string]any `json:"points"`
		}
		Expect(json.Unmarshal(rec.Body.Bytes(), &history)).To(Succeed())
		Expect(history.Points[0]["kind"]).To(Equal("working"))
		Expect(history.Points[0]["changedBy"]).To(Equal(first.Sub))

		// The comparison names the same person on the working plan.
		Expect(send("POST", "/versions", `{"name":"Before"}`, "", second).Code).To(Equal(201))
		Expect(send("PATCH", "", `{"capacityLoss":0.3}`, "", first).Code).To(Equal(200))
		rec = send("GET", "/history", "", "", second)
		Expect(json.Unmarshal(rec.Body.Bytes(), &history)).To(Succeed())
		ref := ""
		for _, point := range history.Points {
			if point["kind"] == "version" {
				ref = point["ref"].(string)
			}
		}
		Expect(ref).NotTo(BeEmpty())
		rec = send("GET", "/history/compare?from="+ref+"&to=working", "", "", second)
		Expect(rec.Code).To(Equal(200), rec.Body.String())
		Expect(rec.Body.String()).To(ContainSubstring(`"changedBy":"` + first.Sub + `"`))
	})

	It("does not count the site table Conway works out on a read as a change", func() {
		_, seen := opened(first)
		before := stored()
		for range 2 {
			Expect(send("GET", "/sites", "", "", second).Code).To(Equal(200))
		}
		after := stored()
		Expect(after.Revision).To(Equal(before.Revision))
		Expect(after.UpdatedAt).To(Equal(before.UpdatedAt), "reading the sites is not a change, so the time of the last change stays")
		Expect(after.UpdatedBy).To(Equal(before.UpdatedBy))
		Expect(send("PATCH", "", `{"name":"Still current"}`, seen, first).Code).To(Equal(200))
	})

	It("keeps the row in step when a proposed change is applied, and never over a newer one", func() {
		a, b := stored(), stored()
		a.Editor, b.Editor = first.Sub, second.Sub
		Expect(database.SavePlanProposalIfUnchanged(a, a.Teams, a.Initiatives, 60)).To(Succeed())
		row := stored()
		Expect(a.Revision).To(Equal(row.Revision), "the answer must carry the revision the plan is now at")
		Expect(row.Revision).To(Equal(b.Revision + 1))
		Expect(row.UpdatedBy).To(Equal(first.Sub))
		Expect(database.Writer(b).Meta("From b", 26, 0.1, 61)).To(MatchError(db.ErrPlanChanged))
	})

	// A teams workbook carries its sites. Both are stored in one change, so a
	// refused upload leaves neither behind.
	It("stores an uploaded roster's teams and sites together, or neither", func() {
		before, held := stored(), stored()
		held.Editor = second.Sub
		Expect(database.Writer(&db.PlanRow{ID: plan.ID, Editor: first.Sub}).Meta("Renamed meanwhile", before.HorizonWeeks, before.CapacityLoss, 80)).To(Succeed())
		Expect(database.Writer(held).TeamsAndSites([]byte(`[{"name":"Replaced"}]`), []byte(`[{"name":"Elsewhere"}]`), 81)).To(MatchError(db.ErrPlanChanged))
		after := stored()
		Expect(after.Teams).To(MatchJSON(before.Teams))
		Expect(string(after.Sites)).To(Equal(string(before.Sites)))

		current := stored()
		current.Editor = second.Sub
		Expect(database.Writer(current).TeamsAndSites([]byte(`[{"name":"Replaced"}]`), []byte(`[{"name":"Elsewhere"}]`), 82)).To(Succeed())
		after = stored()
		Expect(after.Teams).To(MatchJSON(`[{"name":"Replaced"}]`))
		Expect(after.Sites).To(MatchJSON(`[{"name":"Elsewhere"}]`))
		Expect(after.Revision).To(Equal(current.Revision), "one change, one step")
		Expect(after.Revision).To(Equal(before.Revision + 2))
	})

	// The inputs can match while the plan has moved on: a rename changes none of them.
	It("refuses a proposed change against a plan renamed since it was read", func() {
		held := stored()
		held.Editor = second.Sub
		Expect(database.Writer(&db.PlanRow{ID: plan.ID, Editor: first.Sub}).Meta("Renamed meanwhile", held.HorizonWeeks, held.CapacityLoss, 70)).To(Succeed())
		Expect(database.SavePlanProposalIfUnchanged(held, held.Teams, held.Initiatives, 71)).To(MatchError(db.ErrPlanChanged))
		Expect(stored().UpdatedBy).To(Equal(first.Sub))
	})

	It("names nobody when the change that got in the way cannot be read", func() {
		Expect(planChangedMessage("", 1796779000, second.Sub)).To(HavePrefix("Not saved: this plan was changed on "))
	})

	It("refuses the later of two writes that loaded the same stored row", func() {
		a, b := stored(), stored()
		a.Editor, b.Editor = first.Sub, second.Sub
		Expect(database.Writer(a).Meta("From a", 26, 0.1, 50)).To(Succeed())
		Expect(database.Writer(b).Meta("From b", 26, 0.1, 51)).To(MatchError(db.ErrPlanChanged))
		Expect(stored().Name).To(Equal("From a"))
		Expect(a.Revision).To(Equal(stored().Revision))
		Expect(fmt.Sprint(stored().UpdatedBy)).To(Equal(first.Sub))
	})
})

func uniqueStrings(in []string) map[string]bool {
	out := map[string]bool{}
	for _, v := range in {
		out[v] = true
	}
	return out
}
