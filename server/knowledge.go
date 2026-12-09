package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"unicode"

	"golang.org/x/net/html"

	"conway/server/auth"
)

// version is the Conway release this binary was built from. The release build
// sets it with -X main.version; a local build reports "dev".
var version = "dev"

// Conway serves its own purpose, glossary and guide so that an assistant
// describes the version that is deployed, not a copy carried by the tool
// server (specs/040-assistant-knowledge.md:261). Everything here is read from
// the files the page itself is served from: app/js/glossary.js and
// app/docs.html. Nothing is stored and nothing here reads a plan.

type glossaryEntry struct {
	ID      string   `json:"id"`
	Label   string   `json:"label"`
	Tip     string   `json:"tip"`
	Derived string   `json:"derived,omitempty"`
	Guide   string   `json:"guide,omitempty"`
	Aliases []string `json:"aliases,omitempty"`
	Fields  []string `json:"fields,omitempty"`
}

type guideSection struct {
	ID    string `json:"id"`
	Title string `json:"title"`
	text  string
}

type knowledge struct {
	purpose  string
	model    string
	terms    []glossaryEntry // in id order
	lookup   map[string]int  // normalized id, label, other name or field -> index in terms
	sections []guideSection  // in guide order
}

// knowledgeStore reads the files once, on first use, and keeps the result: a
// failure is kept too, so every request reports it instead of retrying a
// broken installation on each call.
type knowledgeStore struct {
	once sync.Once
	k    *knowledge
	err  error
}

const glossaryPrefix = "export default "

func loadKnowledge(appDir string) (*knowledge, error) {
	// Both files are opened through a root, so nothing outside the app
	// directory can be read whatever the names below become.
	root, err := os.OpenRoot(appDir)
	if err != nil {
		return nil, fmt.Errorf("app directory: %w", err)
	}
	defer root.Close()
	raw, err := root.ReadFile("js/glossary.js")
	if err != nil {
		return nil, fmt.Errorf("glossary: %w", err)
	}
	body, ok := strings.CutPrefix(string(raw), glossaryPrefix)
	if !ok {
		return nil, fmt.Errorf("glossary: js/glossary.js does not start with %q", glossaryPrefix)
	}
	var file struct {
		Purpose string                   `json:"purpose"`
		Model   string                   `json:"model"`
		Terms   map[string]glossaryEntry `json:"terms"`
	}
	if err := json.Unmarshal([]byte(body), &file); err != nil {
		return nil, fmt.Errorf("glossary: %w", err)
	}
	k := &knowledge{purpose: file.Purpose, model: file.Model, lookup: map[string]int{}}
	for id, entry := range file.Terms {
		entry.ID = id
		k.terms = append(k.terms, entry)
	}
	sort.Slice(k.terms, func(i, j int) bool { return k.terms[i].ID < k.terms[j].ID })
	// An id wins over a label, a label over another name, another name over
	// a field: each pass only fills keys the earlier passes left free.
	passes := []func(glossaryEntry) []string{
		func(e glossaryEntry) []string { return []string{e.ID} },
		func(e glossaryEntry) []string { return []string{e.Label} },
		func(e glossaryEntry) []string { return e.Aliases },
		func(e glossaryEntry) []string { return e.Fields },
	}
	for _, names := range passes {
		for i, entry := range k.terms {
			for _, name := range names(entry) {
				if key := termKey(name); key != "" {
					if _, taken := k.lookup[key]; !taken {
						k.lookup[key] = i
					}
				}
			}
		}
	}

	page, err := root.Open("docs.html")
	if err != nil {
		return nil, fmt.Errorf("guide: %w", err)
	}
	defer page.Close()
	doc, err := html.Parse(page)
	if err != nil {
		return nil, fmt.Errorf("guide: %w", err)
	}
	k.sections = guideSections(doc)
	if len(k.sections) == 0 {
		return nil, fmt.Errorf("guide: docs.html has no section with an id")
	}
	return k, nil
}

// termKey reduces a name to its letters and digits in lower case, so
// "Commit week", "commitWeek" and "commit-week" are the same question.
func termKey(name string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(name) {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			b.WriteRune(r)
		}
	}
	return b.String()
}

var chapterNumber = regexp.MustCompile(`^\d+\.\s*`)

