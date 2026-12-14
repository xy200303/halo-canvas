package modelgw

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/halocanvas/halo-canvas/backend/internal/pkg/async"
	"github.com/shopspring/decimal"
)

type PublicModelBenchmark struct {
	ModelKey                   string             `json:"model_key"`
	Aliases                    []string           `json:"aliases,omitempty"`
	DisplayName                string             `json:"display_name"`
	Modality                   string             `json:"modality"` // "text" | "image" | "video" | "audio"
	Vendor                     string             `json:"vendor"`
	DefaultProtocol            string             `json:"default_protocol"`
	PricingMode                string             `json:"pricing_mode"` // "token" | "fixed" | "matrix" | "char"
	UpstreamCostYuan           decimal.Decimal    `json:"upstream_cost_yuan"`
	UpstreamInputCostPerMYuan  decimal.Decimal    `json:"upstream_input_cost_per_m_yuan"`
	UpstreamOutputCostPerMYuan decimal.Decimal    `json:"upstream_output_cost_per_m_yuan"`
	UpstreamCostPerKCharsYuan  decimal.Decimal    `json:"upstream_cost_per_k_chars_yuan"`
	MatrixCosts                []PricingMatrixRow `json:"matrix_costs,omitempty"`
	Source                     string             `json:"source"` // "models.dev" | "litellm" | "builtin_cn_catalog" | "custom_newapi"
}

type PricingSyncConfig struct {
	PriceSource      string          `json:"price_source"` // "hybrid" | "models_dev" | "litellm" | "custom_newapi"
	CustomPricingURL string          `json:"custom_pricing_url"`
	UsdToCnyRate     decimal.Decimal `json:"usd_to_cny_rate"`
	TextMultiplier   decimal.Decimal `json:"text_multiplier"`
	ImageMultiplier  decimal.Decimal `json:"image_multiplier"`
	VideoMultiplier  decimal.Decimal `json:"video_multiplier"`
	TTSMultiplier    decimal.Decimal `json:"tts_multiplier"`
	MusicMultiplier  decimal.Decimal `json:"music_multiplier"`
	ASRMultiplier    decimal.Decimal `json:"asr_multiplier"`
	AudioMultiplier  decimal.Decimal `json:"audio_multiplier,omitempty"` // legacy alias of tts_multiplier
	LastSyncedAt     *time.Time      `json:"last_synced_at,omitempty"`
	LastSyncedCount  int             `json:"last_synced_count"`
	LastSyncMessage  string          `json:"last_sync_message"`
}

type ModelPriceDiff struct {
	ModelKey          string      `json:"model_key"`
	DisplayName       string      `json:"display_name"`
	MediaType         string      `json:"media_type"`
	PricingMode       string      `json:"pricing_mode"`
	BenchmarkSource   string      `json:"benchmark_source"`
	AppliedMultiplier string      `json:"applied_multiplier"`
	HasConflict       bool        `json:"has_conflict"`
	ConflictReason    string      `json:"conflict_reason,omitempty"`
	OldCostSummary    string      `json:"old_cost_summary"`
	OldPriceSummary   string      `json:"old_price_summary"`
	NewCostSummary    string      `json:"new_cost_summary"`
	NewPriceSummary   string      `json:"new_price_summary"`
	OldRule           PricingRule `json:"old_rule"`
	NewRule           PricingRule `json:"new_rule"`
}

type PricingSyncPreview struct {
	Diffs            []ModelPriceDiff `json:"diffs"`
	ConflictCount    int              `json:"conflict_count"`
	UnchangedCount   int              `json:"unchanged_count"`
	UnmatchedCount   int              `json:"unmatched_count"`
	RemoteBenchmarks int              `json:"remote_benchmarks"`
	TotalBenchmarks  int              `json:"total_benchmarks"`
	SourceUsed       string           `json:"source_used"`
	PreviewedAt      time.Time        `json:"previewed_at"`
}

type PricingSyncResult struct {
	UpdatedModels    int       `json:"updated_models"`
	RemoteBenchmarks int       `json:"remote_benchmarks"`
	TotalBenchmarks  int       `json:"total_benchmarks"`
	SourceUsed       string    `json:"source_used"`
	SyncedAt         time.Time `json:"synced_at"`
	Message          string    `json:"message"`
}

func defaultPricingSyncConfig() PricingSyncConfig {
	return PricingSyncConfig{
		PriceSource:      "hybrid",
		CustomPricingURL: "",
		UsdToCnyRate:     dec("7.25"),
		TextMultiplier:   dec("2.00"),
		ImageMultiplier:  dec("2.50"),
		VideoMultiplier:  dec("2.20"),
		TTSMultiplier:    dec("2.50"),
		MusicMultiplier:  dec("2.20"),
		ASRMultiplier:    dec("2.00"),
		AudioMultiplier:  dec("2.50"),
		LastSyncedAt:     nil,
		LastSyncedCount:  0,
		LastSyncMessage:  "手动同步模式，点击同步公开价格可预览对比差异后按需覆盖",
	}
}

func (cfg PricingSyncConfig) MultiplierForModality(mediaType string) decimal.Decimal {
	switch NormalizeModality(mediaType) {
	case "text":
		if cfg.TextMultiplier.IsPositive() {
			return cfg.TextMultiplier
		}
	case "image":
		if cfg.ImageMultiplier.IsPositive() {
			return cfg.ImageMultiplier
		}
	case "video":
		if cfg.VideoMultiplier.IsPositive() {
			return cfg.VideoMultiplier
		}
	case "tts":
		if cfg.TTSMultiplier.IsPositive() {
			return cfg.TTSMultiplier
		}
		if cfg.AudioMultiplier.IsPositive() {
			return cfg.AudioMultiplier
		}
	case "music":
		if cfg.MusicMultiplier.IsPositive() {
			return cfg.MusicMultiplier
		}
	case "asr":
		if cfg.ASRMultiplier.IsPositive() {
			return cfg.ASRMultiplier
		}
	}
	return dec("2.00")
}

