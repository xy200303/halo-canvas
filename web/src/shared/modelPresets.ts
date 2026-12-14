export type ModalityKey = 'text' | 'image' | 'video' | 'tts' | 'music' | 'asr';

export const MODALITY_TABS: Array<{
  key: ModalityKey;
  label: string;
  shortLabel: string;
  tagColor: string;
  defaultPricingMode: 'token' | 'fixed' | 'matrix' | 'char';
}> = [
  { key: 'text', label: '文本模型', shortLabel: '文本', tagColor: 'geekblue', defaultPricingMode: 'token' },
  { key: 'image', label: '生图模型', shortLabel: '生图', tagColor: 'purple', defaultPricingMode: 'fixed' },
  { key: 'video', label: '生视频模型', shortLabel: '生视频', tagColor: 'blue', defaultPricingMode: 'matrix' },
  { key: 'tts', label: '语音合成', shortLabel: '配音', tagColor: 'cyan', defaultPricingMode: 'char' },
  { key: 'music', label: '音频生成', shortLabel: '音频', tagColor: 'magenta', defaultPricingMode: 'fixed' },
  { key: 'asr', label: '语音识别', shortLabel: '识别', tagColor: 'green', defaultPricingMode: 'fixed' },
];

export function isModalityKey(raw?: string | null): raw is ModalityKey {
  return raw === 'text' || raw === 'image' || raw === 'video' || raw === 'tts' || raw === 'music' || raw === 'asr';
}

export function normalizeModalityKey(mediaType?: string | null): ModalityKey {
  const raw = (mediaType || '').toLowerCase().trim();
  if (raw === 'image' || raw === 'img') return 'image';
  if (raw === 'video') return 'video';
  if (raw === 'music' || raw === 'sfx' || raw === 'bgm' || raw === 'audio_gen') return 'music';
  if (raw === 'asr' || raw === 'stt' || raw === 'transcribe' || raw === 'transcription') return 'asr';
  if (raw === 'tts' || raw === 'speech' || raw === 'voice' || raw === 'audio') return 'tts';
  return 'text';
}

export interface ProtocolSpecDTO {
  code: string;
  modality: ModalityKey;
  execution_mode?: 'sync' | 'async';
  icon_brand?: string;
  name: string;
  endpoint_hint: string;
  description: string;
}

export interface ChannelPresetSpecDTO {
  id: string;
  modality: ModalityKey;
  icon_brand?: string;
  vendor_name: string;
  default_channel_name: string;
  default_protocol: string;
  default_base_url: string;
  console_location: string;
  console_url: string;
  docs_url: string;
  setup_notes: string;
  recommended_models: string[];
}

export interface PresetsCatalogDTO {
  protocols: ProtocolSpecDTO[];
  presets: ChannelPresetSpecDTO[];
}

export interface PricingMatrixRowDTO {
  resolution: string;
  duration_sec: number;
  price_yuan: string;
  upstream_cost_yuan: string;
  min_tier_level?: number;
}

export interface PricingRuleDTO {
  mode: 'fixed' | 'matrix' | 'token' | 'char';
  base_price_yuan?: string;
  upstream_cost_yuan?: string;
  rules?: PricingMatrixRowDTO[];
  input_price_per_m_yuan?: string;
  output_price_per_m_yuan?: string;
  upstream_input_cost_per_m_yuan?: string;
  upstream_output_cost_per_m_yuan?: string;
  fallback_price_yuan?: string;
  price_per_k_chars_yuan?: string;
  upstream_cost_per_k_chars_yuan?: string;
  min_charge_yuan?: string;
}

export interface PublicModelBenchmarkDTO {
  model_key: string;
  aliases?: string[];
  display_name: string;
  modality: ModalityKey;
  vendor: string;
  default_protocol: string;
  pricing_mode: 'token' | 'fixed' | 'matrix' | 'char';
  upstream_cost_yuan: string;
  upstream_input_cost_per_m_yuan: string;
  upstream_output_cost_per_m_yuan: string;
  upstream_cost_per_k_chars_yuan: string;
  matrix_costs?: PricingMatrixRowDTO[];
  source: string;
}

export interface PricingSyncConfigDTO {
  price_source: 'hybrid' | 'models_dev' | 'litellm' | 'custom_newapi';
  custom_pricing_url: string;
  usd_to_cny_rate: string;
  text_multiplier: string;
  image_multiplier: string;
  video_multiplier: string;
  tts_multiplier: string;
  music_multiplier: string;
  asr_multiplier: string;
  audio_multiplier?: string;
  last_synced_at?: string;
  last_synced_count?: number;
  last_sync_message?: string;
}

