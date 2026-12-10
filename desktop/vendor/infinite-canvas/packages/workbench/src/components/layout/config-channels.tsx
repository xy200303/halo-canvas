import { useCallback, useEffect, useMemo, useState } from "react";
import Decimal from "decimal.js";
import {
    ArrowUpRight,
    Check,
    Lock,
    Plus,
    RefreshCw,
    Search,
    ShieldCheck,
    Sparkles,
    Trash2,
    Zap,
} from "lucide-react";
import { toast } from "sonner";
import { Button } from "@infinite-canvas/plugin-sdk/ui/button";
import { Input } from "@infinite-canvas/plugin-sdk/ui/input";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@infinite-canvas/plugin-sdk/ui/select";
import type { ChannelModel, ModelChannel } from "@infinite-canvas/shared/channels";
import { ModelIcon } from "@workbench/components/model-icon";
import {
    createModelChannel,
    createModelGroup,
    normalizeChannelModels,
    updateChannels,
    useConfigStore,
} from "@workbench/stores/use-config-store";
import { workbenchMessageOptions } from "@workbench/components/ui/sonner";
import { ChannelEditorPanel } from "./channel-editor-panel";
import { ChannelRemoveConfirmation } from "./channel-remove-confirmation";
import styles from "./app-config-modal.module.css";
import "./config-network.css";

const OFFICIAL_CHANNEL_ID = "halo-official";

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

interface HaloByokPreset {
    id: string;
    name: string;
    tag: string;
    baseUrl: string;
    description: string;
    seedModels: ChannelModel[];
}

const HALO_BYOK_PRESETS: readonly HaloByokPreset[] = [
    {
        id: "muse-pool",
        name: "Muse 自建流量池",
        tag: "本地直连",
        baseUrl: "http://127.0.0.1:8787/v1",
        description: "接入本地或私有部署的 muse2api / museAPI-video 多账号池",
        seedModels: [
            { name: "muse-image-v2", capability: "image", scriptId: "openai-image" },
            { name: "muse-video-10s", capability: "video", scriptId: "openai-video" },
        ],
    },
    {
        id: "volc-seedance",
        name: "火山方舟 Seedance",
        tag: "影视首尾帧",
        baseUrl: "https://ark.cn-beijing.volces.com/api/v3",
        description: "接入自有字节火山方舟 API Key，调用即梦 Seedance 视频与 Seedream 生图",
        seedModels: [
            { name: "doubao-seedance-1-5-pro-251215", capability: "video", scriptId: "seedance-video" },
            { name: "doubao-seedream-3-0-t2i-250415", capability: "image", scriptId: "openai-image" },
        ],
    },
    {
        id: "kling-ai",
        name: "可灵商业接口 Kling",
        tag: "动态镜头",
        baseUrl: "https://api.klingai.com/v1",
        description: "接入自有可灵商业 API Key，支持文生视频、图生视频与尾帧续接",
        seedModels: [{ name: "kling-v2-5-turbo", capability: "video", scriptId: "kling-video" }],
    },
    {
        id: "vidu-ai",
        name: "生数科技 Vidu",
        tag: "多主体参考",
        baseUrl: "https://api.vidu.cn/ent/v2",
        description: "支持人物、场景与道具多参考图一致性的 Vidu Q1 / Q2 视频接口",
        seedModels: [{ name: "viduq1", capability: "video", scriptId: "vidu-video" }],
    },
    {
        id: "minimax-hailuo",
        name: "海螺 MiniMax",
        tag: "视频与配音",
        baseUrl: "https://api.minimax.chat/v1",
        description: "接入海螺 Hailuo 视频生成与 Speech 高表现力口播配音接口",
        seedModels: [
            { name: "MiniMax-Hailuo-02", capability: "video", scriptId: "hailuo-video" },
            { name: "speech-02-hd", capability: "audio", scriptId: "voice-clone-speech" },
        ],
    },
    {
        id: "qwen3-tts-local",
        name: "千问 CosyVoice / Qwen3-TTS",
        tag: "声音复刻",
        baseUrl: "http://127.0.0.1:18613/v1",
        description: "接入本机或自建 Qwen3-TTS / CosyVoice / GPT-SoVITS 服务，支持参考录音复刻",
        seedModels: [{ name: "qwen3-tts", capability: "audio", scriptId: "voice-clone-speech" }],
    },
    {
        id: "openai-fish-speech",
        name: "OpenAI Speech / Fish Audio",
        tag: "在线配音",
        baseUrl: "https://api.openai.com/v1",
        description: "接入 OpenAI TTS、Fish Audio 或兼容 /v1/audio/speech 协议的配音服务",
        seedModels: [{ name: "gpt-4o-mini-tts", capability: "audio", scriptId: "voice-clone-speech" }],
    },
    {
        id: "ali-wan",
        name: "阿里百炼 · 通义万相",
        tag: "DashScope",
        baseUrl: "https://dashscope.aliyuncs.com/api/v1",
        description: "接入阿里云百炼 DashScope API Key，调用通义万相视频与图像模型",
        seedModels: [{ name: "wan2.1-t2v-turbo", capability: "video", scriptId: "wan-video" }],
    },
    {
        id: "openai-flux",
        name: "OpenAI / Flux 兼容网关",
        tag: "通用协议",
        baseUrl: "https://api.openai.com/v1",
        description: "接入兼容 OpenAI Images / Chat / Speech 协议的自有网关或官方密钥",
        seedModels: [
            { name: "gpt-image-1", capability: "image", scriptId: "openai-image" },
            { name: "gpt-4.1", capability: "text", scriptId: "openai-chat-text" },
        ],
    },
    {
        id: "deepseek-ollama",
        name: "DeepSeek / 本地 Ollama",
        tag: "分镜编剧",
        baseUrl: "https://api.deepseek.com/v1",
        description: "接入 DeepSeek 官方接口或本机 http://127.0.0.1:11434/v1 Ollama 模型",
        seedModels: [{ name: "deepseek-chat", capability: "text", scriptId: "openai-chat-text" }],
    },
];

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

