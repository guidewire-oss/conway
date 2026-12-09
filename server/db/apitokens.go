package db

import (
	"context"
	"errors"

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

const apiTokenColumns = `id,owner,name,prefix,hash,created_at,expires_at,last_used_at,revoked_at,revoked_by`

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

// CreateAPIToken stores a new token and returns its id.
func (d *DB) CreateAPIToken(t APITokenRow) (int64, error) {
	var id int64
	err := d.pool.QueryRow(context.Background(),
		`INSERT INTO api_tokens(owner,name,prefix,hash,created_at,expires_at) VALUES($1,$2,$3,$4,$5,$6) RETURNING id`,
		t.Owner, t.Name, t.Prefix, t.Hash, t.CreatedAt, t.ExpiresAt).Scan(&id)
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23505" && pgErr.ConstraintName == "api_tokens_live_name" {
		return 0, ErrAPITokenName
	}
	return id, err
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

// CountLiveAPITokens counts an owner's tokens that are neither revoked nor expired.
func (d *DB) CountLiveAPITokens(owner string, now int64) (int, error) {
	var n int
	err := d.pool.QueryRow(context.Background(),
		`SELECT count(*) FROM api_tokens WHERE owner=$1 AND revoked_at=0 AND expires_at>$2`, owner, now).Scan(&n)
	return n, err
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