export interface ModelPriceDiffDTO {
  model_key: string;
  display_name: string;
  media_type: string;
  pricing_mode: string;
  benchmark_source: string;
  applied_multiplier: string;
  has_conflict: boolean;
  conflict_reason?: string;
  old_cost_summary: string;
  old_price_summary: string;
  new_cost_summary: string;
  new_price_summary: string;
  old_rule: PricingRuleDTO;
  new_rule: PricingRuleDTO;
}

export interface PricingSyncPreviewDTO {
  diffs: ModelPriceDiffDTO[];
  conflict_count: number;
  unchanged_count: number;
  unmatched_count: number;
  remote_benchmarks: number;
  total_benchmarks: number;
  source_used: string;
  previewed_at: string;
}

export interface PricingSyncResultDTO {
  updated_models: number;
  remote_benchmarks: number;
  total_benchmarks: number;
  source_used: string;
  synced_at: string;
  message: string;
}

export interface BoundChannelBriefDTO {
  id: string;
  name: string;
  protocol: string;
  priority: number;
  weight: number;
  cost_factor: string;
  health_status: 'healthy' | 'cooldown' | 'disabled';
}

export interface ModelCatalogDTO {
  id?: string;
  model_key: string;
  display_name: string;
  media_type: string;
  provider_account_id?: string;
  provider_code: string;
  upstream_model_id: string;
  min_tier_level: number;
  pricing_rule: PricingRuleDTO;
  follow_default_multiplier?: boolean;
  custom_multiplier?: string | null;
  effective_multiplier?: string;
  price_sync_source?: string;
  price_updated_at?: string;
  active_channel_count?: number;
  has_live_channel?: boolean;
  bound_channels?: BoundChannelBriefDTO[];
  sort_order?: number;
  is_active: boolean;
}

export interface ProviderAccountDTO {
  id: string;
  modality: ModalityKey;
  provider_code: string;
  protocol?: string;
  vendor_preset?: string;
  name: string;
  base_url: string;
  masked_api_key: string;
  key_count?: number;
  priority?: number;
  weight?: number;
  qps_limit: number;
  cost_factor?: string;
  supported_models?: string[];
  model_mapping?: Record<string, string>;
  is_active: boolean;
  success_count?: number;
  failure_count?: number;
  avg_latency_ms?: number;
  cooldown_until?: string;
  health_status?: 'healthy' | 'cooldown' | 'disabled';
}

export interface ProviderProbeResultDTO {
  channel_id: string;
  channel_name: string;
  protocol: string;
  reachable: boolean;
  latency_ms: number;
  status_text: string;
}

export interface RouteAttemptDTO {
  channel_id: string;
  channel_name: string;
  protocol: string;
  priority: number;
  weight: number;
  status: 'succeeded' | 'failed';
  latency_ms: number;
  error?: string;
}

export interface GenTaskDTO {
  id: string;
  idempotency_key?: string;
  call_mode?: 'sync' | 'async';
  user_id: string;
  media_type: string;
  model_key: string;
  channel_id?: string;
  channel_name?: string;
  protocol?: string;
  upstream_model_id?: string;
  status: string;
  upstream_task_id?: string;
  error_code?: string;
  error_message?: string;
  latency_ms?: number;
  prompt_tokens?: number;
  completion_tokens?: number;
  char_count?: number;
  request_payload?: Record<string, unknown>;
  result_payload?: Record<string, unknown>;
  aigc_trace_meta?: Record<string, unknown>;
  estimated_yuan: string;
  charged_yuan: string;
  upstream_cost_yuan: string;
  gross_profit_yuan?: string;
  discount_rate?: string;
  pricing_mode?: string;
  route_attempts?: RouteAttemptDTO[];
  created_at: string;
  finished_at?: string;
}

