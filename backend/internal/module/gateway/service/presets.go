package service

import (
	"strings"

	"github.com/shopspring/decimal"
	gatewaycontract "halo-canvas/internal/module/gateway/contract"
)

func dec(raw string) decimal.Decimal {
	d, err := decimal.NewFromString(raw)
	if err != nil {
		return decimal.Zero
	}
	return d
}

func decPtr(raw string) *decimal.Decimal {
	d := dec(raw)
	return &d
}

func NormalizeModality(mediaType string) string {
	switch strings.ToLower(strings.TrimSpace(mediaType)) {
	case "text", "llm", "chat":
		return "text"
	case "image", "img":
		return "image"
	case "video":
		return "video"
	case "tts", "speech", "voice", "audio":
		return "tts"
	case "music", "sfx", "bgm", "audio_gen":
		return "music"
	case "asr", "stt", "transcribe", "transcription":
		return "asr"
	default:
		return "text"
	}
}

func NativeScriptID(protocol, mediaType string) string {
	code := strings.ToLower(strings.TrimSpace(protocol))
	for _, p := range BuiltinProtocols {
		if p.Code == code && p.ScriptID != "" {
			return p.ScriptID
		}
	}
	switch code {
	case "openai_responses":
		return "openai-text"
	case "anthropic_messages":
		return "anthropic-text"
	case "gemini_generate":
		return "gemini-text"
	case "gemini_image":
		return "gemini-image"
	case "grok_image":
		return "grok-image"
	case "openai_chat_image":
		return "openai-chat-image"
	case "openai_responses_image":
		return "openai-responses-image"
	case "volc_seedance":
		return "seedance-video"
	case "aliyun_wan_video":
		return "wan-video"
	case "kling_video":
		return "kling-video"
	case "vidu_video":
		return "vidu-video"
	case "minimax_hailuo_video":
		return "hailuo-video"
	case "gemini_veo_video":
		return "gemini-video"
	case "openai_multimodal_video":
		return "openai-multimodal-video"
	case "grok_video":
		return "grok-video-generations"
	case "grok2api_video":
		return "grok2api-video"
	case "openai_chat_audio":
		return "openai-chat-audio"
	case "openai_transcriptions":
		return ""
	}
	switch NormalizeModality(mediaType) {
	case "image":
		return "openai-image"
	case "video":
		return "openai-video"
	case "tts":
		return "openai-audio"
	case "music":
		return "openai-chat-audio"
	case "asr":
		return ""
	default:
		return "openai-chat-text"
	}
}

