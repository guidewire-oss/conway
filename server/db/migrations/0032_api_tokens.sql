-- +goose Up
-- specs/037-api-access-tokens.md:137 — access tokens for programs. Only the
-- SHA-256 of a token is stored; the token itself is shown once and never kept.
CREATE TABLE api_tokens (
 id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
 owner text NOT NULL,
 name text NOT NULL,
 prefix text NOT NULL,
 hash bytea NOT NULL UNIQUE,
 created_at bigint NOT NULL,
 expires_at bigint NOT NULL,
 last_used_at bigint NOT NULL DEFAULT 0,
 revoked_at bigint NOT NULL DEFAULT 0,
 revoked_by text NOT NULL DEFAULT ''
);

-- A name identifies one live token per person; a revoked name can be reused.
CREATE UNIQUE INDEX api_tokens_live_name ON api_tokens(owner, name) WHERE revoked_at = 0;
CREATE INDEX api_tokens_owner ON api_tokens(owner);

-- +goose Down
DROP TABLE api_tokens;
