-- +goose Up
-- Commercial Production Closure: GORM full-module persistence column alignment,
-- payment QR session fields, electronic invoice email tracking, and prompt/moderation tables.

-- 1. orders: allow string target codes (plan/pack code) + store QR code_url & refund_tx_id
ALTER TABLE orders
    ALTER COLUMN target_id TYPE VARCHAR(64) USING target_id::text,
    ADD COLUMN IF NOT EXISTS code_url     TEXT NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS refund_tx_id VARCHAR(128) NOT NULL DEFAULT '';

-- 2. subscriptions: cache plan_code, tier_level, and current cycle proration ledger counters across restarts
ALTER TABLE subscriptions
    ADD COLUMN IF NOT EXISTS plan_code                   VARCHAR(32) NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS tier_level                  INTEGER NOT NULL DEFAULT 0,
    ADD COLUMN IF NOT EXISTS current_cycle_grant_yuan    NUMERIC(20, 6) NOT NULL DEFAULT 0,
    ADD COLUMN IF NOT EXISTS current_cycle_consumed_yuan NUMERIC(20, 6) NOT NULL DEFAULT 0;

-- 3. credit_holds & credit_ledger: support both UUID and prefixed sync task IDs ("chat_...") + exact cycle portion
ALTER TABLE credit_holds
    ALTER COLUMN task_id TYPE VARCHAR(128) USING task_id::text,
    ADD COLUMN IF NOT EXISTS sub_cycle_portion_yuan NUMERIC(20, 6) NOT NULL DEFAULT 0;

ALTER TABLE credit_ledger
    ADD COLUMN IF NOT EXISTS balance_before_yuan NUMERIC(20, 6) NOT NULL DEFAULT 0;

-- 4. redeem_codes & invoice_requests: persist plan_code, order_no, and SMTP email delivery status
ALTER TABLE redeem_codes
    ADD COLUMN IF NOT EXISTS plan_code VARCHAR(32) NOT NULL DEFAULT '';

ALTER TABLE invoice_requests
    ALTER COLUMN order_id DROP NOT NULL,
    ADD COLUMN IF NOT EXISTS order_no    VARCHAR(64) NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS email_sent  BOOLEAN NOT NULL DEFAULT FALSE,
    ADD COLUMN IF NOT EXISTS email_error TEXT NOT NULL DEFAULT '';

CREATE UNIQUE INDEX IF NOT EXISTS uq_invoice_requests_order_no
    ON invoice_requests(order_no) WHERE order_no <> '';

-- 5. Decouple cross-module user_phone FKs & support prefixed IDs ("chat_...", "f_...", workbench project slugs)
ALTER TABLE subscriptions DROP CONSTRAINT IF EXISTS subscriptions_user_phone_fkey;
ALTER TABLE user_devices DROP CONSTRAINT IF EXISTS user_devices_user_phone_fkey;
ALTER TABLE device_rebind_logs DROP CONSTRAINT IF EXISTS device_rebind_logs_user_phone_fkey;
ALTER TABLE orders DROP CONSTRAINT IF EXISTS orders_user_phone_fkey;
ALTER TABLE credit_wallets DROP CONSTRAINT IF EXISTS credit_wallets_user_phone_fkey;
ALTER TABLE credit_holds DROP CONSTRAINT IF EXISTS credit_holds_user_phone_fkey;
ALTER TABLE credit_ledger DROP CONSTRAINT IF EXISTS credit_ledger_user_phone_fkey;
ALTER TABLE trial_device_claims DROP CONSTRAINT IF EXISTS trial_device_claims_user_phone_fkey;
ALTER TABLE redeem_logs DROP CONSTRAINT IF EXISTS redeem_logs_user_phone_fkey;
ALTER TABLE invoice_requests DROP CONSTRAINT IF EXISTS invoice_requests_user_phone_fkey;

ALTER TABLE generation_tasks
    DROP CONSTRAINT IF EXISTS generation_tasks_user_phone_fkey,
    ALTER COLUMN id TYPE VARCHAR(128) USING id::text;

ALTER TABLE upload_files
    DROP CONSTRAINT IF EXISTS upload_files_user_phone_fkey,
    ALTER COLUMN id TYPE VARCHAR(64) USING id::text;

ALTER TABLE cloud_projects
    DROP CONSTRAINT IF EXISTS cloud_projects_user_phone_fkey,
    ALTER COLUMN id TYPE VARCHAR(128) USING id::text;

-- 6. admin_audit_logs: allow custom Casbin RBAC operators stored in `users` (not only `admin_users`)
ALTER TABLE admin_audit_logs
    DROP CONSTRAINT IF EXISTS admin_audit_logs_admin_phone_fkey;

-- 7. prompt_templates & moderation_records persistence tables
CREATE TABLE IF NOT EXISTS prompt_templates (
    id           VARCHAR(64) PRIMARY KEY,
    category     VARCHAR(64) NOT NULL DEFAULT '官方精选',
    title        VARCHAR(128) NOT NULL,
    title_i18n   JSONB NOT NULL DEFAULT '{}'::jsonb,
    prompt       TEXT NOT NULL,
    media_type   VARCHAR(16) NOT NULL DEFAULT 'image',
    tags         JSONB NOT NULL DEFAULT '[]'::jsonb,
    is_published BOOLEAN NOT NULL DEFAULT TRUE,
    created_at   TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at   TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE IF NOT EXISTS moderation_records (
    id         VARCHAR(64) PRIMARY KEY,
    user_phone VARCHAR(32) NOT NULL DEFAULT '',
    content    TEXT NOT NULL,
    decision   VARCHAR(24) NOT NULL DEFAULT 'blocked',
    reason     TEXT NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_moderation_records_created ON moderation_records(created_at DESC);

-- 8. Casbin RBAC menu permission for electronic invoice management
INSERT INTO sys_role_perms (role_code, perm_code)
SELECT 'admin', 'menu.billing.invoices'
WHERE EXISTS (SELECT 1 FROM sys_roles WHERE code = 'admin')
ON CONFLICT DO NOTHING;

-- +goose Down
DELETE FROM sys_role_perms WHERE perm_code = 'menu.billing.invoices';
DROP INDEX IF EXISTS idx_moderation_records_created;
DROP TABLE IF EXISTS moderation_records;
DROP TABLE IF EXISTS prompt_templates;

DROP INDEX IF EXISTS uq_invoice_requests_order_no;
ALTER TABLE invoice_requests
    DROP COLUMN IF EXISTS email_error,
    DROP COLUMN IF EXISTS email_sent,
    DROP COLUMN IF EXISTS order_no;

ALTER TABLE redeem_codes
    DROP COLUMN IF EXISTS plan_code;

ALTER TABLE credit_ledger
    DROP COLUMN IF EXISTS balance_before_yuan;

ALTER TABLE credit_holds
    DROP COLUMN IF EXISTS sub_cycle_portion_yuan;

ALTER TABLE subscriptions
    DROP COLUMN IF EXISTS current_cycle_consumed_yuan,
    DROP COLUMN IF EXISTS current_cycle_grant_yuan,
    DROP COLUMN IF EXISTS tier_level,
    DROP COLUMN IF EXISTS plan_code;

ALTER TABLE orders
    DROP COLUMN IF EXISTS refund_tx_id,
    DROP COLUMN IF EXISTS code_url;