var BuiltinProtocols = []ProtocolSpec{
	{Code: "openai_chat", ScriptID: "openai-chat-text", Modality: "text", ExecutionMode: "sync", IconBrand: "openai", Name: "Chat Completions 协议文本 (openai-chat-text)", EndpointHint: "POST /v1/chat/completions", Description: "无限画布原生 Chat Completions 协议，兼容 OpenAI、DeepSeek、火山方舟、阿里百炼、硅基流动及 New API。"},
	{Code: "openai_responses", ScriptID: "openai-text", Modality: "text", ExecutionMode: "sync", IconBrand: "openai", Name: "Responses 协议文本 (openai-text)", EndpointHint: "POST /v1/responses", Description: "无限画布原生 OpenAI Responses 推理与工具调用协议（GPT-4.1 / GPT-5 / o3 / o4-mini）。"},
	{Code: "anthropic_messages", ScriptID: "anthropic-text", Modality: "text", ExecutionMode: "sync", IconBrand: "claude", Name: "Anthropic Messages 协议文本 (anthropic-text)", EndpointHint: "POST /v1/messages", Description: "无限画布原生 Claude Messages 协议，原生直通 adaptive thinking 与缓存计费。"},
	{Code: "gemini_generate", ScriptID: "gemini-text", Modality: "text", ExecutionMode: "sync", IconBrand: "gemini", Name: "Google Gemini 协议文本 (gemini-text)", EndpointHint: "POST /v1beta/models/{model}:streamGenerateContent?alt=sse", Description: "无限画布原生 Gemini 协议，原生直通 thinkingConfig 与多模态图片理解。"},
	{Code: "openai_images", ScriptID: "openai-image", Modality: "image", ExecutionMode: "sync", IconBrand: "openai", Name: "OpenAI Images 协议生图/编辑 (openai-image)", EndpointHint: "POST /v1/images/generations & POST /v1/images/edits", Description: "无限画布原生 Images 协议，支持多张生成、透明背景与多参考图编辑。"},
	{Code: "gemini_image", ScriptID: "gemini-image", Modality: "image", ExecutionMode: "sync", IconBrand: "gemini", Name: "Google Gemini 协议生图 (gemini-image)", EndpointHint: "POST /v1beta/models/{model}:generateContent", Description: "无限画布原生 Gemini 生图协议，支持 14 种比例与 512/1K/2K/4K 规格。"},
	{Code: "grok_image", ScriptID: "grok-image", Modality: "image", ExecutionMode: "sync", IconBrand: "grok", Name: "xAI Grok 协议生图 (grok-image)", EndpointHint: "POST /v1/images/generations & POST /v1/images/edits", Description: "无限画布原生 xAI Grok JSON 生图与多参考图编辑协议。"},
	{Code: "openai_chat_image", ScriptID: "openai-chat-image", Modality: "image", ExecutionMode: "sync", IconBrand: "openai", Name: "Chat Completions 协议生图 (openai-chat-image)", EndpointHint: "POST /v1/chat/completions", Description: "无限画布原生聊天生图协议。"},
	{Code: "openai_responses_image", ScriptID: "openai-responses-image", Modality: "image", ExecutionMode: "sync", IconBrand: "openai", Name: "Responses 协议生图 (openai-responses-image)", EndpointHint: "POST /v1/responses", Description: "无限画布原生 Responses image_generation 工具生图协议。"},
	{Code: "volc_seedance", ScriptID: "seedance-video", Modality: "video", ExecutionMode: "async", IconBrand: "doubao", Name: "火山方舟 Seedance 协议视频 (seedance-video)", EndpointHint: "POST /api/v3/contents/generations/tasks", Description: "无限画布原生豆包 Seedance 协议，支持首尾帧、多图/音视频参考与原生音效。"},
	{Code: "aliyun_wan_video", ScriptID: "wan-video", Modality: "video", ExecutionMode: "async", IconBrand: "wan", Name: "阿里百炼万相 Wan 协议视频 (wan-video)", EndpointHint: "POST /api/v1/services/aigc/{service}/video-synthesis", Description: "无限画布原生万相 Wan 协议，支持文生、图生、首尾帧与语音驱动。"},
	{Code: "kling_video", ScriptID: "kling-video", Modality: "video", ExecutionMode: "async", IconBrand: "kling", Name: "快手可灵 Kling 协议视频 (kling-video)", EndpointHint: "POST /v1/videos/{text2video|image2video}", Description: "无限画布原生可灵协议，支持文生、图生与尾帧控制。"},
	{Code: "vidu_video", ScriptID: "vidu-video", Modality: "video", ExecutionMode: "async", IconBrand: "vidu", Name: "生数 Vidu 协议视频 (vidu-video)", EndpointHint: "POST /ent/v2/{operation}", Description: "无限画布原生 Vidu 协议，支持多主体参考一致性。"},
	{Code: "minimax_hailuo_video", ScriptID: "hailuo-video", Modality: "video", ExecutionMode: "async", IconBrand: "hailuo", Name: "MiniMax 海螺协议视频 (hailuo-video)", EndpointHint: "POST /v1/video_generation", Description: "无限画布原生海螺 Hailuo 视频生成协议。"},
	{Code: "gemini_veo_video", ScriptID: "gemini-video", Modality: "video", ExecutionMode: "async", IconBrand: "gemini", Name: "Google Veo 协议视频 (gemini-video)", EndpointHint: "POST /v1beta/models/{model}:predictLongRunning", Description: "无限画布原生 Google Veo 视频生成协议。"},
	{Code: "openai_sora_video", ScriptID: "openai-video", Modality: "video", ExecutionMode: "async", IconBrand: "openai", Name: "OpenAI Videos 协议视频 (openai-video)", EndpointHint: "POST /v1/videos", Description: "无限画布原生 OpenAI Sora `/v1/videos` 协议。"},
	{Code: "openai_multimodal_video", ScriptID: "openai-multimodal-video", Modality: "video", ExecutionMode: "async", IconBrand: "openai", Name: "OpenAI Videos 多模态扩展协议 (openai-multimodal-video)", EndpointHint: "POST /v1/videos", Description: "无限画布原生扩展 `/v1/videos` 多模态参考协议。"},
	{Code: "grok_video", ScriptID: "grok-video-generations", Modality: "video", ExecutionMode: "async", IconBrand: "grok", Name: "xAI Grok 协议视频 (grok-video-generations)", EndpointHint: "POST /v1/videos/generations", Description: "无限画布原生 xAI Grok 视频生成协议。"},
	{Code: "grok2api_video", ScriptID: "grok2api-video", Modality: "video", ExecutionMode: "async", IconBrand: "grok", Name: "Grok2API 协议视频 (grok2api-video)", EndpointHint: "POST /v1/videos/generations", Description: "无限画布原生 Grok2API 兼容视频协议。"},
	{Code: "openai_speech", ScriptID: "openai-audio", Modality: "tts", ExecutionMode: "sync", IconBrand: "openai", Name: "OpenAI Speech 协议音频 (openai-audio)", EndpointHint: "POST /v1/audio/speech", Description: "无限画布原生 `/v1/audio/speech` 同步语音合成协议。"},
	{Code: "openai_chat_audio", ScriptID: "openai-chat-audio", Modality: "music", ExecutionMode: "sync", IconBrand: "openai", Name: "Chat Completions 协议音频 (openai-chat-audio)", EndpointHint: "POST /v1/chat/completions", Description: "无限画布原生 `/v1/chat/completions` 音频与配乐生成协议。"},
	{Code: "openai_transcriptions", Modality: "asr", ExecutionMode: "sync", IconBrand: "openai", Name: "OpenAI Transcriptions 语音识别协议", EndpointHint: "POST /v1/audio/transcriptions", Description: "标准 Whisper / SenseVoice `/v1/audio/transcriptions` 语音转写协议。"},
}

