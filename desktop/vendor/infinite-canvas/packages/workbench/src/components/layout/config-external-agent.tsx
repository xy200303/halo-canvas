import { useEffect, useState } from "react";
import Decimal from "decimal.js";
import { Copy, ShieldAlert } from "lucide-react";
import { toast } from "sonner";
import { Button } from "@infinite-canvas/plugin-sdk/ui/button";
import { Input } from "@infinite-canvas/plugin-sdk/ui/input";
import { AgentBeam } from "@workbench/components/agent/agent-beam";
import { workbenchMessageOptions } from "@workbench/components/ui/sonner";
import { useCopyText } from "@workbench/hooks/use-copy-text";
import { useCanvasMcpStore } from "@workbench/stores/use-canvas-mcp-store";
import "./config-network.css";

interface HaloDisplayCfg {
    mode: "credits" | "cny";
    creditsPerYuan: string;
}

interface HaloStateResponse {
    ok?: boolean;
    data?: {
        localGatewayUrl?: string;
        mcpEndpoint?: string;
        spendConfirmThresholdYuan?: string;
        billingDisplay?: Partial<HaloDisplayCfg>;
    };
}

const DEFAULT_GATEWAY_URL = "http://127.0.0.1:19527";
const DEFAULT_MCP_ENDPOINT = "http://127.0.0.1:19527/mcp";

function toDec(val: Decimal.Value | null | undefined, fallback = "0"): Decimal {
    if (val === null || val === undefined || val === "") return new Decimal(fallback);
    try {
        const d = new Decimal(val);
        return d.isFinite() ? d : new Decimal(fallback);
    } catch {
        return new Decimal(fallback);
    }
}

function yuanToDisplayThreshold(yuanStr: string, cfg: HaloDisplayCfg): string {
    const yuan = toDec(yuanStr, "1.00");
    if (cfg.mode === "cny") {
        return yuan.toDecimalPlaces(4, Decimal.ROUND_HALF_UP).toString();
    }
    const ratio = toDec(cfg.creditsPerYuan, "100");
    const safeRatio = ratio.gt(0) ? ratio : new Decimal("100");
    return yuan.mul(safeRatio).toDecimalPlaces(2, Decimal.ROUND_HALF_UP).toString();
}

function displayThresholdToYuan(inputStr: string, cfg: HaloDisplayCfg): { displayClean: string; yuanStr: string } {
    const val = Decimal.max(0, toDec(inputStr, "0"));
    if (cfg.mode === "cny") {
        const clean = val.toDecimalPlaces(4, Decimal.ROUND_HALF_UP).toString();
        return { displayClean: clean, yuanStr: clean };
    }
    const ratio = toDec(cfg.creditsPerYuan, "100");
    const safeRatio = ratio.gt(0) ? ratio : new Decimal("100");
    const displayClean = val.toDecimalPlaces(2, Decimal.ROUND_HALF_UP).toString();
    const yuanStr = val.div(safeRatio).toDecimalPlaces(6, Decimal.ROUND_HALF_UP).toString();
    return { displayClean, yuanStr };
}