// guideSections cuts the guide's main column into sections at every h2 or h3
// that has an id. A heading without an id stays inside its section as a line
// of text.
func guideSections(doc *html.Node) []guideSection {
	main := findElement(doc, "main")
	if main == nil {
		return nil
	}
	var sections []guideSection
	var text strings.Builder
	closeSection := func() {
		if len(sections) > 0 {
			sections[len(sections)-1].text = tidyText(text.String())
		}
		text.Reset()
	}
	var walk func(n *html.Node)
	walk = func(n *html.Node) {
		if n.Type == html.TextNode {
			text.WriteString(n.Data)
			return
		}
		if n.Type != html.ElementNode {
			return
		}
		switch n.Data {
		case "nav", "script", "style", "svg", "button":
			return
		case "h2", "h3":
			if id := attr(n, "id"); id != "" {
				closeSection()
				sections = append(sections, guideSection{ID: id, Title: chapterNumber.ReplaceAllString(inlineText(n), "")})
				return
			}
			text.WriteString("\n\n" + inlineText(n) + "\n")
			return
		case "h4", "h5", "summary":
			text.WriteString("\n\n" + inlineText(n) + "\n")
			return
		case "table":
			text.WriteString("\n" + tableText(n) + "\n")
			return
		case "li":
			text.WriteString("\n- " + inlineText(n))
			return
		case "br":
			text.WriteString("\n")
			return
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			walk(c)
		}
		switch n.Data {
		case "p", "div", "section", "ul", "ol", "dl", "dt", "dd", "pre", "blockquote", "details", "figure", "header":
			text.WriteString("\n\n")
		}
	}
	walk(main)
	closeSection()
	return sections
}

// tableText writes one line per row. The guide's cells carry a data-label
// naming their column, so a row reads "Component: Capacity; Points: 30".
func tableText(table *html.Node) string {
	var lines []string
	var rows func(n *html.Node)
	rows = func(n *html.Node) {
		if n.Type == html.ElementNode && n.Data == "tr" {
			var cells []string
			labelled, heading := false, true
			for c := n.FirstChild; c != nil; c = c.NextSibling {
				if c.Type != html.ElementNode || (c.Data != "td" && c.Data != "th") {
					continue
				}
				cell := inlineText(c)
				if c.Data == "td" {
					heading = false
				}
				if label := attr(c, "data-label"); label != "" {
					labelled = true
					cell = label + ": " + cell
				}
				cells = append(cells, cell)
			}
			switch {
			case len(cells) == 0:
			case labelled:
				lines = append(lines, strings.Join(cells, "; ")+";")
			case heading && tableHasLabels(table):
				// the labels on each cell already carry these headings
			default:
				lines = append(lines, strings.Join(cells, " | "))
			}
			return
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			rows(c)
		}
	}
	rows(table)
	return strings.Join(lines, "\n")
}

func tableHasLabels(n *html.Node) bool {
	if n.Type == html.ElementNode && n.Data == "td" && attr(n, "data-label") != "" {
		return true
	}
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		if tableHasLabels(c) {
			return true
		}
	}
	return false
}

func findElement(n *html.Node, name string) *html.Node {
	if n.Type == html.ElementNode && n.Data == name {
		return n
	}
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		if found := findElement(c, name); found != nil {
			return found
		}
	}
	return nil
}

func attr(n *html.Node, name string) string {
	for _, a := range n.Attr {
		if a.Key == name {
			return a.Val
		}
	}
	return ""
}

// inlineText is an element's text on one line.
func inlineText(n *html.Node) string {
	var b strings.Builder
	var walk func(n *html.Node)
	walk = func(n *html.Node) {
		if n.Type == html.TextNode {
			b.WriteString(n.Data)
		}
		if n.Type == html.ElementNode && (n.Data == "script" || n.Data == "style") {
			return
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			walk(c)
		}
	}
	walk(n)
	return strings.Join(strings.Fields(b.String()), " ")
}

var blankLines = regexp.MustCompile(`\n{3,}`)

// tidyText collapses the page's layout whitespace: one space between words,
// at most one empty line between blocks.
func tidyText(s string) string {
	lines := strings.Split(s, "\n")
	for i, line := range lines {
		lines[i] = strings.Join(strings.Fields(line), " ")
	}
	return strings.TrimSpace(blankLines.ReplaceAllString(strings.Join(lines, "\n"), "\n\n"))
}

// ---- answers ----

const (
	maxKnowledgeQuery = 200 // characters of a term or a search
	maxGuideMatches   = 8
	extractBefore     = 80  // characters of text shown before the first match
	extractLength     = 300 // characters of text in one extract
)

