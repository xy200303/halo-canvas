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
  script_id?: string;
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
  cached_price_per_m_yuan?: string;
  upstream_input_cost_per_m_yuan?: string;
  upstream_output_cost_per_m_yuan?: string;
  upstream_cached_cost_per_m_yuan?: string;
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
  upstream_cached_cost_per_m_yuan?: string;
  upstream_cost_per_k_chars_yuan: string;
  matrix_costs?: PricingMatrixRowDTO[];
  source: string;
}

export interface PricingSyncConfigDTO {
  price_source: 'hybrid' | 'models_dev' | 'litellm' | 'custom_newapi';
  custom_pricing_url: string;
  usd_to_cny_rate: string;
  global_multiplier?: string;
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
  independent_pricing?: boolean;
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
  provider_code: string;
  min_tier_level: number;
  pricing_rule: PricingRuleDTO;
  independent_pricing?: boolean;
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
  hold_id?: string;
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
  billing_state?: string;
  upstream_task_id?: string;
  error_code?: string;
  error_message?: string;
  latency_ms?: number;
  prompt_tokens?: number;
  completion_tokens?: number;
  cached_tokens?: number;
  char_count?: number;
  request_payload?: Record<string, unknown>;
  result_payload?: Record<string, unknown>;
  aigc_trace_meta?: Record<string, unknown>;
  estimated_yuan?: string;
  reserved_yuan?: string;
  charged_yuan?: string;
  settled_yuan?: string;
  upstream_cost_yuan?: string;
  cost_yuan?: string;
  gross_profit_yuan?: string;
  discount_rate?: string;
  pricing_mode?: string;
  route_attempts?: RouteAttemptDTO[];
  created_at: string;
  finished_at?: string;
}

