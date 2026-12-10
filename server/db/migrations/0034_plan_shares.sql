-- +goose Up
-- specs/042-plan-sharing.md:357 — who a plan is shared with.
--
-- A share gives one person one role on one plan. A named share is made by the
-- plan's owner or an administrator; a link share records a person who came in
-- through general access, and holds no role of its own: the plan's link role
-- decides it, so turning general access off takes those people out at once.
CREATE TABLE plan_shares (
 plan_id text NOT NULL REFERENCES plans(id) ON DELETE CASCADE,
 person text NOT NULL CHECK(length(btrim(person))>0),
 role text NOT NULL CHECK(role IN ('view','comment','edit')),
 via text NOT NULL CHECK(via IN ('named','link')),
 granted_by text NOT NULL,
 granted_at bigint NOT NULL
);

-- One role per person per plan, whatever the letter case of the name.
CREATE UNIQUE INDEX plan_shares_person ON plan_shares (plan_id, lower(person));
CREATE INDEX plan_shares_by_person ON plan_shares (lower(person));

-- General access: 'none' is Restricted. Edit is given by name only
-- (spec 042 Decision 4).
ALTER TABLE plans ADD COLUMN link_role text NOT NULL DEFAULT 'none' CHECK(link_role IN ('none','view','comment'));

-- Every change to who can open a plan, for its owner to read (spec 042 FR-020).
CREATE TABLE plan_access_events (
 id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
 plan_id text NOT NULL REFERENCES plans(id) ON DELETE CASCADE,
 at bigint NOT NULL,
 actor text NOT NULL,
 action text NOT NULL CHECK(action IN ('shared','role_changed','removed','link_changed')),
 person text NOT NULL DEFAULT '',
 role text NOT NULL DEFAULT ''
);
CREATE INDEX plan_access_events_plan ON plan_access_events (plan_id, id DESC);

-- +goose Down
DROP TABLE plan_access_events;
ALTER TABLE plans DROP COLUMN link_role;
DROP TABLE plan_shares;
