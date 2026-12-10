package db

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
)

// VersionRow is a plan's inputs kept on purpose under a name
// (specs/041-named-plan-versions.md:241). It holds what a checkpoint holds,
// and is written only when a person asks for it.
type VersionRow struct {
	ID           int64
	PlanID       string
	Name         string
	SavedAt      int64
	SavedBy      string
	HorizonWeeks float64
	CapacityLoss float64
	Teams        []byte
	Initiatives  []byte
	Scheduling   []byte
}

// Reasons a version is not saved. Each is a refusal the person can act on,
// not a fault (spec 041 FR-005 to FR-008).
var (
	ErrVersionPlanGone  = errors.New("plan not found")
	ErrVersionEmptyPlan = errors.New("the plan has no teams or no initiatives")
	ErrVersionNameTaken = errors.New("a version with that name exists")
	ErrVersionLimit     = errors.New("the plan holds the most versions allowed")
)

// VersionUnchangedError says the plan's inputs equal those of its most
// recent version, and names it.
type VersionUnchangedError struct{ Name string }

func (e *VersionUnchangedError) Error() string {
	return fmt.Sprintf("the plan has not changed since version %q", e.Name)
}

// SaveVersion copies the plan's saved inputs into a new version. The plan row
// is locked first, so two saves at once are judged one after the other and
// the limit holds (spec 041 NFR-002). The copy is made in the database: the
// version holds exactly what was saved, not what a caller read earlier.
func (d *DB) SaveVersion(planID, name, savedBy string, savedAt int64, limit int) (*VersionRow, error) {
	ctx := context.Background()
	tx, err := d.pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var populated bool
	err = tx.QueryRow(ctx,
		`SELECT COALESCE(jsonb_typeof(teams) = 'array' AND jsonb_array_length(teams) > 0, false)
		    AND COALESCE(jsonb_typeof(initiatives) = 'array' AND jsonb_array_length(initiatives) > 0, false)
		 FROM plans WHERE id=$1 FOR UPDATE`, planID).Scan(&populated)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrVersionPlanGone
	}
	if err != nil {
		return nil, err
	}
	if !populated {
		return nil, ErrVersionEmptyPlan
	}

	var count int
	if err := tx.QueryRow(ctx, `SELECT count(*) FROM plan_versions WHERE plan_id=$1`, planID).Scan(&count); err != nil {
		return nil, err
	}
	if count >= limit {
		return nil, ErrVersionLimit
	}

	var taken bool
	if err := tx.QueryRow(ctx,
		`SELECT EXISTS(SELECT 1 FROM plan_versions WHERE plan_id=$1 AND lower(name)=lower($2))`, planID, name).Scan(&taken); err != nil {
		return nil, err
	}
	if taken {
		return nil, ErrVersionNameTaken
	}

	// Same inputs as the most recent version: the comparison a checkpoint
	// makes, including the scheduling flags it ignores (migration 0031).
	var latest string
	err = tx.QueryRow(ctx,
		`SELECT v.name FROM plan_versions v JOIN plans p ON p.id = v.plan_id
		 WHERE v.plan_id=$1
		   AND v.id = (SELECT id FROM plan_versions WHERE plan_id=$1 ORDER BY saved_at DESC, id DESC LIMIT 1)
		   AND v.teams = p.teams AND v.initiatives = p.initiatives
		   AND plan_scheduling_inputs(COALESCE(v.scheduling, '{}'::jsonb)) = plan_scheduling_inputs(COALESCE(p.scheduling, '{}'::jsonb))
		   AND v.horizon_weeks = p.horizon_weeks AND v.capacity_loss = p.capacity_loss`, planID).Scan(&latest)
	if err == nil {
		return nil, &VersionUnchangedError{Name: latest}
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return nil, err
	}

	v := VersionRow{PlanID: planID, Name: name, SavedAt: savedAt, SavedBy: savedBy}
	if err := tx.QueryRow(ctx,
		`INSERT INTO plan_versions(plan_id, name, saved_at, saved_by, horizon_weeks, capacity_loss, teams, initiatives, scheduling)
		 SELECT id, $2, $3, $4, horizon_weeks, capacity_loss, teams, initiatives, scheduling FROM plans WHERE id=$1
		 RETURNING id`, planID, name, savedAt, savedBy).Scan(&v.ID); err != nil {
		return nil, err
	}
	return &v, tx.Commit(ctx)
}

// ListVersions returns version metadata newest-first, without the stored
// inputs (spec 041 NFR-003).
func (d *DB) ListVersions(planID string) ([]VersionRow, error) {
	rows, err := d.pool.Query(context.Background(),
		`SELECT id,plan_id,name,saved_at,saved_by FROM plan_versions
		 WHERE plan_id=$1 ORDER BY saved_at DESC, id DESC`, planID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []VersionRow{}
	for rows.Next() {
		var v VersionRow
		if err := rows.Scan(&v.ID, &v.PlanID, &v.Name, &v.SavedAt, &v.SavedBy); err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, rows.Err()
}

// GetVersion returns one version with its inputs, or nil when it does not
// belong to this plan: scoped by plan_id so an id from another plan cannot be
// read by guessing it.
func (d *DB) GetVersion(planID string, id int64) (*VersionRow, error) {
	var v VersionRow
	err := d.pool.QueryRow(context.Background(),
		`SELECT id,plan_id,name,saved_at,saved_by,horizon_weeks,capacity_loss,teams,initiatives,scheduling
		 FROM plan_versions WHERE plan_id=$1 AND id=$2`, planID, id).
		Scan(&v.ID, &v.PlanID, &v.Name, &v.SavedAt, &v.SavedBy, &v.HorizonWeeks, &v.CapacityLoss, &v.Teams, &v.Initiatives, &v.Scheduling)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &v, nil
}

// DeleteVersion removes one version of this plan and reports whether it existed.
func (d *DB) DeleteVersion(planID string, id int64) (bool, error) {
	tag, err := d.pool.Exec(context.Background(),
		`DELETE FROM plan_versions WHERE plan_id=$1 AND id=$2`, planID, id)
	if err != nil {
		return false, err
	}
	return tag.RowsAffected() > 0, nil
}
