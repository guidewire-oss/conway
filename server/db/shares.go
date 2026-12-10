package db

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
)

// Plan sharing (specs/042-plan-sharing.md:358). A share is a row; the plan's
// owner is not one. Names are matched without regard to letter case, because
// a person signs in with one spelling and is typed into a dialog with another.

// Share roles, lowest first. A link share's role is the plan's link role.
const (
	RoleView    = "view"
	RoleComment = "comment"
	RoleEdit    = "edit"
	LinkNone    = "none"
	ViaNamed    = "named"
	ViaLink     = "link"
)

// RoleRank orders share roles: a higher rank includes every lower one. It is
// the one ordering; the server's planRank adds the owner above it.
func RoleRank(role string) int {
	switch role {
	case RoleEdit:
		return 3
	case RoleComment:
		return 2
	case RoleView:
		return 1
	}
	return 0
}

// HigherRole is the higher of a role given by name and a plan's general
// access, which is what a person has (specs/042-plan-sharing.md:390). The
// plan list and an opened plan both use it, so they agree.
func HigherRole(named, link string) string {
	if RoleRank(link) > RoleRank(named) {
		return link
	}
	return named
}

// ShareRow is one person's access to one plan.
type ShareRow struct {
	Person    string `json:"person"`
	Role      string `json:"role"`
	Via       string `json:"via"`
	GrantedBy string `json:"grantedBy"`
	GrantedAt int64  `json:"grantedAt"`
}

// AccessEvent is one change to who can open a plan.
type AccessEvent struct {
	At     int64  `json:"at"`
	Actor  string `json:"actor"`
	Action string `json:"action"`
	Person string `json:"person,omitempty"`
	Role   string `json:"role,omitempty"`
}

// ErrShareLimit means the plan already holds the most named people it may.
var ErrShareLimit = errors.New("the plan is shared with the most people it can be")

// ErrSharePlanGone means the plan was deleted while it was being shared.
var ErrSharePlanGone = errors.New("the plan no longer exists")

// PlanShare returns a person's share of a plan with the role that applies
// now, or nil when they have none. A link share with general access off is
// no access.
func (d *DB) PlanShare(planID, person string) (*ShareRow, error) {
	var s ShareRow
	var linkRole string
	err := d.pool.QueryRow(context.Background(),
		`SELECT s.person, s.role, s.via, s.granted_by, s.granted_at, p.link_role
		   FROM plan_shares s JOIN plans p ON p.id = s.plan_id
		  WHERE s.plan_id=$1 AND lower(s.person)=lower($2)`, planID, person).
		Scan(&s.Person, &s.Role, &s.Via, &s.GrantedBy, &s.GrantedAt, &linkRole)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if s.Via == ViaLink {
		if linkRole == LinkNone {
			return nil, nil
		}
		s.Role = linkRole
	}
	return &s, nil
}

// ListShares returns everyone a plan is shared with, named people first, each
// with the role that applies now. People who came by link are left out while
// general access is off.
func (d *DB) ListShares(planID string) ([]ShareRow, error) {
	rows, err := d.pool.Query(context.Background(),
		`SELECT s.person, CASE WHEN s.via='link' THEN p.link_role ELSE s.role END, s.via, s.granted_by, s.granted_at
		   FROM plan_shares s JOIN plans p ON p.id = s.plan_id
		  WHERE s.plan_id=$1 AND (s.via='named' OR p.link_role<>'none')
		  ORDER BY s.via DESC, lower(s.person)`, planID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []ShareRow{}
	for rows.Next() {
		var s ShareRow
		if err := rows.Scan(&s.Person, &s.Role, &s.Via, &s.GrantedBy, &s.GrantedAt); err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return out, rows.Err()
}

// PutShare shares a plan with a named person or changes their role, and
// records it. It reports whether the person is newly named. The count and the
// insert happen under a lock on the plan, so two requests cannot both pass
// the limit (spec 042 NFR-004).
func (d *DB) PutShare(planID, person, role, by string, at int64, limit int) (bool, error) {
	ctx := context.Background()
	tx, err := d.pool.Begin(ctx)
	if err != nil {
		return false, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	var id string
	if err := tx.QueryRow(ctx, `SELECT id FROM plans WHERE id=$1 FOR UPDATE`, planID).Scan(&id); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return false, ErrSharePlanGone
		}
		return false, err
	}
	var via, oldRole string
	err = tx.QueryRow(ctx, `SELECT via, role FROM plan_shares WHERE plan_id=$1 AND lower(person)=lower($2)`, planID, person).Scan(&via, &oldRole)
	exists := err == nil
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return false, err
	}
	if exists && via == ViaNamed {
		if oldRole == role {
			return false, tx.Commit(ctx)
		}
		if _, err := tx.Exec(ctx, `UPDATE plan_shares SET role=$3, granted_by=$4, granted_at=$5 WHERE plan_id=$1 AND lower(person)=lower($2)`, planID, person, role, by, at); err != nil {
			return false, err
		}
		if err := accessEvent(ctx, tx, planID, at, by, "role_changed", person, role); err != nil {
			return false, err
		}
		return false, tx.Commit(ctx)
	}
	var named int
	if err := tx.QueryRow(ctx, `SELECT COUNT(*) FROM plan_shares WHERE plan_id=$1 AND via='named'`, planID).Scan(&named); err != nil {
		return false, err
	}
	if named >= limit {
		return false, ErrShareLimit
	}
	if exists { // came by link before; now named
		_, err = tx.Exec(ctx, `UPDATE plan_shares SET role=$3, via='named', granted_by=$4, granted_at=$5 WHERE plan_id=$1 AND lower(person)=lower($2)`, planID, person, role, by, at)
	} else {
		_, err = tx.Exec(ctx, `INSERT INTO plan_shares(plan_id,person,role,via,granted_by,granted_at) VALUES($1,$2,$3,'named',$4,$5)`, planID, person, role, by, at)
	}
	if err != nil {
		return false, err
	}
	if err := accessEvent(ctx, tx, planID, at, by, "shared", person, role); err != nil {
		return false, err
	}
	return true, tx.Commit(ctx)
}

