import { useCallback, useEffect, useMemo, useState } from "react";
import Decimal from "decimal.js";
import {
    ArrowUpRight,
    Check,
    ExternalLink,
    Image,
    Lock,
    MessageSquareText,
    Plus,
    RefreshCw,
    Search,
    ShieldCheck,
    Sparkles,
    Trash2,
    Video,
    Volume2,
    Zap,
} from "lucide-react";
import { toast } from "sonner";
import { Button } from "@infinite-canvas/plugin-sdk/ui/button";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@infinite-canvas/plugin-sdk/ui/select";
import type { ModelChannel } from "@infinite-canvas/shared/channels";
import type { ModelCapability } from "@infinite-canvas/shared/models";
import { ModelIcon } from "@workbench/components/model-icon";
import {
    createModelChannel,
    createModelGroup,
    decodeGroupModel,
    findModelGroup,
    normalizeChannelModels,
    updateChannels,
    useConfigStore,
} from "@workbench/stores/use-config-store";
import { workbenchMessageOptions } from "@workbench/components/ui/sonner";
import { ModalityChannelEditor } from "./channel-editor-panel";
import { ChannelRemoveConfirmation } from "./channel-remove-confirmation";
import styles from "./app-config-modal.module.css";
import "./config-network.css";

const OFFICIAL_CHANNEL_ID = "halo-official";

type ActiveModalityTab = "official" | ModelCapability;

const MODALITY_TABS_META: ReadonlyArray<{
    key: ModelCapability;
    label: string;
    shortLabel: string;
    defaultScriptId: string;
    description: string;
    Icon: typeof MessageSquareText;
}> = [
    {
        key: "text",
        label: "文本模型",
        shortLabel: "文本",
        defaultScriptId: "openai-chat-text",
        description: "用于画布右侧 AI 助手、分镜剧本策划与提示词扩写，支持 Chat / Responses / Claude / Gemini 等协议",
        Icon: MessageSquareText,
    },
    {
        key: "image",
        label: "生图模型",
        shortLabel: "生图",
        defaultScriptId: "openai-image",
        description: "用于无限画布图片节点文生图、多参考图融合与局部重绘，支持 Images / Gemini / Grok 等协议",
        Icon: Image,
    },
    {
        key: "video",
        label: "生视频模型",
        shortLabel: "生视频",
        defaultScriptId: "seedance-video",
        description: "用于视频节点文生视频、首尾帧运镜与多主体参考，支持火山 Seedance / 可灵 / 万相 / Vidu / 海螺 / Veo / Sora / Grok 等协议",
        Icon: Video,
    },
    {
        key: "audio",
        label: "语音音频",
        shortLabel: "音频",
        defaultScriptId: "openai-audio",
        description: "用于音频节点口播配音（TTS）与影视背景配乐生成，支持 OpenAI Speech / 海螺语音 / Chat Audio 等协议",
        Icon: Volume2,
    },
];

interface OfficialCatalogModel {
    model_key: string;
    display_name: string;
    media_type: string;
    min_tier_level: number;
    locked_by_tier: boolean;
    has_live_channel?: boolean;
    pricing_rule?: {
        mode: string;
        base_price_yuan?: string;
        rules?: Array<{ resolution: string; duration_sec: number; price_yuan: string }>;
        input_price_per_m_yuan?: string;
        output_price_per_m_yuan?: string;
        price_per_k_chars_yuan?: string;
    };
}

interface HaloBillingDisplayCfg {
    mode: "credits" | "cny";
    creditsPerYuan: string;
}

interface HaloChannelEntitlementState {
    byokEnabled: boolean;
    discountRate: string;
    availableYuan: string;
    billingDisplay: HaloBillingDisplayCfg;
    officialChannelActive: boolean;
    officialModels: OfficialCatalogModel[];
}

interface HaloModalityVendorPreset {
    id: string;
    modality: ModelCapability;
    vendorName: string;
    channelName: string;
    protocolLabel: string;
    scriptId: string;
    baseUrl: string;
    consoleUrl?: string;
    setupNotes: string;
    recommendedModels: string[];
}

/**
 * 与后端 `backend/internal/module/gateway/service/presets.go` 一一对齐的分模态官方渠道预设：
 * 每个预设严格归属单一模态，杜绝跨模态混塞。
 */
