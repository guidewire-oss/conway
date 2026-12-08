-- +goose Up
-- specs/034-living-plan-history.md:358 — automatic plan history.
--
-- A checkpoint is the plan's inputs as they stood before the first input change
-- of a later UTC day. The trigger writes it, not the application: every
-- statement that updates plan inputs is covered, including ones not written yet
-- (spec 034 Decision 3). Only inputs are stored; schedules are recomputed when
-- two points are compared (Decision 4).
CREATE TABLE plan_checkpoints (
 id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
 plan_id text NOT NULL REFERENCES plans(id) ON DELETE CASCADE,
 captured_at bigint NOT NULL,
 horizon_weeks double precision NOT NULL,
 capacity_loss double precision NOT NULL,
 teams jsonb NOT NULL,
 initiatives jsonb NOT NULL,
 scheduling jsonb,
 UNIQUE(plan_id, captured_at)
);

-- When the inputs last changed, as distinct from updated_at, which a site edit
-- or an unchanged save also moves. Without it, such a save on a new day would
-- make the next real change look like the second of that day and skip the
-- checkpoint.
ALTER TABLE plans ADD COLUMN inputs_changed_at bigint NOT NULL DEFAULT 0;
UPDATE plans SET inputs_changed_at = updated_at;

-- The scheduling policy without the three flags that record what the planner
-- has seen rather than what the scheduler is given (spec 034 Decision 5).
-- Dismissing a setup card must not count as a change to the plan.
-- +goose StatementBegin
CREATE FUNCTION plan_scheduling_inputs(policy jsonb) RETURNS jsonb AS $$
  SELECT CASE WHEN jsonb_typeof(policy) = 'object'
    THEN policy - 'acceptedOrderingAt' - 'setupAcknowledged' - 'estimateAck'
    ELSE policy END;
$$ LANGUAGE sql IMMUTABLE;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE FUNCTION plan_checkpoint_before_change() RETURNS trigger AS $$
DECLARE
  was_changed_at bigint;
BEGIN
  IF TG_OP = 'INSERT' THEN
    -- A row can arrive populated (a scenario copy). Its inputs are as old as
    -- the row, not as old as the unix epoch the column default would claim.
    IF NEW.inputs_changed_at = 0 THEN
      NEW.inputs_changed_at := NEW.updated_at;
    END IF;
    RETURN NEW;
  END IF;

  IF NEW.teams IS DISTINCT FROM OLD.teams
     OR NEW.initiatives IS DISTINCT FROM OLD.initiatives
     -- An unset policy and an empty one are the same policy.
     OR plan_scheduling_inputs(COALESCE(NEW.scheduling, '{}'::jsonb)) IS DISTINCT FROM plan_scheduling_inputs(COALESCE(OLD.scheduling, '{}'::jsonb))
     OR NEW.horizon_weeks IS DISTINCT FROM OLD.horizon_weeks
     OR NEW.capacity_loss IS DISTINCT FROM OLD.capacity_loss
  THEN
    was_changed_at := CASE WHEN OLD.inputs_changed_at > 0 THEN OLD.inputs_changed_at ELSE OLD.updated_at END;
    -- Only a populated plan has a state worth keeping, and only the first
    -- input change on a later day preserves it (Decision 2). The times are unix
    -- seconds, so integer division by 86400 is the UTC day.
    IF jsonb_typeof(OLD.teams) = 'array' AND jsonb_array_length(OLD.teams) > 0
       AND jsonb_typeof(OLD.initiatives) = 'array' AND jsonb_array_length(OLD.initiatives) > 0
       AND was_changed_at / 86400 < NEW.updated_at / 86400
    THEN
      INSERT INTO plan_checkpoints(plan_id, captured_at, horizon_weeks, capacity_loss, teams, initiatives, scheduling)
      VALUES (OLD.id, was_changed_at, OLD.horizon_weeks, OLD.capacity_loss, OLD.teams, OLD.initiatives, OLD.scheduling)
      ON CONFLICT (plan_id, captured_at) DO NOTHING;
    END IF;
    -- Never backwards: a delayed concurrent save can carry an older updated_at,
    -- and an earlier change time would shift the day boundary for later saves.
    NEW.inputs_changed_at := GREATEST(was_changed_at, NEW.updated_at);
  END IF;
  RETURN NEW;
END;
$$ LANGUAGE plpgsql;
-- +goose StatementEnd

CREATE TRIGGER plan_checkpoint BEFORE INSERT OR UPDATE ON plans
 FOR EACH ROW EXECUTE FUNCTION plan_checkpoint_before_change();

-- +goose Down
DROP TRIGGER plan_checkpoint ON plans;
DROP FUNCTION plan_checkpoint_before_change();
DROP FUNCTION plan_scheduling_inputs(jsonb);
ALTER TABLE plans DROP COLUMN inputs_changed_at;
DROP TABLE plan_checkpoints;
