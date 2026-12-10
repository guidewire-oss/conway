package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

const serverInstructions = "Read-only access to the caller's Conway plans. Conway schedules initiatives across teams against capacity. " +
	"For a question about a plan, start with list_plans to get a plan id; the plan tools take that id as `plan`. " +
	"Nothing here can change a plan: what_if and the comparisons compute and discard. " +
	"Conway also explains itself: about_conway says what it is for and lists its guide, define_term gives the meaning of a term " +
	"or a result field when the glossary covers it, with how it is derived where that is recorded, and search_guide and read_guide read the user guide. " +
	"Look a term up with define_term before explaining it; when it offers only the closest terms, say the glossary has no entry rather than using one of them. Prefer a result's own stated reason to your own inference. " +
	"When a tool returns an error, tell the person what it says; it names the fix."

type termArgs struct {
	Term string `json:"term,omitempty" jsonschema:"the word, field name or label to define; leave out to list every term"`
}

type searchArgs struct {
	Query string `json:"query" jsonschema:"words to look for in the guide; every word must appear in a section"`
}

type sectionArgs struct {
	Section string `json:"section" jsonschema:"the guide section id, from about_conway or search_guide"`
}

type planArgs struct {
	Plan string `json:"plan" jsonschema:"the plan id, from list_plans"`
}

type scheduleArgs struct {
	Plan   string `json:"plan" jsonschema:"the plan id, from list_plans"`
	Detail bool   `json:"detail,omitempty" jsonschema:"also return the week-by-week capacity grid and the ordering rules tried; large, leave false unless needed"`
}

type askArgs struct {
	Plan       string `json:"plan" jsonschema:"the plan id, from list_plans"`
	Task       string `json:"task" jsonschema:"schedule (why an initiative lands where it does), changes (what moved since the agreement) or review (what to look at in the weekly review)"`
	Initiative string `json:"initiative,omitempty" jsonschema:"an initiative name, to narrow the answer"`
	Team       string `json:"team,omitempty" jsonschema:"a team name, to narrow the answer"`
	ReviewDate string `json:"reviewDate,omitempty" jsonschema:"for review: the review date as YYYY-MM-DD; today if empty"`
	Timezone   string `json:"timezone,omitempty" jsonschema:"an IANA time zone such as Europe/Warsaw, used to work out today; UTC if empty or unknown"`
}

type lever struct {
	Type       string  `json:"type" jsonschema:"addCapacity, unpair, descope, defer, reduceWip, reassign or dropPod"`
	Pod        string  `json:"pod,omitempty" jsonschema:"the team: for addCapacity, unpair, reassign (from) and dropPod"`
	ToPod      string  `json:"toPod,omitempty" jsonschema:"for reassign: the team that takes the work"`
	Initiative string  `json:"initiative,omitempty" jsonschema:"for descope and defer; optional for dropPod, where empty means every initiative"`
	N          float64 `json:"n,omitempty" jsonschema:"addCapacity: tracks to add; descope and reduceWip: a fraction from 0 to 1"`
}

type whatIfArgs struct {
	Plan   string  `json:"plan" jsonschema:"the plan id, from list_plans"`
	Levers []lever `json:"levers" jsonschema:"the changes to try together; nothing is saved"`
}

type compareHistoryArgs struct {
	Plan string `json:"plan" jsonschema:"the plan id, from list_plans"`
	From string `json:"from" jsonschema:"the earlier point's ref, from list_history"`
	To   string `json:"to" jsonschema:"the later point's ref, from list_history; the ref named working is the plan as it is now"`
}

type compareAgreementArgs struct {
	Plan      string `json:"plan" jsonschema:"the plan id, from list_plans"`
	Agreement string `json:"agreement" jsonschema:"the agreement id, from list_agreements"`
}

// scheduleBulk is what get_schedule leaves out unless detail is asked for
// (specs/038-assistant-tool-server.md:125): the grid is most of the bytes and
// answers a question few conversations ask. The plan score has its own tool,
// get_plan_score, so its per-initiative reasons are not repeated here.
var scheduleBulk = []string{"podWeeks", "rulesTried", "wipModels", "score"}