func initialPublicBenchmarks() []PublicModelBenchmark {
	return []PublicModelBenchmark{
		// ===== 文本 (text) =====
		{
			ModelKey: "deepseek-v3-storyboard", Aliases: []string{"deepseek-v3", "deepseek-chat", "deepseek/deepseek-chat"},
			DisplayName: "DeepSeek V3 导演分镜与提示词编剧", Modality: "text", Vendor: "DeepSeek", DefaultProtocol: "openai_chat",
			PricingMode: "token", UpstreamInputCostPerMYuan: dec("1.00"), UpstreamOutputCostPerMYuan: dec("4.00"), Source: "builtin_cn_catalog",
		},
		{
			ModelKey: "deepseek-r1", Aliases: []string{"deepseek-reasoner", "deepseek/deepseek-r1"},
			DisplayName: "DeepSeek R1 深度推理剧本策划", Modality: "text", Vendor: "DeepSeek", DefaultProtocol: "openai_chat",
			PricingMode: "token", UpstreamInputCostPerMYuan: dec("4.00"), UpstreamOutputCostPerMYuan: dec("16.00"), Source: "builtin_cn_catalog",
		},
		{
			ModelKey: "doubao-1.5-pro-32k", Aliases: []string{"doubao-1-5-pro-32k", "doubao-1-5-pro-32k-250115"},
			DisplayName: "豆包 Doubao 1.5 Pro (32K)", Modality: "text", Vendor: "字节火山方舟", DefaultProtocol: "openai_chat",
			PricingMode: "token", UpstreamInputCostPerMYuan: dec("0.80"), UpstreamOutputCostPerMYuan: dec("2.00"), Source: "builtin_cn_catalog",
		},
		{
			ModelKey: "qwen-max", Aliases: []string{"qwen-max-latest", "qwen/qwen-max"},
			DisplayName: "通义千问 Qwen-Max 旗舰文本", Modality: "text", Vendor: "阿里云百炼", DefaultProtocol: "openai_chat",
			PricingMode: "token", UpstreamInputCostPerMYuan: dec("2.40"), UpstreamOutputCostPerMYuan: dec("9.60"), Source: "builtin_cn_catalog",
		},
		{
			ModelKey: "qwen-plus", Aliases: []string{"qwen-plus-latest", "qwen/qwen-plus"},
			DisplayName: "通义千问 Qwen-Plus 高性价比", Modality: "text", Vendor: "阿里云百炼", DefaultProtocol: "openai_chat",
			PricingMode: "token", UpstreamInputCostPerMYuan: dec("0.80"), UpstreamOutputCostPerMYuan: dec("2.00"), Source: "builtin_cn_catalog",
		},
		{
			ModelKey: "gpt-4.1", Aliases: []string{"openai/gpt-4.1"},
			DisplayName: "OpenAI GPT-4.1", Modality: "text", Vendor: "OpenAI", DefaultProtocol: "openai_responses",
			PricingMode: "token", UpstreamInputCostPerMYuan: dec("14.50"), UpstreamOutputCostPerMYuan: dec("58.00"), Source: "models.dev",
		},
		{
			ModelKey: "gpt-4o", Aliases: []string{"openai/gpt-4o", "gpt-4o-2024-11-20"},
			DisplayName: "OpenAI GPT-4o 多模态对话", Modality: "text", Vendor: "OpenAI", DefaultProtocol: "openai_chat",
			PricingMode: "token", UpstreamInputCostPerMYuan: dec("18.125"), UpstreamOutputCostPerMYuan: dec("72.50"), Source: "models.dev",
		},
		{
			ModelKey: "gpt-4o-mini", Aliases: []string{"openai/gpt-4o-mini"},
			DisplayName: "OpenAI GPT-4o mini 极速版", Modality: "text", Vendor: "OpenAI", DefaultProtocol: "openai_chat",
			PricingMode: "token", UpstreamInputCostPerMYuan: dec("1.0875"), UpstreamOutputCostPerMYuan: dec("4.35"), Source: "models.dev",
		},
		{
			ModelKey: "claude-sonnet-4", Aliases: []string{"claude-sonnet-4-20250514", "anthropic/claude-sonnet-4", "claude-3-7-sonnet"},
			DisplayName: "Claude Sonnet 4 创意故事与分镜", Modality: "text", Vendor: "Anthropic", DefaultProtocol: "anthropic_messages",
			PricingMode: "token", UpstreamInputCostPerMYuan: dec("21.75"), UpstreamOutputCostPerMYuan: dec("108.75"), Source: "models.dev",
		},
		{
			ModelKey: "gemini-2.5-pro", Aliases: []string{"google/gemini-2.5-pro", "gemini-2.5-pro-preview"},
			DisplayName: "Google Gemini 2.5 Pro 长剧本理解", Modality: "text", Vendor: "Google", DefaultProtocol: "gemini_generate",
			PricingMode: "token", UpstreamInputCostPerMYuan: dec("9.0625"), UpstreamOutputCostPerMYuan: dec("72.50"), Source: "models.dev",
		},
		{
			ModelKey: "gemini-2.5-flash", Aliases: []string{"google/gemini-2.5-flash"},
			DisplayName: "Google Gemini 2.5 Flash 极速多模态", Modality: "text", Vendor: "Google", DefaultProtocol: "gemini_generate",
			PricingMode: "token", UpstreamInputCostPerMYuan: dec("1.0875"), UpstreamOutputCostPerMYuan: dec("4.35"), Source: "models.dev",
		},

		// ===== 生图 (image) =====
		{
			ModelKey: "flux-kontext-pro", Aliases: []string{"bfl/flux-kontext-pro"},
			DisplayName: "Flux Kontext Pro 图像生成", Modality: "image", Vendor: "Flux (BFL)", DefaultProtocol: "flux_image",
			PricingMode: "fixed", UpstreamCostYuan: dec("0.032"), Source: "litellm",
		},
		{
			ModelKey: "flux-1.1-pro", Aliases: []string{"flux-pro-1.1"},
			DisplayName: "Flux 1.1 Pro 商业高精生图", Modality: "image", Vendor: "Flux (BFL)", DefaultProtocol: "flux_image",
			PricingMode: "fixed", UpstreamCostYuan: dec("0.29"), Source: "litellm",
		},
		{
			ModelKey: "doubao-seedream-3.0", Aliases: []string{"doubao-seedream-3-0-t2i"},
			DisplayName: "豆包即梦 Seedream 3.0 视觉生图", Modality: "image", Vendor: "字节火山方舟", DefaultProtocol: "volc_seedream_image",
			PricingMode: "fixed", UpstreamCostYuan: dec("0.18"), Source: "builtin_cn_catalog",
		},
		{
			ModelKey: "wanx-2.1-t2i-plus", Aliases: []string{"wanx2.1-t2i-plus"},
			DisplayName: "通义万相 Wanx 2.1 Plus 生图", Modality: "image", Vendor: "阿里云百炼", DefaultProtocol: "aliyun_wanx_image",
			PricingMode: "fixed", UpstreamCostYuan: dec("0.14"), Source: "builtin_cn_catalog",
		},
		{
			ModelKey: "gpt-image-1", Aliases: []string{"openai/gpt-image-1"},
			DisplayName: "OpenAI GPT-Image-1 指令生图与改图", Modality: "image", Vendor: "OpenAI", DefaultProtocol: "openai_images",
			PricingMode: "fixed", UpstreamCostYuan: dec("0.29"), Source: "litellm",
		},
		{
			ModelKey: "gemini-2.5-flash-image", Aliases: []string{"imagen-3.0-generate-002"},
			DisplayName: "Google Gemini 2.5 Flash Image", Modality: "image", Vendor: "Google", DefaultProtocol: "gemini_image",
			PricingMode: "fixed", UpstreamCostYuan: dec("0.28"), Source: "litellm",
		},

		// ===== 生视频 (video) =====
		{
			ModelKey: "seedance-1.5-lite", Aliases: []string{"doubao-seedance-1-5-lite"},
			DisplayName: "Seedance 1.5 Lite", Modality: "video", Vendor: "字节火山方舟", DefaultProtocol: "volc_seedance",
			PricingMode: "matrix", UpstreamCostYuan: dec("0.09"),
			MatrixCosts: []PricingMatrixRow{
				{Resolution: "720p", DurationSec: 5, UpstreamCostYuan: dec("0.09"), MinTierLevel: 0},
				{Resolution: "720p", DurationSec: 10, UpstreamCostYuan: dec("0.18"), MinTierLevel: 0},
				{Resolution: "1080p", DurationSec: 5, UpstreamCostYuan: dec("0.16"), MinTierLevel: 20},
				{Resolution: "1080p", DurationSec: 10, UpstreamCostYuan: dec("0.32"), MinTierLevel: 20},
			},
			Source: "builtin_cn_catalog",
		},
		{
			ModelKey: "seedance-2.0-pro", Aliases: []string{"doubao-seedance-2-0-pro"},
			DisplayName: "Seedance 2.0 Pro (旗舰会员专属)", Modality: "video", Vendor: "字节火山方舟", DefaultProtocol: "volc_seedance",
			PricingMode: "matrix", UpstreamCostYuan: dec("0.22"),
			MatrixCosts: []PricingMatrixRow{
				{Resolution: "720p", DurationSec: 5, UpstreamCostYuan: dec("0.22"), MinTierLevel: 20},
				{Resolution: "1080p", DurationSec: 5, UpstreamCostYuan: dec("0.34"), MinTierLevel: 20},
				{Resolution: "1080p", DurationSec: 10, UpstreamCostYuan: dec("0.68"), MinTierLevel: 20},
			},
			Source: "builtin_cn_catalog",
		},
		{
			ModelKey: "kling-v2.5-pro", Aliases: []string{"kling-v2-5-pro", "kling-v2.0-master"},
			DisplayName: "可灵 Kling v2.5 Pro", Modality: "video", Vendor: "快手可灵", DefaultProtocol: "kling_video",
			PricingMode: "fixed", UpstreamCostYuan: dec("0.28"), Source: "builtin_cn_catalog",
		},
		{
			ModelKey: "wan-2.6-i2v", Aliases: []string{"wan2.6-i2v-plus", "wan-2.6-t2v"},
			DisplayName: "通义万相 Wan 2.6 首尾帧视频", Modality: "video", Vendor: "阿里云百炼", DefaultProtocol: "aliyun_wan_video",
			PricingMode: "matrix", UpstreamCostYuan: dec("0.25"),
			MatrixCosts: []PricingMatrixRow{
				{Resolution: "720p", DurationSec: 5, UpstreamCostYuan: dec("0.25"), MinTierLevel: 0},
				{Resolution: "1080p", DurationSec: 5, UpstreamCostYuan: dec("0.45"), MinTierLevel: 20},
			},
			Source: "builtin_cn_catalog",
		},
		{
			ModelKey: "vidu-q2-turbo", Aliases: []string{"vidu-q2-pro", "vidu-2.0"},
			DisplayName: "生数 Vidu Q2 多主体参考视频", Modality: "video", Vendor: "生数 Vidu", DefaultProtocol: "vidu_video",
			PricingMode: "matrix", UpstreamCostYuan: dec("0.20"),
			MatrixCosts: []PricingMatrixRow{
				{Resolution: "720p", DurationSec: 5, UpstreamCostYuan: dec("0.20"), MinTierLevel: 0},
				{Resolution: "1080p", DurationSec: 5, UpstreamCostYuan: dec("0.40"), MinTierLevel: 20},
			},
			Source: "builtin_cn_catalog",
		},
		{
			ModelKey: "hailuo-02", Aliases: []string{"T2V-01-Director", "I2V-01-Director"},
			DisplayName: "MiniMax 海螺 Hailuo-02 导演运镜视频", Modality: "video", Vendor: "MiniMax", DefaultProtocol: "minimax_hailuo_video",
			PricingMode: "fixed", UpstreamCostYuan: dec("0.35"), Source: "builtin_cn_catalog",
		},

		// ===== 语音合成 (tts) =====
		{
			ModelKey: "minimax-speech-2.8", Aliases: []string{"speech-02-hd", "speech-02-turbo"},
			DisplayName: "MiniMax Speech 2.8 口播配音与声音复刻", Modality: "tts", Vendor: "MiniMax", DefaultProtocol: "minimax_tts",
			PricingMode: "char", UpstreamCostYuan: dec("0.012"), UpstreamCostPerKCharsYuan: dec("0.12"), Source: "builtin_cn_catalog",
		},
		{
			ModelKey: "cosyvoice-v2", Aliases: []string{"qwen-tts"},
			DisplayName: "阿里百炼 CosyVoice v2 拟人配音", Modality: "tts", Vendor: "阿里云百炼", DefaultProtocol: "aliyun_cosyvoice",
			PricingMode: "char", UpstreamCostYuan: dec("0.015"), UpstreamCostPerKCharsYuan: dec("0.15"), Source: "builtin_cn_catalog",
		},
		{
			ModelKey: "doubao-tts-pro", Aliases: []string{"volc-tts-bigmodel"},
			DisplayName: "字节豆包精品情感配音", Modality: "tts", Vendor: "字节火山语音", DefaultProtocol: "volc_openspeech",
			PricingMode: "char", UpstreamCostYuan: dec("0.015"), UpstreamCostPerKCharsYuan: dec("0.15"), Source: "builtin_cn_catalog",
		},
		{
			ModelKey: "openai-tts-1-hd", Aliases: []string{"tts-1-hd", "gpt-4o-mini-tts"},
			DisplayName: "OpenAI TTS-1-HD 多语种配音", Modality: "tts", Vendor: "OpenAI", DefaultProtocol: "openai_speech",
			PricingMode: "char", UpstreamCostYuan: dec("0.022"), UpstreamCostPerKCharsYuan: dec("0.2175"), Source: "litellm",
		},
		{
			ModelKey: "eleven-multilingual-v2", Aliases: []string{"eleven_multilingual_v2", "eleven-flash-v2.5"},
			DisplayName: "ElevenLabs Multilingual v2 影视多语种配音", Modality: "tts", Vendor: "ElevenLabs", DefaultProtocol: "elevenlabs_tts",
			PricingMode: "char", UpstreamCostYuan: dec("0.11"), UpstreamCostPerKCharsYuan: dec("1.08"), Source: "models.dev",
		},

		// ===== 音频生成 (music: BGM 配乐 + 环境音效 SFX) =====
		{
			ModelKey: "suno-v4", Aliases: []string{"chirp-v4", "suno_music", "suno-v4.5"},
			DisplayName: "Suno v4 影视配乐与歌曲生成", Modality: "music", Vendor: "Suno", DefaultProtocol: "suno_music",
			PricingMode: "fixed", UpstreamCostYuan: dec("0.20"), Source: "builtin_cn_catalog",
		},
		{
			ModelKey: "minimax-music-01", Aliases: []string{"music-01", "music-1.5"},
			DisplayName: "MiniMax Music 01 短剧氛围配乐", Modality: "music", Vendor: "MiniMax", DefaultProtocol: "minimax_music",
			PricingMode: "fixed", UpstreamCostYuan: dec("0.18"), Source: "builtin_cn_catalog",
		},
		{
			ModelKey: "elevenlabs-sfx-v2", Aliases: []string{"eleven-text-to-sound-v2"},
			DisplayName: "ElevenLabs 影视环境音效与转场拟音", Modality: "music", Vendor: "ElevenLabs", DefaultProtocol: "elevenlabs_sfx",
			PricingMode: "fixed", UpstreamCostYuan: dec("0.08"), Source: "models.dev",
		},
		{
			ModelKey: "stable-audio-2", Aliases: []string{"fal-ai/stable-audio", "stable-audio-open"},
			DisplayName: "Stable Audio 2.0 免版权商用配乐", Modality: "music", Vendor: "Stability AI", DefaultProtocol: "fal_audio_gen",
			PricingMode: "fixed", UpstreamCostYuan: dec("0.14"), Source: "litellm",
		},

		// ===== 语音识别 (asr: 语音转文字 + SRT 字幕扒词) =====
		{
			ModelKey: "sensevoice-asr-cloud", Aliases: []string{"sensevoice-small", "FunAudioLLM/SenseVoiceSmall"},
			DisplayName: "SenseVoice 毫秒级语音转字幕", Modality: "asr", Vendor: "阿里/硅基流动", DefaultProtocol: "openai_transcriptions",
			PricingMode: "fixed", UpstreamCostYuan: dec("0.003"), Source: "builtin_cn_catalog",
		},
		{
			ModelKey: "paraformer-v2", Aliases: []string{"paraformer-realtime-v2"},
			DisplayName: "阿里百炼 Paraformer v2 长音视频转写", Modality: "asr", Vendor: "阿里云百炼", DefaultProtocol: "aliyun_paraformer_asr",
			PricingMode: "fixed", UpstreamCostYuan: dec("0.008"), Source: "builtin_cn_catalog",
		},
		{
			ModelKey: "gpt-4o-transcribe", Aliases: []string{"whisper-1", "whisper-large-v3"},
			DisplayName: "OpenAI GPT-4o Transcribe / Whisper 多语种字幕", Modality: "asr", Vendor: "OpenAI", DefaultProtocol: "openai_transcriptions",
			PricingMode: "fixed", UpstreamCostYuan: dec("0.0435"), Source: "litellm",
		},
	}
}

