# Assistant Tool Server

**Status:** In Progress
**Author(s):** Anoop Gopalakrishnan
**Date:** 2026-12-09
**Story/Ticket:** user-directed
**Sprint/Cycle:** n/a

---

## 1. Overview

A small program, `conway-mcp`, that a person runs next to their AI assistant.
It speaks the Model Context Protocol over standard input and output and gives
the assistant a fixed set of read-only tools that answer from the person's own
Conway plans, using an access token (spec 037).

---

## 2. Problem

A manager who wants to ask free-form questions about a plan ("which
initiatives miss their date and why", "what happens if Atlas gets one more
track") has two choices today. The in-app planning assistant answers three
guided questions without a model; anything else needs an external model
configured on the server, which sends the question to a provider the
deployment's operator had to choose and pay for. Many people already have an
assistant that can call tools. It cannot reach Conway, so they paste
screenshots and exports into it, and the answers are only as fresh as the last
paste.

---

## 3. User Stories

### Story 1: Ask my assistant about my plan

**As a** manager
**I want** my assistant to read my plans, schedules and comparisons from Conway
**So that** its answers come from the current plan and not from something I pasted

### Story 2: Nothing the assistant does can change a plan

**As a** manager
**I want** the tool server to offer only reading and computing tools
**So that** a mistaken or manipulated assistant cannot alter saved data

### Story 3: Know why a tool did not answer

**As a** manager
**I want** every failure to say what went wrong and what to do
**So that** I can fix a missing or expired token without reading a log

---

## 4. Acceptance Criteria

### Story 1: Ask my assistant about my plan

**AC 1.1: The assistant can find a plan**

> Given a tool server configured with a Conway address and a valid token
> When the assistant lists plans
> Then it receives the plans the token's owner can open, each with its id and name

**AC 1.2: The assistant can read the computed schedule**

> Given a plan id
> When the assistant asks for the schedule
> Then it receives each initiative's start, finish and commit date, whether it fits, and the plan's warnings and conflicts, computed from the saved plan

**AC 1.3: The assistant can ask what changed and what if**

> Given a plan id
> When the assistant asks a guided question, compares two history points, compares against a saved agreement, or runs a what-if with levers
> Then it receives the same answer the page would show for that request

### Story 2: Nothing the assistant does can change a plan

**AC 2.1: No tool saves**

> Given the full list of tools
> When each is called with any arguments
> Then no request it sends creates, changes or deletes a plan or anything else a person saved, and each tool is advertised as read-only. Conway recording that the token was used is not such a change

**AC 2.2: A what-if is never stored**

> Given a what-if with levers
> When it returns
> Then the saved plan is unchanged

### Story 3: Know why a tool did not answer

**AC 3.1: Missing configuration is explained in the answer**

> Given a tool server started without an address or without a token
> When any tool is called
> Then the result is an error that names the missing setting and says where a token is created

**AC 3.2: Conway's refusal is passed on**

> Given a token that is expired, revoked or not recognised, or a plan the owner cannot open
> When a tool is called
> Then the result is an error carrying Conway's own reason and the HTTP status

**AC 3.3: The token is not sent in the clear**

> Given an address that is plain http and not this machine
> When any tool is called
> Then the result is an error saying the address must be https, and no request is sent

---

## 5. Functional Requirements

| ID | Requirement | Priority |
|----|------------|----------|
| FR-001 | The tool server MUST speak the Model Context Protocol over standard input and output and offer tools only | MUST |
| FR-002 | It MUST read the Conway address and the access token from its environment, and MUST NOT accept the token as a tool argument | MUST |
| FR-003 | It MUST offer tools to: identify the token's owner, list plans, read a plan, compute the schedule, ask a guided question, run a what-if, list history points, compare two history points, list saved agreements, compare the current plan to an agreement, and read the plan score (spec 039) | MUST |
| FR-004 | Every tool MUST be read-only and MUST be advertised as such | MUST |
| FR-005 | A tool that fails MUST return an error result that states the reason in plain words; a refusal from Conway MUST carry Conway's message | MUST |
| FR-006 | The token MUST NOT appear in any tool result, error or log line | MUST |
| FR-007 | The tool server MUST refuse to send the token over plain http unless the address is this machine | MUST |
| FR-008 | The schedule tool MUST leave out the week-by-week capacity grid unless asked for it, so an ordinary answer stays small | MUST |
| FR-009 | A response larger than the size limit MUST be refused with a message that names the limit, not truncated | MUST |
| FR-010 | The guided-question tool MUST NOT ask Conway to use an external model | MUST |
| FR-011 | User documentation MUST explain what the tool server is, when to choose it over the in-app assistant, how to build and configure it, and its limits | MUST |
| FR-012 | A person MUST be able to test the settings and the connection from the command line without an assistant, and get the reason for a failure | MUST |
| FR-013 | Each published release MUST carry the tool server for Linux and macOS on amd64 and arm64, with checksums | MUST |
| FR-014 | An install script MUST choose the build for the machine's operating system and processor, verify it against the release's checksums before installing, and register it with Claude Code after testing the address and token; when it stops it MUST say why and whether anything was installed | MUST |

---

## 6. Non-Functional Requirements

| ID | Requirement | Threshold | How to Verify |
|----|------------|-----------|---------------|
| NFR-001 | Standard output carries protocol messages only | No other byte written to standard output | Spec drives the server over an in-memory transport; logs go to standard error |
| NFR-002 | Request timeout to Conway | 30 seconds, then an error result | Spec with a slow test server |
| NFR-003 | Response size limit | 1 MiB per tool call | Spec with an oversized response |
| NFR-004 | No stored state | The program writes no file | Code review |

---

## 7. Data Model

None. The tool server keeps nothing between calls.

---

## 8. API Contract

Configuration, from the environment:

| Variable | Meaning |
|----------|---------|
| `CONWAY_URL` | The Conway address, for example `https://conway.example.com` |
| `CONWAY_TOKEN` | An access token created from the account menu (spec 037) |

Tools. `plan` is always a plan id from `list_plans`.

| Tool | Arguments | Conway request |
|------|-----------|----------------|
| `whoami` | none | `GET /api/me` |
| `list_plans` | none | `GET /api/plan` |
| `get_plan` | `plan` | `GET /api/plan/{plan}` |
| `get_schedule` | `plan`, `detail` (optional) | `POST /api/plan/{plan}/schedule` with an empty body, or `{"wipModels":true}` when `detail` is set |
| `ask_plan` | `plan`, `task` (`schedule`, `changes` or `review`), `initiative`, `team`, `reviewDate`, `timezone` (optional; a review defaults to today in UTC) | `POST /api/plan/{plan}/assistant` |
| `what_if` | `plan`, `levers` | `POST /api/plan/{plan}/simulate` |
| `list_history` | `plan` | `GET /api/plan/{plan}/history` |
| `compare_history` | `plan`, `from`, `to` | `GET /api/plan/{plan}/history/compare` |
| `list_agreements` | `plan` | `GET /api/plan/{plan}/baseline` |
| `compare_to_agreement` | `plan`, `agreement` | `POST /api/plan/{plan}/baseline/{agreement}/compare` with an empty body |
| `get_plan_score` | `plan` | `POST /api/plan/{plan}/schedule?only=score` with an empty body; returns only its `score` (spec 039) |

Four further tools read Conway's own guide and glossary (`about_conway`, `define_term`, `search_guide`, `read_guide`); spec 040 specifies them.

Each tool returns Conway's JSON response as text, with one exception: `get_plan_score` returns the `score` member alone. When the response has no `score`, because the Conway it is connected to predates spec 039, the tool answers with an error result saying that this Conway does not compute a plan score yet and needs a newer version.

---

## 9. Out of Scope

- Tools that change a plan. Access tokens are read-only (spec 037 Decision 3).
- Free-text questions answered by Conway's own external model. The assistant
  calling the tools is the model.
- Reviews that use imported delivery progress. No tool lists progress
  snapshots yet, so the review question is asked as a manual review and its
  answer says measured progress is unknown.
- A network transport. The program is started by the assistant on the
  person's machine.
- Windows binaries, package-manager installs and signed binaries.
- Deployment-specific configuration (an organisation's address, install
  scripts). That belongs to whoever operates the deployment.

---

## 10. Open Questions

| # | Question | Owner | Target Date | Resolution |
|---|----------|-------|-------------|------------|
| Q1 | Should releases attach `conway-mcp` binaries so a person does not need Go and a checkout? | maintainer | 2026-12-09 | resolved: yes, archives for Linux and macOS on amd64 and arm64 with checksums are attached when a release is published |

---

## 11. Decision Record

### Decision 1: A separate program over the HTTP API, not code inside the server

**Context:** The tools could be served by Conway itself over a network
transport, or by a program on the person's machine that calls Conway's API.

**Decision:** We will build a separate stdio program that calls the HTTP API
with an access token.

**Alternatives considered:**
- A network endpoint inside the server: rejected for now, it needs the
  protocol's own authorisation flow in front of single sign-on, and every
  deployment would have to expose it.
- Reading the database directly: rejected, it bypasses the access rules the
  API enforces.

**Consequences:** The tool server can do exactly what the token can, and
Conway's refusals are the single source of access decisions. Each person runs
their own copy.

### Decision 2: Use the official Go SDK for the protocol

**Context:** The protocol's current revision (2026-07-28, read from
modelcontextprotocol.io on 2026-12-09) removed the initialize handshake that
the 2025-11-25 revision requires, and clients of both kinds are in use.