var BuiltinChannelPresets = []ChannelPresetSpec{
	{ID: "text_deepseek", Modality: "text", IconBrand: "deepseek", VendorName: "DeepSeek 深度求索", DefaultChannelName: "DeepSeek 官方开放平台", DefaultProtocol: "openai_chat", DefaultBaseURL: "https://api.deepseek.com/v1", ConsoleLocation: "DeepSeek 开放平台 → API keys", ConsoleURL: "https://platform.deepseek.com/api_keys", DocsURL: "https://api-docs.deepseek.com/zh-cn/", SetupNotes: "原生兼容 openai-chat-text，自动识别 prompt_cache_hit_tokens 缓存折扣", RecommendedModels: []string{"deepseek-v3-storyboard", "deepseek-chat", "deepseek-reasoner"}},
	{ID: "text_volc_ark", Modality: "text", IconBrand: "doubao", VendorName: "字节跳动 · 火山方舟 (豆包)", DefaultChannelName: "字节火山方舟文本通道", DefaultProtocol: "openai_chat", DefaultBaseURL: "https://ark.cn-beijing.volces.com/api/v3", ConsoleLocation: "火山方舟控制台 → API Key 管理", ConsoleURL: "https://console.volcengine.com/ark/region:ark+cn-beijing/apiKey", DocsURL: "https://www.volcengine.com/docs/82379/1298454", SetupNotes: "支持直接使用 Model ID 或推理接入点 ep-xxxx", RecommendedModels: []string{"doubao-1-5-pro-32k", "deepseek-v3-storyboard"}},
	{ID: "text_aliyun_bailian", Modality: "text", IconBrand: "qwen", VendorName: "阿里云 · 百炼 (通义千问)", DefaultChannelName: "阿里云百炼文本通道", DefaultProtocol: "openai_chat", DefaultBaseURL: "https://dashscope.aliyuncs.com/compatible-mode/v1", ConsoleLocation: "阿里云百炼控制台 → API-KEY", ConsoleURL: "https://bailian.console.aliyun.com/?apiKey=1", DocsURL: "https://help.aliyun.com/zh/model-studio/developer-reference/compatibility-of-openai-with-dashscope", SetupNotes: "使用百炼 OpenAI 兼容端点，支持 qwen-max、qwen-plus 全系模型", RecommendedModels: []string{"qwen-max", "qwen-plus", "qwq-plus"}},
	{ID: "text_openai", Modality: "text", IconBrand: "openai", VendorName: "OpenAI 官方 (Responses)", DefaultChannelName: "OpenAI 官方推理通道", DefaultProtocol: "openai_responses", DefaultBaseURL: "https://api.openai.com/v1", ConsoleLocation: "OpenAI Platform → API keys", ConsoleURL: "https://platform.openai.com/api-keys", DocsURL: "https://platform.openai.com/docs/api-reference/responses", SetupNotes: "支持 input_tokens_details.cached_tokens 缓存命中独立结算", RecommendedModels: []string{"gpt-4.1", "gpt-4o", "o4-mini"}},
	{ID: "text_anthropic", Modality: "text", IconBrand: "claude", VendorName: "Anthropic (Claude)", DefaultChannelName: "Anthropic Claude 官方通道", DefaultProtocol: "anthropic_messages", DefaultBaseURL: "https://api.anthropic.com/v1", ConsoleLocation: "Anthropic Console → API Keys", ConsoleURL: "https://console.anthropic.com/settings/keys", DocsURL: "https://docs.anthropic.com/en/api/messages", SetupNotes: "原生识别 cache_read_input_tokens 缓存读取单价", RecommendedModels: []string{"claude-sonnet-4", "claude-3-7-sonnet"}},
	{ID: "text_google_gemini", Modality: "text", IconBrand: "gemini", VendorName: "Google AI Studio (Gemini)", DefaultChannelName: "Google Gemini 官方通道", DefaultProtocol: "gemini_generate", DefaultBaseURL: "https://generativelanguage.googleapis.com/v1beta", ConsoleLocation: "Google AI Studio → Get API key", ConsoleURL: "https://aistudio.google.com/app/apikey", DocsURL: "https://ai.google.dev/gemini-api/docs", SetupNotes: "原生识别 cachedContentTokenCount 上下文缓存命中", RecommendedModels: []string{"gemini-2.5-pro", "gemini-2.5-flash"}},
	{ID: "image_openai_gpt", Modality: "image", IconBrand: "openai", VendorName: "OpenAI / Flux 兼容网关 (Images)", DefaultChannelName: "OpenAI Images 生图通道", DefaultProtocol: "openai_images", DefaultBaseURL: "https://api.openai.com/v1", ConsoleLocation: "OpenAI Platform / SiliconFlow / NewAPI → API keys", ConsoleURL: "https://platform.openai.com/api-keys", DocsURL: "https://platform.openai.com/docs/api-reference/images", SetupNotes: "完整支持多张、透明背景与多参考图编辑", RecommendedModels: []string{"gpt-image-1", "flux-kontext-pro"}},
	{ID: "image_volc_seedream", Modality: "image", IconBrand: "doubao", VendorName: "字节跳动 · 火山方舟 (即梦 Seedream)", DefaultChannelName: "火山方舟即梦生图通道", DefaultProtocol: "openai_images", DefaultBaseURL: "https://ark.cn-beijing.volces.com/api/v3", ConsoleLocation: "火山方舟控制台 → API Key 管理", ConsoleURL: "https://console.volcengine.com/ark/region:ark+cn-beijing/apiKey", DocsURL: "https://www.volcengine.com/docs/82379/1541523", SetupNotes: "火山方舟 /api/v3/images/generations 原生兼容", RecommendedModels: []string{"doubao-seedream-3.0-t2i", "doubao-seededit-3.0-i2i"}},
	{ID: "image_google_gemini", Modality: "image", IconBrand: "gemini", VendorName: "Google Gemini Image (Nano-Banana)", DefaultChannelName: "Google Gemini 原生生图通道", DefaultProtocol: "gemini_image", DefaultBaseURL: "https://generativelanguage.googleapis.com/v1beta", ConsoleLocation: "Google AI Studio → Get API key", ConsoleURL: "https://aistudio.google.com/app/apikey", DocsURL: "https://ai.google.dev/gemini-api/docs/image-generation", SetupNotes: "解锁 14 种比例与 512/1K/2K/4K 规格", RecommendedModels: []string{"gemini-2.5-flash-image"}},
	{ID: "video_volc_seedance", Modality: "video", IconBrand: "doubao", VendorName: "字节跳动 · 火山方舟 (豆包 Seedance)", DefaultChannelName: "火山方舟 Seedance 官方通道", DefaultProtocol: "volc_seedance", DefaultBaseURL: "https://ark.cn-beijing.volces.com/api/v3", ConsoleLocation: "火山方舟控制台 → API Key 管理", ConsoleURL: "https://console.volcengine.com/ark/region:ark+cn-beijing/apiKey", DocsURL: "https://www.volcengine.com/docs/82379/1366799", SetupNotes: "支持首尾帧、参考音视频与原生配音生成", RecommendedModels: []string{"seedance-1.5-lite", "seedance-2.0-pro"}},
	{ID: "video_aliyun_wan", Modality: "video", IconBrand: "wan", VendorName: "阿里云 · 百炼 (通义万相 Wan)", DefaultChannelName: "阿里云百炼万相视频通道", DefaultProtocol: "aliyun_wan_video", DefaultBaseURL: "https://dashscope.aliyuncs.com/api/v1", ConsoleLocation: "阿里云百炼控制台 → API-KEY", ConsoleURL: "https://bailian.console.aliyun.com/?apiKey=1", DocsURL: "https://help.aliyun.com/zh/model-studio/developer-reference/video-generation-wanx", SetupNotes: "支持首尾帧 (-kf2v)、语音驱动 (-s2v) 与多素材参考", RecommendedModels: []string{"wan2.6-t2v", "wan2.6-i2v"}},
	{ID: "video_kling", Modality: "video", IconBrand: "kling", VendorName: "快手 · 可灵商业开放平台 (Kling)", DefaultChannelName: "可灵官方商业通道", DefaultProtocol: "kling_video", DefaultBaseURL: "https://api.klingai.com/v1", ConsoleLocation: "可灵开放平台 → 密钥管理", ConsoleURL: "https://app.klingai.com/cn/dev/console", DocsURL: "https://docs.qingque.cn/d/home/eZQClW2d753e8b9c", SetupNotes: "支持文生、图生与尾帧 image_tail 控制", RecommendedModels: []string{"kling-v2.5-pro", "kling-v2-master"}},
	{ID: "video_vidu", Modality: "video", IconBrand: "vidu", VendorName: "生数科技 · Vidu 开放平台", DefaultChannelName: "生数 Vidu 官方视频通道", DefaultProtocol: "vidu_video", DefaultBaseURL: "https://api.vidu.cn/ent/v2", ConsoleLocation: "Vidu 开放平台 → API Keys", ConsoleURL: "https://platform.vidu.cn/", DocsURL: "https://platform.vidu.cn/docs", SetupNotes: "支持文生、首尾帧与多主体参考一致性", RecommendedModels: []string{"vidu-q2", "vidu-2.0"}},
	{ID: "video_minimax_hailuo", Modality: "video", IconBrand: "hailuo", VendorName: "MiniMax · 海螺视频 (Hailuo)", DefaultChannelName: "MiniMax 海螺视频通道", DefaultProtocol: "minimax_hailuo_video", DefaultBaseURL: "https://api.minimaxi.com/v1", ConsoleLocation: "MiniMax 开放平台 → 接口密钥", ConsoleURL: "https://platform.minimaxi.com/user-center/basic-information/interface-key", DocsURL: "https://platform.minimaxi.com/document/video_generation", SetupNotes: "支持文生与首尾帧电影感运镜", RecommendedModels: []string{"hailuo-02", "t2v-01-director"}},
	{ID: "video_google_veo", Modality: "video", IconBrand: "gemini", VendorName: "Google AI Studio (Veo)", DefaultChannelName: "Google Veo 官方视频通道", DefaultProtocol: "gemini_veo_video", DefaultBaseURL: "https://generativelanguage.googleapis.com/v1beta", ConsoleLocation: "Google AI Studio → Get API key", ConsoleURL: "https://aistudio.google.com/app/apikey", DocsURL: "https://ai.google.dev/gemini-api/docs/video", SetupNotes: "Google Veo predictLongRunning 异步视频协议", RecommendedModels: []string{"veo-2.0-generate-001", "veo-3.0-generate-preview"}},
	{ID: "video_openai_sora", Modality: "video", IconBrand: "openai", VendorName: "OpenAI 官方 (Sora Videos)", DefaultChannelName: "OpenAI Sora 官方视频通道", DefaultProtocol: "openai_sora_video", DefaultBaseURL: "https://api.openai.com/v1", ConsoleLocation: "OpenAI Platform → API keys", ConsoleURL: "https://platform.openai.com/api-keys", DocsURL: "https://platform.openai.com/docs/api-reference/videos", SetupNotes: "标准 /v1/videos 创建、轮询与 /content 流式回源协议", RecommendedModels: []string{"sora-2", "sora-2-pro"}},
	{ID: "video_xai_grok", Modality: "video", IconBrand: "grok", VendorName: "xAI 官方 (Grok Video)", DefaultChannelName: "xAI Grok 官方视频通道", DefaultProtocol: "grok_video", DefaultBaseURL: "https://api.x.ai/v1", ConsoleLocation: "xAI Console → API Keys", ConsoleURL: "https://console.x.ai/", DocsURL: "https://docs.x.ai/docs/guides/video-generations", SetupNotes: "支持 /v1/videos/generations 文生、首尾帧与多图参考", RecommendedModels: []string{"grok-imagine-video"}},
	{ID: "tts_openai_speech", Modality: "tts", IconBrand: "openai", VendorName: "OpenAI Speech / 硅基流动 CosyVoice", DefaultChannelName: "OpenAI Speech 通用配音通道", DefaultProtocol: "openai_speech", DefaultBaseURL: "https://api.openai.com/v1", ConsoleLocation: "OpenAI Platform / SiliconFlow → API keys", ConsoleURL: "https://platform.openai.com/api-keys", DocsURL: "https://platform.openai.com/docs/api-reference/audio/createSpeech", SetupNotes: "对齐 /v1/audio/speech 语音合成协议", RecommendedModels: []string{"gpt-4o-mini-tts", "minimax-speech-2.8"}},
	{ID: "music_chat_audio", Modality: "music", IconBrand: "openai", VendorName: "Chat Audio / NewAPI 音乐音频通道", DefaultChannelName: "音频与配乐生成通道", DefaultProtocol: "openai_chat_audio", DefaultBaseURL: "https://api.openai.com/v1", ConsoleLocation: "OpenAI Platform / NewAPI → API keys", ConsoleURL: "https://platform.openai.com/api-keys", DocsURL: "https://platform.openai.com/docs/guides/audio", SetupNotes: "对齐 openai-chat-audio 协议", RecommendedModels: []string{"gpt-4o-audio-preview", "suno-v4"}},
	{ID: "asr_silicon_sensevoice", Modality: "asr", IconBrand: "qwen", VendorName: "SiliconFlow / OpenAI Whisper ASR", DefaultChannelName: "SenseVoice / Whisper 语音识别通道", DefaultProtocol: "openai_transcriptions", DefaultBaseURL: "https://api.siliconflow.cn/v1", ConsoleLocation: "硅基流动 / OpenAI → API 密钥", ConsoleURL: "https://cloud.siliconflow.cn/account/ak", DocsURL: "https://docs.siliconflow.cn/cn/api-reference/audio/create-audio-transcriptions", SetupNotes: "标准 /v1/audio/transcriptions 接口", RecommendedModels: []string{"sensevoice-asr-cloud", "gpt-4o-transcribe"}},
}

