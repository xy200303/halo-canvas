import { usePluginStore } from "@workbench/stores/use-plugin-store";
import type { ChannelModel, ModelChannel, ModelGroup, ModelListFormat } from "@infinite-canvas/shared/channels";
import type { CallScript, ModelCapability } from "@infinite-canvas/shared/models";
import { ModelExecutionError, modelErrorMessages } from "@infinite-canvas/shared/model-http";
import { StorageError } from "@infinite-canvas/shared/storage-data";
import { Button as SettingsButton } from "@infinite-canvas/plugin-sdk/ui/button";
import { Input as SettingsInput } from "@infinite-canvas/plugin-sdk/ui/input";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@infinite-canvas/plugin-sdk/ui/select";
import {
    Activity,
    Check,
    CircleAlert,
    CircleX,
    CodeXml,
    LoaderCircle,
    Plus,
    RefreshCw,
    Search,
    Sparkles,
    Trash2,
} from "lucide-react";
import { useEffect, useId, useMemo, useRef, useState } from "react";
import { toast } from "sonner";

import { ModelIcon } from "@workbench/components/model-icon";
import { workbenchMessageOptions } from "@workbench/components/ui/sonner";
import { defaultCallScriptId } from "@workbench/lib/model-utils";
import { channels } from "@workbench/services/channels/runtime";
import { channelWrites, createModelGroup, useConfigStore } from "@workbench/stores/use-config-store";
import { listCallScripts, useCallScriptStore } from "@workbench/stores/use-call-script-store";
import { ChannelRemoveConfirmation } from "./channel-remove-confirmation";
import { ModelCallSelectModal } from "./model-call-select-modal";
import { ModelSelectModal, type FetchedModelList } from "./model-select-modal";
import { SettingsPasswordInput } from "./settings-network-controls";
import styles from "./app-config-modal.module.css";

const MODALITY_LABELS: Record<ModelCapability, { label: string; shortLabel: string; modelPlaceholder: string; baseUrlPlaceholder: string }> = {
    text: {
        label: "文本模型",
        shortLabel: "文本",
        modelPlaceholder: "输入模型 ID（如 deepseek-chat、gpt-4.1 或推理接入点 ep-xxxx），回车添加",
        baseUrlPlaceholder: "https://api.deepseek.com/v1",
    },
    image: {
        label: "生图模型",
        shortLabel: "生图",
        modelPlaceholder: "输入生图模型 ID（如 gpt-image-1、flux-kontext-pro、doubao-seedream-3-0-t2i），回车添加",
        baseUrlPlaceholder: "https://api.openai.com/v1",
    },
    video: {
        label: "生视频模型",
        shortLabel: "生视频",
        modelPlaceholder: "输入视频模型 ID 或接入点（如 doubao-seedance-1-5-pro、kling-v2-5-turbo、wan2.6-t2v），回车添加",
        baseUrlPlaceholder: "https://ark.cn-beijing.volces.com/api/v3",
    },
    audio: {
        label: "语音音频",
        shortLabel: "音频",
        modelPlaceholder: "输入语音或音频模型 ID（如 gpt-4o-mini-tts、speech-02-hd），回车添加",
        baseUrlPlaceholder: "https://api.openai.com/v1",
    },
};

const PROTOCOL_ENDPOINT_HINTS: Record<string, string> = {
    "openai-chat-text": "POST /v1/chat/completions（兼容 OpenAI / DeepSeek / 火山 / 百炼 / 硅基流动 / Ollama）",
    "openai-text": "POST /v1/responses（OpenAI Responses 推理与工具协议）",
    "anthropic-text": "POST /v1/messages（Anthropic Claude Messages 原生协议）",
    "gemini-text": "POST /v1beta/models/{model}:streamGenerateContent",
    "openai-image": "POST /v1/images/generations & /v1/images/edits",
    "gemini-image": "POST /v1beta/models/{model}:generateContent（支持多比例与最高 4K）",
    "grok-image": "POST /v1/images/generations（xAI Grok JSON 生图协议）",
    "openai-chat-image": "POST /v1/chat/completions（聊天流式/图文返回生图）",
    "openai-responses-image": "POST /v1/responses（Responses image_generation 生图）",
    "seedance-video": "POST /api/v3/contents/generations/tasks（火山方舟豆包 Seedance 异步视频）",
    "wan-video": "POST /api/v1/services/aigc/{service}/video-synthesis（阿里百炼通义万相异步视频）",
    "kling-video": "POST /v1/videos/{text2video|image2video}（快手可灵异步视频）",
    "vidu-video": "POST /ent/v2/{text2video|img2video|start-end2video|reference2video}（生数 Vidu 异步视频）",
    "hailuo-video": "POST /v1/video_generation & GET /v1/query/video_generation（MiniMax 海螺异步视频）",
    "gemini-video": "POST /v1beta/models/{model}:predictLongRunning（Google Veo 异步视频）",
    "openai-video": "POST /v1/videos（OpenAI Sora 标准异步视频协议）",
    "openai-multimodal-video": "POST /v1/videos（OpenAI Videos 多模态参考扩展协议）",
    "grok-video-generations": "POST /v1/videos/generations（xAI Grok 官方异步视频）",
    "grok2api-video": "POST /v1/videos/generations（Grok2API 兼容异步视频）",
    "openai-audio": "POST /v1/audio/speech（通用同步语音合成 TTS 协议）",
    "openai-chat-audio": "POST /v1/chat/completions（音频输出与配乐生成协议）",
};

