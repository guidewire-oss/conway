package main

import (
	"os"
	"regexp"

	"conway/server/db"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

// specs/042-plan-sharing.md:157: what each role may ask of a plan is decided
// in one place, and a route nobody listed is closed to shared roles.
var _ = Describe("what a plan route needs", func() {
	DescribeTable("by method and route",
		func(method, sub string, want int) { Expect(planRouteNeeds(method, sub)).To(Equal(want)) },
		Entry("read the plan", "GET", "", needView),
		Entry("read who has access", "GET", "access", needView),
		Entry("read history", "GET", "history", needView),
		Entry("compare history", "GET", "history/compare", needView),
		Entry("read agreements", "GET", "baseline", needView),
		Entry("try a schedule", "POST", "schedule", needView),
		Entry("try a lever", "POST", "simulate", needView),
		Entry("preview an edit", "POST", "initiatives/preview", needView),
		Entry("compare an agreement", "POST", "baseline/12/compare", needView),
		Entry("copy as a scenario", "POST", "scenario", needView),

		Entry("read comments", "GET", "comments", needView),
		Entry("add a comment", "POST", "comments", needComment),
		Entry("change or resolve a comment", "PATCH", "comments/7", needComment),
		Entry("delete a comment", "DELETE", "comments/7", needComment),
		Entry("change settings or the name", "PATCH", "", needEdit),
		Entry("save a version", "POST", "versions", needEdit),
		Entry("delete a version", "DELETE", "versions/7", needEdit),
		Entry("replace teams", "POST", "teams", needEdit),
		Entry("edit a team", "PATCH", "teams", needEdit),
		Entry("replace initiatives", "POST", "initiatives", needEdit),
		Entry("edit an initiative", "PATCH", "initiatives", needEdit),
		Entry("change scheduling", "PATCH", "scheduling", needEdit),
		Entry("apply a remedy", "POST", "schedule/remedies/apply", needEdit),

		Entry("delete the plan", "DELETE", "", needOwner),
		Entry("share with a person", "PUT", "access/people/dana", needOwner),
		Entry("remove a person", "DELETE", "access/people/dana", needOwner),
		Entry("set general access", "PUT", "access/link", needOwner),
		Entry("save an agreement", "POST", "baseline", needOwner),
		Entry("choose the active agreement", "PATCH", "baseline/12", needOwner),
		Entry("delete an agreement", "DELETE", "baseline/12", needOwner),
		Entry("read the forecast", "GET", "forecast", needOwner),
		Entry("ask for a forecast", "POST", "forecast", needOwner),
		Entry("ask the assistant", "POST", "assistant", needOwner),
		Entry("record a decision", "POST", "decisions", needOwner),
		Entry("read the weekly review", "GET", "reviews", needOwner),
		Entry("read the ready queue", "GET", "ready-queue", needOwner),
		Entry("read linked sheets", "GET", "sources", needOwner),
		Entry("a route nobody listed", "POST", "something-new", needOwner),
		Entry("a write to a read route", "PUT", "history", needOwner),
	)

	// specs/042-plan-sharing.md:119: a person with no manager role must reach
	// the plan routes at all; each plan then decides what they may do.
	It("registers the plan routes for every signed-in person", func() {
		src, err := os.ReadFile("main.go")
		Expect(err).NotTo(HaveOccurred())
		Expect(regexp.MustCompile(`"/api/plan", s\.withAuth\(s\.handlePlans, ""\)`).Match(src)).To(BeTrue())
		Expect(regexp.MustCompile(`"/api/plan/", s\.withAuth\(s\.handlePlanItem, ""\)`).Match(src)).To(BeTrue())
	})

	DescribeTable("the role a person holds is the higher of the one given by name and the link's",
		func(named, link, want string) { Expect(effectiveRole(named, link)).To(Equal(want)) },
		Entry("named only", db.RoleEdit, db.LinkNone, db.RoleEdit),
		Entry("link only", "", db.RoleView, db.RoleView),
		Entry("named outranks the link", db.RoleEdit, db.RoleView, db.RoleEdit),
		Entry("the link never demotes a named viewer's reach", db.RoleView, db.RoleComment, db.RoleComment),
		Entry("neither", "", db.LinkNone, ""),
		Entry("neither, link unset", "", "", ""),
	)
})