const HALO_MODALITY_PRESETS: readonly HaloModalityVendorPreset[] = [
    // 1. 文本模型 (text)
    {
        id: "text_deepseek",
        modality: "text",
        vendorName: "DeepSeek 深度求索",
        channelName: "DeepSeek 官方文本",
        protocolLabel: "openai-chat-text",
        scriptId: "openai-chat-text",
        baseUrl: "https://api.deepseek.com/v1",
        consoleUrl: "https://platform.deepseek.com/api_keys",
        setupNotes: "官方开放平台直连，适用于分镜脚本拆解与深度推理策划",
        recommendedModels: ["deepseek-chat", "deepseek-reasoner"],
    },
    {
        id: "text_volc_ark",
        modality: "text",
        vendorName: "字节跳动 · 火山方舟 (豆包)",
        channelName: "火山方舟豆包文本",
        protocolLabel: "openai-chat-text",
        scriptId: "openai-chat-text",
        baseUrl: "https://ark.cn-beijing.volces.com/api/v3",
        consoleUrl: "https://console.volcengine.com/ark/region:ark+cn-beijing/apiKey",
        setupNotes: "支持直接填写豆包 Model ID 或火山方舟推理接入点 ep-xxxx",
        recommendedModels: ["doubao-seed-1-6-250615", "doubao-1-5-pro-32k-250115"],
    },
    {
        id: "text_aliyun_bailian",
        modality: "text",
        vendorName: "阿里云 · 百炼 (通义千问)",
        channelName: "阿里云百炼文本",
        protocolLabel: "openai-chat-text",
        scriptId: "openai-chat-text",
        baseUrl: "https://dashscope.aliyuncs.com/compatible-mode/v1",
        consoleUrl: "https://bailian.console.aliyun.com/?apiKey=1",
        setupNotes: "阿里云百炼 OpenAI 兼容端点，支持 Qwen-Max / Qwen-Plus / QwQ 全系",
        recommendedModels: ["qwen-max", "qwen-plus", "qwq-plus"],
    },
    {
        id: "text_openai",
        modality: "text",
        vendorName: "OpenAI 官方",
        channelName: "OpenAI 官方文本",
        protocolLabel: "openai-text",
        scriptId: "openai-text",
        baseUrl: "https://api.openai.com/v1",
        consoleUrl: "https://platform.openai.com/api-keys",
        setupNotes: "原生 OpenAI Responses 推理与多模态工具调用协议",
        recommendedModels: ["gpt-4.1", "gpt-4o", "o4-mini"],
    },
    {
        id: "text_anthropic",
        modality: "text",
        vendorName: "Anthropic (Claude)",
        channelName: "Anthropic Claude 文本",
        protocolLabel: "anthropic-text",
        scriptId: "anthropic-text",
        baseUrl: "https://api.anthropic.com/v1",
        consoleUrl: "https://console.anthropic.com/settings/keys",
        setupNotes: "原生 Claude Messages 协议，擅长长剧本叙事与视觉提示词精修",
        recommendedModels: ["claude-sonnet-4-0", "claude-3-7-sonnet-latest"],
    },
    {
        id: "text_google_gemini",
        modality: "text",
        vendorName: "Google AI Studio (Gemini)",
        channelName: "Google Gemini 文本",
        protocolLabel: "gemini-text",
        scriptId: "gemini-text",
        baseUrl: "https://generativelanguage.googleapis.com/v1beta",
        consoleUrl: "https://aistudio.google.com/app/apikey",
        setupNotes: "原生 Gemini GenerateContent 协议，支持超长上下文与多图理解",
        recommendedModels: ["gemini-2.5-pro", "gemini-2.5-flash"],
    },
    {
        id: "text_ollama_local",
        modality: "text",
        vendorName: "本地 Ollama / 硅基流动兼容网关",
        channelName: "本地 Ollama 文本",
        protocolLabel: "openai-chat-text",
        scriptId: "openai-chat-text",
        baseUrl: "http://127.0.0.1:11434/v1",
        setupNotes: "连接本机 Ollama 或任意兼容 /v1/chat/completions 的聚合网关",
        recommendedModels: ["qwen2.5:14b", "deepseek-r1:14b"],
    },

    // 2. 生图模型 (image)
    {
        id: "image_volc_seedream",
        modality: "image",
        vendorName: "字节跳动 · 火山方舟 (即梦 Seedream)",
        channelName: "火山方舟即梦生图",
        protocolLabel: "openai-image",
        scriptId: "openai-image",
        baseUrl: "https://ark.cn-beijing.volces.com/api/v3",
        consoleUrl: "https://console.volcengine.com/ark/region:ark+cn-beijing/apiKey",
        setupNotes: "火山方舟 /api/v3/images/generations 原生兼容，支持中英文影视分镜生图",
        recommendedModels: ["doubao-seedream-3-0-t2i-250415"],
    },
    {
        id: "image_openai_flux",
        modality: "image",
        vendorName: "OpenAI Images / Flux 兼容网关",
        channelName: "OpenAI Images 生图",
        protocolLabel: "openai-image",
        scriptId: "openai-image",
        baseUrl: "https://api.openai.com/v1",
        consoleUrl: "https://platform.openai.com/api-keys",
        setupNotes: "标准 /v1/images/generations 与 /edits 协议，支持多图生成、透明底与参考改图",
        recommendedModels: ["gpt-image-1", "flux-kontext-pro"],
    },
    {
        id: "image_google_gemini",
        modality: "image",
        vendorName: "Google Gemini Image (Nano-Banana)",
        channelName: "Google Gemini 生图",
        protocolLabel: "gemini-image",
        scriptId: "gemini-image",
        baseUrl: "https://generativelanguage.googleapis.com/v1beta",
        consoleUrl: "https://aistudio.google.com/app/apikey",
        setupNotes: "原生 Gemini 图像生成与对话式多参考图一致性编辑，支持 14 种比例",
        recommendedModels: ["gemini-2.5-flash-image-preview"],
    },
    {
        id: "image_xai_grok",
        modality: "image",
        vendorName: "xAI 官方 (Grok Image)",
        channelName: "xAI Grok 生图",
        protocolLabel: "grok-image",
        scriptId: "grok-image",
        baseUrl: "https://api.x.ai/v1",
        consoleUrl: "https://console.x.ai/",
        setupNotes: "原生 xAI Grok JSON 生图与参考图编辑接口",
        recommendedModels: ["grok-2-image"],
    },
    {
        id: "image_siliconflow",
        modality: "image",
        vendorName: "硅基流动 SiliconFlow 生图",
        channelName: "硅基流动生图",
        protocolLabel: "openai-image",
        scriptId: "openai-image",
        baseUrl: "https://api.siliconflow.cn/v1",
        consoleUrl: "https://cloud.siliconflow.cn/account/ak",
        setupNotes: "兼容 OpenAI Images 协议，支持 Kolors 可图与 FLUX 系列生图模型",
        recommendedModels: ["Kwai-Kolors/Kolors", "black-forest-labs/FLUX.1-schnell"],
    },

    // 3. 生视频模型 (video)
    {
        id: "video_volc_seedance",
        modality: "video",
        vendorName: "字节跳动 · 火山方舟 (豆包 Seedance)",
        channelName: "火山方舟 Seedance 视频",
        protocolLabel: "seedance-video",
        scriptId: "seedance-video",
        baseUrl: "https://ark.cn-beijing.volces.com/api/v3",
        consoleUrl: "https://console.volcengine.com/ark/region:ark+cn-beijing/apiKey",
        setupNotes: "支持文生视频、首尾帧运镜、多图参考与音画同步原生配音",
        recommendedModels: ["doubao-seedance-1-5-pro-251215", "doubao-seedance-1-0-lite-t2v-250428"],
    },
    {
        id: "video_kling",
        modality: "video",
        vendorName: "快手 · 可灵商业开放平台 (Kling)",
        channelName: "快手可灵 Kling 视频",
        protocolLabel: "kling-video",
        scriptId: "kling-video",
        baseUrl: "https://api.klingai.com/v1",
        consoleUrl: "https://app.klingai.com/cn/dev/console",
        setupNotes: "支持文生视频、图生视频与首尾帧 image_tail 动态镜头续接",
        recommendedModels: ["kling-v2-5-turbo", "kling-v2-master"],
    },
    {
        id: "video_aliyun_wan",
        modality: "video",
        vendorName: "阿里云 · 百炼 (通义万相 Wan)",
        channelName: "阿里云百炼万相视频",
        protocolLabel: "wan-video",
        scriptId: "wan-video",
        baseUrl: "https://dashscope.aliyuncs.com/api/v1",
        consoleUrl: "https://bailian.console.aliyun.com/?apiKey=1",
        setupNotes: "原生 DashScope 异步视频协议，支持文生、图生、首尾帧 (-kf2v) 与多参考",
        recommendedModels: ["wan2.6-t2v", "wan2.6-i2v"],
    },
    {
        id: "video_vidu",
        modality: "video",
        vendorName: "生数科技 · Vidu 开放平台",
        channelName: "生数 Vidu 视频",
        protocolLabel: "vidu-video",
        scriptId: "vidu-video",
        baseUrl: "https://api.vidu.cn/ent/v2",
        consoleUrl: "https://platform.vidu.cn/",
        setupNotes: "支持文生、首尾帧及人物/场景/道具多主体参考一致性视频生成",
        recommendedModels: ["viduq2", "viduq1"],
    },
    {
        id: "video_minimax_hailuo",
        modality: "video",
        vendorName: "MiniMax · 海螺视频 (Hailuo)",
        channelName: "MiniMax 海螺视频",
        protocolLabel: "hailuo-video",
        scriptId: "hailuo-video",
        baseUrl: "https://api.minimaxi.com/v1",
        consoleUrl: "https://platform.minimaxi.com/user-center/basic-information/interface-key",
        setupNotes: "原生海螺异步生成与文件回取协议，支持电影感运镜指令",
        recommendedModels: ["MiniMax-Hailuo-02", "T2V-01-Director"],
    },
    {
        id: "video_google_veo",
        modality: "video",
        vendorName: "Google AI Studio (Veo)",
        channelName: "Google Veo 视频",
        protocolLabel: "gemini-video",
        scriptId: "gemini-video",
        baseUrl: "https://generativelanguage.googleapis.com/v1beta",
        consoleUrl: "https://aistudio.google.com/app/apikey",
        setupNotes: "Google Veo predictLongRunning 原生异步视频协议",
        recommendedModels: ["veo-2.0-generate-001", "veo-3.0-generate-preview"],
    },
    {
        id: "video_openai_sora",
        modality: "video",
        vendorName: "OpenAI 官方 (Sora Videos)",
        channelName: "OpenAI Sora 视频",
        protocolLabel: "openai-video",
        scriptId: "openai-video",
        baseUrl: "https://api.openai.com/v1",
        consoleUrl: "https://platform.openai.com/api-keys",
        setupNotes: "标准 /v1/videos 异步任务创建、轮询与视频流获取协议",
        recommendedModels: ["sora-2", "sora-2-pro"],
    },
    {
        id: "video_xai_grok",
        modality: "video",
        vendorName: "xAI 官方 (Grok Video)",
        channelName: "xAI Grok 视频",
        protocolLabel: "grok-video-generations",
        scriptId: "grok-video-generations",
        baseUrl: "https://api.x.ai/v1",
        consoleUrl: "https://console.x.ai/",
        setupNotes: "原生 /v1/videos/generations 文生、图生与多参考视频协议",
        recommendedModels: ["grok-imagine-video"],
    },

    // 4. 语音音频 (audio)
    {
        id: "audio_openai_speech",
        modality: "audio",
        vendorName: "OpenAI Speech / Fish Audio 兼容配音",
        channelName: "OpenAI Speech 语音合成",
        protocolLabel: "openai-audio",
        scriptId: "openai-audio",
        baseUrl: "https://api.openai.com/v1",
        consoleUrl: "https://platform.openai.com/api-keys",
        setupNotes: "通用 /v1/audio/speech 同步配音协议，兼容 OpenAI TTS 与各类聚合网关",
        recommendedModels: ["gpt-4o-mini-tts", "tts-1-hd"],
    },
    {
        id: "audio_minimax_speech",
        modality: "audio",
        vendorName: "MiniMax Speech 海螺语音",
        channelName: "海螺 Speech 配音",
        protocolLabel: "openai-audio",
        scriptId: "openai-audio",
        baseUrl: "https://api.minimaxi.com/v1",
        consoleUrl: "https://platform.minimaxi.com/user-center/basic-information/interface-key",
        setupNotes: "兼容 /v1/audio/speech 的高表现力中文多情绪口播配音接口",
        recommendedModels: ["speech-02-hd", "speech-02-turbo"],
    },
    {
        id: "audio_siliconflow_cosyvoice",
        modality: "audio",
        vendorName: "硅基流动 CosyVoice 语音合成",
        channelName: "硅基流动 CosyVoice",
        protocolLabel: "openai-audio",
        scriptId: "openai-audio",
        baseUrl: "https://api.siliconflow.cn/v1",
        consoleUrl: "https://cloud.siliconflow.cn/account/ak",
        setupNotes: "接入硅基流动云端 CosyVoice2 自然中文语音合成服务",
        recommendedModels: ["FunAudioLLM/CosyVoice2-0.5B"],
    },
    {
        id: "audio_chat_music",
        modality: "audio",
        vendorName: "Chat Audio 音乐与音效生成",
        channelName: "Chat Audio 音乐配乐",
        protocolLabel: "openai-chat-audio",
        scriptId: "openai-chat-audio",
        baseUrl: "https://api.openai.com/v1",
        consoleUrl: "https://platform.openai.com/api-keys",
        setupNotes: "通过 /v1/chat/completions 返回音频或 Suno 配乐直链的生成通道",
        recommendedModels: ["gpt-4o-audio-preview", "suno-v4"],
    },
];

