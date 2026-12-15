# Plan sharing

**Status:** In progress (increments 1 and 2 of Decision 7 implemented)
**Author(s):** Anoop Gopalakrishnan, Claude Code
**Date:** 2026-12-09
**Story/Ticket:** Maintainer request: share a plan with other people as view, comment or edit, and by link
**Sprint/Cycle:** Planning and execution

---

## 1. Overview

A plan is the work of several people: the manager who owns it, the leads whose
teams are in it and the people who review it. Conway will let a plan's owner
share it with other people who can sign in to the same Conway, give each of
them one of three roles (view, comment or edit), and hand out a link that
opens the plan after sign-in.

Every person who opens a shared plan is signed in. A link never works without
a sign-in.

---

## 2. Problem

Today a plan can be opened only by its owner and by administrators. That
leaves three bad choices when someone else needs to see or work on it:

- Make the other person an administrator, which lets them open and change
  every plan in Conway.
- Export or screenshot the plan, which goes stale the moment the plan changes
  and loses the reasons Conway shows.
- Keep one copy of the plan per person, which splits the plan into versions
  nobody can reconcile.

Reviewers also have nowhere to put a question. Feedback on a plan travels in
chat and email, apart from the initiative it is about.

---

## 3. User Stories

### Story 1: Share a plan with named people

As a plan's owner, I want to share the plan with specific people and choose
what each may do, so that the right people can work with it without becoming
administrators.

### Story 2: Share by link

As a plan's owner, I want a link I can paste into a message, so that the
people I send it to reach the plan after signing in.

### Story 3: Work in a shared plan according to my role

As a person a plan is shared with, I want to find it, open it and do what my
role allows, and be told plainly when an action is outside my role.

### Story 4: Comment on a plan

As a reviewer, I want to leave a comment on the plan or on one initiative, so
that my question sits beside what it is about.

### Story 5: Stay in control of access

As a plan's owner, I want to see everyone who has access, change a role and
remove access at any time, so that sharing never outlives its purpose.

### Story 6: Two people editing

As an editor, I want to be told when someone else changed the plan since I
opened it, so that my save does not silently undo their work.

---

## 4. Acceptance Criteria

### Story 1: Share a plan with named people

**AC 1.1: Share with a person who has signed in before**

> Given a plan I own and a person with a Conway account
> When I open Share, enter their sign-in name or email address, choose a role
> ("Can view" or "Can edit" in increment 1; "Can comment" arrives with
> comments in increment 2, Decision 7) and confirm
> Then they are listed under the plan's access with that role, and the plan
> appears in their list of plans as shared with them

**AC 1.2: Share with a person who has not signed in yet**

> Given single sign-on is enabled and an email address with no Conway account
> When I share the plan with that address
> Then the share is listed as waiting for their first sign-in, and takes
> effect the first time that person signs in with that address

**AC 1.3: An address that can never sign in is refused**

> Given single sign-on is not enabled
> When I share with a name that has no Conway account
> Then nothing is shared and the message says no account has that name and
> that the person must be given an account first

**AC 1.4: Sharing needs no other role**

> Given a person whose account does not have the manager role
> When a plan is shared with them
> Then they can open that plan with the shared role, and nothing else in
> Conway that their account could not reach before

**AC 1.5: Only the owner or an administrator shares**

> Given a person with the edit role on a plan
> When they open the plan
> Then the controls to share, change a role or
> remove access are absent, and a direct request is refused with the reason

### Story 2: Share by link

**AC 2.1: The link opens the plan after sign-in**

> Given a plan shared with me and its link
> When I open the link while signed out
> Then I am taken to sign-in, and after signing in I land on that plan

**AC 2.2: The link gives nothing to a person without access**

> Given link access is off and a plan not shared with me
> When I open its link and sign in
> Then I am told this plan has not been shared with me and to ask its owner,
> and I see nothing of the plan, not even its name

**AC 2.3: Link access for everyone who can sign in**

> Given a plan I own
> When I change general access from "Restricted" to "Anyone signed in to this
> Conway with the link" and choose "Can view" (or "Can comment" from
> increment 2, Decision 7)
> Then any signed-in person who opens the link gets that role, and the plan is
> added to their shared list from then on

