import type { CallScript } from "@infinite-canvas/shared/models";
import { createCallScriptSource } from "./template.js";

export const haloOfficialScripts: CallScript[] = [
    {
        id: "halo-official-image",
        name: "哈喽官方云端 · 图像生成协议",
        description: "通过哈喽官方云端网关统一鉴权、内容审核与积分结算生成图像。",
        capability: "image",
        source: createCallScriptSource(
            "image",
            String.raw`const { model, prompt, images, options, utils } = params;
const resolution = options.size || "1024x1024";
const inputImages = await Promise.all(
    images.map(async (img) => (img.startsWith("http") ? img : await utils.toDataUrl(img))),
);
const createdRes = await utils.http.post("/generations", {
    model_key: model,
    media_type: "image",
    prompt,
    resolution,
    ...(inputImages.length ? { input_images: inputImages } : {}),
});
const created = createdRes?.data || createdRes;
if (!created?.id) {
    throw new Error(createdRes?.message || "云端图像任务创建失败");
}
const mediaUrl = await utils.poll(
    () => utils.http.get("/generations/" + encodeURIComponent(created.id)),
    (res) => {
        const task = res?.data || res;
        if (task?.status === "failed") {
            throw new Error(task.error_message || "云端图像生成失败");
        }
        if (task?.status === "succeeded" && task.result_payload?.media_url) {
            return task.result_payload.media_url;
        }
        return null;
    },
    { intervalMs: 1200, timeoutMs: 300000 },
);
return [mediaUrl];`,
        ),
    },
    {
        id: "halo-official-video",
        name: "哈喽官方云端 · 视频生成协议",
        description: "通过哈喽官方云端网关异步提交与轮询视频分镜生成任务。",
        capability: "video",
        source: createCallScriptSource(
            "video",
            String.raw`const { model, prompt, images, taskId, options, utils } = params;
if (taskId) {
    const res = await utils.http.get("/generations/" + encodeURIComponent(taskId));
    const task = res?.data || res;
    if (task?.status === "failed" || task?.status === "cancelled") {
        return {
            status: "failed",
            message: task.error_message || "云端视频生成失败",
        };
    }
    const url = task?.result_payload?.media_url;
    if (task?.status === "succeeded" && url) {
        return {
            status: "completed",
            result: { url },
        };
    }
    return { status: "pending" };
}
const inputImages = await Promise.all(
    images.map(async (img) => (img.startsWith("http") ? img : await utils.toDataUrl(img))),
);
const createdRes = await utils.http.post("/generations", {
    model_key: model,
    media_type: "video",
    prompt,
    resolution: options.resolution || "720p",
    duration_sec: Number(options.seconds) || 5,
    ...(inputImages.length ? { input_images: inputImages } : {}),
});
const created = createdRes?.data || createdRes;
if (!created?.id) {
    throw new Error(createdRes?.message || "云端视频任务创建失败");
}
return { id: created.id };`,
        ),
    },
    {
        id: "halo-official-tts",
        name: "哈喽官方云端 · 配音与声音复刻协议",
        description: "通过哈喽官方云端网关生成多角色口播配音与零样本音色复刻音频。",
        capability: "audio",
        source: createCallScriptSource(
            "audio",
            String.raw`const { model, prompt, audios, options, utils } = params;
const speedNum = Number(options?.speed);
const speed = Number.isFinite(speedNum) && speedNum > 0 ? speedNum : 1;
const inputAudio = audios && audios.length > 0 ? await utils.toDataUrl(audios[0]) : undefined;
const createdRes = await utils.http.post("/generations", {
    model_key: model,
    media_type: "tts",
    prompt,
    ...(options?.voice ? { voice: String(options.voice) } : {}),
    speed,
    ...(inputAudio ? { input_audio: inputAudio } : {}),
});
const created = createdRes?.data || createdRes;
if (!created?.id) {
    throw new Error(createdRes?.message || "云端配音任务创建失败");
}
const mediaUrl = await utils.poll(
    () => utils.http.get("/generations/" + encodeURIComponent(created.id)),
    (res) => {
        const task = res?.data || res;
        if (task?.status === "failed") {
            throw new Error(task.error_message || "云端配音生成失败");
        }
        if (task?.status === "succeeded" && task.result_payload?.media_url) {
            return task.result_payload.media_url;
        }
        return null;
    },
    { intervalMs: 800, timeoutMs: 180000 },
);
return { url: mediaUrl };`,
        ),
    },
    {
        id: "halo-official-music",
        name: "哈喽官方云端 · 配乐与音效协议",
        description: "通过哈喽官方云端网关生成影视背景配乐与环境音效。",
        capability: "audio",
        source: createCallScriptSource(
            "audio",
            String.raw`const { model, prompt, options, utils } = params;
const durNum = Number(options?.seconds || options?.duration_sec);
const durationSec = Number.isFinite(durNum) && durNum > 0 ? durNum : 30;
const createdRes = await utils.http.post("/generations", {
    model_key: model,
    media_type: "music",
    prompt,
    duration_sec: durationSec,
});
const created = createdRes?.data || createdRes;
if (!created?.id) {
    throw new Error(createdRes?.message || "云端配乐任务创建失败");
}
const mediaUrl = await utils.poll(
    () => utils.http.get("/generations/" + encodeURIComponent(created.id)),
    (res) => {
        const task = res?.data || res;
        if (task?.status === "failed") {
            throw new Error(task.error_message || "云端配乐生成失败");
        }
        if (task?.status === "succeeded" && task.result_payload?.media_url) {
            return task.result_payload.media_url;
        }
        return null;
    },
    { intervalMs: 1500, timeoutMs: 300000 },
);
return { url: mediaUrl };`,
        ),
    },
    {
        id: "halo-official-audio",
        name: "哈喽官方云端 · 配音与语音协议",
        description: "通过哈喽官方云端网关生成口播配音音频。",
        capability: "audio",
        source: createCallScriptSource(
            "audio",
            String.raw`const { model, prompt, options, utils } = params;
const speedNum = Number(options?.speed);
const speed = Number.isFinite(speedNum) && speedNum > 0 ? speedNum : 1;
const createdRes = await utils.http.post("/generations", {
    model_key: model,
    media_type: "audio",
    prompt,
    ...(options?.voice ? { voice: String(options.voice) } : {}),
    speed,
});
const created = createdRes?.data || createdRes;
if (!created?.id) {
    throw new Error(createdRes?.message || "云端配音任务创建失败");
}
const mediaUrl = await utils.poll(
    () => utils.http.get("/generations/" + encodeURIComponent(created.id)),
    (res) => {
        const task = res?.data || res;
        if (task?.status === "failed") {
            throw new Error(task.error_message || "云端配音生成失败");
        }
        if (task?.status === "succeeded" && task.result_payload?.media_url) {
            return task.result_payload.media_url;
        }
        return null;
    },
    { intervalMs: 800, timeoutMs: 180000 },
);
return { url: mediaUrl };`,
        ),
    },
    {
        id: "voice-clone-speech",
        name: "通用语音合成与声音复刻协议 (Speech / TTS)",
        description: "POST /audio/speech（完整保留自定义音色名与参考录音样本，兼容 Qwen3-TTS、MiniMax、Fish Audio 及 OpenAI Speech）",
        capability: "audio",
        source: createCallScriptSource(
            "audio",
            String.raw`const { model, prompt, audios, options, utils } = params;
const voice = (options?.voice && String(options.voice).trim()) || "alloy";
const format = ["mp3", "wav", "opus", "aac", "flac"].includes(options?.format) ? options.format : "mp3";
const rawSpeed = Number(options?.speed);
const speed = Number.isFinite(rawSpeed) && rawSpeed > 0 ? Math.max(0.5, Math.min(2.5, Number(rawSpeed.toFixed(2)))) : 1;
const referenceAudio = audios && audios.length > 0 ? await utils.toDataUrl(audios[0]) : undefined;
return await utils.http.post(
    "/audio/speech",
    {
        model,
        input: prompt,
        voice,
        response_format: format,
        speed,
        ...(options?.instructions ? { instructions: options.instructions } : {}),
        ...(referenceAudio ? { reference_audio: referenceAudio } : {}),
    },
    { responseType: "blob" },
);`,
        ),
    },
];
