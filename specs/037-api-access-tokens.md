# API Access Tokens

**Status:** Draft
**Author(s):** Anoop Gopalakrishnan
**Date:** 2026-12-09
**Story/Ticket:** user-directed
**Sprint/Cycle:** n/a

---

## 1. Overview

A signed-in person can create a named, expiring access token and use it to call
Conway's HTTP API from a program instead of a browser. The first consumer is a
tool server that lets an AI assistant read a plan on the person's behalf.

---

## 2. Problem

Every Conway API call needs a session token, and a session token can only be
obtained by signing in through the browser. With single sign-on there is no
password a script could present at all. A program that wants to read a
schedule, such as an assistant tool, a report job or a spreadsheet import, has
no supported way to authenticate. The workaround is copying the session token
out of the browser's storage: it expires within twelve hours, it carries the
person's full access including writes, and it cannot be revoked on its own.

---

## 3. User Stories

### Story 1: Create a token for a program

**As a** manager
**I want** to create an access token with a name and an expiry
**So that** a program I run can read my plans without my browser session

### Story 2: Limit what a token can do

**As a** manager
**I want** a token that can read and compute but never change saved data
**So that** handing it to an assistant cannot alter a plan

### Story 3: See and revoke tokens

**As a** manager
**I want** to see my tokens, when each was last used, and revoke one
**So that** a token I no longer trust stops working at once

### Story 4: Keep control as an administrator

**As an** administrator
**I want** tokens to stop working when their owner's account does, and to
revoke any token
**So that** removing a person removes their programs' access too

---

## 4. Acceptance Criteria

### Story 1: Create a token for a program

**AC 1.1: The token is shown once**

> Given a signed-in manager
> When they create a token with a name and an expiry
> Then the full token is shown in the response to that request and never again, and only a short prefix identifies it afterwards

**AC 1.2: The token authenticates as its owner**

> Given a token created by a manager
> When a request presents it as a bearer credential
> Then the request is authorised as that person with the roles their account holds at that moment

**AC 1.3: An expiry is required and bounded**

> Given a request to create a token
> When the expiry is missing, in the past, or more than 90 days away
> Then the request is refused with the reason and no token is created

### Story 2: Limit what a token can do

**AC 2.1: A read-only token cannot change saved data**

> Given a read-only token
> When it is used on a request that would create, change or delete saved data
> Then the request is refused with 403 and a message naming the token as read-only

**AC 2.2: A read-only token can ask for computed answers**

> Given a read-only token
> When it is used on a request that computes without saving (a schedule, a what-if, a comparison, an edit impact, a guided assistant question)
> Then the request is served

**AC 2.3: Read-only is the default**

> Given a request to create a token that does not say otherwise
> When the token is created
> Then it is read-only

### Story 3: See and revoke tokens

**AC 3.1: The list never contains a token**

> Given a person with tokens
> When they list them
> Then each entry shows name, prefix, access, created, expiry and last use, and no entry contains the token or its hash

**AC 3.2: Revocation is immediate**

> Given a token that works
> When its owner revokes it
> Then the next request that presents it is refused with 401

**AC 3.3: A token cannot manage tokens**

> Given any access token
> When it is used to create, list or revoke tokens
> Then the request is refused; only a browser session can manage tokens

### Story 4: Keep control as an administrator

**AC 4.1: A token dies with its account**

> Given a token whose owner's account has expired or been deleted
> When the token is presented
> Then the request is refused with 401

**AC 4.2: An administrator can revoke any token**

> Given an administrator
> When they revoke another person's token
> Then it stops working and the event records who revoked it

---

## 5. Functional Requirements

| ID | Requirement | Priority |
|----|------------|----------|
| FR-001 | A signed-in person with the manager role MUST be able to create an access token with a name and an expiry | MUST |
| FR-002 | The full token MUST be returned only in the response that creates it; Conway MUST store only a one-way hash and a display prefix | MUST |
| FR-003 | An expiry MUST be given and MUST be no more than 90 days after creation | MUST |
| FR-004 | A request presenting a valid token MUST be authorised as the owner, with the roles the owner's account holds at the time of the request | MUST |
| FR-005 | A token MUST be refused when it is expired or revoked, or when its owner's account is expired or deleted | MUST |
| FR-006 | A token MUST be read-only unless created with write access; a read-only token MUST be refused on every request that changes saved data | MUST |
| FR-007 | A read-only token MUST be served on requests that compute without saving | MUST |
| FR-008 | Token management (create, list, revoke) MUST require a browser session and MUST refuse an access token | MUST |
| FR-009 | A person MUST be able to list and revoke their own tokens; an administrator MUST be able to revoke any token | MUST |
| FR-010 | Conway MUST record when each token was last used, to the nearest minute | MUST |
| FR-011 | Creating and revoking a token MUST be recorded in the usage event stream without the token | MUST |
| FR-012 | A person MUST NOT hold more than 20 unexpired, unrevoked tokens | MUST |
| FR-013 | The account menu MUST offer a tokens panel: create, copy once, list, revoke | MUST |
| FR-014 | A refused token MUST get a message that says why (expired, revoked, read-only, account ended) | MUST |
| FR-015 | Game join tokens and player accounts MUST NOT be able to create access tokens | MUST |

