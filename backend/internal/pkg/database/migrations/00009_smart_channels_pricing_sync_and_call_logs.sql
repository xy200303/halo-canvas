-- +goose Up
-- Multi-Channel Smart Load Balancing, Public Benchmark Cost Auto-Sync, and Unified All-Modality Call Logs

-- 1. provider_accounts: modality classification, vendor preset metadata, priority, cost factor, supported models & mapping
ALTER TABLE provider_accounts
    ALTER COLUMN provider_code TYPE VARCHAR(64),
    ADD COLUMN modality         VARCHAR(16) NOT NULL DEFAULT 'text',
    ADD COLUMN vendor_preset    VARCHAR(32) NOT NULL DEFAULT '',
    ADD COLUMN priority         INTEGER NOT NULL DEFAULT 10,
    ADD COLUMN cost_factor      NUMERIC(10, 4) NOT NULL DEFAULT 1.0000 CHECK (cost_factor > 0),
    ADD COLUMN supported_models JSONB NOT NULL DEFAULT '[]'::jsonb,
    ADD COLUMN model_mapping    JSONB NOT NULL DEFAULT '{}'::jsonb;

-- 2. model_catalog: decouple mandatory single provider FK (multi-channel pool routing) + automatic multiplier pricing sync metadata
ALTER TABLE model_catalog
    ALTER COLUMN provider_account_id DROP NOT NULL,
    ADD COLUMN follow_default_multiplier BOOLEAN NOT NULL DEFAULT TRUE,
    ADD COLUMN custom_multiplier         NUMERIC(10, 4) CHECK (custom_multiplier IS NULL OR custom_multiplier > 0),
    ADD COLUMN price_sync_source         VARCHAR(32) NOT NULL DEFAULT 'builtin_cn_catalog',
    ADD COLUMN price_updated_at          TIMESTAMPTZ;

-- 3. generation_tasks: unified sync + async call records with routed channel, protocol, usage metrics, gross profit & retry trace
ALTER TABLE generation_tasks
    ADD COLUMN channel_id        UUID REFERENCES provider_accounts(id) ON DELETE SET NULL,
    ADD COLUMN channel_name      VARCHAR(64) NOT NULL DEFAULT '',
    ADD COLUMN protocol          VARCHAR(64) NOT NULL DEFAULT '',
    ADD COLUMN upstream_model_id VARCHAR(128) NOT NULL DEFAULT '',
    ADD COLUMN latency_ms        INTEGER NOT NULL DEFAULT 0,
    ADD COLUMN prompt_tokens     INTEGER NOT NULL DEFAULT 0,
    ADD COLUMN completion_tokens INTEGER NOT NULL DEFAULT 0,
    ADD COLUMN char_count        INTEGER NOT NULL DEFAULT 0,
    ADD COLUMN gross_profit_yuan NUMERIC(20, 6) NOT NULL DEFAULT 0,
    ADD COLUMN discount_rate     VARCHAR(16) NOT NULL DEFAULT '1.00',
    ADD COLUMN pricing_mode      VARCHAR(16) NOT NULL DEFAULT 'fixed',
    ADD COLUMN route_attempts    JSONB NOT NULL DEFAULT '[]'::jsonb;

CREATE INDEX IF NOT EXISTS idx_generation_tasks_media_created ON generation_tasks (media_type, created_at DESC);
CREATE INDEX IF NOT EXISTS idx_generation_tasks_channel_created ON generation_tasks (channel_id, created_at DESC);

-- 4. sys_configs: manual public cost sync source, USD exchange rate & per-modality default markup multipliers
INSERT INTO sys_configs (key, value_text, description, updated_at)
VALUES
    ('pricing_sync_source',     'hybrid', 'Public cost source: hybrid | models_dev | litellm | custom_newapi', NOW()),
    ('pricing_usd_to_cny_rate', '7.25',   'USD to CNY exchange rate used when importing USD public model prices', NOW()),
    ('pricing_mult_text',       '2.00',   'Default sale markup multiplier for text LLM models', NOW()),
    ('pricing_mult_image',      '2.50',   'Default sale markup multiplier for image generation models', NOW()),
    ('pricing_mult_video',      '2.20',   'Default sale markup multiplier for video generation models', NOW()),
    ('pricing_mult_audio',      '2.50',   'Default sale markup multiplier for audio TTS & ASR models', NOW())
ON CONFLICT (key) DO NOTHING;

