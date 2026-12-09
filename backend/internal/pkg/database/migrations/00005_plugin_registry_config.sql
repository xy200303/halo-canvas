-- +goose Up
-- Backend-managed desktop plugin marketplace registry URL (index.json)

INSERT INTO sys_configs (key, value_text, description, updated_at)
VALUES (
    'plugin_registry_url',
    'https://raw.githubusercontent.com/basketikun/infinite-canvas/plugins-dist-v1/index.json',
    'Upstream plugin marketplace index.json URL served to desktop clients (empty disables online market)',
    NOW()
)
ON CONFLICT (key) DO NOTHING;

-- +goose Down
DELETE FROM sys_configs WHERE key = 'plugin_registry_url';
