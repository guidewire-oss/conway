package main

import (
	"encoding/json"
	"net/http/httptest"
	"strings"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"conway/server/db"
	"conway/server/planning"
)

// specs/036-direct-plan-editing.md:211: the drag preview asks what an edit
// would do without saving it.
var _ = Describe("timeline edit impact", func() {
	plan := func() *db.PlanRow {
		teams, _ := json.Marshal([]planning.Team{{Name: "Pod", Tracks: 1}})
		inits, _ := json.Marshal([]planning.Initiative{
			{Name: "Holder", Work: map[string]planning.TeamWork{"Pod": {Weeks: 12, Estimated: true, InPath: true}}},
			{Name: "Mover", Work: map[string]planning.TeamWork{"Pod": {Weeks: 6, Estimated: true, InPath: true}}},
		})
		scheduling, _ := json.Marshal(planning.SchedulingParams{PeriodStart: "2026-01-05", WipModel: planning.WipOff})
		return &db.PlanRow{ID: "plan1", HorizonWeeks: 40, CapacityLoss: 0, Teams: teams, Initiatives: inits, Scheduling: scheduling}
	}
	probe := func(p *db.PlanRow, body string) *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest("POST", "/api/plan/plan1/initiatives/impact", strings.NewReader(body))
		(&server{}).planEditImpact(rec, req, p)
		return rec
	}

	It("reports what a hand placement would move without saving it", func() {
		p := plan()
		stored := string(p.Initiatives)

		rec := probe(p, `{"initiatives":[{"name":"Mover","pinnedStarts":{"Pod":2}}],"focus":{"pod":"Pod","startWeek":2}}`)

		Expect(rec.Code).To(Equal(200), rec.Body.String())
		var out struct {
			Impact      planning.EditImpact   `json:"impact"`
			Initiatives []planning.Initiative `json:"initiatives"`
		}
		Expect(json.Unmarshal(rec.Body.Bytes(), &out)).To(Succeed())
		Expect(*out.Impact.LandedStart).To(Equal(2))
		Expect(out.Impact.Moved).To(HaveLen(1))
		Expect(out.Impact.Moved[0].Initiative).To(Equal("Holder"))
		Expect(out.Impact.Summary).To(ContainSubstring("Moves 1 other slice on 1 team."))
		Expect(out.Initiatives).To(BeNil(), "a dry run returns no saved inputs")
		Expect(string(p.Initiatives)).To(Equal(stored), "the plan row is untouched")
	})

	It("leaves every initiative in a batch out of the work the batch moved", func() {
		rec := probe(plan(), `{"initiatives":[{"name":"Mover","pinnedStarts":{"Pod":2}},{"name":"Holder","estimateEdits":{"Pod":10}}]}`)

		Expect(rec.Code).To(Equal(200), rec.Body.String())
		var out struct {
			Impact planning.EditImpact `json:"impact"`
		}
		Expect(json.Unmarshal(rec.Body.Bytes(), &out)).To(Succeed())
		Expect(out.Impact.Initiative).To(Equal("Mover"))
		Expect(out.Impact.Moved).To(BeEmpty(), "Holder moved, and Holder is part of the edit")
	})

	It("refuses a dry run of an edit the save would refuse", func() {
		rec := probe(plan(), `{"initiatives":[{"name":"Mover","pinnedLanes":{"Pod":3}}]}`)
		Expect(rec.Code).To(Equal(409))
		Expect(rec.Body.String()).To(ContainSubstring("outside its 1 physical tracks"))
	})

	It("refuses a dry run that names no edit", func() {
		Expect(probe(plan(), `{}`).Code).To(Equal(400))
	})
})
