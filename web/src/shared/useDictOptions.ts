import { useCallback, useEffect, useState } from 'react';
import { adminRequest } from '../api/client';
import { useAdminStore } from '../stores/useAdminStore';

export interface DictItemDTO {
  id: string;
  dict_code: string;
  item_value: string;
  item_label: string;
  tag_color: string;
  sort_order: number;
  is_active: boolean;
  remark?: string;
  updated_at?: string;
}

export interface DictTypeDTO {
  code: string;
  name: string;
  description: string;
  is_builtin: boolean;
  is_active: boolean;
  sort_order: number;
  item_count: number;
  updated_at?: string;
}

export type DictOptionsMap = Record<string, DictItemDTO[]>;

const FALLBACK_DICT_MAP: DictOptionsMap = {
  prompt_source_category: [
    { id: 'f1', dict_code: 'prompt_source_category', item_value: '社区精选', item_label: '社区精选', tag_color: 'blue', sort_order: 1, is_active: true },
    { id: 'f2', dict_code: 'prompt_source_category', item_value: '创意构图', item_label: '创意构图', tag_color: 'purple', sort_order: 2, is_active: true },
    { id: 'f3', dict_code: 'prompt_source_category', item_value: '影视分镜', item_label: '影视分镜', tag_color: 'geekblue', sort_order: 3, is_active: true },
    { id: 'f4', dict_code: 'prompt_source_category', item_value: '人像摄影', item_label: '人像摄影', tag_color: 'cyan', sort_order: 4, is_active: true },
    { id: 'f5', dict_code: 'prompt_source_category', item_value: '商业电商', item_label: '商业电商', tag_color: 'gold', sort_order: 5, is_active: true },
    { id: 'f6', dict_code: 'prompt_source_category', item_value: '动漫国风', item_label: '动漫国风', tag_color: 'magenta', sort_order: 6, is_active: true },
  ],
  prompt_template_category: [
    { id: 't1', dict_code: 'prompt_template_category', item_value: '影视分镜', item_label: '影视分镜', tag_color: 'geekblue', sort_order: 1, is_active: true },
    { id: 't2', dict_code: 'prompt_template_category', item_value: '商业广告', item_label: '商业广告', tag_color: 'gold', sort_order: 2, is_active: true },
    { id: 't3', dict_code: 'prompt_template_category', item_value: '连续短剧', item_label: '连续短剧', tag_color: 'purple', sort_order: 3, is_active: true },
    { id: 't4', dict_code: 'prompt_template_category', item_value: '角色设定', item_label: '角色设定', tag_color: 'cyan', sort_order: 4, is_active: true },
    { id: 't5', dict_code: 'prompt_template_category', item_value: '自然口播', item_label: '自然口播', tag_color: 'green', sort_order: 5, is_active: true },
    { id: 't6', dict_code: 'prompt_template_category', item_value: '官方精选', item_label: '官方精选', tag_color: 'blue', sort_order: 6, is_active: true },
  ],
  media_modality: [
    { id: 'm1', dict_code: 'media_modality', item_value: 'text', item_label: '文本模型', tag_color: 'geekblue', sort_order: 1, is_active: true },
    { id: 'm2', dict_code: 'media_modality', item_value: 'image', item_label: '生图模型', tag_color: 'purple', sort_order: 2, is_active: true },
    { id: 'm3', dict_code: 'media_modality', item_value: 'video', item_label: '生视频模型', tag_color: 'blue', sort_order: 3, is_active: true },
    { id: 'm4', dict_code: 'media_modality', item_value: 'tts', item_label: '语音合成', tag_color: 'cyan', sort_order: 4, is_active: true },
    { id: 'm5', dict_code: 'media_modality', item_value: 'music', item_label: '音频生成', tag_color: 'magenta', sort_order: 5, is_active: true },
    { id: 'm6', dict_code: 'media_modality', item_value: 'asr', item_label: '语音识别', tag_color: 'green', sort_order: 6, is_active: true },
  ],
  model_resolution: [
    { id: 'r1', dict_code: 'model_resolution', item_value: '720p', item_label: '720p 高清', tag_color: 'default', sort_order: 1, is_active: true },
    { id: 'r2', dict_code: 'model_resolution', item_value: '1080p', item_label: '1080p 全高清', tag_color: 'blue', sort_order: 2, is_active: true },
    { id: 'r3', dict_code: 'model_resolution', item_value: '2K', item_label: '2K 超清', tag_color: 'geekblue', sort_order: 3, is_active: true },
    { id: 'r4', dict_code: 'model_resolution', item_value: '4K', item_label: '4K 影视级', tag_color: 'gold', sort_order: 4, is_active: true },
    { id: 'r5', dict_code: 'model_resolution', item_value: '1024x1024', item_label: '1024×1024 方形', tag_color: 'default', sort_order: 5, is_active: true },
    { id: 'r6', dict_code: 'model_resolution', item_value: '1536x864', item_label: '1536×864 横画幅 16:9', tag_color: 'default', sort_order: 6, is_active: true },
    { id: 'r7', dict_code: 'model_resolution', item_value: '864x1536', item_label: '864×1536 竖画幅 9:16', tag_color: 'default', sort_order: 7, is_active: true },
  ],
  provider_adapter: [
    { id: 'p1', dict_code: 'provider_adapter', item_value: 'openai_chat', item_label: 'Chat Completions 协议文本 (openai-chat-text)', tag_color: 'geekblue', sort_order: 1, is_active: true },
    { id: 'p2', dict_code: 'provider_adapter', item_value: 'openai_responses', item_label: 'Responses 协议文本 (openai-text)', tag_color: 'blue', sort_order: 2, is_active: true },
    { id: 'p3', dict_code: 'provider_adapter', item_value: 'anthropic_messages', item_label: 'Anthropic Messages 协议文本 (anthropic-text)', tag_color: 'orange', sort_order: 3, is_active: true },
    { id: 'p4', dict_code: 'provider_adapter', item_value: 'gemini_generate', item_label: 'Google Gemini 协议文本 (gemini-text)', tag_color: 'cyan', sort_order: 4, is_active: true },
    { id: 'p5', dict_code: 'provider_adapter', item_value: 'openai_images', item_label: 'OpenAI Images 协议生图/编辑 (openai-image)', tag_color: 'purple', sort_order: 5, is_active: true },
    { id: 'p6', dict_code: 'provider_adapter', item_value: 'gemini_image', item_label: 'Google Gemini 协议生图 (gemini-image)', tag_color: 'cyan', sort_order: 6, is_active: true },
    { id: 'p7', dict_code: 'provider_adapter', item_value: 'grok_image', item_label: 'xAI Grok 协议生图 (grok-image)', tag_color: 'geekblue', sort_order: 7, is_active: true },
    { id: 'p8', dict_code: 'provider_adapter', item_value: 'openai_chat_image', item_label: 'Chat Completions 协议生图 (openai-chat-image)', tag_color: 'purple', sort_order: 8, is_active: true },
    { id: 'p9', dict_code: 'provider_adapter', item_value: 'openai_responses_image', item_label: 'Responses 协议生图 (openai-responses-image)', tag_color: 'blue', sort_order: 9, is_active: true },
    { id: 'p10', dict_code: 'provider_adapter', item_value: 'volc_seedance', item_label: '火山方舟 Seedance 协议视频 (seedance-video)', tag_color: 'blue', sort_order: 10, is_active: true },
    { id: 'p11', dict_code: 'provider_adapter', item_value: 'aliyun_wan_video', item_label: '阿里百炼万相 Wan 协议视频 (wan-video)', tag_color: 'gold', sort_order: 11, is_active: true },
    { id: 'p12', dict_code: 'provider_adapter', item_value: 'kling_video', item_label: '快手可灵 Kling 协议视频 (kling-video)', tag_color: 'purple', sort_order: 12, is_active: true },
    { id: 'p13', dict_code: 'provider_adapter', item_value: 'vidu_video', item_label: '生数 Vidu 协议视频 (vidu-video)', tag_color: 'purple', sort_order: 13, is_active: true },
    { id: 'p14', dict_code: 'provider_adapter', item_value: 'minimax_hailuo_video', item_label: 'MiniMax 海螺协议视频 (hailuo-video)', tag_color: 'magenta', sort_order: 14, is_active: true },
    { id: 'p15', dict_code: 'provider_adapter', item_value: 'gemini_veo_video', item_label: 'Google Veo 协议视频 (gemini-video)', tag_color: 'cyan', sort_order: 15, is_active: true },
    { id: 'p16', dict_code: 'provider_adapter', item_value: 'openai_sora_video', item_label: 'OpenAI Videos 协议视频 (openai-video)', tag_color: 'geekblue', sort_order: 16, is_active: true },
    { id: 'p17', dict_code: 'provider_adapter', item_value: 'openai_multimodal_video', item_label: 'OpenAI Videos 多模态扩展协议 (openai-multimodal-video)', tag_color: 'blue', sort_order: 17, is_active: true },
    { id: 'p18', dict_code: 'provider_adapter', item_value: 'grok_video', item_label: 'xAI Grok 协议视频 (grok-video-generations)', tag_color: 'geekblue', sort_order: 18, is_active: true },
    { id: 'p19', dict_code: 'provider_adapter', item_value: 'grok2api_video', item_label: 'Grok2API 协议视频 (grok2api-video)', tag_color: 'geekblue', sort_order: 19, is_active: true },
    { id: 'p20', dict_code: 'provider_adapter', item_value: 'openai_speech', item_label: 'OpenAI Speech 协议音频 (openai-audio)', tag_color: 'cyan', sort_order: 20, is_active: true },
    { id: 'p21', dict_code: 'provider_adapter', item_value: 'openai_chat_audio', item_label: 'Chat Completions 协议音频 (openai-chat-audio)', tag_color: 'magenta', sort_order: 21, is_active: true },
    { id: 'p22', dict_code: 'provider_adapter', item_value: 'openai_transcriptions', item_label: 'OpenAI Transcriptions 语音识别协议', tag_color: 'green', sort_order: 22, is_active: true },
  ],
  release_platform: [
    { id: 'pl1', dict_code: 'release_platform', item_value: 'win32', item_label: 'Windows x64 (win32)', tag_color: 'blue', sort_order: 1, is_active: true },
    { id: 'pl2', dict_code: 'release_platform', item_value: 'darwin', item_label: 'macOS Apple Silicon / Intel (darwin)', tag_color: 'geekblue', sort_order: 2, is_active: true },
    { id: 'pl3', dict_code: 'release_platform', item_value: 'linux', item_label: 'Linux x64 (linux)', tag_color: 'default', sort_order: 3, is_active: true },
  ],
};