// newServer registers the fixed tool list (spec 038 Decision 3). Each tool is
// one Conway request that reads or computes; none saves.
func newServer(c *conway, version string) *mcp.Server {
	s := mcp.NewServer(&mcp.Implementation{Name: "conway", Title: "Conway plans", Version: version},
		&mcp.ServerOptions{Instructions: serverInstructions})

	add(s, "whoami", "Who am I in Conway",
		"Whose access token this is and which roles the account holds. Use it to check the connection.",
		func(ctx context.Context, _ struct{}) ([]byte, error) {
			return c.call(ctx, http.MethodGet, "/api/me", nil, nil)
		})
	add(s, "list_plans", "List plans",
		"The plans the token's owner can open, with their ids and names.",
		func(ctx context.Context, _ struct{}) ([]byte, error) {
			return c.call(ctx, http.MethodGet, "/api/plan", nil, nil)
		})
	add(s, "get_plan", "Read a plan",
		"A plan's inputs as saved: teams and their capacity, initiatives with estimates, dependencies and wanted dates, and the scheduling settings. For computed dates use get_schedule.",
		func(ctx context.Context, a planArgs) ([]byte, error) {
			p, err := planPath(a.Plan, "")
			if err != nil {
				return nil, err
			}
			return c.call(ctx, http.MethodGet, p, nil, nil)
		})
	add(s, "get_schedule", "Compute the schedule",
		"The schedule computed from the saved plan: each initiative's start, finish and commit date and whether it fits the period, plus warnings, conflicts and the assumptions used.",
		func(ctx context.Context, a scheduleArgs) ([]byte, error) {
			p, err := planPath(a.Plan, "/schedule")
			if err != nil {
				return nil, err
			}
			if a.Detail {
				// Conway computes the per-model comparison only when asked.
				return c.call(ctx, http.MethodPost, p, nil, map[string]any{"wipModels": true})
			}
			raw, err := c.call(ctx, http.MethodPost, p, nil, struct{}{})
			if err != nil {
				return nil, err
			}
			return without(raw, scheduleBulk), nil
		})
	add(s, "get_plan_score", "Read the plan score",
		"How deliverable the saved plan is, from 0 to 100 with a word (On track, Needs attention, At risk, Critical): the four components and their points, the scope scored, what costs the most, and for every initiative and team the reason it counted as it did. Use the reasons as written; they are the ones Conway shows.",
		func(ctx context.Context, a planArgs) ([]byte, error) {
			p, err := planPath(a.Plan, "/schedule")
			if err != nil {
				return nil, err
			}
			// only=score keeps the answer small; an older Conway ignores it and
			// sends the whole schedule, from which the score is still read.
			raw, err := c.call(ctx, http.MethodPost, p, url.Values{"only": {"score"}}, struct{}{})
			if err != nil {
				return nil, err
			}
			var sched struct {
				Score json.RawMessage `json:"score"`
			}
			if err := json.Unmarshal(raw, &sched); err != nil || len(sched.Score) == 0 || string(sched.Score) == "null" {
				return nil, sayf("This Conway does not compute a plan score yet; it needs a newer version.")
			}
			return sched.Score, nil
		})
	add(s, "ask_plan", "Ask a guided question",
		"One of Conway's three guided answers, computed without a language model: why the schedule is what it is, what changed since the agreement, or what the weekly review should look at. The review is a manual one: it does not use imported delivery progress.",
		func(ctx context.Context, a askArgs) ([]byte, error) {
			p, err := planPath(a.Plan, "/assistant")
			if err != nil {
				return nil, err
			}
			if a.Task != "schedule" && a.Task != "changes" && a.Task != "review" {
				return nil, sayf("%s", "task must be schedule, changes or review. For any other question, read the plan with get_plan and get_schedule and answer from that.")
			}
			// allowExternal is never sent, so Conway never forwards this to a model
			// of its own (specs/038-assistant-tool-server.md:127).
			body := map[string]any{
				"task": a.Task, "initiative": a.Initiative, "team": a.Team,
				"reviewDate": a.ReviewDate, "timezone": a.Timezone,
			}
			if a.Task == "review" {
				// Conway makes the caller choose between a progress snapshot and a
				// manual review. No tool lists snapshots yet, so the review is manual
				// and Conway's answer says measured progress is unknown.
				body["snapshotId"] = "manual"
				// Conway requires both; an assistant rarely knows either.
				zone := a.Timezone
				where, err := time.LoadLocation(zone)
				if err != nil || zone == "" {
					zone, where = "UTC", time.UTC
				}
				body["timezone"] = zone
				if a.ReviewDate == "" {
					body["reviewDate"] = time.Now().In(where).Format("2006-01-02")
				}
			}
			return c.call(ctx, http.MethodPost, p, nil, body)
		})
	add(s, "what_if", "Try a change without saving",
		"Lead times and fit before and after a set of levers: add capacity to a team, unpair, descope or defer an initiative, reduce work in progress, reassign work or drop a team. The answer includes how the levers would move the plan score, and why. The saved plan is not touched.",
		func(ctx context.Context, a whatIfArgs) ([]byte, error) {
			p, err := planPath(a.Plan, "/simulate")
			if err != nil {
				return nil, err
			}
			if len(a.Levers) == 0 {
				return nil, sayf("%s", "levers is empty, so there is nothing to try. Give at least one, for example {\"type\":\"addCapacity\",\"pod\":\"Atlas\",\"n\":1}.")
			}
			return c.call(ctx, http.MethodPost, p, nil, map[string]any{"levers": a.Levers})
		})
	add(s, "list_history", "List history points",
		"The points in a plan's history that can be compared: the plan as it is now, automatic checkpoints, named agreements and the named versions a person saved on purpose, each with its kind and a ref. A version is not a commitment; only an agreement is. Versions cannot be saved or deleted from here.",
		func(ctx context.Context, a planArgs) ([]byte, error) {
			p, err := planPath(a.Plan, "/history")
			if err != nil {
				return nil, err
			}
			return c.call(ctx, http.MethodGet, p, nil, nil)
		})
	add(s, "compare_history", "Compare two history points",
		// A version ref (version:<id>) is a point like any other.
		"What changed between two points in a plan's history: inputs that differ and commit dates that moved.",
		func(ctx context.Context, a compareHistoryArgs) ([]byte, error) {
			p, err := planPath(a.Plan, "/history/compare")
			if err != nil {
				return nil, err
			}
			if strings.TrimSpace(a.From) == "" || strings.TrimSpace(a.To) == "" {
				return nil, sayf("%s", "from and to are both needed. Take the refs from list_history.")
			}
			return c.call(ctx, http.MethodGet, p, url.Values{"from": {a.From}, "to": {a.To}}, nil)
		})
	add(s, "list_agreements", "List saved agreements",
		"The schedules saved as agreements (baselines) for a plan, with ids and which one is active.",
		func(ctx context.Context, a planArgs) ([]byte, error) {
			p, err := planPath(a.Plan, "/baseline")
			if err != nil {
				return nil, err
			}
			return c.call(ctx, http.MethodGet, p, nil, nil)
		})
	add(s, "compare_to_agreement", "Compare the plan to an agreement",
		"How today's computed schedule differs from a saved agreement: which commit dates moved and by how much.",
		func(ctx context.Context, a compareAgreementArgs) ([]byte, error) {
			id, err := segment("agreement", a.Agreement, "list_agreements")
			if err != nil {
				return nil, err
			}
			p, err := planPath(a.Plan, "/baseline/"+id+"/compare")
			if err != nil {
				return nil, err
			}
			return c.call(ctx, http.MethodPost, p, nil, struct{}{})
		})
	add(s, "about_conway", "What Conway is for",
		"What Conway is for, the planning model it uses in a few sentences, the version of the connected Conway and the sections of its user guide. Start here for a question about Conway itself rather than about one plan.",
		func(ctx context.Context, _ struct{}) ([]byte, error) {
			return c.call(ctx, http.MethodGet, knowledgePath, nil, nil)
		})

	add(s, "define_term", "Define a Conway term",
		"What a Conway term means and how its value is derived: a word on the page (load, buffer, drum, ring colour), a field in a tool result (commitWeek, rho, bindingConstraint) or part of the plan score. Returns the definition, the derivation where there is one and the guide section that explains it. With no term, lists every term. An unknown term is answered with the closest known ones.",
		func(ctx context.Context, a termArgs) ([]byte, error) {
			var query url.Values
			if term := strings.TrimSpace(a.Term); term != "" {
				query = url.Values{"term": {term}}
			}
			return c.call(ctx, http.MethodGet, knowledgePath+"/glossary", query, nil)
		})

	add(s, "search_guide", "Search the Conway guide",
		"Find the sections of Conway's user guide that mention every word of the query, best match first, each with a short extract. Follow with read_guide for the whole section. When nothing matches, the answer says so and lists the sections.",
		func(ctx context.Context, a searchArgs) ([]byte, error) {
			query := strings.TrimSpace(a.Query)
			if query == "" {
				return nil, sayf("%s", "query is empty. Say what to look for, or use about_conway for the list of sections.")
			}
			return c.call(ctx, http.MethodGet, knowledgePath+"/guide", url.Values{"q": {query}}, nil)
		})

	add(s, "read_guide", "Read a section of the Conway guide",
		"The text of one section of Conway's user guide, with its title and its address in the app. Take the section id from about_conway, search_guide or a term's guide field.",
		func(ctx context.Context, a sectionArgs) ([]byte, error) {
			id, err := segment("section", a.Section, "about_conway")
			if err != nil {
				return nil, err
			}
			return c.call(ctx, http.MethodGet, knowledgePath+"/guide/"+id, nil, nil)
		})
	return s
}

