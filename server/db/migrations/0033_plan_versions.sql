-- +goose Up
-- specs/041-named-plan-versions.md:237 — named versions of a plan.
--
-- A version is the plan's inputs as saved at the moment a manager chose to
-- keep them, under a name. It holds the same columns a checkpoint holds
-- (migration 0031); the application writes it, on request only.
CREATE TABLE plan_versions (
 id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
 plan_id text NOT NULL REFERENCES plans(id) ON DELETE CASCADE,
 name text NOT NULL CHECK(char_length(btrim(name)) BETWEEN 1 AND 80),
 saved_at bigint NOT NULL,
 saved_by text NOT NULL,
 horizon_weeks double precision NOT NULL,
 capacity_loss double precision NOT NULL,
 teams jsonb NOT NULL,
 initiatives jsonb NOT NULL,
 scheduling jsonb
);

-- A name identifies a version within its plan, whatever its letter case.
CREATE UNIQUE INDEX plan_versions_name ON plan_versions (plan_id, lower(name));

-- +goose Down
DROP TABLE plan_versions;
