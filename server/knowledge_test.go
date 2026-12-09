package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"conway/server/auth"
)

// specs/040-assistant-knowledge.md:261: Conway serves its own purpose, glossary
// and guide, so an assistant describes the version that is actually deployed.
var _ = Describe("Conway's knowledge routes", func() {
	var s *server
	BeforeEach(func() { s = &server{appDir: "../app"} })

	get := func(method, target string) *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		s.handleKnowledge(rec, httptest.NewRequest(method, target, nil), auth.Claims{Sub: "ada"})
		return rec
	}
	decode := func(rec *httptest.ResponseRecorder) map[string]any {
		GinkgoHelper()
		Expect(rec.Code).To(Equal(200), rec.Body.String())
		var out map[string]any
		Expect(json.Unmarshal(rec.Body.Bytes(), &out)).To(Succeed())
		return out
	}
	sectionIDs := func(list any) []string {
		var ids []string
		for _, item := range list.([]any) {
			ids = append(ids, item.(map[string]any)["id"].(string))
		}
		return ids
	}

	It("says what Conway is for, its version and the guide's sections", func() {
		out := decode(get("GET", "/api/knowledge"))
		Expect(out["purpose"]).To(ContainSubstring("planning period"))
		Expect(out["model"]).To(ContainSubstring("tracks"))
		Expect(out["version"]).To(Equal("dev"))
		Expect(sectionIDs(out["sections"])).To(ContainElements("concepts", "plan-network", "plan-score"))
		for _, item := range out["sections"].([]any) {
			title := item.(map[string]any)["title"].(string)
			Expect(title).NotTo(MatchRegexp(`^\d+\.`), "a section title carries no chapter number")
			Expect(title).NotTo(BeEmpty())
		}
	})

	It("lists every glossary entry with how its value is derived", func() {
		out := decode(get("GET", "/api/knowledge/glossary"))
		Expect(out["version"]).To(Equal("dev"))
		terms := out["terms"].([]any)
		Expect(len(terms)).To(BeNumerically(">=", 41))
		var rho map[string]any
		for _, t := range terms {
			if e := t.(map[string]any); e["id"] == "rho" {
				rho = e
			}
		}
		Expect(rho["label"]).To(Equal("Load ρ"))
		Expect(rho["derived"]).To(ContainSubstring("weeks the team has available"))
		Expect(rho["guide"]).To(Equal("network-reading"))
	})

	DescribeTable("finds a term however it is asked for",
		func(asked, id string) {
			out := decode(get("GET", "/api/knowledge/glossary?term="+asked))
			Expect(out["entry"].(map[string]any)["id"]).To(Equal(id))
			Expect(out["version"]).To(Equal("dev"))
		},
		Entry("by id", "rho", "rho"),
		Entry("by label, any case", "ring+COLOUR", "network-ring"),
		Entry("by another name", "utilisation", "rho"),
		Entry("by the name a tool result uses", "commitWeek", "commit"),
		Entry("by that name with spaces", "commit+week", "commit"),
		Entry("by the diagram's wording", "P+now", "rho-now-after"),
		Entry("an id wins over another entry's other name", "tracks", "tracks"))

	It("says a term is unknown and offers the closest ones", func() {
		rec := get("GET", "/api/knowledge/glossary?term=utilizaton")
		Expect(rec.Code).To(Equal(404))
		Expect(rec.Body.String()).To(ContainSubstring(`Conway's glossary has no term "utilizaton"`))
		Expect(rec.Body.String()).To(ContainSubstring("Load ρ (rho)"))
	})

	It("says a term is unknown and where the whole list is when nothing is close", func() {
		rec := get("GET", "/api/knowledge/glossary?term=zzzzqqqq")
		Expect(rec.Code).To(Equal(404))
		Expect(rec.Body.String()).To(ContainSubstring("Nothing in the glossary is close"))
	})

	It("finds guide sections by every word asked, title matches first, with an extract", func() {
		out := decode(get("GET", "/api/knowledge/guide?q=plan+score"))
		matches := out["matches"].([]any)
		Expect(matches).NotTo(BeEmpty())
		first := matches[0].(map[string]any)
		Expect(first["id"]).To(Equal("plan-score"))
		Expect(first["extract"]).To(ContainSubstring("score"))
		Expect(utf8.RuneCountInString(first["extract"].(string))).To(BeNumerically("<=", 320))
		Expect(first["address"]).To(Equal("docs.html#plan-score"))
	})

	It("says when no guide section matches and lists the sections there are", func() {
		out := decode(get("GET", "/api/knowledge/guide?q=zzzzqqqq"))
		Expect(out["matches"]).To(BeEmpty())
		Expect(out["note"]).To(ContainSubstring(`No guide section mentions "zzzzqqqq"`))
		Expect(sectionIDs(out["sections"])).To(ContainElement("plan-score"))
	})

	It("lists the sections when no search is given", func() {
		out := decode(get("GET", "/api/knowledge/guide"))
		Expect(sectionIDs(out["sections"])).To(ContainElement("plan-network"))
		Expect(out).NotTo(HaveKey("matches"))
	})

	It("returns one section as text, tables included, and stops at the next section", func() {
		out := decode(get("GET", "/api/knowledge/guide/plan-score"))
		Expect(out["title"]).To(Equal("Plan score"))
		Expect(out["address"]).To(Equal("docs.html#plan-score"))
		Expect(out["version"]).To(Equal("dev"))
		text := out["text"].(string)
		Expect(text).To(ContainSubstring("how deliverable is this plan as it stands?"))
		Expect(text).To(ContainSubstring("Component: Capacity; Points: 30;"))
		Expect(text).NotTo(ContainSubstring("<"))
		network := decode(get("GET", "/api/knowledge/guide/plan-network"))["text"].(string)
		Expect(network).NotTo(ContainSubstring("how deliverable is this plan as it stands?"))
	})

	It("gives every section some text and keeps each well under the tool server's answer limit", func() {
		for _, id := range sectionIDs(decode(get("GET", "/api/knowledge/guide"))["sections"]) {
			text := decode(get("GET", "/api/knowledge/guide/"+id))["text"].(string)
			Expect(len(text)).To(BeNumerically(">", 40), id)
			Expect(len(text)).To(BeNumerically("<", 64<<10), id)
			Expect(text).NotTo(MatchRegexp(`[<>]\s*/?(div|td|p|span)\b`), id)
		}
	})

	It("says a guide section is unknown and names the sections there are", func() {
		rec := get("GET", "/api/knowledge/guide/plan-scores")
		Expect(rec.Code).To(Equal(404))
		Expect(rec.Body.String()).To(ContainSubstring(`Conway's guide has no section "plan-scores"`))
		Expect(rec.Body.String()).To(ContainSubstring("Plan score (plan-score)"))
		Expect(len(rec.Body.String())).To(BeNumerically("<", 500), "the tool server drops a longer reason")
	})

	It("states its version when it has no such term or section", func() {
		Expect(get("GET", "/api/knowledge/glossary?term=utilizaton").Body.String()).To(ContainSubstring("This is Conway dev."))
		Expect(get("GET", "/api/knowledge/guide/plan-scores").Body.String()).To(ContainSubstring("This is Conway dev."))
	})

	It("refuses a term, a search or a section name that is too long, before comparing it with anything", func() {
		long := strings.Repeat("a", 201)
		for _, target := range []string{"/api/knowledge/glossary?term=" + long, "/api/knowledge/guide?q=" + long, "/api/knowledge/guide/" + long} {
			rec := get("GET", target)
			Expect(rec.Code).To(Equal(400), target)
			Expect(rec.Body.String()).To(ContainSubstring("at most 200 characters"), target)
		}
	})

	It("offers nothing as closest to a term with no letters or one letter", func() {
		for _, asked := range []string{"%3F%3F", "x"} {
			rec := get("GET", "/api/knowledge/glossary?term="+asked)
			Expect(rec.Code).To(Equal(404))
			Expect(rec.Body.String()).To(ContainSubstring("Nothing in the glossary is close"), asked)
		}
	})

	It("keeps a refusal short however the term is written", func() {
		rec := get("GET", "/api/knowledge/glossary?term="+url.QueryEscape(strings.Repeat("\U000E0001", 150)))
		Expect(rec.Code).To(Equal(404))
		Expect(len(rec.Body.String())).To(BeNumerically("<", 500))
	})

	It("answers a HEAD like a GET", func() {
		Expect(get("HEAD", "/api/knowledge/guide/plan-score").Code).To(Equal(200))
	})

	It("says the server log has the cause when a guide file is present but unreadable as one", func() {
		dir := GinkgoT().TempDir()
		Expect(os.MkdirAll(filepath.Join(dir, "js"), 0o755)).To(Succeed())
		Expect(os.WriteFile(filepath.Join(dir, "js", "glossary.js"), []byte("export default {};\n"), 0o600)).To(Succeed())
		Expect(os.WriteFile(filepath.Join(dir, "docs.html"), []byte("<p>no main</p>"), 0o600)).To(Succeed())
		s = &server{appDir: dir}
		rec := get("GET", "/api/knowledge")
		Expect(rec.Code).To(Equal(http.StatusServiceUnavailable))
		Expect(rec.Body.String()).To(ContainSubstring("The server log names the cause."))
	})

	It("refuses anything but reading, and an address it does not serve, with the reason", func() {
		rec := get("POST", "/api/knowledge")
		Expect(rec.Code).To(Equal(405))
		Expect(rec.Body.String()).To(ContainSubstring("read-only"))
		rec = get("GET", "/api/knowledge/other")
		Expect(rec.Code).To(Equal(404))
		Expect(rec.Body.String()).To(ContainSubstring("/api/knowledge/glossary"))
	})

	It("answers with the reason, not a crash, when the guide files cannot be read", func() {
		s = &server{appDir: GinkgoT().TempDir()}
		for _, target := range []string{"/api/knowledge", "/api/knowledge/glossary?term=rho", "/api/knowledge/guide/plan-score"} {
			rec := get("GET", target)
			Expect(rec.Code).To(Equal(http.StatusServiceUnavailable), target)
			Expect(rec.Body.String()).To(ContainSubstring("could not read its guide and glossary"))
			Expect(rec.Body.String()).To(ContainSubstring("CONWAY_APP_DIR"))
		}
	})
})
