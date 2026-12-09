-- +goose Up
-- Upgrade 4-modality model gateway to 6 task-capability categories:
-- text (文本) | image (生图) | video (生视频) | tts (语音合成) | music (音频生成) | asr (语音识别)

-- 1. Migrate legacy 'audio' category to 'tts' where pricing is per-char or protocol is TTS, keeping ASR as 'asr'
UPDATE provider_accounts
SET modality = CASE
    WHEN provider_code IN ('sensevoice_asr', 'openai_transcriptions', 'aliyun_paraformer_asr', 'volc_auc_asr') THEN 'asr'
    WHEN provider_code IN ('suno_music', 'minimax_music', 'elevenlabs_sfx', 'fal_audio_gen') THEN 'music'
    ELSE 'tts'
END
WHERE modality = 'audio';

UPDATE model_catalog
SET media_type = CASE
    WHEN model_key LIKE '%asr%' OR model_key LIKE '%whisper%' OR model_key LIKE '%paraformer%' THEN 'asr'
    WHEN model_key LIKE '%suno%' OR model_key LIKE '%music%' OR model_key LIKE '%sfx%' THEN 'music'
    ELSE 'tts'
END
WHERE media_type = 'audio';

-- 2. sys_configs: dedicated default markup multipliers for tts, music, and asr
INSERT INTO sys_configs (key, value_text, description, updated_at)
VALUES
    ('pricing_mult_tts',   '2.50', 'Default sale markup multiplier for TTS & voice cloning models', NOW()),
    ('pricing_mult_music', '2.20', 'Default sale markup multiplier for music & SFX audio generation models', NOW()),
    ('pricing_mult_asr',   '2.00', 'Default sale markup multiplier for ASR speech-to-text models', NOW())
ON CONFLICT (key) DO NOTHING;

-- 3. Refresh media_modality & expand provider_adapter dictionary items for all 6 categories
INSERT INTO sys_dict_items (dict_code, item_value, item_label, tag_color, sort_order, is_active) VALUES
    ('media_modality', 'text',  '文本模型', 'geekblue', 1, TRUE),
    ('media_modality', 'image', '生图模型', 'purple',   2, TRUE),
    ('media_modality', 'video', '生视频模型', 'blue',   3, TRUE),
    ('media_modality', 'tts',   '语音合成', 'cyan',     4, TRUE),
    ('media_modality', 'music', '音频生成', 'magenta',  5, TRUE),
    ('media_modality', 'asr',   '语音识别', 'green',    6, TRUE),
    ('provider_adapter', 'elevenlabs_tts',        'ElevenLabs Text-to-Speech 协议 (/v1/text-to-speech)', 'cyan', 43, TRUE),
    ('provider_adapter', 'suno_music',            'Suno 音乐生成异步协议 (/suno/submit/music)', 'magenta', 50, TRUE),
    ('provider_adapter', 'minimax_music',         'MiniMax Music 配乐生成协议 (/v1/music_generation)', 'magenta', 51, TRUE),
    ('provider_adapter', 'elevenlabs_sfx',        'ElevenLabs Sound Effects 音效生成协议 (/v1/sound-generation)', 'purple', 52, TRUE),
    ('provider_adapter', 'fal_audio_gen',         'Fal.ai / Stable Audio 通用音频生成协议', 'geekblue', 53, TRUE),
    ('provider_adapter', 'openai_transcriptions', 'OpenAI Transcriptions 通用语音识别 (/v1/audio/transcriptions)', 'green', 60, TRUE),
    ('provider_adapter', 'aliyun_paraformer_asr', '阿里百炼 SenseVoice / Paraformer 语音识别协议', 'gold', 61, TRUE),
    ('provider_adapter', 'volc_auc_asr',          '字节火山大模型录音识别协议 (/api/v3/auc)', 'blue', 62, TRUE)
ON CONFLICT (dict_code, item_value) DO UPDATE
SET item_label = EXCLUDED.item_label,
    tag_color  = EXCLUDED.tag_color,
    sort_order = EXCLUDED.sort_order,
    updated_at = NOW();

-- +goose Down
DELETE FROM sys_dict_items
WHERE (dict_code = 'media_modality' AND item_value IN ('tts', 'music'))
   OR (dict_code = 'provider_adapter' AND item_value IN (
       'elevenlabs_tts',
       'suno_music', 'minimax_music', 'elevenlabs_sfx', 'fal_audio_gen',
       'openai_transcriptions', 'aliyun_paraformer_asr', 'volc_auc_asr'
   ));

DELETE FROM sys_configs
WHERE key IN ('pricing_mult_tts', 'pricing_mult_music', 'pricing_mult_asr');

UPDATE model_catalog SET media_type = 'audio' WHERE media_type IN ('tts', 'music');
UPDATE provider_accounts SET modality = 'audio' WHERE modality IN ('tts', 'music', 'asr');