export const FALLBACK_PROTOCOLS: ProtocolSpecDTO[] = [
  { code: 'openai_chat', modality: 'text', name: 'OpenAI Chat Completions 协议', endpoint_hint: 'POST {base_url}/chat/completions', description: '通用对话与分镜生成协议，兼容 OpenAI / DeepSeek / 火山 / 百炼 / 硅基流动 / New API' },
  { code: 'openai_responses', modality: 'text', name: 'OpenAI Responses 协议', endpoint_hint: 'POST {base_url}/responses', description: 'OpenAI 新一代原生推理响应协议' },
  { code: 'anthropic_messages', modality: 'text', name: 'Anthropic Messages 协议', endpoint_hint: 'POST {base_url}/messages', description: 'Claude 原生 Messages 接口' },
  { code: 'gemini_generate', modality: 'text', name: 'Google Gemini GenerateContent 协议', endpoint_hint: 'POST {base_url}/models/{model}:generateContent', description: 'Google Gemini 原生文本接口' },
  { code: 'openai_images', modality: 'image', name: 'OpenAI Images 通用生图协议', endpoint_hint: 'POST {base_url}/images/generations', description: '兼容 GPT-Image / Flux 兼容网关 / New API' },
  { code: 'volc_seedream_image', modality: 'image', name: '字节火山（即梦 / 豆包生图）协议', endpoint_hint: 'POST {base_url}/images/generations', description: '火山方舟豆包即梦生图协议' },
  { code: 'aliyun_wanx_image', modality: 'image', name: '阿里百炼（通义万相生图）协议', endpoint_hint: 'POST {base_url}/services/aigc/text2image/image-synthesis', description: '阿里百炼万相异步生图接口' },
  { code: 'gemini_image', modality: 'image', name: 'Google Gemini / Imagen 生图协议', endpoint_hint: 'POST {base_url}/models/{model}:generateContent', description: 'Google Gemini 原生图文接口' },
  { code: 'flux_image', modality: 'image', name: 'Black Forest Labs Flux 原生协议', endpoint_hint: 'POST {base_url}/flux-kontext-pro', description: 'BFL Flux Kontext 官方接口' },
  { code: 'volc_seedance', modality: 'video', name: '字节火山方舟 Seedance 视频协议', endpoint_hint: 'POST {base_url}/contents/generations/tasks', description: '豆包 Seedance 异步视频协议（文生/首尾帧/多参考）' },
  { code: 'aliyun_wan_video', modality: 'video', name: '阿里百炼通义万相 Wan 视频协议', endpoint_hint: 'POST {base_url}/services/aigc/video-generation/video-synthesis', description: '阿里百炼万相 Wan 异步视频协议' },
  { code: 'kling_video', modality: 'video', name: '快手可灵 Kling 视频协议', endpoint_hint: 'POST {base_url}/videos/{text2video|image2video}', description: '快手可灵开放平台视频协议' },
  { code: 'vidu_video', modality: 'video', name: '生数 Vidu 视频协议', endpoint_hint: 'POST {base_url}/ent/v2/{text2video|img2video}', description: '生数 Vidu 多参考视频协议' },
  { code: 'minimax_hailuo_video', modality: 'video', name: 'MiniMax 海螺视频协议', endpoint_hint: 'POST {base_url}/video_generation', description: 'MiniMax 海螺异步视频协议' },
  { code: 'openai_sora_video', modality: 'video', name: 'OpenAI Videos (Sora) 通用视频协议', endpoint_hint: 'POST {base_url}/videos', description: 'OpenAI Sora 及统一 /v1/videos 协议' },
  { code: 'gemini_veo_video', modality: 'video', name: 'Google Veo 视频协议', endpoint_hint: 'POST {base_url}/models/{model}:predictLongRunning', description: 'Google Veo 异步视频协议' },
  { code: 'openai_speech', modality: 'tts', execution_mode: 'sync', icon_brand: 'openai', name: 'OpenAI Speech 通用 TTS 协议', endpoint_hint: 'POST {base_url}/audio/speech', description: '通用 /v1/audio/speech 语音合成协议' },
  { code: 'minimax_tts', modality: 'tts', execution_mode: 'sync', icon_brand: 'minimax', name: 'MiniMax Speech T2A 配音与复刻协议', endpoint_hint: 'POST {base_url}/t2a_v2', description: 'MiniMax Speech-02-HD / 2.8 接口' },
  { code: 'aliyun_cosyvoice', modality: 'tts', execution_mode: 'sync', icon_brand: 'qwen', name: '阿里百炼 CosyVoice / Qwen-TTS 协议', endpoint_hint: 'POST {base_url}/services/aigc/text2audio/generation', description: '阿里云百炼 CosyVoice 语音合成' },
  { code: 'volc_openspeech', modality: 'tts', execution_mode: 'sync', icon_brand: 'doubao', name: '字节火山豆包语音合成协议', endpoint_hint: 'POST {base_url}/tts', description: '字节火山语音开放平台接口' },
  { code: 'elevenlabs_tts', modality: 'tts', execution_mode: 'sync', icon_brand: 'elevenlabs', name: 'ElevenLabs Text-to-Speech 协议', endpoint_hint: 'POST {base_url}/text-to-speech/{voice_id}', description: 'ElevenLabs 影视级多语种配音协议' },
  { code: 'suno_music', modality: 'music', execution_mode: 'async', icon_brand: 'suno', name: 'Suno 音乐生成异步协议', endpoint_hint: 'POST {base_url}/suno/submit/music', description: 'Suno v4 歌曲与配乐异步生成协议' },
  { code: 'minimax_music', modality: 'music', execution_mode: 'async', icon_brand: 'minimax', name: 'MiniMax Music 配乐生成协议', endpoint_hint: 'POST {base_url}/music_generation', description: 'MiniMax Music 配乐生成接口' },
  { code: 'elevenlabs_sfx', modality: 'music', execution_mode: 'async', icon_brand: 'elevenlabs', name: 'ElevenLabs Sound Effects 音效生成协议', endpoint_hint: 'POST {base_url}/sound-generation', description: 'ElevenLabs 影视环境音效生成接口' },
  { code: 'fal_audio_gen', modality: 'music', execution_mode: 'async', icon_brand: 'stability', name: 'Fal.ai / Stable Audio 通用音频生成协议', endpoint_hint: 'POST {base_url}/fal-ai/stable-audio', description: 'Stable Audio 2.0 通用音频生成接口' },
  { code: 'openai_transcriptions', modality: 'asr', execution_mode: 'sync', icon_brand: 'openai', name: 'OpenAI Transcriptions 通用语音识别协议', endpoint_hint: 'POST {base_url}/audio/transcriptions', description: '通用 Whisper / SenseVoice 语音转字幕协议' },
  { code: 'aliyun_paraformer_asr', modality: 'asr', execution_mode: 'async', icon_brand: 'qwen', name: '阿里百炼 SenseVoice / Paraformer 语音识别协议', endpoint_hint: 'POST {base_url}/services/audio/asr/transcription', description: '阿里百炼长音视频语音转写协议' },
  { code: 'volc_auc_asr', modality: 'asr', execution_mode: 'async', icon_brand: 'doubao', name: '字节火山大模型录音识别协议', endpoint_hint: 'POST {base_url}/auc/bigmodel/submit', description: '字节火山大模型字幕提取协议' },
];