export const FALLBACK_PROTOCOLS: ProtocolSpecDTO[] = [
  { code: 'openai_chat', script_id: 'openai-chat-text', modality: 'text', execution_mode: 'sync', icon_brand: 'openai', name: 'Chat Completions 协议文本 (openai-chat-text)', endpoint_hint: 'POST /v1/chat/completions', description: '无限画布原生 Chat Completions 协议，兼容 OpenAI / DeepSeek / 火山 / 百炼 / 硅基流动 / New API' },
  { code: 'openai_responses', script_id: 'openai-text', modality: 'text', execution_mode: 'sync', icon_brand: 'openai', name: 'Responses 协议文本 (openai-text)', endpoint_hint: 'POST /v1/responses', description: '无限画布原生 OpenAI Responses 推理与工具调用协议' },
  { code: 'anthropic_messages', script_id: 'anthropic-text', modality: 'text', execution_mode: 'sync', icon_brand: 'claude', name: 'Anthropic Messages 协议文本 (anthropic-text)', endpoint_hint: 'POST /v1/messages', description: '无限画布原生 Claude Messages 协议' },
  { code: 'gemini_generate', script_id: 'gemini-text', modality: 'text', execution_mode: 'sync', icon_brand: 'gemini', name: 'Google Gemini 协议文本 (gemini-text)', endpoint_hint: 'POST /v1beta/models/{model}:streamGenerateContent?alt=sse', description: '无限画布原生 Gemini 文本协议' },
  { code: 'openai_images', script_id: 'openai-image', modality: 'image', execution_mode: 'sync', icon_brand: 'openai', name: 'OpenAI Images 协议生图/编辑 (openai-image)', endpoint_hint: 'POST /v1/images/generations & /v1/images/edits', description: '无限画布原生 Images 生图与多图编辑协议，兼容 GPT-Image / 豆包 Seedream / Flux / New API' },
  { code: 'gemini_image', script_id: 'gemini-image', modality: 'image', execution_mode: 'sync', icon_brand: 'gemini', name: 'Google Gemini 协议生图 (gemini-image)', endpoint_hint: 'POST /v1beta/models/{model}:generateContent', description: '无限画布原生 Gemini 生图协议（14 种比例与 512/1K/2K/4K）' },
  { code: 'grok_image', script_id: 'grok-image', modality: 'image', execution_mode: 'sync', icon_brand: 'grok', name: 'xAI Grok 协议生图 (grok-image)', endpoint_hint: 'POST /v1/images/generations & /v1/images/edits', description: '无限画布原生 xAI Grok JSON 生图协议' },
  { code: 'openai_chat_image', script_id: 'openai-chat-image', modality: 'image', execution_mode: 'sync', icon_brand: 'openai', name: 'Chat Completions 协议生图 (openai-chat-image)', endpoint_hint: 'POST /v1/chat/completions', description: '无限画布原生聊天生图协议' },
  { code: 'openai_responses_image', script_id: 'openai-responses-image', modality: 'image', execution_mode: 'sync', icon_brand: 'openai', name: 'Responses 协议生图 (openai-responses-image)', endpoint_hint: 'POST /v1/responses', description: '无限画布原生 Responses image_generation 工具生图协议' },
  { code: 'volc_seedance', script_id: 'seedance-video', modality: 'video', execution_mode: 'async', icon_brand: 'doubao', name: '火山方舟 Seedance 协议视频 (seedance-video)', endpoint_hint: 'POST /api/v3/contents/generations/tasks', description: '无限画布原生豆包 Seedance 视频协议（首尾帧/多模态参考/音效）' },
  { code: 'aliyun_wan_video', script_id: 'wan-video', modality: 'video', execution_mode: 'async', icon_brand: 'wan', name: '阿里百炼万相 Wan 协议视频 (wan-video)', endpoint_hint: 'POST /api/v1/services/aigc/{service}/video-synthesis', description: '无限画布原生万相 Wan 视频协议（首尾帧/语音驱动/多参考）' },
  { code: 'kling_video', script_id: 'kling-video', modality: 'video', execution_mode: 'async', icon_brand: 'kling', name: '快手可灵 Kling 协议视频 (kling-video)', endpoint_hint: 'POST /v1/videos/{text2video|image2video}', description: '无限画布原生可灵 Kling 视频协议' },
  { code: 'vidu_video', script_id: 'vidu-video', modality: 'video', execution_mode: 'async', icon_brand: 'vidu', name: '生数 Vidu 协议视频 (vidu-video)', endpoint_hint: 'POST /ent/v2/{text2video|img2video|start-end2video|reference2video}', description: '无限画布原生 Vidu 多主体参考视频协议' },
  { code: 'minimax_hailuo_video', script_id: 'hailuo-video', modality: 'video', execution_mode: 'async', icon_brand: 'hailuo', name: 'MiniMax 海螺协议视频 (hailuo-video)', endpoint_hint: 'POST /v1/video_generation', description: '无限画布原生海螺 Hailuo 视频协议' },
  { code: 'gemini_veo_video', script_id: 'gemini-video', modality: 'video', execution_mode: 'async', icon_brand: 'gemini', name: 'Google Veo 协议视频 (gemini-video)', endpoint_hint: 'POST /v1beta/models/{model}:predictLongRunning', description: '无限画布原生 Google Veo 视频协议' },
  { code: 'openai_sora_video', script_id: 'openai-video', modality: 'video', execution_mode: 'async', icon_brand: 'openai', name: 'OpenAI Videos 协议视频 (openai-video)', endpoint_hint: 'POST /v1/videos', description: '无限画布原生 OpenAI Sora 视频协议' },
  { code: 'openai_multimodal_video', script_id: 'openai-multimodal-video', modality: 'video', execution_mode: 'async', icon_brand: 'openai', name: 'OpenAI Videos 多模态扩展协议 (openai-multimodal-video)', endpoint_hint: 'POST /v1/videos', description: '无限画布原生扩展 /v1/videos 多模态视频协议' },
  { code: 'grok_video', script_id: 'grok-video-generations', modality: 'video', execution_mode: 'async', icon_brand: 'grok', name: 'xAI Grok 协议视频 (grok-video-generations)', endpoint_hint: 'POST /v1/videos/generations', description: '无限画布原生 xAI Grok 视频协议' },
  { code: 'grok2api_video', script_id: 'grok2api-video', modality: 'video', execution_mode: 'async', icon_brand: 'grok', name: 'Grok2API 协议视频 (grok2api-video)', endpoint_hint: 'POST /v1/videos/generations', description: '无限画布原生 Grok2API 兼容视频协议' },
  { code: 'openai_speech', script_id: 'openai-audio', modality: 'tts', execution_mode: 'sync', icon_brand: 'openai', name: 'OpenAI Speech 协议音频 (openai-audio)', endpoint_hint: 'POST /v1/audio/speech', description: '无限画布原生 /v1/audio/speech 语音合成协议' },
  { code: 'openai_chat_audio', script_id: 'openai-chat-audio', modality: 'music', execution_mode: 'sync', icon_brand: 'openai', name: 'Chat Completions 协议音频 (openai-chat-audio)', endpoint_hint: 'POST /v1/chat/completions', description: '无限画布原生 /v1/chat/completions 音频输出与音乐链接协议' },
  { code: 'openai_transcriptions', modality: 'asr', execution_mode: 'sync', icon_brand: 'openai', name: 'OpenAI Transcriptions 语音识别协议', endpoint_hint: 'POST /v1/audio/transcriptions', description: '标准 Whisper / SenseVoice /v1/audio/transcriptions 语音转写协议' },
];

export function isModelIndependentPricing(model?: Pick<ModelCatalogDTO, 'independent_pricing' | 'follow_default_multiplier'> | null): boolean {
  if (!model) return false;
  if (typeof model.independent_pricing === 'boolean') return model.independent_pricing;
  if (typeof model.follow_default_multiplier === 'boolean') return !model.follow_default_multiplier;
  return false;
}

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
      return { text: '手动独立锁价', color: 'gold' };
    default:
      return { text: src || '基准成本库', color: 'default' };
  }
}

export function formatTaskUsageSummary(task: GenTaskDTO): string {
  const mod = normalizeModalityKey(task.media_type);
  if (mod === 'text') {
    const p = task.prompt_tokens ?? 0;
    const c = task.completion_tokens ?? 0;
    const cached = task.cached_tokens ?? 0;
    if (p > 0 || c > 0 || cached > 0) {
      return cached > 0
        ? `入 ${p.toLocaleString()} (缓存 ${cached.toLocaleString()}) / 出 ${c.toLocaleString()} Tok`
        : `入 ${p.toLocaleString()} / 出 ${c.toLocaleString()} Tok`;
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
