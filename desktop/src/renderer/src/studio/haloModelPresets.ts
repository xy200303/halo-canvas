import type { CallScriptContribution } from '@infinite-canvas/plugin-sdk/builtin';

export interface HaloCallScriptPreset {
  id: string;
  script: CallScriptContribution;
}

const OPENAI_IMAGE_SCRIPT = `
export default async function call(ctx) {
  const res = await ctx.http.post(ctx.baseUrl.replace(/\\/+$/, '') + '/images/generations', {
    headers: { Authorization: 'Bearer ' + ctx.apiKey, 'Content-Type': 'application/json' },
    body: JSON.stringify({ model: ctx.model, prompt: ctx.prompt, size: ctx.params?.size || '1024x1024', n: ctx.params?.count || 1 })
  });
  const data = JSON.parse(res.body);
  return { images: (data.data || []).map(item => item.url || ('data:image/png;base64,' + item.b64_json)) };
}
`.trim();

const ASYNC_VIDEO_POLL_SCRIPT = `
export default async function call(ctx) {
  const base = ctx.baseUrl.replace(/\\/+$/, '');
  const submit = await ctx.http.post(base + '/videos/generations', {
    headers: { Authorization: 'Bearer ' + ctx.apiKey, 'Content-Type': 'application/json' },
    body: JSON.stringify({
      model: ctx.model,
      prompt: ctx.prompt,
      image_urls: ctx.images || [],
      duration: Number(ctx.params?.seconds || 10),
      resolution: ctx.params?.vquality || '720p'
    })
  });
  const created = JSON.parse(submit.body);
  if (created.video_url || created.url) return { url: created.video_url || created.url, mimeType: 'video/mp4' };
  const taskId = created.id || created.task_id;
  for (let i = 0; i < 90; i++) {
    await new Promise(r => setTimeout(r, 3000));
    const poll = await ctx.http.get(base + '/videos/generations/' + taskId, {
      headers: { Authorization: 'Bearer ' + ctx.apiKey }
    });
    const st = JSON.parse(poll.body);
    if (st.status === 'succeeded' || st.status === 'completed') {
      return { url: st.video_url || st.output?.video_url || st.data?.url, mimeType: 'video/mp4' };
    }
    if (st.status === 'failed') throw new Error(st.error || 'Upstream video task failed');
  }
  throw new Error('Video generation polling timed out');
}
`.trim();

const OPENAI_CHAT_SCRIPT = `
export default async function call(ctx) {
  const res = await ctx.http.post(ctx.baseUrl.replace(/\\/+$/, '') + '/chat/completions', {
    headers: { Authorization: 'Bearer ' + ctx.apiKey, 'Content-Type': 'application/json' },
    body: JSON.stringify({
      model: ctx.model,
      messages: ctx.messages || [{ role: 'user', content: ctx.prompt }]
    })
  });
  const data = JSON.parse(res.body);
  return { text: data.choices?.[0]?.message?.content || '' };
}
`.trim();

const TTS_SPEECH_SCRIPT = `
export default async function call(ctx) {
  const res = await ctx.http.post(ctx.baseUrl.replace(/\\/+$/, '') + '/audio/speech', {
    headers: { Authorization: 'Bearer ' + ctx.apiKey, 'Content-Type': 'application/json' },
    body: JSON.stringify({
      model: ctx.model,
      input: ctx.prompt,
      voice: ctx.params?.audioVoice || 'narrator',
      speed: Number(ctx.params?.audioSpeed || 1.0)
    })
  });
  return { audioBase64: res.base64Body, mimeType: 'audio/mpeg' };
}
`.trim();

/**
 * 16 built-in one-click BYOK & Pool model presets matching MuseCanvas 0.23.6 + HaloCanvas dual-track spec.
 */
