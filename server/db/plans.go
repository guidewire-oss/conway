package db

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
)

// PlanRow is a planning workspace. Teams and Initiatives are stored as JSON
// documents (the planning package's structs) so this layer stays decoupled from
// the planning types.
type PlanRow struct {
	ID              string  `json:"id"`
	Owner           string  `json:"owner"`
	Name            string  `json:"name"`
	HorizonWeeks    float64 `json:"horizonWeeks"`
	CapacityLoss    float64 `json:"capacityLoss"`
	Teams           []byte  `json:"-"`               // JSON []planning.Team
	Initiatives     []byte  `json:"-"`               // JSON []planning.Initiative
	Scheduling      []byte  `json:"-"`               // JSON planning.SchedulingParams
	Sites           []byte  `json:"-"`               // JSON []planning.Site (spec 003)
	RosterID        string  `json:"rosterId"`        // reference/label only — teams is a frozen copy, not a live join
	TeamCount       int     `json:"teamCount"`       // populated by ListPlans
	InitiativeCount int     `json:"initiativeCount"` // populated by ListPlans
	CreatedAt       int64   `json:"createdAt"`
	UpdatedAt       int64   `json:"updatedAt"`
	PeriodStart     *string `json:"periodStart,omitempty"`
	BaselineCount   int     `json:"baselineCount,omitempty"`
	EstimateModel   string  `json:"estimateModel,omitempty"`
	// Access is the reader's own role on the plan: owner, edit, comment or
	// view. SharedBy is the owner, set when the reader is not the owner
	// (specs/042-plan-sharing.md:381). Both are filled in for the reader.
	Access   string `json:"access,omitempty"`
	SharedBy string `json:"sharedBy,omitempty"`
	LinkRole string `json:"-"` // general access: none, view or comment
	// Revision changes with every stored change to the plan's inputs, and
	// UpdatedBy is who made the last one (specs/042-plan-sharing.md:384).
	Revision  int64  `json:"revision,omitempty"`
	UpdatedBy string `json:"updatedBy,omitempty"`
	// Editor is the person a request acts for; a write through Writer records
	// them as UpdatedBy. Against is the revision that write must still find;
	// zero means the revision the row was loaded at.
	Editor  string `json:"-"`
	Against int64  `json:"-"`
}

func (d *DB) CreatePlan(p PlanRow) error {
	_, err := d.pool.Exec(context.Background(),
		`INSERT INTO plans(id,owner,name,horizon_weeks,capacity_loss,created_at,updated_at)
		 VALUES($1,$2,$3,$4,$5,$6,$6)`,
		p.ID, p.Owner, p.Name, p.HorizonWeeks, p.CapacityLoss, p.CreatedAt)
	return err
}