**AC 2.4: Restricted by default, and the link never gives edit**

> Given a new plan
> When I open Share
> Then general access is "Restricted", meaning only the people I add can open
> the plan; "Can edit" is not offered for link access, the dialog says that
> editors are added by name, and a direct request to give edit by link is
> refused with that reason

**AC 2.5: Turning link access off removes it**

> Given people who reached the plan only through link access
> When I turn link access off
> Then they can no longer open the plan, and people I shared with by name keep
> their roles

### Story 3: Work in a shared plan according to my role

**AC 3.1: View**

> Given the view role
> When I open the plan
> Then I can read every view of it, its history, versions, score and
> comments, and compare history points, and no control that changes the plan,
> saves a version or adds a comment is offered

**AC 3.2: Comment**

> Given the comment role
> When I open the plan
> Then I can do everything a viewer can, and add, edit and delete my own
> comments

**AC 3.3: Edit**

> Given the edit role
> When I open the plan
> Then I can change its inputs, save named versions and do everything a
> commenter can, and I cannot share the plan, delete it, change its owner,
> save an agreement or choose the active agreement

**AC 3.3a: Evidence and reviews are read by all, changed by the owner**

> Given any role on a shared plan
> When I open its weekly execution review, linked sheets or Jira evidence
> Then I can read them, and only the owner and administrators can change
> them, start a capture or record a review

**AC 3.4: The role is always visible**

> Given a shared plan open on screen
> Then the plan head shows that it is shared with me, who owns it and my role

**AC 3.5: An action outside my role says why**

> Given the view role
> When I request a change directly
> Then it is refused with a message naming my role, what it allows and who can
> change it

**AC 3.6: Trying things out is not editing**

> Given the view or comment role
> When I apply what-if levers
> Then the result is shown and nothing is saved, as for the owner

**AC 3.7: Shared plans are easy to find**

> Given plans shared with me
> When I open my list of plans
> Then they are listed apart from my own, each with its owner and my role

### Story 4: Comment on a plan

**AC 4.1: A comment on the plan or on one initiative**

> Given the comment role
> When I add a comment to the plan or to an initiative
> Then it is shown there with my name and the time, to everyone who can open
> the plan

**AC 4.2: Resolve and reopen**

> Given an open comment
> When its author (still holding the comment role or above), an editor or the owner resolves it
> Then it is shown as resolved with who resolved it, and it can be reopened

**AC 4.3: Open comments are counted**

> Given a plan with open comments
> Then the plan head shows how many are open, and each initiative with an open
> comment is marked

**AC 4.4: A comment outlives a rename only as text**

> Given a comment on an initiative that is later removed or renamed
> Then the comment remains on the plan, labelled with the initiative name it
> was written against

**AC 4.5: A comment does not change the plan**

> Given a comment is added, edited, resolved or deleted
> Then the plan's inputs, schedule, score, history and versions are unchanged

### Story 5: Stay in control of access

**AC 5.1: See everyone with access**

> Given a shared plan I own
> When I open Share
> Then I see the owner, each named person with their role, shares waiting for
> a first sign-in, the link setting, and the people who came in by link

**AC 5.1a: Other people see only the owner**

> Given a plan shared with me
> When I look at who has access
> Then I see the owner and my own role, and not the other people it is shared
> with

**AC 5.2: Change a role**

> Given a person with the edit role
> When I change them to view
> Then their next request is treated as a viewer's, and a change they try to
> save is refused with the reason

**AC 5.3: Remove access**

> Given a person a plan is shared with
> When I remove them
> Then the plan leaves their list, their next request is refused, and their
> comments stay with their name

**AC 5.4: Administrators can do the same**

> Given an administrator and any plan
> Then they can share it, change roles and remove access as its owner can

**AC 5.5: Deleting the plan deletes its sharing**

> Given a shared plan
> When its owner deletes it
> Then its shares and comments are deleted with it

**AC 5.6: A copy starts unshared**

> Given a shared plan
> When someone who may copy it makes a scenario copy
> Then the copy belongs to the person who made it and is shared with nobody