export const HALO_MODEL_PRESETS: readonly HaloCallScriptPreset[] = [
  {
    id: 'halo-preset-muse-direct-image',
    script: {
      name: 'Muse 新接口直连 · 生图流量池 (muse2api)',
      description: '免开浏览器直连本地/自建 muse2api 多账号螺旋池，自动重试与分流（0 平台积分）',
      capability: 'image',
      source: OPENAI_IMAGE_SCRIPT,
    },
  },
  {
    id: 'halo-preset-muse-direct-video',
    script: {
      name: 'Muse 新接口直连 · 视频流量池 (museAPI-video)',
      description: '支持 10 秒参考图复刻与分镜并发生成的 Muse 视频直连协议（0 平台积分）',
      capability: 'video',
      source: ASYNC_VIDEO_POLL_SCRIPT,
    },
  },
  {
    id: 'halo-preset-doubao-pool-image',
    script: {
      name: '豆包生成池 · 图像直连',
      description: '本地豆包账号池生图通道适配脚本',
      capability: 'image',
      source: OPENAI_IMAGE_SCRIPT,
    },
  },
  {
    id: 'halo-preset-doubao-pool-video',
    script: {
      name: '豆包生成池 · 10s 720p 视频',
      description: '本地豆包账号池 10 秒 720p 视频异步轮询脚本',
      capability: 'video',
      source: ASYNC_VIDEO_POLL_SCRIPT,
    },
  },
  {
    id: 'halo-preset-volc-seedance',
    script: {
      name: '火山方舟 · Seedance 1.5 / 2.0 Pro 视频（首尾帧+多参考图）',
      description: '字节火山方舟即梦 Seedance 文生/图生/首尾帧视频异步轮询预设',
      capability: 'video',
      source: ASYNC_VIDEO_POLL_SCRIPT,
    },
  },
  {
    id: 'halo-preset-volc-seedream',
    script: {
      name: '火山方舟 · Seedream 高清生图',
      description: '字节火山方舟 Seedream 影视分镜与角色设定生图预设',
      capability: 'image',
      source: OPENAI_IMAGE_SCRIPT,
    },
  },
  {
    id: 'halo-preset-kling-video',
    script: {
      name: '可灵 Kling v2.5 Turbo / Pro 视频',
      description: '快手可灵商业 API 异步视频生成与尾帧续接预设',
      capability: 'video',
      source: ASYNC_VIDEO_POLL_SCRIPT,
    },
  },
  {
    id: 'halo-preset-vidu-q2',
    script: {
      name: '生数 Vidu Q1 / Q2 多主体参考视频',
      description: '支持人物/场景/道具最多 4 图一致性参考的 Vidu 视频预设',
      capability: 'video',
      source: ASYNC_VIDEO_POLL_SCRIPT,
    },
  },
  {
    id: 'halo-preset-minimax-hailuo',
    script: {
      name: '海螺 MiniMax Hailuo-2.3 电影感视频',
      description: 'MiniMax 海螺视频商业 API 异步轮询预设',
      capability: 'video',
      source: ASYNC_VIDEO_POLL_SCRIPT,
    },
  },
  {
    id: 'halo-preset-ali-wan',
    script: {
      name: '阿里百炼 · 通义万相 Wan 2.6 视频',
      description: '阿里云百炼 DashScope 万相视频生成预设',
      capability: 'video',
      source: ASYNC_VIDEO_POLL_SCRIPT,
    },
  },
  {
    id: 'halo-preset-flux-kontext',
    script: {
      name: 'Flux Kontext / Flux Pro 图像生成与局部保持',
      description: 'Black Forest Labs Flux 高一致性参考图复刻预设',
      capability: 'image',
      source: OPENAI_IMAGE_SCRIPT,
    },
  },
  {
    id: 'halo-preset-gpt-image-2',
    script: {
      name: 'GPT Image 2 / OpenAI 兼容生图',
      description: '支持海报排版、透明背景与精准文字渲染的 GPT Image 2 预设',
      capability: 'image',
      source: OPENAI_IMAGE_SCRIPT,
    },
  },
  {
    id: 'halo-preset-nano-banana',
    script: {
      name: 'Google Nano-Banana Pro 图像编辑与生图',
      description: '多轮角色保持与精细图像合成 OpenAI 兼容预设',
      capability: 'image',
      source: OPENAI_IMAGE_SCRIPT,
    },
  },
  {
    id: 'halo-preset-qwen3-tts-local',
    script: {
      name: '千问声音复刻 Qwen3-TTS（本机 :18613 零积分）',
      description: '直连本机千问声音复刻运行时，自动代入「我的声音」参考录音',
      capability: 'audio',
      source: TTS_SPEECH_SCRIPT,
    },
  },
  {
    id: 'halo-preset-minimax-speech',
    script: {
      name: 'MiniMax Speech 2.8 / Fish Audio 在线配音',
      description: '高表现力旁白与个人音色复刻在线 TTS 预设',
      capability: 'audio',
      source: TTS_SPEECH_SCRIPT,
    },
  },
  {
    id: 'halo-preset-deepseek-ollama-llm',
    script: {
      name: 'DeepSeek V3 / Qwen / 本地 Ollama 分镜编剧',
      description: 'OpenAI 兼容大语言模型剧本分段与提示词润色预设',
      capability: 'text',
      source: OPENAI_CHAT_SCRIPT,
    },
  },
] as const;