func ApplyMultiplierToRule(rule PricingRule, mult decimal.Decimal) PricingRule {
	if !mult.IsPositive() {
		mult = dec("2.00")
	}
	out := rule
	switch out.Mode {
	case "token":
		if out.UpstreamInputCostPerMYuan.IsPositive() {
			out.InputPricePerMYuan = out.UpstreamInputCostPerMYuan.Mul(mult).Round(4)
		}
		if out.UpstreamOutputCostPerMYuan.IsPositive() {
			out.OutputPricePerMYuan = out.UpstreamOutputCostPerMYuan.Mul(mult).Round(4)
		}
		if out.FallbackPriceYuan.LessThanOrEqual(decimal.Zero) {
			out.FallbackPriceYuan = dec("0.02")
		}
		out.BasePriceYuan = out.FallbackPriceYuan
	case "char":
		if out.UpstreamCostPerKCharsYuan.IsPositive() {
			out.PricePerKCharsYuan = out.UpstreamCostPerKCharsYuan.Mul(mult).Round(4)
			out.BasePriceYuan = out.PricePerKCharsYuan.Div(decimal.NewFromInt(10)).Round(6)
		}
		if out.MinChargeYuan.LessThanOrEqual(decimal.Zero) {
			out.MinChargeYuan = dec("0.01")
		}
	case "matrix":
		nextRows := make([]PricingMatrixRow, 0, len(out.Rules))
		for _, r := range out.Rules {
			nr := r
			if nr.UpstreamCostYuan.IsPositive() {
				nr.PriceYuan = nr.UpstreamCostYuan.Mul(mult).Round(4)
			}
			nextRows = append(nextRows, nr)
		}
		out.Rules = nextRows
		if len(nextRows) > 0 {
			out.UpstreamCostYuan = nextRows[0].UpstreamCostYuan
			out.BasePriceYuan = nextRows[0].PriceYuan
		} else if out.UpstreamCostYuan.IsPositive() {
			out.BasePriceYuan = out.UpstreamCostYuan.Mul(mult).Round(4)
		}
	default:
		out.Mode = "fixed"
		if out.UpstreamCostYuan.IsPositive() {
			out.BasePriceYuan = out.UpstreamCostYuan.Mul(mult).Round(4)
		}
	}
	return out
}

