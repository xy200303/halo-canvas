-- +goose Up
-- Casbin RBAC 角色与权限表（严格仅管控角色与功能/后台权限，与 plans/subscriptions 会员商业权益完全解耦）
CREATE TABLE sys_roles (
    code        VARCHAR(32) PRIMARY KEY,
    name        VARCHAR(64) NOT NULL,
    description TEXT NOT NULL DEFAULT '',
    is_builtin  BOOLEAN NOT NULL DEFAULT FALSE,
    status      VARCHAR(16) NOT NULL DEFAULT 'active',
    created_at  TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at  TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE sys_role_perms (
    role_code  VARCHAR(32) NOT NULL REFERENCES sys_roles(code) ON DELETE CASCADE,
    perm_code  VARCHAR(64) NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY (role_code, perm_code)
);

CREATE TABLE sys_user_roles (
    user_phone VARCHAR(32) NOT NULL,
    role_code  VARCHAR(32) NOT NULL REFERENCES sys_roles(code) ON DELETE CASCADE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY (user_phone, role_code)
);
CREATE INDEX idx_sys_user_roles_role ON sys_user_roles(role_code);

-- +goose Down
DROP TABLE IF EXISTS sys_user_roles;
DROP TABLE IF EXISTS sys_role_perms;
DROP TABLE IF EXISTS sys_roles;
