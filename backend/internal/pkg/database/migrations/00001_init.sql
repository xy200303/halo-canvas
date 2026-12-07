-- +goose Up
CREATE EXTENSION IF NOT EXISTS "pgcrypto";

-- 0. 系统配置表（登录注册、短信验证码与微信扫码开关）
CREATE TABLE sys_configs (
    key         VARCHAR(128) PRIMARY KEY,
    value_text  TEXT NOT NULL DEFAULT '',
    description TEXT NOT NULL DEFAULT '',
    updated_at  TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- 1. 用户表（全部采用手机号 phone 作为全局主键，支持微信 OpenID / UnionID 绑定打通）
CREATE TABLE users (
    phone            VARCHAR(32) PRIMARY KEY,
    password_hash    VARCHAR(255) NOT NULL DEFAULT '',
    nickname         VARCHAR(64) NOT NULL DEFAULT '',
    avatar_url       TEXT NOT NULL DEFAULT '',
    wechat_open_id   VARCHAR(128),
    wechat_union_id  VARCHAR(128),
    preferred_locale VARCHAR(16) NOT NULL DEFAULT 'zh-CN',
    status           VARCHAR(16) NOT NULL DEFAULT 'active',
    last_login_at    TIMESTAMPTZ,
    created_at       TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at       TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE UNIQUE INDEX uq_users_wechat_open_id ON users(wechat_open_id) WHERE wechat_open_id IS NOT NULL AND wechat_open_id <> '';
CREATE UNIQUE INDEX uq_users_wechat_union_id ON users(wechat_union_id) WHERE wechat_union_id IS NOT NULL AND wechat_union_id <> '';

-- 2. 订阅套餐配置表（解耦软件权益有效期与有限积分发放期数：权益可设 lifetime 永久授权，但赠分期数强制有限封顶）
CREATE TABLE plans (
    id                        UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    code                      VARCHAR(32) UNIQUE NOT NULL,
    tier_level                INTEGER NOT NULL DEFAULT 0,
    name                      VARCHAR(64) NOT NULL,
    name_i18n                 JSONB NOT NULL DEFAULT '{}'::jsonb,
    description               TEXT NOT NULL DEFAULT '',
    description_i18n          JSONB NOT NULL DEFAULT '{}'::jsonb,
    duration_unit             VARCHAR(16) NOT NULL DEFAULT 'day' CHECK (duration_unit IN ('hour', 'day', 'lifetime')),
    duration_value            INTEGER NOT NULL DEFAULT 30 CHECK (duration_unit = 'lifetime' OR duration_value > 0),
    is_purchasable            BOOLEAN NOT NULL DEFAULT TRUE,
    price_fen                 INTEGER NOT NULL DEFAULT 0 CHECK (price_fen >= 0),
    promo_price_fen           INTEGER CHECK (promo_price_fen IS NULL OR promo_price_fen >= 0),
    promo_limit               INTEGER NOT NULL DEFAULT 0 CHECK (promo_limit >= 0),
    promo_reserved            INTEGER NOT NULL DEFAULT 0 CHECK (promo_reserved >= 0),
    promo_sold                INTEGER NOT NULL DEFAULT 0 CHECK (promo_sold >= 0),
    initial_grant_credits     BIGINT NOT NULL DEFAULT 0 CHECK (initial_grant_credits >= 0),
    initial_grant_valid_days  INTEGER NOT NULL DEFAULT 30 CHECK (initial_grant_valid_days > 0),
    cycle_grant_credits       BIGINT NOT NULL DEFAULT 0 CHECK (cycle_grant_credits >= 0),
    grant_cycles_limit        INTEGER NOT NULL DEFAULT 1 CHECK (grant_cycles_limit >= 0),
    entitlements              JSONB NOT NULL DEFAULT '{}'::jsonb,
    sort_order                INTEGER NOT NULL DEFAULT 0,
    is_recommended            BOOLEAN NOT NULL DEFAULT FALSE,
    is_active                 BOOLEAN NOT NULL DEFAULT TRUE,
    created_at                TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at                TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- 3. 积分加油包配置表（含购买等级门槛 min_tier_level）
CREATE TABLE credit_packs (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    code            VARCHAR(32) UNIQUE NOT NULL,
    name            VARCHAR(64) NOT NULL,
    name_i18n       JSONB NOT NULL DEFAULT '{}'::jsonb,
    credits         BIGINT NOT NULL CHECK (credits > 0),
    bonus_credits   BIGINT NOT NULL DEFAULT 0 CHECK (bonus_credits >= 0),
    price_fen       INTEGER NOT NULL CHECK (price_fen > 0),
    min_tier_level  INTEGER NOT NULL DEFAULT 0 CHECK (min_tier_level >= 0),
    sort_order      INTEGER NOT NULL DEFAULT 0,
    is_active       BOOLEAN NOT NULL DEFAULT TRUE,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- 4. 用户订阅记录表（同一用户至多 1 条 active 订阅；expires_at=NULL 代表软件权益永久，但 max_grant_cycles 强制有限封顶）
CREATE TABLE subscriptions (
    id                    UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_phone            VARCHAR(32) NOT NULL REFERENCES users(phone),
    plan_id               UUID NOT NULL REFERENCES plans(id),
    order_id              UUID,
    paid_amount_fen       INTEGER NOT NULL DEFAULT 0 CHECK (paid_amount_fen >= 0),
    source                VARCHAR(24) NOT NULL DEFAULT 'order',
    status                VARCHAR(16) NOT NULL DEFAULT 'active',
    upgraded_to_id        UUID REFERENCES subscriptions(id),
    started_at            TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    expires_at            TIMESTAMPTZ,
    next_grant_at         TIMESTAMPTZ,
    max_grant_cycles      INTEGER NOT NULL DEFAULT 1 CHECK (max_grant_cycles >= 0),
    granted_cycles        INTEGER NOT NULL DEFAULT 0 CHECK (granted_cycles >= 0),
    total_granted_credits BIGINT NOT NULL DEFAULT 0 CHECK (total_granted_credits >= 0),
    rebind_used_count     INTEGER NOT NULL DEFAULT 0 CHECK (rebind_used_count >= 0),
    rebind_reset_at       TIMESTAMPTZ,
    override_entitlements JSONB NOT NULL DEFAULT '{}'::jsonb,
    auto_renew            BOOLEAN NOT NULL DEFAULT FALSE,
    created_at            TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at            TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT chk_subscriptions_grant_cycles CHECK (granted_cycles <= max_grant_cycles)
);
CREATE UNIQUE INDEX idx_subscriptions_single_active ON subscriptions(user_phone) WHERE status = 'active';
CREATE INDEX idx_subscriptions_user_status ON subscriptions(user_phone, status);
CREATE INDEX idx_subscriptions_next_grant ON subscriptions(status, next_grant_at) WHERE status = 'active';

-- 4.1 用户绑定设备与换绑审计表
CREATE TABLE user_devices (
    id                 UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_phone         VARCHAR(32) NOT NULL REFERENCES users(phone),
    device_fingerprint VARCHAR(128) NOT NULL,
    device_name        VARCHAR(128) NOT NULL DEFAULT '',
    platform           VARCHAR(32) NOT NULL DEFAULT '',
    is_active          BOOLEAN NOT NULL DEFAULT TRUE,
    bound_at           TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    last_seen_at       TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    unbound_at         TIMESTAMPTZ,
    UNIQUE(user_phone, device_fingerprint)
);
CREATE INDEX idx_user_devices_active ON user_devices(user_phone, is_active);

CREATE TABLE device_rebind_logs (
    id                     BIGSERIAL PRIMARY KEY,
    user_phone             VARCHAR(32) NOT NULL REFERENCES users(phone),
    subscription_id        UUID REFERENCES subscriptions(id),
    old_device_fingerprint VARCHAR(128) NOT NULL,
    new_device_fingerprint VARCHAR(128) NOT NULL,
    operator_type          VARCHAR(16) NOT NULL DEFAULT 'user',
    remark                 TEXT NOT NULL DEFAULT '',
    created_at             TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- 5. 支付订单表（15 分钟早鸟锁单过期、协议留痕、单用户单待支付限制）
CREATE TABLE orders (
    id                 UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    order_no           VARCHAR(64) UNIQUE NOT NULL,
    user_phone         VARCHAR(32) NOT NULL REFERENCES users(phone),
    order_type         VARCHAR(24) NOT NULL,
    target_id          UUID NOT NULL,
    original_fen       INTEGER NOT NULL DEFAULT 0,
    discount_fen       INTEGER NOT NULL DEFAULT 0,
    payable_fen        INTEGER NOT NULL,
    is_promo           BOOLEAN NOT NULL DEFAULT FALSE,
    tos_version        VARCHAR(32) NOT NULL DEFAULT 'v1.0',
    pay_channel        VARCHAR(24) NOT NULL DEFAULT '',
    channel_tx_id      VARCHAR(128) NOT NULL DEFAULT '',
    status             VARCHAR(16) NOT NULL DEFAULT 'pending',
    expires_at         TIMESTAMPTZ NOT NULL DEFAULT (NOW() + INTERVAL '15 minutes'),
    paid_at            TIMESTAMPTZ,
    refunded_at        TIMESTAMPTZ,
    refund_reason      TEXT NOT NULL DEFAULT '',
    created_at         TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at         TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE UNIQUE INDEX idx_orders_single_pending ON orders(user_phone) WHERE status = 'pending';

-- 6. 积分钱包汇总表与 FIFO 批次明细表
CREATE TABLE credit_wallets (
    user_phone      VARCHAR(32) PRIMARY KEY REFERENCES users(phone),
    grant_available BIGINT NOT NULL DEFAULT 0 CHECK (grant_available >= 0),
    grant_frozen    BIGINT NOT NULL DEFAULT 0 CHECK (grant_frozen >= 0),
    topup_available BIGINT NOT NULL DEFAULT 0 CHECK (topup_available >= 0),
    topup_frozen    BIGINT NOT NULL DEFAULT 0 CHECK (topup_frozen >= 0),
    debt_credits    BIGINT NOT NULL DEFAULT 0 CHECK (debt_credits >= 0),
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE credit_grants (
    id               UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_phone       VARCHAR(32) NOT NULL REFERENCES users(phone),
    bucket           VARCHAR(16) NOT NULL,
    source_type      VARCHAR(32) NOT NULL,
    source_id        VARCHAR(64) NOT NULL,
    subscription_id  UUID REFERENCES subscriptions(id),
    initial_amount   BIGINT NOT NULL CHECK (initial_amount > 0),
    remaining_amount BIGINT NOT NULL CHECK (remaining_amount >= 0),
    expires_at       TIMESTAMPTZ,
    status           VARCHAR(16) NOT NULL DEFAULT 'active',
    created_at       TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX idx_credit_grants_fifo ON credit_grants(user_phone, status, expires_at ASC NULLS LAST);

-- 7. 积分预冻结记录（含 source_subscription_id 跨升级回流隔离）
CREATE TABLE credit_holds (
    id                     UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_phone             VARCHAR(32) NOT NULL REFERENCES users(phone),
    task_id                UUID UNIQUE NOT NULL,
    source_subscription_id UUID REFERENCES subscriptions(id),
    grant_amount           BIGINT NOT NULL DEFAULT 0,
    topup_amount           BIGINT NOT NULL DEFAULT 0,
    batch_allocations      JSONB NOT NULL DEFAULT '[]'::jsonb,
    status                 VARCHAR(16) NOT NULL DEFAULT 'pending',
    created_at             TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    resolved_at            TIMESTAMPTZ
);

-- 8. 不可变积分账本流水
CREATE TABLE credit_ledger (
    id              BIGSERIAL PRIMARY KEY,
    user_phone      VARCHAR(32) NOT NULL REFERENCES users(phone),
    idempotency_key VARCHAR(128) UNIQUE NOT NULL,
    tx_type         VARCHAR(24) NOT NULL,
    bucket          VARCHAR(16) NOT NULL,
    delta           BIGINT NOT NULL,
    balance_after   BIGINT NOT NULL,
    ref_type        VARCHAR(24) NOT NULL,
    ref_id          VARCHAR(64) NOT NULL,
    remark          TEXT NOT NULL DEFAULT '',
    created_at      TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX idx_credit_ledger_user_time ON credit_ledger(user_phone, created_at DESC);

-- 8.1 风控、兑换卡密与发票
CREATE TABLE trial_device_claims (
    device_fingerprint VARCHAR(128) PRIMARY KEY,
    user_phone         VARCHAR(32) NOT NULL REFERENCES users(phone),
    claim_ip           VARCHAR(64) NOT NULL DEFAULT '',
    claimed_at         TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE redeem_codes (
    id                 UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    batch_no           VARCHAR(64) NOT NULL,
    code_hash          VARCHAR(128) UNIQUE NOT NULL,
    code_type          VARCHAR(16) NOT NULL DEFAULT 'single',
    reward_type        VARCHAR(24) NOT NULL,
    plan_id            UUID REFERENCES plans(id),
    grant_credits      BIGINT NOT NULL DEFAULT 0,
    credits_valid_days INTEGER,
    max_uses           INTEGER NOT NULL DEFAULT 1,
    used_count         INTEGER NOT NULL DEFAULT 0,
    expires_at         TIMESTAMPTZ,
    is_active          BOOLEAN NOT NULL DEFAULT TRUE,
    created_at         TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE redeem_logs (
    id             BIGSERIAL PRIMARY KEY,
    redeem_code_id UUID NOT NULL REFERENCES redeem_codes(id),
    user_phone     VARCHAR(32) NOT NULL REFERENCES users(phone),
    redeemed_ip    VARCHAR(64) NOT NULL DEFAULT '',
    created_at     TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE(redeem_code_id, user_phone)
);

CREATE TABLE invoice_requests (
    id           UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_phone   VARCHAR(32) NOT NULL REFERENCES users(phone),
    order_id     UUID UNIQUE NOT NULL REFERENCES orders(id),
    title_type   VARCHAR(16) NOT NULL,
    title_name   VARCHAR(128) NOT NULL,
    tax_no       VARCHAR(64) NOT NULL DEFAULT '',
    amount_fen   INTEGER NOT NULL,
    email        VARCHAR(255) NOT NULL,
    status       VARCHAR(16) NOT NULL DEFAULT 'pending',
    pdf_file_id  VARCHAR(64) NOT NULL DEFAULT '',
    issued_at    TIMESTAMPTZ,
    created_at   TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- 9. 上游模型渠道与官方云端模型目录
CREATE TABLE provider_accounts (
    id                UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    provider_code     VARCHAR(32) NOT NULL,
    name              VARCHAR(64) NOT NULL,
    base_url          TEXT NOT NULL,
    encrypted_api_key TEXT NOT NULL,
    extra_config      JSONB NOT NULL DEFAULT '{}'::jsonb,
    weight            INTEGER NOT NULL DEFAULT 100,
    qps_limit         INTEGER NOT NULL DEFAULT 10,
    is_active         BOOLEAN NOT NULL DEFAULT TRUE,
    created_at        TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at        TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE model_catalog (
    id                  UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    model_key           VARCHAR(64) UNIQUE NOT NULL,
    display_name        VARCHAR(128) NOT NULL,
    display_name_i18n   JSONB NOT NULL DEFAULT '{}'::jsonb,
    media_type          VARCHAR(16) NOT NULL,
    provider_account_id UUID NOT NULL REFERENCES provider_accounts(id),
    upstream_model_id   VARCHAR(128) NOT NULL,
    min_tier_level      INTEGER NOT NULL DEFAULT 0,
    allowed_plan_codes  JSONB NOT NULL DEFAULT '[]'::jsonb,
    capabilities        JSONB NOT NULL DEFAULT '{}'::jsonb,
    pricing_rule        JSONB NOT NULL DEFAULT '{}'::jsonb,
    sort_order          INTEGER NOT NULL DEFAULT 0,
    is_active           BOOLEAN NOT NULL DEFAULT TRUE,
    created_at          TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at          TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- 10. 云端异步生成任务与 PG 事务任务队列（River 语义同事务入队）
CREATE TABLE generation_tasks (
    id                UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    idempotency_key   VARCHAR(128) NOT NULL,
    user_phone        VARCHAR(32) NOT NULL REFERENCES users(phone),
    media_type        VARCHAR(16) NOT NULL,
    model_key         VARCHAR(64) NOT NULL,
    status            VARCHAR(16) NOT NULL DEFAULT 'queued',
    request_payload   JSONB NOT NULL,
    result_payload    JSONB,
    aigc_trace_meta   JSONB NOT NULL DEFAULT '{}'::jsonb,
    upstream_task_id  VARCHAR(128) NOT NULL DEFAULT '',
    upstream_raw      JSONB,
    error_code        VARCHAR(64) NOT NULL DEFAULT '',
    error_message     TEXT NOT NULL DEFAULT '',
    estimated_credits BIGINT NOT NULL DEFAULT 0,
    charged_credits   BIGINT NOT NULL DEFAULT 0,
    created_at        TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    finished_at       TIMESTAMPTZ,
    UNIQUE(user_phone, idempotency_key)
);
CREATE INDEX idx_generation_tasks_user_created ON generation_tasks(user_phone, created_at DESC);
CREATE INDEX idx_generation_tasks_status ON generation_tasks(status, created_at);

CREATE TABLE background_jobs (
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
CREATE INDEX idx_background_jobs_poll ON background_jobs(queue_name, status, run_at) WHERE status = 'available';

-- 11. 统一多驱动对象存储元数据（local | cos | oss）与轻量画布拓扑云备份表
CREATE TABLE upload_files (
    id           UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_phone   VARCHAR(32) REFERENCES users(phone),
    storage      VARCHAR(16) NOT NULL CHECK (storage IN ('local', 'cos', 'oss')),
    object_key   TEXT NOT NULL,
    name         VARCHAR(255) NOT NULL DEFAULT '',
    content_type VARCHAR(128) NOT NULL DEFAULT 'application/octet-stream',
    size_bytes   BIGINT NOT NULL DEFAULT 0,
    sha256_hex   VARCHAR(64) NOT NULL DEFAULT '',
    expires_at   TIMESTAMPTZ,
    created_at   TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX idx_upload_files_user ON upload_files(user_phone, created_at DESC);

CREATE TABLE cloud_projects (
    id              UUID PRIMARY KEY,
    user_phone      VARCHAR(32) NOT NULL REFERENCES users(phone),
    title           VARCHAR(128) NOT NULL,
    storage         VARCHAR(16) NOT NULL DEFAULT 'local' CHECK (storage IN ('local', 'cos', 'oss')),
    snapshot_key    TEXT NOT NULL,
    node_count      INTEGER NOT NULL DEFAULT 0,
    version         INTEGER NOT NULL DEFAULT 1,
    size_bytes      BIGINT NOT NULL DEFAULT 0,
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    deleted_at      TIMESTAMPTZ
);
CREATE INDEX idx_cloud_projects_user ON cloud_projects(user_phone, updated_at DESC);

-- 12. 后台管理账号（同样采用手机号 phone 作为主键）、内容运营与审计
CREATE TABLE admin_users (
    phone         VARCHAR(32) PRIMARY KEY,
    name          VARCHAR(64) NOT NULL DEFAULT '',
    password_hash VARCHAR(255) NOT NULL,
    role          VARCHAR(32) NOT NULL DEFAULT 'operator',
    is_active     BOOLEAN NOT NULL DEFAULT TRUE,
    created_at    TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE admin_audit_logs (
    id          BIGSERIAL PRIMARY KEY,
    admin_phone VARCHAR(32) NOT NULL REFERENCES admin_users(phone),
    action      VARCHAR(64) NOT NULL,
    target_type VARCHAR(32) NOT NULL,
    target_id   VARCHAR(64) NOT NULL,
    detail      JSONB NOT NULL DEFAULT '{}'::jsonb,
    ip          VARCHAR(64) NOT NULL DEFAULT '',
    created_at  TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE announcements (
    id           UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    title        VARCHAR(128) NOT NULL,
    title_i18n   JSONB NOT NULL DEFAULT '{}'::jsonb,
    content      TEXT NOT NULL,
    content_i18n JSONB NOT NULL DEFAULT '{}'::jsonb,
    is_active    BOOLEAN NOT NULL DEFAULT TRUE,
    starts_at    TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    ends_at      TIMESTAMPTZ,
    created_at   TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE app_releases (
    id            UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    platform      VARCHAR(16) NOT NULL,
    version       VARCHAR(32) NOT NULL,
    min_version   VARCHAR(32) NOT NULL,
    download_url  TEXT NOT NULL,
    release_notes TEXT NOT NULL DEFAULT '',
    is_mandatory  BOOLEAN NOT NULL DEFAULT FALSE,
    published_at  TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE(platform, version)
);

-- 13. 初始化标准商业套餐基线与默认认证配置
INSERT INTO sys_configs (key, value_text, description) VALUES
    ('auth.register_enabled', 'true', '是否允许新用户通过手机号自助注册账号'),
    ('auth.sms_login_enabled', 'false', '是否开放腾讯云短信验证码登录'),
    ('auth.wechat_login_enabled', 'true', '是否开放微信扫码/授权登录（底层 AppID/AppSecret 由环境变量注入）')
ON CONFLICT (key) DO NOTHING;

INSERT INTO plans (code, tier_level, name, name_i18n, duration_unit, duration_value, is_purchasable, price_fen, promo_price_fen, promo_limit, initial_grant_credits, initial_grant_valid_days, cycle_grant_credits, grant_cycles_limit, entitlements, sort_order, is_recommended)
VALUES
('free', 0, '免费版', '{"zh-CN":"免费版","en-US":"Free"}', 'lifetime', 0, FALSE, 0, NULL, 0, 0, 30, 0, 0, '{"byok_enabled":false,"mcp_enabled":false,"cli_enabled":false,"watermark_free":false,"max_byok_muse_slots":0,"max_byok_doubao_slots":0,"max_publish_per_platform":1,"max_devices":1,"max_device_rebinds":0,"max_concurrency":1,"cloud_sync_mb":128,"model_discount_rate":"1.00"}', 0, FALSE),
('trial_26h', 10, '新客 26 小时体验卡', '{"zh-CN":"新客 26 小时体验卡","en-US":"26h New User Trial"}', 'hour', 26, FALSE, 0, NULL, 0, 200, 2, 0, 0, '{"byok_enabled":true,"mcp_enabled":true,"cli_enabled":true,"watermark_free":false,"max_byok_muse_slots":2,"max_byok_doubao_slots":1,"max_publish_per_platform":1,"max_devices":1,"max_device_rebinds":0,"max_concurrency":2,"cloud_sync_mb":256,"model_discount_rate":"1.00"}', 1, FALSE),
('monthly', 20, 'Pro 月付版', '{"zh-CN":"Pro 月付版","en-US":"Pro Monthly"}', 'day', 30, TRUE, 4900, NULL, 0, 0, 30, 1000, 1, '{"byok_enabled":true,"mcp_enabled":true,"cli_enabled":true,"watermark_free":true,"max_byok_muse_slots":5,"max_byok_doubao_slots":5,"max_publish_per_platform":3,"max_devices":1,"max_device_rebinds":1,"max_concurrency":4,"cloud_sync_mb":1024,"model_discount_rate":"0.95"}', 2, FALSE),
('quarterly', 30, 'Pro 季付版', '{"zh-CN":"Pro 季付版","en-US":"Pro Quarterly"}', 'day', 90, TRUE, 12900, NULL, 0, 0, 30, 1500, 3, '{"byok_enabled":true,"mcp_enabled":true,"cli_enabled":true,"watermark_free":true,"max_byok_muse_slots":10,"max_byok_doubao_slots":10,"max_publish_per_platform":5,"max_devices":2,"max_device_rebinds":2,"max_concurrency":6,"cloud_sync_mb":2048,"model_discount_rate":"0.90"}', 3, FALSE),
('yearly', 40, 'Studio 年付版', '{"zh-CN":"Studio 年付版","en-US":"Studio Yearly"}', 'day', 365, TRUE, 49900, NULL, 0, 0, 30, 2500, 12, '{"byok_enabled":true,"mcp_enabled":true,"cli_enabled":true,"watermark_free":true,"max_byok_muse_slots":20,"max_byok_doubao_slots":20,"max_publish_per_platform":10,"max_devices":2,"max_device_rebinds":3,"max_concurrency":8,"cloud_sync_mb":4096,"model_discount_rate":"0.85"}', 4, TRUE),
('lifetime', 99, '永久权益授权版', '{"zh-CN":"永久权益授权版","en-US":"Lifetime License"}', 'lifetime', 0, TRUE, 128800, 88800, 10, 5000, 180, 0, 0, '{"byok_enabled":true,"mcp_enabled":true,"cli_enabled":true,"watermark_free":true,"max_byok_muse_slots":50,"max_byok_doubao_slots":50,"max_publish_per_platform":20,"max_devices":3,"max_device_rebinds":3,"max_concurrency":8,"cloud_sync_mb":4096,"model_discount_rate":"0.85"}', 5, FALSE);

-- +goose Down
DROP TABLE IF EXISTS app_releases;
DROP TABLE IF EXISTS announcements;
DROP TABLE IF EXISTS admin_audit_logs;
DROP TABLE IF EXISTS admin_users;
DROP TABLE IF EXISTS cloud_projects;
DROP TABLE IF EXISTS upload_files;
DROP TABLE IF EXISTS background_jobs;
DROP TABLE IF EXISTS generation_tasks;
DROP TABLE IF EXISTS model_catalog;
DROP TABLE IF EXISTS provider_accounts;
DROP TABLE IF EXISTS invoice_requests;
DROP TABLE IF EXISTS redeem_logs;
DROP TABLE IF EXISTS redeem_codes;
DROP TABLE IF EXISTS trial_device_claims;
DROP TABLE IF EXISTS credit_ledger;
DROP TABLE IF EXISTS credit_holds;
DROP TABLE IF EXISTS credit_grants;
DROP TABLE IF EXISTS credit_wallets;
DROP TABLE IF EXISTS orders;
DROP TABLE IF EXISTS device_rebind_logs;
DROP TABLE IF EXISTS user_devices;
DROP TABLE IF EXISTS subscriptions;
DROP TABLE IF EXISTS credit_packs;
DROP TABLE IF EXISTS plans;
DROP TABLE IF EXISTS users;
DROP TABLE IF EXISTS sys_configs;