func BuildPricingRuleFromBenchmark(b PublicModelBenchmark, mult decimal.Decimal) PricingRule {
	rule := PricingRule{
		Mode:                       b.PricingMode,
		UpstreamCostYuan:           b.UpstreamCostYuan,
		UpstreamInputCostPerMYuan:  b.UpstreamInputCostPerMYuan,
		UpstreamOutputCostPerMYuan: b.UpstreamOutputCostPerMYuan,
		UpstreamCostPerKCharsYuan:  b.UpstreamCostPerKCharsYuan,
		FallbackPriceYuan:          dec("0.02"),
		MinChargeYuan:              dec("0.01"),
	}
	if b.PricingMode == "matrix" && len(b.MatrixCosts) > 0 {
		rows := make([]PricingMatrixRow, len(b.MatrixCosts))
		copy(rows, b.MatrixCosts)
		rule.Rules = rows
	}
	return ApplyMultiplierToRule(rule, mult)
}

func (s *Service) findBenchmarkLocked(modelKey string) (PublicModelBenchmark, bool) {
	norm := strings.ToLower(strings.TrimSpace(modelKey))
	if norm == "" {
		return PublicModelBenchmark{}, false
	}
	if b, ok := s.benchmarks[norm]; ok {
		return b, true
	}
	// Strip vendor prefix like "deepseek-ai/DeepSeek-V3" -> "deepseek-v3"
	short := norm
	if idx := strings.LastIndex(norm, "/"); idx >= 0 && idx+1 < len(norm) {
		short = norm[idx+1:]
		if b, ok := s.benchmarks[short]; ok {
			return b, true
		}
	}
	for _, b := range s.benchmarks {
		for _, al := range b.Aliases {
			alLow := strings.ToLower(strings.TrimSpace(al))
			if alLow == norm || alLow == short {
				return b, true
			}
		}
	}
	return PublicModelBenchmark{}, false
}