function toDec(val: Decimal.Value | null | undefined, fallback = "0"): Decimal {
    if (val === null || val === undefined || val === "") return new Decimal(fallback);
    try {
        const d = new Decimal(val);
        return d.isFinite() ? d : new Decimal(fallback);
    } catch {
        return new Decimal(fallback);
    }
}

function formatOfficialUnitVal(yuan: Decimal, cfg: HaloBillingDisplayCfg, withUnit = true): string {
    if (cfg.mode === "cny") {
        const minDec = yuan.gt(0) && yuan.lt("0.01") ? 4 : 2;
        const fixed = yuan.toDecimalPlaces(4, Decimal.ROUND_HALF_UP).toFixed(4);
        const [i, f = ""] = fixed.split(".");
        let cleanF = f.replace(/0+$/, "");
        if (cleanF.length < minDec) cleanF = cleanF.padEnd(minDec, "0");
        return `¥${cleanF ? `${i}.${cleanF}` : i}`;
    }
    const ratio = toDec(cfg.creditsPerYuan, "100");
    const safeRatio = ratio.gt(0) ? ratio : new Decimal("100");
    const cred = yuan.mul(safeRatio).toDecimalPlaces(2, Decimal.ROUND_HALF_UP).toFixed(2);
    const [i, f = ""] = cred.split(".");
    const cleanF = f.replace(/0+$/, "");
    const formattedInt = Number(i).toLocaleString("en-US");
    const num = cleanF ? `${formattedInt}.${cleanF}` : formattedInt;
    return withUnit ? `${num} 积分` : num;
}

function formatChannelModelPrice(
    rule: OfficialCatalogModel["pricing_rule"],
    rateDec: Decimal,
    hasDiscount: boolean,
    cfg: HaloBillingDisplayCfg,
): string {
    const r = rule ?? { mode: "fixed", base_price_yuan: "0.01" };
    const unitTail = cfg.mode === "cny" ? "" : " 积分";
    if (r.mode === "matrix" && r.rules && r.rules.length > 0) {
        let minP = toDec(r.rules[0].price_yuan);
        let maxP = minP;
        for (const row of r.rules) {
            const p = toDec(row.price_yuan);
            if (p.lt(minP)) minP = p;
            if (p.gt(maxP)) maxP = p;
        }
        const dMin = minP.mul(rateDec);
        const dMax = maxP.mul(rateDec);
        if (dMin.eq(dMax)) return `${formatOfficialUnitVal(dMin, cfg)}/次`;
        return `${formatOfficialUnitVal(dMin, cfg, false)}~${formatOfficialUnitVal(dMax, cfg, false)}${unitTail}/次`;
    }
    if (r.mode === "token") {
        const inP = toDec(r.input_price_per_m_yuan, "2.00").mul(rateDec);
        const outP = toDec(r.output_price_per_m_yuan, "8.00").mul(rateDec);
        return `输入 ${formatOfficialUnitVal(inP, cfg, false)} / 输出 ${formatOfficialUnitVal(outP, cfg, false)}${unitTail}/M`;
    }
    if (r.mode === "char") {
        const perK = toDec(r.price_per_k_chars_yuan, "0.30").mul(rateDec);
        return `${formatOfficialUnitVal(perK, cfg)}/千字`;
    }
    const base = toDec(r.base_price_yuan, "0.01");
    const finalVal = base.mul(rateDec);
    const main = `${formatOfficialUnitVal(finalVal, cfg)}/次`;
    return hasDiscount && finalVal.lt(base) ? `${main}（原 ${formatOfficialUnitVal(base, cfg)}）` : main;
}

type OfficialCategoryKey = "all" | "video" | "image" | "text" | "tts" | "music" | "asr";

const OFFICIAL_CATEGORY_ORDER: ReadonlyArray<{ key: Exclude<OfficialCategoryKey, "all">; label: string }> = [
    { key: "video", label: "生视频" },
    { key: "image", label: "生图" },
    { key: "text", label: "文本" },
    { key: "tts", label: "语音合成" },
    { key: "music", label: "音乐音效" },
    { key: "asr", label: "语音识别" },
];

function normalizeOfficialCategory(mediaType: string): Exclude<OfficialCategoryKey, "all"> {
    switch (mediaType) {
        case "video":
        case "image":
        case "text":
        case "tts":
        case "music":
        case "asr":
            return mediaType;
        case "audio":
            return "tts";
        default:
            return "text";
    }
}

function mediaTypeLabel(mediaType: string): string {
    switch (mediaType) {
        case "video":
            return "生视频";
        case "image":
            return "生图";
        case "text":
            return "文本";
        case "tts":
        case "audio":
            return "语音合成";
        case "music":
            return "音乐音效";
        case "asr":
            return "语音识别";
        default:
            return mediaType;
    }
}

function mediaTypeToCapability(mediaType: string): ModelCapability | null {
    if (mediaType === "video" || mediaType === "image" || mediaType === "text") return mediaType;
    if (mediaType === "audio" || mediaType === "tts" || mediaType === "music" || mediaType === "asr") return "audio";
    return null;
}

function isUnusedInitialPlaceholder(ch: ModelChannel): boolean {
    return (
        ch.id === "default" &&
        !ch.modality &&
        !ch.baseUrl.trim() &&
        ch.groups.every((g) => !g.apiKey && !g.hasApiKey && g.models.length === 0)
    );
}

/**
 * 解析一条自有渠道归属的模态列表：
 * - 新建渠道已显式写入 `channel.modality`，严格只归属单一模态；
 * - 旧版历史保存渠道若无 `channel.modality`，按内部模型 `capability` 归类，不丢失任何历史模型。
 */
function resolveChannelModalities(ch: ModelChannel): ModelCapability[] {
    if (isUnusedInitialPlaceholder(ch)) return [];
    if (ch.modality) return [ch.modality];
    const caps = new Set<ModelCapability>();
    for (const g of ch.groups) {
        for (const m of g.models) {
            caps.add(m.capability);
        }
    }
    if (caps.size > 0) return [...caps];
    if (ch.defaultScriptId) {
        if (ch.defaultScriptId.includes("video")) return ["video"];
        if (ch.defaultScriptId.includes("image")) return ["image"];
        if (ch.defaultScriptId.includes("audio")) return ["audio"];
    }
    return ["text"];
}

function isChannelReadyInModality(ch: ModelChannel, modality: ModelCapability): boolean {
    if (!ch.baseUrl.trim()) return false;
    return ch.groups.some(
        (g) => Boolean(g.apiKey || g.hasApiKey) && g.models.some((m) => m.capability === modality),
    );
}

function countChannelModelsInModality(ch: ModelChannel, modality: ModelCapability): number {
    let total = 0;
    for (const g of ch.groups) {
        for (const m of g.models) {
            if (m.capability === modality) total += 1;
        }
    }
    return total;
}

