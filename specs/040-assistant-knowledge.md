# Assistant Knowledge of Conway

**Status:** Draft
**Author(s):** Anoop Gopalakrishnan
**Date:** 2026-12-09
**Story/Ticket:** user-directed
**Sprint/Cycle:** n/a

---

## 1. Overview

The tool server gives an assistant a plan's numbers. This feature gives it
what the numbers mean: what Conway is for, how its planning model works, the
definition of every term its answers use, the user guide, and the reason
behind each computed result. An assistant can then explain why something is
the way it is in Conway's own terms, instead of guessing from field names.

---

## 2. Problem

The tool server (spec 038) returns Conway's computed answers as data. The
data uses Conway's vocabulary (commit week, buffer, constraining team,
provisional, load, work-in-progress limit, verdicts) and the tool server
defines none of it. An assistant asked "why is this initiative late?" or
"what does provisional mean here?" has to infer the answer from field names
and general knowledge. Inference is sometimes wrong, and the person cannot
tell when.

Concrete example: an assistant reading a 29-initiative reference plan
reported "load" as demand divided by capacity and "provisional" as "dates
could move". Both were guesses that happened to be close. It could not say
how capacity is derived from a team's size, why a buffer was added to a
finish date, or what Conway recommends doing about an overloaded team, all of
which the user guide explains.

---

## 3. User Stories

### Story 1: Ask what Conway is and what a term means

**As a** person using an assistant with the tool server
**I want** the assistant to know Conway's purpose, model and vocabulary
**So that** its explanations are Conway's, not guesses

### Story 2: Ask why a result is what it is

**As a** person asking about a plan
**I want** every computed answer to carry its reasons
**So that** the assistant can say why, and I can check it against the page

### Story 3: Read the guide through the assistant

**As a** person learning Conway
**I want** the assistant to find and quote the relevant part of the user guide
**So that** I get the documented answer and where it comes from

### Story 4: Knowledge that matches my Conway

**As a** person on a particular Conway deployment
**I want** the assistant's knowledge to match that deployment's version
**So that** it does not describe features I do not have, or miss ones I do

---

## 4. Acceptance Criteria

### Story 1: Ask what Conway is and what a term means

**AC 1.1: The assistant can read what Conway is for**

> Given a configured tool server
> When the assistant asks about Conway
> Then it receives Conway's purpose, a short account of the planning model, and the list of guide sections it can read

**AC 1.2: Every term in a tool answer has a definition**

> Given any term or field that a tool answer uses
> When the assistant looks it up
> Then it receives the definition, how the value is derived, and the guide section that explains it

**AC 1.3: An unknown term says so**

> Given a term Conway does not define
> When the assistant looks it up
> Then it is told the term is not Conway's, with the closest terms that are

**AC 1.4: The assistant is told to look before explaining**

> Given an assistant connected to the tool server
> When it reads the server's instructions
> Then they tell it to use the definitions and the guide before explaining a term or a result

### Story 2: Ask why a result is what it is

**AC 2.1: Computed answers carry reasons**

> Given a schedule, a score, a comparison or a what-if returned by a tool
> When the answer states a verdict, a date, a hold or a count
> Then it carries the reason in words and the inputs the reason rests on

**AC 2.2: The reason is the page's reason**

> Given a result the page explains in a tooltip or a detail panel
> When the assistant reads the same result through a tool
> Then the reason text is the same

**AC 2.3: A missing reason is stated**

> Given a result Conway cannot explain
> When the assistant asks why
> Then the answer says no reason is recorded, instead of leaving the field out

### Story 3: Read the guide through the assistant

**AC 3.1: The assistant can find a guide section**

> Given a question in plain words
> When the assistant searches the guide
> Then it receives the matching sections, each with its title and a short extract

**AC 3.2: The assistant can read a section**

> Given a guide section
> When the assistant reads it
> Then it receives the section's text and the address of that section in the app

**AC 3.3: Nothing found says so**

> Given a search that matches nothing
> When the assistant searches
> Then it is told nothing matched, with the list of sections

### Story 4: Knowledge that matches my Conway

**AC 4.1: Knowledge comes from the connected Conway**

> Given a tool server connected to a Conway deployment
> When the assistant reads a definition or a guide section
> Then the text is the one that deployment serves, and the answer states Conway's version

**AC 4.2: An older Conway says what is missing**

> Given a Conway deployment from before this feature
> When the assistant asks for a definition or a guide section
> Then the tool says that this Conway does not offer it and names the first Conway release that does

**AC 4.3: A token can read knowledge and nothing more**

> Given a read-only access token
> When it reads definitions and the guide
> Then it succeeds, and its other limits (spec 037) are unchanged