func (s *Service) ListPublicBenchmarks(modality string) []PublicModelBenchmark {
	s.mu.RLock()
	defer s.mu.RUnlock()
	filterMod := strings.TrimSpace(modality)
	if filterMod != "" {
		filterMod = NormalizeModality(filterMod)
	}
	out := make([]PublicModelBenchmark, 0, len(s.benchmarks))
	for _, b := range s.benchmarks {
		if filterMod != "" && NormalizeModality(b.Modality) != filterMod {
			continue
		}
		out = append(out, b)
	}
	slices.SortFunc(out, func(a, b PublicModelBenchmark) int {
		if a.Modality != b.Modality {
			return strings.Compare(a.Modality, b.Modality)
		}
		return strings.Compare(a.ModelKey, b.ModelKey)
	})
	return out
}

func (s *Service) GetPricingSyncConfig() PricingSyncConfig {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.pricingCfg
}

func (s *Service) UpdatePricingSyncConfig(_ context.Context, in PricingSyncConfig, recalculateFollowing bool) (PricingSyncConfig, int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if in.PriceSource == "" {
		in.PriceSource = "hybrid"
	}
	if !in.UsdToCnyRate.IsPositive() {
		in.UsdToCnyRate = dec("7.25")
	}
	if !in.TextMultiplier.IsPositive() {
		in.TextMultiplier = s.pricingCfg.TextMultiplier
	}
	if !in.ImageMultiplier.IsPositive() {
		in.ImageMultiplier = s.pricingCfg.ImageMultiplier
	}
	if !in.VideoMultiplier.IsPositive() {
		in.VideoMultiplier = s.pricingCfg.VideoMultiplier
	}
	if !in.TTSMultiplier.IsPositive() {
		if in.AudioMultiplier.IsPositive() {
			in.TTSMultiplier = in.AudioMultiplier
		} else {
			in.TTSMultiplier = s.pricingCfg.TTSMultiplier
		}
	}
	in.AudioMultiplier = in.TTSMultiplier
	if !in.MusicMultiplier.IsPositive() {
		in.MusicMultiplier = s.pricingCfg.MusicMultiplier
	}
	if !in.ASRMultiplier.IsPositive() {
		in.ASRMultiplier = s.pricingCfg.ASRMultiplier
	}
	in.LastSyncedAt = s.pricingCfg.LastSyncedAt
	in.LastSyncedCount = s.pricingCfg.LastSyncedCount
	in.LastSyncMessage = s.pricingCfg.LastSyncMessage
	s.pricingCfg = in

	updated := 0
	if recalculateFollowing {
		now := time.Now().UTC()
		for _, m := range s.models {
			if m.FollowDefaultMultiplier && m.PriceSyncSource != "manual" {
				mult := s.pricingCfg.MultiplierForModality(m.MediaType)
				m.PricingRule = ApplyMultiplierToRule(m.PricingRule, mult)
				m.PriceUpdatedAt = &now
				s.persistModelLocked(m)
				updated++
			}
		}
	}
	s.persistPricingSyncConfigLocked()
	return s.pricingCfg, updated, nil
}

func parseJSONDecimalField(m map[string]any, key string) (decimal.Decimal, bool) {
	raw, ok := m[key]
	if !ok || raw == nil {
		return decimal.Zero, false
	}
	switch v := raw.(type) {
	case json.Number:
		d, err := decimal.NewFromString(v.String())
		return d, err == nil
	case string:
		d, err := decimal.NewFromString(strings.TrimSpace(v))
		return d, err == nil
	default:
		return decimal.Zero, false
	}
}

func decodeUseNumberMap(raw []byte) (map[string]any, error) {
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	var out map[string]any
	if err := dec.Decode(&out); err != nil {
		return nil, err
	}
	return out, nil
}

// fetchModelsDevBenchmarks pulls public provider/model USD per-1M-token costs from https://models.dev/api.json
func fetchModelsDevBenchmarks(ctx context.Context, usdToCny decimal.Decimal) ([]PublicModelBenchmark, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "https://models.dev/api.json", nil)
	if err != nil {
		return nil, err
	}
	httpc := &http.Client{Timeout: 6 * time.Second}
	resp, err := httpc.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 {
		return nil, io.EOF
	}
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if err != nil {
		return nil, err
	}
	root, err := decodeUseNumberMap(raw)
	if err != nil {
		return nil, err
	}

	out := make([]PublicModelBenchmark, 0, 128)
	for provID, provRaw := range root {
		provMap, ok := provRaw.(map[string]any)
		if !ok {
			continue
		}
		vendorName, _ := provMap["name"].(string)
		if vendorName == "" {
			vendorName = provID
		}
		modelsMap, ok := provMap["models"].(map[string]any)
		if !ok {
			continue
		}
		for modID, modRaw := range modelsMap {
			mObj, ok := modRaw.(map[string]any)
			if !ok {
				continue
			}
			costMap, ok := mObj["cost"].(map[string]any)
			if !ok {
				continue
			}
			inUSD, okIn := parseJSONDecimalField(costMap, "input")
			outUSD, okOut := parseJSONDecimalField(costMap, "output")
			if !okIn || !okOut || (!inUSD.IsPositive() && !outUSD.IsPositive()) {
				continue
			}
			disp, _ := mObj["name"].(string)
			if disp == "" {
				disp = modID
			}
			proto := "openai_chat"
			if strings.Contains(strings.ToLower(provID), "anthropic") {
				proto = "anthropic_messages"
			} else if strings.Contains(strings.ToLower(provID), "google") {
				proto = "gemini_generate"
			}
			out = append(out, PublicModelBenchmark{
				ModelKey:                   strings.ToLower(strings.TrimSpace(modID)),
				Aliases:                    []string{strings.ToLower(provID + "/" + modID)},
				DisplayName:                disp,
				Modality:                   "text",
				Vendor:                     vendorName,
				DefaultProtocol:            proto,
				PricingMode:                "token",
				UpstreamInputCostPerMYuan:  inUSD.Mul(usdToCny).Round(4),
				UpstreamOutputCostPerMYuan: outUSD.Mul(usdToCny).Round(4),
				Source:                     "models.dev",
			})
		}
	}
	return out, nil
}