export function ConfigChannels({ signal }: { signal: AbortSignal }) {
    const config = useConfigStore((state) => state.config);
    const configModel = useConfigStore((state) => state.configModel);
    const requestedSelection = useConfigStore((state) => state.configSelection);
    const channels = config.channels;

    const officialChannel = channels.find((channel) => channel.id === OFFICIAL_CHANNEL_ID) ?? null;
    const customChannels = useMemo(
        () => channels.filter((channel) => channel.id !== OFFICIAL_CHANNEL_ID && !isUnusedInitialPlaceholder(channel)),
        [channels],
    );

    const [haloState, setHaloState] = useState<HaloChannelEntitlementState>({
        byokEnabled: false,
        discountRate: "1.00",
        availableYuan: "0.00",
        billingDisplay: { mode: "credits", creditsPerYuan: "100" },
        officialChannelActive: Boolean(officialChannel),
        officialModels: [],
    });
    const [refreshingOfficial, setRefreshingOfficial] = useState(false);

    // 决定初始打开的顶部模态页签：若有异常模型深链或显式选中的渠道，精准定位到该渠道所属模态
    const [activeTab, setActiveTab] = useState<ActiveModalityTab>(() => {
        if (requestedSelection.channelId === OFFICIAL_CHANNEL_ID && officialChannel) return "official";
        if (requestedSelection.channelId) {
            const found = customChannels.find((c) => c.id === requestedSelection.channelId);
            const mod = found ? resolveChannelModalities(found)[0] : undefined;
            if (mod) return mod;
        }
        if (configModel) {
            const decoded = decodeGroupModel(configModel);
            if (decoded) {
                const target = findModelGroup(channels, decoded.groupId);
                if (target?.channel.id === OFFICIAL_CHANNEL_ID && officialChannel) return "official";
                const matchedModel = target?.group.models.find((m) => m.name === decoded.model);
                if (matchedModel) return matchedModel.capability;
            }
        }
        if (officialChannel) return "official";
        for (const tab of MODALITY_TABS_META) {
            if (customChannels.some((c) => resolveChannelModalities(c).includes(tab.key))) {
                return tab.key;
            }
        }
        return "text";
    });

    const [presetPickerOpen, setPresetPickerOpen] = useState(false);

    const loadHaloChannelState = useCallback(async (showToast = false) => {
        if (showToast) setRefreshingOfficial(true);
        try {
            const res = await fetch("/api/halo/state");
            const payload = await res.json();
            if (!payload?.data) return;
            const d = payload.data;
            setHaloState({
                byokEnabled: Boolean(d.claims?.entitlements?.byok_enabled),
                discountRate: String(d.claims?.entitlements?.model_discount_rate ?? "1.00"),
                availableYuan: String(d.wallet?.available_yuan ?? "0.00"),
                billingDisplay: {
                    mode: d.billingDisplay?.mode === "cny" ? "cny" : "credits",
                    creditsPerYuan: String(d.billingDisplay?.creditsPerYuan ?? "100"),
                },
                officialChannelActive: Boolean(d.officialChannelActive),
                officialModels: Array.isArray(d.officialModels) ? d.officialModels : [],
            });
            if (showToast) {
                toast.success("已同步最新官方云端模型目录", {
                    ...workbenchMessageOptions.success,
                    id: "official-catalog-sync",
                });
            }
        } catch {
            if (showToast) {
                toast.error("同步官方模型目录失败，请检查网络连接", workbenchMessageOptions.error);
            }
        } finally {
            if (showToast) setRefreshingOfficial(false);
        }
    }, []);

    useEffect(() => {
        void loadHaloChannelState(false);
    }, [loadHaloChannelState]);

    // 当外部点击「编辑此分组」切换 requestedSelection.channelId 时，自动同步到对应模态 Tab
    useEffect(() => {
        if (!requestedSelection.channelId) return;
        if (requestedSelection.channelId === OFFICIAL_CHANNEL_ID && officialChannel) {
            setActiveTab("official");
            setPresetPickerOpen(false);
            return;
        }
        const target = customChannels.find((c) => c.id === requestedSelection.channelId);
        if (target) {
            const mods = resolveChannelModalities(target);
            if (mods.length > 0 && (activeTab === "official" || !mods.includes(activeTab))) {
                setActiveTab(mods[0]);
            }
            setPresetPickerOpen(false);
        }
    }, [activeTab, customChannels, officialChannel, requestedSelection.channelId]);

    // 如果官方渠道被下线且当前在 official 页签，自动回退至文本模态页签
    const effectiveTab: ActiveModalityTab =
        activeTab === "official" && !officialChannel ? "text" : activeTab;

    const coveredOfficialCaps = useMemo(
        () =>
            new Set(
                haloState.officialModels
                    .filter((m) => !m.locked_by_tier && m.has_live_channel !== false)
                    .map((m) => mediaTypeToCapability(m.media_type))
                    .filter((cap): cap is ModelCapability => cap !== null),
            ),
        [haloState.officialModels],
    );

    const canConfigureModality = useCallback(
        (mod: ModelCapability) =>
            haloState.byokEnabled || !haloState.officialChannelActive || !coveredOfficialCaps.has(mod),
        [coveredOfficialCaps, haloState.byokEnabled, haloState.officialChannelActive],
    );

    const channelsByModality = useMemo(() => {
        const map: Record<ModelCapability, ModelChannel[]> = {
            text: [],
            image: [],
            video: [],
            audio: [],
        };
        for (const ch of customChannels) {
            for (const mod of resolveChannelModalities(ch)) {
                map[mod].push(ch);
            }
        }
        return map;
    }, [customChannels]);

    const activeModality: ModelCapability = effectiveTab === "official" ? "text" : effectiveTab;
    const activeModalityMeta =
        MODALITY_TABS_META.find((t) => t.key === activeModality) ?? MODALITY_TABS_META[0];
    const modalityChannels = channelsByModality[activeModality];
    const modalityUnlocked = canConfigureModality(activeModality);

    const selectedChannel =
        effectiveTab === "official"
            ? officialChannel
            : modalityChannels.find((c) => c.id === requestedSelection.channelId) ?? modalityChannels[0] ?? null;

    const selectedGroupId =
        selectedChannel?.groups.find((group) => group.id === requestedSelection.groupId)?.id ??
        selectedChannel?.groups[0]?.id;

    const openCommercialTab = (tab: "plans" | "packs") => {
        window.dispatchEvent(new CustomEvent("halocanvas:open-commercial", { detail: tab }));
    };

    const saveChannels = (next: ModelChannel[]) => {
        if (signal.aborted) return;
        const cleaned = next.filter((c) => !isUnusedInitialPlaceholder(c));
        void updateChannels(cleaned).catch((err) => {
            if (!signal.aborted) {
                toast.error(
                    err instanceof Error && err.message
                        ? err.message
                        : "渠道尚未保存，请确认当前会员权限或检查连接后重试",
                    { ...workbenchMessageOptions.error, id: "channel-save" },
                );
            }
        });
    };

    const updateChannel = (updated: ModelChannel) => {
        if (updated.id === OFFICIAL_CHANNEL_ID) return;
        const normalized: ModelChannel = {
            ...updated,
            groups: updated.groups.map((group) => ({
                ...group,
                models: normalizeChannelModels(group.models),
            })),
        };
        const currentAll = useConfigStore.getState().config.channels;
        saveChannels(currentAll.map((item) => (item.id === normalized.id ? normalized : item)));
    };

    const selectChannelInModality = (channelId: string, mod: ModelCapability = activeModality) => {
        const target = useConfigStore
            .getState()
            .config.channels.find((channel) => channel.id === channelId);
        setActiveTab(mod);
        setPresetPickerOpen(false);
        useConfigStore.setState({
            configSelection: {
                tab: "builtin:channels",
                channelId,
                groupId: target?.groups[0]?.id,
            },
        });
    };

    const handleSwitchTab = (nextTab: ActiveModalityTab) => {
        setActiveTab(nextTab);
        setPresetPickerOpen(false);
        if (nextTab === "official") {
            if (officialChannel) {
                useConfigStore.setState({
                    configSelection: {
                        tab: "builtin:channels",
                        channelId: officialChannel.id,
                        groupId: officialChannel.groups[0]?.id,
                    },
                });
            }
            return;
        }
        const firstInTab = channelsByModality[nextTab][0];
        useConfigStore.setState({
            configSelection: {
                tab: "builtin:channels",
                channelId: firstInTab?.id,
                groupId: firstInTab?.groups[0]?.id,
            },
        });
    };

    const handleCreateBlankModalityChannel = () => {
        if (!modalityUnlocked) {
            toast.info(
                `升级 Pro 或永久授权版即可自定义「${activeModalityMeta.label}」本地直连渠道`,
                workbenchMessageOptions.warning,
            );
            openCommercialTab("plans");
            return;
        }
        const currentAll = useConfigStore
            .getState()
            .config.channels.filter((c) => !isUnusedInitialPlaceholder(c));
        const nextIndex = modalityChannels.length + 1;
        const defaultGroup = createModelGroup({ name: "默认密钥", models: [] });
        const created = createModelChannel({
            name: `${activeModalityMeta.shortLabel}渠道 ${nextIndex}`,
            baseUrl: "",
            modality: activeModality,
            defaultScriptId: activeModalityMeta.defaultScriptId,
            groups: [defaultGroup],
        });
        saveChannels([...currentAll, created]);
        setPresetPickerOpen(false);
        useConfigStore.setState({
            configSelection: {
                tab: "builtin:channels",
                channelId: created.id,
                groupId: defaultGroup.id,
            },
        });
    };

    const handleApplyVendorPreset = (preset: HaloModalityVendorPreset) => {
        if (!canConfigureModality(preset.modality)) {
            toast.info(
                `升级 Pro 或永久授权版即可自定义「${activeModalityMeta.label}」本地直连渠道`,
                workbenchMessageOptions.warning,
            );
            openCommercialTab("plans");
            return;
        }

        const currentAll = useConfigStore
            .getState()
            .config.channels.filter((c) => !isUnusedInitialPlaceholder(c));
        const seededModels = normalizeChannelModels(
            preset.recommendedModels.map((name) => ({
                name,
                capability: preset.modality,
                scriptId: preset.scriptId,
            })),
        );

        // 若用户当前正停留在一个尚未填地址和模型的空白同模态渠道上，直接就地填充，避免残留空壳渠道
        const canFillInPlace =
            selectedChannel &&
            selectedChannel.id !== OFFICIAL_CHANNEL_ID &&
            selectedChannel.modality === preset.modality &&
            !selectedChannel.baseUrl.trim() &&
            selectedChannel.groups.every((g) => g.models.length === 0);

        if (canFillInPlace && selectedChannel) {
            const firstGroup = selectedChannel.groups[0]
                ? { ...selectedChannel.groups[0], models: seededModels }
                : createModelGroup({ name: "默认密钥", models: seededModels });
            const patched: ModelChannel = {
                ...selectedChannel,
                name: preset.channelName,
                baseUrl: preset.baseUrl,
                modality: preset.modality,
                defaultScriptId: preset.scriptId,
                groups: [firstGroup, ...selectedChannel.groups.slice(1)],
            };
            saveChannels(currentAll.map((c) => (c.id === patched.id ? patched : c)));
            setPresetPickerOpen(false);
            useConfigStore.setState({
                configSelection: {
                    tab: "builtin:channels",
                    channelId: patched.id,
                    groupId: firstGroup.id,
                },
            });
        } else {
            const dupCount = currentAll.filter(
                (c) => c.name === preset.channelName || c.name.startsWith(`${preset.channelName} `),
            ).length;
            const channelTitle = dupCount > 0 ? `${preset.channelName} ${dupCount + 1}` : preset.channelName;
            const group = createModelGroup({ name: "默认密钥", models: seededModels });
            const created = createModelChannel({
                name: channelTitle,
                baseUrl: preset.baseUrl,
                modality: preset.modality,
                defaultScriptId: preset.scriptId,
                groups: [group],
            });
            saveChannels([...currentAll, created]);
            setPresetPickerOpen(false);
            useConfigStore.setState({
                configSelection: {
                    tab: "builtin:channels",
                    channelId: created.id,
                    groupId: group.id,
                },
            });
        }

        toast.success(`已创建「${preset.channelName}」，粘贴 API Key 即可调用`, {
            ...workbenchMessageOptions.success,
            id: "channel-preset",
        });
    };

    const handleDeleteChannel = (channelId: string) => {
        if (channelId === OFFICIAL_CHANNEL_ID) return;
        const currentAll = useConfigStore
            .getState()
            .config.channels.filter((c) => !isUnusedInitialPlaceholder(c));
        const target = currentAll.find((c) => c.id === channelId);
        if (!target) return;

        // 若该历史渠道跨多个模态，仅剥离当前模态下的模型；单一模态渠道则整条删除
        const targetMods = resolveChannelModalities(target);
        let nextAll: ModelChannel[];
        if (!target.modality && targetMods.length > 1) {
            nextAll = currentAll.map((c) =>
                c.id === channelId
                    ? {
                          ...c,
                          groups: c.groups.map((g) => ({
                              ...g,
                              models: g.models.filter((m) => m.capability !== activeModality),
                          })),
                      }
                    : c,
            );
        } else {
            nextAll = currentAll.filter((c) => c.id !== channelId);
        }

        saveChannels(nextAll);
        const remainingInTab = nextAll.filter(
            (c) => c.id !== OFFICIAL_CHANNEL_ID && resolveChannelModalities(c).includes(activeModality),
        );
        useConfigStore.setState({
            configSelection: {
                tab: "builtin:channels",
                channelId: remainingInTab[0]?.id,
                groupId: remainingInTab[0]?.groups[0]?.id,
            },
        });
    };

    const handleAddGroup = (channel: ModelChannel) => {
        if (channel.id === OFFICIAL_CHANNEL_ID) return;
        const group = createModelGroup({ name: `密钥组 ${channel.groups.length + 1}` });
        updateChannel({ ...channel, groups: [...channel.groups, group] });
        useConfigStore.setState({
            configSelection: { tab: "builtin:channels", channelId: channel.id, groupId: group.id },
        });
    };

    const handleDeleteGroup = (channel: ModelChannel, targetGroupId: string) => {
        if (channel.id === OFFICIAL_CHANNEL_ID || channel.groups.length <= 1) return;
        const nextGroups = channel.groups.filter((g) => g.id !== targetGroupId);
        updateChannel({ ...channel, groups: nextGroups });
        if (selectedGroupId === targetGroupId) {
            useConfigStore.setState({
                configSelection: {
                    tab: "builtin:channels",
                    channelId: channel.id,
                    groupId: nextGroups[0]?.id,
                },
            });
        }
    };

    const modalityPresets = useMemo(
        () => HALO_MODALITY_PRESETS.filter((p) => p.modality === activeModality),
        [activeModality],
    );

    const officialReadyCount = haloState.officialModels.filter(
        (m) => !m.locked_by_tier && m.has_live_channel !== false,
    ).length;

    return (
        <div className={`${styles.channels} flex min-h-0 flex-1 flex-col`}>
            {/* Top Modality Switcher Bar — Strictly Separated Like Backend ProvidersPage */}
            <div className="shrink-0 border-b border-(--channel-line) px-4 py-3 sm:px-5">
                <div
                    role="tablist"
                    aria-label="按模态切换模型渠道配置"
                    className="flex flex-wrap items-center gap-1.5"
                >
                    {officialChannel ? (
                        <button
                            type="button"
                            role="tab"
                            aria-selected={effectiveTab === "official"}
                            onClick={() => handleSwitchTab("official")}
                            className={`inline-flex h-8 cursor-pointer items-center gap-2 rounded-lg px-3 text-xs transition-colors outline-none focus-visible:outline-2 focus-visible:-outline-offset-2 focus-visible:outline-primary ${
                                effectiveTab === "official"
                                    ? "bg-foreground font-medium text-background"
                                    : "bg-foreground/[0.045] text-(--channel-secondary) hover:bg-foreground/[0.085] hover:text-foreground"
                            }`}
                        >
                            <span className="size-2 shrink-0 rounded-full bg-emerald-500" aria-hidden="true" />
                            <span>官方云端</span>
                            <span
                                className={`tabular-nums ${
                                    effectiveTab === "official" ? "opacity-80" : "opacity-65"
                                }`}
                            >
                                {officialReadyCount || officialChannel.groups[0]?.models.length || 0}
                            </span>
                        </button>
                    ) : null}

                    {MODALITY_TABS_META.map((tab) => {
                        const Icon = tab.Icon;
                        const active = effectiveTab === tab.key;
                        const count = channelsByModality[tab.key].length;
                        const unlocked = canConfigureModality(tab.key);

                        return (
                            <button
                                key={tab.key}
                                type="button"
                                role="tab"
                                aria-selected={active}
                                onClick={() => handleSwitchTab(tab.key)}
                                className={`inline-flex h-8 cursor-pointer items-center gap-1.5 rounded-lg px-3 text-xs transition-colors outline-none focus-visible:outline-2 focus-visible:-outline-offset-2 focus-visible:outline-primary ${
                                    active
                                        ? "bg-foreground font-medium text-background"
                                        : "bg-foreground/[0.045] text-(--channel-secondary) hover:bg-foreground/[0.085] hover:text-foreground"
                                }`}
                            >
                                <Icon aria-hidden className="size-3.5 shrink-0" />
                                <span>{tab.label}</span>
                                {!unlocked && count === 0 ? (
                                    <Lock aria-hidden className="size-3 shrink-0 opacity-65" />
                                ) : (
                                    <span className={`tabular-nums ${active ? "opacity-85" : "opacity-65"}`}>
                                        {count}
                                    </span>
                                )}
                            </button>
                        );
                    })}
                </div>
            </div>

            {effectiveTab === "official" && officialChannel ? (
                <OfficialCloudChannelPanel
                    models={haloState.officialModels}
                    discountRate={haloState.discountRate}
                    availableYuan={haloState.availableYuan}
                    billingDisplay={haloState.billingDisplay}
                    refreshing={refreshingOfficial}
                    onRefresh={() => void loadHaloChannelState(true)}
                    onUpgrade={() => openCommercialTab("plans")}
                    onRecharge={() => openCommercialTab("packs")}
                />
            ) : (
                <>
                    {/* Narrow Viewport Modality Channel Selector */}
                    <div
                        data-channel-navigation
                        className="settings-network generation-workspace-controls shrink-0 border-b border-(--channel-line) p-3 lg:hidden"
                    >
                        <div className="mb-2 flex items-center justify-between gap-2 text-xs">
                            <span className="font-medium">{activeModalityMeta.label}渠道</span>
                            <div className="flex items-center gap-1.5">
                                <Button
                                    type="button"
                                    variant="ghost"
                                    size="xs"
                                    onClick={() => setPresetPickerOpen(true)}
                                >
                                    <Sparkles aria-hidden className="size-3.5" />
                                    <span>厂商预设</span>
                                </Button>
                                <Button
                                    type="button"
                                    variant="outline"
                                    size="xs"
                                    onClick={handleCreateBlankModalityChannel}
                                >
                                    {modalityUnlocked ? (
                                        <Plus aria-hidden className="size-3.5" />
                                    ) : (
                                        <Lock aria-hidden className="size-3" />
                                    )}
                                    <span>新建</span>
                                </Button>
                            </div>
                        </div>
                        {modalityChannels.length > 0 ? (
                            <div className="flex items-center gap-2">
                                <Select
                                    value={selectedChannel?.id}
                                    onValueChange={(id) => selectChannelInModality(id, activeModality)}
                                >
                                    <SelectTrigger aria-label="选择当前模态渠道" className={styles.channelSelect}>
                                        <SelectValue placeholder="选择渠道" />
                                    </SelectTrigger>
                                    <SelectContent>
                                        {modalityChannels.map((channel) => (
                                            <SelectItem key={channel.id} value={channel.id}>
                                                {channel.name}
                                            </SelectItem>
                                        ))}
                                    </SelectContent>
                                </Select>
                                {selectedChannel ? (
                                    <RemoveNavigationItem
                                        key={selectedChannel.id}
                                        title="删除渠道"
                                        label={`删除渠道 ${selectedChannel.name}`}
                                        question={`删除${activeModalityMeta.shortLabel}渠道「${selectedChannel.name}」？`}
                                        onConfirm={() => handleDeleteChannel(selectedChannel.id)}
                                    />
                                ) : null}
                            </div>
                        ) : null}
                    </div>

                    {/* Desktop 2-Column Modality Workspace: Left Modality Channel List + Right Modality Form / Presets */}
                    <div className="flex min-h-0 flex-1">
                        <div
                            data-channel-navigation
                            className="settings-network generation-workspace-controls hidden w-56 shrink-0 flex-col border-r border-(--channel-line) lg:flex"
                        >
                            <div className="flex items-center justify-between px-3.5 pt-4 pb-2">
                                <span className="text-xs font-semibold text-foreground">
                                    {activeModalityMeta.shortLabel}渠道列表
                                </span>
                                <Button
                                    type="button"
                                    variant="ghost"
                                    size="xs"
                                    className="h-6 gap-1 px-1.5 text-xs"
                                    title={
                                        modalityUnlocked
                                            ? `新建${activeModalityMeta.label}渠道`
                                            : `升级会员解锁${activeModalityMeta.label}自有渠道`
                                    }
                                    onClick={handleCreateBlankModalityChannel}
                                >
                                    {modalityUnlocked ? (
                                        <Plus aria-hidden className="size-3.5" />
                                    ) : (
                                        <Lock aria-hidden className="size-3" />
                                    )}
                                    <span>新建</span>
                                </Button>
                            </div>

                            <div className="thin-scrollbar flex min-h-0 flex-1 flex-col gap-1 overflow-y-auto overscroll-contain px-2.5 pb-3">
                                {modalityChannels.length > 0 ? (
                                    modalityChannels.map((channel) => {
                                        const isSelected = !presetPickerOpen && selectedChannel?.id === channel.id;
                                        const ready = isChannelReadyInModality(channel, activeModality);
                                        const modelCnt = countChannelModelsInModality(channel, activeModality);
                                        const firstModalityModel = channel.groups
                                            .flatMap((g) => g.models)
                                            .find((m) => m.capability === activeModality);

                                        return (
                                            <div
                                                key={channel.id}
                                                className={styles.channelOption}
                                                data-active={isSelected}
                                            >
                                                <button
                                                    type="button"
                                                    className={`${styles.channelName} flex cursor-pointer items-center gap-2 py-2 text-left text-sm font-medium`}
                                                    aria-current={isSelected}
                                                    title={channel.name}
                                                    onClick={() => selectChannelInModality(channel.id, activeModality)}
                                                >
                                                    <ModelIcon
                                                        model={`${channel.name} ${firstModalityModel?.name ?? channel.defaultScriptId ?? ""}`}
                                                        className="size-4 shrink-0"
                                                    />
                                                    <span className="min-w-0 flex-1 truncate">{channel.name}</span>
                                                    <span
                                                        title={
                                                            ready
                                                                ? `已就绪 · ${modelCnt} 个${activeModalityMeta.shortLabel}模型`
                                                                : "待补全密钥或模型"
                                                        }
                                                        className={`inline-flex shrink-0 items-center gap-1 rounded px-1.5 py-0.5 text-[11px] font-normal tabular-nums ${
                                                            ready
                                                                ? "bg-emerald-500/12 text-emerald-600 dark:text-emerald-400"
                                                                : "bg-amber-500/12 text-amber-700 dark:text-amber-400"
                                                        }`}
                                                    >
                                                        {modelCnt}
                                                    </span>
                                                </button>
                                                <RemoveNavigationItem
                                                    compact
                                                    title="删除渠道"
                                                    label={`删除渠道 ${channel.name}`}
                                                    question={`确认删除${activeModalityMeta.shortLabel}渠道「${channel.name}」？`}
                                                    onConfirm={() => handleDeleteChannel(channel.id)}
                                                />
                                            </div>
                                        );
                                    })
                                ) : (
                                    <div className="rounded-xl border border-dashed border-(--channel-line) px-3 py-5 text-center text-xs leading-5 text-(--channel-tertiary)">
                                        暂未添加{activeModalityMeta.shortLabel}渠道
                                        <br />
                                        可从右侧厂商预设一键创建
                                    </div>
                                )}
                            </div>

                            <div className="shrink-0 border-t border-(--channel-line) p-2.5">
                                <button
                                    type="button"
                                    onClick={() => setPresetPickerOpen(true)}
                                    data-active={presetPickerOpen || modalityChannels.length === 0}
                                    className="flex h-8 w-full cursor-pointer items-center justify-center gap-1.5 rounded-lg border border-(--channel-line) bg-foreground/[0.025] px-2.5 text-xs font-medium text-(--channel-secondary) transition-colors hover:bg-(--settings-hover) hover:text-foreground data-[active=true]:bg-(--settings-active) data-[active=true]:text-foreground"
                                >
                                    <Sparkles aria-hidden className="size-3.5 shrink-0" />
                                    <span>{activeModalityMeta.shortLabel}厂商快速预设</span>
                                </button>
                            </div>
                        </div>

                        {/* Right Modality Detail Pane */}
                        <div className="flex min-h-0 min-w-0 flex-1 flex-col">
                            {presetPickerOpen || !selectedChannel ? (
                                <ModalityVendorPresetPanel
                                    modalityMeta={activeModalityMeta}
                                    presets={modalityPresets}
                                    unlocked={modalityUnlocked}
                                    hasExistingChannels={modalityChannels.length > 0}
                                    onPick={handleApplyVendorPreset}
                                    onCreateBlank={handleCreateBlankModalityChannel}
                                    onBackToChannel={
                                        selectedChannel
                                            ? () => setPresetPickerOpen(false)
                                            : undefined
                                    }
                                    onUpgrade={() => openCommercialTab("plans")}
                                />
                            ) : (
                                <ModalityChannelEditor
                                    key={`${selectedChannel.id}:${activeModality}:${selectedGroupId ?? ""}`}
                                    channel={selectedChannel}
                                    modality={activeModality}
                                    groupId={selectedGroupId}
                                    onSelectGroup={(nextGroupId) =>
                                        useConfigStore.setState({
                                            configSelection: {
                                                tab: "builtin:channels",
                                                channelId: selectedChannel.id,
                                                groupId: nextGroupId,
                                            },
                                        })
                                    }
                                    onAddGroup={() => handleAddGroup(selectedChannel)}
                                    onDeleteGroup={(gid) => handleDeleteGroup(selectedChannel, gid)}
                                    onOpenPresets={() => setPresetPickerOpen(true)}
                                    onChange={updateChannel}
                                />
                            )}
                        </div>
                    </div>
                </>
            )}
        </div>
    );
}