---

## 6. Non-Functional Requirements

| ID | Requirement | Threshold | How to Verify |
|----|------------|-----------|---------------|
| NFR-001 | Token entropy | At least 256 bits from the system random source | Unit test on the generator's length and alphabet |
| NFR-002 | Stored form | SHA-256 of the token; the token itself never written to the database or logs | Database spec reads the row; log spec scans output |
| NFR-003 | Added latency on a token request | One indexed lookup; under 5 ms at the 95th percentile on the test database | Timed database spec |
| NFR-004 | Comparison | Constant time on the hash | Code review; uses the standard constant-time compare |

---

## 7. Data Model

### Entities

**AccessToken**
- id: integer, generated
- owner: text, the account's username
- name: text, 1 to 60 characters, unique per owner among live tokens
- prefix: text, the first characters of the token, for display
- hash: bytes, SHA-256 of the token, unique
- read_only: boolean, default true
- created_at, expires_at: unix seconds
- last_used_at: unix seconds, 0 until first use
- revoked_at: unix seconds, 0 while live
- revoked_by: text, empty while live

### Relationships

- An account has many AccessTokens. A token belongs to exactly one account
  and is never transferred.

---

## 8. API Contract

| Method | Path | Description | Request | Response |
|--------|------|-------------|---------|----------|
| GET | /api/tokens | The caller's tokens | none | `{tokens:[{id,name,prefix,readOnly,createdAt,expiresAt,lastUsedAt}]}` |
| POST | /api/tokens | Create a token | `{name, expiresInDays, readOnly?}` | `{token, id, name, prefix, readOnly, expiresAt}`; `token` appears here only |
| DELETE | /api/tokens/{id} | Revoke a token (owner, or administrator for any) | none | `{ok:true}` |

A token is presented as `Authorization: Bearer <token>`, the same header a
session uses. Tokens carry a fixed, recognisable prefix so a leaked one can be
found by secret scanners.

---

## 9. Out of Scope

- The assistant tool server that consumes these tokens. It is a separate
  program and is specified where it is built.
- Scopes finer than read-only or read-write (per plan, per endpoint).
- Tokens for service accounts with no person behind them.
- OAuth for third-party applications.
- Rate limiting per token.

---

## 10. Open Questions

| # | Question | Owner | Target Date | Resolution |
|---|----------|-------|-------------|------------|
| Q1 | [NEEDS CLARIFICATION] With single sign-on, roles are refreshed only when the person signs in. A token keeps working with the last known roles until it expires. Is the 90-day cap enough, or should a token also require a sign-in within the last N days? | maintainer | 2026-12-16 | pending |
| Q2 | [NEEDS CLARIFICATION] Should write tokens exist in the first increment at all, or only read-only? | maintainer | 2026-12-16 | pending |

---

## 11. Decision Record

### Decision 1: Opaque random tokens looked up by hash, not longer-lived signed tokens

**Context:** Sessions are signed tokens checked without storage. They cannot
be revoked singly, and a longer expiry would make a leak worse.

**Decision:** We will issue opaque random tokens, store their SHA-256, and
look each one up on use.

**Alternatives considered:**
- Signed session tokens with a long expiry: rejected, no per-token revocation
  and no last-use record.
- A slow password hash for storage: rejected, the token is 256 random bits,
  so a fast hash is safe and keeps the per-request cost to one lookup.

**Consequences:** One database read per token request. Revocation and expiry
take effect on the next request.

### Decision 2: Roles come from the account at request time

**Context:** A token could freeze the roles its owner had when it was made.

**Decision:** We will store no roles on the token and read the owner's
account on each request.

**Alternatives considered:**
- Copy roles onto the token: rejected, removing a role from a person would
  leave their tokens with it.

**Consequences:** A token can never do more than its owner can now. See Q1
for the single sign-on case, where the account's roles are themselves only
as fresh as the last sign-in.

### Decision 3: Read-only is decided per route, with a deny default

**Context:** Several POST routes compute without saving (schedule, what-if,
comparison, edit impact), so the HTTP method alone does not say whether a
request writes.

**Decision:** We will keep one list of routes that compute without saving.
A read-only token is served on GET and on that list, and refused elsewhere.

**Alternatives considered:**
- Refuse every non-GET: rejected, it blocks the schedule and what-if
  answers a reading program most needs.
- Mark each handler: rejected for the first increment, it touches every
  handler; the list sits next to the existing one the browser uses to decide
  whether a request is a save.

**Consequences:** A new route that writes is refused for read-only tokens
without anyone remembering to protect it. A new computing route must be
added to the list before read-only tokens can use it.

### Decision 4: Token management needs a browser session

**Context:** If a token could create tokens, a leaked read-only token could
mint a write token or extend its own life.

**Decision:** We will refuse access tokens on the token management routes.

**Alternatives considered:**
- Allow listing with a token: rejected, it gains little and widens what a
  leak reveals.

**Consequences:** Rotation is a manual step in the browser.

---

## 12. Success Metrics

| Metric | Current | Target | How to Measure |
|--------|---------|--------|----------------|
| Programs reading Conway with a copied browser session | the only way | none needed | Tokens created, from the usage event stream |
| Time for a revoked token to stop working | not possible | next request | Database spec |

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
