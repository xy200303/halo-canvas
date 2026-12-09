-- +goose Up
-- Unified Decimal CNY (NUMERIC(20, 6)) & Single-Bucket Non-Expiring Wallet Migration

-- 1. plans: fen / credits -> NUMERIC(20, 6) yuan (preserve finite grant_cycles_limit invariant)
ALTER TABLE plans
    ADD COLUMN price_yuan         NUMERIC(20, 6) NOT NULL DEFAULT 0 CHECK (price_yuan >= 0),
    ADD COLUMN promo_price_yuan   NUMERIC(20, 6) CHECK (promo_price_yuan IS NULL OR promo_price_yuan >= 0),
    ADD COLUMN initial_grant_yuan NUMERIC(20, 6) NOT NULL DEFAULT 0 CHECK (initial_grant_yuan >= 0),
    ADD COLUMN cycle_grant_yuan   NUMERIC(20, 6) NOT NULL DEFAULT 0 CHECK (cycle_grant_yuan >= 0);

UPDATE plans
SET price_yuan         = ROUND(price_fen::numeric / 100.0, 6),
    promo_price_yuan   = CASE WHEN promo_price_fen IS NULL THEN NULL ELSE ROUND(promo_price_fen::numeric / 100.0, 6) END,
    initial_grant_yuan = ROUND(initial_grant_credits::numeric / 100.0, 6),
    cycle_grant_yuan   = ROUND(cycle_grant_credits::numeric / 100.0, 6);

ALTER TABLE plans
    DROP COLUMN price_fen,
    DROP COLUMN promo_price_fen,
    DROP COLUMN initial_grant_credits,
    DROP COLUMN initial_grant_valid_days,
    DROP COLUMN cycle_grant_credits;

-- 2. credit_packs (top-up packs): fen / credits -> NUMERIC(20, 6) yuan
ALTER TABLE credit_packs
    ADD COLUMN price_yuan  NUMERIC(20, 6) NOT NULL DEFAULT 0.01 CHECK (price_yuan > 0),
    ADD COLUMN amount_yuan NUMERIC(20, 6) NOT NULL DEFAULT 0.01 CHECK (amount_yuan > 0),
    ADD COLUMN bonus_yuan  NUMERIC(20, 6) NOT NULL DEFAULT 0 CHECK (bonus_yuan >= 0);

UPDATE credit_packs
SET price_yuan  = ROUND(price_fen::numeric / 100.0, 6),
    amount_yuan = ROUND(credits::numeric / 100.0, 6),
    bonus_yuan  = ROUND(bonus_credits::numeric / 100.0, 6);

ALTER TABLE credit_packs
    DROP COLUMN credits,
    DROP COLUMN bonus_credits,
    DROP COLUMN price_fen;

-- 3. subscriptions: paid_amount_yuan & total_granted_yuan (keep chk_subscriptions_grant_cycles intact)
ALTER TABLE subscriptions
    ADD COLUMN paid_amount_yuan   NUMERIC(20, 6) NOT NULL DEFAULT 0 CHECK (paid_amount_yuan >= 0),
    ADD COLUMN total_granted_yuan NUMERIC(20, 6) NOT NULL DEFAULT 0 CHECK (total_granted_yuan >= 0);

UPDATE subscriptions
SET paid_amount_yuan   = ROUND(paid_amount_fen::numeric / 100.0, 6),
    total_granted_yuan = ROUND(total_granted_credits::numeric / 100.0, 6);

ALTER TABLE subscriptions
    DROP COLUMN paid_amount_fen,
    DROP COLUMN total_granted_credits;

-- 4. orders: original_yuan, discount_yuan, payable_yuan
ALTER TABLE orders
    ADD COLUMN original_yuan NUMERIC(20, 6) NOT NULL DEFAULT 0,
    ADD COLUMN discount_yuan NUMERIC(20, 6) NOT NULL DEFAULT 0,
    ADD COLUMN payable_yuan  NUMERIC(20, 6) NOT NULL DEFAULT 0;