function ModalityVendorPresetPanel({
    modalityMeta,
    presets,
    unlocked,
    hasExistingChannels,
    onPick,
    onCreateBlank,
    onBackToChannel,
    onUpgrade,
}: {
    modalityMeta: (typeof MODALITY_TABS_META)[number];
    presets: readonly HaloModalityVendorPreset[];
    unlocked: boolean;
    hasExistingChannels: boolean;
    onPick: (preset: HaloModalityVendorPreset) => void;
    onCreateBlank: () => void;
    onBackToChannel?: () => void;
    onUpgrade: () => void;
}) {
    return (
        <div className="thin-scrollbar flex min-h-0 flex-1 flex-col overflow-y-auto overscroll-contain p-5">
            <div className="flex flex-wrap items-start justify-between gap-3 pb-4">
                <div className="min-w-0">
                    <h3 className="m-0 text-base font-semibold">
                        选择{modalityMeta.label}厂商预设
                    </h3>
                    <p className="m-0 mt-1 text-xs leading-5 text-(--channel-secondary)">
                        {modalityMeta.description}
                    </p>
                </div>

                <div className="flex shrink-0 items-center gap-2">
                    {hasExistingChannels && onBackToChannel ? (
                        <Button type="button" variant="ghost" size="xs" onClick={onBackToChannel}>
                            返回已配渠道
                        </Button>
                    ) : null}
                    <Button type="button" variant="outline" size="xs" onClick={onCreateBlank}>
                        {unlocked ? (
                            <Plus aria-hidden className="size-3.5" />
                        ) : (
                            <Lock aria-hidden className="size-3" />
                        )}
                        <span>自定义空白渠道</span>
                    </Button>
                </div>
            </div>

            {!unlocked ? (
                <div className="mb-4 flex flex-wrap items-center justify-between gap-3 rounded-xl border border-(--channel-line) bg-foreground/[0.025] px-4 py-3 text-xs">
                    <span className="text-(--channel-secondary)">
                        当前「{modalityMeta.label}」已提供官方云端算力托管；升级 Pro 或永久授权版即可解锁该模态 0 积分本地自有密钥直连。
                    </span>
                    <Button type="button" size="xs" onClick={onUpgrade}>
                        <span>查看会员方案</span>
                        <ArrowUpRight aria-hidden className="size-3.5" />
                    </Button>
                </div>
            ) : null}

            <div className="grid content-start gap-3 sm:grid-cols-2">
                {presets.map((preset) => (
                    <div
                        key={preset.id}
                        className="flex min-w-0 flex-col justify-between gap-3 rounded-xl border border-(--channel-line) p-4 transition-colors hover:bg-(--settings-hover)"
                    >
                        <div className="min-w-0 space-y-1.5">
                            <div className="flex items-center justify-between gap-2">
                                <div className="flex min-w-0 items-center gap-2">
                                    <ModelIcon
                                        model={`${preset.vendorName} ${preset.recommendedModels[0] ?? ""}`}
                                        className="size-[18px] shrink-0"
                                    />
                                    <span className="truncate text-sm font-semibold" title={preset.vendorName}>
                                        {preset.vendorName}
                                    </span>
                                </div>
                                <span className="shrink-0 rounded-md bg-foreground/[0.06] px-1.5 py-0.5 font-mono text-[11px] text-(--channel-secondary)">
                                    {preset.protocolLabel}
                                </span>
                            </div>

                            <div className="truncate font-mono text-xs text-(--channel-tertiary)" title={preset.baseUrl}>
                                {preset.baseUrl}
                            </div>

                            <p className="m-0 text-xs leading-5 text-(--channel-secondary)">
                                {preset.setupNotes}
                            </p>
                        </div>

                        <div className="flex items-center justify-between gap-2 pt-1">
                            {preset.consoleUrl ? (
                                <a
                                    href={preset.consoleUrl}
                                    target="_blank"
                                    rel="noopener noreferrer"
                                    className="inline-flex items-center gap-1 text-xs text-(--channel-secondary) no-underline transition-colors hover:text-foreground hover:underline"
                                >
                                    <span>获取密钥</span>
                                    <ExternalLink aria-hidden className="size-3" />
                                </a>
                            ) : (
                                <span className="truncate font-mono text-[11px] text-(--channel-tertiary)">
                                    默认预置：{preset.recommendedModels.join(", ")}
                                </span>
                            )}

                            <Button type="button" size="xs" className="shrink-0" onClick={() => onPick(preset)}>
                                {unlocked ? "使用此预设" : "升级解锁"}
                            </Button>
                        </div>
                    </div>
                ))}
            </div>
        </div>
    );
}

