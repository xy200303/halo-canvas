-- +goose Up
-- Backend-managed desktop help documentation URL (empty hides the docs button in client topbar/canvas)

INSERT INTO sys_configs (key, value_text, description, updated_at)
VALUES (
    'docs_url',
    '',
    'Help documentation URL shown in desktop client toolbar (empty hides the docs action)',
    NOW()
)
ON CONFLICT (key) DO NOTHING;

-- +goose Down
DELETE FROM sys_configs WHERE key = 'docs_url';