// ListPlans returns plan metadata (no teams/initiatives blobs) — all plans for
// admins, otherwise only the owner's.
func (d *DB) ListPlans(owner string, all bool) ([]PlanRow, error) {
	q := planListColumns + ` FROM plans`
	args := []any{}
	if !all {
		q += ` WHERE owner=$1`
		args = append(args, owner)
	}
	q += ` ORDER BY updated_at DESC`
	rows, err := d.pool.Query(context.Background(), q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []PlanRow{}
	for rows.Next() {
		var p PlanRow
		if err := rows.Scan(&p.ID, &p.Owner, &p.Name, &p.HorizonWeeks, &p.CapacityLoss,
			&p.TeamCount, &p.InitiativeCount, &p.RosterID, &p.CreatedAt, &p.UpdatedAt,
			&p.PeriodStart, &p.BaselineCount, &p.EstimateModel); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

// planListColumns are the columns a plan list shows.
const planListColumns = `SELECT plans.id,plans.owner,plans.name,plans.horizon_weeks,plans.capacity_loss,
	             COALESCE(jsonb_array_length(plans.teams),0),
	             COALESCE(jsonb_array_length(plans.initiatives),0),
	             plans.roster_id,plans.created_at,plans.updated_at,
	             plans.scheduling->>'periodStart',
	             (SELECT COUNT(*) FROM plan_baselines b WHERE b.plan_id = plans.id),
	             COALESCE(plans.scheduling->>'estimateModel','')`

// ListSharedPlans returns the plans shared with a person, by name or through
// general access they have used, each with the role that applies now
// (specs/042-plan-sharing.md:207). Plans they own are not among them.
func (d *DB) ListSharedPlans(person string) ([]PlanRow, error) {
	rows, err := d.pool.Query(context.Background(), planListColumns+`,
	             CASE WHEN s.via='named' THEN s.role ELSE '' END,
	             CASE WHEN plans.link_role='none' THEN '' ELSE plans.link_role END
	        FROM plans JOIN plan_shares s ON s.plan_id = plans.id
	       WHERE lower(s.person)=lower($1) AND plans.owner<>$1
	         AND (s.via='named' OR plans.link_role<>'none')
	       ORDER BY plans.updated_at DESC`, person)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []PlanRow{}
	for rows.Next() {
		var p PlanRow
		var named, link string
		if err := rows.Scan(&p.ID, &p.Owner, &p.Name, &p.HorizonWeeks, &p.CapacityLoss,
			&p.TeamCount, &p.InitiativeCount, &p.RosterID, &p.CreatedAt, &p.UpdatedAt,
			&p.PeriodStart, &p.BaselineCount, &p.EstimateModel, &named, &link); err != nil {
			return nil, err
		}
		// The same rule an opened plan uses, so the list never shows less.
		p.Access = HigherRole(named, link)
		p.SharedBy = p.Owner
		out = append(out, p)
	}
	return out, rows.Err()
}

func (d *DB) GetPlan(id string) (*PlanRow, error) {
	var p PlanRow
	err := d.pool.QueryRow(context.Background(),
		`SELECT id,owner,name,horizon_weeks,capacity_loss,teams,initiatives,scheduling,sites,roster_id,created_at,updated_at,link_role,revision,updated_by
		 FROM plans WHERE id=$1`, id).
		Scan(&p.ID, &p.Owner, &p.Name, &p.HorizonWeeks, &p.CapacityLoss, &p.Teams, &p.Initiatives, &p.Scheduling, &p.Sites, &p.RosterID, &p.CreatedAt, &p.UpdatedAt, &p.LinkRole, &p.Revision, &p.UpdatedBy)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &p, nil
}

// ErrPlanChanged reports that the plan was changed after the state a write was
// made against, so the write was not applied (specs/042-plan-sharing.md:538).
var ErrPlanChanged = errors.New("the plan has changed since")

// setPlan applies one change to a plan's inputs and moves its revision on.
// set is the column assignments, numbered from $2; $1 is the plan. With a
// guard, the change is applied only if the plan is still at the revision the
// guard names, and the guard is brought up to date when it is.
func (d *DB) setPlan(id string, guard *PlanRow, updated int64, set string, args ...any) error {
	n := len(args) + 1
	by, against := "", int64(0)
	if guard != nil {
		by, against = guard.Editor, guard.Against
		if against == 0 {
			against = guard.Revision
		}
	}
	q := fmt.Sprintf(`UPDATE plans SET %s, updated_at=$%d, updated_by=$%d, revision=revision+1
		WHERE id=$1 AND ($%d::bigint=0 OR revision=$%d::bigint) RETURNING revision`, set, n+1, n+2, n+3, n+3)
	var revision int64
	err := d.pool.QueryRow(context.Background(), q, append(append([]any{id}, args...), updated, by, against)...).Scan(&revision)
	if errors.Is(err, pgx.ErrNoRows) {
		if guard == nil {
			return nil // as before: changing a plan that is gone is not an error
		}
		return ErrPlanChanged
	}
	if err != nil || guard == nil {
		return err
	}
	guard.Revision, guard.Against, guard.UpdatedAt, guard.UpdatedBy = revision, revision, updated, by
	return nil
}

// PlanWriter changes a plan on behalf of the person in its row's Editor, and
// only while the plan is still at the revision the row names. Every method
// returns ErrPlanChanged, having changed nothing, when it is not.
type PlanWriter struct {
	d *DB
	p *PlanRow
}

// Writer returns the guarded way to change p (specs/042-plan-sharing.md:538).
func (d *DB) Writer(p *PlanRow) PlanWriter { return PlanWriter{d, p} }

func (w PlanWriter) Teams(teams []byte, updated int64) error {
	return w.d.setPlan(w.p.ID, w.p, updated, `teams=$2`, jsonbArg(teams))
}

// RosterTeams saves a frozen copy of a roster's pods as the plan's team
// structure, and records which roster it came from (label only — not a live
// join, so later edits to the roster don't silently change the plan).
func (w PlanWriter) RosterTeams(rosterID string, teams []byte, updated int64) error {
	return w.d.setPlan(w.p.ID, w.p, updated, `teams=$2, roster_id=$3`, jsonbArg(teams), rosterID)
}

func (w PlanWriter) Initiatives(inits []byte, updated int64) error {
	return w.d.setPlan(w.p.ID, w.p, updated, `initiatives=$2`, jsonbArg(inits))
}

// TeamsAndSites stores an uploaded roster and the sites it carries as one
// change: a refused upload leaves neither behind.
func (w PlanWriter) TeamsAndSites(teams, sites []byte, updated int64) error {
	return w.d.setPlan(w.p.ID, w.p, updated, `teams=$2, sites=$3`, jsonbArg(teams), sites)
}

// Sites persists the plan's site table (spec 003) — read whole into the
// overlap consumers, written whole by the sites editor.
func (w PlanWriter) Sites(sites []byte, updated int64) error {
	return w.d.setPlan(w.p.ID, w.p, updated, `sites=$2`, sites)
}

// Scheduling stores the plan-level scheduling policy (§8's PATCH
// /api/plan/{id}/scheduling). Written whole, like teams and initiatives.
func (w PlanWriter) Scheduling(params []byte, updated int64) error {
	return w.d.setPlan(w.p.ID, w.p, updated, `scheduling=$2`, jsonbArg(params))
}

func (w PlanWriter) Meta(name string, horizon, loss float64, updated int64) error {
	return w.d.setPlan(w.p.ID, w.p, updated, `name=$2, horizon_weeks=$3, capacity_loss=$4`, name, horizon, loss)
}

// StoreDerivedSites keeps the site table worked out from a plan's teams. It is
// not a change a person made, so neither the revision nor the time of the last
// change moves. It is stored only while the plan is still at the revision p
// was read at: a change that landed since is never overwritten by it.
func (d *DB) StoreDerivedSites(p *PlanRow, sites []byte) error {
	_, err := d.pool.Exec(context.Background(),
		`UPDATE plans SET sites=$2 WHERE id=$1 AND revision=$3`, p.ID, sites, p.Revision)
	return err
}

// The functions below write a plan's inputs with no guard and no person: they
// seed plans. A request that changes a plan uses Writer.
func (d *DB) SavePlanTeams(id string, teams []byte, updated int64) error {
	return d.setPlan(id, nil, updated, `teams=$2`, jsonbArg(teams))
}

func (d *DB) SavePlanInitiatives(id string, inits []byte, updated int64) error {
	return d.setPlan(id, nil, updated, `initiatives=$2`, jsonbArg(inits))
}

func (d *DB) SetPlanRosterTeams(id, rosterID string, teams []byte, updated int64) error {
	return d.setPlan(id, nil, updated, `teams=$2, roster_id=$3`, jsonbArg(teams), rosterID)
}

func (d *DB) SavePlanSites(id string, sites []byte, updated int64) error {
	return d.setPlan(id, nil, updated, `sites=$2`, sites)
}

func (d *DB) SavePlanScheduling(id string, params []byte, updated int64) error {
	return d.setPlan(id, nil, updated, `scheduling=$2`, jsonbArg(params))
}

func (d *DB) UpdatePlanMeta(id, name string, horizon, loss float64, updated int64) error {
	return d.setPlan(id, nil, updated, `name=$2, horizon_weeks=$3, capacity_loss=$4`, name, horizon, loss)
}

func (d *DB) DeletePlan(id string) error {
	_, err := d.pool.Exec(context.Background(), `DELETE FROM plans WHERE id=$1`, id)
	return err
}

// jsonbArg passes JSON to a jsonb column as text (pgx would otherwise send raw
// bytes as bytea). nil stays NULL.
func jsonbArg(b []byte) any {
	if b == nil {
		return nil
	}
	return string(b)
}

// BaselineRow is one saved baseline. The blobs are omitted from list queries,
// which is why they are []byte here rather than typed: this layer stores them, it
// does not read inside them.
type BaselineRow struct {
	ID          string `json:"id"`
	PlanID      string `json:"planId"`
	Name        string `json:"name"`
	Active      bool   `json:"active"`
	CreatedAt   int64  `json:"createdAt"`
	CreatedBy   string `json:"createdBy"`
	Fingerprint string `json:"fingerprint"`
	ComparedTo  string `json:"comparedTo,omitempty"`
	Inputs      []byte `json:"-"`
	Schedule    []byte `json:"-"`
}

// SaveBaseline inserts a baseline and settles which one is active, in one
// transaction (FR-031).
//
// The first baseline a plan saves becomes active whatever the caller asked for: a
// plan with baselines and no active one has no answer for "what are actuals
// measured against" (§11 Decision 27).
//
// It also resolves ComparedTo inside the transaction rather than trusting a value
// the handler read beforehand: two saves racing would otherwise both record the
// same superseded baseline, and one of them would be wrong.
//
// Returns whether the row ended up active, because that is not always what the
// caller asked for.
func (d *DB) SaveBaseline(b BaselineRow, makeActive bool) (bool, error) {
	ctx := context.Background()
	tx, err := d.pool.Begin(ctx)
	if err != nil {
		return false, err
	}
	// Discarded on purpose: after a successful Commit this returns ErrTxClosed, so
	// checking it would mean reporting a non-failure on the happy path.
	defer func() { _ = tx.Rollback(ctx) }()

	// Lock the plan row first, not the active baseline: a FOR UPDATE on the active
	// row locks zero rows when the set is empty, so two concurrent first-saves
	// would both read count=0, both choose active, and one would either fail on
	// the partial-unique index or leave compared_to naming nothing. The plan row
	// always exists, so serialising on it is sound either way.
	var locked string
	if err := tx.QueryRow(ctx, `SELECT id FROM plans WHERE id=$1 FOR UPDATE`, b.PlanID).Scan(&locked); err != nil {
		return false, err
	}

	var existing int
	if err := tx.QueryRow(ctx,
		`SELECT count(*) FROM plan_baselines WHERE plan_id=$1`, b.PlanID).Scan(&existing); err != nil {
		return false, err
	}
	active := makeActive || existing == 0

	// The baseline this one supersedes, read under the same transaction and locked,
	// so a concurrent save cannot slip a different active one in between.
	superseded := ""
	err = tx.QueryRow(ctx,
		`SELECT id FROM plan_baselines WHERE plan_id=$1 AND active FOR UPDATE`, b.PlanID).Scan(&superseded)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return false, err
	}

	if active {
		// Clear first: the partial unique index would otherwise reject the insert.
		if _, err := tx.Exec(ctx,
			`UPDATE plan_baselines SET active=false WHERE plan_id=$1 AND active`, b.PlanID); err != nil {
			return false, err
		}
	}
	if _, err := tx.Exec(ctx,
		`INSERT INTO plan_baselines(id,plan_id,name,active,created_at,created_by,fingerprint,compared_to,inputs,schedule)
		 VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10)`,
		b.ID, b.PlanID, b.Name, active, b.CreatedAt, b.CreatedBy, b.Fingerprint, superseded,
		jsonbArg(b.Inputs), jsonbArg(b.Schedule)); err != nil {
		return false, err
	}
	return active, tx.Commit(ctx)
}

// ListBaselines returns baseline metadata newest-first, without the blobs — a
// list view needs the name, who saved it and whether it is active, not 140KB of
// frozen schedule per row.
func (d *DB) ListBaselines(planID string) ([]BaselineRow, error) {
	rows, err := d.pool.Query(context.Background(),
		`SELECT id,plan_id,name,active,created_at,created_by,fingerprint,compared_to
		 FROM plan_baselines WHERE plan_id=$1 ORDER BY created_at DESC, id`, planID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []BaselineRow{}
	for rows.Next() {
		var b BaselineRow
		if err := rows.Scan(&b.ID, &b.PlanID, &b.Name, &b.Active, &b.CreatedAt,
			&b.CreatedBy, &b.Fingerprint, &b.ComparedTo); err != nil {
			return nil, err
		}
		out = append(out, b)
	}
	return out, rows.Err()
}

// GetBaseline returns one baseline with its blobs, or nil when it does not belong
// to this plan — scoped by plan_id so a baseline id from another plan cannot be
// read by guessing it.
func (d *DB) GetBaseline(planID, id string) (*BaselineRow, error) {
	var b BaselineRow
	err := d.pool.QueryRow(context.Background(),
		`SELECT id,plan_id,name,active,created_at,created_by,fingerprint,compared_to,inputs,schedule
		 FROM plan_baselines WHERE plan_id=$1 AND id=$2`, planID, id).
		Scan(&b.ID, &b.PlanID, &b.Name, &b.Active, &b.CreatedAt, &b.CreatedBy,
			&b.Fingerprint, &b.ComparedTo, &b.Inputs, &b.Schedule)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &b, nil
}

// ActiveBaseline returns the plan's active baseline, or nil when it has none.
func (d *DB) ActiveBaseline(planID string) (*BaselineRow, error) {
	var id string
	err := d.pool.QueryRow(context.Background(),
		`SELECT id FROM plan_baselines WHERE plan_id=$1 AND active`, planID).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return d.GetBaseline(planID, id)
}

// SetBaselineActive moves the active flag, in one transaction so the partial
// unique index never sees two. Returns false when the baseline is not this plan's.
func (d *DB) SetBaselineActive(planID, id string) (bool, error) {
	ctx := context.Background()
	tx, err := d.pool.Begin(ctx)
	if err != nil {
		return false, err
	}
	defer func() { _ = tx.Rollback(ctx) }() // ErrTxClosed after Commit; not a failure
	var locked string
	if err := tx.QueryRow(ctx, `SELECT id FROM plans WHERE id=$1 FOR UPDATE`, planID).Scan(&locked); err != nil {
		return false, err
	}
	if _, err := tx.Exec(ctx,
		`UPDATE plan_baselines SET active=false WHERE plan_id=$1 AND active`, planID); err != nil {
		return false, err
	}
	tag, err := tx.Exec(ctx,
		`UPDATE plan_baselines SET active=true WHERE plan_id=$1 AND id=$2`, planID, id)
	if err != nil {
		return false, err
	}
	if tag.RowsAffected() == 0 {
		return false, nil // rolled back by the deferred Rollback
	}
	return true, tx.Commit(ctx)
}

// DeleteBaseline removes one baseline row, scoped by plan. Deleting the active
// baseline leaves the plan with none — an honest state the chip reports (spec
// 015 Q1 default). Baselines are otherwise immutable; deletion is the one way
// a mistaken save leaves the history.
func (d *DB) DeleteBaseline(planID, id string) (bool, error) {
	ctx := context.Background()
	tx, err := d.pool.Begin(ctx)
	if err != nil {
		return false, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	var locked string
	if err := tx.QueryRow(ctx, `SELECT id FROM plans WHERE id=$1 FOR UPDATE`, planID).Scan(&locked); err != nil {
		return false, err
	}
	tag, err := tx.Exec(ctx,
		`DELETE FROM plan_baselines WHERE plan_id=$1 AND id=$2`, planID, id)
	if err != nil {
		return false, err
	}
	return tag.RowsAffected() > 0, tx.Commit(ctx)
}

// RenameBaseline changes only the name. Everything else about a saved baseline is
// immutable (FR-030), which is why there is no general update.
func (d *DB) RenameBaseline(planID, id, name string) (bool, error) {
	ctx := context.Background()
	tx, err := d.pool.Begin(ctx)
	if err != nil {
		return false, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	var locked string
	if err := tx.QueryRow(ctx, `SELECT id FROM plans WHERE id=$1 FOR UPDATE`, planID).Scan(&locked); err != nil {
		return false, err
	}
	tag, err := tx.Exec(ctx,
		`UPDATE plan_baselines SET name=$3 WHERE plan_id=$1 AND id=$2`, planID, id, name)
	if err != nil {
		return false, err
	}
	return tag.RowsAffected() > 0, tx.Commit(ctx)
}
