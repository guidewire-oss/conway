package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"

	"conway/server/auth"
	"conway/server/db"
	"conway/server/planning"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

// specs/042-plan-sharing.md:182 — AC 3.3a: a shared plan's weekly review,
// ready queue, linked sheets, evidence, forecasts and assistant are read by
// every role and changed only by the owner and administrators.
var _ = Describe("reading a shared plan's reviews, queue, sheets, forecasts and assistant", Label("database"), func() {
	var database *db.DB
	var srv *server
	var store *auth.Store
	var plan db.PlanRow
	var owner, admin, editor, commenter, viewer, stranger auth.Claims

	encode := func(v any) []byte { raw, err := json.Marshal(v); Expect(err).NotTo(HaveOccurred()); return raw }
	account := func(prefix string, roles ...string) auth.Claims {
		name := prefix + "-" + newID()
		store.Users[name] = &auth.User{Username: name, Roles: roles}
		return auth.Claims{Sub: name, Roles: roles}
	}
	call := func(method, sub, body string, who auth.Claims) *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		srv.handlePlanItem(rec, httptest.NewRequest(method, "/api/plan/"+plan.ID+sub, strings.NewReader(body)), who)
		return rec
	}
	shared := func() map[string]auth.Claims {
		return map[string]auth.Claims{"view": viewer, "comment": commenter, "edit": editor}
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
		store = auth.NewStore([]byte("shared-reading-spec-secret"))
		srv = &server{db: database, store: store, metrics: NewMetrics()}
		owner, admin = account("reading-owner", "manager"), account("reading-admin", "admin")
		// The people a plan is shared with hold no other Conway role.
		editor, commenter, viewer, stranger = account("reading-editor"), account("reading-writer"), account("reading-reader"), account("reading-stranger")
		plan = db.PlanRow{ID: newID(), Owner: owner.Sub, Name: "Atlas and Beacon half-year", HorizonWeeks: 26, CapacityLoss: 0.1, CreatedAt: 1, UpdatedAt: 1}
		Expect(database.CreatePlan(plan)).To(Succeed())
		DeferCleanup(func() { _ = database.DeletePlan(plan.ID) })
		work := planning.TeamWork{Weeks: 4, Estimated: true, InPath: true}
		Expect(database.SavePlanTeams(plan.ID, encode([]planning.Team{{Name: "Atlas", Tracks: 2}, {Name: "Beacon", Tracks: 2}}), 2)).To(Succeed())
		Expect(database.SavePlanInitiatives(plan.ID, encode([]planning.Initiative{
			{Name: "Checkout redesign", StatedPriority: 1, Work: map[string]planning.TeamWork{"Atlas": work, "Beacon": work}},
			{Name: "Search relevance", StatedPriority: 2, Work: map[string]planning.TeamWork{"Beacon": work}},
		}), 3)).To(Succeed())
		for role, person := range shared() {
			rec := call("PUT", "/access/people/"+url.PathEscape(person.Sub), fmt.Sprintf(`{"role":%q}`, role), owner)
			Expect(rec.Code).To(Equal(200), rec.Body.String())
		}
	})

	DescribeTable("every role reads",
		func(method, sub, body string) {
			for role, person := range shared() {
				rec := call(method, sub, body, person)
				Expect(rec.Code).To(Equal(200), "%s %s as %s: %s", method, sub, role, rec.Body.String())
			}
		},
		Entry("the weekly reviews", "GET", "/reviews", ""),
		Entry("the review decisions", "GET", "/decisions", ""),
		Entry("the ready queue", "GET", "/ready-queue?asOfWeek=1&team=Beacon", ""),
		Entry("the linked sheets", "GET", "/sources", ""),
		Entry("the recorded forecasts", "GET", "/predictions", ""),
		Entry("a forecast computed from the saved plan", "POST", "/forecast", `{"lowerFactor":0.8,"upperFactor":1.3,"disruption":0.1}`),
		// A preview is a calculation that stores nothing (FR-008).
		Entry("a preview of a weekly review", "POST", "/reviews/preview", `{"reviewDate":"2027-01-08","timezone":"UTC"}`),
		Entry("what the assistant can answer", "GET", "/assistant", ""),
		Entry("the assistant's account of the schedule", "POST", "/assistant", `{"task":"schedule","initiative":"Checkout redesign"}`),
	)

	DescribeTable("only the owner or an administrator may",
		func(what, method, sub string) {
			for role, person := range shared() {
				rec := call(method, sub, `{}`, person)
				Expect(rec.Code).To(Equal(403), "%s %s as %s: %s", method, sub, role, rec.Body.String())
				Expect(rec.Body.String()).To(And(ContainSubstring("Only the plan's owner, "+owner.Sub+", or an administrator can "+what),
					ContainSubstring("You have the "+role+" role")), "the refusal says who can and what the reader's role is")
			}
		},
		Entry("complete a review", "complete a weekly review", "POST", "/reviews"),
		Entry("record a review decision", "record or change a review decision", "POST", "/decisions"),
		Entry("confirm queue work", "confirm or decide the next work", "POST", "/ready-queue/confirmations"),
		Entry("decide queue work", "confirm or decide the next work", "POST", "/ready-queue/decisions"),
		Entry("link a sheet", "link, check, apply or change a linked sheet", "POST", "/sources"),
		Entry("check a linked sheet", "link, check, apply or change a linked sheet", "POST", "/sources/s1/check"),
		Entry("unlink a sheet", "link, check, apply or change a linked sheet", "DELETE", "/sources/s1"),
		Entry("record a forecast", "record or assess a forecast", "POST", "/predictions"),
	)

	It("lets an administrator read the same views on a plan they do not own", func() {
		for _, sub := range []string{"/reviews", "/decisions", "/sources", "/ready-queue?asOfWeek=1&team=Beacon"} {
			rec := call("GET", sub, "", admin)
			Expect(rec.Code).To(Equal(200), "%s: %s", sub, rec.Body.String())
		}
	})

	It("answers a person the plan is not shared with as if the plan were absent", func() {
		for _, sub := range []string{"/reviews", "/decisions", "/ready-queue?asOfWeek=1", "/sources", "/predictions", "/assistant", "/actuals?snapshot=x"} {
			rec := call("GET", sub, "", stranger)
			Expect(rec.Code).To(Equal(404), "%s: %s", sub, rec.Body.String())
			Expect(rec.Body.String()).To(ContainSubstring(planNotFound))
		}
		Expect(call("POST", "/forecast", `{}`, stranger).Code).To(Equal(404))
	})

	// A free-text question goes to an outside provider; a shared reader keeps
	// the guided questions, which Conway answers itself.
	It("keeps free-text assistant questions for the owner, and says so", func() {
		for role, person := range shared() {
			rec := call("POST", "/assistant", `{"task":"question","question":"When does checkout land?","allowExternal":true}`, person)
			Expect(rec.Code).To(Equal(403), role)
			Expect(rec.Body.String()).To(And(ContainSubstring("outside provider"), ContainSubstring(owner.Sub), ContainSubstring("guided question")))
		}
	})

	It("tells a reader whether the assistant will take their free-text question", func() {
		var seen map[string]any
		rec := call("GET", "/assistant", "", viewer)
		Expect(rec.Code).To(Equal(200), rec.Body.String())
		Expect(json.Unmarshal(rec.Body.Bytes(), &seen)).To(Succeed())
		Expect(seen).To(HaveKeyWithValue("externalAvailable", false))
		Expect(seen["externalDisclosure"]).To(And(ContainSubstring("Guided questions are answered within Conway"),
			ContainSubstring("only the plan's owner or an administrator can send one")), "a reader is not told their question goes to a provider")
		Expect(seen["externalDisclosure"]).NotTo(ContainSubstring("receives your question"))
		Expect(call("GET", "/assistant", "", owner).Code).To(BeElementOf(200, 403), "the owner's answer is unchanged by this")
	})

	// A recorded forecast keeps the access of the capture it was made from
	// (specs/028-portfolio-forecasts.md:196): one a reader cannot open is not
	// listed for them either.
	It("lists for a reader only the recorded forecasts whose capture they can open", func() {
		private := db.SnapshotRow{ID: newID(), Owner: owner.Sub, Name: "Owner's private capture", Source: "jira", CreatedAt: 1}
		public := db.SnapshotRow{ID: newID(), Owner: owner.Sub, Name: "Shared capture", Source: "jira", Public: true, CreatedAt: 1}
		for _, snap := range []db.SnapshotRow{private, public} {
			Expect(database.CreateSnapshot(snap)).To(Succeed())
			DeferCleanup(func() { _ = database.DeleteSnapshot(snap.ID) })
		}
		Expect(database.SetSnapshotPublic(public.ID, true)).To(Succeed())
		row, err := database.GetPlan(plan.ID)
		Expect(err).NotTo(HaveOccurred())
		for i, v := range []db.PredictionRow{
			{ID: newID(), Name: "From the private capture", SnapshotID: private.ID},
			{ID: newID(), Name: "From the shared capture", SnapshotID: public.ID},
		} {
			v.IssuedAt, v.RequestHash, v.Data = int64(10+i), newID(), []byte(`{}`)
			saved, err := database.SavePrediction(context.Background(), row, v)
			Expect(err).NotTo(HaveOccurred())
			Expect(saved).To(BeTrue())
		}
		names := func(who auth.Claims) []string {
			rec := call("GET", "/predictions", "", who)
			ExpectWithOffset(1, rec.Code).To(Equal(200), rec.Body.String())
			var listed struct {
				Predictions []db.PredictionRow `json:"predictions"`
			}
			ExpectWithOffset(1, json.Unmarshal(rec.Body.Bytes(), &listed)).To(Succeed())
			out := []string{}
			for _, p := range listed.Predictions {
				out = append(out, p.Name)
			}
			return out
		}
		for role, person := range shared() {
			Expect(names(person)).To(ConsistOf("From the shared capture"), role)
		}
		all, err := database.Predictions(context.Background(), plan.ID, 0)
		Expect(err).NotTo(HaveOccurred())
		Expect(all).To(HaveLen(2), "both are stored")
		kept, err := srv.openablePredictions(all, admin)
		Expect(err).NotTo(HaveOccurred())
		Expect(kept).To(HaveLen(2), "an administrator can open either capture")
	})

	It("announces the change to a person with no manager role and to a manager", func() {
		for _, who := range []auth.Claims{viewer, owner} {
			ids := []string{}
			for _, f := range srv.announcementCatalog(who) {
				ids = append(ids, f.ID)
			}
			Expect(ids).To(ContainElement("plan-shared-reading-v1"), who.Sub)
		}
	})

	// Snapshots are not shared with a plan (spec 042 non-goals): evidence a
	// reader cannot open themselves stays closed, and the answer says why.
	It("refuses evidence the reader cannot open themselves, with the reason", func() {
		snap := db.SnapshotRow{ID: newID(), Owner: owner.Sub, Name: "Owner's private capture", Source: "jira", CreatedAt: 1}
		Expect(database.CreateSnapshot(snap)).To(Succeed())
		DeferCleanup(func() { _ = database.DeleteSnapshot(snap.ID) })
		rec := call("GET", "/actuals?snapshot="+snap.ID, "", viewer)
		Expect(rec.Code).To(Equal(404), rec.Body.String())
		Expect(rec.Body.String()).To(And(ContainSubstring("private to the person who imported it"), ContainSubstring("public")))
	})
})
