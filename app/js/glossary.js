export default {
  "purpose": "Conway helps a manager decide what a group of teams can deliver in a planning period. It takes a roster, initiatives with estimates and dependencies, and a scheduling policy, and produces a deterministic schedule: when each initiative would commit, what holds it, and which team constrains the plan. The same inputs always give the same schedule; it is a forecast to plan with, not a promise of delivery.",
  "model": "Teams have tracks, the number of pieces of work they can carry at once. Initiatives ask for weeks of work from one or more teams, in a stated priority and with dependencies between teams. The schedule places that work in priority order against each team’s capacity and a work-in-progress limit, adds a buffer, and reports a commit date and a verdict for each initiative. The plan score summarises how deliverable the result is; history, agreements and what-if levers compare one state of the plan with another.",
  "terms": {
    "plan-score": {
      "label": "Plan score",
      "tip": "How deliverable this plan is, from 0 to 100: delivery on time (40), work within team capacity (30), freedom from dependency problems (15) and how completely the plan is specified (15). It describes this plan over time; it is not for comparing plans.",
      "guide": "plan-score",
      "fields": [
        "score"
      ]
    },
    "score-delivery": {
      "label": "Delivery",
      "tip": "The share of total initiative weight (cost of delay, tier and priority) earned as credit for committing on time. On time means by the target date, or by the end of the period when there is none. A late initiative keeps part of its credit until it is a full period late.",
      "guide": "plan-score"
    },
    "plan-sharing": {
      "label": "Shared plan",
      "aliases": ["share", "sharing", "shared with you", "shared with me", "general access", "share link"],
      "tip": "A plan its owner has let other people open. Each person has one role on it: view, comment or edit. Anyone it is not shared with cannot tell that it exists.",
      "derived": "Set by the plan's owner or an administrator under Share: by name, for up to 200 people, or for anyone signed in who has the link, which gives view or comment and never edit. A person has the higher of the role given by name and the link's.",
      "guide": "plan-sharing"
    },
    "plan-role": {
      "label": "Role on a plan",
      "aliases": ["access", "can view", "can comment", "can edit", "view role", "comment role", "edit role", "owner", "sharedBy"],
      "tip": "What you may do with one plan. Owner: everything, including sharing and agreements. Can edit: change the plan and save versions. Can comment: read it, try changes without saving them, and comment. Can view: read it and try changes without saving them.",
      "derived": "Owner for the plan's owner and for administrators; otherwise the higher of the role the owner gave you by name and the plan's general access. A plan list gives it as access, with the owner as sharedBy.",
      "guide": "plan-sharing"
    },
    "plan-comment": {
      "label": "Comment",
      "aliases": ["comments", "open comment", "open comments", "resolved comment", "resolve", "reopen"],
      "tip": "A note on a plan or on one of its initiatives, read by everyone who can open the plan. It is open until someone resolves it, and it never changes the plan.",
      "derived": "Written by a person with the comment role or above. The plan head counts the open ones, and an initiative is marked with the number of open comments written against its name. Resolved by its author, a person with the edit role or the owner.",
      "guide": "plan-comments"
    },
    "plan-version": {
      "label": "Version",
      "aliases": ["named version", "saved version", "save a version"],
      "tip": "The plan as it was saved at one moment, kept on purpose under a name so it can be compared later. It is not a commitment: only an agreement is measured against in Review execution.",
      "derived": "Saved with Save a version. It holds the same inputs an automatic checkpoint holds: teams, initiatives, scheduling settings, period length and capacity loss. A plan holds at most 50.",
      "guide": "plan-versions"
    },
    "score-capacity": {
      "label": "Capacity",
      "tip": "The share of all the work still asked for that falls on a team with room for it in this period. Work already done on an initiative in flight is not counted.",
      "guide": "plan-score"
    },
    "score-flow": {
      "label": "Flow",
      "tip": "The share of total initiative weight (cost of delay, tier and priority) held by initiatives with no dependency cycle and no dependency on a team that is not part of the initiative.",
      "guide": "plan-score"
    },
    "score-certainty": {
      "label": "Certainty",
      "tip": "How completely the plan is specified: the average of the share of team work that has an estimate and the share of total initiative weight that has a target date.",
      "guide": "plan-score"
    },
    "rho": {
      "label": "Load ρ",
      "tip": "How much a team is asked to do against what it can do: the work asked of it divided by its capacity over the same time. At 1.0 the team is asked for exactly what it can do. Delay grows sharply as load nears 1, and above 1 the work does not fit.",
      "derived": "In Plan Dependencies: weeks of work still asked of the team (what is left of work in flight, and all of the rest) ÷ weeks the team has available in the period (tracks × weeks in the period × (1 − capacity loss)). In the week-by-week view: that week's work ÷ that week's capacity.",
      "guide": "network-reading",
      "aliases": [
        "load",
        "utilization",
        "utilisation",
        "p",
        "rho now",
        "rho after"
      ],
      "fields": [
        "rho"
      ]
    },
    "wip": {
      "label": "WIP",
      "tip": "Work in progress — items started but not finished. The single strongest lever on flow: less started means more finished.",
      "fields": [
        "wipLimit"
      ]
    },
    "drum": {
      "label": "Drum",
      "tip": "The busiest team — the constraint the whole plan staggers around. Protecting its time protects every date.",
      "fields": [
        "drumPods"
      ]
    },
    "buffer": {
      "label": "Buffer",
      "tip": "Protective time added after the scheduled work, so a slip eats the buffer instead of the promise. Its size follows the plan settings and current critical chain.",
      "fields": [
        "bufferWeeks"
      ]
    },
    "commit": {
      "label": "Buffered finish",
      "tip": "The forecast finish including protective buffer, conditional on the current estimates, staffing, dependencies and calendar. Save an agreed baseline when the team accepts this forecast.",
      "fields": [
        "commitWeek"
      ]
    },
    "target": {
      "label": "Target date",
      "tip": "The date the business wants this done by. The scheduler treats it as fixed input; it never moves it for you.",
      "fields": [
        "targetWeek"
      ]
    },
    "weighted-late": {
      "label": "Weighted weeks late",
      "tip": "The plan’s total lateness, where a week late on an important initiative counts more. The engine first minimizes weighted unstarted work, then uses weighted lateness to break ties."
    },
    "verdict": {
      "label": "Verdict",
      "tip": "What the order says about the date: on time; late by N weeks; cannot fit (no ordering meets it — only less scope, more capacity or a later date helps); or no date set.",
      "fields": [
        "verdict"
      ]
    },
    "binds": {
      "label": "Binds",
      "tip": "What held this start back — dependency, team capacity, the org limit on started work, or a freeze."
    },
    "binding-constraint": {
      "label": "Binding constraint",
      "tip": "The one thing that set this start week. Named per initiative so \"why week 14?\" always has an answer.",
      "fields": [
        "bindingConstraint"
      ]
    },
    "wip-model": {
      "label": "Work-in-progress model",
      "tip": "Which initiatives count against the org-wide limit on started work: every one, only those touching the constraint, or none. A belief about multitasking the scheduler cannot settle for you."
    },
    "full-kit": {
      "label": "Full-kit gate",
      "tip": "A readiness bar: work may not start until the prerequisites are this complete. Prevents starting what cannot finish."
    },
    "baseline": {
      "label": "Baseline",
      "tip": "The agreed order, frozen with the exact inputs that produced it — so \"why did it say week 4?\" is answerable months later, and drift is measured, not remembered."
    },
    "diverged": {
      "label": "Diverged",
      "tip": "The plan’s inputs have changed since this baseline was saved, so its schedule no longer describes the plan. Compare to see what moved."
    },
    "atc": {
      "label": "ATC rank",
      "tip": "Appetite-to-cost ranking: how much value per unit of the constraint’s time. Cheap-to-the-drum, high-value work goes first."
    },
    "chain": {
      "label": "Chain",
      "tip": "The longest path of team-work this initiative needs, dependencies included — the part whose slip moves the date."
    },
    "carryover": {
      "label": "Carryover",
      "tip": "Work already in flight when the period starts. It cannot be un-started; the schedule accounts for its remaining weeks."
    },
    "streams": {
      "label": "Streams",
      "tip": "Parallel work-lanes a team runs — pairs count as one. Real capacity, not headcount."
    },
    "lanes": {
      "label": "Lanes",
      "tip": "How many things a team can work on at once: one per pair if they pair, one per developer if not. Work spread across lanes finishes proportionally faster."
    },
    "effort": {
      "label": "Effort estimate",
      "tip": "Total work for a team, in person/pair-weeks — not wall-clock time. 60 effort-weeks on a 3-lane team takes about 20 weeks."
    },
    "loss": {
      "label": "Capacity loss",
      "tip": "The fraction of a track's time that never becomes product work: PTO, interviews, support, on-call, ramp. 10% means a week of capacity delivers 4.5 days of work. Every pod can override the plan's global figure.",
      "fields": [
        "lossPct"
      ]
    },
    "siteOverlap": {
      "label": "Site overlap",
      "tip": "Shared working hours from site timezones and the modeled date. The finite planning scheduler currently adds zero timezone handoff delay; represent material coordination work explicitly."
    },
    "objective": {
      "label": "Objective (coverage, then lateness)",
      "tip": "The engine compares weighted unstarted work first, then weighted weeks late. Zero lateness does not prove that all work is scheduled: held initiatives have no completion dates. The two costs stay separate.",
      "fields": [
        "objectiveScore"
      ]
    },
    "optimize": {
      "label": "Optimize order",
      "tip": "Runs every dispatch rule and offers the best-scoring order as a suggestion. Sequencing is a hard problem with no single right answer — your call is the decision, this is the analysis."
    },
    "estimate-model": {
      "label": "Estimate model",
      "tip": "How the sheet’s estimate column is read: “effort” divides it across the team’s lanes; “wall-clock” treats it as one lane’s duration. Existing plans stay on wall-clock until switched."
    },
    "splitTax": {
      "label": "Splitting tax",
      "tip": "The overhead of dividing one piece of work across a team’s lanes — context, pairing up, hand-off. Charged in weeks each time work is split; blank turns splitting off."
    },
    "suggested": {
      "label": "Suggested rank",
      "tip": "Where the engine’s best order would place this initiative. It only ever suggests — your stated order is the plan until you accept."
    },
    "kingman": {
      "label": "Wait multiplier",
      "tip": "Queueing-inspired sensitivity factor rho / (1 - rho): 90% modeled load gives 9. This is a heuristic using a concurrency proxy, not a measurement of waiting or the full Kingman formula."
    },
    "freeze": {
      "label": "Freeze window",
      "tip": "A period when starts or completions are blocked — a change freeze or a site holiday. The schedule routes around it and names it as the reason."
    },
    "rho-now-after": {
      "label": "ρ now and ρ after",
      "tip": "A team’s load as the plan is saved (now) and with the what-if levers you are trying applied (after). With no levers there is nothing to compare, so after shows a dash.",
      "derived": "Both are weeks asked ÷ weeks available. Now uses the saved plan; after recomputes demand and capacity with every lever in the list applied. Nothing is saved.",
      "guide": "network-reading",
      "aliases": [
        "p now",
        "p after",
        "load now",
        "load after"
      ]
    },
    "network-node": {
      "label": "Team node",
      "tip": "One circle per team that an initiative needs: a team with work on an initiative's path, or a team that work waits on. The number inside is the weeks of work still asked of that team, counting only what is left of work in flight, and a larger circle means more weeks. Arrows point at the team that is waiting.",
      "derived": "Number: the team’s estimated weeks on the initiatives it is on the path for, less the share already done on work in flight (the team’s own progress when it has entered one, the initiative’s otherwise), rounded to a whole number. Radius: 8 + 16 × √(team weeks ÷ the largest team’s weeks), so the busiest team is the largest circle.",
      "guide": "network-reading",
      "aliases": [
        "node",
        "node number",
        "node size",
        "circle",
        "team circle"
      ]
    },
    "network-ring": {
      "label": "Ring colour",
      "tip": "The colour of a team’s ring shows its load: green when the team has plenty of room, shading towards red as the work asked of it approaches or passes what it can do in the period.",
      "derived": "A straight blend from green at load 0.3 or below to red at load 0.95 or above. A red ring therefore means the team is asked for about as much as it can do, or more.",
      "guide": "network-reading",
      "aliases": [
        "ring",
        "ring color",
        "node colour",
        "node color",
        "heat",
        "queue heat",
        "red circle"
      ]
    },
    "load-colours": {
      "label": "Load colours",
      "tip": "In the table under the network, a team’s load is red at 1 or more (asked for as much as or more than it can do), amber from 0.85, and green below that.",
      "derived": "Red when load ≥ 1, amber when load ≥ 0.85, green otherwise. A team with demand and no capacity shows ∞.",
      "guide": "network-reading",
      "aliases": [
        "load colors",
        "red amber green"
      ]
    },
    "team-progress": {
      "label": "Progress by team",
      "tip": "The share of one team’s weeks on an initiative that is already done, entered for that team. It sets how much of that team’s work is left. A team with none of its own uses the initiative’s progress.",
      "derived": "Entered in the initiative’s edit dialog, 0 to 100%. Team’s weeks left = team’s weeks × (1 − team’s progress). Counts only when the initiative is marked in flight.",
      "guide": "team-progress",
      "aliases": [
        "team progress",
        "progress per team",
        "team percent done"
      ]
    },
    "overall-progress": {
      "label": "Overall progress",
      "tip": "How far along an initiative in flight is as a whole, worked out from its teams and weighted by their weeks, so a large team counts for more than a small one.",
      "derived": "Weeks done across the initiative’s teams ÷ weeks entered across them, where a team’s weeks done = its weeks × its own progress, or × the initiative’s progress when it has none. Equal to the initiative’s progress when no team has its own. Never stored; worked out each time.",
      "guide": "team-progress",
      "aliases": [
        "initiative progress",
        "percent done",
        "aggregate progress"
      ]
    },
    "demand-weeks": {
      "label": "Weeks asked",
      "tip": "The weeks of work the plan still asks of a team: the sum of its estimates on every initiative it is on the path for, counting only what is left of work already in flight.",
      "derived": "Sum of the team’s estimated weeks on the initiatives it is on the path for. For an initiative marked in flight, each estimate is counted less the share already done (estimate × (1 − progress)), using the team’s own progress when it has entered one and the initiative’s otherwise. Work with no estimate adds nothing.",
      "guide": "network-reading",
      "aliases": [
        "demand",
        "remaining work",
        "weeks left",
        "weeks of demand"
      ],
      "fields": [
        "demandWeeks"
      ]
    },
    "capacity-weeks": {
      "label": "Weeks available",
      "tip": "The weeks of work a team can do in the plan’s period, after the share of time lost to support, meetings and leave.",
      "derived": "tracks × weeks in the period × (1 − capacity loss). A team of developers who pair has one track per pair.",
      "guide": "network-reading",
      "aliases": [
        "team capacity",
        "available weeks"
      ],
      "fields": [
        "capacityWeeks"
      ]
    },
    "tracks": {
      "label": "Tracks",
      "tip": "How many pieces of work a team can carry at the same time. Two developers who pair are one track; the same two working alone are two.",
      "derived": "Set on the team in the roster, or derived from its developers and whether they pair.",
      "guide": "plan-network",
      "fields": [
        "tracks"
      ]
    }
  }
}
