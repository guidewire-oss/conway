-- +goose Up
-- specs/042-plan-sharing.md:384 — a plan's revision.
--
-- revision changes with every stored change a person or a linked sheet makes
-- to the plan's own inputs (not when Conway stores the sites it worked out
-- from the teams on a read), so a
-- save can name the state it was made against and be refused when the plan
-- has changed since (Decision 6). updated_by is who made the last change; it
-- is empty for plans last changed before this migration and for changes that
-- no person made.
ALTER TABLE plans ADD COLUMN revision bigint NOT NULL DEFAULT 1;
ALTER TABLE plans ADD COLUMN updated_by text NOT NULL DEFAULT '';

-- +goose Down
ALTER TABLE plans DROP COLUMN updated_by;
ALTER TABLE plans DROP COLUMN revision;