UPDATE orders
SET original_yuan = ROUND(original_fen::numeric / 100.0, 6),
    discount_yuan = ROUND(discount_fen::numeric / 100.0, 6),
    payable_yuan  = ROUND(payable_fen::numeric / 100.0, 6);

ALTER TABLE orders
    DROP COLUMN original_fen,
    DROP COLUMN discount_fen,
    DROP COLUMN payable_fen;

-- 5. credit_wallets: merge dual buckets into single-bucket non-expiring CNY wallet
ALTER TABLE credit_wallets
    ADD COLUMN available_yuan NUMERIC(20, 6) NOT NULL DEFAULT 0 CHECK (available_yuan >= 0),
    ADD COLUMN frozen_yuan    NUMERIC(20, 6) NOT NULL DEFAULT 0 CHECK (frozen_yuan >= 0),
    ADD COLUMN debt_yuan      NUMERIC(20, 6) NOT NULL DEFAULT 0 CHECK (debt_yuan >= 0);

UPDATE credit_wallets
SET available_yuan = ROUND((grant_available + topup_available)::numeric / 100.0, 6),
    frozen_yuan    = ROUND((grant_frozen + topup_frozen)::numeric / 100.0, 6),
    debt_yuan      = ROUND(debt_credits::numeric / 100.0, 6);

ALTER TABLE credit_wallets
    DROP COLUMN grant_available,
    DROP COLUMN grant_frozen,
    DROP COLUMN topup_available,
    DROP COLUMN topup_frozen,
    DROP COLUMN debt_credits;

DROP TABLE IF EXISTS credit_grants;

-- 6. credit_holds: single-bucket hold amount_yuan
ALTER TABLE credit_holds
    ADD COLUMN amount_yuan NUMERIC(20, 6) NOT NULL DEFAULT 0 CHECK (amount_yuan >= 0);

UPDATE credit_holds
SET amount_yuan = ROUND((grant_amount + topup_amount)::numeric / 100.0, 6);

ALTER TABLE credit_holds
    DROP COLUMN grant_amount,
    DROP COLUMN topup_amount,
    DROP COLUMN batch_allocations;

-- 7. credit_ledger: single-bucket delta_yuan & balance_after_yuan
ALTER TABLE credit_ledger
    ADD COLUMN delta_yuan         NUMERIC(20, 6) NOT NULL DEFAULT 0,
    ADD COLUMN balance_after_yuan NUMERIC(20, 6) NOT NULL DEFAULT 0;

UPDATE credit_ledger
SET delta_yuan         = ROUND(delta::numeric / 100.0, 6),
    balance_after_yuan = ROUND(balance_after::numeric / 100.0, 6);

ALTER TABLE credit_ledger
    DROP COLUMN bucket,
    DROP COLUMN delta,
    DROP COLUMN balance_after;

-- 8. redeem_codes & invoice_requests
ALTER TABLE redeem_codes
    ADD COLUMN grant_yuan NUMERIC(20, 6) NOT NULL DEFAULT 0 CHECK (grant_yuan >= 0);

UPDATE redeem_codes
SET grant_yuan = ROUND(grant_credits::numeric / 100.0, 6);

ALTER TABLE redeem_codes
    DROP COLUMN grant_credits,
    DROP COLUMN credits_valid_days;

ALTER TABLE invoice_requests
    ADD COLUMN amount_yuan NUMERIC(20, 6) NOT NULL DEFAULT 0;

UPDATE invoice_requests
SET amount_yuan = ROUND(amount_fen::numeric / 100.0, 6);

ALTER TABLE invoice_requests
    DROP COLUMN amount_fen;

-- 9. generation_tasks: estimated_yuan, charged_yuan, upstream_cost_yuan
ALTER TABLE generation_tasks
    ADD COLUMN estimated_yuan     NUMERIC(20, 6) NOT NULL DEFAULT 0,
    ADD COLUMN charged_yuan       NUMERIC(20, 6) NOT NULL DEFAULT 0,
    ADD COLUMN upstream_cost_yuan NUMERIC(20, 6) NOT NULL DEFAULT 0;

UPDATE generation_tasks
SET estimated_yuan = ROUND(estimated_credits::numeric / 100.0, 6),
    charged_yuan   = ROUND(charged_credits::numeric / 100.0, 6);

