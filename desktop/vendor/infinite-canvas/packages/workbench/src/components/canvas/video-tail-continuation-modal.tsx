import { useEffect, useId, useMemo, useState } from "react";
import { ChevronDown, ChevronRight, FastForward, Image as ImageIcon, LoaderCircle } from "lucide-react";
import { nanoid } from "nanoid";
import { toast } from "sonner";
import { canvasFocusNode, nodeGenerate } from "@infinite-canvas/plugin-sdk/builtin";
import { Button } from "@infinite-canvas/plugin-sdk/ui/button";
import { Textarea } from "@infinite-canvas/plugin-sdk/ui/textarea";
import { CanvasNodeType, type CanvasNodeData } from "@infinite-canvas/shared/canvas/schema/canvas";
import type { CanvasDocumentOp } from "@infinite-canvas/shared/canvas/ops/apply";
import { CanvasDialog } from "@workbench/components/canvas/canvas-dialog";
import { ModelPicker } from "@workbench/components/model-picker";
import { workbenchMessageOptions } from "@workbench/components/ui/sonner";
import { createCanvasNode, imageMetadata } from "@workbench/lib/canvas/canvas-node-factory";
import { fitNodeSize } from "@workbench/lib/canvas/canvas-node-size";
import type { CanvasSession } from "@workbench/lib/canvas/canvas-session";
import { prepareImage } from "@workbench/lib/canvas/canvas-session-media";
import { captureVideoFrame } from "@workbench/lib/canvas/canvas-video-frame";
import { hostContext } from "@workbench/lib/canvas/host-actions";
import { commitHostTransaction } from "@workbench/lib/canvas/host-transaction";
import { readNodeResource } from "@workbench/lib/canvas/node-registry";
import { registerChangedCanvasAssets } from "@workbench/lib/canvas/register-canvas-asset";
import { executeCommand } from "@workbench/lib/plugins/commands";
import {
    resolveModelForCapability,
    selectableModelsByCapability,
    useConfigStore,
    useEffectiveConfig,
} from "@workbench/stores/use-config-store";

const SEGMENT_COUNTS = [1, 2, 3, 4, 5] as const;
const DURATION_OPTIONS = ["5", "6", "8", "10"] as const;

function findNonOverlappingY(
    existingNodes: readonly CanvasNodeData[],
    ignoreId: string,
    x: number,
    initialY: number,
    width: number,
    height: number,
): number {
    let y = initialY;
    while (
        existingNodes.some(
            (item) =>
                item.id !== ignoreId &&
                item.position.x < x + width &&
                item.position.x + item.width > x &&
                item.position.y < y + height &&
                item.position.y + item.height > y,
        )
    ) {
        y += height + 28;
    }
    return y;
}