// fetchLiteLLMBenchmarks pulls public model costs from BerriAI/litellm model_prices_and_context_window.json
func fetchLiteLLMBenchmarks(ctx context.Context, usdToCny decimal.Decimal) ([]PublicModelBenchmark, error) {
	const litellmURL = "https://raw.githubusercontent.com/BerriAI/litellm/main/model_prices_and_context_window.json"
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, litellmURL, nil)
	if err != nil {
		return nil, err
	}
	httpc := &http.Client{Timeout: 6 * time.Second}
	resp, err := httpc.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 {
		return nil, io.EOF
	}
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 10<<20))
	if err != nil {
		return nil, err
	}
	root, err := decodeUseNumberMap(raw)
	if err != nil {
		return nil, err
	}

	million := decimal.NewFromInt(1_000_000)
	thousand := decimal.NewFromInt(1000)
	out := make([]PublicModelBenchmark, 0, 128)
	for modKey, entryRaw := range root {
		if modKey == "sample_spec" {
			continue
		}
		em, ok := entryRaw.(map[string]any)
		if !ok {
			continue
		}
		modeStr, _ := em["mode"].(string)
		vendor, _ := em["litellm_provider"].(string)
		switch modeStr {
		case "image_generation":
			imgUSD, okImg := parseJSONDecimalField(em, "input_cost_per_image")
			if !okImg || !imgUSD.IsPositive() {
				imgUSD, okImg = parseJSONDecimalField(em, "output_cost_per_image")
			}
			if okImg && imgUSD.IsPositive() {
				out = append(out, PublicModelBenchmark{
					ModelKey:         strings.ToLower(strings.TrimSpace(modKey)),
					DisplayName:      modKey,
					Modality:         "image",
					Vendor:           vendor,
					DefaultProtocol:  "openai_images",
					PricingMode:      "fixed",
					UpstreamCostYuan: imgUSD.Mul(usdToCny).Round(4),
					Source:           "litellm",
				})
			}
		case "audio_speech":
			chUSD, okCh := parseJSONDecimalField(em, "input_cost_per_character")
			if okCh && chUSD.IsPositive() {
				perK := chUSD.Mul(thousand).Mul(usdToCny).Round(4)
				out = append(out, PublicModelBenchmark{
					ModelKey:                  strings.ToLower(strings.TrimSpace(modKey)),
					DisplayName:               modKey,
					Modality:                  "tts",
					Vendor:                    vendor,
					DefaultProtocol:           "openai_speech",
					PricingMode:               "char",
					UpstreamCostPerKCharsYuan: perK,
					UpstreamCostYuan:          perK.Div(decimal.NewFromInt(10)).Round(4),
					Source:                    "litellm",
				})
			}
		case "audio_transcription":
			secUSD, okSec := parseJSONDecimalField(em, "input_cost_per_second")
			if okSec && secUSD.IsPositive() {
				perMinCNY := secUSD.Mul(decimal.NewFromInt(60)).Mul(usdToCny).Round(4)
				out = append(out, PublicModelBenchmark{
					ModelKey:         strings.ToLower(strings.TrimSpace(modKey)),
					DisplayName:      modKey,
					Modality:         "asr",
					Vendor:           vendor,
					DefaultProtocol:  "openai_transcriptions",
					PricingMode:      "fixed",
					UpstreamCostYuan: perMinCNY,
					Source:           "litellm",
				})
			}
		case "chat", "":
			inPerTok, okIn := parseJSONDecimalField(em, "input_cost_per_token")
			outPerTok, okOut := parseJSONDecimalField(em, "output_cost_per_token")
			if okIn && okOut && (inPerTok.IsPositive() || outPerTok.IsPositive()) {
				out = append(out, PublicModelBenchmark{
					ModelKey:                   strings.ToLower(strings.TrimSpace(modKey)),
					DisplayName:                modKey,
					Modality:                   "text",
					Vendor:                     vendor,
					DefaultProtocol:            "openai_chat",
					PricingMode:                "token",
					UpstreamInputCostPerMYuan:  inPerTok.Mul(million).Mul(usdToCny).Round(4),
					UpstreamOutputCostPerMYuan: outPerTok.Mul(million).Mul(usdToCny).Round(4),
					Source:                     "litellm",
				})
			}
		}
	}
	return out, nil
}

// fetchCustomNewAPIBenchmarks pulls public /api/pricing from an upstream New API instance
func fetchCustomNewAPIBenchmarks(ctx context.Context, pricingURL string, usdToCny decimal.Decimal) ([]PublicModelBenchmark, error) {
	u := strings.TrimSpace(pricingURL)
	if u == "" {
		return nil, io.EOF
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return nil, err
	}
	httpc := &http.Client{Timeout: 6 * time.Second}
	resp, err := httpc.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 {
		return nil, io.EOF
	}
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return nil, err
	}
	root, err := decodeUseNumberMap(raw)
	if err != nil {
		return nil, err
	}
	dataArr, ok := root["data"].([]any)
	if !ok {
		return nil, io.EOF
	}
	// Standard New API base unit: model_ratio=1 equals $2 / 1M prompt tokens
	basePerMUSD := dec("2.0")
	out := make([]PublicModelBenchmark, 0, len(dataArr))
	for _, rawItem := range dataArr {
		im, ok := rawItem.(map[string]any)
		if !ok {
			continue
		}
		mName, _ := im["model_name"].(string)
		if mName == "" {
			continue
		}
		quotaType, _ := parseJSONDecimalField(im, "quota_type")
		modelPrice, hasPrice := parseJSONDecimalField(im, "model_price")
		modelRatio, hasRatio := parseJSONDecimalField(im, "model_ratio")
		compRatio, hasComp := parseJSONDecimalField(im, "completion_ratio")
		if !hasComp || !compRatio.IsPositive() {
			compRatio = dec("1.0")
		}
		if quotaType.Equal(decimal.NewFromInt(1)) && hasPrice && modelPrice.IsPositive() {
			out = append(out, PublicModelBenchmark{
				ModelKey:         strings.ToLower(strings.TrimSpace(mName)),
				DisplayName:      mName,
				Modality:         "image",
				Vendor:           "New API Upstream",
				DefaultProtocol:  "openai_images",
				PricingMode:      "fixed",
				UpstreamCostYuan: modelPrice.Mul(usdToCny).Round(4),
				Source:           "custom_newapi",
			})
		} else if hasRatio && modelRatio.IsPositive() {
			inCNY := modelRatio.Mul(basePerMUSD).Mul(usdToCny).Round(4)
			outCNY := inCNY.Mul(compRatio).Round(4)
			out = append(out, PublicModelBenchmark{
				ModelKey:                   strings.ToLower(strings.TrimSpace(mName)),
				DisplayName:                mName,
				Modality:                   "text",
				Vendor:                     "New API Upstream",
				DefaultProtocol:            "openai_chat",
				PricingMode:                "token",
				UpstreamInputCostPerMYuan:  inCNY,
				UpstreamOutputCostPerMYuan: outCNY,
				Source:                     "custom_newapi",
			})
		}
	}
	return out, nil
}

