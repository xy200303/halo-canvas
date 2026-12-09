-- +goose Up
-- Standard two-level Enterprise Data Dictionary (sys_dict_types + sys_dict_items)

CREATE TABLE IF NOT EXISTS sys_dict_types (
    code        VARCHAR(64) PRIMARY KEY,
    name        VARCHAR(64) NOT NULL,
    description TEXT NOT NULL DEFAULT '',
    is_builtin  BOOLEAN NOT NULL DEFAULT FALSE,
    is_active   BOOLEAN NOT NULL DEFAULT TRUE,
    sort_order  INTEGER NOT NULL DEFAULT 0,
    updated_at  TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE IF NOT EXISTS sys_dict_items (
    id          UUID PRIMARY KEY DEFAULT gen_random_uuid(),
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

CREATE INDEX IF NOT EXISTS idx_sys_dict_items_code_order ON sys_dict_items (dict_code, sort_order ASC);

INSERT INTO sys_dict_types (code, name, description, is_builtin, is_active, sort_order) VALUES
    ('prompt_source_category',   '外部词库渠道分类', '用于外部 JSON 词库订阅渠道的展示分类标签', TRUE, TRUE, 1),
    ('prompt_template_category', '官方提示词模板分类', '用于官方精选分镜与视觉提示词模板的场景分类', TRUE, TRUE, 2),
    ('media_modality',           '生成媒体模态', '模型目录与提示词模板支持的生成媒体模态', TRUE, TRUE, 3),
    ('model_resolution',         '模型分辨率规格', '视频与图像模型矩阵计价支持的分辨率规格', TRUE, TRUE, 4),
    ('provider_adapter',         '上游通道适配器', '模型网关支持的上游商业通道协议适配器', TRUE, TRUE, 5),
    ('release_platform',         '客户端发布平台', '桌面客户端安装包分发的目标操作系统平台', TRUE, TRUE, 6)
ON CONFLICT (code) DO NOTHING;

INSERT INTO sys_dict_items (dict_code, item_value, item_label, tag_color, sort_order, is_active) VALUES
    ('prompt_source_category', '社区精选', '社区精选', 'blue', 1, TRUE),
    ('prompt_source_category', '创意构图', '创意构图', 'purple', 2, TRUE),
    ('prompt_source_category', '影视分镜', '影视分镜', 'geekblue', 3, TRUE),
    ('prompt_source_category', '人像摄影', '人像摄影', 'cyan', 4, TRUE),
    ('prompt_source_category', '商业电商', '商业电商', 'gold', 5, TRUE),
    ('prompt_source_category', '动漫国风', '动漫国风', 'magenta', 6, TRUE),

    ('prompt_template_category', '影视分镜', '影视分镜', 'geekblue', 1, TRUE),
    ('prompt_template_category', '商业广告', '商业广告', 'gold', 2, TRUE),
    ('prompt_template_category', '连续短剧', '连续短剧', 'purple', 3, TRUE),
    ('prompt_template_category', '角色设定', '角色设定', 'cyan', 4, TRUE),
    ('prompt_template_category', '自然口播', '自然口播', 'green', 5, TRUE),
    ('prompt_template_category', '官方精选', '官方精选', 'blue', 6, TRUE),

    ('media_modality', 'video', '视频生成 (video)', 'blue', 1, TRUE),
    ('media_modality', 'image', '图像构图 (image)', 'purple', 2, TRUE),
    ('media_modality', 'audio', '口播配音 (audio)', 'cyan', 3, TRUE),
    ('media_modality', 'text',  '文本编剧 (text)', 'geekblue', 4, TRUE),
    ('media_modality', 'asr',   '语音转写 (asr)', 'default', 5, TRUE),

    ('model_resolution', '720p',      '720p 高清', 'default', 1, TRUE),
    ('model_resolution', '1080p',     '1080p 全高清', 'blue', 2, TRUE),
    ('model_resolution', '2K',        '2K 超清', 'geekblue', 3, TRUE),
    ('model_resolution', '4K',        '4K 影视级', 'gold', 4, TRUE),
    ('model_resolution', '1024x1024', '1024×1024 方形', 'default', 5, TRUE),
    ('model_resolution', '1536x864',  '1536×864 横画幅 16:9', 'default', 6, TRUE),
    ('model_resolution', '864x1536',  '864×1536 竖画幅 9:16', 'default', 7, TRUE),

    ('provider_adapter', 'volc_seedance',  '火山方舟 Seedance (volc_seedance)', 'blue', 1, TRUE),
    ('provider_adapter', 'kling_video',    '可灵商业通道 (kling_video)', 'purple', 2, TRUE),
    ('provider_adapter', 'flux_image',     'Flux 图像生成 (flux_image)', 'cyan', 3, TRUE),
    ('provider_adapter', 'minimax_tts',    'MiniMax Speech 语音 (minimax_tts)', 'green', 4, TRUE),
    ('provider_adapter', 'sensevoice_asr', 'SenseVoice 语音识别 (sensevoice_asr)', 'default', 5, TRUE),
    ('provider_adapter', 'openai_compat',  'OpenAI 兼容网关 (openai_compat)', 'geekblue', 6, TRUE),

    ('release_platform', 'win32',  'Windows x64 (win32)', 'blue', 1, TRUE),
    ('release_platform', 'darwin', 'macOS Apple Silicon / Intel (darwin)', 'geekblue', 2, TRUE),
    ('release_platform', 'linux',  'Linux x64 (linux)', 'default', 3, TRUE)
ON CONFLICT (dict_code, item_value) DO NOTHING;

-- +goose Down
DROP INDEX IF EXISTS idx_sys_dict_items_code_order;
DROP TABLE IF EXISTS sys_dict_items;
DROP TABLE IF EXISTS sys_dict_types;