func (s *server) handleKnowledge(w http.ResponseWriter, r *http.Request, _ auth.Claims) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		w.Header().Set("Allow", "GET, HEAD")
		http.Error(w, "Conway's guide and glossary are read-only: use GET", http.StatusMethodNotAllowed)
		return
	}
	s.knowledge.once.Do(func() { s.knowledge.k, s.knowledge.err = loadKnowledge(s.appDir) })
	if s.knowledge.err != nil {
		s.logger().Error().Str("path", r.URL.Path).Err(s.knowledge.err).Msg("knowledge: the guide and glossary could not be read")
		http.Error(w, "Conway could not read its guide and glossary on this server, so it cannot answer. "+
			"Whoever runs this Conway should check that CONWAY_APP_DIR points at the app folder, then restart it. The server log names the cause.",
			http.StatusServiceUnavailable)
		return
	}
	k := s.knowledge.k
	rest := strings.Trim(strings.TrimPrefix(r.URL.Path, "/api/knowledge"), "/")
	query := r.URL.Query()
	switch {
	case rest == "":
		writeJSON(w, map[string]any{"purpose": k.purpose, "model": k.model, "version": version, "sections": k.sections})
	case rest == "glossary" && query.Has("term"):
		k.defineTerm(w, query.Get("term"))
	case rest == "glossary":
		writeJSON(w, map[string]any{"version": version, "terms": k.terms})
	case rest == "guide" && query.Has("q"):
		k.searchGuide(w, query.Get("q"))
	case rest == "guide":
		writeJSON(w, map[string]any{"version": version, "sections": k.sections})
	case strings.HasPrefix(rest, "guide/"):
		k.readSection(w, strings.TrimPrefix(rest, "guide/"))
	default:
		http.Error(w, "Conway serves /api/knowledge, /api/knowledge/glossary and /api/knowledge/guide; there is nothing at this address",
			http.StatusNotFound)
	}
}

func (k *knowledge) defineTerm(w http.ResponseWriter, asked string) {
	asked = strings.TrimSpace(asked)
	if asked == "" || len([]rune(asked)) > maxKnowledgeQuery {
		http.Error(w, fmt.Sprintf("say which term to define, in at most %d characters", maxKnowledgeQuery), http.StatusBadRequest)
		return
	}
	if i, ok := k.lookup[termKey(asked)]; ok {
		writeJSON(w, map[string]any{"version": version, "entry": k.terms[i]})
		return
	}
	names := map[string][]string{}
	for key, i := range k.lookup {
		id := k.terms[i].ID
		names[id] = append(names[id], key)
	}
	labels := map[string]string{}
	for _, entry := range k.terms {
		labels[entry.ID] = entry.Label
	}
	http.Error(w, fmt.Sprintf("Conway's glossary has no term %s. %s %s", shown(asked),
		closestText(termKey(asked), names, labels, "Nothing in the glossary is close; the glossary itself lists every term."), versionText()),
		http.StatusNotFound)
}

func (k *knowledge) searchGuide(w http.ResponseWriter, asked string) {
	asked = strings.TrimSpace(asked)
	words := strings.Fields(strings.ToLower(asked))
	if len(words) == 0 || len([]rune(asked)) > maxKnowledgeQuery {
		http.Error(w, fmt.Sprintf("say what to look for in the guide, in at most %d characters", maxKnowledgeQuery), http.StatusBadRequest)
		return
	}
	type match struct {
		ID      string `json:"id"`
		Title   string `json:"title"`
		Address string `json:"address"`
		Extract string `json:"extract"`
		inTitle int
		hits    int
		order   int
	}
	matches := []match{}
	for order, section := range k.sections {
		title, body := strings.ToLower(section.Title), strings.ToLower(section.text)
		m := match{ID: section.ID, Title: section.Title, Address: guideAddress(section.ID), order: order}
		all := true
		for _, word := range words {
			inTitle, inBody := strings.Count(title, word), strings.Count(body, word)
			if inTitle+inBody == 0 {
				all = false
				break
			}
			if inTitle > 0 {
				m.inTitle++
			}
			m.hits += inTitle + inBody
		}
		if !all {
			continue
		}
		m.Extract = extract(section.text, words)
		matches = append(matches, m)
	}
	sort.SliceStable(matches, func(i, j int) bool {
		if matches[i].inTitle != matches[j].inTitle {
			return matches[i].inTitle > matches[j].inTitle
		}
		if matches[i].hits != matches[j].hits {
			return matches[i].hits > matches[j].hits
		}
		return matches[i].order < matches[j].order
	})
	out := map[string]any{"version": version}
	if len(matches) == 0 {
		out["note"] = fmt.Sprintf("No guide section mentions %s. Try fewer or other words, or read a section from the list.", shown(asked))
		out["sections"] = k.sections
	} else if len(matches) > maxGuideMatches {
		out["note"] = fmt.Sprintf("%d sections match; the %d best are shown. Add a word to narrow the search.", len(matches), maxGuideMatches)
		matches = matches[:maxGuideMatches]
	}
	out["matches"] = matches
	writeJSON(w, out)
}