function fallbackScriptForModality(modality: ModelCapability): string {
    switch (modality) {
        case "text":
            return "openai-chat-text";
        case "image":
            return "openai-image";
        case "video":
            return "seedance-video";
        case "audio":
            return "openai-audio";
    }
}

function supportsRemoteModelList(scriptId: string): boolean {
    return (
        scriptId.startsWith("openai-") ||
        scriptId.startsWith("gemini-") ||
        scriptId.startsWith("grok")
    );
}

export interface ModalityChannelEditorProps {
    channel: ModelChannel;
    modality: ModelCapability;
    groupId?: string;
    onSelectGroup?: (groupId: string) => void;
    onAddGroup?: () => void;
    onDeleteGroup?: (groupId: string) => void;
    onOpenPresets?: () => void;
    onChange: (channel: ModelChannel) => void;
}

export function ModalityChannelEditor({
    channel,
    modality,
    groupId,
    onSelectGroup,
    onAddGroup,
    onDeleteGroup,
    onOpenPresets,
    onChange,
}: ModalityChannelEditorProps) {
    usePluginStore((state) => state.revision);
    const savedScripts = useCallScriptStore((state) => state.scripts);
    const removedBuiltinIds = useCallScriptStore((state) => state.removedBuiltinIds);
    const pluginScripts = useCallScriptStore((state) => state.pluginScripts);
    const allScripts = listCallScripts(savedScripts, removedBuiltinIds, pluginScripts);

    const modalityScripts = useMemo(
        () => allScripts.filter((item) => item.capability === modality),
        [allScripts, modality],
    );

    const group = channel.groups.find((item) => item.id === groupId) ?? channel.groups[0];
    const modalityModels = useMemo(
        () => (group?.models ?? []).filter((m) => m.capability === modality),
        [group?.models, modality],
    );

    const activeScriptId = useMemo(() => {
        if (channel.defaultScriptId && modalityScripts.some((s) => s.id === channel.defaultScriptId)) {
            return channel.defaultScriptId;
        }
        const firstModelScript = modalityModels[0]?.scriptId;
        if (firstModelScript && modalityScripts.some((s) => s.id === firstModelScript)) {
            return firstModelScript;
        }
        const fb = fallbackScriptForModality(modality);
        if (modalityScripts.some((s) => s.id === fb)) return fb;
        return modalityScripts[0]?.id ?? fb;
    }, [channel.defaultScriptId, modality, modalityModels, modalityScripts]);

    const activeScript: CallScript | undefined = modalityScripts.find((s) => s.id === activeScriptId);
    const meta = MODALITY_LABELS[modality];

    const nameInputId = useId();
    const urlInputId = useId();
    const keyInputId = useId();
    const groupNameInputId = useId();
    const addModelInputId = useId();

    const [search, setSearch] = useState("");
    const searchInput = useRef<HTMLInputElement>(null);
    const [selected, setSelected] = useState(() => new Set<string>());
    const [manual, setManual] = useState("");
    const [listFormat, setListFormat] = useState<ModelListFormat>(() =>
        activeScriptId.startsWith("gemini-") ? "gemini" : "openai",
    );
    const [loading, setLoading] = useState(false);
    const [fetched, setFetched] = useState<FetchedModelList | null>(null);
    const request = useRef<AbortController | null>(null);
    const [callTarget, setCallTarget] = useState<{ model: ChannelModel; trigger: HTMLButtonElement } | null>(null);
    const [keyDraft, setKeyDraft] = useState<string>();
    const [probing, setProbing] = useState(false);
    const [probeResult, setProbeResult] = useState<{
        reachable: boolean;
        latencyMs: number;
        message: string;
    } | null>(null);

    useEffect(() => {
        setFetched(null);
        setLoading(false);
        setProbeResult(null);
        return () => request.current?.abort();
    }, [channel.baseUrl, activeScriptId, group?.id]);

    useEffect(() => {
        if (activeScriptId.startsWith("gemini-")) {
            setListFormat("gemini");
        }
    }, [activeScriptId]);

    const visibleModels = modalityModels.filter((model) =>
        model.name.toLowerCase().includes(search.toLowerCase()),
    );
    const selectedCount = visibleModels.filter((model) => selected.has(model.name)).length;
    const hasSavedKey = Boolean(group?.apiKey || group?.hasApiKey);

    const patchGroup = (value: Partial<ModelGroup>, channelPatch?: Partial<ModelChannel>) => {
        if (value.apiKey !== undefined) {
            request.current?.abort();
            setFetched(null);
            setLoading(false);
        }
        const nextGroups = group
            ? channel.groups.map((item) => (item.id === group.id ? { ...item, ...value } : item))
            : [createModelGroup({ name: "默认密钥", ...value })];
        onChange({
            ...channel,
            modality: channel.modality ?? modality,
            defaultScriptId: channel.defaultScriptId ?? activeScriptId,
            ...channelPatch,
            groups: nextGroups,
        });
    };

    const handleProtocolChange = (nextScriptId: string) => {
        if (!group) {
            onChange({
                ...channel,
                modality: channel.modality ?? modality,
                defaultScriptId: nextScriptId,
            });
            return;
        }
        // 统一更新当前模态下所有模型的调用协议，保留旧跨模态模型（若有）不受影响
        const nextModels = group.models.map((m) =>
            m.capability === modality ? { ...m, scriptId: nextScriptId } : m,
        );
        patchGroup({ models: nextModels }, { defaultScriptId: nextScriptId });
    };

    const updateSingleModel = (updated: ChannelModel) => {
        if (!group) return;
        const enforced: ChannelModel = { ...updated, capability: modality };
        patchGroup({
            models: group.models.map((current) =>
                current.name === enforced.name && current.capability === modality ? enforced : current,
            ),
        });
    };

    const selectModels = (names: string[], checked: boolean) => {
        setSelected((current) => {
            const next = new Set(current);
            for (const n of names) {
                if (checked) next.add(n);
                else next.delete(n);
            }
            return next;
        });
    };

    const removeModels = (names: Set<string>) => {
        if (!group) return;
        patchGroup({
            models: group.models.filter((m) => !(m.capability === modality && names.has(m.name))),
        });
        setSelected((current) => new Set([...current].filter((name) => !names.has(name))));
    };

    const addModalityModels = (rawNames: string[]) => {
        const cleanNames = [...new Set(rawNames.map((n) => n.trim()).filter(Boolean))];
        if (cleanNames.length === 0) return;
        const current =
            useConfigStore.getState().config.channels.find((item) => item.id === channel.id) ?? channel;
        const targetGroup = current.groups.find((g) => g.id === group?.id) ?? current.groups[0];
        const existingNames = new Set((targetGroup?.models ?? []).map((m) => m.name));
        const additions: ChannelModel[] = cleanNames
            .filter((name) => !existingNames.has(name))
            .map((name) => ({
                name,
                capability: modality,
                scriptId: activeScriptId,
            }));
        if (additions.length === 0) {
            toast.info("该模型已在当前渠道列表中", workbenchMessageOptions.info);
            return;
        }
        const nextGroups = targetGroup
            ? current.groups.map((g) =>
                  g.id === targetGroup.id ? { ...g, models: [...g.models, ...additions] } : g,
              )
            : [createModelGroup({ name: "默认密钥", models: additions })];
        onChange({
            ...current,
            modality: current.modality ?? modality,
            defaultScriptId: activeScriptId,
            groups: nextGroups,
        });
        setSearch("");
    };

    const handleAddManual = () => {
        const parts = manual
            .split(/[\n,]+/)
            .map((s) => s.trim())
            .filter(Boolean);
        if (parts.length === 0) return;
        addModalityModels(parts);
        setManual("");
    };

    const fetchModels = async (trigger: HTMLButtonElement) => {
        if (!channel.baseUrl.trim() || (!group?.apiKey && !group?.hasApiKey)) {
            toast.error("请先填写服务地址 (Base URL) 与 API Key 密钥", workbenchMessageOptions.error);
            return;
        }
        request.current?.abort();
        const controller = new AbortController();
        request.current = controller;
        setLoading(true);
        try {
            await channelWrites.flush();
            const models = [...new Set(await channels.listModels(channel, group!, listFormat, controller.signal))];
            if (controller.signal.aborted) return;
            if (!models.length) {
                toast.info("远端接口未返回模型列表，可直接手动输入模型 ID 添加", workbenchMessageOptions.info);
            } else if (models.length > 5) {
                setFetched({ models, trigger, signal: controller.signal });
            } else {
                addModalityModels(models);
                toast.success(`已拉取并添加 ${models.length} 个${meta.shortLabel}模型`, workbenchMessageOptions.success);
            }
        } catch (error) {
            if (!controller.signal.aborted) {
                toast.error(
                    error instanceof ModelExecutionError
                        ? modelErrorMessages[error.code]
                        : error instanceof StorageError
                          ? error.message
                          : "该厂商接口不支持自动拉取列表，请在下方直接输入模型 ID 添加",
                    workbenchMessageOptions.error,
                );
            }
        } finally {
            if (!controller.signal.aborted) setLoading(false);
        }
    };

    const endpointHint =
        PROTOCOL_ENDPOINT_HINTS[activeScriptId] ?? activeScript?.description ?? "";
    const showRemoteFetch = supportsRemoteModelList(activeScriptId);
    const hasMultipleGroups = channel.groups.length > 1;

    const handleProbeChannel = async () => {
        const pendingKey = keyDraft !== undefined ? keyDraft.trim() : undefined;
        if (pendingKey !== undefined && pendingKey !== (group?.apiKey ?? "")) {
            patchGroup({ apiKey: pendingKey, hasApiKey: Boolean(pendingKey) });
            setKeyDraft(undefined);
        }
        if (!channel.baseUrl.trim() || (!pendingKey && !group?.apiKey && !group?.hasApiKey)) {
            toast.error("请先填写服务地址 (Base URL) 与 API Key 密钥后再测试连通", workbenchMessageOptions.error);
            return;
        }
        if (!group) return;
        setProbing(true);
        setProbeResult(null);
        try {
            await channelWrites.flush();
            const resp = await fetch("/api/channels/probe", {
                method: "POST",
                headers: { "Content-Type": "application/json" },
                body: JSON.stringify({
                    groupId: group.id,
                    baseUrl: channel.baseUrl.trim(),
                    ...(pendingKey ? { apiKey: pendingKey } : {}),
                    scriptId: activeScriptId,
                }),
            });
            const data = (await resp.json().catch(() => null)) as {
                reachable?: boolean;
                latencyMs?: number;
                message?: string;
            } | null;
            const reachable = Boolean(data?.reachable);
            const latencyMs = Number(data?.latencyMs ?? 0);
            const message = data?.message || (reachable ? `连通正常 (${latencyMs} ms)` : "连通性测试未通过");
            setProbeResult({ reachable, latencyMs, message });
            if (reachable) {
                toast.success(message, { ...workbenchMessageOptions.success, id: "channel-probe" });
            } else {
                toast.error(message, { ...workbenchMessageOptions.error, id: "channel-probe" });
            }
        } catch {
            const msg = "连通性测试请求失败，请检查本地网关状态";
            setProbeResult({ reachable: false, latencyMs: 0, message: msg });
            toast.error(msg, { ...workbenchMessageOptions.error, id: "channel-probe" });
        } finally {
            setProbing(false);
        }
    };

    return (
        <div className="flex h-full min-h-0 flex-col overflow-y-auto overscroll-contain">
            {/* 1. Channel Connection & Modality Protocol Header Form */}
            <section className="settings-network generation-workspace-controls shrink-0 border-b border-(--channel-line) p-5">
                <div className="mb-4 flex flex-wrap items-center justify-between gap-3">
                    <div className="flex min-w-0 items-center gap-2.5">
                        <ModelIcon
                            model={`${channel.name} ${modalityModels[0]?.name ?? activeScriptId}`}
                            className="size-5 shrink-0"
                        />
                        <h3 className="m-0 truncate text-sm font-semibold">{channel.name || `新建${meta.shortLabel}渠道`}</h3>
                        <span
                            className={`inline-flex shrink-0 items-center gap-1 rounded-md px-2 py-0.5 text-xs font-medium ${
                                channel.baseUrl.trim() && hasSavedKey && modalityModels.length > 0
                                    ? "bg-emerald-500/12 text-emerald-600 dark:text-emerald-400"
                                    : "bg-amber-500/12 text-amber-700 dark:text-amber-400"
                            }`}
                        >
                            {channel.baseUrl.trim() && hasSavedKey && modalityModels.length > 0 ? (
                                <>
                                    <Check aria-hidden className="size-3" />
                                    <span>已就绪</span>
                                </>
                            ) : !hasSavedKey ? (
                                <span>待填写 API Key</span>
                            ) : !channel.baseUrl.trim() ? (
                                <span>待填写服务地址</span>
                            ) : (
                                <span>待添加模型</span>
                            )}
                        </span>
                    </div>

                    <div className="flex shrink-0 flex-wrap items-center gap-2">
                        <SettingsButton
                            type="button"
                            variant="outline"
                            size="xs"
                            disabled={probing}
                            onClick={() => void handleProbeChannel()}
                            title="发送零扣费轻量鉴权请求，检测当前服务地址与 API Key 是否可用"
                        >
                            {probing ? (
                                <LoaderCircle aria-hidden className="size-3.5 animate-spin" />
                            ) : (
                                <Activity aria-hidden className="size-3.5" />
                            )}
                            <span>{probing ? "检测中…" : "测试连通"}</span>
                        </SettingsButton>
                        {onOpenPresets ? (
                            <SettingsButton type="button" variant="ghost" size="xs" onClick={onOpenPresets}>
                                <Sparkles aria-hidden className="size-3.5" />
                                <span>套用{meta.shortLabel}厂商预设</span>
                            </SettingsButton>
                        ) : null}
                        {onAddGroup ? (
                            <SettingsButton
                                type="button"
                                variant="ghost"
                                size="xs"
                                onClick={onAddGroup}
                                title="为同一服务地址添加多把备用/分流密钥组"
                            >
                                <Plus aria-hidden className="size-3.5" />
                                <span>多密钥分组</span>
                            </SettingsButton>
                        ) : null}
                    </div>
                </div>

                {probeResult ? (
                    <div
                        role="status"
                        className={`mb-4 flex items-center gap-2 rounded-xl border px-3.5 py-2 text-xs ${
                            probeResult.reachable
                                ? "border-emerald-500/30 bg-emerald-500/[0.06] text-emerald-700 dark:text-emerald-300"
                                : "border-amber-500/30 bg-amber-500/[0.07] text-amber-800 dark:text-amber-200"
                        }`}
                    >
                        {probeResult.reachable ? (
                            <Check aria-hidden className="size-3.5 shrink-0" />
                        ) : (
                            <CircleAlert aria-hidden className="size-3.5 shrink-0" />
                        )}
                        <span>{probeResult.message}</span>
                    </div>
                ) : null}

                {/* Row 1: Channel Name + Modality-Filtered Protocol Adapter */}
                <div className="grid gap-4 sm:grid-cols-2">
                    <div className="grid min-w-0 gap-1.5">
                        <label htmlFor={nameInputId} className="text-xs font-medium">
                            渠道展示名称
                        </label>
                        <SettingsInput
                            id={nameInputId}
                            className="settings-network-field text-sm! font-normal!"
                            value={channel.name}
                            placeholder={`如：我的${meta.label}通道`}
                            onChange={(event) => onChange({ ...channel, name: event.target.value })}
                        />
                    </div>

                    <div className="grid min-w-0 gap-1.5">
                        <div className="flex items-center justify-between gap-2">
                            <span className="text-xs font-medium">{meta.shortLabel}协议适配器</span>
                            {modalityModels[0] ? (
                                <button
                                    type="button"
                                    onClick={(e) =>
                                        setCallTarget({ model: modalityModels[0], trigger: e.currentTarget })
                                    }
                                    className="inline-flex cursor-pointer items-center gap-1 text-xs text-(--channel-secondary) transition-colors hover:text-foreground"
                                >
                                    <CodeXml aria-hidden className="size-3" />
                                    <span>高级脚本</span>
                                </button>
                            ) : null}
                        </div>
                        <Select value={activeScriptId} onValueChange={handleProtocolChange}>
                            <SelectTrigger
                                aria-label={`${meta.shortLabel}协议适配器`}
                                className={`${styles.channelSelect} w-full`}
                            >
                                <SelectValue placeholder="选择协议适配器" />
                            </SelectTrigger>
                            <SelectContent>
                                {modalityScripts.map((script) => (
                                    <SelectItem key={script.id} value={script.id}>
                                        {`${script.name} (${script.id})`}
                                    </SelectItem>
                                ))}
                            </SelectContent>
                        </Select>
                    </div>
                </div>

                {/* Optional Multi-Key Group Switcher (Only visible when user created > 1 key groups) */}
                {hasMultipleGroups ? (
                    <div className="mt-4 rounded-xl border border-(--channel-line) bg-foreground/[0.02] p-3">
                        <div className="mb-2 flex flex-wrap items-center justify-between gap-2">
                            <span className="text-xs font-medium text-(--channel-secondary)">
                                密钥分组（多账号独立隔离）
                            </span>
                            <div className="flex flex-wrap items-center gap-1.5">
                                {channel.groups.map((g) => {
                                    const active = g.id === group?.id;
                                    return (
                                        <button
                                            key={g.id}
                                            type="button"
                                            onClick={() => onSelectGroup?.(g.id)}
                                            className={`inline-flex h-7 cursor-pointer items-center gap-1.5 rounded-lg px-2.5 text-xs transition-colors ${
                                                active
                                                    ? "bg-foreground font-medium text-background"
                                                    : "bg-foreground/[0.05] text-(--channel-secondary) hover:bg-foreground/[0.09] hover:text-foreground"
                                            }`}
                                        >
                                            <span>{g.name}</span>
                                        </button>
                                    );
                                })}
                            </div>
                        </div>
                        {group ? (
                            <div className="flex items-center gap-2">
                                <label htmlFor={groupNameInputId} className="shrink-0 text-xs text-(--channel-secondary)">
                                    当前组名
                                </label>
                                <SettingsInput
                                    id={groupNameInputId}
                                    className="settings-network-field max-w-56 text-xs! font-normal!"
                                    value={group.name}
                                    onChange={(e) => patchGroup({ name: e.target.value })}
                                />
                                {onDeleteGroup && channel.groups.length > 1 ? (
                                    <ChannelRemoveConfirmation
                                        question={`删除密钥分组「${group.name}」及其模型配置？`}
                                        onConfirm={() => onDeleteGroup(group.id)}
                                    >
                                        <SettingsButton
                                            type="button"
                                            variant="ghost"
                                            size="xs"
                                            className={styles.channelDelete}
                                        >
                                            <Trash2 aria-hidden className="size-3.5" />
                                            <span>删除此组</span>
                                        </SettingsButton>
                                    </ChannelRemoveConfirmation>
                                ) : null}
                            </div>
                        ) : null}
                    </div>
                ) : null}

                {/* Row 2: Base URL + API Key */}
                <div className="mt-4 grid gap-4 sm:grid-cols-2">
                    <div className="grid min-w-0 gap-1.5">
                        <label htmlFor={urlInputId} className="text-xs font-medium">
                            服务地址 (Base URL)
                        </label>
                        <SettingsInput
                            id={urlInputId}
                            className="settings-network-field font-mono text-xs! font-normal!"
                            value={channel.baseUrl}
                            placeholder={meta.baseUrlPlaceholder}
                            onChange={(event) => onChange({ ...channel, baseUrl: event.target.value })}
                        />
                    </div>

                    <div className="grid min-w-0 gap-1.5">
                        <label htmlFor={keyInputId} className="text-xs font-medium">
                            API Key 密钥
                        </label>
                        <SettingsPasswordInput
                            id={keyInputId}
                            label="密钥"
                            value={keyDraft ?? group?.apiKey ?? ""}
                            onChange={(event) => setKeyDraft(event.target.value)}
                            onBlur={() => {
                                if (keyDraft !== undefined && keyDraft !== (group?.apiKey ?? "")) {
                                    patchGroup({ apiKey: keyDraft, hasApiKey: Boolean(keyDraft) });
                                }
                                setKeyDraft(undefined);
                            }}
                            placeholder={
                                group?.hasApiKey ? "密钥已安全保存，输入新值可覆盖" : "粘贴上游厂商颁发的 API Key"
                            }
                        />
                    </div>
                </div>

                {endpointHint ? (
                    <p className="m-0 mt-2.5 font-mono text-xs text-(--channel-tertiary)">
                        {`协议端点：${endpointHint}`}
                    </p>
                ) : null}
            </section>

            {/* 2. Modality-Scoped Models Management */}
            <section className="channel-models settings-network generation-workspace-controls flex min-h-0 flex-1 flex-col gap-3.5 p-5">
                <div className="flex flex-wrap items-center justify-between gap-3">
                    <div className="flex items-center gap-2">
                        <h4 className="m-0 text-sm font-semibold">
                            可用{meta.shortLabel}模型
                            <span className="ml-1.5 text-xs font-normal tabular-nums text-(--channel-secondary)">
                                ({modalityModels.length})
                            </span>
                        </h4>
                        {modalityModels.length > 1 ? (
                            <label className="ml-2 inline-flex cursor-pointer items-center gap-1.5 text-xs text-(--channel-secondary)">
                                <input
                                    type="checkbox"
                                    className="workbench-checkbox size-3.5"
                                    checked={Boolean(visibleModels.length && selectedCount === visibleModels.length)}
                                    ref={(input) => {
                                        if (input) {
                                            input.indeterminate = Boolean(
                                                selectedCount && selectedCount !== visibleModels.length,
                                            );
                                        }
                                    }}
                                    disabled={!visibleModels.length}
                                    onChange={(e) =>
                                        selectModels(
                                            visibleModels.map((m) => m.name),
                                            e.target.checked,
                                        )
                                    }
                                />
                                <span>全选</span>
                            </label>
                        ) : null}
                    </div>

                    <div className="flex flex-wrap items-center gap-2">
                        {modalityModels.length > 4 ? (
                            <div className="settings-network-field flex h-8 w-44 items-center gap-1 px-2">
                                <Search aria-hidden className="size-3.5 shrink-0 text-(--channel-tertiary)" />
                                <SettingsInput
                                    ref={searchInput}
                                    aria-label={`搜索${meta.shortLabel}模型`}
                                    value={search}
                                    onChange={(e) => setSearch(e.target.value)}
                                    placeholder="筛选已添模型…"
                                />
                                <button
                                    type="button"
                                    className={search ? undefined : "invisible"}
                                    aria-label="清空搜索"
                                    onClick={() => {
                                        setSearch("");
                                        searchInput.current?.focus();
                                    }}
                                >
                                    <CircleX aria-hidden className="size-3" />
                                </button>
                            </div>
                        ) : null}

                        {selected.size > 0 ? (
                            <ChannelRemoveConfirmation
                                question={`从当前渠道移除选中的 ${selected.size} 个${meta.shortLabel}模型？`}
                                action="移除"
                                fallbackFocus={searchInput}
                                onConfirm={() => removeModels(selected)}
                            >
                                <SettingsButton type="button" variant="ghost" size="xs" className={styles.channelDelete}>
                                    <Trash2 aria-hidden className="size-3.5" />
                                    <span>批量移除 ({selected.size})</span>
                                </SettingsButton>
                            </ChannelRemoveConfirmation>
                        ) : null}

                        {showRemoteFetch ? (
                            <div className="flex items-center gap-1.5">
                                <Select
                                    value={listFormat}
                                    onValueChange={(v) => setListFormat(v as ModelListFormat)}
                                    disabled={loading}
                                >
                                    <SelectTrigger
                                        aria-label="模型列表接口格式"
                                        className={`${styles.channelSelect} h-8 w-34 flex-none! text-xs`}
                                    >
                                        <SelectValue />
                                    </SelectTrigger>
                                    <SelectContent>
                                        <SelectItem value="openai">/v1/models</SelectItem>
                                        <SelectItem value="gemini">/v1beta/models</SelectItem>
                                    </SelectContent>
                                </Select>
                                <SettingsButton
                                    type="button"
                                    variant="ghost"
                                    size="xs"
                                    aria-disabled={loading}
                                    aria-busy={loading}
                                    onClick={(e) => {
                                        if (!loading) void fetchModels(e.currentTarget);
                                    }}
                                >
                                    {loading ? (
                                        <LoaderCircle aria-hidden className="size-3.5 animate-spin" />
                                    ) : (
                                        <RefreshCw aria-hidden className="size-3.5" />
                                    )}
                                    <span>从接口拉取</span>
                                </SettingsButton>
                            </div>
                        ) : null}
                    </div>
                </div>

                {/* Direct Manual Add Bar (Supports comma-separated IDs or Volcano ep-xxxx endpoint IDs) */}
                <div className="flex flex-wrap items-center gap-2.5">
                    <label htmlFor={addModelInputId} className="sr-only">
                        添加{meta.shortLabel}模型 ID
                    </label>
                    <SettingsInput
                        id={addModelInputId}
                        className="settings-network-field min-w-0 flex-1 font-mono text-xs!"
                        value={manual}
                        onChange={(e) => setManual(e.target.value)}
                        onKeyDown={(e) => {
                            if (e.key === "Enter" && !e.nativeEvent.isComposing) {
                                e.preventDefault();
                                handleAddManual();
                            }
                        }}
                        placeholder={meta.modelPlaceholder}
                    />
                    <SettingsButton type="button" variant="outline" size="xs" disabled={!manual.trim()} onClick={handleAddManual}>
                        <Plus aria-hidden className="size-3.5" />
                        <span>添加模型</span>
                    </SettingsButton>
                </div>

                {/* Model Rows — Strictly Single-Modality (Zero Mixed Text/Image/Video Segment Clutter) */}
                {modalityModels.length > 0 ? (
                    <div className="grid content-start gap-2">
                        {visibleModels.length > 0 ? (
                            visibleModels.map((model) => {
                                const modelScriptId =
                                    model.scriptId ?? defaultCallScriptId(model.name, modality);
                                const script = modalityScripts.find((s) => s.id === modelScriptId);
                                return (
                                    <div
                                        key={model.name}
                                        className="flex flex-wrap items-center justify-between gap-3 rounded-xl border border-(--channel-line) px-3.5 py-2.5 transition-colors hover:bg-foreground/[0.015]"
                                    >
                                        <div className="flex min-w-0 flex-1 items-center gap-2.5">
                                            {modalityModels.length > 1 ? (
                                                <input
                                                    type="checkbox"
                                                    className="workbench-checkbox size-3.5 shrink-0"
                                                    aria-label={`选择模型 ${model.name}`}
                                                    checked={selected.has(model.name)}
                                                    onChange={(e) => selectModels([model.name], e.target.checked)}
                                                />
                                            ) : null}
                                            <ModelIcon model={model.name} className="size-[18px] shrink-0" />
                                            <span
                                                className="min-w-0 truncate font-mono text-xs font-semibold text-foreground"
                                                title={model.name}
                                            >
                                                {model.name}
                                            </span>
                                        </div>

                                        <div className="flex shrink-0 items-center gap-2">
                                            <button
                                                type="button"
                                                title="点击可单独调整或查看此模型的协议调用脚本"
                                                aria-haspopup="dialog"
                                                onClick={(e) =>
                                                    setCallTarget({ model, trigger: e.currentTarget })
                                                }
                                                className={`inline-flex h-7 cursor-pointer items-center gap-1.5 rounded-lg border border-(--channel-line) bg-foreground/[0.025] px-2.5 text-xs transition-colors hover:bg-(--settings-hover) ${
                                                    script ? "text-(--channel-secondary)" : "text-(--channel-warning)"
                                                }`}
                                            >
                                                {script ? (
                                                    <CodeXml aria-hidden className="size-3.5 shrink-0" />
                                                ) : (
                                                    <CircleAlert aria-hidden className="size-3.5 shrink-0" />
                                                )}
                                                <span className="max-w-44 truncate">
                                                    {script?.name ?? "未匹配调用协议"}
                                                </span>
                                            </button>

                                            <ChannelRemoveConfirmation
                                                question={`移除模型「${model.name}」？`}
                                                action="移除"
                                                fallbackFocus={searchInput}
                                                onConfirm={() => removeModels(new Set([model.name]))}
                                            >
                                                <SettingsButton
                                                    type="button"
                                                    variant="ghost"
                                                    size="xs"
                                                    className={styles.channelDelete}
                                                    aria-label={`移除模型 ${model.name}`}
                                                >
                                                    <Trash2 aria-hidden className="size-3.5" />
                                                </SettingsButton>
                                            </ChannelRemoveConfirmation>
                                        </div>
                                    </div>
                                );
                            })
                        ) : (
                            <div className="rounded-xl border border-dashed border-(--channel-line) py-8 text-center text-xs text-(--channel-secondary)">
                                没有匹配的{meta.shortLabel}模型，请清空搜索词重试
                            </div>
                        )}
                    </div>
                ) : (
                    <div className="rounded-xl border border-dashed border-(--channel-line) px-4 py-8 text-center text-xs leading-6 text-(--channel-secondary)">
                        当前渠道尚未添加{meta.shortLabel}模型。可在上方输入框填入模型 ID（多个模型可用逗号分隔）后点击「添加模型」
                        {showRemoteFetch ? "，或填写密钥后点击右上角「从接口拉取」" : ""}。
                    </div>
                )}
            </section>

            {fetched && group ? (
                <ModelSelectModal
                    group={{ ...group, models: modalityModels }}
                    {...fetched}
                    onConfirm={addModalityModels}
                    onClose={() => setFetched(null)}
                />
            ) : null}

            {callTarget ? (
                <ModelCallSelectModal
                    {...callTarget}
                    onSelect={updateSingleModel}
                    onClose={() => setCallTarget(null)}
                />
            ) : null}
        </div>
    );
}

export function ChannelEditorPanel({
    channel,
    groupId,
    onChange,
}: {
    channel: ModelChannel;
    groupId?: string;
    onChange: (channel: ModelChannel) => void;
}) {
    const inferredModality: ModelCapability =
        channel.modality ?? channel.groups[0]?.models[0]?.capability ?? "text";
    return (
        <ModalityChannelEditor
            channel={channel}
            modality={inferredModality}
            groupId={groupId}
            onChange={onChange}
        />
    );
}
