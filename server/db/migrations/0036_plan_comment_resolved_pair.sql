-- +goose Up
-- specs/042-plan-sharing.md:373 — a comment is resolved by someone at some
-- time, or by nobody at no time. The writers already keep the two columns
-- together; this makes a half-resolved row impossible to store.
ALTER TABLE plan_comments ADD CONSTRAINT plan_comments_resolved_pair
 CHECK((resolved_by='') = (resolved_at=0));

-- +goose Down
ALTER TABLE plan_comments DROP CONSTRAINT plan_comments_resolved_pair;
