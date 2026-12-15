-- +goose Up
-- Standard Casbin `casbin_rule` table powered by official `casbin/v3` + `gorm-adapter/v3` (with AutoMigrate disabled):
-- 1. `users` stores pure account identity only (drops `role_code`);
-- 2. `sys_roles` stores pure role display metadata only (drops `permissions` JSONB);
-- 3. `casbin_rule` is the sole authoritative store for `p` (role -> permission) and `g` (user -> role / role inheritance) rules.

CREATE TABLE IF NOT EXISTS casbin_rule (
    id    BIGSERIAL PRIMARY KEY,
    ptype VARCHAR(100) NOT NULL DEFAULT '',
    v0    VARCHAR(100) NOT NULL DEFAULT '',
    v1    VARCHAR(100) NOT NULL DEFAULT '',
    v2    VARCHAR(100) NOT NULL DEFAULT '',
    v3    VARCHAR(100) NOT NULL DEFAULT '',
    v4    VARCHAR(100) NOT NULL DEFAULT '',
    v5    VARCHAR(100) NOT NULL DEFAULT ''
);

CREATE UNIQUE INDEX IF NOT EXISTS idx_casbin_rule
    ON casbin_rule(ptype, v0, v1, v2, v3, v4, v5);

-- Backfill `p` rules (role -> permission) from `sys_roles.permissions`
INSERT INTO casbin_rule (ptype, v0, v1, v2, v3, v4, v5)
SELECT 'p',
       'role:' || r.code,
       perm_elem,
       'exec',
       '', '', ''
FROM sys_roles r,
     jsonb_array_elements_text(r.permissions) AS perm_elem
WHERE perm_elem <> ''
ON CONFLICT (ptype, v0, v1, v2, v3, v4, v5) DO NOTHING;

-- Backfill `g` rules (user phone -> role) from `users.role_code`
INSERT INTO casbin_rule (ptype, v0, v1, v2, v3, v4, v5)
SELECT 'g',
       u.phone,
       'role:' || CASE
           WHEN u.role_code = 'super_admin' THEN 'admin'
           WHEN u.role_code = '' OR u.role_code IS NULL THEN 'user'
           ELSE u.role_code
       END,
       '', '', '', ''
FROM users u
ON CONFLICT (ptype, v0, v1, v2, v3, v4, v5) DO NOTHING;

ALTER TABLE sys_roles DROP COLUMN IF EXISTS permissions;
DROP INDEX IF EXISTS idx_users_role_code;
ALTER TABLE users DROP COLUMN IF EXISTS role_code;

-- +goose Down
ALTER TABLE users
    ADD COLUMN IF NOT EXISTS role_code VARCHAR(32) NOT NULL DEFAULT 'user';

UPDATE users u
SET role_code = REPLACE(cr.v1, 'role:', '')
FROM casbin_rule cr
WHERE cr.ptype = 'g'
  AND cr.v0 = u.phone
  AND cr.v1 LIKE 'role:%';

CREATE INDEX IF NOT EXISTS idx_users_role_code ON users(role_code);

ALTER TABLE sys_roles
    ADD COLUMN IF NOT EXISTS permissions JSONB NOT NULL DEFAULT '[]'::jsonb;

UPDATE sys_roles r
SET permissions = COALESCE(
    (SELECT jsonb_agg(cr.v1 ORDER BY cr.v1)
     FROM casbin_rule cr
     WHERE cr.ptype = 'p' AND cr.v0 = 'role:' || r.code AND cr.v1 <> ''),
    '[]'::jsonb
);

DROP TABLE IF EXISTS casbin_rule;
