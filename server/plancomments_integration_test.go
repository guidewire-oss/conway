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
	"github.com/jackc/pgx/v5/pgxpool"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

// specs/042-plan-sharing.md:213 — Story 4: a reviewer comments on a plan or on
// one initiative, and the plan itself is left as it was.
var _ = Describe("plan comments", Label("database"), func() {
	var database *db.DB
	var srv *server
	var store *auth.Store
	var plan db.PlanRow
	var owner, editor, commenter, viewer auth.Claims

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
	object := func(rec *httptest.ResponseRecorder, code int) map[string]any {
		ExpectWithOffset(1, rec.Code).To(Equal(code), rec.Body.String())
		var v map[string]any
		ExpectWithOffset(1, json.Unmarshal(rec.Body.Bytes(), &v)).To(Succeed())
		return v
	}
	add := func(who auth.Claims, body, initiative string) *httptest.ResponseRecorder {
		return call("POST", at("/comments"), string(encode(map[string]string{"body": body, "initiative": initiative})), who)
	}
	added := func(who auth.Claims, body, initiative string) string {
		c := object(add(who, body, initiative), 201)["comment"].(map[string]any)
		return fmt.Sprintf("/comments/%.0f", c["id"].(float64))
	}
	read := func(who auth.Claims) map[string]any { return object(call("GET", at("/comments"), "", who), 200) }
	comments := func(who auth.Claims) []map[string]any {
		out := []map[string]any{}
		for _, raw := range read(who)["comments"].([]any) {
			out = append(out, raw.(map[string]any))
		}
		return out
	}
	refused := func(rec *httptest.ResponseRecorder, code int, says ...string) {
		ExpectWithOffset(1, rec.Code).To(Equal(code), rec.Body.String())
		for _, s := range says {
			ExpectWithOffset(1, rec.Body.String()).To(ContainSubstring(s))
		}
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
		store = auth.NewStore([]byte("comment-spec-secret"))
		srv = &server{db: database, store: store, metrics: NewMetrics()}
		owner = account("comment-owner", "manager")
		editor, commenter, viewer = account("comment-editor"), account("comment-writer"), account("comment-reader")
		plan = db.PlanRow{ID: newID(), Owner: owner.Sub, Name: "Atlas and Beacon half-year", HorizonWeeks: 26, CapacityLoss: 0.1, CreatedAt: 1, UpdatedAt: 1}
		Expect(database.CreatePlan(plan)).To(Succeed())
		DeferCleanup(func() { _ = database.DeletePlan(plan.ID) })
		work := planning.TeamWork{Weeks: 4, Estimated: true, InPath: true}
		Expect(database.SavePlanTeams(plan.ID, encode([]planning.Team{{Name: "Atlas", Tracks: 2}, {Name: "Beacon", Tracks: 2}}), 2)).To(Succeed())
		Expect(database.SavePlanInitiatives(plan.ID, encode([]planning.Initiative{
			{Name: "Checkout redesign", StatedPriority: 1, Work: map[string]planning.TeamWork{"Atlas": work, "Beacon": work}},
			{Name: "Search relevance", StatedPriority: 2, Work: map[string]planning.TeamWork{"Beacon": work}},
		}), 3)).To(Succeed())
		for person, role := range map[string]string{editor.Sub: "edit", commenter.Sub: "comment", viewer.Sub: "view"} {
			rec := call("PUT", at("/access/people/"+url.PathEscape(person)), fmt.Sprintf(`{"role":%q}`, role), owner)
			Expect(rec.Code).To(Equal(200), rec.Body.String())
		}
	})

	// AC 4.1, AC 3.2
	It("shows a commenter's comment on the plan and on one initiative to everyone who can open it", func() {
		Expect(object(call("GET", at(""), "", commenter), 200)).To(HaveKeyWithValue("access", "comment"))
		onPlan := object(add(commenter, "  Is the half-year still the right period?\n\nSee the note from the review.  ", ""), 201)["comment"].(map[string]any)
		added(commenter, "Beacon looks short for this.", "Checkout redesign")

		Expect(onPlan).To(And(HaveKeyWithValue("author", commenter.Sub), HaveKeyWithValue("body", "Is the half-year still the right period?\n\nSee the note from the review."),
			HaveKey("createdAt")), "the text is trimmed and its line breaks kept")
		Expect(onPlan).NotTo(HaveKey("initiative"))
		for _, who := range []auth.Claims{owner, editor, commenter, viewer} {
			Expect(comments(who)).To(HaveLen(2), who.Sub)
		}
		seen := read(viewer)
		Expect(seen).To(And(HaveKeyWithValue("open", BeNumerically("==", 2)), HaveKeyWithValue("canComment", false)))
		Expect(read(commenter)).To(HaveKeyWithValue("canComment", true))
		Expect(comments(viewer)[1]).To(And(HaveKeyWithValue("initiative", "Checkout redesign"), HaveKeyWithValue("canEdit", false),
			HaveKeyWithValue("canResolve", false), HaveKeyWithValue("canDelete", false)))
		Expect(comments(commenter)[1]).To(And(HaveKeyWithValue("canEdit", true), HaveKeyWithValue("canResolve", true), HaveKeyWithValue("canDelete", true)))
	})

	// AC 3.1, FR-011
	It("refuses a viewer's comment with their role, what it allows and who can change it", func() {
		refused(add(viewer, "May I?", ""), 403, "You have the view role on this plan", "Commenting needs the comment role", owner.Sub)
		Expect(comments(owner)).To(BeEmpty())
	})

	// NFR-005 and the reasons a comment is not added
	It("says why a comment was not added", func() {
		refused(add(commenter, "   ", ""), 400, "Write the comment")
		refused(add(commenter, strings.Repeat("é", 2001), ""), 400, "at most 2,000 characters", "2,001")
		Expect(add(commenter, strings.Repeat("é", 2000), "").Code).To(Equal(201), "length is counted in characters")
		refused(add(commenter, "bell\x07", ""), 400, "control characters")
		refused(add(commenter, "On what?", "Payments rewrite"), 400, `No initiative named "Payments rewrite"`)
		refused(call("POST", at("/comments"), `{"body":`, commenter), 400, "could not be read")
	})

	It("keeps a comment's line breaks and tabs", func() {
		Expect(add(commenter, "First line\n\tindented\r\nthird", "").Code).To(Equal(201))

		// A Windows line ending is stored as one line break.
		Expect(comments(viewer)[0]).To(HaveKeyWithValue("body", "First line\n\tindented\nthird"))
	})

	It("stops at the most comments a plan holds and says how to make room", func() {
		for i := 0; i < planCommentLimit; i++ {
			_, err := database.AddComment(plan.ID, "", owner.Sub, fmt.Sprintf("note %d", i), int64(10+i), planCommentLimit)
			Expect(err).NotTo(HaveOccurred())
		}

		refused(add(commenter, "One more", ""), 409, fmt.Sprintf("%d comments", planCommentLimit), "Delete")
	})

	// AC 3.2, API contract
	It("lets only the author change the text, and marks it as edited", func() {
		path := added(commenter, "Beacon looks short.", "Checkout redesign")

		refused(call("PATCH", at(path), `{"body":"Rewritten by the owner"}`, owner), 403, "Only its author", commenter.Sub)
		refused(call("PATCH", at(path), `{"body":"Rewritten by an editor"}`, editor), 403, "Only its author")
		refused(call("PATCH", at(path), `{"body":""}`, commenter), 400, "Write the comment")
		refused(call("PATCH", at(path), `{}`, commenter), 400, "nothing to change")
		refused(call("PATCH", at(path), `{"body":"Both at once","resolved":true}`, commenter), 400, "one at a time", "Nothing was changed")
		Expect(comments(viewer)[0]).To(And(HaveKeyWithValue("body", "Beacon looks short."), Not(HaveKey("resolvedBy"))), "a refused double change alters neither")
		changed := object(call("PATCH", at(path), `{"body":"Beacon looks two weeks short."}`, commenter), 200)["comment"].(map[string]any)

		Expect(changed).To(And(HaveKeyWithValue("body", "Beacon looks two weeks short."), HaveKey("editedAt"), HaveKeyWithValue("author", commenter.Sub)))
		Expect(comments(viewer)[0]).To(HaveKeyWithValue("body", "Beacon looks two weeks short."))
	})

	// AC 4.2, FR-013
	It("lets the author, an editor or the owner resolve and reopen, and says who resolved it", func() {
		path := added(commenter, "Beacon looks short.", "")
		other := account("comment-other")
		Expect(call("PUT", at("/access/people/"+url.PathEscape(other.Sub)), `{"role":"comment"}`, owner).Code).To(Equal(200))

		refused(call("PATCH", at(path), `{"resolved":true}`, viewer), 403, "You have the view role")
		refused(call("PATCH", at(path), `{"resolved":true}`, other), 403, "its author, a person with the edit role or the plan's owner")
		done := object(call("PATCH", at(path), `{"resolved":true}`, editor), 200)["comment"].(map[string]any)
		Expect(done).To(And(HaveKeyWithValue("resolvedBy", editor.Sub), HaveKey("resolvedAt")))
		Expect(read(viewer)).To(HaveKeyWithValue("open", BeNumerically("==", 0)))
		again := object(call("PATCH", at(path), `{"resolved":true}`, owner), 200)["comment"].(map[string]any)
		Expect(again).To(HaveKeyWithValue("resolvedBy", editor.Sub), "resolving twice keeps who resolved it first")

		reopened := object(call("PATCH", at(path), `{"resolved":false}`, commenter), 200)["comment"].(map[string]any)
		Expect(reopened).NotTo(HaveKey("resolvedBy"))
		Expect(read(viewer)).To(HaveKeyWithValue("open", BeNumerically("==", 1)))
		Expect(object(call("PATCH", at(path), `{"resolved":true}`, owner), 200)["comment"]).To(HaveKeyWithValue("resolvedBy", owner.Sub))
	})

	// API contract: delete
	It("lets the author or the owner delete a comment, and nobody else", func() {
		first, second := added(commenter, "First", ""), added(commenter, "Second", "")

		refused(call("DELETE", at(first), "", editor), 403, "Only its author", "or the plan's owner")
		refused(call("DELETE", at(first), "", viewer), 403, "You have the view role")
		Expect(call("DELETE", at(first), "", commenter).Code).To(Equal(204))
		Expect(call("DELETE", at(second), "", owner).Code).To(Equal(204))

		Expect(comments(owner)).To(BeEmpty())
		refused(call("DELETE", at(first), "", owner), 404, "may already have been deleted")
		refused(call("PATCH", at("/comments/not-a-number"), `{"resolved":true}`, owner), 404, "does not exist")
	})

	It("lets an administrator resolve and delete a comment as the owner could", func() {
		path := added(commenter, "Beacon looks short.", "")
		admin := account("comment-admin", "admin")

		Expect(comments(admin)[0]).To(And(HaveKeyWithValue("canDelete", true), HaveKeyWithValue("canResolve", true), HaveKeyWithValue("canEdit", false)))
		Expect(call("PATCH", at(path), `{"resolved":true}`, admin).Code).To(Equal(200))
		Expect(comments(owner)[0]).To(HaveKeyWithValue("resolvedBy", admin.Sub))
		Expect(call("DELETE", at(path), "", admin).Code).To(Equal(204))
		Expect(comments(owner)).To(BeEmpty())
	})

	// A comment's number is only good on its own plan.
	It("does not reach another plan's comment by its number", func() {
		path := added(commenter, "Beacon looks short.", "")
		other := db.PlanRow{ID: newID(), Owner: owner.Sub, Name: "Atlas next half-year", HorizonWeeks: 26, CapacityLoss: 0.1, CreatedAt: 1, UpdatedAt: 1}
		Expect(database.CreatePlan(other)).To(Succeed())
		DeferCleanup(func() { _ = database.DeletePlan(other.ID) })
		elsewhere := "/api/plan/" + other.ID + path

		refused(call("PATCH", elsewhere, `{"resolved":true}`, owner), 404, "may already have been deleted")
		refused(call("PATCH", elsewhere, `{"body":"Rewritten from another plan"}`, commenter), 404)
		refused(call("DELETE", elsewhere, "", owner), 404, "may already have been deleted")

		Expect(comments(owner)).To(ConsistOf(And(HaveKeyWithValue("body", "Beacon looks short."), Not(HaveKey("resolvedBy")))))
	})

	It("stops an author who now only has the view role from changing their comment", func() {
		path := added(commenter, "Beacon looks short.", "")
		Expect(call("PUT", at("/access/people/"+url.PathEscape(commenter.Sub)), `{"role":"view"}`, owner).Code).To(Equal(200))

		refused(call("PATCH", at(path), `{"body":"Changed"}`, commenter), 403, "You have the view role")
		refused(call("PATCH", at(path), `{"resolved":true}`, commenter), 403, "You have the view role")
		refused(call("DELETE", at(path), "", commenter), 403, "You have the view role")
		Expect(comments(commenter)[0]).To(And(HaveKeyWithValue("canEdit", false), HaveKeyWithValue("canResolve", false), HaveKeyWithValue("canDelete", false), Not(HaveKey("resolvedBy"))))
	})

	// AC 4.4
	It("keeps a comment, with the name it was written against, when its initiative is renamed or removed", func() {
		added(commenter, "Beacon looks short.", "Checkout redesign")
		work := planning.TeamWork{Weeks: 4, Estimated: true, InPath: true}
		Expect(database.SavePlanInitiatives(plan.ID, encode([]planning.Initiative{
			{Name: "Search relevance", StatedPriority: 1, Work: map[string]planning.TeamWork{"Beacon": work}},
		}), 9)).To(Succeed())

		Expect(comments(viewer)).To(ConsistOf(And(HaveKeyWithValue("initiative", "Checkout redesign"), HaveKeyWithValue("initiativeGone", true))))
	})

	// AC 4.5, FR-014
	It("leaves the plan, its history and its versions as they were", func() {
		before := object(call("GET", at(""), "", owner), 200)
		history := call("GET", at("/history"), "", owner).Body.String()

		path := added(commenter, "Beacon looks short.", "Checkout redesign")
		Expect(call("PATCH", at(path), `{"body":"Beacon looks two weeks short."}`, commenter).Code).To(Equal(200))
		Expect(call("PATCH", at(path), `{"resolved":true}`, owner).Code).To(Equal(200))
		Expect(call("DELETE", at(path), "", owner).Code).To(Equal(204))

		after := object(call("GET", at(""), "", owner), 200)
		Expect(after["updatedAt"]).To(Equal(before["updatedAt"]))
		Expect(after["initiatives"]).To(Equal(before["initiatives"]))
		// History lists the plan's checkpoints and its named versions.
		Expect(call("GET", at("/history"), "", owner).Body.String()).To(Equal(history))
	})

	// AC 2.1, Decision 4
	It("lets everyone signed in comment when general access gives the comment role", func() {
		guest := account("comment-guest")
		Expect(call("PUT", at("/access/link"), `{"role":"comment"}`, owner).Code).To(Equal(200))

		Expect(add(guest, "Came in by the link.", "").Code).To(Equal(201))
		Expect(object(call("GET", at(""), "", guest), 200)).To(HaveKeyWithValue("access", "comment"))
	})

	// FR-018
	It("deletes a plan's comments with it and gives a copy none", func() {
		added(commenter, "Beacon looks short.", "")
		made := object(call("POST", at("/scenario"), `{"name":"Owner's copy"}`, owner), 200)
		id := made["id"].(string)
		DeferCleanup(func() { _ = database.DeletePlan(id) })
		rows, err := database.ListComments(id)
		Expect(err).NotTo(HaveOccurred())
		Expect(rows).To(BeEmpty(), "a copy starts without comments")

		Expect(call("DELETE", at(""), "", owner).Code).To(Equal(200))

		rows, err = database.ListComments(plan.ID)
		Expect(err).NotTo(HaveOccurred())
		Expect(rows).To(BeEmpty())
	})

	// NFR-002
	It("tells a stranger the same thing as for a plan that does not exist", func() {
		stranger := account("comment-stranger", "manager")
		path := added(commenter, "Beacon looks short.", "")

		for _, req := range [][3]string{{"GET", "/comments", ""}, {"POST", "/comments", `{"body":"hello"}`}, {"PATCH", path, `{"resolved":true}`}, {"DELETE", path, ""}} {
			unshared := call(req[0], at(req[1]), req[2], stranger)
			refused(unshared, 404, planNotFound)
			// The same request for a plan that does not exist answers identically.
			absent := call(req[0], "/api/plan/"+newID()+req[1], req[2], stranger)
			Expect(absent.Code).To(Equal(unshared.Code), req[0]+" "+req[1])
			Expect(absent.Body.String()).To(Equal(unshared.Body.String()), req[0]+" "+req[1])
			Expect(absent.Header()).To(Equal(unshared.Header()), req[0]+" "+req[1])
		}
	})

	// A rename or removal that lands between the request loading the plan and
	// the comment being stored must not leave a comment on a stale name.
	It("checks the initiative again against the stored plan when the comment is stored", func() {
		_, err := database.AddComment(plan.ID, "Renamed meanwhile", commenter.Sub, "Is this staffed?", 10, 500)
		Expect(err).To(MatchError(db.ErrCommentInitiativeGone))
		rows, err := database.ListComments(plan.ID)
		Expect(err).NotTo(HaveOccurred())
		Expect(rows).To(BeEmpty())
		_, err = database.AddComment(plan.ID, "", commenter.Sub, "On the plan.", 11, 500)
		Expect(err).NotTo(HaveOccurred())
	})

	// NFR-005: a request too large to read is a comment that is too long.
	It("says a very large comment is too long", func() {
		rec := add(commenter, strings.Repeat("x", 40<<10), "")
		refused(rec, 400, "at most 2,000 characters", "Shorten it and add it again.")
	})

	It("cannot store a comment that is half resolved", func() {
		path := added(commenter, "Beacon looks short.", "")
		var id int64
		_, err := fmt.Sscanf(path, "/comments/%d", &id)
		Expect(err).NotTo(HaveOccurred())
		pool, err := pgxpool.New(context.Background(), os.Getenv("CONWAY_TEST_DATABASE_URL"))
		Expect(err).NotTo(HaveOccurred())
		DeferCleanup(pool.Close)
		for _, half := range []string{`resolved_by='someone'`, `resolved_at=5`} {
			_, err = pool.Exec(context.Background(), `UPDATE plan_comments SET `+half+` WHERE id=$1`, id)
			Expect(err).To(MatchError(ContainSubstring("plan_comments_resolved_pair")), half)
		}
	})

	// FR-019
	It("lets an access token read comments and change none", func() {
		Expect(apiTokenMayCall("GET", at("/comments"))).To(BeTrue())
		for _, req := range [][2]string{{"POST", "/comments"}, {"PATCH", "/comments/1"}, {"DELETE", "/comments/1"}} {
			Expect(apiTokenMayCall(req[0], at(req[1]))).To(BeFalse(), req[0]+" "+req[1])
		}
	})
})
