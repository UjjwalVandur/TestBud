-- +goose Up
-- API keys move out of users into their own table and are stored only as
-- SHA-256 hashes. Users can hold several keys and revoke them individually.

CREATE TABLE api_keys (
    id           uuid                     NOT NULL PRIMARY KEY,
    user_id      uuid                     NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    name         text                     NOT NULL,
    prefix       character varying(16)    NOT NULL,
    key_hash     character(64)            NOT NULL,
    created_at   timestamp with time zone NOT NULL DEFAULT now(),
    last_used_at timestamp with time zone,
    revoked_at   timestamp with time zone
);
CREATE UNIQUE INDEX idx_api_keys_key_hash ON api_keys (key_hash);
CREATE INDEX idx_api_keys_user_id ON api_keys (user_id);

-- Carry existing plaintext keys over as hashes so existing CLI users keep working.
-- The publicly documented demo key is deliberately NOT carried over: earlier
-- deploys seeded it into every environment, including production. The dev
-- seed (cmd/seed) recreates it locally.
INSERT INTO api_keys (id, user_id, name, prefix, key_hash, created_at)
SELECT gen_random_uuid(), id, 'Legacy key', left(api_key, 8),
       encode(sha256(convert_to(api_key, 'UTF8')), 'hex'), created_at
FROM users
WHERE api_key <> '' AND api_key <> 'testbud-demo-key-2026';

DROP INDEX IF EXISTS idx_users_api_key;
ALTER TABLE users DROP COLUMN api_key;

-- +goose Down
-- Plaintext keys cannot be recovered from hashes; users must create new keys.
ALTER TABLE users ADD COLUMN api_key text;
UPDATE users SET api_key = 'revoked_' || id::text;
ALTER TABLE users ALTER COLUMN api_key SET NOT NULL;
CREATE UNIQUE INDEX idx_users_api_key ON users (api_key);
DROP TABLE IF EXISTS api_keys;