**Decision:** We will depend on `github.com/modelcontextprotocol/go-sdk`
v1.9.1 (latest release on 2026-12-09) and vendor it.

**Alternatives considered:**
- Hand-written JSON-RPC for the three methods a tools-only server needs:
  rejected, it would have to track two wire revisions and each future one.

**Consequences:** The vendored tree grows by the SDK and its dependencies.
Protocol upgrades are a dependency bump.

### Decision 3: Fixed tools, not a general request tool

**Context:** One tool taking any path would cover every present and future
read route.

**Decision:** We will offer a fixed list of named tools with typed arguments.

**Alternatives considered:**
- A single `request(method, path, body)` tool: rejected, the assistant would
  have to know Conway's routes, and the read-only promise would rest on the
  token alone instead of on both the token and the tool list.

**Consequences:** A new read route needs a new tool before an assistant can
use it.

### Decision 4: Configuration errors are tool results, not a failed start

**Context:** An assistant host shows a server that exits at start as
"failed", usually without its message.

**Decision:** We will start without an address or token and answer every
tool call with an error that names what is missing.

**Alternatives considered:**
- Exit with a message on standard error: rejected, the person asking the
  question rarely sees it.

**Consequences:** The reason reaches the conversation, where the person is.

---

## 12. Success Metrics

| Metric | Current | Target | How to Measure |
|--------|---------|--------|----------------|
| Free-form plan questions answerable without configuring a model on the server | none | any question the tools' data can answer | Manual check against the demo plan |
| Requests from the tool server that change saved data | n/a | zero | Spec over the tool list; token is read-only |

---

## Review Checklist

- [x] Problem is clearly stated and justified
- [x] User stories represent real user value
- [x] Acceptance criteria are in Given/When/Then format
- [x] Edge cases and error scenarios are covered
- [x] Requirements use MUST/SHOULD/MAY language
- [x] Non-functional requirements have measurable thresholds
- [x] Out of Scope is explicit
- [x] Open questions are marked, owned, and time-bound
- [ ] No implementation details in the requirements (WHAT/WHY, not HOW)
- [x] AI can read this spec (markdown, in the repo)
