import type { Express } from "express";
import { z } from "zod";
import { createParser } from "eventsource-parser";
import { fetchChannelModels } from "@infinite-canvas/model-runtime/channels";
import { buildModelApiUrl } from "@infinite-canvas/model-runtime/script";
import { channelsSchema, type ModelChannel } from "@infinite-canvas/shared/channels";
import { taskSubmissionSchema, localModelRequestSchema, modelErrorMessages, ModelExecutionError } from "@infinite-canvas/shared/model-http";
import { StorageError } from "@infinite-canvas/shared/storage-data";
import type { ModelCallUpstream } from "@infinite-canvas/shared/model-calls";
import { findChannelGroup, listMergedPublicChannels, saveChannels } from "../models/channels.js";
import { executeModel } from "../models/execute.js";
import type { FsStorage } from "../storage/fs-storage.js";
import { ModelTasks, modelErrorInfo } from "../models/tasks.js";

import { appendFile } from "node:fs/promises";
import path from "node:path";
import { requestSignal } from "./request-signal.js";

function normalizeBaseUrl(rawUrl: string | undefined): string {
    return (rawUrl ?? "").trim().replace(/\/+$/, "");
}

function normalizeHttpOrigin(rawUrl: string | undefined): string | null {
    const trimmed = normalizeBaseUrl(rawUrl);
    if (!trimmed || !URL.canParse(trimmed)) return null;
    const parsed = new URL(trimmed);
    if (parsed.protocol !== "http:" && parsed.protocol !== "https:") return null;
    return parsed.origin.toLowerCase();
}
async function logModelFailure(storage: FsStorage, line: string) {
    try { await appendFile(path.join(storage.directory, "private", "model-diagnostics.log"), `${new Date().toISOString()} ${line.slice(0, 1000)}\n`, "utf8"); }
    catch { /* 诊断日志失败不影响请求 */ }
}