ALTER TABLE generation_tasks
    DROP COLUMN estimated_credits,
    DROP COLUMN charged_credits;

-- 10. sys_configs: CNY welcome/trial amounts & client display unit config
DELETE FROM sys_configs WHERE key = 'new_user_welcome_credits';

INSERT INTO sys_configs (key, value_text, description, updated_at)
VALUES
    ('new_user_welcome_yuan', '1.00', 'Welcome balance (CNY) granted upon new phone registration', NOW()),
    ('default_trial_yuan', '2.00', 'Trial balance (CNY) granted with new user 26h trial card', NOW()),
    ('billing_display_mode', 'credits', 'Desktop client billing unit display mode: credits or cny', NOW()),
    ('credits_per_yuan', '100', 'Client display conversion ratio: 1 CNY = X credits', NOW())
ON CONFLICT (key) DO NOTHING;

-- +goose Down
DELETE FROM sys_configs WHERE key IN ('new_user_welcome_yuan', 'default_trial_yuan', 'billing_display_mode', 'credits_per_yuan');
INSERT INTO sys_configs (key, value_text, description, updated_at)
VALUES ('new_user_welcome_credits', '50', 'Welcome grant credits automatically issued upon new phone registration', NOW())
ON CONFLICT (key) DO NOTHING;

ALTER TABLE generation_tasks
    ADD COLUMN estimated_credits BIGINT NOT NULL DEFAULT 0,
    ADD COLUMN charged_credits   BIGINT NOT NULL DEFAULT 0;
UPDATE generation_tasks
SET estimated_credits = ROUND(estimated_yuan * 100)::bigint,
    charged_credits   = ROUND(charged_yuan * 100)::bigint;
ALTER TABLE generation_tasks
    DROP COLUMN estimated_yuan,
    DROP COLUMN charged_yuan,
    DROP COLUMN upstream_cost_yuan;

ALTER TABLE invoice_requests ADD COLUMN amount_fen INTEGER NOT NULL DEFAULT 0;
UPDATE invoice_requests SET amount_fen = ROUND(amount_yuan * 100)::integer;
ALTER TABLE invoice_requests DROP COLUMN amount_yuan;

ALTER TABLE redeem_codes
    ADD COLUMN grant_credits      BIGINT NOT NULL DEFAULT 0,
    ADD COLUMN credits_valid_days INTEGER;
UPDATE redeem_codes SET grant_credits = ROUND(grant_yuan * 100)::bigint;
ALTER TABLE redeem_codes DROP COLUMN grant_yuan;

ALTER TABLE credit_ledger
    ADD COLUMN bucket        VARCHAR(16) NOT NULL DEFAULT 'topup',
    ADD COLUMN delta         BIGINT NOT NULL DEFAULT 0,
    ADD COLUMN balance_after BIGINT NOT NULL DEFAULT 0;
UPDATE credit_ledger
SET delta         = ROUND(delta_yuan * 100)::bigint,
    balance_after = ROUND(balance_after_yuan * 100)::bigint;
ALTER TABLE credit_ledger
    DROP COLUMN delta_yuan,
    DROP COLUMN balance_after_yuan;

ALTER TABLE credit_holds
    ADD COLUMN grant_amount      BIGINT NOT NULL DEFAULT 0,
    ADD COLUMN topup_amount      BIGINT NOT NULL DEFAULT 0,
    ADD COLUMN batch_allocations JSONB NOT NULL DEFAULT '[]'::jsonb;
UPDATE credit_holds SET topup_amount = ROUND(amount_yuan * 100)::bigint;
ALTER TABLE credit_holds DROP COLUMN amount_yuan;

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

ALTER TABLE credit_wallets
    ADD COLUMN grant_available BIGINT NOT NULL DEFAULT 0 CHECK (grant_available >= 0),
    ADD COLUMN grant_frozen    BIGINT NOT NULL DEFAULT 0 CHECK (grant_frozen >= 0),
    ADD COLUMN topup_available BIGINT NOT NULL DEFAULT 0 CHECK (topup_available >= 0),
    ADD COLUMN topup_frozen    BIGINT NOT NULL DEFAULT 0 CHECK (topup_frozen >= 0),
    ADD COLUMN debt_credits    BIGINT NOT NULL DEFAULT 0 CHECK (debt_credits >= 0);
