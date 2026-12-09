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
	Modality      string `json:"modality"`       // "text" | "image" | "video" | "tts" | "music" | "asr"
	ExecutionMode string `json:"execution_mode"` // "sync" | "async"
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

var BuiltinProtocols = []ProtocolSpec{
	// 1. 文本模型 4 种通用标准协议
	{
		Code:         "openai_chat",
		Modality:     "text",
		Name:         "OpenAI Chat Completions 协议",
		EndpointHint: "POST {base_url}/chat/completions",
		Description:  "最通用的对话与分镜生成协议，兼容 OpenAI、DeepSeek、火山方舟、阿里百炼、硅基流动、月之暗面及 New API 中转。",
	},
	{
		Code:         "openai_responses",
		Modality:     "text",
		Name:         "OpenAI Responses 协议",
		EndpointHint: "POST {base_url}/responses",
		Description:  "OpenAI 新一代原生推理与多模态响应协议（GPT-4.1 / o3 / o4-mini 等）。",
	},
	{
		Code:         "anthropic_messages",
		Modality:     "text",
		Name:         "Anthropic Messages 协议",
		EndpointHint: "POST {base_url}/messages",
		Description:  "Claude 原生 Messages 接口规范，支持自适应深度思考与长文本分镜脚本创作。",
	},
	{
		Code:         "gemini_generate",
		Modality:     "text",
		Name:         "Google Gemini GenerateContent 协议",
		EndpointHint: "POST {base_url}/models/{model}:generateContent",
		Description:  "Google AI Studio / Vertex Gemini 原生多模态文本生成接口。",
	},

	// 2. 生图模型协议
	{
		Code:         "openai_images",
		Modality:     "image",
		Name:         "OpenAI Images 通用生图/编辑协议",
		EndpointHint: "POST {base_url}/images/generations & /images/edits",
		Description:  "兼容 GPT-Image、硅基流动 Flux/Kolors、New API 生图转发及标准 OpenAI Images 接口。",
	},
	{
		Code:         "volc_seedream_image",
		Modality:     "image",
		Name:         "字节火山方舟（即梦 / 豆包生图）协议",
		EndpointHint: "POST {base_url}/images/generations",
		Description:  "对接字节火山方舟 Doubao Seedream / 即梦视觉大模型。",
	},
	{
		Code:         "aliyun_wanx_image",
		Modality:     "image",
		Name:         "阿里百炼（通义万相生图）异步协议",
		EndpointHint: "POST {base_url}/services/aigc/text2image/image-synthesis",
		Description:  "对接阿里云百炼通义万相 Wanx 2.1 / Flux 官方异步生图任务接口。",
	},
	{
		Code:         "gemini_image",
		Modality:     "image",
		Name:         "Google Gemini / Imagen 原生生图协议",
		EndpointHint: "POST {base_url}/models/{model}:generateContent",
		Description:  "对接 Gemini 2.5 Flash Image / Imagen 3 原生图文生成与局部重绘接口。",
	},
	{
		Code:         "flux_image",
		Modality:     "image",
		Name:         "Black Forest Labs Flux 原生协议",
		EndpointHint: "POST {base_url}/flux-kontext-pro",
		Description:  "对接 BFL 官方 Flux Kontext Pro / Max 多参考角色一致性图像生成接口。",
	},

	// 3. 生视频模型协议
	{
		Code:         "volc_seedance",
		Modality:     "video",
		Name:         "字节火山方舟 Seedance 视频协议",
		EndpointHint: "POST {base_url}/contents/generations/tasks",
		Description:  "豆包 Seedance 视频生成异步任务协议，原生支持文生视频、首尾帧及多主体参考图。",
	},
	{
		Code:         "aliyun_wan_video",
		Modality:     "video",
		Name:         "阿里百炼通义万相 Wan 视频协议",
		EndpointHint: "POST {base_url}/services/aigc/video-generation/video-synthesis",
		Description:  "阿里云百炼万相 Wan 2.6 / 2.7 异步视频生成与轮询协议，支持文生、图生与首尾帧。",
	},
	{
		Code:         "kling_video",
		Modality:     "video",
		Name:         "快手可灵 Kling 视频协议",
		EndpointHint: "POST {base_url}/videos/{text2video|image2video}",
		Description:  "快手可灵商业开放平台异步视频生成协议，支持 720p/1080p 与 5s/10s 镜头控制。",
	},
	{
		Code:         "vidu_video",
		Modality:     "video",
		Name:         "生数科技 Vidu 视频协议",
		EndpointHint: "POST {base_url}/ent/v2/{text2video|img2video|reference2video}",
		Description:  "生数 Vidu Q2 / 2.0 多参考主体一致性与首尾帧异步视频协议。",
	},
	{
		Code:         "minimax_hailuo_video",
		Modality:     "video",
		Name:         "MiniMax 海螺视频协议",
		EndpointHint: "POST {base_url}/video_generation",
		Description:  "MiniMax 稀宇海螺 Hailuo-02 影视级运镜异步视频生成协议。",
	},
	{
		Code:         "openai_sora_video",
		Modality:     "video",
		Name:         "OpenAI Videos (Sora) 通用视频协议",
		EndpointHint: "POST {base_url}/videos",
		Description:  "兼容 OpenAI Sora 及各类 New API 统一 `/v1/videos` 视频中转协议。",
	},
	{
		Code:         "gemini_veo_video",
		Modality:     "video",
		Name:         "Google Veo 视频协议",
		EndpointHint: "POST {base_url}/models/{model}:predictLongRunning",
		Description:  "Google Veo 2 / Veo 3 原生异步长任务视频生成协议。",
	},

	// 4. 语音合成 (tts) 同步协议
	{
		Code:          "openai_speech",
		Modality:      "tts",
		ExecutionMode: "sync",
		IconBrand:     "openai",
		Name:          "OpenAI Speech 通用 TTS 协议",
		EndpointHint:  "POST {base_url}/audio/speech",
		Description:   "通用同步语音合成协议，兼容 OpenAI TTS、硅基流动 CosyVoice/FishAudio 及 New API",
	},
	{
		Code:          "minimax_tts",
		Modality:      "tts",
		ExecutionMode: "sync",
		IconBrand:     "minimax",
		Name:          "MiniMax Speech T2A 配音与声音复刻协议",
		EndpointHint:  "POST {base_url}/t2a_v2",
		Description:   "MiniMax Speech-02-HD / 2.8 多情绪口播与零样本声音复刻接口",
	},
	{
		Code:          "aliyun_cosyvoice",
		Modality:      "tts",
		ExecutionMode: "sync",
		IconBrand:     "qwen",
		Name:          "阿里百炼 CosyVoice / Qwen-TTS 协议",
		EndpointHint:  "POST {base_url}/services/aigc/text2audio/generation",
		Description:   "阿里云百炼 CosyVoice v2 与 Qwen-TTS 拟人口播合成协议",
	},
	{
		Code:          "volc_openspeech",
		Modality:      "tts",
		ExecutionMode: "sync",
		IconBrand:     "doubao",
		Name:          "字节火山语音（豆包 TTS / 声音复刻）协议",
		EndpointHint:  "POST {base_url}/tts",
		Description:   "字节火山语音开放平台大模型配音与精品音色合成接口",
	},
	{
		Code:          "elevenlabs_tts",
		Modality:      "tts",
		ExecutionMode: "sync",
		IconBrand:     "elevenlabs",
		Name:          "ElevenLabs Text-to-Speech 协议",
		EndpointHint:  "POST {base_url}/text-to-speech/{voice_id}",
		Description:   "ElevenLabs Multilingual v2 / Flash v2.5 影视级多语种配音协议",
	},

	// 5. 音频生成 (music) 异步任务协议（BGM 配乐 + SFX 环境音效）
	{
		Code:          "suno_music",
		Modality:      "music",
		ExecutionMode: "async",
		IconBrand:     "suno",
		Name:          "Suno 音乐生成异步任务协议",
		EndpointHint:  "POST {base_url}/suno/submit/music & GET /suno/fetch/{id}",
		Description:   "Suno v4 / v4.5 提示词与歌词生曲异步轮询协议，兼容各类 Suno API 与 New API /suno 路由",
	},
	{
		Code:          "minimax_music",
		Modality:      "music",
		ExecutionMode: "async",
		IconBrand:     "minimax",
		Name:          "MiniMax Music 配乐生成协议",
		EndpointHint:  "POST {base_url}/music_generation",
		Description:   "MiniMax Music-01 / 1.5 原生人声歌曲与影视 BGM 配乐生成接口",
	},
	{
		Code:          "elevenlabs_sfx",
		Modality:      "music",
		ExecutionMode: "async",
		IconBrand:     "elevenlabs",
		Name:          "ElevenLabs Sound Effects 音效生成协议",
		EndpointHint:  "POST {base_url}/sound-generation",
		Description:   "ElevenLabs 文字生成环境音效、转场拟音与影视 Foley 音效接口",
	},
	{
		Code:          "fal_audio_gen",
		Modality:      "music",
		ExecutionMode: "async",
		IconBrand:     "stability",
		Name:          "Fal.ai / Stable Audio 通用音频生成协议",
		EndpointHint:  "POST {base_url}/fal-ai/stable-audio",
		Description:   "兼容 Fal.ai 队列协议的 Stable Audio 2.0 / MMAudio 视频配音配乐生成接口",
	},

	// 6. 语音识别 (asr) 转写与字幕协议
	{
		Code:          "openai_transcriptions",
		Modality:      "asr",
		ExecutionMode: "sync",
		IconBrand:     "openai",
		Name:          "OpenAI Transcriptions 通用语音识别协议",
		EndpointHint:  "POST {base_url}/audio/transcriptions",
		Description:   "标准 multipart 语音转文字/SRT 时间轴协议，兼容 Whisper、GPT-4o-Transcribe、硅基流动 SenseVoice 与 Groq",
	},
	{
		Code:          "aliyun_paraformer_asr",
		Modality:      "asr",
		ExecutionMode: "async",
		IconBrand:     "qwen",
		Name:          "阿里百炼 SenseVoice / Paraformer 语音识别协议",
		EndpointHint:  "POST {base_url}/services/audio/asr/transcription",
		Description:   "阿里云百炼 SenseVoice 与 Paraformer 长音视频高精度转写与说话人分离协议",
	},
	{
		Code:          "volc_auc_asr",
		Modality:      "asr",
		ExecutionMode: "async",
		IconBrand:     "doubao",
		Name:          "字节火山大模型录音文件识别协议",
		EndpointHint:  "POST {base_url}/auc/bigmodel/submit",
		Description:   "字节跳动火山语音大模型音视频字幕提取与逐字时间戳协议",
	},
}