### Story 6: Two people editing

**AC 6.1: A save over a newer change is refused**

> Given two editors with the same plan open
> When the first saves a change and then the second saves one made against the
> older state
> Then the second save is refused with a message saying who changed the plan
> and when, and offering to reload; the second editor's entry is kept on
> screen so it is not lost

**AC 6.2: History says who**

> Given a shared plan
> When an editor changes it or saves a version
> Then the version, and the comparison view where a change is attributed, show
> who made it

---

## 5. Functional Requirements

| ID | Requirement | Priority |
|----|-------------|----------|
| FR-001 | A plan's owner and administrators MUST be able to share the plan with a named person and give them exactly one role: view, comment or edit | MUST |
| FR-002 | A person MUST be identified by the name they sign in with; with single sign-on enabled, a share to an address with no account MUST wait and take effect at that person's first sign-in | MUST |
| FR-003 | A share MUST give access to that plan only and MUST NOT depend on, or add to, the person's other roles in Conway | MUST |
| FR-004 | Only the owner and administrators MUST be able to share, change a role, remove access or change link access | MUST |
| FR-005 | Every request for a plan MUST be authenticated; a link opened while signed out MUST lead to sign-in and then to the plan | MUST |
| FR-006 | A person without access MUST learn nothing about the plan from its link, including its name and whether it exists | MUST |
| FR-007 | The owner MUST be able to set general access to "Restricted" or to everyone signed in to the same Conway with the link, with the role view or comment; it MUST be "Restricted" by default, and edit MUST be given only to named people | MUST |
| FR-008 | The view role MUST allow every read and every calculation that saves nothing, and MUST NOT allow any change | MUST |
| FR-009 | The comment role MUST add to view the ability to add comments and to edit and delete one's own | MUST |
| FR-010 | The edit role MUST add to comment the ability to change the plan's inputs and to save named versions, and MUST NOT allow sharing, deleting the plan, changing its owner, saving an agreement or choosing the active one | MUST |
| FR-011 | Every refusal MUST state the person's role, what it allows and who can change it | MUST |
| FR-012 | The plan list MUST show plans shared with the person apart from their own, with the owner and the role; the open plan MUST show the same | MUST |
| FR-013 | A comment MUST belong to the plan or to one initiative, MUST carry its author and time, and MUST be resolvable and reopenable by its author while they hold the comment role or above, by an editor, or by the owner or an administrator | MUST |
| FR-014 | Comments MUST NOT change the plan's inputs, schedule, score, history or versions | MUST |
| FR-015 | Removing access or lowering a role MUST take effect on the person's next request | MUST |
| FR-016 | A save made against an older state of the plan than the stored one MUST be refused with who changed it and when, without losing what the person entered | MUST |
| FR-017 | Changes and saved versions MUST record who made them | MUST |
| FR-018 | Shares, link access and comments MUST be deleted with the plan; a copy MUST start unshared | MUST |
| FR-019 | Access tokens and the assistant tools MUST read shared plans the token's owner can read, MUST say for each plan whether it is owned or shared and with what role, and MUST remain unable to change anything, including comments and sharing | MUST |
| FR-020 | Sharing, role changes, removals and link access changes MUST be recorded with who made them and when, and the owner MUST be able to read that record | MUST |
| FR-021 | The Share dialog and the comment controls MUST be usable by keyboard and at 360px width | MUST |
| FR-022 | The user guide MUST explain the three roles, link access and when to choose each, and the launch MUST be registered as a feature announcement | MUST |
| FR-024 | Only the owner and administrators MUST see the list of people a plan is shared with; other people MUST see the owner and their own role | MUST |
| FR-025 | A shared plan's weekly execution review, linked sheets and Jira evidence MUST be readable by every role and changeable only by the owner and administrators | MUST |
| FR-023 | The system SHOULD tell a person, inside Conway, that a plan was shared with them or that a comment was added to a plan they own | SHOULD (later increment) |

---

## 6. Non-Functional Requirements

