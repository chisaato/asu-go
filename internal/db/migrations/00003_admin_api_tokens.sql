-- +goose Up
CREATE TABLE admin_api_tokens (
    id TEXT PRIMARY KEY NOT NULL,
    user_id TEXT NOT NULL REFERENCES admin_users(id) ON DELETE CASCADE,
    name TEXT NOT NULL,
    token_hash TEXT NOT NULL UNIQUE,
    token_prefix TEXT NOT NULL,
    created_at TEXT NOT NULL,
    last_used_at TEXT,
    expires_at TEXT,
    revoked_at TEXT
);
CREATE INDEX admin_api_tokens_user_id ON admin_api_tokens(user_id);
CREATE INDEX admin_api_tokens_token_hash ON admin_api_tokens(token_hash);

-- +goose Down
DROP TABLE admin_api_tokens;