export function mountModels(app: Express, storage: FsStorage, tasks: ModelTasks) {
    app.post("/api/models/task", async (req, res) => {
        const input = taskSubmissionSchema.safeParse(req.body);
        if (!input.success) return void res.status(400).json({ error: { code: "MODEL_CONFIG_MISSING" } });
        try { res.status(202).json(await tasks.submit(input.data.taskId, input.data.request, input.data.target)); }
        catch (error) {
            const info = modelErrorInfo(error);
            res.status(info.code === "MODEL_TASK_CONFLICT" ? 409 : 400).json({ error: info });
        }
    });
    app.post("/api/models/task/changes", async (req, res) => {
        const input = z.array(z.object({ taskId: z.string(), revision: z.string() })).nonempty().safeParse(req.body);
        if (!input.success) return void res.status(400).json({ error: { code: "MODEL_CONFIG_MISSING" } });
        const controller = new AbortController();
        const signal = AbortSignal.any([requestSignal(res), controller.signal]);
        try {
            res.json(await Promise.race(input.data.map(({ taskId, revision }) => tasks.read(taskId, revision, signal))));
        } catch (error) {
            if (!signal.aborted) res.status(503).json({ error: modelErrorInfo(error) });
        } finally {
            controller.abort();
        }
    });
    app.get("/api/models/task/:taskId", async (req, res) => {
        const signal = requestSignal(res);
        try { res.json(await tasks.read(req.params.taskId, typeof req.query.after === "string" ? req.query.after : undefined, signal)); }
        catch (error) {
            if (signal.aborted) return;
            const info = modelErrorInfo(error);
            res.status(info.code === "MODEL_TASK_MISSING" ? 404 : 503).json({ error: info });
        }
    });
    app.post("/api/models/task/:taskId/resume", async (req, res) => {
        try { await tasks.resume(req.params.taskId); res.sendStatus(204); }
        catch (error) { res.status(400).json({ error: modelErrorInfo(error) }); }
    });
    app.post("/api/models/task/:taskId/cancel", async (req, res) => {
        await tasks.cancel(req.params.taskId);
        res.sendStatus(204);
    });
    app.get("/api/channels", async (_req, res) => {
        res.json(await listMergedPublicChannels(storage));
    });
    app.put("/api/channels", async (req, res) => {
        const input = z.object({ channels: channelsSchema, clientId: z.string() }).safeParse(req.body);
        if (!input.success) throw new StorageError("STORAGE_INVALID");
        res.json(await saveChannels(storage, input.data.channels, input.data.clientId));
    });
    app.post("/api/channels/models", async (req, res) => {
        const input = z.object({ groupId: z.string(), format: z.enum(["openai", "gemini"]) }).safeParse(req.body);
        if (!input.success) return void res.sendStatus(400);
        const signal = requestSignal(res);
        try {
            const { channel, group } = await findChannelGroup(storage, input.data.groupId);
            res.json(await fetchChannelModels(channel.baseUrl, group.apiKey, input.data.format, (url) => url, signal));
        } catch (error) {
            if (signal.aborted) return;
            if (error instanceof ModelExecutionError) return void res.status(502).json({ error: { code: error.code } });
            if (error instanceof Error && error.message === "MODEL_CONFIG_MISSING") return void res.status(400).json({ error: { code: "MODEL_CONFIG_MISSING" } });
            throw error instanceof StorageError ? error : new StorageError("STORAGE_UNAVAILABLE");
        }
    });
    app.post("/api/channels/probe", async (req, res) => {
        const input = z.object({
            groupId: z.string().min(1),
            baseUrl: z.string().optional(),
            apiKey: z.string().optional(),
            scriptId: z.string().optional(),
        }).safeParse(req.body);
        if (!input.success) return void res.status(400).json({ reachable: false, latencyMs: 0, message: "参数不完整" });

        const stored = await findChannelGroup(storage, input.data.groupId).catch(() => null);
        const hasProvidedBase = typeof input.data.baseUrl === "string" && input.data.baseUrl.trim().length > 0;
        const providedBase = hasProvidedBase ? normalizeBaseUrl(input.data.baseUrl) : undefined;
        const storedBase = normalizeBaseUrl(stored?.channel.baseUrl);
        const isOfficialVirtual =
            input.data.groupId === "halo-official-group" || stored?.channel.id === "halo-official";

        if (isOfficialVirtual && providedBase !== undefined && providedBase !== storedBase) {
            return void res.status(403).json({
                reachable: false,
                latencyMs: 0,
                message: "官方托管渠道不允许覆盖服务地址进行探测",
            });
        }

        let allowStoredKeyFallback = true;
        if (providedBase !== undefined) {
            const providedOrigin = normalizeHttpOrigin(providedBase);
            const storedOrigin = normalizeHttpOrigin(storedBase);
            if (!providedOrigin || !storedOrigin || providedOrigin !== storedOrigin) {
                allowStoredKeyFallback = false;
            }
        }

        const effectiveBase = providedBase ?? storedBase;
        const explicitKey = input.data.apiKey?.trim() || "";
        const effectiveKey = explicitKey || (allowStoredKeyFallback ? stored?.group.apiKey?.trim() || "" : "");
        const scriptId = (
            input.data.scriptId ??
            stored?.channel.defaultScriptId ??
            stored?.group.models[0]?.scriptId ??
            "openai-chat-text"
        ).trim().toLowerCase();

        if (!/^https?:\/\//i.test(effectiveBase)) {
            return void res.json({ reachable: false, latencyMs: 0, message: "请先填写以 http:// 或 https:// 开头的服务地址" });
        }
        if (!allowStoredKeyFallback && !explicitKey) {
            return void res.status(400).json({
                reachable: false,
                latencyMs: 0,
                message: "修改服务地址域名时请重新输入 API Key 密钥后再测试",
            });
        }
        if (!effectiveKey) {
            return void res.json({ reachable: false, latencyMs: 0, message: "请先填写 API Key 密钥后再测试" });
        }

        let probeUrl = /\/v\d+[a-z0-9]*$/i.test(effectiveBase)
            ? `${effectiveBase}/models`
            : `${effectiveBase}/v1/models`;
        const headers: Record<string, string> = {};
        let isTaskOrMediaProbe = scriptId === "openai-audio" || scriptId === "openai-chat-audio" || scriptId.includes("grok");

        if (scriptId.startsWith("anthropic-")) {
            headers["x-api-key"] = effectiveKey;
            headers["anthropic-version"] = "2023-06-01";
        } else if (scriptId.startsWith("gemini-")) {
            probeUrl = /\/v1(beta)?$/i.test(effectiveBase)
                ? `${effectiveBase}/models`
                : `${effectiveBase}/v1beta/models`;
            headers["x-goog-api-key"] = effectiveKey;
        } else if (scriptId === "seedance-video") {
            probeUrl = `${effectiveBase}/contents/generations/tasks/cgt-halo-probe`;
            headers.Authorization = `Bearer ${effectiveKey}`;
            isTaskOrMediaProbe = true;
        } else if (scriptId === "wan-video") {
            probeUrl = `${effectiveBase}/tasks/halo_probe_check`;
            headers.Authorization = `Bearer ${effectiveKey}`;
            isTaskOrMediaProbe = true;
        } else if (scriptId === "kling-video") {
            probeUrl = `${effectiveBase}/videos/text2video/halo_probe_check`;
            headers.Authorization = `Bearer ${effectiveKey}`;
            isTaskOrMediaProbe = true;
        } else if (scriptId === "vidu-video") {
            probeUrl = `${effectiveBase}/tasks/halo_probe_check/creations`;
            headers.Authorization = `Token ${effectiveKey}`;
            isTaskOrMediaProbe = true;
        } else if (scriptId === "hailuo-video") {
            probeUrl = `${effectiveBase}/query/video_generation?task_id=halo_probe_check`;
            headers.Authorization = `Bearer ${effectiveKey}`;
            isTaskOrMediaProbe = true;
        } else {
            headers.Authorization = `Bearer ${effectiveKey}`;
        }

        const startedAt = performance.now();
        try {
            const resp = await fetch(probeUrl, {
                method: "GET",
                headers,
                signal: AbortSignal.any([requestSignal(res), AbortSignal.timeout(7000)]),
            });
            const latencyMs = Math.max(1, Math.round(performance.now() - startedAt));
            const rawJson = (await resp.json().catch(() => null)) as Record<string, unknown> | null;

            if (resp.status === 401 || resp.status === 403) {
                return void res.json({
                    reachable: false,
                    authFailed: true,
                    latencyMs,
                    status: resp.status,
                    message: `密钥鉴权未通过 (HTTP ${resp.status})，请检查 API Key 是否有效`,
                });
            }

            // MiniMax Hailuo returns HTTP 200 with base_resp.status_code on auth failure
            const baseResp = rawJson?.base_resp as { status_code?: number; status_msg?: string } | undefined;
            if (baseResp?.status_code && [1002, 1004, 2049].includes(Number(baseResp.status_code))) {
                return void res.json({
                    reachable: false,
                    authFailed: true,
                    latencyMs,
                    status: resp.status,
                    message: `密钥鉴权未通过 (${baseResp.status_msg || `code ${baseResp.status_code}`})`,
                });
            }

            if (resp.status >= 500) {
                return void res.json({
                    reachable: false,
                    latencyMs,
                    status: resp.status,
                    message: `上游服务响应异常 (HTTP ${resp.status})`,
                });
            }

            if (!isTaskOrMediaProbe && resp.status === 404) {
                return void res.json({
                    reachable: false,
                    latencyMs,
                    status: 404,
                    message: "网络可连通但未找到 /models 端点 (HTTP 404)，请核对服务地址路径后缀",
                });
            }

            const modelList = Array.isArray(rawJson?.data)
                ? rawJson.data
                : Array.isArray(rawJson?.models)
                  ? rawJson.models
                  : null;
            const countSuffix = modelList && modelList.length > 0 ? ` · 识别 ${modelList.length} 款模型` : "";
            res.json({
                reachable: true,
                latencyMs,
                status: resp.status,
                modelCount: modelList?.length ?? 0,
                message: `连通正常 · 密钥校验通过 (${latencyMs} ms${countSuffix})`,
            });
        } catch {
            const latencyMs = Math.max(1, Math.round(performance.now() - startedAt));
            res.json({
                reachable: false,
                latencyMs,
                message: "无法连接该服务地址，请检查 Base URL、网络环境或代理设置",
            });
        }
    });
    app.post("/api/models/execute", async (req, res) => {
        const input = localModelRequestSchema.safeParse(req.body);
        if (!input.success || input.data.action === "video" || input.data.action === "video-query") return void res.status(400).json({ error: { code: "MODEL_CONFIG_MISSING" } });
        const signal = requestSignal(res);
        res.writeHead(200, { "Content-Type": "text/event-stream", "Cache-Control": "no-store", "X-Accel-Buffering": "no" });
        res.flushHeaders();
        const send = (event: unknown) => { if (!signal.aborted) res.write(`data: ${JSON.stringify(event)}\n\n`); };
        const upstream: ModelCallUpstream[] = [];
        const sendUpstream = () => { if (upstream.length) send({ type: "upstream", upstream }); };
        try {
            const result = await executeModel(storage, input.data, signal, (text) => send({ type: "text", text }), { onUpstream: (entry) => upstream.push(entry) });
            sendUpstream();
            send({ type: "result", result });
        } catch (error) {
            if (!signal.aborted) {
                sendUpstream();
                const detail = error instanceof Error ? error.message : String(error);
                console.error("[models] execute failed", input.data.action, input.data.call.model, detail);
                await logModelFailure(storage, `${input.data.action} ${input.data.call.model} ${detail}`);
                send({ type: "error", ...modelErrorInfo(error) });
            }
        } finally {
            res.end();
        }
    });
    app.post("/api/models/agent", async (req, res) => {
        const input = z.object({ groupId: z.string(), model: z.string(), protocol: z.enum(["responses", "chat-completions", "anthropic", "gemini"]), protocolHeaders: z.object({ "anthropic-version": z.string().optional(), "anthropic-beta": z.string().optional(), "openai-beta": z.string().optional() }), stream: z.boolean(), body: z.record(z.unknown()) }).safeParse(req.body);
        if (!input.success) return void res.sendStatus(400);
        const signal = requestSignal(res);
        const { groupId, model, protocol, stream, body } = input.data;
        const failure = { error: { type: "api_error", code: "MODEL_FAILED", message: modelErrorMessages.MODEL_FAILED } };
        try {
            const { channel, group } = await findChannelGroup(storage, groupId);
            if (!group.apiKey || !group.models.some((item) => item.name === model && item.capability === "text")) throw new ModelExecutionError("MODEL_CONFIG_MISSING");
            const base = channel.baseUrl.replace(/\/+$/, "");
            const googleRoot = /\/v1(?:beta)?$/.test(base) ? base : `${base}/v1beta`;
            const url = protocol === "gemini" ? `${googleRoot}/models/${encodeURIComponent(model)}:${stream ? "streamGenerateContent?alt=sse" : "generateContent"}` : buildModelApiUrl(base, protocol === "responses" ? "/responses" : protocol === "anthropic" ? "/messages" : "/chat/completions");
            const headers: Record<string, string> = { "content-type": "application/json" };
            if (protocol === "gemini") headers["x-goog-api-key"] = group.apiKey;
            else if (protocol === "anthropic") {
                headers["x-api-key"] = group.apiKey;
                headers["anthropic-version"] = "2023-06-01";
            } else headers.Authorization = `Bearer ${group.apiKey}`;
            for (const [hk, hv] of Object.entries(input.data.protocolHeaders)) {
                if (typeof hv === "string") headers[hk] = hv;
            }
            const response = await fetch(url, { method: "POST", headers, body: JSON.stringify(protocol === "gemini" ? body : { ...body, model }), signal });
            if (!response.ok) return void res.status(response.status).type(response.headers.get("content-type") ?? "application/json").send(await response.text());
            if (!response.headers.get("content-type")?.includes("text/event-stream")) {
                const data = await response.json();
                return void res.json(data);
            }
            res.writeHead(200, { "Content-Type": "text/event-stream", "Cache-Control": "no-store", "X-Accel-Buffering": "no" });
            res.flushHeaders();
            const parser = createParser({ onEvent: (event) => {
                if (event.data === "[DONE]") { res.write("data: [DONE]\n\n"); return; }
                const data = JSON.parse(event.data);
                res.write(`${event.event ? `event: ${event.event}\n` : ""}data: ${JSON.stringify(data)}\n\n`);
            } });
            const decoder = new TextDecoder();
            const reader = response.body!.getReader();
            try {
                for (;;) {
                    const chunk = await reader.read();
                    if (chunk.done) break;
                    parser.feed(decoder.decode(chunk.value, { stream: true }));
                }
                parser.feed(decoder.decode());
                parser.reset({ consume: true });
            } finally { await reader.cancel(); reader.releaseLock(); }
            res.end();
        } catch (error) {
            if (signal.aborted) return;
            const detail = error instanceof Error ? `${error.message} ${String((error.cause as { code?: string } | undefined)?.code ?? "")}` : String(error);
            console.error("[models] agent failed", protocol, model, detail);
            await logModelFailure(storage, `agent ${protocol} ${model} ${detail}`);
            modelErrorInfo(error);
            if (res.headersSent) {
                const event = protocol === "anthropic" ? { type: "error", ...failure } : protocol === "gemini" ? { error: { code: 500, status: "INTERNAL", message: modelErrorMessages.MODEL_FAILED } } : { type: "error", ...failure };
                res.end(`event: error\ndata: ${JSON.stringify(event)}\n\n`);
            } else res.status(502).json(failure);
        }
    });
}