function OfficialCloudChannelPanel({
    models,
    discountRate,
    availableYuan,
    billingDisplay,
    refreshing,
    onRefresh,
    onUpgrade,
    onRecharge,
}: {
    models: OfficialCatalogModel[];
    discountRate: string;
    availableYuan: string;
    billingDisplay: HaloBillingDisplayCfg;
    refreshing: boolean;
    onRefresh: () => void;
    onUpgrade: () => void;
    onRecharge: () => void;
}) {
    const [activeCategory, setActiveCategory] = useState<OfficialCategoryKey>("all");
    const [keyword, setKeyword] = useState("");

    const rawRate = toDec(discountRate, "1.00");
    const rateDec = rawRate.gt(0) && rawRate.lte(1) ? rawRate : new Decimal("1.00");
    const hasDiscount = rateDec.lt(1);
    const discountText = hasDiscount
        ? `会员享 ${rateDec.mul(10).toDecimalPlaces(1).toString().replace(/\.0$/, "")} 折算力优惠`
        : "标准算力费率";

    const formattedBalance = formatOfficialUnitVal(toDec(availableYuan, "0"), billingDisplay, true);
    const readyCount = models.filter((m) => !m.locked_by_tier && m.has_live_channel !== false).length;

    const categoryTabs = useMemo(() => {
        const counts = new Map<Exclude<OfficialCategoryKey, "all">, number>();
        for (const item of models) {
            const cat = normalizeOfficialCategory(item.media_type);
            counts.set(cat, (counts.get(cat) ?? 0) + 1);
        }
        const dynamicTabs = OFFICIAL_CATEGORY_ORDER.filter((c) => (counts.get(c.key) ?? 0) > 0).map((c) => ({
            key: c.key as OfficialCategoryKey,
            label: c.label,
            count: counts.get(c.key) ?? 0,
        }));
        return [{ key: "all" as OfficialCategoryKey, label: "全部", count: models.length }, ...dynamicTabs];
    }, [models]);

    const effectiveCategory = categoryTabs.some((t) => t.key === activeCategory) ? activeCategory : "all";

    const filteredModels = useMemo(() => {
        const kw = keyword.trim().toLowerCase();
        return models.filter((m) => {
            if (effectiveCategory !== "all" && normalizeOfficialCategory(m.media_type) !== effectiveCategory) {
                return false;
            }
            if (!kw) return true;
            return m.display_name.toLowerCase().includes(kw) || m.model_key.toLowerCase().includes(kw);
        });
    }, [effectiveCategory, keyword, models]);

    const copyText = async (value: string, label: string) => {
        try {
            await navigator.clipboard.writeText(value);
            toast.success(`${label}已复制`, { ...workbenchMessageOptions.success, id: "official-copy" });
        } catch {
            toast.info(value);
        }
    };

    return (
        <div className="thin-scrollbar min-h-0 flex-1 overflow-y-auto overscroll-contain p-5 sm:p-6">
            <section className="rounded-2xl border border-(--channel-line) p-5">
                <div className="flex flex-wrap items-start justify-between gap-4">
                    <div className="min-w-0">
                        <div className="flex flex-wrap items-center gap-2.5">
                            <ShieldCheck aria-hidden className="size-[18px] shrink-0 text-emerald-500" />
                            <h3 className="m-0 text-base font-semibold">哈喽官方云端</h3>
                            <span className="inline-flex items-center gap-1.5 rounded-full bg-emerald-500/10 px-2.5 py-0.5 text-xs font-medium text-emerald-600 dark:text-emerald-400">
                                <span className="size-1.5 rounded-full bg-emerald-500" aria-hidden="true" />
                                在线托管 · 免配置
                            </span>
                        </div>
                        <p className="m-0 mt-1.5 text-xs leading-5 text-(--channel-secondary)">
                            云端统一托管多模态接口密钥、安全网关与智能负载均衡，登录后直接在画布、对话与创作工坊调用
                        </p>
                    </div>

                    <div className="flex shrink-0 items-center gap-2">
                        <Button
                            type="button"
                            variant="outline"
                            size="xs"
                            disabled={refreshing}
                            onClick={onRefresh}
                        >
                            <RefreshCw className={`size-3.5 ${refreshing ? "animate-spin" : ""}`} />
                            <span>刷新目录</span>
                        </Button>
                        <Button type="button" size="xs" onClick={onRecharge}>
                            <Zap className="size-3.5" />
                            <span>算力充值</span>
                        </Button>
                    </div>
                </div>

                <div className="mt-4 grid gap-3 rounded-xl bg-foreground/[0.03] p-3.5 sm:grid-cols-3">
                    <div className="min-w-0">
                        <div className="text-xs text-(--channel-tertiary)">已就绪模型</div>
                        <div className="mt-1 text-xs font-medium tabular-nums text-foreground">
                            {`${readyCount} / ${models.length} 款可用`}
                        </div>
                    </div>

                    <div className="min-w-0 sm:border-l sm:border-(--channel-line) sm:pl-3.5">
                        <div className="text-xs text-(--channel-tertiary)">当前算力费率</div>
                        <div className="mt-1 flex flex-wrap items-center gap-2 text-xs font-medium">
                            <span>{discountText}</span>
                            {!hasDiscount ? (
                                <button
                                    type="button"
                                    onClick={onUpgrade}
                                    className="inline-flex cursor-pointer items-center gap-0.5 text-xs font-normal text-(--channel-secondary) transition-colors hover:text-foreground"
                                >
                                    <span>升级享折扣</span>
                                    <ArrowUpRight className="size-3" />
                                </button>
                            ) : null}
                        </div>
                    </div>

                    <div className="min-w-0 sm:border-l sm:border-(--channel-line) sm:pl-3.5">
                        <div className="text-xs text-(--channel-tertiary)">当前可用算力</div>
                        <div className="mt-1 text-xs font-semibold tabular-nums text-foreground">
                            {formattedBalance}
                        </div>
                    </div>
                </div>
            </section>

            <section className="mt-5">
                <div className="mb-3.5 flex flex-wrap items-center justify-between gap-3">
                    <div className="flex flex-wrap items-center gap-1.5" role="tablist" aria-label="官方模型分类">
                        {categoryTabs.map((tab) => {
                            const active = effectiveCategory === tab.key;
                            return (
                                <button
                                    key={tab.key}
                                    type="button"
                                    role="tab"
                                    aria-selected={active}
                                    onClick={() => setActiveCategory(tab.key)}
                                    className={`inline-flex h-7 cursor-pointer items-center gap-1.5 rounded-lg px-2.5 text-xs transition-colors ${
                                        active
                                            ? "bg-foreground font-medium text-background"
                                            : "bg-foreground/[0.04] text-(--channel-secondary) hover:bg-foreground/[0.08] hover:text-foreground"
                                    }`}
                                >
                                    <span>{tab.label}</span>
                                    <span className={`tabular-nums ${active ? "opacity-80" : "opacity-60"}`}>
                                        {tab.count}
                                    </span>
                                </button>
                            );
                        })}
                    </div>

                    {models.length > 4 ? (
                        <div className="settings-network-field flex h-8 w-full max-w-52 items-center gap-1.5 px-2.5">
                            <Search aria-hidden className="size-3.5 shrink-0 text-(--channel-tertiary)" />
                            <input
                                type="search"
                                value={keyword}
                                onChange={(e) => setKeyword(e.target.value)}
                                placeholder="搜索官方模型…"
                                aria-label="搜索官方模型"
                                className="h-full min-w-0 flex-1 bg-transparent text-xs text-foreground placeholder:text-(--channel-tertiary) focus:outline-none"
                            />
                        </div>
                    ) : null}
                </div>

                {filteredModels.length > 0 ? (
                    <div className="grid gap-3 sm:grid-cols-2">
                        {filteredModels.map((item) => {
                            const priceLabel = formatChannelModelPrice(
                                item.pricing_rule,
                                rateDec,
                                hasDiscount,
                                billingDisplay,
                            );

                            return (
                                <div
                                    key={item.model_key}
                                    className="flex flex-col justify-between rounded-xl border border-(--channel-line) px-4 py-3.5 transition-colors hover:bg-foreground/[0.015]"
                                >
                                    <div className="flex items-center justify-between gap-3">
                                        <div className="flex min-w-0 items-center gap-2">
                                            <ModelIcon
                                                model={`${item.model_key} ${item.display_name}`}
                                                className="size-[18px]"
                                            />
                                            <span className="truncate text-sm font-medium" title={item.display_name}>
                                                {item.display_name}
                                            </span>
                                            <span className="shrink-0 rounded-md bg-foreground/[0.06] px-1.5 py-0.5 text-xs text-(--channel-secondary)">
                                                {mediaTypeLabel(item.media_type)}
                                            </span>
                                        </div>

                                        {item.locked_by_tier ? (
                                            <Button
                                                type="button"
                                                variant="outline"
                                                size="xs"
                                                className="shrink-0"
                                                onClick={onUpgrade}
                                            >
                                                <Lock className="size-3" />
                                                <span>升级解锁</span>
                                            </Button>
                                        ) : item.has_live_channel === false ? (
                                            <span
                                                className="inline-flex shrink-0 items-center gap-1 rounded-md bg-amber-500/10 px-2 py-0.5 text-xs font-medium text-amber-600 dark:text-amber-400"
                                                title="运营后台尚未为该模型绑定真实上游 API 密钥，你可先配置自有渠道直接调用"
                                            >
                                                <span>待配通道</span>
                                            </span>
                                        ) : (
                                            <span className="inline-flex shrink-0 items-center gap-1 text-xs font-medium text-emerald-600 dark:text-emerald-400">
                                                <Check className="size-3.5" />
                                                <span>已就绪</span>
                                            </span>
                                        )}
                                    </div>

                                    <div className="mt-2.5 flex items-center justify-between gap-3 text-xs">
                                        <button
                                            type="button"
                                            title={`点击复制模型标识：${item.model_key}`}
                                            onClick={() => void copyText(item.model_key, `模型标识 ${item.model_key} `)}
                                            className="inline-flex min-w-0 cursor-pointer items-center gap-1 truncate font-mono text-(--channel-tertiary) transition-colors hover:text-foreground"
                                        >
                                            <span className="truncate">{item.model_key}</span>
                                        </button>
                                        <span className="shrink-0 font-medium tabular-nums text-(--channel-secondary)">
                                            {priceLabel}
                                        </span>
                                    </div>
                                </div>
                            );
                        })}
                    </div>
                ) : (
                    <div className="rounded-xl border border-dashed border-(--channel-line) py-10 text-center text-xs text-(--channel-secondary)">
                        {models.length === 0 ? "云端暂未上架官方模型" : "没有匹配的官方模型，请调整筛选条件"}
                    </div>
                )}
            </section>
        </div>
    );
}

function RemoveNavigationItem({
    title,
    label,
    question,
    compact = false,
    onConfirm,
}: {
    title: string;
    label: string;
    question: string;
    compact?: boolean;
    onConfirm: () => void;
}) {
    return (
        <ChannelRemoveConfirmation question={question} onConfirm={onConfirm}>
            <Button
                type="button"
                variant="ghost"
                size="xs"
                title={title}
                aria-label={label}
                className={compact ? `${styles.channelDelete} w-6 px-0!` : styles.channelDelete}
            >
                <Trash2 aria-hidden className={compact ? "size-3" : "size-3.5"} />
            </Button>
        </ChannelRemoveConfirmation>
    );
}
