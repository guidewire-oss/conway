package db

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

// APITokenRow is one access token (specs/037-api-access-tokens.md:137). Hash is
// the SHA-256 of the token; the token itself is never stored.
type APITokenRow struct {
	ID         int64  `json:"id"`
	Owner      string `json:"owner,omitempty"`
	Name       string `json:"name"`
	Prefix     string `json:"prefix"`
	Hash       []byte `json:"-"`
	CreatedAt  int64  `json:"createdAt"`
	ExpiresAt  int64  `json:"expiresAt"`
	LastUsedAt int64  `json:"lastUsedAt"`
	RevokedAt  int64  `json:"-"`
	RevokedBy  string `json:"-"`
}

// ErrAPITokenName means the owner already has a live token with that name.
var ErrAPITokenName = errors.New("a token with that name already exists")

// ErrAPITokenLimit means the owner already holds the most live tokens allowed.
var ErrAPITokenLimit = errors.New("the owner holds the most live tokens allowed")

// #nosec G101 -- a list of column names, not a credential.
const apiTokenColumns = `id,owner,name,prefix,hash,created_at,expires_at,last_used_at,revoked_at,revoked_by` //nolint:gosec // G101: column names

func scanAPIToken(row pgx.Row) (*APITokenRow, error) {
	var t APITokenRow
	err := row.Scan(&t.ID, &t.Owner, &t.Name, &t.Prefix, &t.Hash, &t.CreatedAt, &t.ExpiresAt, &t.LastUsedAt, &t.RevokedAt, &t.RevokedBy)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &t, nil
}

// CreateAPIToken stores a token for its owner unless that would leave the
// owner with more than maxLive live tokens. The count and the insert run in
// one transaction behind a per-owner lock, so concurrent requests cannot both
// pass the count. Expired tokens are retired first: they no longer work, so
// they neither count nor keep their names.
func (d *DB) CreateAPIToken(t APITokenRow, maxLive int) (int64, error) {
	ctx := context.Background()
	tx, err := d.pool.Begin(ctx)
	if err != nil {
		return 0, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended('api_tokens:' || $1, 0))`, t.Owner); err != nil {
		return 0, err
	}
	// Read the clock after the lock: a request that waited for it must not
	// judge expiry by the time it arrived.
	now := time.Now().Unix()
	if _, err := tx.Exec(ctx,
		`UPDATE api_tokens SET revoked_at=$2, revoked_by='expired' WHERE owner=$1 AND revoked_at=0 AND expires_at<=$2`,
		t.Owner, now); err != nil {
		return 0, err
	}
	var live int
	if err := tx.QueryRow(ctx, `SELECT count(*) FROM api_tokens WHERE owner=$1 AND revoked_at=0`, t.Owner).Scan(&live); err != nil {
		return 0, err
	}
	if live >= maxLive {
		return 0, ErrAPITokenLimit
	}
	var id int64
	err = tx.QueryRow(ctx,
		`INSERT INTO api_tokens(owner,name,prefix,hash,created_at,expires_at) VALUES($1,$2,$3,$4,$5,$6) RETURNING id`,
		t.Owner, t.Name, t.Prefix, t.Hash, t.CreatedAt, t.ExpiresAt).Scan(&id)
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23505" && pgErr.ConstraintName == "api_tokens_live_name" {
		return 0, ErrAPITokenName
	}
	if err != nil {
		return 0, err
	}
	return id, tx.Commit(ctx)
}

// DeleteAPITokens removes every token row of one owner. Tests use it to
// leave the database as they found it; the product only ever revokes.
func (d *DB) DeleteAPITokens(owner string) error {
	_, err := d.pool.Exec(context.Background(), `DELETE FROM api_tokens WHERE owner=$1`, owner)
	return err
}

// ListAPITokens returns the tokens that have not been revoked, newest first.
// An empty owner lists every person's.
func (d *DB) ListAPITokens(owner string) ([]APITokenRow, error) {
	rows, err := d.pool.Query(context.Background(),
		`SELECT `+apiTokenColumns+` FROM api_tokens
		 WHERE revoked_at=0 AND ($1='' OR owner=$1) ORDER BY created_at DESC, id DESC`, owner)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []APITokenRow{}
	for rows.Next() {
		t, err := scanAPIToken(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *t)
	}
	return out, rows.Err()
}

// GetAPIToken returns a token by id, or nil.
func (d *DB) GetAPIToken(id int64) (*APITokenRow, error) {
	return scanAPIToken(d.pool.QueryRow(context.Background(), `SELECT `+apiTokenColumns+` FROM api_tokens WHERE id=$1`, id))
}

// FindAPITokenByHash returns the token with that hash, or nil. The lookup is
// by the unique hash index, so it never compares secrets in application code.
func (d *DB) FindAPITokenByHash(hash []byte) (*APITokenRow, error) {
	return scanAPIToken(d.pool.QueryRow(context.Background(), `SELECT `+apiTokenColumns+` FROM api_tokens WHERE hash=$1`, hash))
}

// RevokeAPIToken marks a live token revoked. It reports whether a row changed.
func (d *DB) RevokeAPIToken(id int64, by string, now int64) (bool, error) {
	tag, err := d.pool.Exec(context.Background(),
		`UPDATE api_tokens SET revoked_at=$2, revoked_by=$3 WHERE id=$1 AND revoked_at=0`, id, now, by)
	return tag.RowsAffected() == 1, err
}

// TouchAPIToken records a use, at most once a minute per token (spec 037 FR-010).
func (d *DB) TouchAPIToken(id, now int64) error {
	_, err := d.pool.Exec(context.Background(),
		`UPDATE api_tokens SET last_used_at=$2 WHERE id=$1 AND last_used_at<=$2-60`, id, now)
	return err
}
