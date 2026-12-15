package modelgw

import "strings"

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

type ProtocolSpec struct {
	Code          string `json:"code"`
	ScriptID      string `json:"script_id,omitempty"` // 1-to-1 Infinite Canvas builtinCallScripts id
	Modality      string `json:"modality"`            // "text" | "image" | "video" | "tts" | "music" | "asr"
	ExecutionMode string `json:"execution_mode"`      // "sync" | "async"
	IconBrand     string `json:"icon_brand,omitempty"`
	Name          string `json:"name"`
	EndpointHint  string `json:"endpoint_hint"`
	Description   string `json:"description"`
}

type ChannelPresetSpec struct {
	ID                 string   `json:"id"`
	Modality           string   `json:"modality"`
	IconBrand          string   `json:"icon_brand,omitempty"`
	VendorName         string   `json:"vendor_name"`
	DefaultChannelName string   `json:"default_channel_name"`
	DefaultProtocol    string   `json:"default_protocol"`
	DefaultBaseURL     string   `json:"default_base_url"`
	ConsoleLocation    string   `json:"console_location"`
	ConsoleURL         string   `json:"console_url"`
	DocsURL            string   `json:"docs_url"`
	SetupNotes         string   `json:"setup_notes"`
	RecommendedModels  []string `json:"recommended_models"`
}

type PresetsCatalog struct {
	Protocols []ProtocolSpec      `json:"protocols"`
	Presets   []ChannelPresetSpec `json:"presets"`
}

// NativeScriptID maps a backend channel protocol code 1-to-1 to Infinite Canvas's unmodified builtinCallScripts ID.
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
	case "tts", "music":
		return "openai-audio"
	case "asr":
		return ""
	default:
		return "openai-chat-text"
	}
}