---

## 5. Functional Requirements

| ID | Requirement | Priority |
|----|------------|----------|
| FR-001 | Conway MUST keep one glossary of its terms: each with a name, a definition, how the value is derived and the guide section that explains it | MUST |
| FR-002 | Every term and field that a tool answer uses MUST have a glossary entry | MUST |
| FR-003 | The page's tooltips and contextual help for those terms MUST take their text from the same glossary | MUST |
| FR-004 | Conway MUST serve its purpose statement, its glossary and the text of its user guide to a signed-in person and to an access token. The knowledge routes (`GET /api/knowledge` and below) MUST be added to the access-token read allow-list of spec 037 as an explicit exception to its plan-routes-only rule, with that allow-list's tests updated; a token still reaches nothing else new | MUST |
| FR-005 | The tool server MUST offer tools to read what Conway is for, to look up a term, to search the guide and to read a guide section | MUST |
| FR-006 | A lookup of an unknown term MUST say so and offer the closest known terms | MUST |
| FR-007 | A guide search with no match MUST say so and list the sections | MUST |
| FR-008 | Every answer from the knowledge tools MUST state the connected Conway's version. The one exception is the older-deployment answer below: that Conway has no version to report, so the answer names the first release that offers knowledge instead | MUST |
| FR-009 | The tool server's instructions MUST tell the assistant to consult definitions and the guide before explaining a term or a result | MUST |
| FR-010 | Every computed result returned by a tool that states a verdict, a date, a hold or a count MUST carry its reason in words and the inputs it rests on | MUST |
| FR-011 | A reason shown on the page and the same reason returned by a tool MUST be the same text | MUST |
| FR-012 | When Conway has no reason for a result, the answer MUST say that no reason is recorded | MUST |
| FR-013 | Against a Conway that does not offer the knowledge, each knowledge tool MUST say so and name the version that does | MUST |
| FR-014 | The knowledge tools MUST be read-only, and an access token's other limits MUST be unchanged | MUST |
| FR-015 | The user guide MUST describe what the assistant can explain and where its knowledge comes from, and the launch MUST be announced in the app | MUST |

---

## 6. Non-Functional Requirements

| ID | Requirement | Threshold | How to Verify |
|----|------------|-----------|---------------|
| NFR-001 | One source | No definition or reason exists in two places with different text | Spec comparing page text, served glossary and tool output |
| NFR-002 | Complete glossary | Every field name in every tool answer resolves to an entry | Spec walking each tool's answer for the demo plan |
| NFR-003 | Bounded answers | A guide section or search result fits within the tool server's answer limit, or is split with a stated continuation | Spec against the longest section |
| NFR-004 | No private content | The knowledge served contains product documentation only: no plan data, no account data | Review of what the endpoints return when called with a token that owns no plans |

---

## 7. Data Model

### Entities

**GlossaryEntry**
- term, other names, definition, how it is derived, guide section, the fields it describes

**GuideSection**
- id, title, text, address in the app

**Reason** (part of each computed result)
- text, inputs (the values and dates the reason rests on)

### Relationships

- A GlossaryEntry points to at most one GuideSection, the one that explains it
- A GuideSection may be pointed to by many GlossaryEntries
- A Reason belongs to exactly one computed result and may name GlossaryEntries by term

Nothing here is stored per plan or per person.

---

## 8. API Contract

Conway, readable by a session or an access token:

| Request | Returns |
|---------|---------|
| `GET /api/knowledge` | purpose, model summary, Conway version, guide section list |
| `GET /api/knowledge/glossary` | all entries; `?term=` returns one, or the closest when unknown |
| `GET /api/knowledge/guide` | section list; `?q=` returns matching sections with extracts |
| `GET /api/knowledge/guide/{section}` | one section's text |

**Refusals.** Like the rest of Conway's API, these routes refuse in plain text: an unknown term or section is a 404 whose text names what was asked for and the closest things that exist; guide files that cannot be read are a 503 that says so and what to check. A refusal stays under 500 characters, the most the tool server repeats.

**Older deployments.** A Conway from before this feature answers `GET /api/knowledge` with 404. The tool server treats that 404 as "this Conway does not offer knowledge" and names the first release that does, a constant compiled into the tool server alongside the tools themselves. No probe of the older server is needed: the tool server never has to learn that server's version, only that the route is absent.

Tool server:

| Tool | Arguments | Conway request |
|------|-----------|----------------|
| `about_conway` | none | `GET /api/knowledge` |
| `define_term` | `term` (optional; without it every term is listed) | `GET /api/knowledge/glossary?term=` |
| `search_guide` | `query` | `GET /api/knowledge/guide?q=` |
| `read_guide` | `section` | `GET /api/knowledge/guide/{section}` |