| ID | Requirement | Threshold | How to verify |
|----|-------------|-----------|---------------|
| NFR-001 | No access without a share | Every plan route refuses a signed-in person with no share, link access or administrator role | Integration spec over every plan route, as for access tokens |
| NFR-002 | No leak through the refusal | The refusal for an unshared plan is identical to the one for a plan that does not exist | Integration spec comparing both responses |
| NFR-003 | Role changes are immediate | The first request after a change is decided by the new role | Integration spec |
| NFR-004 | Shares per plan | At most 200 named people; the refusal at the limit states the limit and that a person must be removed first, or link access used | Integration spec at the limit, with the refusal message |
| NFR-005 | Comment length | At most 2,000 characters | Integration spec |
| NFR-006 | Layout | No horizontal page scroll at 360px width | Browser check |
| NFR-007 | Comments per plan | At most 500, resolved ones included; the refusal at the limit states the limit and says to delete comments that are no longer needed (Decision 9) | Integration spec at the limit, with the refusal message |

---

## 7. Data Model

### Entities

**PlanShare**
- planId: text — the shared plan
- person: text — the sign-in name the share is for
- role: view | comment | edit
- via: named | link — how the person got access
- pending: boolean — true until the person first signs in
- grantedBy: text, grantedAt: unix seconds

**PlanLinkAccess** (on the plan)
- role: none (Restricted) | view | comment

**PlanComment**
- id: integer
- planId: text
- initiative: text, optional — the initiative's name when the comment was written
- author: text, createdAt, editedAt: unix seconds
- body: text
- resolvedBy: text, resolvedAt: unix seconds, optional

**Plan** (read model, extended)
- access: owner | edit | comment | view — the reader's own role
- sharedBy: text — the owner, when the reader is not the owner
- revision: a value that changes with every stored change, sent back on save

### Relationships

- Plan has many PlanShare and many PlanComment; deleting the plan deletes them
- (planId, person) is unique: one role per person per plan
- A person has the higher of the role given to them by name and the plan's
  general access, so turning general access on never takes anything away from
  a person already listed

---

## 8. API Contract

| Method | Path | Description | Who |
|--------|------|-------------|-----|
| GET | /api/plan/{id}/access | Owner, named shares, pending shares, link setting, people who came by link | owner and administrators get all of it; other people get the owner and their own role |
| PUT | /api/plan/{id}/access/people/{person} | Share with a person or change their role: `{role}` | owner, administrator |
| DELETE | /api/plan/{id}/access/people/{person} | Remove a person's access | owner, administrator |
| PUT | /api/plan/{id}/access/link | Set general access: `{role}` of none, view or comment | owner, administrator |
| GET | /api/plan/{id}/comments | Comments on the plan and its initiatives | view and above |
| POST | /api/plan/{id}/comments | Add a comment: `{body, initiative?}` | comment and above |
| PATCH | /api/plan/{id}/comments/{commentId} | Edit the body, or resolve or reopen | author for the body; author, editor, owner or administrator to resolve; an author needs the comment role or above for either |
| DELETE | /api/plan/{id}/comments/{commentId} | Delete a comment | author, owner, administrator |
| GET | /api/plan | Unchanged, and now includes shared plans with `access` and `sharedBy` | signed in |

Existing plan routes keep their paths. Each is decided by the reader's role:
reads and calculations for view and above, changes for edit and above, and
deleting or sharing for the owner and administrators. A save carries the
`revision` it was made against. Errors are plain sentences: 403 naming the
role and who can change it; 404 for a plan that is absent or not shared; 409
for a save against an older revision, naming who changed the plan and when.

---

## 9. Out of Scope

- Links that work without signing in
- Sharing with people outside this Conway's sign-in
- Sharing with groups or teams; each person is named, or reached by general access
- Email or chat notifications
- Live co-editing with other people's cursors or changes appearing as they type
- Replies, mentions and threads under a comment; a comment is one message
- Transferring ownership
- Sharing rosters, snapshots or forecasts; this spec is about plans
- Per-view or per-initiative access; a role covers the whole plan

---

## 10. Open Questions