// BuiltinProtocols is 100% aligned with Infinite Canvas's native packages/model-runtime/src/call-scripts/*.
var BuiltinProtocols = []ProtocolSpec{
	// 1. 文本模型 4 种原生协议
	{
		Code:          "openai_chat",
		ScriptID:      "openai-chat-text",
		Modality:      "text",
		ExecutionMode: "sync",
		IconBrand:     "openai",
		Name:          "Chat Completions 协议文本 (openai-chat-text)",
		EndpointHint:  "POST /v1/chat/completions",
		Description:   "无限画布原生 Chat Completions 协议，兼容 OpenAI、DeepSeek、火山方舟、阿里百炼、硅基流动及 New API。",
	},
	{
		Code:          "openai_responses",
		ScriptID:      "openai-text",
		Modality:      "text",
		ExecutionMode: "sync",
		IconBrand:     "openai",
		Name:          "Responses 协议文本 (openai-text)",
		EndpointHint:  "POST /v1/responses",
		Description:   "无限画布原生 OpenAI Responses 推理与工具调用协议（GPT-4.1 / GPT-5 / o3 / o4-mini）。",
	},
	{
		Code:          "anthropic_messages",
		ScriptID:      "anthropic-text",
		Modality:      "text",
		ExecutionMode: "sync",
		IconBrand:     "claude",
		Name:          "Anthropic Messages 协议文本 (anthropic-text)",
		EndpointHint:  "POST /v1/messages",
		Description:   "无限画布原生 Claude Messages 协议，原生直通 adaptive thinking 与多模态工具循环。",
	},
	{
		Code:          "gemini_generate",
		ScriptID:      "gemini-text",
		Modality:      "text",
		ExecutionMode: "sync",
		IconBrand:     "gemini",
		Name:          "Google Gemini 协议文本 (gemini-text)",
		EndpointHint:  "POST /v1beta/models/{model}:streamGenerateContent?alt=sse",
		Description:   "无限画布原生 Gemini 协议，原生直通 thinkingConfig 与多模态图片理解。",
	},

	// 2. 生图模型 5 种原生协议
	{
		Code:          "openai_images",
		ScriptID:      "openai-image",
		Modality:      "image",
		ExecutionMode: "sync",
		IconBrand:     "openai",
		Name:          "OpenAI Images 协议生图/编辑 (openai-image)",
		EndpointHint:  "POST /v1/images/generations & POST /v1/images/edits",
		Description:   "无限画布原生 Images 协议（支持张数、透明背景、质量与多参考图 multipart 编辑），兼容 GPT-Image、豆包 Seedream、硅基流动 Flux 及 New API。",
	},
	{
		Code:          "gemini_image",
		ScriptID:      "gemini-image",
		Modality:      "image",
		ExecutionMode: "sync",
		IconBrand:     "gemini",
		Name:          "Google Gemini 协议生图 (gemini-image)",
		EndpointHint:  "POST /v1beta/models/{model}:generateContent",
		Description:   "无限画布原生 Gemini 生图协议，解锁 14 种画幅比例、512/1K/2K/4K 规格与多参考图局部编辑。",
	},
	{
		Code:          "grok_image",
		ScriptID:      "grok-image",
		Modality:      "image",
		ExecutionMode: "sync",
		IconBrand:     "grok",
		Name:          "xAI Grok 协议生图 (grok-image)",
		EndpointHint:  "POST /v1/images/generations & POST /v1/images/edits (JSON)",
		Description:   "无限画布原生 xAI Grok JSON 生图与多参考图编辑协议。",
	},
	{
		Code:          "openai_chat_image",
		ScriptID:      "openai-chat-image",
		Modality:      "image",
		ExecutionMode: "sync",
		IconBrand:     "openai",
		Name:          "Chat Completions 协议生图 (openai-chat-image)",
		EndpointHint:  "POST /v1/chat/completions (modalities: text+image)",
		Description:   "无限画布原生聊天生图协议，适用于通过 /chat/completions 返回图片的兼容中转服务。",
	},
	{
		Code:          "openai_responses_image",
		ScriptID:      "openai-responses-image",
		Modality:      "image",
		ExecutionMode: "sync",
		IconBrand:     "openai",
		Name:          "Responses 协议生图 (openai-responses-image)",
		EndpointHint:  "POST /v1/responses (image_generation tool)",
		Description:   "无限画布原生 Responses image_generation 工具生图协议。",
	},

	// 3. 生视频模型 10 种原生异步协议
	{
		Code:          "volc_seedance",
		ScriptID:      "seedance-video",
		Modality:      "video",
		ExecutionMode: "async",
		IconBrand:     "doubao",
		Name:          "火山方舟 Seedance 协议视频 (seedance-video)",
		EndpointHint:  "POST /api/v3/contents/generations/tasks",
		Description:   "无限画布原生豆包 Seedance 协议，完整支持首尾帧、多图/视频/音频参考、原生音效与去水印开关。",
	},
	{
		Code:          "aliyun_wan_video",
		ScriptID:      "wan-video",
		Modality:      "video",
		ExecutionMode: "async",
		IconBrand:     "wan",
		Name:          "阿里百炼万相 Wan 协议视频 (wan-video)",
		EndpointHint:  "POST /api/v1/services/aigc/{service}/video-synthesis",
		Description:   "无限画布原生万相 Wan 协议，完整支持文生、图生、首尾帧 (-kf2v)、语音驱动 (-s2v) 及 Wan 2.7 多素材参考。",
	},
	{
		Code:          "kling_video",
		ScriptID:      "kling-video",
		Modality:      "video",
		ExecutionMode: "async",
		IconBrand:     "kling",
		Name:          "快手可灵 Kling 协议视频 (kling-video)",
		EndpointHint:  "POST /v1/videos/{text2video|image2video}",
		Description:   "无限画布原生可灵协议，支持文生视频、图生视频与首尾帧 image_tail 续接。",
	},
	{
		Code:          "vidu_video",
		ScriptID:      "vidu-video",
		Modality:      "video",
		ExecutionMode: "async",
		IconBrand:     "vidu",
		Name:          "生数 Vidu 协议视频 (vidu-video)",
		EndpointHint:  "POST /ent/v2/{text2video|img2video|start-end2video|reference2video}",
		Description:   "无限画布原生 Vidu 协议，完整支持文生、首帧、首尾帧与多主体参考一致性。",
	},
	{
		Code:          "minimax_hailuo_video",
		ScriptID:      "hailuo-video",
		Modality:      "video",
		ExecutionMode: "async",
		IconBrand:     "hailuo",
		Name:          "MiniMax 海螺协议视频 (hailuo-video)",
		EndpointHint:  "POST /v1/video_generation",
		Description:   "无限画布原生海螺 Hailuo 01/02/2.3 协议，支持文生视频与首尾帧控制。",
	},
	{
		Code:          "gemini_veo_video",
		ScriptID:      "gemini-video",
		Modality:      "video",
		ExecutionMode: "async",
		IconBrand:     "gemini",
		Name:          "Google Veo 协议视频 (gemini-video)",
		EndpointHint:  "POST /v1beta/models/{model}:predictLongRunning",
		Description:   "无限画布原生 Google Veo 协议，支持首尾帧、多参考图与音视频参考。",
	},
	{
		Code:          "openai_sora_video",
		ScriptID:      "openai-video",
		Modality:      "video",
		ExecutionMode: "async",
		IconBrand:     "openai",
		Name:          "OpenAI Videos 协议视频 (openai-video)",
		EndpointHint:  "POST /v1/videos",
		Description:   "无限画布原生 OpenAI Sora `/v1/videos` 协议（含单张参考图上传与二进制流拉取）。",
	},
	{
		Code:          "openai_multimodal_video",
		ScriptID:      "openai-multimodal-video",
		Modality:      "video",
		ExecutionMode: "async",
		IconBrand:     "openai",
		Name:          "OpenAI Videos 多模态扩展协议 (openai-multimodal-video)",
		EndpointHint:  "POST /v1/videos (first_frame / image[] / video[] / audio[])",
		Description:   "无限画布原生扩展 `/v1/videos` 协议，支持首尾帧及多模态参考素材上传。",
	},
	{
		Code:          "grok_video",
		ScriptID:      "grok-video-generations",
		Modality:      "video",
		ExecutionMode: "async",
		IconBrand:     "grok",
		Name:          "xAI Grok 协议视频 (grok-video-generations)",
		EndpointHint:  "POST /v1/videos/generations",
		Description:   "无限画布原生 xAI Grok 视频生成协议，支持首尾帧与多图参考。",
	},
	{
		Code:          "grok2api_video",
		ScriptID:      "grok2api-video",
		Modality:      "video",
		ExecutionMode: "async",
		IconBrand:     "grok",
		Name:          "Grok2API 协议视频 (grok2api-video)",
		EndpointHint:  "POST /v1/videos/generations",
		Description:   "无限画布原生 Grok2API 兼容视频生成协议。",
	},

	// 4. 语音合成 (tts) & 5. 音频生成 (music) 原生协议
	{
		Code:          "openai_speech",
		ScriptID:      "openai-audio",
		Modality:      "tts",
		ExecutionMode: "sync",
		IconBrand:     "openai",
		Name:          "OpenAI Speech 协议音频 (openai-audio)",
		EndpointHint:  "POST /v1/audio/speech",
		Description:   "无限画布原生 `/v1/audio/speech` 同步语音合成协议，兼容 OpenAI TTS、硅基流动 CosyVoice/FishAudio 及 New API。",
	},
	{
		Code:          "openai_chat_audio",
		ScriptID:      "openai-chat-audio",
		Modality:      "music",
		ExecutionMode: "sync",
		IconBrand:     "openai",
		Name:          "Chat Completions 协议音频 (openai-chat-audio)",
		EndpointHint:  "POST /v1/chat/completions (modalities: text+audio)",
		Description:   "无限画布原生 `/v1/chat/completions` 音频输出协议（兼容 `gpt-4o-audio-preview` 及返回音频链接的音乐/音效中转网关）。",
	},

	// 6. 语音识别 (asr) 标准转写协议（供视频复刻自动提取台词调用）
	{
		Code:          "openai_transcriptions",
		Modality:      "asr",
		ExecutionMode: "sync",
		IconBrand:     "openai",
		Name:          "OpenAI Transcriptions 语音识别协议",
		EndpointHint:  "POST /v1/audio/transcriptions",
		Description:   "标准 Whisper / SenseVoice `/v1/audio/transcriptions` 语音转写协议，供视频复刻台词提取使用。",
	},
}

