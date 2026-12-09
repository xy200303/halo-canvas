import type { ModelCapability } from "@infinite-canvas/shared/models";

const VIDEO_KEYWORDS = ["video", "sora", "veo", "kling", "hailuo", "seedance", "vidu", "runway", "luma", "pixverse", "gemini-omni", "即梦", "可灵", "海螺"];
const AUDIO_KEYWORDS = ["audio", "tts", "speech", "voice", "music", "sound", "suno", "lyria"];
const IMAGE_KEYWORDS = ["seedream", "gpt-image", "image", "dall-e", "dalle", "imagen", "flux", "sdxl", "stable-diffusion", "midjourney", "t2i", "i2i", "nano-banana", "nano_banana", "nano banana", "nanobanana"];

/**
 * 按名称预选新增模型的用途，保存后的用途由用户选择决定。
 */
export function guessCapability(name: string): ModelCapability {
    const value = name.toLowerCase();
    if (VIDEO_KEYWORDS.some((keyword) => value.includes(keyword))) return "video";
    if (AUDIO_KEYWORDS.some((keyword) => value.includes(keyword))) return "audio";
    if (IMAGE_KEYWORDS.some((keyword) => value.includes(keyword))) return "image";
    if (/(?:^|[\/_-])wanx?\d/.test(value)) return "video";
    return "text";
}

/**
 * 新增模型或切换用途时，按名称和用途预选调用脚本。
 */
export function defaultCallScriptId(name: string, capability: ModelCapability) {
    if (capability === "image" && /gemini|nano[-_ ]?banana/i.test(name)) return "gemini-image";
    if (capability === "image" && /grok.*image/i.test(name)) return "grok-image";
    if (capability === "video" && /grok.*video/i.test(name)) return "grok-video-generations";
    if (capability === "audio") return "openai-chat-audio";
    return `openai-${capability}`;
}

/**
 * 为手动添加和拉取的模型生成初始配置。
 */
export function detectChannelModel(name: string) {
    const capability = guessCapability(name);
    return { name, capability, scriptId: defaultCallScriptId(name, capability) };
}

/**
 * 按模型名称识别品牌图标，未识别时由展示组件使用通用图标。
 */
export function resolveModelIcon(model: string) {
    const name = model.toLowerCase();
    if (name.includes("seedance") || name.includes("seedream") || name.includes("doubao") || name.includes("volc") || name.includes("豆包") || name.includes("即梦") || name.includes("火山")) {
        return "/icons/doubao.svg";
    }
    if (name.includes("kling") || name.includes("可灵")) return "/icons/kling.svg";
    if (name.includes("vidu") || name.includes("生数")) return "/icons/vidu.svg";
    if (name.includes("hailuo") || name.includes("海螺")) return "/icons/hailuo.svg";
    if (name.includes("minimax") || name.includes("speech-0")) return "/icons/minimax.svg";
    if (name.includes("wan") || name.includes("万相")) return "/icons/wan.png";
    if (name.includes("qwen") || name.includes("cosyvoice") || name.includes("sensevoice") || name.includes("paraformer") || name.includes("dashscope") || name.includes("千问") || name.includes("百炼")) {
        return "/icons/qwen.svg";
    }
    if (name.includes("flux") || name.includes("kontext") || name.includes("bfl")) return "/icons/flux.svg";
    if (name.includes("fish")) return "/icons/fishaudio.svg";
    if (name.includes("eleven")) return "/icons/elevenlabs.svg";
    if (name.includes("claude") || name.includes("anthropic")) return "/icons/claude.svg";
    if (name.includes("gemini") || name.includes("google") || name.includes("veo") || name.includes("imagen") || name.includes("lyria")) return "/icons/gemini.svg";
    if (name.includes("gpt") || name.includes("openai") || name.includes("sora") || name.includes("whisper") || /(?:^|[-_/])o[134](?:[-_]|$)/.test(name)) {
        return "/icons/openai.svg";
    }
    if (name.includes("grok")) return "/icons/grok.svg";
    if (name.includes("suno") || name.includes("udio")) return "/icons/suno.svg";
    if (name.includes("deepseek")) return "/icons/deepseek.svg";
    if (name.includes("glm") || name.includes("cogview") || name.includes("cogvideo") || name.includes("智谱")) return "/icons/glm.svg";
    return "";
}

/** 只有 currentColor / 纯黑单色图标在暗色下反色；带品牌色的图标保持原色。 */
const MONOCHROME_ICONS = new Set([
    "/icons/openai.svg",
    "/icons/grok.svg",
    "/icons/suno.svg",
    "/icons/flux.svg",
    "/icons/fishaudio.svg",
    "/icons/elevenlabs.svg",
]);

export function isMonochromeModelIcon(icon: string) {
    return MONOCHROME_ICONS.has(icon);
}
