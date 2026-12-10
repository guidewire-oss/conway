package db

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
)

// Plan comments (specs/042-plan-sharing.md:373). A comment is one message on
// a plan or on one of its initiatives. Writing one never touches the plan's
// own row, so the plan's inputs, history and versions stay as they were.

// CommentRow is one comment.
type CommentRow struct {
	ID int64 `json:"id"`
	// Initiative is the initiative's name when the comment was written; empty
	// for a comment on the plan as a whole.
	Initiative string `json:"initiative,omitempty"`
	Author     string `json:"author"`
	CreatedAt  int64  `json:"createdAt"`
	EditedAt   int64  `json:"editedAt,omitempty"`
	Body       string `json:"body"`
	ResolvedBy string `json:"resolvedBy,omitempty"`
	ResolvedAt int64  `json:"resolvedAt,omitempty"`
}

// ErrCommentLimit means the plan already holds the most comments it may.
var ErrCommentLimit = errors.New("the plan holds the most comments it can")

// ErrCommentPlanGone means the plan was deleted while a comment was written.
var ErrCommentPlanGone = errors.New("the plan no longer exists")

// ErrCommentInitiativeGone reports that the plan, as stored when the comment
// was about to be added, has no initiative of the name the comment is on.
var ErrCommentInitiativeGone = errors.New("the plan has no initiative of that name")

const commentColumns = `id, initiative, author, created_at, edited_at, body, resolved_by, resolved_at`

func scanComment(row pgx.Row) (*CommentRow, error) {
	var c CommentRow
	err := row.Scan(&c.ID, &c.Initiative, &c.Author, &c.CreatedAt, &c.EditedAt, &c.Body, &c.ResolvedBy, &c.ResolvedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &c, nil
}

// ListComments returns a plan's comments, oldest first.
func (d *DB) ListComments(planID string) ([]CommentRow, error) {
	rows, err := d.pool.Query(context.Background(),
		`SELECT `+commentColumns+` FROM plan_comments WHERE plan_id=$1 ORDER BY id`, planID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []CommentRow{}
	for rows.Next() {
		var c CommentRow
		if err := rows.Scan(&c.ID, &c.Initiative, &c.Author, &c.CreatedAt, &c.EditedAt, &c.Body, &c.ResolvedBy, &c.ResolvedAt); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// PlanComment returns one comment of a plan, or nil when the plan has none
// with that id.
func (d *DB) PlanComment(planID string, id int64) (*CommentRow, error) {
	return scanComment(d.pool.QueryRow(context.Background(),
		`SELECT `+commentColumns+` FROM plan_comments WHERE plan_id=$1 AND id=$2`, planID, id))
}

// AddComment stores a comment. The plan's row is locked while the comments
// are counted, so two people writing at the limit cannot both get in; the
// lock changes nothing on the plan.
func (d *DB) AddComment(planID, initiative, author, body string, at int64, limit int) (*CommentRow, error) {
	ctx := context.Background()
	tx, err := d.pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	// The plan's row is locked, so the initiative is checked against the plan
	// as it is stored now, not as the request first read it: a rename or
	// removal that landed in between is seen here.
	var named bool
	if err := tx.QueryRow(ctx, `SELECT $2='' OR EXISTS(
		SELECT 1 FROM jsonb_array_elements(CASE WHEN jsonb_typeof(initiatives)='array' THEN initiatives ELSE '[]'::jsonb END) AS i
		WHERE i->>'name'=$2) FROM plans WHERE id=$1 FOR UPDATE`, planID, initiative).Scan(&named); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrCommentPlanGone
		}
		return nil, err
	}
	if !named {
		return nil, ErrCommentInitiativeGone
	}
	var held int
	if err := tx.QueryRow(ctx, `SELECT COUNT(*) FROM plan_comments WHERE plan_id=$1`, planID).Scan(&held); err != nil {
		return nil, err
	}
	if held >= limit {
		return nil, ErrCommentLimit
	}
	c, err := scanComment(tx.QueryRow(ctx,
		`INSERT INTO plan_comments(plan_id, initiative, author, created_at, body) VALUES($1,$2,$3,$4,$5) RETURNING `+commentColumns,
		planID, initiative, author, at, body))
	if err != nil {
		return nil, err
	}
	return c, tx.Commit(ctx)
}

// SetCommentBody replaces a comment's text and marks it as edited. It returns
// nil when the plan has no such comment.
func (d *DB) SetCommentBody(planID string, id int64, body string, at int64) (*CommentRow, error) {
	return scanComment(d.pool.QueryRow(context.Background(),
		`UPDATE plan_comments SET body=$3, edited_at=$4 WHERE plan_id=$1 AND id=$2 RETURNING `+commentColumns, planID, id, body, at))
}

// SetCommentResolved resolves or reopens a comment. Resolving one that is
// already resolved keeps who resolved it first. It returns nil when the plan
// has no such comment.
func (d *DB) SetCommentResolved(planID string, id int64, resolved bool, by string, at int64) (*CommentRow, error) {
	if !resolved {
		return scanComment(d.pool.QueryRow(context.Background(),
			`UPDATE plan_comments SET resolved_by='', resolved_at=0 WHERE plan_id=$1 AND id=$2 RETURNING `+commentColumns, planID, id))
	}
	return scanComment(d.pool.QueryRow(context.Background(),
		`UPDATE plan_comments
		    SET resolved_by = CASE WHEN resolved_at=0 THEN $3 ELSE resolved_by END,
		        resolved_at = CASE WHEN resolved_at=0 THEN $4 ELSE resolved_at END
		  WHERE plan_id=$1 AND id=$2 RETURNING `+commentColumns, planID, id, by, at))
}

// DeleteComment removes a comment and reports whether there was one.
func (d *DB) DeleteComment(planID string, id int64) (bool, error) {
	tag, err := d.pool.Exec(context.Background(), `DELETE FROM plan_comments WHERE plan_id=$1 AND id=$2`, planID, id)
	return tag.RowsAffected() > 0, err
}