// add registers one read-only tool. A failure becomes an error result whose
// text is the reason (specs/038-assistant-tool-server.md:122), never a
// protocol error the person would not see.
func add[In any](s *mcp.Server, name, title, description string, run func(context.Context, In) ([]byte, error)) {
	closed := false
	mcp.AddTool(s, &mcp.Tool{
		Name: name, Title: title, Description: description,
		Annotations: &mcp.ToolAnnotations{Title: title, ReadOnlyHint: true, IdempotentHint: true, OpenWorldHint: &closed},
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in In) (*mcp.CallToolResult, any, error) {
		out, err := run(ctx, in)
		if err != nil {
			res := &mcp.CallToolResult{}
			res.SetError(err)
			return res, nil, nil
		}
		return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: string(out)}}}, nil, nil
	})
}

// planPath builds /api/plan/{id}{suffix}, refusing an id that could not be one.
func planPath(plan, suffix string) (string, error) {
	id, err := segment("plan", plan, "list_plans")
	if err != nil {
		return "", err
	}
	return "/api/plan/" + id + suffix, nil
}

// segment makes a value safe as one path segment. An id with a slash is not
// an id; escaping it would only turn a typo into a confusing 404.
func segment(what, value, source string) (string, error) {
	v := strings.TrimSpace(value)
	if v == "" {
		return "", sayf("%s", what+" is empty. Take the id from "+source+".")
	}
	if strings.ContainsAny(v, "/?#") || v == "." || v == ".." {
		return "", sayf("%s", what+" \""+v+"\" is not an id. Take the id from "+source+".")
	}
	return url.PathEscape(v), nil
}

// without drops top-level keys from a JSON object. Anything that is not an
// object is returned as it came.
func without(raw []byte, keys []string) []byte {
	var obj map[string]json.RawMessage
	if json.Unmarshal(raw, &obj) != nil || obj == nil {
		return raw
	}
	for _, k := range keys {
		delete(obj, k)
	}
	out, err := json.Marshal(obj)
	if err != nil {
		return raw
	}
	return out
}
