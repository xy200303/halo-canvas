-- +goose Up
-- Comprehensive Schema Streamlining:
-- 1. Drop zero-reference zombie tables (`background_jobs`, `device_rebind_logs`);
-- 2. Unify `users` + `admin_users` + `sys_user_roles` -> single `users` table (`role_code`), and fold `sys_role_perms` -> `sys_roles.permissions` JSONB;
-- 3. Remove legacy dual-PK / unused columns on `subscriptions`, `redeem_codes`, `invoice_requests`, `plans`, and `model_catalog`;
-- 4. Slim `generation_tasks` (replace dead JSONB blobs with explicit `call_mode`, `prompt_preview`, `media_url`, `aux_lookup_id`);
-- 5. Purge dead `sys_configs` keys and add permanent `'community'` scene to `upload_files`.

-- 1. Drop zombie tables
DROP TABLE IF EXISTS background_jobs;
DROP TABLE IF EXISTS device_rebind_logs;

-- 2. Unify accounts & Casbin RBAC roles into `users` + `sys_roles`
ALTER TABLE users
    ADD COLUMN IF NOT EXISTS role_code VARCHAR(32) NOT NULL DEFAULT 'user';

DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM information_schema.tables WHERE table_schema = 'public' AND table_name = 'sys_user_roles') THEN
        UPDATE users u
        SET role_code = ur.role_code
        FROM sys_user_roles ur
        WHERE u.phone = ur.user_phone;
    END IF;

    IF EXISTS (SELECT 1 FROM information_schema.tables WHERE table_schema = 'public' AND table_name = 'admin_users') THEN
        INSERT INTO users (phone, password_hash, nickname, preferred_locale, status, role_code, created_at, updated_at)
        SELECT a.phone,
               a.password_hash,
               COALESCE(NULLIF(a.name, ''), '系统管理员'),
               'zh-CN',
               CASE WHEN a.is_active THEN 'active' ELSE 'disabled' END,
               COALESCE(NULLIF(a.role, ''), 'admin'),
               a.created_at,
               a.created_at
        FROM admin_users a
        ON CONFLICT (phone) DO UPDATE
        SET role_code     = EXCLUDED.role_code,
            password_hash = CASE WHEN users.password_hash = '' THEN EXCLUDED.password_hash ELSE users.password_hash END;
    END IF;
END $$;

CREATE INDEX IF NOT EXISTS idx_users_role_code ON users(role_code);

ALTER TABLE sys_roles
    ADD COLUMN IF NOT EXISTS permissions JSONB NOT NULL DEFAULT '[]'::jsonb;

DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM information_schema.tables WHERE table_schema = 'public' AND table_name = 'sys_role_perms') THEN
        UPDATE sys_roles r
        SET permissions = COALESCE(
            (SELECT jsonb_agg(rp.perm_code ORDER BY rp.perm_code) FROM sys_role_perms rp WHERE rp.role_code = r.code),
            '[]'::jsonb
        );
    END IF;
END $$;

DROP TABLE IF EXISTS sys_user_roles;
DROP TABLE IF EXISTS sys_role_perms;
DROP TABLE IF EXISTS admin_users;

-- 3. Slim billing tables (`subscriptions`, `redeem_codes`, `invoice_requests`, `plans`)
UPDATE subscriptions s
SET plan_code  = p.code,
    tier_level = p.tier_level
FROM plans p
WHERE (s.plan_code = '' OR s.plan_code IS NULL)
  AND s.plan_id = p.id;

ALTER TABLE subscriptions
    DROP COLUMN IF EXISTS plan_id,
    DROP COLUMN IF EXISTS override_entitlements,
    DROP COLUMN IF EXISTS auto_renew;

UPDATE redeem_codes rc
SET plan_code = p.code
FROM plans p
WHERE (rc.plan_code = '' OR rc.plan_code IS NULL)
  AND rc.plan_id IS NOT NULL
  AND rc.plan_id = p.id;