func clonePricingRule(in PricingRule) PricingRule {
	out := in
	if len(in.Rules) > 0 {
		out.Rules = make([]PricingMatrixRow, len(in.Rules))
		copy(out.Rules, in.Rules)
	}
	return out
}

func pricingRulesEqual(a, b PricingRule) bool {
	modeA := a.Mode
	if modeA == "" {
		modeA = "fixed"
	}
	modeB := b.Mode
	if modeB == "" {
		modeB = "fixed"
	}
	if modeA != modeB {
		return false
	}
	switch modeA {
	case "token":
		return a.UpstreamInputCostPerMYuan.Equal(b.UpstreamInputCostPerMYuan) &&
			a.UpstreamOutputCostPerMYuan.Equal(b.UpstreamOutputCostPerMYuan) &&
			a.InputPricePerMYuan.Equal(b.InputPricePerMYuan) &&
			a.OutputPricePerMYuan.Equal(b.OutputPricePerMYuan)
	case "char":
		return a.UpstreamCostPerKCharsYuan.Equal(b.UpstreamCostPerKCharsYuan) &&
			a.PricePerKCharsYuan.Equal(b.PricePerKCharsYuan)
	case "matrix":
		if len(a.Rules) != len(b.Rules) {
			return false
		}
		if len(a.Rules) == 0 {
			return a.UpstreamCostYuan.Equal(b.UpstreamCostYuan) && a.BasePriceYuan.Equal(b.BasePriceYuan)
		}
		for i := range a.Rules {
			if a.Rules[i].Resolution != b.Rules[i].Resolution ||
				a.Rules[i].DurationSec != b.Rules[i].DurationSec ||
				!a.Rules[i].UpstreamCostYuan.Equal(b.Rules[i].UpstreamCostYuan) ||
				!a.Rules[i].PriceYuan.Equal(b.Rules[i].PriceYuan) {
				return false
			}
		}
		return true
	default:
		return a.UpstreamCostYuan.Equal(b.UpstreamCostYuan) && a.BasePriceYuan.Equal(b.BasePriceYuan)
	}
}

func formatRuleCostAndPrice(rule PricingRule) (costSummary, priceSummary string) {
	switch rule.Mode {
	case "token":
		return "输入 ¥" + rule.UpstreamInputCostPerMYuan.String() + " / 输出 ¥" + rule.UpstreamOutputCostPerMYuan.String() + " /M",
			"输入 ¥" + rule.InputPricePerMYuan.String() + " / 输出 ¥" + rule.OutputPricePerMYuan.String() + " /M"
	case "char":
		return "¥" + rule.UpstreamCostPerKCharsYuan.String() + " /千字",
			"¥" + rule.PricePerKCharsYuan.String() + " /千字"
	case "matrix":
		if len(rule.Rules) > 0 {
			costParts := make([]string, 0, len(rule.Rules))
			priceParts := make([]string, 0, len(rule.Rules))
			for _, r := range rule.Rules {
				spec := r.Resolution + "·" + strconv.Itoa(r.DurationSec) + "s"
				costParts = append(costParts, spec+" ¥"+r.UpstreamCostYuan.String())
				priceParts = append(priceParts, spec+" ¥"+r.PriceYuan.String())
			}
			return strings.Join(costParts, " / "), strings.Join(priceParts, " / ")
		}
	}
	return "¥" + rule.UpstreamCostYuan.String() + " /次",
		"¥" + rule.BasePriceYuan.String() + " /次"
}

func buildSyncedCandidateRule(m *ModelCatalogItem, b PublicModelBenchmark, cfg PricingSyncConfig) (PricingRule, decimal.Decimal) {
	next := clonePricingRule(m.PricingRule)
	if next.Mode == "" {
		next.Mode = b.PricingMode
	}
	switch next.Mode {
	case "token":
		if b.UpstreamInputCostPerMYuan.IsPositive() {
			next.UpstreamInputCostPerMYuan = b.UpstreamInputCostPerMYuan
		}
		if b.UpstreamOutputCostPerMYuan.IsPositive() {
			next.UpstreamOutputCostPerMYuan = b.UpstreamOutputCostPerMYuan
		}
	case "char":
		if b.UpstreamCostPerKCharsYuan.IsPositive() {
			next.UpstreamCostPerKCharsYuan = b.UpstreamCostPerKCharsYuan
		}
		if b.UpstreamCostYuan.IsPositive() {
			next.UpstreamCostYuan = b.UpstreamCostYuan
		}
	case "matrix":
		if len(b.MatrixCosts) > 0 {
			if len(next.Rules) == 0 {
				next.Rules = make([]PricingMatrixRow, len(b.MatrixCosts))
				copy(next.Rules, b.MatrixCosts)
			} else {
				for i := range next.Rules {
					for _, mc := range b.MatrixCosts {
						if next.Rules[i].Resolution == mc.Resolution && next.Rules[i].DurationSec == mc.DurationSec {
							next.Rules[i].UpstreamCostYuan = mc.UpstreamCostYuan
						}
					}
				}
			}
		}
	default:
		if b.UpstreamCostYuan.IsPositive() {
			next.UpstreamCostYuan = b.UpstreamCostYuan
		}
	}

	effMult := cfg.MultiplierForModality(m.MediaType)
	if !m.FollowDefaultMultiplier && m.CustomMultiplier != nil && m.CustomMultiplier.IsPositive() {
		effMult = *m.CustomMultiplier
	}
	return ApplyMultiplierToRule(next, effMult), effMult
}

func (s *Service) refreshPublicBenchmarks(ctx context.Context) (remoteCount int, sourceSummary string) {
	cfg := s.GetPricingSyncConfig()
	usdRate := cfg.UsdToCnyRate
	if !usdRate.IsPositive() {
		usdRate = dec("7.25")
	}

	fetchCtx, cancel := context.WithTimeout(ctx, 3500*time.Millisecond)
	defer cancel()

	var (
		wg          sync.WaitGroup
		resMu       sync.Mutex
		fetched     []PublicModelBenchmark
		sourcesUsed []string
	)

	collect := func(src string, arr []PublicModelBenchmark) {
		if len(arr) == 0 {
			return
		}
		resMu.Lock()
		fetched = append(fetched, arr...)
		sourcesUsed = append(sourcesUsed, src)
		resMu.Unlock()
	}

	if cfg.PriceSource == "custom_newapi" && strings.TrimSpace(cfg.CustomPricingURL) != "" {
		wg.Add(1)
		async.Go("modelgw.fetch_custom_newapi", func() {
			defer wg.Done()
			if arr, err := fetchCustomNewAPIBenchmarks(fetchCtx, cfg.CustomPricingURL, usdRate); err == nil {
				collect("custom_newapi", arr)
			}
		})
	}
	if cfg.PriceSource == "hybrid" || cfg.PriceSource == "models_dev" {
		wg.Add(1)
		async.Go("modelgw.fetch_models_dev", func() {
			defer wg.Done()
			if arr, err := fetchModelsDevBenchmarks(fetchCtx, usdRate); err == nil {
				collect("models.dev", arr)
			}
		})
	}
	if cfg.PriceSource == "hybrid" || cfg.PriceSource == "litellm" {
		wg.Add(1)
		async.Go("modelgw.fetch_litellm", func() {
			defer wg.Done()
			if arr, err := fetchLiteLLMBenchmarks(fetchCtx, usdRate); err == nil {
				collect("litellm", arr)
			}
		})
	}
	wg.Wait()
	sourcesUsed = append(sourcesUsed, "builtin_cn_catalog")

	s.mu.Lock()
	for _, b := range fetched {
		k := strings.ToLower(strings.TrimSpace(b.ModelKey))
		if k == "" {
			continue
		}
		if existing, ok := s.benchmarks[k]; ok && existing.Source == "builtin_cn_catalog" && b.Source != "custom_newapi" {
			continue
		}
		s.benchmarks[k] = b
	}
	s.mu.Unlock()

	return len(fetched), strings.Join(sourcesUsed, " + ")
}