func GetPresetsCatalog(modality string) PresetsCatalog {
	mod := strings.ToLower(strings.TrimSpace(modality))
	if mod == "" {
		return PresetsCatalog{
			Protocols: BuiltinProtocols,
			Presets:   BuiltinChannelPresets,
		}
	}
	norm := NormalizeModality(mod)
	prots := make([]ProtocolSpec, 0, 8)
	for _, p := range BuiltinProtocols {
		if p.Modality == norm {
			prots = append(prots, p)
		}
	}
	presets := make([]ChannelPresetSpec, 0, 8)
	for _, pr := range BuiltinChannelPresets {
		if pr.Modality == norm {
			presets = append(presets, pr)
		}
	}
	return PresetsCatalog{
		Protocols: prots,
		Presets:   presets,
	}
}

func InitialPublicBenchmarks() []PublicModelBenchmark {
	return []PublicModelBenchmark{
		{ModelKey: "deepseek-v3-storyboard", Aliases: []string{"deepseek-v3", "deepseek-chat", "deepseek/deepseek-chat"}, DisplayName: "DeepSeek V3 导演分镜与提示词编剧", Modality: "text", Vendor: "DeepSeek", DefaultProtocol: "openai_chat", PricingMode: "token", UpstreamInputCostPerMYuan: dec("1.00"), UpstreamOutputCostPerMYuan: dec("4.00"), UpstreamCachedCostPerMYuan: decPtr("0.25"), Source: "builtin_cn_catalog"},
		{ModelKey: "deepseek-r1", Aliases: []string{"deepseek-reasoner", "deepseek/deepseek-r1"}, DisplayName: "DeepSeek R1 深度推理剧本策划", Modality: "text", Vendor: "DeepSeek", DefaultProtocol: "openai_chat", PricingMode: "token", UpstreamInputCostPerMYuan: dec("4.00"), UpstreamOutputCostPerMYuan: dec("16.00"), UpstreamCachedCostPerMYuan: decPtr("1.00"), Source: "builtin_cn_catalog"},
		{ModelKey: "doubao-1.5-pro-32k", Aliases: []string{"doubao-1-5-pro-32k"}, DisplayName: "豆包 Doubao 1.5 Pro (32K)", Modality: "text", Vendor: "字节火山方舟", DefaultProtocol: "openai_chat", PricingMode: "token", UpstreamInputCostPerMYuan: dec("0.80"), UpstreamOutputCostPerMYuan: dec("2.00"), UpstreamCachedCostPerMYuan: decPtr("0.20"), Source: "builtin_cn_catalog"},
		{ModelKey: "qwen-max", Aliases: []string{"qwen-max-latest", "qwen/qwen-max"}, DisplayName: "通义千问 Qwen-Max 旗舰文本", Modality: "text", Vendor: "阿里云百炼", DefaultProtocol: "openai_chat", PricingMode: "token", UpstreamInputCostPerMYuan: dec("2.40"), UpstreamOutputCostPerMYuan: dec("9.60"), UpstreamCachedCostPerMYuan: decPtr("0.60"), Source: "builtin_cn_catalog"},
		{ModelKey: "gpt-4.1", Aliases: []string{"openai/gpt-4.1"}, DisplayName: "OpenAI GPT-4.1", Modality: "text", Vendor: "OpenAI", DefaultProtocol: "openai_responses", PricingMode: "token", UpstreamInputCostPerMYuan: dec("14.50"), UpstreamOutputCostPerMYuan: dec("58.00"), UpstreamCachedCostPerMYuan: decPtr("3.625"), Source: "models.dev"},
		{ModelKey: "gpt-4o", Aliases: []string{"openai/gpt-4o"}, DisplayName: "OpenAI GPT-4o 多模态对话", Modality: "text", Vendor: "OpenAI", DefaultProtocol: "openai_chat", PricingMode: "token", UpstreamInputCostPerMYuan: dec("18.125"), UpstreamOutputCostPerMYuan: dec("72.50"), UpstreamCachedCostPerMYuan: decPtr("9.0625"), Source: "models.dev"},
		{ModelKey: "claude-sonnet-4", Aliases: []string{"claude-sonnet-4-20250514", "anthropic/claude-sonnet-4", "claude-3-7-sonnet"}, DisplayName: "Claude Sonnet 4 创意故事与分镜", Modality: "text", Vendor: "Anthropic", DefaultProtocol: "anthropic_messages", PricingMode: "token", UpstreamInputCostPerMYuan: dec("21.75"), UpstreamOutputCostPerMYuan: dec("108.75"), UpstreamCachedCostPerMYuan: decPtr("2.175"), Source: "models.dev"},
		{ModelKey: "gemini-2.5-pro", Aliases: []string{"google/gemini-2.5-pro"}, DisplayName: "Google Gemini 2.5 Pro 长剧本理解", Modality: "text", Vendor: "Google", DefaultProtocol: "gemini_generate", PricingMode: "token", UpstreamInputCostPerMYuan: dec("9.0625"), UpstreamOutputCostPerMYuan: dec("72.50"), UpstreamCachedCostPerMYuan: decPtr("2.2656"), Source: "models.dev"},
		{ModelKey: "gemini-2.5-flash", Aliases: []string{"google/gemini-2.5-flash"}, DisplayName: "Google Gemini 2.5 Flash 极速多模态", Modality: "text", Vendor: "Google", DefaultProtocol: "gemini_generate", PricingMode: "token", UpstreamInputCostPerMYuan: dec("1.0875"), UpstreamOutputCostPerMYuan: dec("4.35"), UpstreamCachedCostPerMYuan: decPtr("0.2719"), Source: "models.dev"},
		{ModelKey: "flux-kontext-pro", Aliases: []string{"bfl/flux-kontext-pro"}, DisplayName: "Flux Kontext Pro 图像生成", Modality: "image", Vendor: "Flux (BFL)", DefaultProtocol: "openai_images", PricingMode: "fixed", UpstreamCostYuan: dec("0.032"), Source: "litellm"},
		{ModelKey: "gpt-image-1", Aliases: []string{"openai/gpt-image-1"}, DisplayName: "OpenAI GPT-Image-1 指令生图与改图", Modality: "image", Vendor: "OpenAI", DefaultProtocol: "openai_images", PricingMode: "fixed", UpstreamCostYuan: dec("0.29"), Source: "litellm"},
		{ModelKey: "gemini-2.5-flash-image", Aliases: []string{"imagen-3.0-generate-002"}, DisplayName: "Google Gemini 2.5 Flash Image", Modality: "image", Vendor: "Google", DefaultProtocol: "gemini_image", PricingMode: "fixed", UpstreamCostYuan: dec("0.28"), Source: "litellm"},
		{
			ModelKey: "seedance-1.5-lite", Aliases: []string{"doubao-seedance-1-5-lite"}, DisplayName: "Seedance 1.5 Lite", Modality: "video", Vendor: "字节火山方舟", DefaultProtocol: "volc_seedance", PricingMode: "matrix", UpstreamCostYuan: dec("0.09"),
			MatrixCosts: []gatewaycontract.PricingMatrixRow{
				{Resolution: "720p", DurationSec: 5, UpstreamCostYuan: dec("0.09"), MinTierLevel: 0},
				{Resolution: "720p", DurationSec: 10, UpstreamCostYuan: dec("0.18"), MinTierLevel: 0},
				{Resolution: "1080p", DurationSec: 5, UpstreamCostYuan: dec("0.16"), MinTierLevel: 20},
				{Resolution: "1080p", DurationSec: 10, UpstreamCostYuan: dec("0.32"), MinTierLevel: 20},
			},
			Source: "builtin_cn_catalog",
		},
		{
			ModelKey: "seedance-2.0-pro", Aliases: []string{"doubao-seedance-2-0-pro"}, DisplayName: "Seedance 2.0 Pro (旗舰会员专属)", Modality: "video", Vendor: "字节火山方舟", DefaultProtocol: "volc_seedance", PricingMode: "matrix", UpstreamCostYuan: dec("0.22"),
			MatrixCosts: []gatewaycontract.PricingMatrixRow{
				{Resolution: "720p", DurationSec: 5, UpstreamCostYuan: dec("0.22"), MinTierLevel: 20},
				{Resolution: "1080p", DurationSec: 5, UpstreamCostYuan: dec("0.34"), MinTierLevel: 20},
				{Resolution: "1080p", DurationSec: 10, UpstreamCostYuan: dec("0.68"), MinTierLevel: 20},
			},
			Source: "builtin_cn_catalog",
		},
		{ModelKey: "kling-v2.5-pro", Aliases: []string{"kling-v2-5-pro"}, DisplayName: "可灵 Kling v2.5 Pro", Modality: "video", Vendor: "快手可灵", DefaultProtocol: "kling_video", PricingMode: "fixed", UpstreamCostYuan: dec("0.28"), Source: "builtin_cn_catalog"},
		{ModelKey: "wan2.7-t2v", Aliases: []string{"wan2.6-t2v", "wanx2.1-t2v-turbo"}, DisplayName: "通义万相 Wan 2.7 文生视频", Modality: "video", Vendor: "阿里云百炼", DefaultProtocol: "aliyun_wan_video", PricingMode: "fixed", UpstreamCostYuan: dec("0.15"), Source: "builtin_cn_catalog"},
		{ModelKey: "vidu-q2", Aliases: []string{"vidu-2.0"}, DisplayName: "生数 Vidu Q2 影视视频", Modality: "video", Vendor: "生数科技", DefaultProtocol: "vidu_video", PricingMode: "fixed", UpstreamCostYuan: dec("0.24"), Source: "builtin_cn_catalog"},
		{ModelKey: "hailuo-02", Aliases: []string{"MiniMax-Hailuo-02", "t2v-01-director"}, DisplayName: "MiniMax 海螺 Hailuo-02", Modality: "video", Vendor: "MiniMax", DefaultProtocol: "minimax_hailuo_video", PricingMode: "fixed", UpstreamCostYuan: dec("0.25"), Source: "builtin_cn_catalog"},
		{ModelKey: "veo-2.0-generate-001", Aliases: []string{"veo-3.0-generate-preview"}, DisplayName: "Google Veo 2.0 电影级视频", Modality: "video", Vendor: "Google", DefaultProtocol: "gemini_veo_video", PricingMode: "fixed", UpstreamCostYuan: dec("0.50"), Source: "models.dev"},
		{ModelKey: "sora-2", Aliases: []string{"sora-2-pro"}, DisplayName: "OpenAI Sora 2 视频生成", Modality: "video", Vendor: "OpenAI", DefaultProtocol: "openai_sora_video", PricingMode: "fixed", UpstreamCostYuan: dec("0.50"), Source: "models.dev"},
		{ModelKey: "grok-imagine-video", Aliases: []string{"grok-video"}, DisplayName: "xAI Grok Imagine 视频生成", Modality: "video", Vendor: "xAI", DefaultProtocol: "grok_video", PricingMode: "fixed", UpstreamCostYuan: dec("0.35"), Source: "models.dev"},
		{ModelKey: "minimax-speech-2.8", Aliases: []string{"speech-02-hd"}, DisplayName: "MiniMax Speech 2.8 口播配音与声音复刻", Modality: "tts", Vendor: "MiniMax", DefaultProtocol: "openai_speech", PricingMode: "char", UpstreamCostYuan: dec("0.012"), UpstreamCostPerKCharsYuan: dec("0.12"), Source: "builtin_cn_catalog"},
		{ModelKey: "suno-v4", Aliases: []string{"chirp-v4", "suno_music"}, DisplayName: "Suno v4 影视配乐与歌曲生成", Modality: "music", Vendor: "Suno", DefaultProtocol: "openai_chat_audio", PricingMode: "fixed", UpstreamCostYuan: dec("0.20"), Source: "builtin_cn_catalog"},
		{ModelKey: "sensevoice-asr-cloud", Aliases: []string{"FunAudioLLM/SenseVoiceSmall"}, DisplayName: "SenseVoice 毫秒级语音转字幕", Modality: "asr", Vendor: "阿里/硅基流动", DefaultProtocol: "openai_transcriptions", PricingMode: "fixed", UpstreamCostYuan: dec("0.003"), Source: "builtin_cn_catalog"},
	}
}