var BuiltinChannelPresets = []ChannelPresetSpec{
	// ===== 文本 (text) 厂商模板 =====
	{
		ID:                 "text_deepseek",
		Modality:           "text",
		VendorName:         "DeepSeek 官方",
		DefaultChannelName: "DeepSeek 官方开放平台",
		DefaultProtocol:    "openai_chat",
		DefaultBaseURL:     "https://api.deepseek.com/v1",
		ConsoleLocation:    "DeepSeek 开放平台 → 左侧菜单「API keys」→ 点击「创建 API key」",
		ConsoleURL:         "https://platform.deepseek.com/api_keys",
		DocsURL:            "https://api-docs.deepseek.com/zh-cn/",
		SetupNotes:         "原生兼容 OpenAI Chat 协议；常用模型名：deepseek-chat（V3）、deepseek-reasoner（R1）。",
		RecommendedModels:  []string{"deepseek-v3-storyboard", "deepseek-chat", "deepseek-reasoner"},
	},
	{
		ID:                 "text_volc_ark",
		Modality:           "text",
		VendorName:         "字节火山方舟",
		DefaultChannelName: "火山方舟大模型通道",
		DefaultProtocol:    "openai_chat",
		DefaultBaseURL:     "https://ark.cn-beijing.volces.com/api/v3",
		ConsoleLocation:    "火山方舟控制台 → 左下角「API Key 管理」创建密钥；在「开通管理」开通对应模型",
		ConsoleURL:         "https://console.volcengine.com/ark/region:ark+cn-beijing/apiKey",
		DocsURL:            "https://www.volcengine.com/docs/82379/1298454",
		SetupNotes:         "支持直接填写火山标准 Model ID（如 doubao-1-5-pro-32k-250115 或 deepseek-v3-250324），也可通过「模型映射」指向自定义推理接入点 ep-xxxx。",
		RecommendedModels:  []string{"deepseek-v3-storyboard", "doubao-1.5-pro-32k", "deepseek-r1"},
	},
	{
		ID:                 "text_aliyun_bailian",
		Modality:           "text",
		VendorName:         "阿里云百炼",
		DefaultChannelName: "阿里云百炼（通义千问）",
		DefaultProtocol:    "openai_chat",
		DefaultBaseURL:     "https://dashscope.aliyuncs.com/compatible-mode/v1",
		ConsoleLocation:    "阿里云百炼控制台 → 右上角头像 / 密钥管理 →「API-KEY」→ 创建 API-KEY",
		ConsoleURL:         "https://bailian.console.aliyun.com/?apiKey=1",
		DocsURL:            "https://help.aliyun.com/zh/model-studio/developer-reference/compatibility-of-openai-with-dashscope",
		SetupNotes:         "文本请使用 compatible-mode/v1 地址；支持 qwen-max、qwen-plus、qwen-turbo 及百炼托管的 deepseek-v3。",
		RecommendedModels:  []string{"qwen-max", "qwen-plus", "deepseek-v3-storyboard"},
	},
	{
		ID:                 "text_siliconflow",
		Modality:           "text",
		VendorName:         "硅基流动 SiliconFlow",
		DefaultChannelName: "硅基流动聚合云",
		DefaultProtocol:    "openai_chat",
		DefaultBaseURL:     "https://api.siliconflow.cn/v1",
		ConsoleLocation:    "SiliconCloud 控制台 → 左侧「API 密钥」→「新建 API 密钥」",
		ConsoleURL:         "https://cloud.siliconflow.cn/account/ak",
		DocsURL:            "https://docs.siliconflow.cn/cn/api-reference/chat-completions/chat-completions",
		SetupNotes:         "若映射到硅基流动带命名空间的模型（如 deepseek-ai/DeepSeek-V3），可在下方模型映射中配置。",
		RecommendedModels:  []string{"deepseek-v3-storyboard", "qwen-plus"},
	},
	{
		ID:                 "text_openai",
		Modality:           "text",
		VendorName:         "OpenAI 官方",
		DefaultChannelName: "OpenAI 官方通道",
		DefaultProtocol:    "openai_responses",
		DefaultBaseURL:     "https://api.openai.com/v1",
		ConsoleLocation:    "OpenAI Platform → Dashboard →「API keys」→「Create new secret key」",
		ConsoleURL:         "https://platform.openai.com/api-keys",
		DocsURL:            "https://platform.openai.com/docs/api-reference/responses",
		SetupNotes:         "可根据需要下拉切换 OpenAI Responses 或 OpenAI Chat Completions 协议。",
		RecommendedModels:  []string{"gpt-4.1", "gpt-4o", "gpt-4o-mini"},
	},
	{
		ID:                 "text_anthropic",
		Modality:           "text",
		VendorName:         "Anthropic Claude",
		DefaultChannelName: "Anthropic Claude 官方",
		DefaultProtocol:    "anthropic_messages",
		DefaultBaseURL:     "https://api.anthropic.com/v1",
		ConsoleLocation:    "Anthropic Console → Settings →「API Keys」→「Create Key」",
		ConsoleURL:         "https://console.anthropic.com/settings/keys",
		DocsURL:            "https://docs.anthropic.com/en/api/messages",
		SetupNotes:         "使用原生 Anthropic Messages (/v1/messages) 协议调用 Claude 系列模型。",
		RecommendedModels:  []string{"claude-sonnet-4", "claude-3-7-sonnet"},
	},
	{
		ID:                 "text_gemini",
		Modality:           "text",
		VendorName:         "Google Gemini",
		DefaultChannelName: "Google AI Studio (Gemini)",
		DefaultProtocol:    "gemini_generate",
		DefaultBaseURL:     "https://generativelanguage.googleapis.com/v1beta",
		ConsoleLocation:    "Google AI Studio → 左上角「Get API key」→「Create API key」",
		ConsoleURL:         "https://aistudio.google.com/app/apikey",
		DocsURL:            "https://ai.google.dev/gemini-api/docs/text-generation",
		SetupNotes:         "原生 Google Gemini GenerateContent 协议，支持超长上下文剧本分析。",
		RecommendedModels:  []string{"gemini-2.5-pro", "gemini-2.5-flash"},
	},
	{
		ID:                 "text_newapi",
		Modality:           "text",
		VendorName:         "New API / 聚合中转",
		DefaultChannelName: "New API 聚合负载中转",
		DefaultProtocol:    "openai_chat",
		DefaultBaseURL:     "https://your-newapi-host.example.com/v1",
		ConsoleLocation:    "你的 New API 站点后台 →「令牌管理 (Tokens)」→ 添加令牌并复制 sk- 密钥",
		ConsoleURL:         "https://docs.newapi.pro/",
		DocsURL:            "https://docs.newapi.pro/api/",
		SetupNotes:         "可同时兼容 OpenAI Chat / Anthropic / Gemini 协议；若该站点开启了 /api/pricing，还可在模型列表页同步其公开价格。",
		RecommendedModels:  []string{"deepseek-v3-storyboard", "gpt-4o", "claude-sonnet-4", "gemini-2.5-pro"},
	},

	// ===== 生图 (image) 厂商模板 =====
	{
		ID:                 "image_flux_bfl",
		Modality:           "image",
		VendorName:         "Flux (BFL 官方)",
		DefaultChannelName: "Flux Kontext 官方通道",
		DefaultProtocol:    "flux_image",
		DefaultBaseURL:     "https://api.bfl.ai/v1",
		ConsoleLocation:    "Black Forest Labs Portal →「API Keys」→ 创建密钥",
		ConsoleURL:         "https://dashboard.bfl.ai/",
		DocsURL:            "https://docs.bfl.ai/",
		SetupNotes:         "支持 Flux Kontext Pro / Max 角色与场景高一致性分镜生图。",
		RecommendedModels:  []string{"flux-kontext-pro", "flux-1.1-pro"},
	},
	{
		ID:                 "image_volc_seedream",
		Modality:           "image",
		VendorName:         "字节火山（即梦/豆包生图）",
		DefaultChannelName: "火山方舟即梦生图通道",
		DefaultProtocol:    "volc_seedream_image",
		DefaultBaseURL:     "https://ark.cn-beijing.volces.com/api/v3",
		ConsoleLocation:    "火山方舟控制台 →「API Key 管理」→ 开通豆包 Seedream 视觉生成模型",
		ConsoleURL:         "https://console.volcengine.com/ark/region:ark+cn-beijing/apiKey",
		DocsURL:            "https://www.volcengine.com/docs/82379/1541523",
		SetupNotes:         "中文提示词与国风/影视分镜构图表现优异，支持多画幅分辨率。",
		RecommendedModels:  []string{"doubao-seedream-3.0"},
	},
	{
		ID:                 "image_aliyun_wanx",
		Modality:           "image",
		VendorName:         "阿里百炼（通义万相生图）",
		DefaultChannelName: "阿里百炼万相生图通道",
		DefaultProtocol:    "aliyun_wanx_image",
		DefaultBaseURL:     "https://dashscope.aliyuncs.com/api/v1",
		ConsoleLocation:    "阿里云百炼控制台 → 右上角「API-KEY」管理 → 创建密钥",
		ConsoleURL:         "https://bailian.console.aliyun.com/?apiKey=1",
		DocsURL:            "https://help.aliyun.com/zh/model-studio/developer-reference/tongyi-wanxiang",
		SetupNotes:         "注意生图异步接口 Base URL 为 /api/v1（不同于文本的 compatible-mode/v1）。",
		RecommendedModels:  []string{"wanx-2.1-t2i-plus"},
	},
	{
		ID:                 "image_openai_gpt",
		Modality:           "image",
		VendorName:         "OpenAI / 兼容生图网关",
		DefaultChannelName: "OpenAI GPT-Image 生图通道",
		DefaultProtocol:    "openai_images",
		DefaultBaseURL:     "https://api.openai.com/v1",
		ConsoleLocation:    "OpenAI Platform →「API keys」或你的硅基流动 / New API 控制台令牌页",
		ConsoleURL:         "https://platform.openai.com/api-keys",
		DocsURL:            "https://platform.openai.com/docs/api-reference/images",
		SetupNotes:         "通用 /v1/images/generations 与 /v1/images/edits 协议，支持参考图重绘与透明背景。",
		RecommendedModels:  []string{"gpt-image-1", "flux-kontext-pro"},
	},
	{
		ID:                 "image_gemini",
		Modality:           "image",
		VendorName:         "Google Gemini 生图",
		DefaultChannelName: "Google Gemini Image 通道",
		DefaultProtocol:    "gemini_image",
		DefaultBaseURL:     "https://generativelanguage.googleapis.com/v1beta",
		ConsoleLocation:    "Google AI Studio →「Get API key」",
		ConsoleURL:         "https://aistudio.google.com/app/apikey",
		DocsURL:            "https://ai.google.dev/gemini-api/docs/image-generation",
		SetupNotes:         "支持多轮对话式改图与多图融合构图（gemini-2.5-flash-image）。",
		RecommendedModels:  []string{"gemini-2.5-flash-image"},
	},

	// ===== 生视频 (video) 厂商模板 =====
	{
		ID:                 "video_volc_seedance",
		Modality:           "video",
		VendorName:         "字节火山方舟 (Seedance)",
		DefaultChannelName: "火山方舟 Seedance 官方通道",
		DefaultProtocol:    "volc_seedance",
		DefaultBaseURL:     "https://ark.cn-beijing.volces.com/api/v3",
		ConsoleLocation:    "火山方舟控制台 →「API Key 管理」；在「开通管理 → 视觉大模型」开通 Doubao-Seedance 系列",
		ConsoleURL:         "https://console.volcengine.com/ark/region:ark+cn-beijing/apiKey",
		DocsURL:            "https://www.volcengine.com/docs/82379/1366799",
		SetupNotes:         "原生 /api/v3/contents/generations/tasks 协议，完整支持文生、首尾帧控制与多角色参考图。",
		RecommendedModels:  []string{"seedance-1.5-lite", "seedance-2.0-pro"},
	},
	{
		ID:                 "video_aliyun_wan",
		Modality:           "video",
		VendorName:         "阿里云百炼 (万相 Wan)",
		DefaultChannelName: "阿里百炼通义万相视频通道",
		DefaultProtocol:    "aliyun_wan_video",
		DefaultBaseURL:     "https://dashscope.aliyuncs.com/api/v1",
		ConsoleLocation:    "阿里云百炼控制台 → 右上角「API-KEY」→ 开通通义万相视频生成服务",
		ConsoleURL:         "https://bailian.console.aliyun.com/?apiKey=1",
		DocsURL:            "https://help.aliyun.com/zh/model-studio/developer-reference/wan-video-generation",
		SetupNotes:         "使用百炼原生 /api/v1 异步任务协议，自动处理任务创建与 /tasks/{id} 状态轮询。",
		RecommendedModels:  []string{"wan-2.6-i2v", "wan-2.6-t2v"},
	},
	{
		ID:                 "video_kling",
		Modality:           "video",
		VendorName:         "快手可灵 (Kling AI)",
		DefaultChannelName: "快手可灵商业开放通道",
		DefaultProtocol:    "kling_video",
		DefaultBaseURL:     "https://api.klingai.com/v1",
		ConsoleLocation:    "可灵 AI 开放平台 →「控制台 → API 密钥管理」获取密钥或已签发 Bearer Token",
		ConsoleURL:         "https://app.klingai.com/cn/dev/console",
		DocsURL:            "https://app.klingai.com/cn/dev/document-api",
		SetupNotes:         "支持 kling-v2.5-pro / kling-v2.0-master 文生视频与首尾帧图生视频。",
		RecommendedModels:  []string{"kling-v2.5-pro", "kling-v2.0-master"},
	},
	{
		ID:                 "video_vidu",
		Modality:           "video",
		VendorName:         "生数科技 (Vidu)",
		DefaultChannelName: "生数 Vidu 官方视频通道",
		DefaultProtocol:    "vidu_video",
		DefaultBaseURL:     "https://api.vidu.cn",
		ConsoleLocation:    "Vidu 开放平台 →「API Keys」→ 创建生产密钥",
		ConsoleURL:         "https://platform.vidu.cn/",
		DocsURL:            "https://platform.vidu.cn/docs",
		SetupNotes:         "擅长动漫与多主体参考一致性视频生成（Vidu Q2 Turbo / Pro）。",
		RecommendedModels:  []string{"vidu-q2-turbo", "vidu-q2-pro"},
	},
	{
		ID:                 "video_minimax_hailuo",
		Modality:           "video",
		VendorName:         "MiniMax 海螺视频",
		DefaultChannelName: "MiniMax 海螺视频官方通道",
		DefaultProtocol:    "minimax_hailuo_video",
		DefaultBaseURL:     "https://api.minimax.chat/v1",
		ConsoleLocation:    "MiniMax 开放平台 →「账户管理 → 接口密钥」→ 创建新密钥",
		ConsoleURL:         "https://platform.minimaxi.com/user-center/basic-information/interface-key",
		DocsURL:            "https://platform.minimaxi.com/document/video_generation",
		SetupNotes:         "支持 Hailuo-02 电影级运镜指令控制。",
		RecommendedModels:  []string{"hailuo-02"},
	},

	// ===== 语音合成 (tts) 厂商模板 =====
	{
		ID:                 "tts_minimax_speech",
		Modality:           "tts",
		IconBrand:          "minimax",
		VendorName:         "MiniMax 语音 (Speech)",
		DefaultChannelName: "MiniMax Speech 2.8 配音通道",
		DefaultProtocol:    "minimax_tts",
		DefaultBaseURL:     "https://api.minimax.chat/v1",
		ConsoleLocation:    "MiniMax 开放平台 →「账户管理 → 接口密钥」→ 创建密钥",
		ConsoleURL:         "https://platform.minimaxi.com/user-center/basic-information/interface-key",
		DocsURL:            "https://platform.minimaxi.com/document/T2A%20V2",
		SetupNotes:         "支持高拟真多语种情绪口播与自定义音色复刻（minimax-speech-2.8）",
		RecommendedModels:  []string{"minimax-speech-2.8"},
	},
	{
		ID:                 "tts_aliyun_cosyvoice",
		Modality:           "tts",
		IconBrand:          "qwen",
		VendorName:         "阿里百炼 (CosyVoice)",
		DefaultChannelName: "阿里百炼 CosyVoice 配音通道",
		DefaultProtocol:    "aliyun_cosyvoice",
		DefaultBaseURL:     "https://dashscope.aliyuncs.com/api/v1",
		ConsoleLocation:    "阿里云百炼控制台 → 右上角「API-KEY」管理",
		ConsoleURL:         "https://bailian.console.aliyun.com/?apiKey=1",
		DocsURL:            "https://help.aliyun.com/zh/model-studio/developer-reference/cosyvoice",
		SetupNotes:         "支持 CosyVoice v2 与 Qwen-TTS 自然口播配音及声音复刻",
		RecommendedModels:  []string{"cosyvoice-v2"},
	},
	{
		ID:                 "tts_volc_speech",
		Modality:           "tts",
		IconBrand:          "doubao",
		VendorName:         "字节火山豆包语音",
		DefaultChannelName: "火山豆包语音合成通道",
		DefaultProtocol:    "volc_openspeech",
		DefaultBaseURL:     "https://openspeech.bytedance.com/api/v1",
		ConsoleLocation:    "火山引擎语音技术控制台 →「应用管理」→ 获取 Access Token",
		ConsoleURL:         "https://console.volcengine.com/speech/app",
		DocsURL:            "https://www.volcengine.com/docs/6561/79820",
		SetupNotes:         "支持豆包大模型精品解说、短剧对白与多情感角色配音",
		RecommendedModels:  []string{"doubao-tts-pro"},
	},
	{
		ID:                 "tts_elevenlabs",
		Modality:           "tts",
		IconBrand:          "elevenlabs",
		VendorName:         "ElevenLabs 官方配音",
		DefaultChannelName: "ElevenLabs 影视级多语种配音",
		DefaultProtocol:    "elevenlabs_tts",
		DefaultBaseURL:     "https://api.elevenlabs.io/v1",
		ConsoleLocation:    "ElevenLabs Dashboard → 左下角头像 →「API Keys」→ Create API Key",
		ConsoleURL:         "https://elevenlabs.io/app/settings/api-keys",
		DocsURL:            "https://elevenlabs.io/docs/api-reference/text-to-speech/convert",
		SetupNotes:         "海外出海短剧与多语种情感旁白首选，支持 eleven-multilingual-v2",
		RecommendedModels:  []string{"eleven-multilingual-v2"},
	},
	{
		ID:                 "tts_openai_silicon",
		Modality:           "tts",
		IconBrand:          "siliconcloud",
		VendorName:         "OpenAI / 硅基流动通用 TTS",
		DefaultChannelName: "通用 OpenAI Speech 配音通道",
		DefaultProtocol:    "openai_speech",
		DefaultBaseURL:     "https://api.siliconflow.cn/v1",
		ConsoleLocation:    "SiliconCloud / OpenAI / New API 控制台 →「API 密钥」",
		ConsoleURL:         "https://cloud.siliconflow.cn/account/ak",
		DocsURL:            "https://docs.siliconflow.cn/cn/api-reference/audio/create-speech",
		SetupNotes:         "标准 /v1/audio/speech 协议，兼容 OpenAI TTS-1-HD、FishAudio 与 CosyVoice 托管版",
		RecommendedModels:  []string{"openai-tts-1-hd", "cosyvoice-v2"},
	},

	// ===== 音频生成 (music) 厂商模板（BGM 配乐 & 环境音效 SFX） =====
	{
		ID:                 "music_suno",
		Modality:           "music",
		IconBrand:          "suno",
		VendorName:         "Suno 音乐生成",
		DefaultChannelName: "Suno v4 配乐与歌曲通道",
		DefaultProtocol:    "suno_music",
		DefaultBaseURL:     "https://your-newapi-or-suno-proxy.example.com",
		ConsoleLocation:    "Suno API / New API 聚合控制台 →「令牌管理」复制 sk- 密钥",
		ConsoleURL:         "https://docs.newapi.pro/api/suno-music/",
		DocsURL:            "https://docs.newapi.pro/api/suno-music/",
		SetupNotes:         "支持纯音乐 BGM（instrumental）与带歌词人声曲目异步生成（suno-v4）",
		RecommendedModels:  []string{"suno-v4"},
	},
	{
		ID:                 "music_minimax",
		Modality:           "music",
		IconBrand:          "minimax",
		VendorName:         "MiniMax Music 配乐",
		DefaultChannelName: "MiniMax Music 官方通道",
		DefaultProtocol:    "minimax_music",
		DefaultBaseURL:     "https://api.minimax.chat/v1",
		ConsoleLocation:    "MiniMax 开放平台 →「账户管理 → 接口密钥」→ 创建密钥",
		ConsoleURL:         "https://platform.minimaxi.com/user-center/basic-information/interface-key",
		DocsURL:            "https://platform.minimaxi.com/document/Music%20Generation",
		SetupNotes:         "原生国内直连音乐与短剧氛围 BGM 生成模型（minimax-music-01）",
		RecommendedModels:  []string{"minimax-music-01"},
	},
	{
		ID:                 "music_elevenlabs_sfx",
		Modality:           "music",
		IconBrand:          "elevenlabs",
		VendorName:         "ElevenLabs 音效 (SFX)",
		DefaultChannelName: "ElevenLabs 影视环境音效通道",
		DefaultProtocol:    "elevenlabs_sfx",
		DefaultBaseURL:     "https://api.elevenlabs.io/v1",
		ConsoleLocation:    "ElevenLabs Dashboard →「API Keys」→ Create API Key",
		ConsoleURL:         "https://elevenlabs.io/app/settings/api-keys",
		DocsURL:            "https://elevenlabs.io/docs/api-reference/text-to-sound-effects/convert",
		SetupNotes:         "输入画面动作描述即可生成脚步、风声、爆炸、转场等影视拟音 SFX（elevenlabs-sfx-v2）",
		RecommendedModels:  []string{"elevenlabs-sfx-v2"},
	},
	{
		ID:                 "music_fal_stable_audio",
		Modality:           "music",
		IconBrand:          "stability",
		VendorName:         "Fal.ai / Stable Audio",
		DefaultChannelName: "Fal.ai Stable Audio 音频通道",
		DefaultProtocol:    "fal_audio_gen",
		DefaultBaseURL:     "https://queue.fal.run",
		ConsoleLocation:    "fal.ai Dashboard →「Keys」→ Add Key",
		ConsoleURL:         "https://fal.ai/dashboard/keys",
		DocsURL:            "https://fal.ai/models/fal-ai/stable-audio",
		SetupNotes:         "支持 Stable Audio 2.0 商用免版权配乐与高保真环境音生成",
		RecommendedModels:  []string{"stable-audio-2"},
	},

	// ===== 语音识别 (asr) 厂商模板（音视频转文字 & SRT 字幕扒词） =====
	{
		ID:                 "asr_silicon_sensevoice",
		Modality:           "asr",
		IconBrand:          "siliconcloud",
		VendorName:         "硅基流动 (SenseVoice)",
		DefaultChannelName: "硅基流动 SenseVoice 极速转写",
		DefaultProtocol:    "openai_transcriptions",
		DefaultBaseURL:     "https://api.siliconflow.cn/v1",
		ConsoleLocation:    "SiliconCloud 控制台 →「API 密钥」→ 新建密钥",
		ConsoleURL:         "https://cloud.siliconflow.cn/account/ak",
		DocsURL:            "https://docs.siliconflow.cn/cn/api-reference/audio/create-transcription",
		SetupNotes:         "兼容 OpenAI /v1/audio/transcriptions，映射至 FunAudioLLM/SenseVoiceSmall 毫秒级扒词",
		RecommendedModels:  []string{"sensevoice-asr-cloud"},
	},
	{
		ID:                 "asr_openai_whisper",
		Modality:           "asr",
		IconBrand:          "openai",
		VendorName:         "OpenAI Whisper / Transcribe",
		DefaultChannelName: "OpenAI Whisper 语音识别通道",
		DefaultProtocol:    "openai_transcriptions",
		DefaultBaseURL:     "https://api.openai.com/v1",
		ConsoleLocation:    "OpenAI Platform →「API keys」→ Create new secret key",
		ConsoleURL:         "https://platform.openai.com/api-keys",
		DocsURL:            "https://platform.openai.com/docs/api-reference/audio/createTranscription",
		SetupNotes:         "支持 whisper-1 与 gpt-4o-transcribe 多语种高精度转写及 SRT/VTT 字幕输出",
		RecommendedModels:  []string{"gpt-4o-transcribe", "whisper-large-v3"},
	},
	{
		ID:                 "asr_aliyun_paraformer",
		Modality:           "asr",
		IconBrand:          "qwen",
		VendorName:         "阿里百炼 (Paraformer / SenseVoice)",
		DefaultChannelName: "阿里百炼语音识别通道",
		DefaultProtocol:    "aliyun_paraformer_asr",
		DefaultBaseURL:     "https://dashscope.aliyuncs.com/api/v1",
		ConsoleLocation:    "阿里云百炼控制台 → 右上角「API-KEY」管理",
		ConsoleURL:         "https://bailian.console.aliyun.com/?apiKey=1",
		DocsURL:            "https://help.aliyun.com/zh/model-studio/developer-reference/paraformer-recorded-speech-recognition-restful-api",
		SetupNotes:         "支持长视频音轨说话人分离与高精度中文方言字幕提取（paraformer-v2）",
		RecommendedModels:  []string{"paraformer-v2", "sensevoice-asr-cloud"},
	},
	{
		ID:                 "asr_volc_auc",
		Modality:           "asr",
		IconBrand:          "doubao",
		VendorName:         "字节火山语音识别",
		DefaultChannelName: "火山大模型录音识别通道",
		DefaultProtocol:    "volc_auc_asr",
		DefaultBaseURL:     "https://openspeech.bytedance.com/api/v3",
		ConsoleLocation:    "火山引擎语音技术控制台 →「大模型录音文件识别」获取密钥",
		ConsoleURL:         "https://console.volcengine.com/speech/app",
		DocsURL:            "https://www.volcengine.com/docs/6561/1354868",
		SetupNotes:         "支持短视频爆款文案提取、自动标点与词级时间轴对齐",
		RecommendedModels:  []string{"sensevoice-asr-cloud"},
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
