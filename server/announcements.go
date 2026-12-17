package main

import (
	"encoding/json"
	"io"
	"net/http"

	"conway/server/auth"
	"conway/server/db"
)

type announcementAction struct {
	Type   string `json:"type"`
	Route  string `json:"route,omitempty"`
	Target string `json:"target,omitempty"`
	Parent string `json:"parent,omitempty"`
}

type featureAnnouncement struct {
	ID          string             `json:"id"`
	Title       string             `json:"title"`
	Description string             `json:"description"`
	Action      announcementAction `json:"action"`
	db.FeatureAnnouncementState
}

// specs/022-feature-announcements.md:192: stable versioned IDs and local actions.
// Availability is checked for reads AND acknowledgements, never trusted from UI.
func (s *server) announcementCatalog(c auth.Claims) []featureAnnouncement {
	features := []featureAnnouncement{}
	if c.Sub == "" || c.GameID != "" {
		return features
	}

	// People a plan is shared with meet these too, whatever their other roles:
	// an editor with no manager role is the one most likely to have a save
	// refused (specs/042-plan-sharing.md:296).
	shared := []featureAnnouncement{
		{ID: "team-progress-v1", Title: "Enter progress for each team on an initiative", Description: "If you can edit a plan, edit an initiative in Plan commitments to enter a percentage done for each team working on it; with the view or comment role you see the result. A team's own figure sets how much of that team's work is left in its load, the schedule and the plan score; a team left blank uses the initiative's figure. The dialog shows the overall figure, weighted by each team's weeks. Progress counts only when the initiative is marked in flight.", Action: announcementAction{Type: "menu", Target: "docs-btn", Parent: "help-btn"}},
		{ID: "plan-shared-reading-v1", Title: "Read a shared plan's reviews, queue and forecasts", Description: "In a plan shared with you, Next work, Review execution, Forecasts, Planning assistant and Linked Google Sheets now open for every role. You can read them, compare forecast scenarios and ask the assistant's guided questions. Recording, confirming and applying stay with the plan's owner and administrators, and each view says so.", Action: announcementAction{Type: "menu", Target: "docs-btn", Parent: "help-btn"}},
		featureAnnouncement{ID: "plan-save-conflict-v1", Title: "Two people can change one plan without losing work", Description: "When someone else has changed a shared plan since you opened it, your save is no longer applied over theirs. Conway says who changed the plan and when, keeps what you entered on screen, and offers Reload plan so you can see their change and make yours again. The guide explains what counts as a change.", Action: announcementAction{Type: "menu", Target: "docs-btn", Parent: "help-btn"}},
		featureAnnouncement{ID: "plan-comments-v1", Title: "Comment on a plan", Description: "Open a plan and choose Comments to write on the plan or on one initiative, and to resolve a comment once it is dealt with. The plan head shows how many are open, and an initiative with open comments is marked. Share now offers a Can comment role, by name or for anyone signed in with the link. A comment never changes the plan.", Action: announcementAction{Type: "route", Route: "?view=plan", Target: "plan-comments", Parent: "plan-btn"}},
	}
	if s.db != nil && !c.Has("manager") && !c.Has("admin") {
		features = append(features, shared...)
	}
	if c.Has("manager") || c.Has("admin") {
		if s.db != nil {
			features = append(features, featureAnnouncement{ID: "scrollable-timeline-v1", Title: "Read long timelines and reveal full names", Description: "Scroll through later weeks while labels stay visible. Drag the divider beside timeline labels, or use its arrow keys, to reveal longer initiative names without changing the plan.", Action: announcementAction{Type: "route", Route: "?view=plan&planView=timeline", Target: "view-timeline", Parent: "plan-btn"}})
			features = append(features, featureAnnouncement{ID: "timeline-push-preview-v1", Title: "Drag work and see what moves", Description: "Work you place by hand on the By team timeline now keeps its week, and other work flows around it. Hold a drag for a moment to read what releasing there would move and which commit dates change.", Action: announcementAction{Type: "route", Route: "?view=plan&planView=timeline&lens=pod", Target: "view-timeline", Parent: "plan-btn"}})
			features = append(features, shared...)
			features = append(features, featureAnnouncement{ID: "plan-sharing-v1", Title: "Share a plan with other people", Description: "Open a plan and choose Share to give a person the view or edit role by the name they sign in with, or let anyone signed in with the link view it. They do not need the manager role, only to be able to sign in to Conway. Plans shared with you are listed apart from your own, with the owner and your role. Only the owner or an administrator shares a plan.", Action: announcementAction{Type: "route", Route: "?view=plan", Target: "plan-share", Parent: "plan-btn"}})
			features = append(features, featureAnnouncement{ID: "plan-versions-v1", Title: "Save a version before you try an alternative", Description: "Keep your plan as it stands under a name, up to 50 versions per plan, then compare two versions or a version with the working plan in History, including how the plan score moved when both have a score. A version is not an agreement and does not change the plan. Find Save a version beside the plan's views and in History.", Action: announcementAction{Type: "route", Route: "?view=plan&planView=history", Target: "view-history", Parent: "plan-btn"}})
			features = append(features, featureAnnouncement{ID: "remaining-work-load-v1", Title: "Load now counts only the work that is left", Description: "For an initiative marked in flight, a team's load, the number in its circle and the plan score's Capacity now count what is left to do, as the schedule already did. A team that is nearly finished no longer reads as overloaded. Plans with no work in flight are unchanged. Scores from before this change are not compared with scores after it.", Action: announcementAction{Type: "route", Route: "?view=plan&planView=network", Target: "plan-view-network", Parent: "plan-btn"}})
			features = append(features, featureAnnouncement{ID: "assistant-knowledge-v1", Title: "Read the Dependencies diagram with help beside it", Description: "The Dependencies diagram now explains its numbers, circle sizes and ring colours beside it, and the guide has a section on reading it. Your own AI assistant can read the same glossary and guide through conway-mcp, so it looks a term up instead of guessing.", Action: announcementAction{Type: "route", Route: "?view=plan&planView=network", Target: "plan-view-network", Parent: "plan-btn"}})
			features = append(features, featureAnnouncement{ID: "plan-score-v1", Title: "See whether a change made your plan better", Description: "Every plan now has a score from 0 to 100 with a word, shown above its views. It combines delivery on time, team capacity, dependency problems and how completely the plan is specified. Point at any part to read why it counted as it did, and every save and preview says how the score moved.", Action: announcementAction{Type: "route", Route: "?view=plan&planView=network", Target: "plan-view-network", Parent: "plan-btn"}})
			features = append(features, featureAnnouncement{ID: "assistant-tools-v1", Title: "Ask your own assistant about a plan", Description: "A small tool server, conway-mcp, lets an AI assistant that can call tools read your plans, schedules and comparisons with a read-only access token. It cannot change a plan. The guide explains setup and limits.", Action: announcementAction{Type: "menu", Target: "docs-btn", Parent: "help-btn"}})
			features = append(features, featureAnnouncement{ID: "api-tokens-v1", Title: "Read your plans from a program", Description: "Create a read-only access token under API tokens, beside your name, and a script or your own AI assistant's tool server can read your plans and run schedules as you. The guide explains what a token can and cannot do.", Action: announcementAction{Type: "menu", Target: "docs-btn", Parent: "help-btn"}})
			features = append(features, featureAnnouncement{ID: "plan-history-v1", Title: "See how your plan changed", Description: "Conway now keeps earlier states of a plan automatically. Open History in a plan to compare any two points: added and removed initiatives, priority, scope and target changes, and how commitments moved.", Action: announcementAction{Type: "route", Route: "?view=plan&planView=history", Target: "view-history", Parent: "plan-btn"}})
			features = append(features, featureAnnouncement{ID: "roster-initiative-sample-v1", Title: "Start a workbook with your own teams", Description: "Attach a roster in Plan setup, then download an initiatives sample with matching team columns. Replace the example work and preview the workbook before saving.", Action: announcementAction{Type: "route", Route: "?view=plan&planView=setup", Target: "plan-init-sample", Parent: "plan-btn"}})
			features = append(features, featureAnnouncement{ID: "forecast-registration-v1", Title: "Freeze a model before future work", Description: "Register a probability estimate from completed history, then assess new predictions against its frozen fit. Find Registered models in Forecasts > Prediction history.", Action: announcementAction{Type: "route", Route: "?view=plan&planView=forecast", Target: "view-forecast", Parent: "plan-btn"}})
			features = append(features, featureAnnouncement{ID: "forecast-model-evaluation-v1", Title: "Test forecast learning on later work", Description: "Fit a simple probability estimate from earlier completed evidence, then evaluate later distinct work. See sample gaps, outcome coverage and probability errors in Prediction history.", Action: announcementAction{Type: "route", Route: "?view=plan&planView=forecast", Target: "view-forecast", Parent: "plan-btn"}})
			features = append(features, featureAnnouncement{ID: "forecast-history-validation-v1", Title: "Validate forecasts across history", Description: "Check recorded predictions across distinct work groups. See monthly coverage, repeated work and evidence gaps without inflating counts from repeated forecasts.", Action: announcementAction{Type: "route", Route: "?view=plan&planView=forecast", Target: "view-forecast", Parent: "plan-btn"}})
			features = append(features, featureAnnouncement{ID: "forecast-prediction-history-v1", Title: "Learn from recorded predictions", Description: "Record a forecast before outcomes are known, then compare it with a later Jira capture. See observed coverage, pending work and explicit scope exclusions in Forecasts.", Action: announcementAction{Type: "route", Route: "?view=plan&planView=forecast", Target: "view-forecast", Parent: "plan-btn"}})
			features = append(features, featureAnnouncement{ID: "portfolio-forecasts-v1", Title: "Explore uncertainty before committing", Description: "Compare shorter estimates, your saved plan, and longer estimates with shared disruption. See sensitive commitments and inspect the evidence behind them.", Action: announcementAction{Type: "route", Route: "?view=plan&planView=forecast", Target: "view-forecast", Parent: "plan-btn"}})
			features = append(features, featureAnnouncement{ID: "planning-assistant-v1", Title: "Ask about your saved plan", Description: "Explain scheduling constraints, inspect agreement changes and prepare an evidence-linked review agenda from your plan.", Action: announcementAction{Type: "route", Route: "?view=plan&planView=assistant", Target: "view-assistant", Parent: "plan-btn"}})
			features = append(features, featureAnnouncement{ID: "reliable-evidence-v1", Title: "Keep review evidence current", Description: "Save a Jira capture source, schedule dated snapshots, recover failed attempts and inspect stable team identities from Measure > Snapshots.", Action: announcementAction{Type: "menu", Target: "obs-snapshots", Parent: "explore-btn"}})
		}
		features = append(features, featureAnnouncement{
			ID: "team-ready-work-v1", Title: "Review your team's next work",
			Description: "See the scheduled release window, confirm operational prerequisites, and record release or deferral decisions without changing the plan.",
			Action:      announcementAction{Type: "route", Route: "?view=plan&planView=ready", Target: "view-ready", Parent: "plan-btn"},
		})
		features = append(features, featureAnnouncement{
			ID: "execution-review-v1", Title: "Review execution against your plan",
			Description: "Open a plan's Review execution view to compare its baseline with an imported snapshot, inspect evidence gaps, and record review decisions.",
			Action:      announcementAction{Type: "route", Route: "?view=plan&planView=execution", Target: "view-execution", Parent: "plan-btn"},
		})
		features = append(features, featureAnnouncement{
			ID: "weekly-execution-review-v1", Title: "Complete a weekly execution review",
			Description: "Complete a weekly agenda, follow actions through resolution, and keep an immutable record of each review's evidence and outcomes.",
			Action:      announcementAction{Type: "route", Route: "?view=plan&planView=execution", Target: "view-execution", Parent: "plan-btn"},
		})
		if s.sheetsProvider != nil {
			features = append(features, featureAnnouncement{
				ID: "linked-sheet-import-v1", Title: "Refresh planning inputs from linked sheets",
				Description: "Open a plan's Linked sheets controls to connect a sheet, preview its current inputs, and choose when to apply them.",
				Action:      announcementAction{Type: "route", Route: "?view=plan", Target: "plan-linked-sheets", Parent: "plan-btn"},
			})
		}
	}
	features = append(features, featureAnnouncement{
		ID: "guide-navigation-v1", Title: "Find help where you work",
		Description: "Search the guide, follow a planning walkthrough, or open help for your current view from the Help menu.",
		Action:      announcementAction{Type: "menu", Target: "docs-btn", Parent: "help-btn"},
	})
	return features
}

