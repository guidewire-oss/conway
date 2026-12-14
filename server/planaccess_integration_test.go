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
	"conway/server/oidc"
	"conway/server/planning"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

// specs/042-plan-sharing.md:43 — Story 1: an owner shares a plan with named
// people, each with one role, and stays in control of who can open it.
var _ = Describe("plan sharing", Label("database"), func() {
	var database *db.DB
	var srv *server
	var store *auth.Store
	var plan db.PlanRow
	var owner, admin auth.Claims

	encode := func(v any) []byte { raw, err := json.Marshal(v); Expect(err).NotTo(HaveOccurred()); return raw }
	account := func(prefix string, roles ...string) auth.Claims {
		name := prefix + "-" + newID()
		store.Users[name] = &auth.User{Username: name, Roles: roles}
		return auth.Claims{Sub: name, Roles: roles}
	}
	call := func(method, path, body string, who auth.Claims) *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		srv.handlePlanItem(rec, httptest.NewRequest(method, path, strings.NewReader(body)), who)
		return rec
	}
	at := func(sub string) string { return "/api/plan/" + plan.ID + sub }
	share := func(by auth.Claims, person, role string) *httptest.ResponseRecorder {
		return call("PUT", at("/access/people/"+url.PathEscape(person)), fmt.Sprintf(`{"role":%q}`, role), by)
	}
	shared := func(person, role string) {
		rec := share(owner, person, role)
		ExpectWithOffset(1, rec.Code).To(Equal(200), rec.Body.String())
	}
	object := func(rec *httptest.ResponseRecorder) map[string]any {
		ExpectWithOffset(1, rec.Code).To(Equal(200), rec.Body.String())
		var v map[string]any
		ExpectWithOffset(1, json.Unmarshal(rec.Body.Bytes(), &v)).To(Succeed())
		return v
	}
	listed := func(who auth.Claims) []map[string]any {
		rec := httptest.NewRecorder()
		srv.handlePlans(rec, httptest.NewRequest("GET", "/api/plan", nil), who)
		ExpectWithOffset(1, rec.Code).To(Equal(200), rec.Body.String())
		var rows []map[string]any
		ExpectWithOffset(1, json.Unmarshal(rec.Body.Bytes(), &rows)).To(Succeed())
		return rows
	}
	mine := func(who auth.Claims) map[string]any {
		for _, row := range listed(who) {
			if row["id"] == plan.ID {
				return row
			}
		}
		return nil
	}
	people := func() []map[string]any {
		out := []map[string]any{}
		for _, raw := range object(call("GET", at("/access"), "", owner))["people"].([]any) {
			out = append(out, raw.(map[string]any))
		}
		return out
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
		store = auth.NewStore([]byte("share-spec-secret"))
		srv = &server{db: database, store: store, metrics: NewMetrics()}
		owner, admin = account("share-owner", "manager"), account("share-admin", "admin")
		plan = db.PlanRow{ID: newID(), Owner: owner.Sub, Name: "Atlas and Beacon half-year", HorizonWeeks: 26, CapacityLoss: 0.1, CreatedAt: 1, UpdatedAt: 1}
		Expect(database.CreatePlan(plan)).To(Succeed())
		DeferCleanup(func() { _ = database.DeletePlan(plan.ID) })
		work := planning.TeamWork{Weeks: 4, Estimated: true, InPath: true}
		Expect(database.SavePlanTeams(plan.ID, encode([]planning.Team{{Name: "Atlas", Tracks: 2}, {Name: "Beacon", Tracks: 2}}), 2)).To(Succeed())
		Expect(database.SavePlanInitiatives(plan.ID, encode([]planning.Initiative{
			{Name: "Checkout redesign", StatedPriority: 1, Work: map[string]planning.TeamWork{"Atlas": work, "Beacon": work}},
		}), 3)).To(Succeed())
	})

	Describe("sharing with a named person", func() {
		// AC 1.1, AC 3.7
		It("gives the person the role and lists the plan as shared with them", func() {
			reader := account("share-reader", "manager")
			rec := share(owner, strings.ToUpper(reader.Sub), "view")

			Expect(object(rec)).To(And(HaveKeyWithValue("person", reader.Sub), HaveKeyWithValue("pending", false)),
				"the name is stored as the account spells it")
			Expect(people()).To(ConsistOf(And(HaveKeyWithValue("person", reader.Sub), HaveKeyWithValue("role", "view"),
				HaveKeyWithValue("via", "named"), HaveKeyWithValue("grantedBy", owner.Sub))))
			Expect(mine(reader)).To(And(HaveKeyWithValue("access", "view"), HaveKeyWithValue("sharedBy", owner.Sub)))
			Expect(mine(owner)).To(HaveKeyWithValue("access", "owner"))
			Expect(mine(owner)).NotTo(HaveKey("sharedBy"))
			opened := object(call("GET", at(""), "", reader))
			Expect(opened).To(And(HaveKeyWithValue("access", "view"), HaveKeyWithValue("sharedBy", owner.Sub)), "the open plan says the role (AC 3.4)")
		})

		// AC 1.3
		It("refuses a name with no account when single sign-on is off, and says what to do", func() {
			rec := share(owner, "nobody-"+newID(), "view")

			Expect(rec.Code).To(Equal(400))
			Expect(rec.Body.String()).To(And(ContainSubstring("No Conway account is named"), ContainSubstring("must be given an account first")))
			Expect(people()).To(BeEmpty())
		})

		// AC 1.2
		It("keeps a share for an address waiting until that person first signs in", func() {
			srv.oidc = &oidc.Provider{}
			address := "Dana." + newID() + "@example.com"

			Expect(object(share(owner, address, "edit"))).To(And(HaveKeyWithValue("person", strings.ToLower(address)), HaveKeyWithValue("pending", true)))
			Expect(people()).To(ConsistOf(HaveKeyWithValue("pending", true)))
			rec := share(owner, "no-such-name-"+newID(), "view")
			Expect(rec.Code).To(Equal(400))
			Expect(rec.Body.String()).To(ContainSubstring("Enter the person's email address"))

			// The first sign-in creates the account under the address.
			dana := auth.Claims{Sub: strings.ToLower(address)}
			store.Users[dana.Sub] = &auth.User{Username: dana.Sub, SSO: true}
			Expect(people()).To(ConsistOf(HaveKeyWithValue("pending", false)))
			Expect(object(call("GET", at(""), "", dana))).To(HaveKeyWithValue("access", "edit"))
		})

		// AC 1.4
		It("opens that plan, and nothing else, to a person with no other role", func() {
			guest := account("share-guest")
			shared(guest.Sub, "view")

			Expect(listed(guest)).To(ConsistOf(HaveKeyWithValue("id", plan.ID)))
			Expect(call("GET", at("/history"), "", guest).Code).To(Equal(200))
			rec := httptest.NewRecorder()
			srv.handlePlans(rec, httptest.NewRequest("POST", "/api/plan", strings.NewReader(`{"name":"Mine"}`)), guest)
			Expect(rec.Code).To(Equal(403))
			Expect(rec.Body.String()).To(And(ContainSubstring("needs the manager role"), ContainSubstring("Ask an administrator")))
			copyRec := call("POST", at("/scenario"), `{"name":"My copy"}`, guest)
			Expect(copyRec.Code).To(Equal(403))
			Expect(copyRec.Body.String()).To(ContainSubstring("needs the manager role"))
		})

		It("refuses a role it does not know, the owner as a person, and a name with spaces", func() {
			reader := account("share-reader", "manager")
			for body, want := range map[*httptest.ResponseRecorder]string{
				share(owner, reader.Sub, "admin"):  "choose the role",
				share(owner, owner.Sub, "view"):    "owns this plan and already has full access",
				share(owner, "two people", "view"): "cannot contain spaces",
			} {
				Expect(body.Code).To(Equal(400), body.Body.String())
				Expect(body.Body.String()).To(ContainSubstring(want))
			}
			Expect(people()).To(BeEmpty())
		})

		// NFR-004
		It("stops at 200 named people and says how to make room", func() {
			for i := 0; i < planShareLimit; i++ {
				_, err := database.PutShare(plan.ID, fmt.Sprintf("person-%03d", i), db.RoleView, owner.Sub, 10, planShareLimit)
				Expect(err).NotTo(HaveOccurred())
			}
			late := account("share-late", "manager")

			rec := share(owner, late.Sub, "view")

			Expect(rec.Code).To(Equal(409))
			Expect(rec.Body.String()).To(And(ContainSubstring("already shared with 200 named people, the most a plan can have"),
				ContainSubstring(late.Sub+" was not added"), ContainSubstring("Remove someone under Share first")))
			Expect(mine(late)).To(BeNil())
			Expect(share(owner, "person-000", "edit").Code).To(Equal(200), "a role change at the limit still works")
			access := object(call("GET", at("/access"), "", owner))
			Expect(access).To(And(HaveKeyWithValue("named", float64(planShareLimit)), HaveKeyWithValue("limit", float64(planShareLimit))))
		})
	})

	Describe("what each role may do", func() {
		var viewer, editor auth.Claims
		BeforeEach(func() {
			viewer, editor = account("share-viewer", "manager"), account("share-editor", "manager")
			shared(viewer.Sub, "view")
			shared(editor.Sub, "edit")
		})

		// AC 3.1, AC 3.6
		It("lets a viewer read and try things out", func() {
			for _, path := range []string{"", "/history", "/history/scores", "/baseline", "/sites", "/access", "/sample/initiatives.xlsx"} {
				Expect(call("GET", at(path), "", viewer).Code).To(Equal(200), path)
			}
			Expect(call("POST", at("/schedule"), `{}`, viewer).Code).To(Equal(200))
			Expect(call("POST", at("/simulate"), `{"levers":[]}`, viewer).Code).To(Equal(200))
		})

		It("does not store anything when a viewer reads the plan's sites", func() {
			before, err := database.GetPlan(plan.ID)
			Expect(err).NotTo(HaveOccurred())

			Expect(call("GET", at("/sites"), "", viewer).Code).To(Equal(200))

			after, err := database.GetPlan(plan.ID)
			Expect(err).NotTo(HaveOccurred())
			Expect(after.UpdatedAt).To(Equal(before.UpdatedAt))
			Expect(after.Sites).To(Equal(before.Sites))
		})

		// AC 3.5, FR-011
		It("refuses a viewer's change with their role, what it allows and who can change it", func() {
			for _, req := range [][3]string{
				{"POST", "/versions", `{"name":"Mine"}`}, {"PATCH", "/scheduling", `{}`}, {"PATCH", "/initiatives", `{}`},
				{"PATCH", "", `{"name":"Renamed"}`}, {"PATCH", "/sites", `{}`}, {"POST", "/schedule/remedies/apply", `{}`},
				{"POST", "/teams", ``}, {"POST", "/initiatives", ``}, {"POST", "/roster", `{}`}, {"PATCH", "/teams", `{}`},
			} {
				rec := call(req[0], at(req[1]), req[2], viewer)
				Expect(rec.Code).To(Equal(403), req[0]+" "+req[1])
				Expect(rec.Body.String()).To(And(ContainSubstring("You have the view role on this plan"),
					ContainSubstring("read the plan and try changes without saving them"),
					ContainSubstring("needs the edit role"), ContainSubstring("Ask the plan's owner, "+owner.Sub)), req[0]+" "+req[1])
			}
			after, err := database.GetPlan(plan.ID)
			Expect(err).NotTo(HaveOccurred())
			Expect(after.Name).To(Equal(plan.Name))
		})

		// AC 3.3
		It("lets an editor change the plan and save versions", func() {
			Expect(call("PATCH", at(""), `{"name":"Atlas and Beacon, revised"}`, editor).Code).To(Equal(200))
			Expect(call("POST", at("/versions"), `{"name":"Editor's option"}`, editor).Code).To(Equal(201))
			after, err := database.GetPlan(plan.ID)
			Expect(err).NotTo(HaveOccurred())
			Expect(after.Name).To(Equal("Atlas and Beacon, revised"))
		})

		// AC 1.4, AC 3.3: the edit role is enough on its own.
		It("lets an editor with no other role in Conway change the plan", func() {
			plain := account("share-plain-editor")
			shared(plain.Sub, "edit")
			Expect(call("PATCH", at(""), `{"capacityLoss":0.25}`, plain).Code).To(Equal(200))
			Expect(call("POST", at("/versions"), `{"name":"Plain editor's option"}`, plain).Code).To(Equal(201))
			rec := call("DELETE", at(""), "", plain)
			Expect(rec.Code).To(Equal(403))
			Expect(rec.Body.String()).To(ContainSubstring("Only the plan's owner"))
		})

		// AC 1.5, AC 3.3, FR-004
		It("keeps sharing, deleting and agreements with the owner, and says so", func() {
			other := account("share-other", "manager")
			for req, what := range map[[3]string]string{
				{"PUT", "/access/people/" + other.Sub, `{"role":"view"}`}: "share this plan or change who can open it",
				{"DELETE", "/access/people/" + viewer.Sub, ``}:            "share this plan or change who can open it",
				{"PUT", "/access/link", `{"role":"view"}`}:                "share this plan or change who can open it",
				{"DELETE", "", ``}:                         "delete this plan",
				{"POST", "/baseline", `{"name":"Agreed"}`}: "save, change or delete an agreement",
			} {
				rec := call(req[0], at(req[1]), req[2], editor)
				Expect(rec.Code).To(Equal(403), req[0]+" "+req[1])
				Expect(rec.Body.String()).To(And(ContainSubstring("Only the plan's owner, "+owner.Sub+", or an administrator can "+what),
					ContainSubstring("You have the edit role on this plan")), req[0]+" "+req[1])
			}
			Expect(people()).To(HaveLen(2))
			Expect(mine(other)).To(BeNil())
		})

		// A read nobody listed stays with the owner, and the refusal names it.
		It("keeps who registered for a forecast with the owner, and says so", func() {
			rec := call("GET", at("/predictions/p1/registrations"), "", editor)
			Expect(rec.Code).To(Equal(403), rec.Body.String())
			Expect(rec.Body.String()).To(And(ContainSubstring("Only the plan's owner, "+owner.Sub+", or an administrator can read who registered for a forecast"),
				ContainSubstring("You have the edit role")))
		})

		// AC 5.1a, FR-024
		It("shows other people only the owner and their own role", func() {
			seen := object(call("GET", at("/access"), "", viewer))

			Expect(seen).To(And(HaveKeyWithValue("owner", owner.Sub), HaveKeyWithValue("role", "view"), HaveKeyWithValue("canShare", false)))
			Expect(seen).NotTo(Or(HaveKey("people"), HaveKey("events"), HaveKey("linkRole")))
		})

		// AC 5.2, AC 5.3, FR-015
		It("applies a role change and a removal on the next request", func() {
			shared(editor.Sub, "view")
			Expect(call("POST", at("/versions"), `{"name":"Too late"}`, editor).Code).To(Equal(403))
			Expect(mine(editor)).To(HaveKeyWithValue("access", "view"))

			Expect(call("DELETE", at("/access/people/"+editor.Sub), "", owner).Code).To(Equal(204))
			Expect(call("GET", at(""), "", editor).Code).To(Equal(404))
			Expect(mine(editor)).To(BeNil())
			again := call("DELETE", at("/access/people/"+editor.Sub), "", owner)
			Expect(again.Code).To(Equal(404))
			Expect(again.Body.String()).To(ContainSubstring("has no access to this plan to remove"))
		})

		// AC 5.4
		It("lets an administrator share as the owner can", func() {
			other := account("share-other", "manager")

			Expect(share(admin, other.Sub, "edit").Code).To(Equal(200))
			Expect(object(call("GET", at("/access"), "", admin))).To(HaveKeyWithValue("canShare", true))
			Expect(mine(other)).To(HaveKeyWithValue("access", "edit"))
		})

		// FR-020
		It("records who changed access and when", func() {
			shared(viewer.Sub, "edit")
			Expect(call("DELETE", at("/access/people/"+editor.Sub), "", admin).Code).To(Equal(204))
			Expect(call("PUT", at("/access/link"), `{"role":"view"}`, owner).Code).To(Equal(200))

			events := object(call("GET", at("/access"), "", owner))["events"].([]any)

			Expect(events).To(HaveLen(5))
			Expect(events[0]).To(And(HaveKeyWithValue("action", "link_changed"), HaveKeyWithValue("role", "view"), HaveKeyWithValue("actor", owner.Sub)))
			Expect(events[1]).To(And(HaveKeyWithValue("action", "removed"), HaveKeyWithValue("person", editor.Sub), HaveKeyWithValue("actor", admin.Sub)))
			Expect(events[2]).To(And(HaveKeyWithValue("action", "role_changed"), HaveKeyWithValue("person", viewer.Sub), HaveKeyWithValue("role", "edit")))
		})
	})

	Describe("a person without access", func() {
		It("tells an owner who lost the manager role why their own plan is closed", func() {
			demoted := auth.Claims{Sub: owner.Sub}

			rec := call("GET", at(""), "", demoted)

			Expect(rec.Code).To(Equal(403))
			Expect(rec.Body.String()).To(And(ContainSubstring("no longer has the manager role"), ContainSubstring("Ask an administrator")))
		})

		// AC 2.2, NFR-001, NFR-002
		It("is told the same thing for an unshared plan as for one that does not exist", func() {
			stranger := account("share-stranger", "manager")
			missing := call("GET", "/api/plan/"+newID(), "", stranger)
			Expect(missing.Code).To(Equal(404))

			for _, req := range [][2]string{
				{"GET", ""}, {"GET", "/access"}, {"GET", "/history"}, {"GET", "/baseline"}, {"GET", "/sites"}, {"GET", "/reviews"},
				{"POST", "/schedule"}, {"POST", "/simulate"}, {"POST", "/versions"}, {"POST", "/scenario"}, {"PATCH", ""}, {"DELETE", ""},
				{"PUT", "/access/link"}, {"PUT", "/access/people/" + stranger.Sub}, {"POST", "/baseline"}, {"PATCH", "/initiatives"},
			} {
				rec := call(req[0], at(req[1]), `{}`, stranger)
				Expect(rec.Code).To(Equal(404), req[0]+" "+req[1])
				Expect(rec.Body.String()).To(Equal(missing.Body.String()), req[0]+" "+req[1])
				Expect(rec.Body.String()).NotTo(ContainSubstring(plan.Name))
			}
			Expect(missing.Body.String()).To(And(ContainSubstring("has not been shared with you"), ContainSubstring("ask the plan's owner")))
			Expect(mine(stranger)).To(BeNil())
		})

		It("gives a game join token nothing", func() {
			shared(account("share-reader", "manager").Sub, "view")
			team := auth.Claims{Sub: owner.Sub, GameID: "game-" + newID(), Roles: []string{"manager"}}

			for _, id := range []string{plan.ID, newID()} {
				rec := call("GET", "/api/plan/"+id, "", team)
				Expect(rec.Code).To(Equal(403))
				Expect(rec.Body.String()).To(ContainSubstring("A game sign-in cannot open plans"))
			}
			Expect(listed(team)).To(BeEmpty())
		})
	})

	Describe("general access by link", func() {
		var visitor auth.Claims
		link := func(role string, by auth.Claims) *httptest.ResponseRecorder {
			return call("PUT", at("/access/link"), fmt.Sprintf(`{"role":%q}`, role), by)
		}
		BeforeEach(func() { visitor = account("share-visitor") })

		// AC 2.4
		It("is Restricted until the owner changes it, and never gives edit", func() {
			Expect(object(call("GET", at("/access"), "", owner))).To(HaveKeyWithValue("linkRole", "none"))
			Expect(call("GET", at(""), "", visitor).Code).To(Equal(404))

			rec := link("edit", owner)

			Expect(rec.Code).To(Equal(400))
			Expect(rec.Body.String()).To(And(ContainSubstring("General access cannot give the edit role"), ContainSubstring("Add editors by name instead")))
			Expect(link("everyone", owner).Code).To(Equal(400))
			Expect(object(call("GET", at("/access"), "", owner))).To(HaveKeyWithValue("linkRole", "none"))
		})

		// AC 2.3, AC 5.1
		It("gives every signed-in person the link role and keeps the plan in their list", func() {
			Expect(link("view", owner).Code).To(Equal(200))
			Expect(mine(visitor)).To(BeNil(), "nothing is listed before the person uses the link")

			Expect(object(call("GET", at(""), "", visitor))).To(HaveKeyWithValue("access", "view"))

			Expect(mine(visitor)).To(And(HaveKeyWithValue("access", "view"), HaveKeyWithValue("sharedBy", owner.Sub)))
			Expect(people()).To(ConsistOf(And(HaveKeyWithValue("person", visitor.Sub), HaveKeyWithValue("via", "link"), HaveKeyWithValue("role", "view"))))
			Expect(call("POST", at("/versions"), `{"name":"Mine"}`, visitor).Code).To(Equal(403))
			Expect(object(call("GET", at("/access"), "", owner))).To(HaveKeyWithValue("named", float64(0)), "a person who came by link is not a named person")
		})

		// AC 2.5
		It("takes link access away when it is turned off, and leaves named people alone", func() {
			named := account("share-named")
			shared(named.Sub, "view")
			Expect(link("view", owner).Code).To(Equal(200))
			Expect(call("GET", at(""), "", visitor).Code).To(Equal(200))

			Expect(link("none", owner).Code).To(Equal(200))

			Expect(call("GET", at(""), "", visitor).Code).To(Equal(404))
			Expect(mine(visitor)).To(BeNil())
			Expect(call("GET", at(""), "", named).Code).To(Equal(200))
			Expect(people()).To(ConsistOf(HaveKeyWithValue("person", named.Sub)))
			Expect(link("view", owner).Code).To(Equal(200))
			Expect(mine(visitor)).To(BeNil(), "turning it on again starts with nobody listed")
		})

		It("lets a named role outrank the link role", func() {
			Expect(link("view", owner).Code).To(Equal(200))
			Expect(call("GET", at(""), "", visitor).Code).To(Equal(200))

			shared(visitor.Sub, "edit")

			Expect(object(call("GET", at(""), "", visitor))).To(HaveKeyWithValue("access", "edit"))
			Expect(people()).To(ConsistOf(And(HaveKeyWithValue("person", visitor.Sub), HaveKeyWithValue("via", "named"), HaveKeyWithValue("role", "edit"))))
		})
	})

	// FR-008: the list and the open plan agree on the role.
	It("gives a named viewer the link's higher role, in the list as in the open plan", func() {
		reader := account("share-reader", "manager")
		shared(reader.Sub, "view")
		Expect(call("PUT", at("/access/link"), `{"role":"comment"}`, owner).Code).To(Equal(200))

		Expect(object(call("GET", at(""), "", reader))).To(HaveKeyWithValue("access", "comment"))
		Expect(mine(reader)).To(HaveKeyWithValue("access", "comment"))
	})

	Describe("the plan's own life", func() {
		// AC 5.5, FR-018
		It("deletes shares and the access record with the plan", func() {
			reader := account("share-reader", "manager")
			shared(reader.Sub, "view")

			Expect(call("DELETE", at(""), "", owner).Code).To(Equal(200))

			rows, err := database.ListShares(plan.ID)
			Expect(err).NotTo(HaveOccurred())
			Expect(rows).To(BeEmpty())
			events, err := database.ListAccessEvents(plan.ID, 10)
			Expect(err).NotTo(HaveOccurred())
			Expect(events).To(BeEmpty())
			Expect(mine(reader)).To(BeNil())
		})

		// AC 5.6
		It("starts a copy unshared and owned by the person who made it", func() {
			reader := account("share-reader", "manager")
			shared(reader.Sub, "view")
			Expect(call("PUT", at("/access/link"), `{"role":"view"}`, owner).Code).To(Equal(200))

			made := object(call("POST", at("/scenario"), `{"name":"Reader's copy"}`, reader))

			id := made["id"].(string)
			DeferCleanup(func() { _ = database.DeletePlan(id) })
			twin, err := database.GetPlan(id)
			Expect(err).NotTo(HaveOccurred())
			Expect(twin.Owner).To(Equal(reader.Sub))
			Expect(twin.LinkRole).To(Equal("none"))
			rows, err := database.ListShares(id)
			Expect(err).NotTo(HaveOccurred())
			Expect(rows).To(BeEmpty())
		})
	})

	// FR-019
	It("lets an access token read who has access and change nothing", func() {
		Expect(apiTokenMayCall("GET", at("/access"))).To(BeTrue())
		for _, req := range [][2]string{{"PUT", "/access/link"}, {"PUT", "/access/people/someone"}, {"DELETE", "/access/people/someone"}} {
			Expect(apiTokenMayCall(req[0], at(req[1]))).To(BeFalse(), req[0]+" "+req[1])
		}
	})
})