ALTER TABLE redeem_codes
    DROP COLUMN IF EXISTS plan_id,
    DROP COLUMN IF EXISTS code_type;

UPDATE invoice_requests ir
SET order_no = o.order_no
FROM orders o
WHERE (ir.order_no = '' OR ir.order_no IS NULL)
  AND ir.order_id IS NOT NULL
  AND ir.order_id = o.id;

ALTER TABLE invoice_requests
    DROP COLUMN IF EXISTS order_id;

UPDATE plans
SET entitlements = entitlements - 'max_byok_muse_slots' - 'max_byok_doubao_slots' - 'max_publish_per_platform';

-- 4. Slim `generation_tasks` & `model_catalog`
ALTER TABLE generation_tasks
    ADD COLUMN IF NOT EXISTS call_mode      VARCHAR(16)  NOT NULL DEFAULT 'sync',
    ADD COLUMN IF NOT EXISTS prompt_preview TEXT         NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS media_url      TEXT         NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS aux_lookup_id  VARCHAR(128) NOT NULL DEFAULT '';

UPDATE generation_tasks
SET call_mode      = CASE WHEN id LIKE 'chat_%' OR id LIKE 'call_%' THEN 'sync' ELSE 'async' END,
    prompt_preview = COALESCE(request_payload->>'prompt', ''),
    media_url      = COALESCE(result_payload->>'media_url', ''),
    aux_lookup_id  = COALESCE(result_payload->'raw'->>'aux_lookup_id', '');

ALTER TABLE generation_tasks
    DROP COLUMN IF EXISTS upstream_raw,
    DROP COLUMN IF EXISTS request_payload,
    DROP COLUMN IF EXISTS result_payload,
    DROP COLUMN IF EXISTS aigc_trace_meta,
    DROP COLUMN IF EXISTS gross_profit_yuan;

CREATE INDEX IF NOT EXISTS idx_generation_tasks_upstream
    ON generation_tasks(user_phone, upstream_task_id)
    WHERE upstream_task_id <> '';

ALTER TABLE model_catalog
    DROP COLUMN IF EXISTS display_name_i18n,
    DROP COLUMN IF EXISTS allowed_plan_codes,
    DROP COLUMN IF EXISTS capabilities;

-- 5. Purge dead `sys_configs` rows & add permanent `'community'` scene to `upload_files`
DELETE FROM sys_configs
WHERE key IN (
    'auth.sms_login_enabled',
    'auth.wechat_login_enabled',
    'pricing_sync_source',
    'pricing_usd_to_cny_rate',
    'pricing_mult_text',
    'pricing_mult_image',
    'pricing_mult_video',
    'pricing_mult_audio',
    'pricing_mult_tts',
    'pricing_mult_music',
    'pricing_mult_asr',
    'new_user_welcome_yuan',
    'default_trial_yuan',
    'billing_display_mode',
    'credits_per_yuan'
);

ALTER TABLE upload_files DROP CONSTRAINT IF EXISTS upload_files_scene_check;
ALTER TABLE upload_files
    ADD CONSTRAINT upload_files_scene_check
    CHECK (scene IN ('canvas_json', 'temp30d', 'community', 'avatar', 'invoice', 'release'));

-- +goose Down
ALTER TABLE upload_files DROP CONSTRAINT IF EXISTS upload_files_scene_check;
UPDATE upload_files SET scene = 'temp30d' WHERE scene = 'community';
ALTER TABLE upload_files
    ADD CONSTRAINT upload_files_scene_check
    CHECK (scene IN ('canvas_json', 'temp30d', 'avatar', 'invoice', 'release'));

ALTER TABLE model_catalog
    ADD COLUMN IF NOT EXISTS display_name_i18n  JSONB NOT NULL DEFAULT '{}'::jsonb,
    ADD COLUMN IF NOT EXISTS allowed_plan_codes JSONB NOT NULL DEFAULT '[]'::jsonb,
    ADD COLUMN IF NOT EXISTS capabilities       JSONB NOT NULL DEFAULT '{}'::jsonb;