var BuiltinChannelPresets = []ChannelPresetSpec{
	// ---------------- 文本模型预置模板 ----------------
	{
		ID:                 "text_deepseek",
		Modality:           "text",
		IconBrand:          "deepseek",
		VendorName:         "DeepSeek 深度求索",
		DefaultChannelName: "DeepSeek 官方开放平台",
		DefaultProtocol:    "openai_chat",
		DefaultBaseURL:     "https://api.deepseek.com/v1",
		ConsoleLocation:    "DeepSeek 开放平台 → 左侧菜单「API keys」→ 点击「创建 API key」",
		ConsoleURL:         "https://platform.deepseek.com/api_keys",
		DocsURL:            "https://api-docs.deepseek.com/zh-cn/",
		SetupNotes:         "原生兼容 openai-chat-text，自动透传 reasoning_content 思考链",
		RecommendedModels:  []string{"deepseek-v3-storyboard", "deepseek-chat", "deepseek-reasoner"},
	},
	{
		ID:                 "text_volc_ark",
		Modality:           "text",
		IconBrand:          "doubao",
		VendorName:         "字节跳动 · 火山方舟 (豆包)",
		DefaultChannelName: "字节火山方舟文本通道",
		DefaultProtocol:    "openai_chat",
		DefaultBaseURL:     "https://ark.cn-beijing.volces.com/api/v3",
		ConsoleLocation:    "火山方舟控制台 → 左下角「API Key 管理」创建密钥",
		ConsoleURL:         "https://console.volcengine.com/ark/region:ark+cn-beijing/apiKey",
		DocsURL:            "https://www.volcengine.com/docs/82379/1298454",
		SetupNotes:         "支持直接使用 Model ID（如 doubao-seed-1-6-250615）或推理接入点 ep-xxxx",
		RecommendedModels:  []string{"doubao-1-5-pro-32k", "deepseek-v3-storyboard"},
	},
	{
		ID:                 "text_aliyun_bailian",
		Modality:           "text",
		IconBrand:          "qwen",
		VendorName:         "阿里云 · 百炼 (通义千问)",
		DefaultChannelName: "阿里云百炼文本通道",
		DefaultProtocol:    "openai_chat",
		DefaultBaseURL:     "https://dashscope.aliyuncs.com/compatible-mode/v1",
		ConsoleLocation:    "阿里云百炼控制台 → 右上角「API-KEY」→ 创建我的 API-KEY",
		ConsoleURL:         "https://bailian.console.aliyun.com/?apiKey=1",
		DocsURL:            "https://help.aliyun.com/zh/model-studio/developer-reference/compatibility-of-openai-with-dashscope",
		SetupNotes:         "使用百炼 OpenAI 兼容端点，支持 qwen-max、qwen-plus、qwq-plus 等全系模型",
		RecommendedModels:  []string{"qwen-max", "qwen-plus", "qwq-plus"},
	},
	{
		ID:                 "text_openai",
		Modality:           "text",
		IconBrand:          "openai",
		VendorName:         "OpenAI 官方 (Responses)",
		DefaultChannelName: "OpenAI 官方推理通道",
		DefaultProtocol:    "openai_responses",
		DefaultBaseURL:     "https://api.openai.com/v1",
		ConsoleLocation:    "OpenAI Platform → Dashboard →「API keys」",
		ConsoleURL:         "https://platform.openai.com/api-keys",
		DocsURL:            "https://platform.openai.com/docs/api-reference/responses",
		SetupNotes:         "使用无限画布原生 openai-text (Responses) 协议，完整支持推理强度选择与工具循环",
		RecommendedModels:  []string{"gpt-4.1", "gpt-4o", "o4-mini"},
	},
	{
		ID:                 "text_anthropic",
		Modality:           "text",
		IconBrand:          "claude",
		VendorName:         "Anthropic (Claude)",
		DefaultChannelName: "Anthropic Claude 官方通道",
		DefaultProtocol:    "anthropic_messages",
		DefaultBaseURL:     "https://api.anthropic.com/v1",
		ConsoleLocation:    "Anthropic Console →「Settings」→「API Keys」",
		ConsoleURL:         "https://console.anthropic.com/settings/keys",
		DocsURL:            "https://docs.anthropic.com/en/api/messages",
		SetupNotes:         "使用无限画布原生 anthropic-text 协议，直通 Claude adaptive thinking",
		RecommendedModels:  []string{"claude-sonnet-4", "claude-3-7-sonnet"},
	},
	{
		ID:                 "text_google_gemini",
		Modality:           "text",
		IconBrand:          "gemini",
		VendorName:         "Google AI Studio (Gemini)",
		DefaultChannelName: "Google Gemini 官方通道",
		DefaultProtocol:    "gemini_generate",
		DefaultBaseURL:     "https://generativelanguage.googleapis.com/v1beta",
		ConsoleLocation:    "Google AI Studio → 左上角「Get API key」",
		ConsoleURL:         "https://aistudio.google.com/app/apikey",
		DocsURL:            "https://ai.google.dev/gemini-api/docs",
		SetupNotes:         "使用无限画布原生 gemini-text 协议，支持超长上下文与多模态看图工具",
		RecommendedModels:  []string{"gemini-2.5-pro", "gemini-2.5-flash"},
	},

	// ---------------- 生图模型预置模板 ----------------
	{
		ID:                 "image_openai_gpt",
		Modality:           "image",
		IconBrand:          "openai",
		VendorName:         "OpenAI / Flux 兼容网关 (Images)",
		DefaultChannelName: "OpenAI Images 生图通道",
		DefaultProtocol:    "openai_images",
		DefaultBaseURL:     "https://api.openai.com/v1",
		ConsoleLocation:    "OpenAI Platform / SiliconFlow / NewAPI →「API keys」",
		ConsoleURL:         "https://platform.openai.com/api-keys",
		DocsURL:            "https://platform.openai.com/docs/api-reference/images",
		SetupNotes:         "对齐无限画布原生 openai-image 协议，完整支持张数、透明背景与多参考图局部编辑",
		RecommendedModels:  []string{"gpt-image-1", "flux-kontext-pro"},
	},
	{
		ID:                 "image_volc_seedream",
		Modality:           "image",
		IconBrand:          "doubao",
		VendorName:         "字节跳动 · 火山方舟 (即梦 Seedream)",
		DefaultChannelName: "火山方舟即梦生图通道",
		DefaultProtocol:    "openai_images",
		DefaultBaseURL:     "https://ark.cn-beijing.volces.com/api/v3",
		ConsoleLocation:    "火山方舟控制台 →「API Key 管理」",
		ConsoleURL:         "https://console.volcengine.com/ark/region:ark+cn-beijing/apiKey",
		DocsURL:            "https://www.volcengine.com/docs/82379/1541523",
		SetupNotes:         "火山方舟 /api/v3/images/generations 原生兼容无限画布 openai-image 协议",
		RecommendedModels:  []string{"doubao-seedream-3.0-t2i", "doubao-seededit-3.0-i2i"},
	},
	{
		ID:                 "image_google_gemini",
		Modality:           "image",
		IconBrand:          "gemini",
		VendorName:         "Google Gemini Image (Nano-Banana)",
		DefaultChannelName: "Google Gemini 原生生图通道",
		DefaultProtocol:    "gemini_image",
		DefaultBaseURL:     "https://generativelanguage.googleapis.com/v1beta",
		ConsoleLocation:    "Google AI Studio →「Get API key」",
		ConsoleURL:         "https://aistudio.google.com/app/apikey",
		DocsURL:            "https://ai.google.dev/gemini-api/docs/image-generation",
		SetupNotes:         "对齐无限画布原生 gemini-image 协议，解锁 14 种比例与 512/1K/2K/4K 规格切换",
		RecommendedModels:  []string{"gemini-2.5-flash-image"},
	},

	// ---------------- 生视频模型预置模板 ----------------
	{
		ID:                 "video_volc_seedance",
		Modality:           "video",
		IconBrand:          "doubao",
		VendorName:         "字节跳动 · 火山方舟 (豆包 Seedance)",
		DefaultChannelName: "火山方舟 Seedance 官方通道",
		DefaultProtocol:    "volc_seedance",
		DefaultBaseURL:     "https://ark.cn-beijing.volces.com/api/v3",
		ConsoleLocation:    "火山方舟控制台 →「API Key 管理」",
		ConsoleURL:         "https://console.volcengine.com/ark/region:ark+cn-beijing/apiKey",
		DocsURL:            "https://www.volcengine.com/docs/82379/1366799",
		SetupNotes:         "对齐无限画布原生 seedance-video 协议，支持首尾帧、参考音视频与原生配音生成",
		RecommendedModels:  []string{"seedance-1.5-lite", "seedance-2.0-pro"},
	},
	{
		ID:                 "video_aliyun_wan",
		Modality:           "video",
		IconBrand:          "wan",
		VendorName:         "阿里云 · 百炼 (通义万相 Wan)",
		DefaultChannelName: "阿里云百炼万相视频通道",
		DefaultProtocol:    "aliyun_wan_video",
		DefaultBaseURL:     "https://dashscope.aliyuncs.com/api/v1",
		ConsoleLocation:    "阿里云百炼控制台 → 右上角「API-KEY」",
		ConsoleURL:         "https://bailian.console.aliyun.com/?apiKey=1",
		DocsURL:            "https://help.aliyun.com/zh/model-studio/developer-reference/video-generation-wanx",
		SetupNotes:         "对齐无限画布原生 wan-video 协议，支持首尾帧 (-kf2v)、语音驱动 (-s2v) 与多素材参考",
		RecommendedModels:  []string{"wan2.6-t2v", "wan2.6-i2v"},
	},
	{
		ID:                 "video_kling",
		Modality:           "video",
		IconBrand:          "kling",
		VendorName:         "快手 · 可灵商业开放平台 (Kling)",
		DefaultChannelName: "可灵官方商业通道",
		DefaultProtocol:    "kling_video",
		DefaultBaseURL:     "https://api.klingai.com/v1",
		ConsoleLocation:    "可灵开放平台 →「密钥管理」",
		ConsoleURL:         "https://app.klingai.com/cn/dev/console",
		DocsURL:            "https://docs.qingque.cn/d/home/eZQClW2d753e8b9c",
		SetupNotes:         "对齐无限画布原生 kling-video 协议，支持文生、图生与尾帧 image_tail 控制",
		RecommendedModels:  []string{"kling-v2.5-pro", "kling-v2-master"},
	},
	{
		ID:                 "video_vidu",
		Modality:           "video",
		IconBrand:          "vidu",
		VendorName:         "生数科技 · Vidu 开放平台",
		DefaultChannelName: "生数 Vidu 官方视频通道",
		DefaultProtocol:    "vidu_video",
		DefaultBaseURL:     "https://api.vidu.cn/ent/v2",
		ConsoleLocation:    "Vidu 开放平台控制台 →「API Keys」",
		ConsoleURL:         "https://platform.vidu.cn/",
		DocsURL:            "https://platform.vidu.cn/docs",
		SetupNotes:         "对齐无限画布原生 vidu-video 协议，支持文生、首尾帧与多主体参考一致性",
		RecommendedModels:  []string{"vidu-q2", "vidu-2.0"},
	},
	{
		ID:                 "video_minimax_hailuo",
		Modality:           "video",
		IconBrand:          "hailuo",
		VendorName:         "MiniMax · 海螺视频 (Hailuo)",
		DefaultChannelName: "MiniMax 海螺视频通道",
		DefaultProtocol:    "minimax_hailuo_video",
		DefaultBaseURL:     "https://api.minimaxi.com/v1",
		ConsoleLocation:    "MiniMax 开放平台 →「账户管理」→「接口密钥」",
		ConsoleURL:         "https://platform.minimaxi.com/user-center/basic-information/interface-key",
		DocsURL:            "https://platform.minimaxi.com/document/video_generation",
		SetupNotes:         "对齐无限画布原生 hailuo-video 协议，支持文生与首尾帧电影感运镜",
		RecommendedModels:  []string{"hailuo-02", "t2v-01-director"},
	},
	{
		ID:                 "video_google_veo",
		Modality:           "video",
		IconBrand:          "gemini",
		VendorName:         "Google AI Studio (Veo)",
		DefaultChannelName: "Google Veo 官方视频通道",
		DefaultProtocol:    "gemini_veo_video",
		DefaultBaseURL:     "https://generativelanguage.googleapis.com/v1beta",
		ConsoleLocation:    "Google AI Studio →「Get API key」",
		ConsoleURL:         "https://aistudio.google.com/app/apikey",
		DocsURL:            "https://ai.google.dev/gemini-api/docs/video",
		SetupNotes:         "对齐无限画布原生 gemini-video (predictLongRunning) 协议",
		RecommendedModels:  []string{"veo-2.0-generate-001"},
	},

	// ---------------- 语音合成 (tts) & 音频生成 (music) & 语音识别 (asr) ----------------
	{
		ID:                 "tts_openai_speech",
		Modality:           "tts",
		IconBrand:          "openai",
		VendorName:         "OpenAI Speech / 硅基流动 CosyVoice",
		DefaultChannelName: "OpenAI Speech 通用配音通道",
		DefaultProtocol:    "openai_speech",
		DefaultBaseURL:     "https://api.openai.com/v1",
		ConsoleLocation:    "OpenAI Platform / SiliconFlow →「API keys」",
		ConsoleURL:         "https://platform.openai.com/api-keys",
		DocsURL:            "https://platform.openai.com/docs/api-reference/audio/createSpeech",
		SetupNotes:         "对齐无限画布原生 openai-audio (/v1/audio/speech) 协议",
		RecommendedModels:  []string{"gpt-4o-mini-tts", "minimax-speech-2.8"},
	},
	{
		ID:                 "music_chat_audio",
		Modality:           "music",
		IconBrand:          "openai",
		VendorName:         "Chat Audio / NewAPI 音乐音频通道",
		DefaultChannelName: "音频与配乐生成通道",
		DefaultProtocol:    "openai_chat_audio",
		DefaultBaseURL:     "https://api.openai.com/v1",
		ConsoleLocation:    "OpenAI Platform / NewAPI 聚合网关 →「API keys」",
		ConsoleURL:         "https://platform.openai.com/api-keys",
		DocsURL:            "https://platform.openai.com/docs/guides/audio",
		SetupNotes:         "对齐无限画布原生 openai-chat-audio 协议（支持音频数据或音频链接返回）",
		RecommendedModels:  []string{"gpt-4o-audio-preview", "suno-v4"},
	},
	{
		ID:                 "asr_silicon_sensevoice",
		Modality:           "asr",
		IconBrand:          "qwen",
		VendorName:         "SiliconFlow / OpenAI Whisper ASR",
		DefaultChannelName: "SenseVoice / Whisper 语音识别通道",
		DefaultProtocol:    "openai_transcriptions",
		DefaultBaseURL:     "https://api.siliconflow.cn/v1",
		ConsoleLocation:    "硅基流动 / OpenAI →「API 密钥」",
		ConsoleURL:         "https://cloud.siliconflow.cn/account/ak",
		DocsURL:            "https://docs.siliconflow.cn/cn/api-reference/audio/create-audio-transcriptions",
		SetupNotes:         "标准 /v1/audio/transcriptions 接口，供视频复刻自动提取口播文案使用",
		RecommendedModels:  []string{"sensevoice-asr-cloud", "gpt-4o-transcribe"},
	},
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