| # | Question | Owner | Target Date | Resolution |
|---|----------|-------|-------------|------------|
| Q1 | Should link access exist, or only named sharing? | Maintainer | — | resolved 2026-12-09: include it and let the owner decide, following the pattern of common document tools (Decision 4) |
| Q2 | May an editor save an agreement and choose the active one? | Maintainer | — | resolved 2026-12-09: owner and administrators only |
| Q3 | May a commenter save named versions? | Maintainer | — | resolved 2026-12-09: edit role only |
| Q4 | Should a person see the other people a plan is shared with? | Maintainer | — | resolved 2026-12-09: only the owner and administrators see the list |
| Q5 | Who may use a shared plan's weekly review, linked sheets and Jira evidence? | Maintainer | — | resolved 2026-12-09: readable by all roles, changed by the owner and administrators only |
| Q6 | Is 200 named people per plan the right limit? | Maintainer | — | resolved 2026-12-10: yes, and the refusal at the limit must be explicit (NFR-004) |
| Q7 | May link access give the edit role? | Maintainer | — | resolved 2026-12-10: no, link access is capped at comment (Decision 4) |

---

## 11. Decision Record

### Decision 1: Three roles on the whole plan

**Context:** The maintainer asked for view-only and edit access, and chose to
add a comment role between them, with saving versions belonging to edit.

**Decision:** We will offer view, comment and edit, each including the one
before it, applied to the whole plan.

**Alternatives considered:**
- View and edit only — rejected because reviewers then need edit access to
  leave a question, which lets them change the plan.
- Finer permissions per view or per initiative — rejected because a manager
  could not predict what a person sees, and every plan route would need its
  own rule.

**Consequences:** One role to explain per person. Someone who should see only
part of a plan needs a copy holding that part.

### Decision 2: Every reader signs in

**Context:** The maintainer asked for sharing by link and decided that a
person who is not signed in goes to the sign-in page.

**Decision:** A plan link is the plan's address. It works only after sign-in,
and only for a person with access.

**Alternatives considered:**
- A secret link that opens the plan without signing in — rejected because
  plan data would be readable by anyone the link reaches, with no record of
  who read it and no way to remove one person.

**Consequences:** A person without an account cannot be shown a plan. With
single sign-on, anyone the identity provider admits can be.

### Decision 3: Only the owner and administrators share

**Context:** The maintainer decided who may share.

**Decision:** Sharing, role changes, removals and link access belong to the
owner and administrators. Editors cannot pass access on.

**Alternatives considered:**
- Let editors share — rejected by the maintainer; access would spread beyond
  what the owner knows about.

**Consequences:** An editor who wants a colleague added asks the owner.

### Decision 4: The owner chooses general access, capped at comment

**Context:** Link access gives a role to everyone who can sign in, which with
single sign-on may be a whole organisation. On 2026-12-09 the maintainer chose
to let the owner pick any role for the link, as common document tools do. On
2026-12-10, before implementation, the maintainer capped it at comment.

**Decision:** General access is "Restricted" by default. The owner may change
it to everyone signed in to this Conway with the link, as view or comment.
The edit role is given only to people added by name.

**Alternatives considered:**
- Allow edit by link with a confirmation — first chosen, then rejected by the
  maintainer: one setting could open a plan for changes to everyone who can
  sign in.
- No link access, named sharing only — rejected; pasting a link is how people
  expect to share.

**Consequences:** Everyone who can change a plan is listed by name. An owner
who wants many editors adds each of them, up to the limit of 200 named people.

### Decision 5: Sharing is independent of the manager role

**Context:** Plans are reached today through the manager role. The maintainer
wants to share with anybody who can sign in.

**Decision:** A share gives access to one plan whatever the person's other
roles, and gives nothing else.

**Alternatives considered:**
- Require the manager role to open a shared plan — rejected because the people
  a plan is shared with are often not managers, and granting the role lets
  them create plans and reach other manager features.

**Consequences:** A person with no other role sees a Conway that holds only
the plans shared with them.

### Decision 6: Refuse a save over a newer change

**Context:** With one owner, the last save wins and nothing is lost. With
several editors, the last save can undo another person's work unseen.

**Decision:** A save names the state it was made against and is refused when
the plan has changed since, saying who changed it and when.