DROP INDEX IF EXISTS idx_generation_tasks_upstream;
ALTER TABLE generation_tasks
    ADD COLUMN IF NOT EXISTS request_payload   JSONB NOT NULL DEFAULT '{}'::jsonb,
    ADD COLUMN IF NOT EXISTS result_payload    JSONB,
    ADD COLUMN IF NOT EXISTS aigc_trace_meta   JSONB NOT NULL DEFAULT '{}'::jsonb,
    ADD COLUMN IF NOT EXISTS upstream_raw      JSONB,
    ADD COLUMN IF NOT EXISTS gross_profit_yuan NUMERIC(20, 6) NOT NULL DEFAULT 0,
    DROP COLUMN IF EXISTS aux_lookup_id,
    DROP COLUMN IF EXISTS media_url,
    DROP COLUMN IF EXISTS prompt_preview,
    DROP COLUMN IF EXISTS call_mode;

ALTER TABLE invoice_requests
    ADD COLUMN IF NOT EXISTS order_id UUID;

ALTER TABLE redeem_codes
    ADD COLUMN IF NOT EXISTS plan_id   UUID,
    ADD COLUMN IF NOT EXISTS code_type VARCHAR(16) NOT NULL DEFAULT 'single';

ALTER TABLE subscriptions
    ADD COLUMN IF NOT EXISTS plan_id               UUID,
    ADD COLUMN IF NOT EXISTS override_entitlements JSONB   NOT NULL DEFAULT '{}'::jsonb,
    ADD COLUMN IF NOT EXISTS auto_renew            BOOLEAN NOT NULL DEFAULT FALSE;

CREATE TABLE IF NOT EXISTS admin_users (
    phone         VARCHAR(32) PRIMARY KEY,
    name          VARCHAR(64) NOT NULL DEFAULT '',
    password_hash VARCHAR(255) NOT NULL,
    role          VARCHAR(32) NOT NULL DEFAULT 'operator',
    is_active     BOOLEAN NOT NULL DEFAULT TRUE,
    created_at    TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE IF NOT EXISTS sys_role_perms (
    role_code  VARCHAR(32) NOT NULL REFERENCES sys_roles(code) ON DELETE CASCADE,
    perm_code  VARCHAR(64) NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY (role_code, perm_code)
);

CREATE TABLE IF NOT EXISTS sys_user_roles (
    user_phone VARCHAR(32) NOT NULL,
    role_code  VARCHAR(32) NOT NULL REFERENCES sys_roles(code) ON DELETE CASCADE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY (user_phone, role_code)
);

ALTER TABLE sys_roles DROP COLUMN IF EXISTS permissions;
DROP INDEX IF EXISTS idx_users_role_code;
ALTER TABLE users DROP COLUMN IF EXISTS role_code;

CREATE TABLE IF NOT EXISTS device_rebind_logs (
    id                     BIGSERIAL PRIMARY KEY,
    user_phone             VARCHAR(32) NOT NULL,
    subscription_id        UUID,
    old_device_fingerprint VARCHAR(128) NOT NULL,
    new_device_fingerprint VARCHAR(128) NOT NULL,
    operator_type          VARCHAR(16) NOT NULL DEFAULT 'user',
    remark                 TEXT NOT NULL DEFAULT '',
    created_at             TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE IF NOT EXISTS background_jobs (
    id           BIGSERIAL PRIMARY KEY,
    queue_name   VARCHAR(32) NOT NULL DEFAULT 'default',
    job_kind     VARCHAR(48) NOT NULL,
    payload      JSONB NOT NULL,
    status       VARCHAR(16) NOT NULL DEFAULT 'available',
    attempt      INTEGER NOT NULL DEFAULT 0,
    max_attempts INTEGER NOT NULL DEFAULT 3,
    run_at       TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    last_error   TEXT NOT NULL DEFAULT '',
    created_at   TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at   TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