func (k *knowledge) readSection(w http.ResponseWriter, id string) {
	if len([]rune(id)) > maxKnowledgeQuery {
		http.Error(w, fmt.Sprintf("name the guide section in at most %d characters", maxKnowledgeQuery), http.StatusBadRequest)
		return
	}
	for _, section := range k.sections {
		if section.ID == id {
			writeJSON(w, map[string]any{"id": section.ID, "title": section.Title, "text": section.text,
				"address": guideAddress(section.ID), "version": version})
			return
		}
	}
	names, labels := map[string][]string{}, map[string]string{}
	for _, section := range k.sections {
		names[section.ID] = []string{termKey(section.ID), termKey(section.Title)}
		labels[section.ID] = section.Title
	}
	http.Error(w, fmt.Sprintf("Conway's guide has no section %s. %s %s", shown(id),
		closestText(termKey(id), names, labels, "Nothing in the guide is close; the section list names every section."), versionText()),
		http.StatusNotFound)
}

func guideAddress(id string) string { return "docs.html#" + id }

// versionText ends a refusal with the version, so even "no such term" says
// which Conway was asked (specs/040-assistant-knowledge.md:169).
func versionText() string { return "This is Conway " + version + "." }

// shown is what a caller asked for, quoted and short enough to repeat in a
// refusal. The limit is applied after quoting: an unprintable character is
// written as an escape many times its own length.
func shown(asked string) string {
	quoted := []rune(strconv.Quote(asked))
	if len(quoted) > 80 {
		return string(quoted[:80]) + "…\""
	}
	return string(quoted)
}

// extract is the text around the first place any of the words appears.
func extract(text string, words []string) string {
	runes := []rune(text)
	lower := []rune(strings.ToLower(text))
	if len(lower) != len(runes) { // a letter whose lower case is longer; rare
		lower = runes
	}
	at := -1
	for _, word := range words {
		if i := runeIndex(lower, []rune(word)); i >= 0 && (at < 0 || i < at) {
			at = i
		}
	}
	if at < 0 {
		at = 0 // every word was in the title
	}
	start := max(0, at-extractBefore)
	for start > 0 && start < at && !unicode.IsSpace(runes[start-1]) {
		start++
	}
	end := min(len(runes), start+extractLength)
	for end < len(runes) && end > at && !unicode.IsSpace(runes[end]) {
		end--
	}
	out := strings.Join(strings.Fields(string(runes[start:end])), " ")
	if start > 0 {
		out = "… " + out
	}
	if end < len(runes) {
		out += " …"
	}
	return out
}

func runeIndex(text, word []rune) int {
	for i := 0; i+len(word) <= len(text); i++ {
		j := 0
		for j < len(word) && text[i+j] == word[j] {
			j++
		}
		if j == len(word) {
			return i
		}
	}
	return -1
}

// closestText names up to four known things whose name is near what was asked
// for: one contains the other, or they differ by a few letters.
func closestText(asked string, names map[string][]string, labels map[string]string, none string) string {
	type near struct {
		id       string
		distance int
	}
	var found []near
	askedLength := len([]rune(asked))
	if askedLength < 2 {
		return none // one letter is within a letter of anything short
	}
	allowed := max(1, askedLength/4)
	for id, keys := range names {
		best := -1
		for _, key := range keys {
			d := editDistance(asked, key)
			if askedLength >= 3 && len([]rune(key)) >= 3 && (strings.Contains(key, asked) || strings.Contains(asked, key)) {
				d = min(d, 1)
			}
			if d <= allowed && (best < 0 || d < best) {
				best = d
			}
		}
		if best >= 0 {
			found = append(found, near{id, best})
		}
	}
	if len(found) == 0 {
		return none
	}
	sort.Slice(found, func(i, j int) bool {
		if found[i].distance != found[j].distance {
			return found[i].distance < found[j].distance
		}
		return found[i].id < found[j].id
	})
	if len(found) > 4 {
		found = found[:4]
	}
	parts := make([]string, len(found))
	for i, f := range found {
		parts[i] = fmt.Sprintf("%s (%s)", labels[f.id], f.id)
	}
	return "Closest: " + strings.Join(parts, ", ") + "."
}

func editDistance(a, b string) int {
	x, y := []rune(a), []rune(b)
	row := make([]int, len(y)+1)
	for j := range row {
		row[j] = j
	}
	for i := 1; i <= len(x); i++ {
		prev := row[0]
		row[0] = i
		for j := 1; j <= len(y); j++ {
			cost := 1
			if x[i-1] == y[j-1] {
				cost = 0
			}
			prev, row[j] = row[j], min(row[j]+1, row[j-1]+1, prev+cost)
		}
	}
	return row[len(y)]
}