**Alternatives considered:**
- Last save wins — rejected because work disappears with no message.
- Merge both changes automatically — rejected because two edits to the same
  initiative have no safe merge, and a wrong merge is worse than a refusal.
- Live co-editing — out of scope; a far larger change.

**Consequences:** An editor who is refused reloads and re-applies their
change. What they entered stays on screen so it can be re-applied.

### Decision 7: Deliver sharing in increments

**Context:** Sharing touches every plan route, adds comments, and changes how
saves behave when two people edit. One change of that size cannot be reviewed
well.

**Decision:** We will deliver in four increments, each usable alone:
1. Sharing itself: named people with view or edit, link access with view, the
   Share dialog, the shared list, the role in the plan head, and the access
   record. It covers the plan's own views: commitments, timeline,
   dependencies, setup, score, history, versions and agreements.
2. Comments, and with them the comment role in the dialog and for the link.
3. Refusing a save over a newer change (Decision 6).
4. Reading a shared plan's weekly review, ready queue, linked sheets, Jira
   evidence, forecast and planning assistant (AC 3.3a).

**Alternatives considered:**
- Offer the comment role from the first increment — rejected because until
  comments exist it would be a role that does nothing a viewer cannot.
- Open the execution and forecast views to shared roles at once — rejected
  because each has its own access rule tied to evidence, and each needs its
  own review.

**Consequences:** Until increment 2 the server stores and honours a comment
role as view, and the dialog does not offer it. Until increment 4 the views
listed there are absent for people a plan is shared with, and a direct request
says they are for the owner. Until increment 3 the last save wins between two
editors, as it does today between two administrators.

### Decision 8: Sharing does not widen who can sign in

**Context:** Under single sign-on, Conway refuses a person whose groups map
to no Conway role. A plan can be shared with such a person's email address,
and they then wait for a first sign-in that never succeeds. AC 1.4 says a
share needs no other role; it did not say whether a share is itself a reason
to let someone in.

**Decision:** We will keep sign-in as it is. A share gives a person who can
already sign in to Conway access to one plan. It does not admit anyone:
people who use single sign-on are expected to be mapped to a Conway role by
group, and that mapping remains the only way in. AC 1.4 reads as "needs no
manager role", for a person who can sign in. Confirmed by the maintainer on
2026-12-10.

**Alternatives considered:**
- Admit a person with no role when a plan is shared with their address,
  limited to the plans shared with them — rejected because any plan owner
  could then grant entry to the deployment, which is the administrator's
  decision through group mapping.

**Consequences:** A share with an address that maps to no role stays marked
"Waiting for first sign-in". The Share dialog, the guide and the announcement
say that the person must be able to sign in, and that an administrator adds
them to a group with a Conway role.

### Decision 9: What a comment is, who may change one, and how many a plan holds

**Context:** Story 4 says who comments and who resolves. It leaves open how
many comments a plan may hold, what an author may still do after their role
drops to view, how a resolved comment is treated when it is resolved again,
and how the page learns what each reader may do with each comment.

**Decision:** We will:
- hold at most 500 comments per plan, resolved ones included, and refuse the
  next one with the limit and the instruction to delete comments that are no
  longer needed. The count is taken with the plan's row locked, and the lock
  changes nothing on the plan;
- let only a person who has the comment role or above act on comments at all.
  An author whose role has dropped to view can read their comment and cannot
  edit, resolve or delete it;
- keep who first resolved a comment when it is resolved again, and clear it on
  reopening;
- accept a text change or a resolve in one request, not both, so each refusal
  has one reason;
- refuse a comment on an initiative name the plan does not have now, and keep
  a comment whose initiative is later renamed or removed, marked as no longer
  in the plan (AC 4.4);
- send with every comment what its reader may do with it (edit, resolve,
  delete), so the page offers exactly what the server will accept;
- count length in characters, keep line breaks, refuse other control
  characters, and never cut a long comment short: the page shows a running
  count and says the limit.

**Alternatives considered:**
- No limit on comments — rejected because every other per-plan store is
  bounded, and an unbounded one is the kind a review has to ask about later.