// DeleteShare removes a person's access and records it. It reports whether
// there was a share to remove.
func (d *DB) DeleteShare(planID, person, by string, at int64) (bool, error) {
	ctx := context.Background()
	tx, err := d.pool.Begin(ctx)
	if err != nil {
		return false, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	// The plan's row is locked first, as every other change to its access
	// does, so a removal and a role change for the same person take turns.
	var id string
	if err := tx.QueryRow(ctx, `SELECT id FROM plans WHERE id=$1 FOR UPDATE`, planID).Scan(&id); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return false, nil
		}
		return false, err
	}
	var stored string
	err = tx.QueryRow(ctx, `DELETE FROM plan_shares WHERE plan_id=$1 AND lower(person)=lower($2) RETURNING person`, planID, person).Scan(&stored)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if err := accessEvent(ctx, tx, planID, at, by, "removed", stored, ""); err != nil {
		return false, err
	}
	return true, tx.Commit(ctx)
}

// SetPlanLinkRole sets general access and records it. Turning it off forgets
// the people who came in by link, so turning it on again starts empty.
func (d *DB) SetPlanLinkRole(planID, role, by string, at int64) error {
	ctx := context.Background()
	tx, err := d.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	var old string
	if err := tx.QueryRow(ctx, `SELECT link_role FROM plans WHERE id=$1 FOR UPDATE`, planID).Scan(&old); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrSharePlanGone
		}
		return err
	}
	if old == role {
		return tx.Commit(ctx)
	}
	if _, err := tx.Exec(ctx, `UPDATE plans SET link_role=$2 WHERE id=$1`, planID, role); err != nil {
		return err
	}
	if role == LinkNone {
		if _, err := tx.Exec(ctx, `DELETE FROM plan_shares WHERE plan_id=$1 AND via='link'`, planID); err != nil {
			return err
		}
	}
	if err := accessEvent(ctx, tx, planID, at, by, "link_changed", "", role); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// NoteLinkVisit remembers a person who opened a plan through general access,
// so the plan stays in their shared list. A person already listed is left as
// they are.
//
// The plan's row is locked while general access is read, so a visit cannot
// be recorded after general access was turned off and its visitors forgotten.
// The lock is shared: visits do not wait for each other.
func (d *DB) NoteLinkVisit(planID, person string, at int64) error {
	ctx := context.Background()
	tx, err := d.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	var link string
	if err := tx.QueryRow(ctx, `SELECT link_role FROM plans WHERE id=$1 FOR SHARE`, planID).Scan(&link); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		return err
	}
	if link == LinkNone || link == "" {
		return nil
	}
	if _, err := tx.Exec(ctx,
		`INSERT INTO plan_shares(plan_id,person,role,via,granted_by,granted_at) VALUES($1,$2,'view','link','',$3)
		 ON CONFLICT DO NOTHING`, planID, person, at); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// ListAccessEvents returns a plan's access changes, newest first.
func (d *DB) ListAccessEvents(planID string, limit int) ([]AccessEvent, error) {
	rows, err := d.pool.Query(context.Background(),
		`SELECT at, actor, action, person, role FROM plan_access_events WHERE plan_id=$1 ORDER BY id DESC LIMIT $2`, planID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []AccessEvent{}
	for rows.Next() {
		var e AccessEvent
		if err := rows.Scan(&e.At, &e.Actor, &e.Action, &e.Person, &e.Role); err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

func accessEvent(ctx context.Context, tx pgx.Tx, planID string, at int64, actor, action, person, role string) error {
	_, err := tx.Exec(ctx, `INSERT INTO plan_access_events(plan_id,at,actor,action,person,role) VALUES($1,$2,$3,$4,$5,$6)`, planID, at, actor, action, person, role)
	return err
}