---

## 9. Out of Scope

- Answering questions with a language model inside Conway or the tool server. The assistant does the reasoning; Conway supplies facts and reasons.
- Serving design specifications, decision records or contributor documentation.
- Free-text search over plan content.
- Translating the guide.
- Changing what the planning assistant inside the app (spec 027) does.

---

## 10. Open Questions

| # | Question | Owner | Target Date | Resolution |
|---|----------|-------|-------------|------------|
| Q1 | Should the assistant also be able to read why Conway is designed as it is (the decision records in `specs/`), beyond the user guide? | maintainer | before implementation | resolved 2026-12-09: no, the guide and the glossary are enough for the tools |
| Q2 | Which existing results lack a reason today and need one added, beyond the plan score (spec 039)? | implementer | at design | [NEEDS CLARIFICATION] |

---

## 11. Decision Record

### Decision 1: Conway serves its knowledge; the tool server does not carry a copy

**Context:** The glossary and guide could be built into the `conway-mcp`
program, or served by the Conway it connects to.

**Decision:** We will have Conway serve them through its API, and have the
tool server fetch them.

**Alternatives considered:**
- Build them into the tool server: rejected, a person's installed program
  and their deployment are often different versions, so the assistant would
  describe the wrong Conway.
- Point the assistant at the public repository: rejected, it describes the
  tip of development and needs network access a deployment may not allow.

**Consequences:** Access tokens gain a small set of readable routes. An older
Conway cannot serve knowledge, so the tools must say that clearly.

### Decision 2: One glossary feeds the page and the assistant

**Context:** The page explains terms in tooltips and help text; the assistant
needs the same explanations.

**Decision:** We will keep one glossary and take both the page's term
explanations and the tool server's definitions from it.

**Alternatives considered:**
- Write definitions into the tool descriptions: rejected, they would drift
  from the page and bloat every assistant session.
- Let the assistant read the guide only: rejected, the guide is prose and
  does not map field names to meanings.

**Consequences:** Adding a field to a tool answer requires a glossary entry.
A check enforces that.

### Decision 3: Reasons travel with results

**Context:** The assistant could be given the rules and asked to work out why
a result came out as it did, or be given the reason.

**Decision:** We will have Conway attach the reason to each computed result
and return it unchanged.

**Alternatives considered:**
- Have the assistant derive reasons from the rules: rejected, it can derive
  a plausible reason that is not the one the engine applied.

**Consequences:** Results that have no recorded reason today need one. This
follows the same rule as the plan score (spec 039, Decision 6).

### Decision 4: Tools, not protocol resources

**Context:** The protocol offers resources for documents as well as tools.

**Decision:** We will offer the knowledge as tools.

**Alternatives considered:**
- Resources: rejected for now, assistants differ in whether and how they read
  resources unprompted, while every one of them can call a tool.

**Consequences:** The tool list grows by four. Resources can be added later
over the same Conway requests.

### Decision 5: Deliver the knowledge first, the reasons on every result second

**Context:** The spec asks for two things of different size: an assistant
that can read what Conway is and what its terms mean, and a reason in words
on every computed result. The second touches every result the engine returns.

**Decision:** We will deliver in two increments. The first serves the
purpose, glossary and guide, adds the four tools, explains the Dependencies
diagram from the glossary, and covers FR-003 to FR-009 and FR-013 to FR-015.
It meets FR-001 in full only for the Dependencies diagram and plan score
terms: the other entries have a name and a definition, and gain how they are
derived and their guide section in the second increment. The second also
completes FR-002 (an entry for every field a tool answer uses) and delivers
FR-010 to FR-012 (a reason on every result).

**Alternatives considered:**
- One increment: rejected, a manager asking what a mark on the diagram means
  would wait on a change to every engine result.

**Consequences:** After the first increment the assistant can define a term,
and explain how a value is derived for the Dependencies diagram and plan
score terms, but a schedule result that has no reason
today (open question Q2) still has none. Fields without an entry are answered
with the closest known terms, and a term such as the buffered finish is
defined without its derivation until then.

---

## 12. Success Metrics

| Metric | Current | Target | How to Measure |
|--------|---------|--------|----------------|
| Terms in tool answers that have a served definition | none | all | Spec walking each tool's answer |
| Results stating a verdict, date, hold or count that carry a reason | some | all | Spec over each tool's answer for the demo plan |
| Explanations that differ between the page and the tool server | unknown | zero | Spec comparing the two |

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
- [x] No implementation details in the requirements (WHAT/WHY, not HOW)
- [x] AI can read this spec (markdown, in the repo)