export function VideoTailContinuationModal({
    session,
    sourceNodeId,
    onClose,
}: {
    session: CanvasSession;
    sourceNodeId: string | null;
    onClose: () => void;
}) {
    const effectiveConfig = useEffectiveConfig();
    const isAiConfigReady = useConfigStore((s) => s.isAiConfigReady);
    const openConfigDialog = useConfigStore((s) => s.openConfigDialog);

    const modelPickerId = useId();
    const promptInputId = useId();

    const snapshot = sourceNodeId ? session.getSnapshot() : null;
    const sourceNode = useMemo(
        () => snapshot?.nodes.find((n) => n.id === sourceNodeId) ?? null,
        [snapshot, sourceNodeId],
    );

    const availableImageRefs = useMemo(() => {
        if (!snapshot) return [];
        return snapshot.nodes.filter((n) => {
            if (n.type !== CanvasNodeType.Image) return false;
            const res = readNodeResource(n, "render");
            return res?.kind === "image" && Boolean(res.storageKey || res.url);
        });
    }, [snapshot]);

    const availableVideoModels = useMemo(
        () => selectableModelsByCapability(effectiveConfig, "video"),
        [effectiveConfig],
    );

    const [segmentCount, setSegmentCount] = useState<number>(2);
    const [seconds, setSeconds] = useState<string>("5");
    const [videoModel, setVideoModel] = useState<string>("");
    const [overallPrompt, setOverallPrompt] = useState<string>("");
    const [perSegmentOpen, setPerSegmentOpen] = useState<boolean>(false);
    const [segmentPrompts, setSegmentPrompts] = useState<string[]>(["", "", "", "", ""]);
    const [selectedRefIds, setSelectedRefIds] = useState<string[]>([]);
    const [submitting, setSubmitting] = useState<boolean>(false);

    useEffect(() => {
        if (!sourceNode) return;
        const resolvedModel =
            resolveModelForCapability(effectiveConfig, sourceNode.metadata?.model, "video") ||
            availableVideoModels[0] ||
            "";
        const initialSec = String(sourceNode.metadata?.seconds || effectiveConfig.videoSeconds || "5");
        setVideoModel(resolvedModel);
        setSeconds(DURATION_OPTIONS.includes(initialSec as (typeof DURATION_OPTIONS)[number]) ? initialSec : "5");
        setOverallPrompt("");
        setPerSegmentOpen(false);
        setSegmentPrompts(["", "", "", "", ""]);
        setSelectedRefIds([]);
    }, [availableVideoModels, effectiveConfig, sourceNode]);

    if (!sourceNodeId || !sourceNode) return null;

    const toggleRefNode = (id: string) => {
        setSelectedRefIds((prev) => {
            if (prev.includes(id)) return prev.filter((item) => item !== id);
            if (prev.length >= 3) {
                toast.info("附加角色/场景参考图最多选择 3 张", workbenchMessageOptions.info);
                return prev;
            }
            return [...prev, id];
        });
    };

    const handleStartContinuation = async () => {
        const chosenModel =
            videoModel ||
            resolveModelForCapability(effectiveConfig, sourceNode.metadata?.model, "video") ||
            availableVideoModels[0] ||
            "";
        const checkCfg = { ...effectiveConfig, model: chosenModel, videoModel: chosenModel };
        if (!chosenModel || !isAiConfigReady(checkCfg, chosenModel)) {
            onClose();
            openConfigDialog(true, "builtin:channels", chosenModel || undefined);
            toast.info("请先配置并选择一个可用的生视频模型渠道", workbenchMessageOptions.warning);
            return;
        }

        setSubmitting(true);
        const startId = sourceNode.id;
        const baseTitle = (sourceNode.title || "视频镜头").replace(/\s*·\s*(续接|尾帧)\s*\d+$/, "");
        const count = segmentCount;
        const chosenSec = seconds;
        const mainPrompt = overallPrompt.trim();
        const segPromptSnapshot = [...segmentPrompts];
        const extraRefs = [...selectedRefIds];

        // 关闭弹窗让用户在画布上实时观察「尾帧提取 -> 续接视频节点生成」链式展开
        setSubmitting(false);
        onClose();

        void (async () => {
            const toastId = `halo-tail-continue-${startId}`;
            let prevVideoId = startId;

            try {
                for (let i = 0; i < count; i += 1) {
                    session.signal.throwIfAborted();
                    const curSnap = session.getSnapshot();
                    const prevVideoNode = curSnap.nodes.find((n) => n.id === prevVideoId);
                    if (!prevVideoNode) {
                        throw new Error(`第 ${i + 1} 段的上游视频节点已被移除，续接已中止`);
                    }
                    const prevRes = readNodeResource(prevVideoNode, "execute");
                    if (prevRes?.kind !== "video" || !(prevRes.storageKey || prevRes.url)) {
                        throw new Error(`上游视频尚未就绪，无法截取第 ${i + 1} 段尾帧`);
                    }

                    toast.loading(`尾帧续接 (${i + 1}/${count})：正在截取上一段尾帧并创建新镜头…`, {
                        id: toastId,
                    });

                    const frameBlob = await captureVideoFrame(prevRes, "last", 0, session.signal);
                    session.signal.throwIfAborted();
                    const uploadedFrame = await prepareImage(frameBlob, session.signal);
                    session.signal.throwIfAborted();

                    const latestSnap = session.getSnapshot();
                    const latestPrev = latestSnap.nodes.find((n) => n.id === prevVideoId);
                    if (!latestPrev) throw new Error("上游视频节点已不存在");

                    const frameSize = fitNodeSize(uploadedFrame.width, uploadedFrame.height, 340, 340);
                    const frameX = latestPrev.position.x + latestPrev.width + 88;
                    const rawFrameY = latestPrev.position.y + latestPrev.height / 2 - frameSize.height / 2;
                    const frameY = findNonOverlappingY(
                        latestSnap.nodes,
                        latestPrev.id,
                        frameX,
                        rawFrameY,
                        frameSize.width,
                        frameSize.height,
                    );

                    const frameNode: CanvasNodeData = {
                        id: nanoid(),
                        type: CanvasNodeType.Image,
                        title: `${baseTitle} · 尾帧 ${i + 1}`,
                        position: { x: frameX, y: frameY },
                        ...frameSize,
                        metadata: imageMetadata(uploadedFrame),
                    };

                    const rawVideoDraft = createCanvasNode(
                        CanvasNodeType.Video,
                        {
                            x: frameX + frameSize.width + 88 + 190,
                            y: frameY + frameSize.height / 2,
                        },
                        {
                            model: chosenModel,
                            seconds: chosenSec,
                            size: latestPrev.metadata?.size || effectiveConfig.videoSize,
                            vquality: latestPrev.metadata?.vquality || effectiveConfig.vquality,
                            generateAudio:
                                latestPrev.metadata?.generateAudio || effectiveConfig.videoGenerateAudio,
                            watermark: latestPrev.metadata?.watermark || effectiveConfig.videoWatermark,
                            videoMode: extraRefs.length > 0 ? "references" : "frames",
                        },
                    );
                    const videoY = findNonOverlappingY(
                        [...latestSnap.nodes, frameNode],
                        frameNode.id,
                        rawVideoDraft.position.x,
                        rawVideoDraft.position.y,
                        rawVideoDraft.width,
                        rawVideoDraft.height,
                    );
                    const nextVideoNode: CanvasNodeData = {
                        ...rawVideoDraft,
                        title: `${baseTitle} · 续接 ${i + 1}`,
                        position: { x: rawVideoDraft.position.x, y: videoY },
                    };

                    const validExtraRefs = extraRefs.filter((refId) =>
                        latestSnap.nodes.some((n) => n.id === refId && n.type === CanvasNodeType.Image),
                    );

                    const ops: CanvasDocumentOp[] = [
                        { type: "add_node", node: frameNode },
                        { type: "add_node", node: nextVideoNode },
                        {
                            type: "connect_nodes",
                            connection: {
                                id: nanoid(),
                                fromNodeId: latestPrev.id,
                                toNodeId: frameNode.id,
                            },
                        },
                        {
                            type: "connect_nodes",
                            connection: {
                                id: nanoid(),
                                fromNodeId: frameNode.id,
                                toNodeId: nextVideoNode.id,
                            },
                        },
                        ...validExtraRefs.map(
                            (refId): CanvasDocumentOp => ({
                                type: "connect_nodes",
                                connection: {
                                    id: nanoid(),
                                    fromNodeId: refId,
                                    toNodeId: nextVideoNode.id,
                                },
                            }),
                        ),
                    ];

                    const ctx = hostContext(session);
                    const beforeNodes = latestSnap.nodes;
                    commitHostTransaction(ctx.canvas!, ops, {
                        selection: { nodeIds: [nextVideoNode.id], connectionId: null },
                    });
                    registerChangedCanvasAssets(beforeNodes, session.getSnapshot().nodes);
                    void executeCommand(
                        canvasFocusNode,
                        { nodeId: nextVideoNode.id },
                        { scope: ctx.scope, signal: session.signal, session },
                    ).catch(() => undefined);

                    const stepPrompt = (
                        segPromptSnapshot[i]?.trim() ||
                        mainPrompt ||
                        String(latestPrev.metadata?.prompt ?? "").trim() ||
                        "承接上一镜头尾帧画面，主体动作、运镜与光影自然延续"
                    ).trim();

                    toast.loading(`尾帧续接 (${i + 1}/${count})：正在生成第 ${i + 1} 段续接视频…`, {
                        id: toastId,
                    });

                    await executeCommand(
                        nodeGenerate,
                        {
                            nodeId: nextVideoNode.id,
                            mode: "video",
                            prompt: stepPrompt,
                        },
                        { scope: ctx.scope, signal: session.signal, session },
                    );

                    const afterSnap = session.getSnapshot();
                    const completedVideo = afterSnap.nodes.find((n) => n.id === nextVideoNode.id);
                    const completedRes = completedVideo ? readNodeResource(completedVideo, "execute") : null;
                    if (
                        !completedVideo ||
                        completedVideo.metadata?.status === "error" ||
                        completedRes?.kind !== "video" ||
                        !(completedRes.storageKey || completedRes.url)
                    ) {
                        throw new Error(
                            String(
                                completedVideo?.metadata?.errorDetails ||
                                    `第 ${i + 1} 段视频未生成成功，已停止后续分段`,
                            ),
                        );
                    }

                    prevVideoId = nextVideoNode.id;
                }

                toast.success(`已完成 ${count} 段视频尾帧连续续接`, {
                    ...workbenchMessageOptions.success,
                    id: toastId,
                });
            } catch (err) {
                if (session.signal.aborted) {
                    toast.dismiss(toastId);
                    return;
                }
                toast.error(err instanceof Error ? err.message : "尾帧续接中断，请检查视频模型状态", {
                    ...workbenchMessageOptions.error,
                    id: toastId,
                });
            }
        })();
    };

    return (
        <CanvasDialog title="尾帧连续续接" width={540} open onClose={onClose}>
            <p className="m-0 mb-4 text-xs leading-5 opacity-70">
                自动截取当前视频最后一帧作为下一段首帧，按顺序一段接一段在画布上生成连续长镜头链。
            </p>

            <div className="space-y-4 text-sm">
                {/* 1. Segment Count + Duration */}
                <div className="grid gap-4 sm:grid-cols-2">
                    <div className="space-y-1.5">
                        <span className="block text-xs font-medium opacity-85">连续续接段数</span>
                        <div className="flex items-center gap-1.5">
                            {SEGMENT_COUNTS.map((cnt) => {
                                const active = segmentCount === cnt;
                                return (
                                    <button
                                        key={cnt}
                                        type="button"
                                        onClick={() => setSegmentCount(cnt)}
                                        className={`h-8 flex-1 cursor-pointer rounded-lg border text-xs tabular-nums transition-colors ${
                                            active
                                                ? "border-foreground bg-foreground font-semibold text-background"
                                                : "border-border/70 bg-foreground/[0.03] hover:bg-foreground/[0.07]"
                                        }`}
                                    >
                                        {`${cnt} 段`}
                                    </button>
                                );
                            })}
                        </div>
                    </div>

                    <div className="space-y-1.5">
                        <span className="block text-xs font-medium opacity-85">
                            单段时长
                            <span className="ml-1.5 font-normal tabular-nums opacity-65">
                                {`预计总长 +${segmentCount * Number(seconds)} 秒`}
                            </span>
                        </span>
                        <div className="flex items-center gap-1.5">
                            {DURATION_OPTIONS.map((sec) => {
                                const active = seconds === sec;
                                return (
                                    <button
                                        key={sec}
                                        type="button"
                                        onClick={() => setSeconds(sec)}
                                        className={`h-8 flex-1 cursor-pointer rounded-lg border text-xs tabular-nums transition-colors ${
                                            active
                                                ? "border-foreground bg-foreground font-semibold text-background"
                                                : "border-border/70 bg-foreground/[0.03] hover:bg-foreground/[0.07]"
                                        }`}
                                    >
                                        {`${sec}s`}
                                    </button>
                                );
                            })}
                        </div>
                    </div>
                </div>

                {/* 2. Video Model Picker */}
                <div className="space-y-1.5">
                    <label htmlFor={modelPickerId} className="block text-xs font-medium opacity-85">
                        生成视频模型
                    </label>
                    <ModelPicker
                        id={modelPickerId}
                        config={effectiveConfig}
                        value={videoModel}
                        onChange={setVideoModel}
                        capability="video"
                        fullWidth
                        placeholder="选择已配置的生视频模型"
                        onMissingConfig={() => {
                            onClose();
                            openConfigDialog(true, "builtin:channels");
                        }}
                    />
                </div>

                {/* 3. Continuation Story Direction Prompt */}
                <div className="space-y-1.5">
                    <label htmlFor={promptInputId} className="block text-xs font-medium opacity-85">
                        接下来发生什么（剧情与运镜提示词）
                    </label>
                    <Textarea
                        id={promptInputId}
                        rows={3}
                        value={overallPrompt}
                        onChange={(e) => setOverallPrompt(e.target.value)}
                        placeholder="描述后续画面动作或镜头推进，留空则自动沿用原视频提示词自然顺延…"
                        className="min-h-0 text-xs leading-5"
                    />
                </div>

                {/* 4. Optional Per-Segment Prompts */}
                {segmentCount > 1 ? (
                    <div className="rounded-xl border border-border/70 px-3.5 py-2.5">
                        <button
                            type="button"
                            onClick={() => setPerSegmentOpen((prev) => !prev)}
                            className="flex w-full cursor-pointer items-center justify-between text-left text-xs font-medium"
                        >
                            <span>逐段独立提示词（可选，留空自动沿用上方总提示词）</span>
                            {perSegmentOpen ? (
                                <ChevronDown className="size-3.5 opacity-70" />
                            ) : (
                                <ChevronRight className="size-3.5 opacity-70" />
                            )}
                        </button>

                        {perSegmentOpen ? (
                            <div className="mt-3 space-y-2.5">
                                {Array.from({ length: segmentCount }, (_, idx) => (
                                    <div key={idx} className="space-y-1">
                                        <label
                                            htmlFor={`${promptInputId}-seg-${idx}`}
                                            className="block text-xs opacity-70"
                                        >
                                            {`第 ${idx + 1} 段镜头提示词`}
                                        </label>
                                        <Textarea
                                            id={`${promptInputId}-seg-${idx}`}
                                            rows={2}
                                            value={segmentPrompts[idx] ?? ""}
                                            onChange={(e) => {
                                                const val = e.target.value;
                                                setSegmentPrompts((prev) =>
                                                    prev.map((item, i) => (i === idx ? val : item)),
                                                );
                                            }}
                                            placeholder={`第 ${idx + 1} 段专属动作或台词氛围（选填）`}
                                            className="min-h-0 text-xs leading-5"
                                        />
                                    </div>
                                ))}
                            </div>
                        ) : null}
                    </div>
                ) : null}

                {/* 5. Optional Canvas Character/Prop Reference Images */}
                {availableImageRefs.length > 0 ? (
                    <div className="space-y-1.5">
                        <span className="block text-xs font-medium opacity-85">
                            关联画布参考图（可选，保持角色/服装一致性，最多 3 张）
                        </span>
                        <div className="thin-scrollbar flex max-h-24 flex-wrap gap-1.5 overflow-y-auto">
                            {availableImageRefs.map((imgNode) => {
                                const checked = selectedRefIds.includes(imgNode.id);
                                return (
                                    <button
                                        key={imgNode.id}
                                        type="button"
                                        onClick={() => toggleRefNode(imgNode.id)}
                                        className={`inline-flex h-7 max-w-48 cursor-pointer items-center gap-1.5 rounded-lg border px-2.5 text-xs transition-colors ${
                                            checked
                                                ? "border-foreground bg-foreground font-medium text-background"
                                                : "border-border/70 bg-foreground/[0.03] hover:bg-foreground/[0.07]"
                                        }`}
                                    >
                                        <ImageIcon className="size-3 shrink-0" />
                                        <span className="truncate">
                                            {imgNode.title || imgNode.metadata?.prompt?.slice(0, 14) || "画布图片"}
                                        </span>
                                    </button>
                                );
                            })}
                        </div>
                    </div>
                ) : null}
            </div>

            <footer className="mt-5 flex items-center justify-end gap-2">
                <Button type="button" variant="outline" size="sm" data-cancel onClick={onClose}>
                    取消
                </Button>
                <Button
                    type="button"
                    size="sm"
                    disabled={submitting}
                    onClick={() => void handleStartContinuation()}
                >
                    {submitting ? (
                        <LoaderCircle className="size-3.5 animate-spin" />
                    ) : (
                        <FastForward className="size-3.5" />
                    )}
                    <span>{`确认开始续接 (${segmentCount} 段)`}</span>
                </Button>
            </footer>
        </CanvasDialog>
    );
}
