package db

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
)

// CheckpointRow is a plan's inputs as they stood before the first change on a
// later UTC day (specs/034-living-plan-history.md:358).
//
// Nothing in Go writes these rows. The plan_checkpoint trigger in migration
// 0031 does, on every UPDATE of the plans table, so no write path can skip
// history (spec 034 Decision 3). This file only reads them.
type CheckpointRow struct {
	ID           int64   `json:"id"`
	PlanID       string  `json:"planId"`
	CapturedAt   int64   `json:"capturedAt"`
	HorizonWeeks float64 `json:"-"`
	CapacityLoss float64 `json:"-"`
	Teams        []byte  `json:"-"`
	Initiatives  []byte  `json:"-"`
	Scheduling   []byte  `json:"-"`
}

// ListCheckpoints returns checkpoint metadata newest-first, without the stored
// inputs (spec 034 NFR-002).
func (d *DB) ListCheckpoints(planID string) ([]CheckpointRow, error) {
	rows, err := d.pool.Query(context.Background(),
		`SELECT id,plan_id,captured_at FROM plan_checkpoints
		 WHERE plan_id=$1 ORDER BY captured_at DESC, id DESC`, planID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []CheckpointRow{}
	for rows.Next() {
		var c CheckpointRow
		if err := rows.Scan(&c.ID, &c.PlanID, &c.CapturedAt); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// GetCheckpoint returns one checkpoint with its inputs, or nil when it does not
// belong to this plan: scoped by plan_id so an id from another plan cannot be
// read by guessing it.
func (d *DB) GetCheckpoint(planID string, id int64) (*CheckpointRow, error) {
	var c CheckpointRow
	err := d.pool.QueryRow(context.Background(),
		`SELECT id,plan_id,captured_at,horizon_weeks,capacity_loss,teams,initiatives,scheduling
		 FROM plan_checkpoints WHERE plan_id=$1 AND id=$2`, planID, id).
		Scan(&c.ID, &c.PlanID, &c.CapturedAt, &c.HorizonWeeks, &c.CapacityLoss, &c.Teams, &c.Initiatives, &c.Scheduling)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &c, nil
}
