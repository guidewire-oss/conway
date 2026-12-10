-- +goose Up
-- specs/042-plan-sharing.md:373 — comments on a plan.
--
-- A comment is one message on the plan or on one of its initiatives. It holds
-- the initiative's name as it was when the comment was written, not a link to
-- it, so the comment stays readable after the initiative is renamed or removed.
-- Nothing here touches the plan's own row: a comment is not a change to it.
CREATE TABLE plan_comments (
 id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
 plan_id text NOT NULL REFERENCES plans(id) ON DELETE CASCADE,
 initiative text NOT NULL DEFAULT '',
 author text NOT NULL,
 created_at bigint NOT NULL,
 edited_at bigint NOT NULL DEFAULT 0,
 body text NOT NULL CHECK(char_length(btrim(body)) BETWEEN 1 AND 2000),
 resolved_by text NOT NULL DEFAULT '',
 resolved_at bigint NOT NULL DEFAULT 0
);
CREATE INDEX plan_comments_plan ON plan_comments (plan_id, id);

-- +goose Down
DROP TABLE plan_comments;