export function formatPriceSourceLabel(src?: string): { text: string; color: string } {
  switch (src) {
    case 'models.dev':
      return { text: 'models.dev 公开库', color: 'geekblue' };
    case 'litellm':
      return { text: 'LiteLLM 公开库', color: 'cyan' };
    case 'custom_newapi':
      return { text: 'NewAPI 上游同步', color: 'purple' };
    case 'builtin_cn_catalog':
      return { text: '官方刊例基准库', color: 'blue' };
    case 'auto_estimated':
      return { text: '模态默认估价', color: 'default' };
    case 'manual':
      return { text: '手动锁定价格', color: 'gold' };
    default:
      return { text: src || '基准成本库', color: 'default' };
  }
}

export function formatTaskUsageSummary(task: GenTaskDTO): string {
  const mod = normalizeModalityKey(task.media_type);
  if (mod === 'text') {
    const p = task.prompt_tokens ?? 0;
    const c = task.completion_tokens ?? 0;
    if (p > 0 || c > 0) {
      return `输入 ${p.toLocaleString()} / 输出 ${c.toLocaleString()} Tokens`;
    }
    return '文本请求';
  }
  if (mod === 'video') {
    const res = String(task.request_payload?.resolution || '720p');
    const sec = Number(task.request_payload?.duration_sec || 5);
    return `${res} · ${sec}s`;
  }
  if (mod === 'image') {
    const res = String(task.request_payload?.resolution || '1024x1024');
    return `${res} · 1 张`;
  }
  if (mod === 'asr') {
    return '语音转写';
  }
  if (mod === 'music') {
    const sec = Number(task.request_payload?.duration_sec || 30);
    return `${sec}s 音频`;
  }
  const chars = task.char_count ?? String(task.request_payload?.prompt || '').length;
  return chars > 0 ? `${chars.toLocaleString()} 字符` : '语音合成';
}