// PreviewPublicPriceSync computes a side-by-side diff against online models WITHOUT mutating any model pricing.
// When refreshRemote is false, it compares instantaneously (<1ms) against the cached benchmark catalog so the modal opens with zero lag.
func (s *Service) PreviewPublicPriceSync(ctx context.Context, refreshRemote bool) (*PricingSyncPreview, error) {
	remoteCnt := 0
	sourceSummary := "cached_benchmarks"
	if refreshRemote {
		remoteCnt, sourceSummary = s.refreshPublicBenchmarks(ctx)
	}
	now := time.Now().UTC()

	s.mu.RLock()
	defer s.mu.RUnlock()

	ordered := make([]*ModelCatalogItem, 0, len(s.models))
	for _, m := range s.models {
		ordered = append(ordered, m)
	}
	slices.SortFunc(ordered, func(a, b *ModelCatalogItem) int {
		if a.SortOrder != b.SortOrder {
			return a.SortOrder - b.SortOrder
		}
		return strings.Compare(a.ModelKey, b.ModelKey)
	})

	diffs := make([]ModelPriceDiff, 0, len(ordered))
	conflictCnt := 0
	unchangedCnt := 0
	unmatchedCnt := 0

	for _, m := range ordered {
		b, found := s.findBenchmarkLocked(m.ModelKey)
		if !found && m.UpstreamModelID != "" {
			b, found = s.findBenchmarkLocked(m.UpstreamModelID)
		}
		if !found {
			unmatchedCnt++
			continue
		}
		newRule, effMult := buildSyncedCandidateRule(m, b, s.pricingCfg)
		if pricingRulesEqual(m.PricingRule, newRule) {
			unchangedCnt++
			continue
		}
		hasConflict := m.PriceSyncSource == "manual" || !m.FollowDefaultMultiplier
		conflictReason := ""
		if m.PriceSyncSource == "manual" {
			conflictReason = "曾手动修改价格"
		} else if !m.FollowDefaultMultiplier {
			conflictReason = "使用独立定价或倍率"
		}
		if hasConflict {
			conflictCnt++
		}
		oldCost, oldPrice := formatRuleCostAndPrice(m.PricingRule)
		newCost, newPrice := formatRuleCostAndPrice(newRule)
		mode := newRule.Mode
		if mode == "" {
			mode = "fixed"
		}
		diffs = append(diffs, ModelPriceDiff{
			ModelKey:          m.ModelKey,
			DisplayName:       m.DisplayName,
			MediaType:         m.MediaType,
			PricingMode:       mode,
			BenchmarkSource:   b.Source,
			AppliedMultiplier: effMult.StringFixed(2),
			HasConflict:       hasConflict,
			ConflictReason:    conflictReason,
			OldCostSummary:    oldCost,
			OldPriceSummary:   oldPrice,
			NewCostSummary:    newCost,
			NewPriceSummary:   newPrice,
			OldRule:           clonePricingRule(m.PricingRule),
			NewRule:           newRule,
		})
	}

	return &PricingSyncPreview{
		Diffs:            diffs,
		ConflictCount:    conflictCnt,
		UnchangedCount:   unchangedCnt,
		UnmatchedCount:   unmatchedCnt,
		RemoteBenchmarks: remoteCnt,
		TotalBenchmarks:  len(s.benchmarks),
		SourceUsed:       sourceSummary,
		PreviewedAt:      now,
	}, nil
}

// ApplyPublicPriceSync commits benchmark-derived pricing ONLY to the admin-confirmed model keys.
func (s *Service) ApplyPublicPriceSync(_ context.Context, selectedModelKeys []string) (*PricingSyncResult, error) {
	now := time.Now().UTC()
	selectedSet := make(map[string]struct{}, len(selectedModelKeys))
	for _, rawKey := range selectedModelKeys {
		trimmed := strings.TrimSpace(rawKey)
		if trimmed != "" {
			selectedSet[trimmed] = struct{}{}
		}
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	updatedCount := 0
	var sourcesUsed []string
	for key := range selectedSet {
		m, exists := s.models[key]
		if !exists {
			continue
		}
		b, found := s.findBenchmarkLocked(m.ModelKey)
		if !found && m.UpstreamModelID != "" {
			b, found = s.findBenchmarkLocked(m.UpstreamModelID)
		}
		if !found {
			continue
		}
		newRule, _ := buildSyncedCandidateRule(m, b, s.pricingCfg)
		m.PricingRule = newRule
		m.PriceSyncSource = b.Source
		if !m.FollowDefaultMultiplier && (m.CustomMultiplier == nil || !m.CustomMultiplier.IsPositive()) {
			m.FollowDefaultMultiplier = true
		}
		m.PriceUpdatedAt = &now
		s.persistModelLocked(m)
		updatedCount++
		if !slices.Contains(sourcesUsed, b.Source) {
			sourcesUsed = append(sourcesUsed, b.Source)
		}
	}

	sourceSummary := strings.Join(sourcesUsed, " + ")
	if sourceSummary == "" {
		sourceSummary = s.pricingCfg.PriceSource
	}
	msg := "已按确认清单更新 " + strconv.Itoa(updatedCount) + " 个模型价格"
	s.pricingCfg.LastSyncedAt = &now
	s.pricingCfg.LastSyncedCount = updatedCount
	s.pricingCfg.LastSyncMessage = msg
	s.persistPricingSyncConfigLocked()

	return &PricingSyncResult{
		UpdatedModels:    updatedCount,
		RemoteBenchmarks: 0,
		TotalBenchmarks:  len(s.benchmarks),
		SourceUsed:       sourceSummary,
		SyncedAt:         now,
		Message:          msg,
	}, nil
}
