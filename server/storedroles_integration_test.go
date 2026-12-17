package main

import (
	"context"
	"net/http/httptest"
	"os"
	"strings"

	"conway/server/auth"
	"conway/server/db"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

// specs/042-plan-sharing.md:774 — Decision 13: a change to a plan's reviews,
// review actions, ready queue or linked sheets needs the roles stored for
// the account now, not only the roles the session was issued with.
var _ = Describe("owner-only changes after a role is removed", Label("database"), func() {
	var database *db.DB
	var srv *server
	var plan db.PlanRow
	var owner, admin auth.Claims
	var ownerRoles, adminRoles func(roles ...string)

	call := func(method, sub, body string, who auth.Claims) *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		srv.handlePlanItem(rec, httptest.NewRequest(method, "/api/plan/"+plan.ID+sub, strings.NewReader(body)), who)
		return rec
	}
	// One change on each owner-only route. The bodies are deliberately
	// empty: a request that passes the access check is then refused for its
	// content, which is enough to tell the two apart and stores nothing.
	changes := []struct{ what, method, sub string }{
		{"completing a weekly review", "POST", "/reviews"},
		{"moving a review action on", "POST", "/decisions/missing/transitions"},
		{"recording a review action", "POST", "/decisions"},
		{"deciding the ready queue", "POST", "/ready-queue/decisions"},
		{"linking a sheet", "POST", "/sources"},
		{"checking a linked sheet", "POST", "/sources/missing/check"},
		{"applying a linked sheet", "POST", "/sources/missing/apply"},
	}
	expectStale := func(rec *httptest.ResponseRecorder, what string) {
		GinkgoHelper()
		Expect(rec.Code).To(Equal(403), what+": "+rec.Body.String())
		Expect(rec.Body.String()).To(And(
			ContainSubstring("access has changed"),
			ContainSubstring("Nothing was saved"),
			ContainSubstring("Sign in again"),
			ContainSubstring("ask an administrator"),
		), what)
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
		srv = &server{db: database, store: auth.NewStore([]byte("stored-role-spec-secret")), metrics: NewMetrics()}
		owner = auth.Claims{Sub: "role-owner-" + newID(), Roles: []string{"manager"}}
		admin = auth.Claims{Sub: "role-admin-" + newID(), Roles: []string{"admin"}}
		ownerRoles, adminRoles = storedAccount(owner.Sub, "manager"), storedAccount(admin.Sub, "admin")
		plan = db.PlanRow{ID: newID(), Owner: owner.Sub, Name: "Atlas and Beacon half-year", HorizonWeeks: 26, CapacityLoss: 0.1, CreatedAt: 1, UpdatedAt: 1}
		Expect(database.CreatePlan(plan)).To(Succeed())
		DeferCleanup(func() { _ = database.DeletePlan(plan.ID) })
	})

	It("lets the owner and an administrator through while their stored roles still allow it", func() {
		for _, change := range changes {
			Expect(call(change.method, change.sub, `{}`, owner).Code).NotTo(Equal(403), change.what+" as the owner")
			Expect(call(change.method, change.sub, `{}`, admin).Code).NotTo(Equal(403), change.what+" as an administrator")
		}
	})

	It("refuses the owner once their manager role is removed, and says what to do", func() {
		ownerRoles("facilitator")
		for _, change := range changes {
			expectStale(call(change.method, change.sub, `{}`, owner), change.what)
		}
	})

	It("refuses an administrator once their administrator role is removed", func() {
		adminRoles("manager")
		for _, change := range changes {
			expectStale(call(change.method, change.sub, `{}`, admin), change.what)
		}
	})

	It("refuses a session whose account no longer exists", func() {
		ghost := auth.Claims{Sub: "role-ghost-" + newID(), Roles: []string{"admin"}}
		for _, change := range changes {
			expectStale(call(change.method, change.sub, `{}`, ghost), change.what)
		}
	})

	It("lets the owner through again once the role is restored", func() {
		ownerRoles()
		expectStale(call("POST", "/reviews", `{}`, owner), "with no roles")
		ownerRoles("manager")
		Expect(call("POST", "/reviews", `{}`, owner).Code).NotTo(Equal(403))
	})

	It("still lets the owner read these views after losing the role", func() {
		ownerRoles("facilitator")
		for _, sub := range []string{"/reviews", "/ready-queue", "/sources", "/decisions"} {
			Expect(call("GET", sub, "", owner).Code).NotTo(Equal(403), sub)
		}
	})

	// The roles the session carries are not used again after the check: an
	// administrator claim that was removed must not open another person's
	// private capture either.
	It("judges a capture named in a review action by the stored roles, not the session's", func() {
		other := auth.Claims{Sub: "role-other-" + newID(), Roles: []string{"manager"}}
		snap := db.SnapshotRow{ID: newID(), Owner: other.Sub, Name: "Atlas capture", Source: "jira", CreatedAt: 1}
		Expect(database.CreateSnapshot(snap)).To(Succeed())
		DeferCleanup(func() { _ = database.DeleteSnapshot(snap.ID) })
		Expect(database.SavePlanInitiatives(plan.ID, []byte(`[]`), 2)).To(Succeed())
		body := `{"action":"Move Beacon's work","owner":"Dana","rationale":"Atlas is over capacity","reviewDate":"2026-12-01","snapshotId":"` + snap.ID + `"}`

		was := auth.Claims{Sub: owner.Sub, Roles: []string{"manager", "admin"}}
		rec := call("POST", "/decisions", body, was)
		Expect(rec.Code).To(Equal(404), rec.Body.String())
		Expect(rec.Body.String()).To(ContainSubstring("Snapshot not found or inaccessible."))

		ownerRoles("manager", "admin")
		rec = call("POST", "/decisions", body, was)
		Expect(rec.Code).To(Equal(200), rec.Body.String())
		listed := call("GET", "/decisions", "", was)
		Expect(listed.Code).To(Equal(200))
		Expect(listed.Body.String()).To(And(ContainSubstring(snap.ID), ContainSubstring("Atlas is over capacity")))
	})

	It("keeps the existing answer for a session that never had manager access", func() {
		plain := auth.Claims{Sub: owner.Sub}
		rec := call("POST", "/reviews", `{}`, plain)
		Expect(rec.Code).To(Equal(403), rec.Body.String())
		Expect(rec.Body.String()).NotTo(ContainSubstring("access has changed"))
	})
})