- Let an author always manage their own comment, whatever their role now —
  rejected because AC 3.1 offers a viewer no control that adds or changes a
  comment, and a role change must take effect on the next request (NFR-003).
- A `maxlength` on the text box — rejected because a pasted comment would be
  cut without a word, which the product rule on refusals forbids.

**Consequences:** A busy plan can reach 500 comments and must tidy up before
the next one. Replies under a comment, mentions and notification of a new
comment stay out of scope (section 9, FR-023). Access tokens read comments
and cannot write them.

### Decision 10: What counts as a save, and how a refusal is recovered from

**Context:** Decision 6 refuses a save made against an older state. It leaves
open which requests are saves, what a request that names no state does, how a
refused person gets to the newer state, and what History attributes.

**Decision:** We will:
- treat as a save only a request that changes the plan's own inputs: its name
  and period, teams, initiatives, sites and scheduling policy, a roster
  attached, a workbook uploaded, a remedy applied and a linked sheet's
  capture applied (against the state its preview compared it with). Comments, versions,
  agreements and sharing overwrite nobody's work and are never refused for
  being made against an older state;
- apply every such save only while the plan is still at the revision the
  request loaded, so two saves that arrive together cannot both be stored;
- accept a save that names no state, guarded only by that rule, so a caller
  written before revisions existed keeps working. This is an exception to
  FR-016 and to the save contract in §8: such a caller can still overwrite a
  change made after it read the plan and before it sent the save. Conway's
  own page always names a state;
- not hand the newer revision to a refused save. The person reads the plan
  again to get it, which is also how they see what changed; saving again
  without reloading is refused again;
- not count as a change the site table Conway works out from the teams when a
  plan is read;
- say in History who last changed the working plan. Versions already say who
  saved them. Checkpoints stay unattributed: a checkpoint is the plan before
  the first change of a day, and may hold several people's changes.

**Alternatives considered:**
- Refuse every request made against an older state — rejected because pausing
  a linked sheet or adding a comment would be refused though it changes
  nothing another person did.
- Require every save to name a state — rejected for now because it would break
  existing callers. This is a trade-off, not a free choice: naming a state
  protects a caller that read the plan earlier, and the load-to-store guard
  only prevents a silent overwrite inside one request.
- Return the newer revision with the refusal — rejected because a second click
  on Save would then store the change over work the person has not seen.

**Consequences:** A refused editor reloads and makes the change again; nothing
is merged. A plan last changed before this decision shows no name in History
until its next change. A linked sheet's applied change is named after the
person who applied, checked or linked it, or after nobody when Conway applied
it on its own schedule. A caller that names no state is not protected against
a change made after it read the plan.

### Decision 11: What every role reads in the review, queue, sheet and forecast views

**Context:** AC 3.3a and FR-025 open a shared plan's weekly review, linked
sheets and evidence to every role, and Decision 7 adds the ready queue,
forecasts and the assistant. Each of those views had its own rule: the plan's
owner, with manager access. The requirement leaves open whether a reader
needs manager access, whose evidence a reader sees, and what the assistant
does for a reader.

**Decision:** We will:
- decide these reads by the person's role on the plan alone, as every other
  plan route is decided. A reader needs no manager access;
- keep every change with the plan's owner, who still needs manager access,
  and with administrators, who need no other role: completing a review, recording a decision or moving it
  on, confirming or deciding queue work, linking, checking, applying or
  changing a linked sheet, and recording or assessing a forecast;
- let every role compute a forecast, prepare a preview of a weekly review
  and ask the assistant's guided questions, since each reads the saved plan
  and stores nothing (FR-008);
- keep a free-text assistant question with the owner and administrators. It
  is sent to an outside provider at the deployment's cost;
- leave evidence snapshots on their own access rule (sharing them is a
  non-goal). A reader reviews execution against snapshots they can open, and
  the refusal for one they cannot says it is private to whoever imported it;
- keep who registered for a forecast with the owner;
- not show the owner's controls to a reader, and say in each view what the
  reader can do and who can do the rest.

**Alternatives considered:**
- Require manager access to read — rejected because a person a plan is shared
  with often holds no other Conway role (AC 1.4), and would then see nothing.