UPDATE credit_wallets
SET topup_available = ROUND(available_yuan * 100)::bigint,
    topup_frozen    = ROUND(frozen_yuan * 100)::bigint,
    debt_credits    = ROUND(debt_yuan * 100)::bigint;
ALTER TABLE credit_wallets
    DROP COLUMN available_yuan,
    DROP COLUMN frozen_yuan,
    DROP COLUMN debt_yuan;

ALTER TABLE orders
    ADD COLUMN original_fen INTEGER NOT NULL DEFAULT 0,
    ADD COLUMN discount_fen INTEGER NOT NULL DEFAULT 0,
    ADD COLUMN payable_fen  INTEGER NOT NULL DEFAULT 0;
UPDATE orders
SET original_fen = ROUND(original_yuan * 100)::integer,
    discount_fen = ROUND(discount_yuan * 100)::integer,
    payable_fen  = ROUND(payable_yuan * 100)::integer;
ALTER TABLE orders
    DROP COLUMN original_yuan,
    DROP COLUMN discount_yuan,
    DROP COLUMN payable_yuan;

ALTER TABLE subscriptions
    ADD COLUMN paid_amount_fen       INTEGER NOT NULL DEFAULT 0 CHECK (paid_amount_fen >= 0),
    ADD COLUMN total_granted_credits BIGINT NOT NULL DEFAULT 0 CHECK (total_granted_credits >= 0);
UPDATE subscriptions
SET paid_amount_fen       = ROUND(paid_amount_yuan * 100)::integer,
    total_granted_credits = ROUND(total_granted_yuan * 100)::bigint;
ALTER TABLE subscriptions
    DROP COLUMN paid_amount_yuan,
    DROP COLUMN total_granted_yuan;

ALTER TABLE credit_packs
    ADD COLUMN credits       BIGINT NOT NULL DEFAULT 100 CHECK (credits > 0),
    ADD COLUMN bonus_credits BIGINT NOT NULL DEFAULT 0 CHECK (bonus_credits >= 0),
    ADD COLUMN price_fen     INTEGER NOT NULL DEFAULT 100 CHECK (price_fen > 0);
UPDATE credit_packs
SET price_fen     = ROUND(price_yuan * 100)::integer,
    credits       = ROUND(amount_yuan * 100)::bigint,
    bonus_credits = ROUND(bonus_yuan * 100)::bigint;
ALTER TABLE credit_packs
    DROP COLUMN price_yuan,
    DROP COLUMN amount_yuan,
    DROP COLUMN bonus_yuan;

ALTER TABLE plans
    ADD COLUMN price_fen                INTEGER NOT NULL DEFAULT 0 CHECK (price_fen >= 0),
    ADD COLUMN promo_price_fen          INTEGER CHECK (promo_price_fen IS NULL OR promo_price_fen >= 0),
    ADD COLUMN initial_grant_credits    BIGINT NOT NULL DEFAULT 0 CHECK (initial_grant_credits >= 0),
    ADD COLUMN initial_grant_valid_days INTEGER NOT NULL DEFAULT 30 CHECK (initial_grant_valid_days > 0),
    ADD COLUMN cycle_grant_credits      BIGINT NOT NULL DEFAULT 0 CHECK (cycle_grant_credits >= 0);
UPDATE plans
SET price_fen             = ROUND(price_yuan * 100)::integer,
    promo_price_fen       = CASE WHEN promo_price_yuan IS NULL THEN NULL ELSE ROUND(promo_price_yuan * 100)::integer END,
    initial_grant_credits = ROUND(initial_grant_yuan * 100)::bigint,
    cycle_grant_credits   = ROUND(cycle_grant_yuan * 100)::bigint;
ALTER TABLE plans
    DROP COLUMN price_yuan,
    DROP COLUMN promo_price_yuan,
    DROP COLUMN initial_grant_yuan,
    DROP COLUMN cycle_grant_yuan;