-- 5. Expand built-in provider_adapter dictionary with all standardized protocols across text/image/video/audio
INSERT INTO sys_dict_items (dict_code, item_value, item_label, tag_color, sort_order, is_active) VALUES
    ('provider_adapter', 'openai_chat',          'OpenAI Chat Completions (/v1/chat/completions)', 'geekblue', 10, TRUE),
    ('provider_adapter', 'openai_responses',     'OpenAI Responses (/v1/responses)', 'blue', 11, TRUE),
    ('provider_adapter', 'anthropic_messages',   'Anthropic Messages (/v1/messages)', 'orange', 12, TRUE),
    ('provider_adapter', 'gemini_generate',      'Google Gemini GenerateContent (/v1beta/models)', 'cyan', 13, TRUE),
    ('provider_adapter', 'openai_images',        'OpenAI Images 通用生图 (/v1/images/generations)', 'purple', 20, TRUE),
    ('provider_adapter', 'gemini_image',         'Google Gemini / Imagen 原生生图', 'cyan', 21, TRUE),
    ('provider_adapter', 'volc_seedream_image',  '字节火山即梦 / 豆包生图协议', 'blue', 22, TRUE),
    ('provider_adapter', 'aliyun_wanx_image',    '阿里百炼通义万相生图协议', 'gold', 23, TRUE),
    ('provider_adapter', 'aliyun_wan_video',     '阿里百炼万相 Wan 视频协议 (/api/v1)', 'gold', 30, TRUE),
    ('provider_adapter', 'vidu_video',           '生数 Vidu 视频协议', 'purple', 31, TRUE),
    ('provider_adapter', 'minimax_hailuo_video', 'MiniMax 海螺视频协议', 'magenta', 32, TRUE),
    ('provider_adapter', 'openai_sora_video',    'OpenAI Videos (Sora) 视频协议', 'geekblue', 33, TRUE),
    ('provider_adapter', 'gemini_veo_video',     'Google Veo 视频协议', 'cyan', 34, TRUE),
    ('provider_adapter', 'openai_speech',        'OpenAI Speech 通用 TTS (/v1/audio/speech)', 'green', 40, TRUE),
    ('provider_adapter', 'aliyun_cosyvoice',     '阿里百炼 CosyVoice / Qwen-TTS 协议', 'gold', 41, TRUE),
    ('provider_adapter', 'volc_openspeech',      '字节火山豆包语音合成 / 声音复刻协议', 'blue', 42, TRUE)
ON CONFLICT (dict_code, item_value) DO NOTHING;

-- +goose Down
DELETE FROM sys_dict_items
WHERE dict_code = 'provider_adapter'
  AND item_value IN (
      'openai_chat', 'openai_responses', 'anthropic_messages', 'gemini_generate',
      'openai_images', 'gemini_image', 'volc_seedream_image', 'aliyun_wanx_image',
      'aliyun_wan_video', 'vidu_video', 'minimax_hailuo_video', 'openai_sora_video', 'gemini_veo_video',
      'openai_speech', 'aliyun_cosyvoice', 'volc_openspeech'
  );

DELETE FROM sys_configs
WHERE key IN (
    'pricing_sync_source', 'pricing_usd_to_cny_rate',
    'pricing_mult_text', 'pricing_mult_image', 'pricing_mult_video', 'pricing_mult_audio'
);

DROP INDEX IF EXISTS idx_generation_tasks_channel_created;
DROP INDEX IF EXISTS idx_generation_tasks_media_created;

ALTER TABLE generation_tasks
    DROP COLUMN IF EXISTS route_attempts,
    DROP COLUMN IF EXISTS pricing_mode,
    DROP COLUMN IF EXISTS discount_rate,
    DROP COLUMN IF EXISTS gross_profit_yuan,
    DROP COLUMN IF EXISTS char_count,
    DROP COLUMN IF EXISTS completion_tokens,
    DROP COLUMN IF EXISTS prompt_tokens,
    DROP COLUMN IF EXISTS latency_ms,
    DROP COLUMN IF EXISTS upstream_model_id,
    DROP COLUMN IF EXISTS protocol,
    DROP COLUMN IF EXISTS channel_name,
    DROP COLUMN IF EXISTS channel_id;

ALTER TABLE model_catalog
    DROP COLUMN IF EXISTS price_updated_at,
    DROP COLUMN IF EXISTS price_sync_source,
    DROP COLUMN IF EXISTS custom_multiplier,
    DROP COLUMN IF EXISTS follow_default_multiplier;

ALTER TABLE provider_accounts
    DROP COLUMN IF EXISTS model_mapping,
    DROP COLUMN IF EXISTS supported_models,
    DROP COLUMN IF EXISTS cost_factor,
    DROP COLUMN IF EXISTS priority,
    DROP COLUMN IF EXISTS vendor_preset,
    DROP COLUMN IF EXISTS modality,
    ALTER COLUMN provider_code TYPE VARCHAR(32);
