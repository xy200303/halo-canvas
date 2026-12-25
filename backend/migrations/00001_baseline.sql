-- +goose Up
-- HaloCanvas Unified Clean Baseline Schema (RFC 9562 UUIDv7 Primary Keys + Two-Phase Chained Decimal Wallet + Casbin RBAC)

-- ============================================================
-- 1. System Domain (`sys_configs`, `sys_dict_types`, `sys_dict_items`, `app_releases`, `audit_logs`)
-- ============================================================
CREATE TABLE sys_configs (
    key         VARCHAR(128) PRIMARY KEY,
    value_text  TEXT NOT NULL DEFAULT '',
    description TEXT NOT NULL DEFAULT '',
    updated_at  TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE sys_dict_types (
    id          UUID PRIMARY KEY,
    code        VARCHAR(64) UNIQUE NOT NULL,
    name        VARCHAR(64) NOT NULL,
    description TEXT NOT NULL DEFAULT '',
    is_builtin  BOOLEAN NOT NULL DEFAULT FALSE,
    is_active   BOOLEAN NOT NULL DEFAULT TRUE,
    sort_order  INTEGER NOT NULL DEFAULT 0,
    updated_at  TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE sys_dict_items (
    id          UUID PRIMARY KEY,
    dict_code   VARCHAR(64) NOT NULL REFERENCES sys_dict_types(code) ON DELETE CASCADE,
    item_value  VARCHAR(64) NOT NULL,
    item_label  VARCHAR(64) NOT NULL,
    tag_color   VARCHAR(24) NOT NULL DEFAULT '',
    sort_order  INTEGER NOT NULL DEFAULT 0,
    is_active   BOOLEAN NOT NULL DEFAULT TRUE,
    remark      TEXT NOT NULL DEFAULT '',
    updated_at  TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (dict_code, item_value)
);
CREATE INDEX idx_sys_dict_items_code_order ON sys_dict_items (dict_code, sort_order ASC);

CREATE TABLE app_releases (
    id            UUID PRIMARY KEY,
    platform      VARCHAR(16) NOT NULL,
    version       VARCHAR(32) NOT NULL,
    min_version   VARCHAR(32) NOT NULL,
    download_url  TEXT NOT NULL,
    release_notes TEXT NOT NULL DEFAULT '',
    is_mandatory  BOOLEAN NOT NULL DEFAULT FALSE,
    published_at  TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (platform, version)
);

CREATE TABLE audit_logs (
    id             UUID PRIMARY KEY,
    operator_id    UUID,
    operator_phone VARCHAR(32) NOT NULL DEFAULT '',
    action         VARCHAR(64) NOT NULL,
    target_type    VARCHAR(32) NOT NULL,
    target_id      VARCHAR(64) NOT NULL,
    detail         JSONB NOT NULL DEFAULT '{}'::jsonb,
    ip             VARCHAR(64) NOT NULL DEFAULT '',
    created_at     TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX idx_audit_logs_created ON audit_logs (created_at DESC);

-- ============================================================
-- 2. IAM Domain (`users`, `sys_roles`, `casbin_rule`)
-- ============================================================
CREATE TABLE users (
    id               UUID PRIMARY KEY,
    phone            VARCHAR(32) UNIQUE NOT NULL,
    password_hash    VARCHAR(255) NOT NULL DEFAULT '',
    nickname         VARCHAR(64) NOT NULL DEFAULT '',
    signature        VARCHAR(120) NOT NULL DEFAULT '',
    avatar_url       TEXT NOT NULL DEFAULT '',
    wechat_open_id   VARCHAR(128),
    wechat_union_id  VARCHAR(128),
    preferred_locale VARCHAR(16) NOT NULL DEFAULT 'zh-CN',
    status           VARCHAR(16) NOT NULL DEFAULT 'active' CHECK (status IN ('active', 'disabled')),
    last_login_at    TIMESTAMPTZ,
    created_at       TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at       TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE UNIQUE INDEX uq_users_wechat_open_id ON users(wechat_open_id) WHERE wechat_open_id IS NOT NULL AND wechat_open_id <> '';
CREATE UNIQUE INDEX uq_users_wechat_union_id ON users(wechat_union_id) WHERE wechat_union_id IS NOT NULL AND wechat_union_id <> '';

CREATE TABLE sys_roles (
    id          UUID PRIMARY KEY,
    code        VARCHAR(32) UNIQUE NOT NULL,
    name        VARCHAR(64) NOT NULL,
    description TEXT NOT NULL DEFAULT '',
    is_builtin  BOOLEAN NOT NULL DEFAULT FALSE,
    status      VARCHAR(16) NOT NULL DEFAULT 'active' CHECK (status IN ('active', 'disabled')),
    created_at  TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at  TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE casbin_rule (
    id    BIGSERIAL PRIMARY KEY,
    ptype VARCHAR(100) NOT NULL DEFAULT '',
    v0    VARCHAR(100) NOT NULL DEFAULT '',
    v1    VARCHAR(100) NOT NULL DEFAULT '',
    v2    VARCHAR(100) NOT NULL DEFAULT '',
    v3    VARCHAR(100) NOT NULL DEFAULT '',
    v4    VARCHAR(100) NOT NULL DEFAULT '',
    v5    VARCHAR(100) NOT NULL DEFAULT ''
);
CREATE UNIQUE INDEX idx_casbin_rule ON casbin_rule(ptype, v0, v1, v2, v3, v4, v5);

-- ============================================================
-- 3. Billing Domain (Single-Wallet Chained Ledger + Two-Phase Settlement Queue + Membership Plans + Online Orders)
-- ============================================================
CREATE TABLE wallet_accounts (
    id         UUID PRIMARY KEY,
    user_id    UUID UNIQUE NOT NULL,
    currency   CHAR(3) NOT NULL DEFAULT 'CNY',
    balance    NUMERIC(20, 6) NOT NULL DEFAULT 0,
    frozen     NUMERIC(20, 6) NOT NULL DEFAULT 0,
    ledger_seq BIGINT NOT NULL DEFAULT 0 CHECK (ledger_seq >= 0),
    hold_seq   BIGINT NOT NULL DEFAULT 0 CHECK (hold_seq >= 0),
    status     VARCHAR(16) NOT NULL DEFAULT 'active' CHECK (status IN ('active', 'blocked')),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT chk_wallet_accounts_invariant CHECK (balance >= frozen AND frozen >= 0)
);

CREATE TABLE wallet_ledger (
    id             UUID PRIMARY KEY,
    wallet_id      UUID NOT NULL REFERENCES wallet_accounts(id) ON DELETE RESTRICT,
    user_id        UUID NOT NULL,
    seq            BIGINT NOT NULL,
    operation_key  VARCHAR(128) UNIQUE NOT NULL,
    currency       CHAR(3) NOT NULL DEFAULT 'CNY',
    kind           VARCHAR(24) NOT NULL CHECK (kind IN ('topup', 'grant', 'consume', 'refund', 'reversal')),
    balance_before NUMERIC(20, 6) NOT NULL,
    amount         NUMERIC(20, 6) NOT NULL,
    balance_after  NUMERIC(20, 6) NOT NULL,
    hold_id        UUID,
    order_no       VARCHAR(64) NOT NULL DEFAULT '',
    original_id    UUID REFERENCES wallet_ledger(id) ON DELETE RESTRICT,
    operator_id    UUID,
    reason_code    VARCHAR(64) NOT NULL DEFAULT '',
    remark         TEXT NOT NULL DEFAULT '',
    created_at     TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT chk_wallet_ledger_chain CHECK (
        amount <> 0
        AND balance_before >= 0
        AND balance_after >= 0
        AND balance_before + amount = balance_after
    ),
    UNIQUE (wallet_id, seq)
);
CREATE INDEX idx_wallet_ledger_user_seq ON wallet_ledger (user_id, seq DESC);
CREATE UNIQUE INDEX uq_wallet_ledger_consume_hold ON wallet_ledger (hold_id) WHERE kind = 'consume' AND hold_id IS NOT NULL;

CREATE TABLE billing_holds (
    id                     UUID PRIMARY KEY,
    wallet_id              UUID NOT NULL REFERENCES wallet_accounts(id) ON DELETE RESTRICT,
    user_id                UUID NOT NULL,
    request_key            VARCHAR(128) NOT NULL,
    request_digest         VARCHAR(64) NOT NULL,
    model_key              VARCHAR(64) NOT NULL,
    media_type             VARCHAR(16) NOT NULL,
    unit                   VARCHAR(24) NOT NULL DEFAULT 'per_1m_tokens',
    funding                VARCHAR(16) NOT NULL DEFAULT 'wallet' CHECK (funding IN ('wallet', 'free')),
    price_snapshot         JSONB NOT NULL DEFAULT '{}'::jsonb,
    reserved_yuan          NUMERIC(20, 6) NOT NULL DEFAULT 0 CHECK (reserved_yuan >= 0),
    outstanding_hold       NUMERIC(20, 6) NOT NULL DEFAULT 0 CHECK (outstanding_hold >= 0 AND outstanding_hold <= reserved_yuan),
    settled_yuan           NUMERIC(20, 6),
    cost_yuan              NUMERIC(20, 6),
    clamped_max_tokens     INTEGER NOT NULL DEFAULT 0,
    subscription_id        UUID,
    sub_cycle_portion_yuan NUMERIC(20, 6) NOT NULL DEFAULT 0,
    client_kind            VARCHAR(16) NOT NULL DEFAULT '',
    dispatched_at          TIMESTAMPTZ,
    state                  VARCHAR(24) NOT NULL DEFAULT 'reserved'
                           CHECK (state IN ('reserved', 'dispatched', 'pending_usage', 'settled', 'cancelled', 'review', 'released_review')),
    prompt_tokens          INTEGER NOT NULL DEFAULT 0,
    completion_tokens      INTEGER NOT NULL DEFAULT 0,
    cached_tokens          INTEGER NOT NULL DEFAULT 0,
    usage_units            NUMERIC(20, 6) NOT NULL DEFAULT 0,
    upstream_id            VARCHAR(128) NOT NULL DEFAULT '',
    reason_code            VARCHAR(64) NOT NULL DEFAULT '',
    expires_at             TIMESTAMPTZ NOT NULL,
    review_deadline        TIMESTAMPTZ NOT NULL,
    settled_at             TIMESTAMPTZ,
    created_at             TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at             TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (user_id, request_key)
);
CREATE INDEX idx_billing_holds_expiry ON billing_holds (state, expires_at);
CREATE INDEX idx_billing_holds_review ON billing_holds (state, review_deadline);

CREATE TABLE hold_events (
    id            UUID PRIMARY KEY,
    wallet_id     UUID NOT NULL REFERENCES wallet_accounts(id) ON DELETE RESTRICT,
    hold_id       UUID NOT NULL REFERENCES billing_holds(id) ON DELETE RESTRICT,
    seq           BIGINT NOT NULL,
    event_key     VARCHAR(128) UNIQUE NOT NULL,
    kind          VARCHAR(16) NOT NULL CHECK (kind IN ('reserve', 'release')),
    delta         NUMERIC(20, 6) NOT NULL,
    frozen_before NUMERIC(20, 6) NOT NULL,
    frozen_after  NUMERIC(20, 6) NOT NULL,
    reason_code   VARCHAR(64) NOT NULL DEFAULT '',
    created_at    TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT chk_hold_events_chain CHECK (
        delta <> 0
        AND frozen_before >= 0
        AND frozen_after >= 0
        AND frozen_before + delta = frozen_after
    ),
    UNIQUE (wallet_id, seq)
);

CREATE TABLE settlement_queue (
    id            UUID PRIMARY KEY,
    hold_id       UUID UNIQUE NOT NULL REFERENCES billing_holds(id) ON DELETE RESTRICT,
    payload       JSONB NOT NULL,
    attempts      INTEGER NOT NULL DEFAULT 0,
    state         VARCHAR(16) NOT NULL DEFAULT 'pending' CHECK (state IN ('pending', 'completed', 'failed')),
    last_error    TEXT NOT NULL DEFAULT '',
    next_retry_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    created_at    TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at    TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX idx_settlement_queue_poll ON settlement_queue (state, next_retry_at) WHERE state = 'pending';

CREATE TABLE plans (
    id                 UUID PRIMARY KEY,
    code               VARCHAR(32) UNIQUE NOT NULL,
    tier_level         INTEGER NOT NULL DEFAULT 0,
    name               VARCHAR(64) NOT NULL,
    name_i18n          JSONB NOT NULL DEFAULT '{}'::jsonb,
    description        TEXT NOT NULL DEFAULT '',
    description_i18n   JSONB NOT NULL DEFAULT '{}'::jsonb,
    duration_unit      VARCHAR(16) NOT NULL DEFAULT 'day' CHECK (duration_unit IN ('hour', 'day', 'lifetime')),
    duration_value     INTEGER NOT NULL DEFAULT 30 CHECK (duration_unit = 'lifetime' OR duration_value > 0),
    is_purchasable     BOOLEAN NOT NULL DEFAULT TRUE,
    price_yuan         NUMERIC(20, 6) NOT NULL DEFAULT 0 CHECK (price_yuan >= 0),
    promo_price_yuan   NUMERIC(20, 6) CHECK (promo_price_yuan IS NULL OR promo_price_yuan >= 0),
    promo_limit        INTEGER NOT NULL DEFAULT 0 CHECK (promo_limit >= 0),
    promo_reserved     INTEGER NOT NULL DEFAULT 0 CHECK (promo_reserved >= 0),
    promo_sold         INTEGER NOT NULL DEFAULT 0 CHECK (promo_sold >= 0),
    initial_grant_yuan NUMERIC(20, 6) NOT NULL DEFAULT 0 CHECK (initial_grant_yuan >= 0),
    cycle_grant_yuan   NUMERIC(20, 6) NOT NULL DEFAULT 0 CHECK (cycle_grant_yuan >= 0),
    grant_cycles_limit INTEGER NOT NULL DEFAULT 1 CHECK (grant_cycles_limit >= 0),
    entitlements       JSONB NOT NULL DEFAULT '{}'::jsonb,
    sort_order         INTEGER NOT NULL DEFAULT 0,
    is_recommended     BOOLEAN NOT NULL DEFAULT FALSE,
    is_active          BOOLEAN NOT NULL DEFAULT TRUE,
    created_at         TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at         TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE credit_packs (
    id             UUID PRIMARY KEY,
    code           VARCHAR(32) UNIQUE NOT NULL,
    name           VARCHAR(64) NOT NULL,
    name_i18n      JSONB NOT NULL DEFAULT '{}'::jsonb,
    amount_yuan    NUMERIC(20, 6) NOT NULL CHECK (amount_yuan > 0),
    bonus_yuan     NUMERIC(20, 6) NOT NULL DEFAULT 0 CHECK (bonus_yuan >= 0),
    price_yuan     NUMERIC(20, 6) NOT NULL CHECK (price_yuan > 0),
    min_tier_level INTEGER NOT NULL DEFAULT 0 CHECK (min_tier_level >= 0),
    sort_order     INTEGER NOT NULL DEFAULT 0,
    is_active      BOOLEAN NOT NULL DEFAULT TRUE,
    created_at     TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at     TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE subscriptions (
    id                          UUID PRIMARY KEY,
    user_id                     UUID NOT NULL,
    plan_code                   VARCHAR(32) NOT NULL,
    tier_level                  INTEGER NOT NULL DEFAULT 0,
    order_id                    UUID,
    paid_amount_yuan            NUMERIC(20, 6) NOT NULL DEFAULT 0 CHECK (paid_amount_yuan >= 0),
    source                      VARCHAR(24) NOT NULL DEFAULT 'order',
    status                      VARCHAR(16) NOT NULL DEFAULT 'active' CHECK (status IN ('active', 'expired', 'upgraded', 'revoked')),
    upgraded_to_id              UUID REFERENCES subscriptions(id),
    started_at                  TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    expires_at                  TIMESTAMPTZ,
    next_grant_at               TIMESTAMPTZ,
    max_grant_cycles            INTEGER NOT NULL DEFAULT 1 CHECK (max_grant_cycles >= 0),
    granted_cycles              INTEGER NOT NULL DEFAULT 0 CHECK (granted_cycles >= 0),
    total_granted_yuan          NUMERIC(20, 6) NOT NULL DEFAULT 0 CHECK (total_granted_yuan >= 0),
    current_cycle_grant_yuan    NUMERIC(20, 6) NOT NULL DEFAULT 0,
    current_cycle_consumed_yuan NUMERIC(20, 6) NOT NULL DEFAULT 0,
    rebind_used_count           INTEGER NOT NULL DEFAULT 0 CHECK (rebind_used_count >= 0),
    rebind_reset_at             TIMESTAMPTZ,
    created_at                  TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at                  TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT chk_subscriptions_grant_cycles CHECK (granted_cycles <= max_grant_cycles)
);
CREATE UNIQUE INDEX idx_subscriptions_single_active ON subscriptions(user_id) WHERE status = 'active';
CREATE INDEX idx_subscriptions_next_grant ON subscriptions(status, next_grant_at) WHERE status = 'active';

CREATE TABLE user_devices (
    id                 UUID PRIMARY KEY,
    user_id            UUID NOT NULL,
    device_fingerprint VARCHAR(128) NOT NULL,
    device_name        VARCHAR(128) NOT NULL DEFAULT '',
    platform           VARCHAR(32) NOT NULL DEFAULT '',
    is_active          BOOLEAN NOT NULL DEFAULT TRUE,
    bound_at           TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    last_seen_at       TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    unbound_at         TIMESTAMPTZ,
    UNIQUE (user_id, device_fingerprint)
);
CREATE INDEX idx_user_devices_active ON user_devices(user_id, is_active);

CREATE TABLE trial_device_claims (
    device_fingerprint VARCHAR(128) PRIMARY KEY,
    user_id            UUID NOT NULL,
    claim_ip           VARCHAR(64) NOT NULL DEFAULT '',
    claimed_at         TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE orders (
    id            UUID PRIMARY KEY,
    order_no      VARCHAR(64) UNIQUE NOT NULL,
    user_id       UUID NOT NULL,
    order_type    VARCHAR(24) NOT NULL,
    target_code   VARCHAR(64) NOT NULL,
    original_yuan NUMERIC(20, 6) NOT NULL DEFAULT 0,
    discount_yuan NUMERIC(20, 6) NOT NULL DEFAULT 0,
    payable_yuan  NUMERIC(20, 6) NOT NULL,
    is_promo      BOOLEAN NOT NULL DEFAULT FALSE,
    tos_version   VARCHAR(32) NOT NULL DEFAULT 'v1.0',
    pay_channel   VARCHAR(24) NOT NULL DEFAULT '',
    channel_tx_id VARCHAR(128) NOT NULL DEFAULT '',
    code_url      TEXT NOT NULL DEFAULT '',
    status        VARCHAR(16) NOT NULL DEFAULT 'pending' CHECK (status IN ('pending', 'paid', 'cancelled', 'expired', 'refunded')),
    expires_at    TIMESTAMPTZ NOT NULL,
    paid_at       TIMESTAMPTZ,
    refunded_at   TIMESTAMPTZ,
    refund_reason TEXT NOT NULL DEFAULT '',
    refund_tx_id  VARCHAR(128) NOT NULL DEFAULT '',
    created_at    TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at    TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE UNIQUE INDEX idx_orders_single_pending ON orders(user_id) WHERE status = 'pending';
CREATE INDEX idx_orders_user_created ON orders(user_id, created_at DESC);

CREATE TABLE redeem_codes (
    id          UUID PRIMARY KEY,
    batch_no    VARCHAR(64) NOT NULL,
    code_hash   VARCHAR(128) UNIQUE NOT NULL,
    reward_type VARCHAR(24) NOT NULL,
    plan_code   VARCHAR(32) NOT NULL DEFAULT '',
    grant_yuan  NUMERIC(20, 6) NOT NULL DEFAULT 0 CHECK (grant_yuan >= 0),
    max_uses    INTEGER NOT NULL DEFAULT 1 CHECK (max_uses > 0),
    used_count  INTEGER NOT NULL DEFAULT 0 CHECK (used_count >= 0),
    expires_at  TIMESTAMPTZ,
    is_active   BOOLEAN NOT NULL DEFAULT TRUE,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE redeem_logs (
    id             UUID PRIMARY KEY,
    redeem_code_id UUID NOT NULL REFERENCES redeem_codes(id) ON DELETE CASCADE,
    user_id        UUID NOT NULL,
    redeemed_ip    VARCHAR(64) NOT NULL DEFAULT '',
    created_at     TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (redeem_code_id, user_id)
);

CREATE TABLE invoice_requests (
    id          UUID PRIMARY KEY,
    user_id     UUID NOT NULL,
    order_no    VARCHAR(64) UNIQUE NOT NULL,
    title_type  VARCHAR(16) NOT NULL,
    title_name  VARCHAR(128) NOT NULL,
    tax_no      VARCHAR(64) NOT NULL DEFAULT '',
    amount_yuan NUMERIC(20, 6) NOT NULL CHECK (amount_yuan >= 0),
    email       VARCHAR(255) NOT NULL,
    status      VARCHAR(16) NOT NULL DEFAULT 'pending' CHECK (status IN ('pending', 'issued')),
    pdf_file_id VARCHAR(64) NOT NULL DEFAULT '',
    email_sent  BOOLEAN NOT NULL DEFAULT FALSE,
    email_error TEXT NOT NULL DEFAULT '',
    issued_at   TIMESTAMPTZ,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- ============================================================
-- 4. Gateway Domain (`provider_accounts`, `model_catalog`, `model_calls`)
-- ============================================================
CREATE TABLE provider_accounts (
    id                UUID PRIMARY KEY,
    modality          VARCHAR(16) NOT NULL DEFAULT 'text',
    provider_code     VARCHAR(64) NOT NULL,
    vendor_preset     VARCHAR(32) NOT NULL DEFAULT '',
    name              VARCHAR(64) NOT NULL,
    base_url          TEXT NOT NULL,
    encrypted_api_key TEXT NOT NULL,
    extra_config      JSONB NOT NULL DEFAULT '{}'::jsonb,
    priority          INTEGER NOT NULL DEFAULT 10,
    weight            INTEGER NOT NULL DEFAULT 100,
    qps_limit         INTEGER NOT NULL DEFAULT 10,
    cost_factor       NUMERIC(10, 4) NOT NULL DEFAULT 1.0000 CHECK (cost_factor > 0),
    supported_models  JSONB NOT NULL DEFAULT '[]'::jsonb,
    model_mapping     JSONB NOT NULL DEFAULT '{}'::jsonb,
    is_active         BOOLEAN NOT NULL DEFAULT TRUE,
    created_at        TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at        TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE model_catalog (
    id                      UUID PRIMARY KEY,
    model_key               VARCHAR(64) UNIQUE NOT NULL,
    display_name            VARCHAR(128) NOT NULL,
    media_type              VARCHAR(16) NOT NULL,
    provider_code           VARCHAR(64) NOT NULL DEFAULT '',
    script_id               VARCHAR(64) NOT NULL DEFAULT '',
    min_tier_level          INTEGER NOT NULL DEFAULT 0,
    pricing_rule            JSONB NOT NULL DEFAULT '{}'::jsonb,
    independent_pricing     BOOLEAN NOT NULL DEFAULT FALSE,
    follow_default_multiplier BOOLEAN NOT NULL DEFAULT TRUE,
    custom_multiplier       NUMERIC(10, 4) CHECK (custom_multiplier IS NULL OR custom_multiplier > 0),
    price_sync_source       VARCHAR(32) NOT NULL DEFAULT 'builtin_cn_catalog',
    price_updated_at        TIMESTAMPTZ,
    sort_order              INTEGER NOT NULL DEFAULT 0,
    is_active               BOOLEAN NOT NULL DEFAULT TRUE,
    created_at              TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at              TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE model_calls (
    id                UUID PRIMARY KEY,
    user_id           UUID NOT NULL,
    hold_id           UUID,
    idempotency_key   VARCHAR(128) NOT NULL,
    media_type        VARCHAR(16) NOT NULL,
    model_key         VARCHAR(64) NOT NULL,
    call_mode         VARCHAR(16) NOT NULL DEFAULT 'sync',
    channel_id        UUID REFERENCES provider_accounts(id) ON DELETE SET NULL,
    channel_name      VARCHAR(64) NOT NULL DEFAULT '',
    protocol          VARCHAR(64) NOT NULL DEFAULT '',
    upstream_model_id VARCHAR(128) NOT NULL DEFAULT '',
    upstream_task_id  VARCHAR(128) NOT NULL DEFAULT '',
    aux_lookup_id     VARCHAR(128) NOT NULL DEFAULT '',
    prompt_preview    TEXT NOT NULL DEFAULT '',
    media_url         TEXT NOT NULL DEFAULT '',
    prompt_tokens     INTEGER NOT NULL DEFAULT 0,
    completion_tokens INTEGER NOT NULL DEFAULT 0,
    cached_tokens     INTEGER NOT NULL DEFAULT 0,
    char_count        INTEGER NOT NULL DEFAULT 0,
    usage_units       NUMERIC(20, 6) NOT NULL DEFAULT 0,
    latency_ms        INTEGER NOT NULL DEFAULT 0,
    discount_rate     VARCHAR(16) NOT NULL DEFAULT '1.00',
    pricing_mode      VARCHAR(24) NOT NULL DEFAULT 'fixed',
    reserved_yuan     NUMERIC(20, 6) NOT NULL DEFAULT 0,
    settled_yuan      NUMERIC(20, 6) NOT NULL DEFAULT 0,
    cost_yuan         NUMERIC(20, 6) NOT NULL DEFAULT 0,
    status            VARCHAR(24) NOT NULL DEFAULT 'queued',
    billing_state     VARCHAR(24) NOT NULL DEFAULT 'reserved',
    error_code        VARCHAR(64) NOT NULL DEFAULT '',
    error_message     TEXT NOT NULL DEFAULT '',
    route_attempts    JSONB NOT NULL DEFAULT '[]'::jsonb,
    created_at        TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    finished_at       TIMESTAMPTZ,
    UNIQUE (user_id, idempotency_key)
);
CREATE INDEX idx_model_calls_user_created ON model_calls (user_id, created_at DESC);
CREATE INDEX idx_model_calls_media_created ON model_calls (media_type, created_at DESC);
CREATE INDEX idx_model_calls_upstream ON model_calls (user_id, upstream_task_id) WHERE upstream_task_id <> '';

-- ============================================================
-- 5. Content Domain (`community_canvases`, `likes`, `comments`, `prompt_templates`, `prompt_sources`, `announcements`, `moderation_records`)
-- ============================================================
CREATE TABLE community_canvases (
    id                UUID PRIMARY KEY,
    share_code        VARCHAR(24) UNIQUE NOT NULL,
    source_project_id VARCHAR(128) NOT NULL DEFAULT '',
    author_id         UUID NOT NULL,
    author_phone      VARCHAR(32) NOT NULL DEFAULT '',
    author_name       VARCHAR(64) NOT NULL DEFAULT '',
    is_official       BOOLEAN NOT NULL DEFAULT FALSE,
    title             VARCHAR(128) NOT NULL,
    summary           TEXT NOT NULL DEFAULT '',
    category          VARCHAR(32) NOT NULL DEFAULT '电商广告',
    aspect_ratio      VARCHAR(16) NOT NULL DEFAULT '9:16',
    cover_url         TEXT NOT NULL DEFAULT '',
    node_count        INTEGER NOT NULL DEFAULT 0 CHECK (node_count >= 0),
    connection_count  INTEGER NOT NULL DEFAULT 0 CHECK (connection_count >= 0),
    models_used       JSONB NOT NULL DEFAULT '[]'::jsonb,
    canvas_snapshot   JSONB NOT NULL DEFAULT '{}'::jsonb,
    visibility        VARCHAR(16) NOT NULL DEFAULT 'public' CHECK (visibility IN ('public', 'unlisted')),
    status            VARCHAR(16) NOT NULL DEFAULT 'published' CHECK (status IN ('published', 'hidden')),
    is_featured       BOOLEAN NOT NULL DEFAULT FALSE,
    like_count        INTEGER NOT NULL DEFAULT 0 CHECK (like_count >= 0),
    comment_count     INTEGER NOT NULL DEFAULT 0 CHECK (comment_count >= 0),
    remix_count       INTEGER NOT NULL DEFAULT 0 CHECK (remix_count >= 0),
    created_at        TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at        TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX idx_community_canvases_feed ON community_canvases (visibility, status, is_featured DESC, created_at DESC);
CREATE INDEX idx_community_canvases_author ON community_canvases (author_id, updated_at DESC);

CREATE TABLE community_canvas_likes (
    canvas_id  UUID NOT NULL REFERENCES community_canvases(id) ON DELETE CASCADE,
    user_id    UUID NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY (canvas_id, user_id)
);

CREATE TABLE community_canvas_comments (
    id           UUID PRIMARY KEY,
    canvas_id    UUID NOT NULL REFERENCES community_canvases(id) ON DELETE CASCADE,
    author_id    UUID NOT NULL,
    author_phone VARCHAR(32) NOT NULL DEFAULT '',
    author_name  VARCHAR(64) NOT NULL DEFAULT '',
    content      TEXT NOT NULL,
    parent_id    UUID,
    created_at   TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX idx_community_canvas_comments_canvas ON community_canvas_comments (canvas_id, created_at ASC);

CREATE TABLE prompt_templates (
    id           UUID PRIMARY KEY,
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

CREATE TABLE prompt_sources (
    id             UUID PRIMARY KEY,
    name           VARCHAR(128) NOT NULL,
    url            TEXT NOT NULL,
    homepage       TEXT NOT NULL DEFAULT '',
    category       VARCHAR(64) NOT NULL DEFAULT 'community',
    is_enabled     BOOLEAN NOT NULL DEFAULT TRUE,
    is_builtin     BOOLEAN NOT NULL DEFAULT FALSE,
    cached_count   INTEGER NOT NULL DEFAULT 0,
    last_synced_at TIMESTAMPTZ,
    last_error     TEXT NOT NULL DEFAULT '',
    created_at     TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at     TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE announcements (
    id           UUID PRIMARY KEY,
    title        VARCHAR(128) NOT NULL,
    title_i18n   JSONB NOT NULL DEFAULT '{}'::jsonb,
    content      TEXT NOT NULL,
    content_i18n JSONB NOT NULL DEFAULT '{}'::jsonb,
    is_active    BOOLEAN NOT NULL DEFAULT TRUE,
    starts_at    TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    ends_at      TIMESTAMPTZ,
    created_at   TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE moderation_records (
    id         UUID PRIMARY KEY,
    user_id    UUID,
    user_phone VARCHAR(32) NOT NULL DEFAULT '',
    content    TEXT NOT NULL,
    decision   VARCHAR(24) NOT NULL DEFAULT 'blocked',
    reason     TEXT NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX idx_moderation_records_created ON moderation_records(created_at DESC);

-- ============================================================
-- 6. File & Sync Domains (`upload_files`, `cloud_projects`)
-- ============================================================
CREATE TABLE upload_files (
    id           UUID PRIMARY KEY,
    user_id      UUID,
    storage      VARCHAR(16) NOT NULL CHECK (storage IN ('local', 'cos', 'oss')),
    scene        VARCHAR(32) NOT NULL DEFAULT 'temp30d'
                 CHECK (scene IN ('canvas_json', 'temp30d', 'community', 'avatar', 'invoice', 'release')),
    folder_path  VARCHAR(255) NOT NULL DEFAULT '/',
    object_key   TEXT NOT NULL,
    name         VARCHAR(255) NOT NULL DEFAULT '',
    content_type VARCHAR(128) NOT NULL DEFAULT 'application/octet-stream',
    size_bytes   BIGINT NOT NULL DEFAULT 0,
    sha256_hex   VARCHAR(64) NOT NULL DEFAULT '',
    expires_at   TIMESTAMPTZ,
    created_at   TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX idx_upload_files_user ON upload_files(user_id, created_at DESC);
CREATE INDEX idx_upload_files_scene_folder ON upload_files(scene, folder_path, created_at DESC);

CREATE TABLE cloud_projects (
    id           UUID PRIMARY KEY,
    user_id      UUID NOT NULL,
    project_key  VARCHAR(128) NOT NULL,
    title        VARCHAR(128) NOT NULL,
    storage      VARCHAR(16) NOT NULL DEFAULT 'local' CHECK (storage IN ('local', 'cos', 'oss')),
    snapshot_key TEXT NOT NULL,
    node_count   INTEGER NOT NULL DEFAULT 0,
    version      INTEGER NOT NULL DEFAULT 1,
    size_bytes   BIGINT NOT NULL DEFAULT 0,
    updated_at   TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    deleted_at   TIMESTAMPTZ,
    UNIQUE (user_id, project_key)
);
CREATE INDEX idx_cloud_projects_user ON cloud_projects(user_id, updated_at DESC);

-- ============================================================
-- 7. Deterministic RFC 9562 UUIDv7 Baseline Seed Data
-- ============================================================
INSERT INTO sys_configs (key, value_text, description) VALUES
    ('auth.register_enabled', 'true', '是否允许新用户通过手机号自助注册账号'),
    ('billing.display_mode', 'credits', '客户端金额展示单位：credits | cny'),
    ('billing.credits_per_yuan', '100', '每 1 元人民币对应的客户端展示积分数'),
    ('billing.new_user_welcome_yuan', '1.00', '新用户首次注册赠送的体验金额（元）'),
    ('pricing.global_multiplier', '2.00', '模型目录默认全局销售倍率'),
    ('pricing.usd_to_cny_rate', '7.25', '外部美元报价换算人民币汇率'),
    ('pricing.source', 'hybrid', '外部报价同步源：hybrid | models_dev | litellm | custom_newapi')
ON CONFLICT (key) DO NOTHING;

INSERT INTO plans (id, code, tier_level, name, name_i18n, duration_unit, duration_value, is_purchasable, price_yuan, promo_price_yuan, promo_limit, initial_grant_yuan, cycle_grant_yuan, grant_cycles_limit, entitlements, sort_order, is_recommended)
VALUES
('01940000-0000-7000-8000-000000000101', 'free', 0, '免费版', '{"zh-CN":"免费版","en-US":"Free"}', 'lifetime', 0, FALSE, 0, NULL, 0, 0, 0, 0, '{"byok_enabled":false,"mcp_enabled":true,"cli_enabled":true,"watermark_free":false,"max_devices":1,"max_device_rebinds":0,"max_concurrency":1,"cloud_sync_mb":128,"model_discount_rate":"1.00"}', 0, FALSE),
('01940000-0000-7000-8000-000000000102', 'trial_26h', 10, '新客 26 小时体验卡', '{"zh-CN":"新客 26 小时体验卡","en-US":"26h New User Trial"}', 'hour', 26, FALSE, 0, NULL, 0, 2.00, 0, 0, '{"byok_enabled":true,"mcp_enabled":true,"cli_enabled":true,"watermark_free":false,"max_devices":1,"max_device_rebinds":0,"max_concurrency":2,"cloud_sync_mb":256,"model_discount_rate":"1.00"}', 1, FALSE),
('01940000-0000-7000-8000-000000000103', 'monthly', 20, 'Pro 月付版', '{"zh-CN":"Pro 月付版","en-US":"Pro Monthly"}', 'day', 30, TRUE, 49.00, NULL, 0, 0, 10.00, 1, '{"byok_enabled":true,"mcp_enabled":true,"cli_enabled":true,"watermark_free":true,"max_devices":1,"max_device_rebinds":1,"max_concurrency":4,"cloud_sync_mb":1024,"model_discount_rate":"0.95"}', 2, FALSE),
('01940000-0000-7000-8000-000000000104', 'quarterly', 30, 'Pro 季付版', '{"zh-CN":"Pro 季付版","en-US":"Pro Quarterly"}', 'day', 90, TRUE, 129.00, NULL, 0, 0, 15.00, 3, '{"byok_enabled":true,"mcp_enabled":true,"cli_enabled":true,"watermark_free":true,"max_devices":2,"max_device_rebinds":2,"max_concurrency":6,"cloud_sync_mb":2048,"model_discount_rate":"0.90"}', 3, FALSE),
('01940000-0000-7000-8000-000000000105', 'yearly', 40, 'Studio 年付版', '{"zh-CN":"Studio 年付版","en-US":"Studio Yearly"}', 'day', 365, TRUE, 499.00, NULL, 0, 0, 25.00, 12, '{"byok_enabled":true,"mcp_enabled":true,"cli_enabled":true,"watermark_free":true,"max_devices":2,"max_device_rebinds":3,"max_concurrency":8,"cloud_sync_mb":4096,"model_discount_rate":"0.85"}', 4, TRUE),
('01940000-0000-7000-8000-000000000106', 'lifetime', 99, '永久权益授权版', '{"zh-CN":"永久权益授权版","en-US":"Lifetime License"}', 'lifetime', 0, TRUE, 1288.00, 888.00, 10, 50.00, 0, 0, '{"byok_enabled":true,"mcp_enabled":true,"cli_enabled":true,"watermark_free":true,"max_devices":3,"max_device_rebinds":3,"max_concurrency":8,"cloud_sync_mb":4096,"model_discount_rate":"0.85"}', 5, FALSE)
ON CONFLICT (code) DO NOTHING;

INSERT INTO credit_packs (id, code, name, name_i18n, amount_yuan, bonus_yuan, price_yuan, min_tier_level, sort_order, is_active)
VALUES
('01940000-0000-7000-8000-000000000201', 'pack_20', '¥20 轻量算力包', '{"zh-CN":"¥20 轻量算力包","en-US":"¥20 Starter Pack"}', 20.00, 0.00, 20.00, 0, 1, TRUE),
('01940000-0000-7000-8000-000000000202', 'pack_100', '¥100 创作算力包', '{"zh-CN":"¥100 创作算力包","en-US":"¥100 Creator Pack"}', 100.00, 10.00, 100.00, 0, 2, TRUE),
('01940000-0000-7000-8000-000000000203', 'pack_500', '¥500 工作室算力包', '{"zh-CN":"¥500 工作室算力包","en-US":"¥500 Studio Pack"}', 500.00, 80.00, 500.00, 20, 3, TRUE)
ON CONFLICT (code) DO NOTHING;

-- +goose Down
DROP TABLE IF EXISTS cloud_projects;
DROP TABLE IF EXISTS upload_files;
DROP TABLE IF EXISTS moderation_records;
DROP TABLE IF EXISTS announcements;
DROP TABLE IF EXISTS prompt_sources;
DROP TABLE IF EXISTS prompt_templates;
DROP TABLE IF EXISTS community_canvas_comments;
DROP TABLE IF EXISTS community_canvas_likes;
DROP TABLE IF EXISTS community_canvases;
DROP TABLE IF EXISTS model_calls;
DROP TABLE IF EXISTS model_catalog;
DROP TABLE IF EXISTS provider_accounts;
DROP TABLE IF EXISTS invoice_requests;
DROP TABLE IF EXISTS redeem_logs;
DROP TABLE IF EXISTS redeem_codes;
DROP TABLE IF EXISTS orders;
DROP TABLE IF EXISTS trial_device_claims;
DROP TABLE IF EXISTS user_devices;
DROP TABLE IF EXISTS subscriptions;
DROP TABLE IF EXISTS credit_packs;
DROP TABLE IF EXISTS plans;
DROP TABLE IF EXISTS settlement_queue;
DROP TABLE IF EXISTS hold_events;
DROP TABLE IF EXISTS billing_holds;
DROP TABLE IF EXISTS wallet_ledger;
DROP TABLE IF EXISTS wallet_accounts;
DROP TABLE IF EXISTS casbin_rule;
DROP TABLE IF EXISTS sys_roles;
DROP TABLE IF EXISTS users;
DROP TABLE IF EXISTS audit_logs;
DROP TABLE IF EXISTS app_releases;
DROP TABLE IF EXISTS sys_dict_items;
DROP TABLE IF EXISTS sys_dict_types;
DROP TABLE IF EXISTS sys_configs;