func (s *server) handleAnnouncements(w http.ResponseWriter, r *http.Request, c auth.Claims) {
	w.Header().Set("Cache-Control", "no-store")
	if r.Method != http.MethodGet {
		methodNotAllowed(w, r)
		return
	}
	if c.Sub == "" || c.GameID != "" {
		http.Error(w, "account authentication required", http.StatusUnauthorized)
		return
	}
	if s.db == nil {
		http.Error(w, "announcement persistence unavailable", http.StatusServiceUnavailable)
		return
	}
	states, err := s.db.LoadFeatureAnnouncements(r.Context(), c.Sub)
	if err != nil {
		s.announcementFailure(w, r, err)
		return
	}
	features := s.announcementCatalog(c)
	for i := range features {
		features[i].FeatureAnnouncementState = states[features[i].ID]
	}
	writeJSON(w, struct {
		Features []featureAnnouncement `json:"features"`
	}{features})
}

func (s *server) handleAnnouncementAck(w http.ResponseWriter, r *http.Request, c auth.Claims) {
	w.Header().Set("Cache-Control", "no-store")
	if r.Method != http.MethodPost {
		methodNotAllowed(w, r)
		return
	}
	if c.Sub == "" || c.GameID != "" {
		http.Error(w, "account authentication required", http.StatusUnauthorized)
		return
	}
	var body struct {
		ID   string `json:"id"`
		Kind string `json:"kind"`
	}
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&body); err != nil {
		http.Error(w, "invalid acknowledgement", http.StatusBadRequest)
		return
	}
	if err := decoder.Decode(&struct{}{}); err != io.EOF {
		http.Error(w, "invalid acknowledgement", http.StatusBadRequest)
		return
	}
	if body.Kind != "announced" && body.Kind != "visited" {
		http.Error(w, "invalid acknowledgement kind", http.StatusBadRequest)
		return
	}
	eligible := false
	for _, feature := range s.announcementCatalog(c) {
		if feature.ID == body.ID {
			eligible = true
			break
		}
	}
	if !eligible {
		http.Error(w, "feature not found", http.StatusNotFound)
		return
	}
	if s.db == nil {
		http.Error(w, "announcement persistence unavailable", http.StatusServiceUnavailable)
		return
	}
	if err := s.db.AcknowledgeFeatureAnnouncement(r.Context(), c.Sub, body.ID, body.Kind); err != nil {
		s.announcementFailure(w, r, err)
		return
	}
	states, err := s.db.LoadFeatureAnnouncements(r.Context(), c.Sub)
	if err != nil {
		s.announcementFailure(w, r, err)
		return
	}
	writeJSON(w, struct {
		ID string `json:"id"`
		db.FeatureAnnouncementState
	}{body.ID, states[body.ID]})
}

func (s *server) announcementFailure(w http.ResponseWriter, r *http.Request, err error) {
	s.logger().Error().Err(err).Str("path", r.URL.Path).Msg("announcement persistence failed")
	http.Error(w, "Announcement history could not be saved or loaded. Try again.", http.StatusServiceUnavailable)
}
