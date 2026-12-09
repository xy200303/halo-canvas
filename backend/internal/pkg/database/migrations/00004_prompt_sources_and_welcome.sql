-- +goose Up
-- Backend-managed external prompt sources & configurable new-user welcome credits

CREATE TABLE IF NOT EXISTS prompt_sources (
    id              UUID PRIMARY KEY,
    name            VARCHAR(128) NOT NULL,
    url             TEXT NOT NULL,
    homepage        TEXT NOT NULL DEFAULT '',
    category        VARCHAR(64) NOT NULL DEFAULT 'community',
    is_enabled      BOOLEAN NOT NULL DEFAULT TRUE,
    is_builtin      BOOLEAN NOT NULL DEFAULT FALSE,
    cached_count    INTEGER NOT NULL DEFAULT 0,
    last_synced_at  TIMESTAMPTZ,
    last_error      TEXT NOT NULL DEFAULT '',
    created_at      TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_prompt_sources_enabled ON prompt_sources (is_enabled, created_at DESC);

INSERT INTO sys_configs (key, value_text, description, updated_at)
VALUES ('new_user_welcome_credits', '50', 'Welcome grant credits automatically issued upon new phone registration', NOW())
ON CONFLICT (key) DO NOTHING;

-- +goose Down
DELETE FROM sys_configs WHERE key = 'new_user_welcome_credits';
DROP INDEX IF EXISTS idx_prompt_sources_enabled;
DROP TABLE IF EXISTS prompt_sources;