- Show a reader the snapshots the owner used — rejected because a snapshot can
  hold a whole project's issues, far beyond this plan, and its owner has not
  shared it.
- Let a reader ask free-text questions — rejected because it spends the
  deployment's provider budget on behalf of a person the owner only meant to
  let read.

**Consequences:** A reader without a snapshot of their own sees the completed
reviews, actions, queue, sheet captures and forecasts, and no live comparison
with evidence. A recorded forecast keeps the access of the capture it was
made from: one tied to a snapshot the reader cannot open is neither listed
for them nor opened. If a deployment wants readers to ask free-text
questions, that is a later decision.

### Decision 12: A game is seeded only from what its facilitator can open

**Context:** A Flow Game can take a plan or a snapshot as its scenario, and
then shows that plan's teams and dependencies to everyone who joins with the
game's code. The game routes checked only the facilitator role, so a
facilitator who knew a plan's id could start a game from a plan that was
never shared with them. The same held for another person's private snapshot.

**Decision:** We will store a game's scenario only when the person setting
it up can open the plan (any role) or the snapshot (their own, a public one
or the baseline) it names. Administrators can use any. A plan or snapshot
that does not exist and one the person cannot open get the same answer,
which names neither. A scenario left unchanged in an edit is not checked
again.

The behaviour this adds, stated as a criterion here so that the line numbers
other files cite above stay where they are:

> Given a facilitator setting up a Flow Game
> When they choose a plan, or a snapshot, as its scenario
> Then the game is stored only if they can open that plan or snapshot
> themselves, and otherwise they are told to choose one they can open

**Alternatives considered:**
- Allow only the plan's owner — rejected because a person with the view role
  can already make their own copy of the plan (AC 5.6) and seed a game from
  that, so the rule would add a step and protect nothing.
- Check again each time a team starts play — rejected for now because a
  refusal there reaches players, who cannot act on it; see Consequences.

**Consequences:** A game set up before this rule, or one whose facilitator
has since lost access to its plan, keeps the scenario it has. Removing
someone from a plan does not stop a game they already set up from it; the
plan's owner can ask an administrator to delete that game.

### Decision 13: Owner-only review, queue and sheet changes check current roles

**Context:** Decision 11 keeps every change to a plan's weekly reviews,
review actions, ready queue and linked sheets with the plan's owner, who
needs manager access, and with administrators. Those routes read the roles
from the person's session. A person whose manager or administrator role was
removed kept these abilities until that session ended, which can be days.
Recording a forecast and capturing evidence already read the roles stored
for the account at the time of the request.

**Decision:** We will check the roles stored for the account, at the time of
the request, before any of these changes: the session must allow it and the
stored roles must still allow it. An owner needs a stored manager or
administrator role; someone changing another person's plan needs a stored
administrator role. When the stored roles no longer allow the change it is
refused, nothing is stored, and the answer says that the person's access
changed, to sign in again, and to ask an administrator if the role was
removed by mistake. Reading these views is unchanged (Decision 11).

**Alternatives considered:**
- End a person's sessions when their roles change — rejected for now because
  it reaches every route in Conway, and under single sign-on the roles are
  only learned at the next sign-in.
- Check stored roles on every route — rejected for now for the same reach;
  sharing, agreements and deleting a plan depend on who owns the plan, which
  a session cannot outlive, and only an administrator's other abilities
  would gain.

**Consequences:** One more account read on each such change. An
administrator whose role is removed still passes the other
administrator-only routes until their session ends; that remains a limit.
A role that single sign-on would grant at the next sign-in does not count
until the person signs in again.

---

## 12. Success Metrics

| Metric | Current | Target | How to Measure |
|--------|---------|--------|----------------|
| Plans shared with at least one person | 0 | Most plans under active planning | Count plans with shares |
| Accounts holding the administrator role | Includes people who only needed to read a plan | Declining to those who administer | Count administrator accounts |
| Comments resolved on shared plans | 0 | Used in plan reviews | Count resolved comments |
| Copies of a plan made for another reader | Common | Declining | Plans per owner created by scenario copy |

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