export function ConfigExternalAgent() {
    const copyText = useCopyText();
    const connected = useCanvasMcpStore((state) => state.connected);
    const enabled = useCanvasMcpStore((state) => state.enabled);
    const error = useCanvasMcpStore((state) => state.error);

    const [gatewayUrl, setGatewayUrl] = useState(DEFAULT_GATEWAY_URL);
    const [mcpEndpoint, setMcpEndpoint] = useState(DEFAULT_MCP_ENDPOINT);
    const [displayCfg, setDisplayCfg] = useState<HaloDisplayCfg>({ mode: "credits", creditsPerYuan: "100" });
    const [thresholdInput, setThresholdInput] = useState("100");
    const [savingThreshold, setSavingThreshold] = useState(false);

    useEffect(() => {
        let active = true;
        void fetch("/api/halo/state")
            .then((res) => res.json() as Promise<HaloStateResponse>)
            .then((payload) => {
                if (!active || !payload?.data) return;
                if (payload.data.localGatewayUrl) setGatewayUrl(payload.data.localGatewayUrl);
                if (payload.data.mcpEndpoint) setMcpEndpoint(payload.data.mcpEndpoint);
                const nextCfg: HaloDisplayCfg = {
                    mode: payload.data.billingDisplay?.mode === "cny" ? "cny" : "credits",
                    creditsPerYuan: String(payload.data.billingDisplay?.creditsPerYuan ?? "100"),
                };
                setDisplayCfg(nextCfg);
                const yuan = String(payload.data.spendConfirmThresholdYuan ?? "1.00");
                setThresholdInput(yuanToDisplayThreshold(yuan, nextCfg));
            })
            .catch(() => {
                // Keep sensible local gateway defaults when running standalone
            });
        return () => {
            active = false;
        };
    }, []);

    const mcpConfigJson = JSON.stringify(
        {
            mcpServers: {
                halocanvas: {
                    url: mcpEndpoint,
                },
            },
        },
        null,
        2,
    );

    const agentOnboardingPrompt = [
        `请配置并接入我本机正在运行的哈喽画布（HaloCanvas）桌面客户端，以便直接驱动当前无限画布：`,
        ``,
        `1. 本地单端口 Streamable HTTP MCP 地址：${mcpEndpoint}`,
        `   （若端口发生动态回退，可随时读取 ~/.halocanvas/runtime.json 中的 url 字段获取当前生效网关地址）`,
        `2. 请在你自身的 MCP 配置文件中注册以下服务：`,
        mcpConfigJson,
        `3. 若当前环境支持执行本地命令或 HTTP 请求，也可直接调用本地工具网关（${gatewayUrl}/api/tools）或客户端内置的原生 halo CLI（如 halo status、halo tool list、halo tool call <name> --input '{...}'）。`,
        `4. 完成接入后，请先调用 canvas_get_state 获取当前打开的画布状态，并告诉我连接已就绪。`,
    ].join("\n");

    const statusLabel = connected
        ? "本地画布桥接已就绪"
        : enabled && !error
          ? "正在连接本地网关…"
          : "画布桥接未连接";

    const unitLabel = displayCfg.mode === "cny" ? "元 (¥) / 次" : "积分 / 次";

    const handleSaveThreshold = async () => {
        const { displayClean, yuanStr } = displayThresholdToYuan(thresholdInput, displayCfg);
        setThresholdInput(displayClean);
        setSavingThreshold(true);
        try {
            const resp = await fetch("/api/halo/preferences", {
                method: "POST",
                headers: { "Content-Type": "application/json" },
                body: JSON.stringify({ spendConfirmThresholdYuan: yuanStr }),
            });
            if (!resp.ok) throw new Error("保存阈值失败");
            window.dispatchEvent(new CustomEvent("halocanvas:preferences-updated"));
            toast.success(
                displayCfg.mode === "cny"
                    ? `已更新单次扣费确认阈值为 ¥${displayClean}`
                    : `已更新单次扣费确认阈值为 ${displayClean} 积分`,
                workbenchMessageOptions.success,
            );
        } catch (err) {
            toast.error(err instanceof Error ? err.message : "保存阈值失败", workbenchMessageOptions.error);
        } finally {
            setSavingThreshold(false);
        }
    };

    return (
        <div className="agent-connection settings-network generation-workspace-controls space-y-5">
            {/* 1. 实时画布桥接状态 */}
            <section className="rounded-xl border border-(--channel-line) p-5 sm:p-6">
                <AgentBeam />
                <div className="mt-4 flex flex-wrap items-center justify-between gap-3">
                    <div className="min-w-0">
                        <p
                            role="status"
                            className={`m-0 flex items-center gap-2 text-sm font-medium ${
                                connected
                                    ? "text-emerald-600 dark:text-emerald-400"
                                    : enabled && !error
                                      ? "text-amber-600 dark:text-amber-400"
                                      : "text-muted-foreground"
                            }`}
                        >
                            <span
                                className={`size-2 shrink-0 rounded-full ${
                                    connected
                                        ? "bg-emerald-500"
                                        : enabled && !error
                                          ? "animate-pulse bg-amber-500"
                                          : "bg-muted-foreground/50"
                                }`}
                            />
                            <span>{statusLabel}</span>
                        </p>
                        <p className="m-0 mt-1 truncate font-mono text-xs text-(--channel-tertiary)">
                            {mcpEndpoint}
                        </p>
                    </div>
                    <div className="flex flex-wrap items-center gap-2">
                        <Button
                            type="button"
                            size="sm"
                            onClick={() =>
                                void copyText(agentOnboardingPrompt, "Agent 接入提示词已复制，直接发送给 Agent 即可")
                            }
                        >
                            <Copy aria-hidden className="size-3.5" />
                            复制接入提示词
                        </Button>
                        <Button
                            type="button"
                            variant="outline"
                            size="sm"
                            aria-label={connected ? "断开桥接" : "重新连接"}
                            onClick={() =>
                                connected
                                    ? useCanvasMcpStore.getState().disconnect()
                                    : useCanvasMcpStore.getState().connect()
                            }
                        >
                            {connected ? "断开桥接" : "重新连接"}
                        </Button>
                    </div>
                </div>
                {error ? (
                    <div role="alert" className="mt-3 text-xs text-red-600 dark:text-red-400">
                        {error}
                    </div>
                ) : null}
            </section>

            {/* 2. Agent 自助接入提示词（零文件侵入，交由 Agent 自行配置） */}
            <section className="rounded-xl border border-(--channel-line) p-5 sm:p-6">
                <div className="flex flex-wrap items-start justify-between gap-3">
                    <div>
                        <h3 className="m-0 text-sm font-semibold">Agent 自助接入提示词</h3>
                        <p className="m-0 mt-1 text-xs leading-5 text-(--channel-tertiary)">
                            客户端不直接修改任何外部软件目录；复制下方提示词发送给 Claude Code、Cursor、Codex、OpenClaw 等 Agent，由 Agent 自行完成配置并连接画布。
                        </p>
                    </div>
                    <Button
                        type="button"
                        variant="ghost"
                        size="xs"
                        onClick={() =>
                            void copyText(agentOnboardingPrompt, "Agent 接入提示词已复制，直接发送给 Agent 即可")
                        }
                    >
                        <Copy aria-hidden className="size-3.5" />
                        复制提示词
                    </Button>
                </div>

                <pre className="m-0 mt-3.5 max-h-[260px] overflow-auto rounded-xl border border-(--channel-line) bg-foreground/[0.025] p-3.5 font-mono text-xs leading-5 whitespace-pre-wrap break-words">
                    {agentOnboardingPrompt}
                </pre>
            </section>

            {/* 3. 外部调用算力保护阈值 */}
            <section className="rounded-xl border border-(--channel-line) p-5 sm:p-6">
                <div className="flex items-center gap-2">
                    <ShieldAlert aria-hidden className="size-4 shrink-0 text-muted-foreground" />
                    <h3 className="m-0 text-sm font-semibold">外部调用算力安全阈值</h3>
                </div>
                <p className="m-0 mt-1 text-xs leading-5 text-(--channel-tertiary)">
                    当外部 MCP 或 CLI 单次调用官方计费模型超过该阈值时，桌面端将弹窗请求确认，防止自动化脚本误刷算力余额（自有 BYOK 免费直连渠道不受影响）。
                </p>
                <div className="mt-4 flex flex-wrap items-center gap-2.5">
                    <Input
                        type="number"
                        min={0}
                        step={displayCfg.mode === "cny" ? 0.1 : 10}
                        value={thresholdInput}
                        onChange={(event) => setThresholdInput(event.target.value)}
                        aria-label={`单次扣费确认阈值（${unitLabel}）`}
                        className="settings-network-field max-w-[160px]"
                    />
                    <span className="text-xs text-(--channel-tertiary)">{unitLabel}</span>
                    <Button
                        type="button"
                        variant="outline"
                        size="sm"
                        disabled={savingThreshold}
                        onClick={() => void handleSaveThreshold()}
                    >
                        {savingThreshold ? "保存中…" : "保存阈值"}
                    </Button>
                </div>
            </section>
        </div>
    );
}