let cachedDictMap: DictOptionsMap | null = null;
const dictListeners = new Set<(next: DictOptionsMap) => void>();

export function invalidateDictOptionsCache(): void {
  cachedDictMap = null;
}

export function useDictOptions() {
  const token = useAdminStore((s) => s.token);
  const [dictMap, setDictMap] = useState<DictOptionsMap>(cachedDictMap ?? FALLBACK_DICT_MAP);

  const reloadDicts = useCallback(async () => {
    if (!token) return;
    try {
      const live = await adminRequest<DictOptionsMap>('/admin/api/v1/dicts/options', { token });
      const merged: DictOptionsMap = { ...FALLBACK_DICT_MAP, ...(live ?? {}) };
      cachedDictMap = merged;
      setDictMap(merged);
      for (const listener of dictListeners) {
        listener(merged);
      }
    } catch {
      // Keep fallback options smoothly
    }
  }, [token]);

  useEffect(() => {
    const onUpdate = (next: DictOptionsMap) => setDictMap(next);
    dictListeners.add(onUpdate);
    if (!cachedDictMap) {
      void reloadDicts();
    }
    return () => {
      dictListeners.delete(onUpdate);
    };
  }, [reloadDicts]);

  const selectOptions = useCallback(
    (dictCode: string) =>
      (dictMap[dictCode] ?? FALLBACK_DICT_MAP[dictCode] ?? []).map((it) => ({
        value: it.item_value,
        label: it.item_label,
      })),
    [dictMap],
  );

  const findDictItem = useCallback(
    (dictCode: string, value?: string | null): DictItemDTO | undefined =>
      (dictMap[dictCode] ?? FALLBACK_DICT_MAP[dictCode] ?? []).find((it) => it.item_value === value),
    [dictMap],
  );

  return { dictMap, selectOptions, findDictItem, reloadDicts };
}
