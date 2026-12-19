# Conway

**Org-flow modeling and planning, built on one idea:** organizations ship their
communication structure — so make that structure visible, price what it costs
you, and rehearse changing it before you change it for real.

Conway mines your issue tracker for the *actual* cross-team dependency network
(not the org chart), plans a period of work through a finite-capacity execution
scheduler that says which initiatives will fit and which will slip and **why**,
and lets you rehearse org changes — including the inverse Conway manoeuvre the
name promises — in a multi-team game before you commit them.

It exists because the most expensive delays in software are not caused by slow
coding. They are caused by waiting: a handoff across a time-zone seam, a pod at
ρ 1.1, a dependency nobody priced, WIP spread across five things at once. Those
costs are invisible in every planning spreadsheet. Conway makes them the first
thing you see.

## Documentation

Read the **[Planning and execution guide](app/docs.html)** through **Help** in
the app, or open the HTML file in a browser. It introduces concepts, provides a
first-plan tutorial and weekly review workflow, and explains setting choices,
calculations, worked examples and current limitations. The
[documentation index](docs/README.md) links to each topic and administrator guides.

New here? Jump to the [Quick start](#quick-start-build-your-first-plan).

Conway draws inspiration from *The Goal*, *Critical Chain*, *Goldratt's Rules of
Flow*, *The Phoenix Project* and *The Unicorn Project*. The guide credits their
authors and connects the ideas to decisions in Conway, while distinguishing
those principles from the tool's own formulas and assumptions.

## Three lenses — Measure · Plan · Learn

Related views with distinct models: snapshot analytics, a scheduler driven by entered planning inputs, and a learning simulation. Forecasts depend on their source data and assumptions.

### Measure — what is actually happening

Mined from Jira (OAuth or API token): the cross-pod dependency network, WIP and
queue time per pod, data-hygiene gaps that starve the model, Monte-Carlo
feature forecasts (P50/P85), and a modeled buffer fever chart. Dated **snapshots**
can be captured, **compared** over time, and **published** so facilitators can
build games from them. **Capture sources** schedule recurring private snapshots,
retain failed-attempt history, and expose freshness and stable source identities.
Successful captures remain available for explicit selection; they never switch
an open plan's evidence. See [scheduled evidence](app/docs.html#evidence-sources) and
[docs/snapshots-and-scenarios.md](docs/snapshots-and-scenarios.md).

### Plan — what should happen next

Upload a period's plan — a teams roster and an initiatives matrix — and the
execution-order scheduler answers the question every plan dodges: *what fits,
what slips, and what is the binding constraint?*

- **An execution order with reasons, not just dates.** Six dispatch rules
  compete on a portfolio objective; every start week carries its binding
  constraint (pod capacity, a dependency, a WIP limit, a date lock, a freeze
  window), and a fit line states plainly how much of the plan the period can
  absorb.
- **Working-plan edits.** Click a bar on the timeline and its edges show
  handles: drag the middle to move the work, an edge to change its estimate.
  Work you place by hand keeps its week and other work flows around it. Hold a
  drag to read what releasing would move and which commit dates change before
  anything is saved. Split and in-flight bars have different editing limits;
  use the inspector for precise changes. Applied edits autosave and recompute
  the schedule, with save/error feedback and session undo history.
- **Baselines.** Freeze the agreed order — schedule, roster, parameters — into
  a named, immutable baseline. Compare any two later; the chip tells you when
  the plan's inputs have drifted from the agreement.
  [Editing safely](app/docs.html#timeline) covers the limits.
- **Plan history.** Conway keeps a plan's earlier states automatically as its
  inputs change. Compare any two points to see added and removed initiatives,
  priority, scope and target changes, and, where comparable, how each commitment moved.
  [The history guide](app/docs.html#plan-history) explains checkpoints and limits.
- **Access tokens for programs.** Create a named, expiring, read-only token
  under API tokens and a script or an AI assistant's tool server can read your
  plans and run schedules as you. Tokens are shown once, stored only as a
  hash, and revoked from the same panel.
  [The tokens guide](app/docs.html#api-tokens) lists what a token can and cannot do.
- **Ask your own assistant.** `conway-mcp` is a small tool server that lets an
  AI assistant read your plans, schedules, what-ifs and comparisons with a
  read-only token. It cannot change a plan, and the Conway server needs no
  model configured. [Setup and limits](docs/ASSISTANT-TOOLS.md).
- **Named scenarios and remedy previews.** Copy working inputs into an independent named plan without an inherited agreement, or review a proposed remedy and affected commitments before applying it.
- **Execution review and follow-up.** Prepare a weekly agenda that separates delivery exceptions from data gaps, using a selected snapshot and agreed baseline or a manual review. Record accountable actions, resolve them with evidence, and preserve an immutable review conclusion. [The review guide](app/docs.html#weekly-review) explains comparison limits and the action lifecycle.
- **Per-pod capacity loss.** An ops-heavy pod and a greenfield pod do not lose
  the same fraction of their tracks; each pod can override the plan's global
  figure.
- **Site timezone information.** Record IANA timezones and working hours for
  site analysis. The finite scheduler currently adds no timezone handoff delay;
  represent material coordination work explicitly when planning commitments.
- **A health report.** One printable card: how many initiatives will not
  finish inside the period, which pods are the constraint, which date-locked
  initiatives contend, and the remedies the engine priced — each with its cost
  in moved initiatives.
- **What-if levers** priced before/after: add capacity, descope, defer, reduce
  WIP, un-pair — with the victims named.

### Learn — rehearse it

A multi-team learning game teaching the same levers. Seed a game from a
difficulty preset, a published org snapshot, or an editable **scenario
template** (download a network as JSON, edit it, re-upload, share it), and play
the round: the levers you learned in Plan, under time pressure, with
consequences.

## Quick start: build your first plan

New to Conway? These steps take you from a planning spreadsheet to a scored plan.
You need the address of your team's Conway instance and a login (ask your admin).
The [Planning and execution guide](app/docs.html) has a longer tutorial that also
covers agreements and weekly review.

1. **Get your initiatives sheet.** Download the initiatives planning sheet as an
   `.xlsx` or `.csv` file. See *Upload formats* under [How to read the Plan](#how-to-read-the-plan)
   for the expected columns.

2. **Sign in and close the What's new modal.** After reviewing the updates, click
   **Back to work**.

   ![What's new modal with the Back to work button](docs/images/getting-started/01-whats-new.png)

3. **Open My plans.** In the top navigation, click **Plan** > **My plans**.

   ![Plan menu with My plans, Levers and Org what-if](docs/images/getting-started/02-plan-menu.png)

4. **Create a plan.** Click **+ New plan**, then enter a plan name and click **OK**.

   ![The New plan button](docs/images/getting-started/03-new-plan-button.png)

   ![The plan name dialog](docs/images/getting-started/04-plan-name.png)

5. **Set the capacity loss.** The default is 10%. Raise it to reflect time your pods
   lose to tech debt, security remediation, performance work and similar. Click
   **Save settings**.

   ![Plan setup with period length and capacity loss](docs/images/getting-started/05-capacity-loss.png)

6. **Select the roster.** Choose **CDP Roster** from the roster list.

   ![Roster drop-down](docs/images/getting-started/06-roster.png)

7. **Upload the initiatives file.** Under **Initiatives**, click **Choose File** and
   select the sheet from step 1.

   ![Initiatives upload with Choose File and the Preview button](docs/images/getting-started/07-upload-and-preview.png)

8. **Optional: use strict matching.** Select **strict: match dependencies to roster**
   to drop dependency entries whose pod names don't match a roster pod. Case and
   whitespace are ignored.

   ![The strict match checkbox](docs/images/getting-started/08-strict-checkbox.png)

9. **Preview.** Click **Preview** (shown above) to render the network and order from
   your sheet without saving anything.

10. **Choose assumptions.** In the modal, enter the **period starts** date, since without
    it target dates can't be turned into weeks and every initiative reads "no date".
    Then pick your settings and click **Save assumptions**. If you don't choose a WIP
    model, the order is computed as strict. The other settings have defaults you can
    leave until you need them. The two choices that matter most:

    - **Work-in-progress (WIP) model**
      - **Strict:** every initiative counts toward the org-wide WIP cap, whichever
        teams it touches. Use it when you have a single portfolio-wide release policy,
        such as "no more than N things in flight". This can intentionally leave
        unrelated teams idle.
      - **Drum-gated:** only initiatives that touch a selected drum (bottleneck) team
        count against the cap. Work that doesn't touch the drum can start freely. Use
        it when one shared bottleneck should control releases but independent work
        should keep going.
      - **Off:** no org-wide cap. Use it for a capacity-only comparison, or when teams
        manage their own releases.
    - **Estimate model**
      - **Effort:** total work, divided across lanes.
      - **Wall-clock:** the elapsed duration of one work-stream.

    ![The assumptions modal](docs/images/getting-started/09-assumptions.png)

11. **Save the initiatives.** The preview is not saved until you click
    **Save initiatives**. Click **Discard** to throw it away.

12. **Read the reports.** The **plan score** (0 to 100) combines delivery on time,
    team capacity, dependency problems and how completely the plan is specified.
    Use the tabs under it to explore: **Plan commitments**, **Dependencies**,
    **Timeline**, **Next work**, **Review execution** and more.

    ![Plan score and report tabs, with the Save initiatives banner](docs/images/getting-started/10-plan-score-and-reports.png)

## How to read the Plan

- **Capacity = parallel work-tracks**, not headcount: a pairing pod runs
  ~ceil(devs/2) tracks. Effective capacity = `tracks × horizon × (1 − loss)`
  (defaults: 26-week half-year, 10% loss for PTO/attrition/ramp, overridable
  per pod).
- **Utilization ρ = demand ÷ capacity** is the primary, defensible signal —
  which pods will choke (red ≥ 1, amber ≥ .85).
- **Lead time is directional, not a forecast.** A busy pod makes work wait —
  it says *much-worse vs much-better*, not a date. Real software delay is
  dominated by waiting and variability, which this captures only directionally.
- **Every edit goes through the engine.** There is no client-side geometry: a
  drag persists a pin or an estimate change and the server recomputes, so the
  chart can never show a schedule the constraints refuse.

Upload formats — teams: a pod-directory CSV/XLSX (pod name, Developers,
location, optional `pairs`/`tracks`/`Capacity Loss %`); initiatives: the
FullKit matrix (paired `<Team> Sequence` dependency + `<Team>` weeks columns).
A demo plan seeds one on first boot.

## Run

Prebuilt images are published to `ghcr.io/guidewire-oss/conway`. A merge to
`main` publishes `edge` and `sha-<commit>`; a `v*` tag publishes the semver
tags and `latest`. `edge` is the tip of development and `latest` is the newest
release — pick accordingly. `docker compose` builds from source rather than
pulling, so local development needs no registry access.

Postgres is required — Conway has no local-file fallback. Fastest way to try
it:

```
docker compose up --build
# open http://localhost:8741 — the admin password is printed to
# `docker compose logs conway` unless you set CONWAY_ADMIN_PASSWORD.
# Seeds a small synthetic demo org on first boot (CONWAY_SEED_BASELINE=true).
```

**Local Go development** (against a Postgres you already have running, e.g.
`docker compose up -d postgres` — the compose Postgres publishes 5432 on
loopback for exactly this. If that port is taken, `CONWAY_PG_PORT=5433` moves
both the published port and the `DATABASE_URL` that `make server` uses):

```
CONWAY_ADMIN_PASSWORD=letmein make server   # DATABASE_URL defaults to the compose Postgres
# sign in as admin -> ⚙ Admin -> mint one account per team (auto-expiring, default 48h)
```

`CONWAY_ADMIN_PASSWORD` sets the admin password on **every** boot, so it
doubles as the reset: set it and restart. Leave it unset and the existing
password is kept; on a first boot with nothing set, one is generated and
printed to the log once.

`make server` is a **restart**: it stops whatever is running (including
anything else holding the port), rebuilds, and then waits for the server to
actually answer before reporting success. `app/` is served from disk, so a
checkout updates the page immediately, while routes are compiled into the
binary — a dev loop that says "started" when the old binary is still bound
would give you a page calling endpoints the server does not have.

For your own org's data, use **Import from Jira** in the app. Sign-in gates
everything: the admin panel creates/extends/revokes expiring team accounts and
shows a live board.

To maintain plan rosters and initiatives in a shared spreadsheet, configure
[linked Google Sheets](docs/linked-google-sheets.md), then link the source
inside a saved plan. This requires a server restart after configuration.

## Authentication

By default an **admin** manages accounts and shares credentials manually
(passwords are PBKDF2-hashed; sessions are short-lived HMAC-signed tokens).

For org sign-in, Conway supports **SSO via OpenID Connect** (Okta, Google,
Entra ID, Auth0). Staff roles (admin / facilitator / manager) are derived from
a group claim, and accounts are provisioned just-in-time on first login. The
built-in admin password stays as a break-glass fallback; teams still join games
by code. See [docs/sso-oidc.md](docs/sso-oidc.md) for setup and configuration.

## Project layout

```
app/            the frontend — vanilla JS + d3 (vendored), no build step
server/         the Go server: the planning engine, Jira mining, auth, the game
  planning/     the execution-order scheduler, capacity model, site overlap —
                pure computation, no I/O, table-driven tests
  db/           Postgres access + embedded goose migrations (self-migrating)
specs/          the decision records: every feature's WHAT and WHY, numbered
docs/           guides: snapshots & scenarios, SSO, the factory rulebook
tests/          engine and view specs (node --test)
scripts/        the software factory's gates (see Contributing)
```

The `specs/` directory is the project's memory: each feature's spec records the
problem, the decisions taken and the alternatives rejected, and stays alive as
the code evolves. Start with
[specs/001-plan-execution-order.md](specs/001-plan-execution-order.md).

## Status — v0.4.0

The fifth public release. Since v0.3.3 a plan can be shared. Its owner or an
administrator adds named people as view, comment or edit, and can open it to
everyone who can sign in, with the link, as view or comment. People with the
comment role or above can comment on the plan and on its initiatives, and every
role reads its weekly review, ready queue, forecasts, planning assistant and
linked sheets. The assistant answers a reader's guided questions within Conway;
a question in your own words goes to an outside provider and stays with the
owner and administrators. In Conway's own pages, a save made over someone
else's newer change to the plan's inputs is refused with who changed it and
when; a program that saves without naming the state it read is not protected. A
plan's state can be saved as a named version and compared with any other point
in its history. For an initiative marked in flight, load and the plan score now
count only the work that is left, so the score of such a plan is not comparable
with one from before this release. A plan with no work in flight computes as
before. The build moves to Go 1.27.5 with current `golang.org/x/net` and
`go-jose`.
Expect: the planning engine and its views to work end to end on imported orgs;
the Jira mining to want a well-kept board (it degrades honestly and tells you
what it could not use); and the game to be played with a facilitator. See the
[releases](https://github.com/guidewire-oss/conway/releases) for what changed
and the [issue tracker](https://github.com/guidewire-oss/conway/issues) for
what is next.

## Contributing — the gates

This repo is governed by the
[software factory](https://github.com/anoop2811/software-factory-template):
the rules below are shell hooks and CI checks that reject a bad commit or push,
not conventions to remember. `docs/FACTORY_RULES.md` is the full rulebook and
`AGENTS.md` is the contract every coding agent reads; project-specific values
(test patterns, docs root, the check command) live in `factory.yaml`.

```
./factory doctor    # which gates are armed vs inert, then prove each one fires
make check          # the checks CI runs
./factory report    # what the gates have blocked
```

Arm the local push gate once per clone — it is not on by default:

```
git config core.hooksPath .githooks
```

`make preflight` runs the strict internal-paths guard plus the factory gate
suite, locally, before you push. It is not identical to CI: the internal-paths
guard is local-only by design (its pattern list lives in `.git/info/exclude`,
which is never pushed), and CI additionally runs lint, security scanners and
the image build. `make test` runs the guard in its lenient mode, so an ignore
file being replaced is caught on the next test run.

What will block you:

- **Commit messages** are conventional (`feat|fix|chore|docs|refactor|test|ci|build|perf: subject`, no trailing period), with a body of at most 6 bullets
  of 25 words or fewer. Any claim of "verified" or "fixed" must cite the
  command run and its output; if you did not run it, write "written but NOT
  verified".
- **Direct pushes to `main`** are rejected. Push a branch and open a PR.
- **Specs** live in `specs/`, named `NNN-name.md`, following
  [specs/SPEC_TEMPLATE.md](specs/SPEC_TEMPLATE.md). A feature's spec lands
  before or with the feature.
- **Internal data stays out.** `scripts/hooks/internal-paths-ignored.sh` fails
  if any local-only internal path stops being git-ignored; `--strict` also
  requires a clean tree. Its patterns live in `.git/info/exclude` — per-clone
  and never pushed, so re-create that block after a fresh clone before copying
  working files in. It runs locally only, for that reason: a CI checkout has no
  list and no internal files.

The Go pack's Ginkgo dialect check is armed; behavioral Go tests use
Ginkgo/Gomega. Citation lint remains disabled through the empty citation prefix
in [factory.yaml](factory.yaml); source citations still require manual checking.
See [specs/002-factory-adoption.md](specs/002-factory-adoption.md) for adoption decisions.

## Views

- **Next work**, inside a saved plan — team readiness, accountable full-kit confirmations and release/defer/reconsider history; see the [workflow and calculations](app/docs.html#next-work).

- **Flow Actions** — the constraint (five focusing steps), WIP freeze
  candidates with per-issue drill-down, CCPM buffer fever chart
- **Network** — layered DAG of mined blocking edges + org-merge simulation
  (headcount transfer lever, Org Flow Index)
- **Feature Simulator** — epic import, full-kit check, P50/P85 forecasts,
  history-based dependency suggestions
- **Flow Scoreboard** / **Data Hygiene** — per-pod flow stats and the data
  gaps starving the model, drillable to individual Jiras
- **Help** — contextual manual, search, first-plan walkthrough, task recipes and remembered role guidance

See `SPEC.md` for the model and the path to a shareable v2.

## License

[MIT](LICENSE) — Copyright © 2026 Guidewire Software, Inc.