function mediaTypeToCapability(mediaType: string): "video" | "image" | "audio" | "text" | null {
    if (mediaType === "video" || mediaType === "image" || mediaType === "text") return mediaType;
    if (mediaType === "audio" || mediaType === "tts" || mediaType === "music" || mediaType === "asr") return "audio";
    return null;
}

export function ConfigChannels({ signal }: { signal: AbortSignal }) {
    const config = useConfigStore((state) => state.config);
    const requestedSelection = useConfigStore((state) => state.configSelection);
    const channels = config.channels;
    const officialChannel = channels.find((channel) => channel.id === OFFICIAL_CHANNEL_ID) ?? null;
    const customChannels = channels.filter((channel) => channel.id !== OFFICIAL_CHANNEL_ID);
    const selectedChannel = channels.find((channel) => channel.id === requestedSelection.channelId) ?? channels[0];
    const isOfficialSelected = selectedChannel?.id === OFFICIAL_CHANNEL_ID;
    const groupId =
        selectedChannel?.groups.find((group) => group.id === requestedSelection.groupId)?.id ??
        selectedChannel?.groups[0]?.id;
    const newChannel = Boolean(
        selectedChannel &&
            !isOfficialSelected &&
            !selectedChannel.groups.some((group) => group.models.length),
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

    const coveredOfficialCaps = new Set(
        haloState.officialModels
            .filter((m) => !m.locked_by_tier)
            .map((m) => mediaTypeToCapability(m.media_type))
            .filter((cap): cap is "video" | "image" | "audio" | "text" => cap !== null),
    );
    const missingOfficialCaps = (["video", "image", "audio", "text"] as const).filter(
        (cap) => !coveredOfficialCaps.has(cap),
    );
    const canConfigureByok =
        haloState.byokEnabled || !haloState.officialChannelActive || missingOfficialCaps.length > 0;

    const openCommercialTab = (tab: "plans" | "packs") => {
        window.dispatchEvent(new CustomEvent("halocanvas:open-commercial", { detail: tab }));
    };

    const saveChannels = (next: ModelChannel[]) => {
        if (signal.aborted) return;
        void updateChannels(next).catch((err) => {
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

    const updateChannel = (channel: ModelChannel) => {
        if (channel.id === OFFICIAL_CHANNEL_ID) return;
        const next = {
            ...channel,
            groups: channel.groups.map((group) => ({ ...group, models: normalizeChannelModels(group.models) })),
        };
        saveChannels(
            useConfigStore.getState().config.channels.map((item) => (item.id === channel.id ? next : item)),
        );
    };

    const addChannel = () => {
        if (!canConfigureByok) {
            toast.info("升级 Pro 或永久授权版即可解锁本地自有渠道直连", workbenchMessageOptions.warning);
            openCommercialTab("plans");
            return;
        }
        const customCount = channels.filter((c) => c.id !== OFFICIAL_CHANNEL_ID).length;
        const channel = createModelChannel({ name: `自有渠道 ${customCount + 1}` });
        saveChannels([...channels, channel]);
        useConfigStore.setState({
            configSelection: { tab: "builtin:channels", channelId: channel.id, groupId: channel.groups[0]?.id },
        });
    };

    const applyPreset = (preset: HaloByokPreset) => {
        if (!selectedChannel || selectedChannel.id === OFFICIAL_CHANNEL_ID) return;
        const current =
            useConfigStore.getState().config.channels.find((channel) => channel.id === selectedChannel.id) ??
            selectedChannel;
        const existingGroup = current.groups[0];
        const seededGroup = existingGroup
            ? { ...existingGroup, models: normalizeChannelModels(preset.seedModels) }
            : createModelGroup({ name: "默认密钥组", models: preset.seedModels });
        const nextGroups = current.groups.length
            ? [seededGroup, ...current.groups.slice(1)]
            : [seededGroup];
        updateChannel({
            ...current,
            name: preset.name,
            baseUrl: preset.baseUrl,
            groups: nextGroups,
        });
        useConfigStore.setState({
            configSelection: { tab: "builtin:channels", channelId: current.id, groupId: seededGroup.id },
        });
        toast.success(`已套用「${preset.name}」预设，填写 API Key 后即可直连调用`, {
            ...workbenchMessageOptions.success,
            id: "channel-preset",
        });
    };

    const addGroup = (channel: ModelChannel) => {
        if (channel.id === OFFICIAL_CHANNEL_ID) return;
        const group = createModelGroup({ name: `分组 ${channel.groups.length + 1}` });
        updateChannel({ ...channel, groups: [...channel.groups, group] });
        useConfigStore.setState({
            configSelection: { tab: "builtin:channels", channelId: channel.id, groupId: group.id },
        });
    };

    const deleteChannel = (id: string) => {
        if (id === OFFICIAL_CHANNEL_ID) return;
        if (channels.length <= 1 && channels.some((channel) => channel.id === id)) {
            toast.warning("至少保留一个可用渠道", workbenchMessageOptions.warning);
            return;
        }
        saveChannels(channels.filter((channel) => channel.id !== id));
        if (selectedChannel?.id === id) {
            useConfigStore.setState({ configSelection: { tab: "builtin:channels" } });
        }
    };

    const deleteGroup = (channel: ModelChannel, id: string) => {
        if (channel.id === OFFICIAL_CHANNEL_ID) return;
        const groups = channel.groups.filter((group) => group.id !== id);
        updateChannel({ ...channel, groups });
        if (selectedChannel?.id === channel.id && groupId === id) {
            useConfigStore.setState({
                configSelection: { tab: "builtin:channels", channelId: channel.id, groupId: groups[0]?.id },
            });
        }
    };

    const chooseChannel = (id: string) =>
        useConfigStore.setState({
            configSelection: {
                tab: "builtin:channels",
                channelId: id,
                groupId: channels.find((channel) => channel.id === id)?.groups[0]?.id,
            },
        });
    const chooseGroup = (id: string) =>
        useConfigStore.setState({
            configSelection: { tab: "builtin:channels", channelId: selectedChannel!.id, groupId: id },
        });

    return (
        <div className={`${styles.channels} flex min-h-0 flex-1 flex-col`}>
            {/* Compact Mobile/Narrow Channel Selector */}
            <div
                data-channel-navigation
                className="settings-network generation-workspace-controls shrink-0 border-b border-(--channel-line) p-3 lg:hidden"
            >
                <div className="mb-2 flex items-center justify-between text-xs">
                    <span>模型渠道</span>
                    <Button
                        type="button"
                        variant="ghost"
                        size="xs"
                        aria-label="新增自有渠道"
                        className="gap-1 px-2"
                        onClick={addChannel}
                    >
                        {canConfigureByok ? <Plus aria-hidden className="size-3.5" /> : <Lock aria-hidden className="size-3" />}
                        <span>新增自有渠道</span>
                    </Button>
                </div>
                <div className="flex items-center gap-2">
                    <Select value={selectedChannel?.id} onValueChange={chooseChannel}>
                        <SelectTrigger aria-label="选择渠道" className={styles.channelSelect}>
                            <SelectValue placeholder="选择渠道" />
                        </SelectTrigger>
                        <SelectContent>
                            {channels.map((channel) => (
                                <SelectItem key={channel.id} value={channel.id}>
                                    {channel.name}
                                </SelectItem>
                            ))}
                        </SelectContent>
                    </Select>
                    {selectedChannel && !isOfficialSelected ? (
                        <RemoveNavigationItem
                            key={selectedChannel.id}
                            title="删除渠道"
                            label={`删除渠道 ${selectedChannel.name}`}
                            question={`删除渠道「${selectedChannel.name}」及全部分组？`}
                            onConfirm={() => deleteChannel(selectedChannel.id)}
                        />
                    ) : null}
                </div>
            </div>

            <div className="flex min-h-0 flex-1">
                {/* Desktop Channel List Column — Strictly Separated: 1. 官方托管 / 2. 自有渠道 */}
                <div
                    data-channel-navigation
                    className="settings-network generation-workspace-controls hidden w-54 shrink-0 flex-col border-r border-(--channel-line) lg:flex"
                >
                    <div className="thin-scrollbar flex min-h-0 flex-1 flex-col gap-5 overflow-y-auto overscroll-contain px-2.5 py-4">
                        {officialChannel ? (
                            <section aria-label="官方托管渠道">
                                <div className="mb-1.5 flex items-center justify-between px-2 text-xs font-medium text-(--channel-secondary)">
                                    <span>官方托管</span>
                                </div>
                                <div
                                    className={styles.channelOption}
                                    data-active={selectedChannel?.id === officialChannel.id}
                                >
                                    <button
                                        type="button"
                                        className={`${styles.channelName} flex cursor-pointer items-center gap-2 py-2 text-left text-sm font-medium`}
                                        aria-current={selectedChannel?.id === officialChannel.id}
                                        title={officialChannel.name}
                                        onClick={() => chooseChannel(officialChannel.id)}
                                    >
                                        <span className="size-2 shrink-0 rounded-full bg-emerald-500" aria-hidden="true" />
                                        <span className="truncate">{officialChannel.name}</span>
                                        <span className="ml-auto shrink-0 rounded bg-foreground/[0.08] px-1.5 py-0.5 text-xs font-normal tabular-nums text-(--channel-secondary)">
                                            {haloState.officialModels.length || officialChannel.groups[0]?.models.length || "官方"}
                                        </span>
                                    </button>
                                </div>
                            </section>
                        ) : null}

                        <section aria-label="自有渠道" className="flex min-h-0 flex-1 flex-col">
                            <div className="mb-1.5 flex items-center justify-between px-2">
                                <span className="text-xs font-medium text-(--channel-secondary)">自有渠道</span>
                                <Button
                                    type="button"
                                    variant="ghost"
                                    size="xs"
                                    className="h-6 gap-1 px-1.5 text-xs"
                                    aria-label="新增自有渠道"
                                    title={canConfigureByok ? "新增自有渠道" : "升级会员解锁自有渠道"}
                                    onClick={addChannel}
                                >
                                    {canConfigureByok ? (
                                        <Plus aria-hidden className="size-3.5" />
                                    ) : (
                                        <Lock aria-hidden className="size-3" />
                                    )}
                                    <span>新增</span>
                                </Button>
                            </div>

                            {customChannels.length > 0 ? (
                                <div className="flex flex-col gap-1">
                                    {customChannels.map((channel) => (
                                        <div
                                            key={channel.id}
                                            className={styles.channelOption}
                                            data-active={selectedChannel?.id === channel.id}
                                        >
                                            <button
                                                type="button"
                                                className={`${styles.channelName} flex cursor-pointer items-center gap-2 py-2 text-left text-sm font-medium`}
                                                aria-current={selectedChannel?.id === channel.id}
                                                title={channel.name}
                                                onClick={() => chooseChannel(channel.id)}
                                            >
                                                <ModelIcon
                                                    model={`${channel.name} ${channel.groups[0]?.models[0]?.name ?? ""}`}
                                                    className="size-3.5"
                                                />
                                                <span className="truncate">{channel.name}</span>
                                            </button>
                                            <RemoveNavigationItem
                                                compact
                                                title="删除渠道"
                                                label={`删除渠道 ${channel.name}`}
                                                question={`删除渠道「${channel.name}」及全部分组？`}
                                                onConfirm={() => deleteChannel(channel.id)}
                                            />
                                        </div>
                                    ))}
                                </div>
                            ) : (
                                <button
                                    type="button"
                                    onClick={addChannel}
                                    className="mt-1 flex cursor-pointer items-center justify-center gap-1.5 rounded-xl border border-dashed border-(--channel-line) px-3 py-3 text-xs text-(--channel-secondary) transition-colors hover:bg-(--settings-hover) hover:text-foreground"
                                >
                                    {canConfigureByok ? (
                                        <>
                                            <Plus aria-hidden className="size-3.5" />
                                            <span>接入自有 API Key</span>
                                        </>
                                    ) : (
                                        <>
                                            <Lock aria-hidden className="size-3" />
                                            <span>升级解锁自有渠道</span>
                                        </>
                                    )}
                                </button>
                            )}
                        </section>
                    </div>
                </div>

                {/* Right Channel Detail Workspace */}
                <div className="flex min-h-0 min-w-0 flex-1 flex-col">
                    {isOfficialSelected ? (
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
                            {selectedChannel ? (
                                <div className="settings-network generation-workspace-controls shrink-0 border-b border-(--channel-line) p-4">
                                    <div className="grid gap-3 sm:grid-cols-[minmax(0,1fr)_minmax(0,2fr)]">
                                        <label className="grid min-w-0 gap-1.5 text-xs font-medium">
                                            渠道名称
                                            <Input
                                                className="settings-network-field text-sm! font-normal!"
                                                value={selectedChannel.name}
                                                onChange={(event) =>
                                                    updateChannel({ ...selectedChannel, name: event.target.value })
                                                }
                                            />
                                        </label>
                                        <label className="grid min-w-0 gap-1.5 text-xs font-medium">
                                            服务地址
                                            <Input
                                                className="settings-network-field text-sm! font-normal!"
                                                value={selectedChannel.baseUrl}
                                                onChange={(event) =>
                                                    updateChannel({ ...selectedChannel, baseUrl: event.target.value })
                                                }
                                                placeholder="https://api.example.com/v1"
                                            />
                                        </label>
                                    </div>
                                </div>
                            ) : null}

                            {!newChannel ? (
                                <div
                                    data-channel-navigation
                                    className="settings-network generation-workspace-controls shrink-0 border-b border-(--channel-line) p-3 lg:hidden"
                                >
                                    <div className="mb-2 flex items-center justify-between text-xs">
                                        <span>Key 分组</span>
                                        <Button
                                            type="button"
                                            variant="ghost"
                                            size="xs"
                                            className="w-6 px-0!"
                                            aria-label="新增分组"
                                            disabled={!selectedChannel}
                                            onClick={() => addGroup(selectedChannel!)}
                                        >
                                            <Plus aria-hidden className="size-3.5" />
                                        </Button>
                                    </div>
                                    <div className="flex items-center gap-2">
                                        <Select
                                            value={groupId}
                                            onValueChange={chooseGroup}
                                            disabled={!selectedChannel}
                                        >
                                            <SelectTrigger aria-label="选择 Key 分组" className={styles.channelSelect}>
                                                <SelectValue placeholder="选择分组" />
                                            </SelectTrigger>
                                            <SelectContent>
                                                {(selectedChannel?.groups ?? []).map((group) => (
                                                    <SelectItem key={group.id} value={group.id}>
                                                        {group.name}
                                                    </SelectItem>
                                                ))}
                                            </SelectContent>
                                        </Select>
                                        {selectedChannel && groupId ? (
                                            <RemoveNavigationItem
                                                key={groupId}
                                                title="删除分组"
                                                label="删除当前分组"
                                                question="删除此分组及其中的模型？"
                                                onConfirm={() => deleteGroup(selectedChannel, groupId)}
                                            />
                                        ) : null}
                                    </div>
                                </div>
                            ) : null}

                            <div className="flex min-h-0 flex-1">
                                {!newChannel ? (
                                    <div
                                        data-channel-navigation
                                        className="settings-network generation-workspace-controls hidden w-40 shrink-0 flex-col border-r border-(--channel-line) lg:flex"
                                    >
                                        <div className="flex h-14 shrink-0 items-center justify-between px-4">
                                            <h2 className="m-0 text-sm font-semibold">Key 分组</h2>
                                            <Button
                                                type="button"
                                                variant="ghost"
                                                size="xs"
                                                className="w-6 px-0!"
                                                aria-label="新增分组"
                                                title="新增分组"
                                                disabled={!selectedChannel}
                                                onClick={() => addGroup(selectedChannel!)}
                                            >
                                                <Plus aria-hidden className="size-4" />
                                            </Button>
                                        </div>
                                        <div className="flex min-h-0 flex-1 flex-col gap-2 overflow-y-auto overscroll-contain px-2 pb-3">
                                            {selectedChannel ? (
                                                <>
                                                    {selectedChannel.groups.map((group) => (
                                                        <div
                                                            key={group.id}
                                                            className={styles.channelOption}
                                                            data-active={groupId === group.id}
                                                        >
                                                            <button
                                                                type="button"
                                                                className={`${styles.channelName} cursor-pointer py-2 text-left text-sm`}
                                                                aria-current={groupId === group.id}
                                                                title={group.name}
                                                                onClick={() => chooseGroup(group.id)}
                                                            >
                                                                {group.name}
                                                            </button>
                                                            <RemoveNavigationItem
                                                                compact
                                                                title="删除分组"
                                                                label={`删除分组 ${group.name}`}
                                                                question={`删除分组「${group.name}」及其中的模型？`}
                                                                onConfirm={() => deleteGroup(selectedChannel, group.id)}
                                                            />
                                                        </div>
                                                    ))}
                                                    {!selectedChannel.groups.length ? (
                                                        <p className="px-2 text-xs text-muted-foreground">
                                                            点击 + 新增分组
                                                        </p>
                                                    ) : null}
                                                </>
                                            ) : (
                                                <p className="px-2 text-xs text-muted-foreground">请先选择渠道</p>
                                            )}
                                        </div>
                                    </div>
                                ) : null}

                                <div className="min-h-0 min-w-0 flex-1">
                                    {selectedChannel ? (
                                        <ChannelEditorPanel
                                            key={`${selectedChannel.id}:${groupId ?? ""}`}
                                            channel={selectedChannel}
                                            groupId={groupId}
                                            onChange={updateChannel}
                                            newChannel={newChannel}
                                            sponsors={
                                                newChannel ? <HaloByokPresetPicker onPick={applyPreset} /> : undefined
                                            }
                                        />
                                    ) : (
                                        <div className="flex h-full flex-col">
                                            <h2 className="m-0 flex h-14 shrink-0 items-center border-b border-(--channel-line) px-4 text-sm font-semibold">
                                                模型渠道
                                            </h2>
                                            <div className="flex flex-1 flex-col items-center justify-center gap-3 px-6 text-center text-sm text-muted-foreground">
                                                <span>当前暂无可用模型渠道，可在左侧新增自有渠道开始使用</span>
                                                <Button type="button" size="sm" onClick={addChannel}>
                                                    <Plus className="size-4" />
                                                    新增自有渠道
                                                </Button>
                                            </div>
                                        </div>
                                    )}
                                </div>
                            </div>
                        </>
                    )}
                </div>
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
            {/* Official Cloud Gateway & Compute Summary — Zero BYOK Clutter */}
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

            {/* Official Models Catalog — Full 6-Category Support */}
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
                                                title="运营后台尚未为该模型绑定真实上游 API 密钥，你可先在左侧配置自有渠道直接调用"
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

function HaloByokPresetPicker({ onPick }: { onPick: (preset: HaloByokPreset) => void }) {
    return (
        <div className="flex min-h-0 flex-1 flex-col">
            <div className="flex min-w-0 shrink-0 flex-wrap items-center justify-between gap-2">
                <div className="flex items-center gap-2">
                    <Sparkles aria-hidden className="size-4 text-muted-foreground" />
                    <h2 className="m-0 shrink-0 text-sm font-semibold">快速套用自有渠道预设</h2>
                </div>
                <p className="m-0 text-xs text-(--channel-secondary)">
                    点选预设可自动填充接口地址、常用模型与调用协议，本地直连不消耗平台算力
                </p>
            </div>
            <div className="thin-scrollbar mt-4 grid min-h-0 flex-1 content-start gap-3 overflow-y-auto overscroll-contain pr-1 sm:grid-cols-2">
                {HALO_BYOK_PRESETS.map((preset) => (
                    <div
                        key={preset.id}
                        className="flex min-w-0 items-center justify-between gap-3 rounded-xl border border-(--channel-line) p-3.5 transition-colors hover:bg-(--settings-hover)"
                    >
                        <button
                            type="button"
                            onClick={() => onPick(preset)}
                            className="min-w-0 flex-1 cursor-pointer text-left"
                        >
                            <div className="flex items-center gap-2">
                                <ModelIcon
                                    model={`${preset.name} ${preset.seedModels[0]?.name ?? ""}`}
                                    className="size-[18px]"
                                />
                                <span className="truncate text-sm font-semibold">{preset.name}</span>
                                <span className="shrink-0 rounded-md bg-foreground/[0.07] px-1.5 py-0.5 text-xs text-(--channel-secondary)">
                                    {preset.tag}
                                </span>
                            </div>
                            <p className="m-0 mt-1.5 line-clamp-2 text-xs leading-5 text-(--channel-secondary)">
                                {preset.description}
                            </p>
                        </button>
                        <Button type="button" size="xs" className="shrink-0" onClick={() => onPick(preset)}>
                            套用预设
                        </Button>
                    </div>
                ))}
            </div>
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
