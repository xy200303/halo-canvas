import { Plug } from 'lucide-react';
import bailianColor from '@lobehub/icons-static-svg/icons/bailian-color.svg';
import claudeColor from '@lobehub/icons-static-svg/icons/claude-color.svg';
import deepseekColor from '@lobehub/icons-static-svg/icons/deepseek-color.svg';
import doubaoColor from '@lobehub/icons-static-svg/icons/doubao-color.svg';
import elevenlabsMono from '@lobehub/icons-static-svg/icons/elevenlabs.svg';
import falColor from '@lobehub/icons-static-svg/icons/fal-color.svg';
import fluxMono from '@lobehub/icons-static-svg/icons/flux.svg';
import geminiColor from '@lobehub/icons-static-svg/icons/gemini-color.svg';
import grokIcon from '@lobehub/icons-static-svg/icons/grok.svg';
import groqMono from '@lobehub/icons-static-svg/icons/groq.svg';
import hailuoColor from '@lobehub/icons-static-svg/icons/hailuo-color.svg';
import hunyuanIcon from '@lobehub/icons-static-svg/icons/hunyuan-color.svg';
import kimiIcon from '@lobehub/icons-static-svg/icons/kimi-color.svg';
import klingColor from '@lobehub/icons-static-svg/icons/kling-color.svg';
import minimaxColor from '@lobehub/icons-static-svg/icons/minimax-color.svg';
import mistralIcon from '@lobehub/icons-static-svg/icons/mistral-color.svg';
import ollamaIcon from '@lobehub/icons-static-svg/icons/ollama.svg';
import openaiMono from '@lobehub/icons-static-svg/icons/openai.svg';
import openrouterIcon from '@lobehub/icons-static-svg/icons/openrouter-color.svg';
import qwenColor from '@lobehub/icons-static-svg/icons/qwen-color.svg';
import siliconcloudColor from '@lobehub/icons-static-svg/icons/siliconcloud-color.svg';
import stabilityColor from '@lobehub/icons-static-svg/icons/stability-color.svg';
import sunoMono from '@lobehub/icons-static-svg/icons/suno.svg';
import viduColor from '@lobehub/icons-static-svg/icons/vidu-color.svg';
import volcengineColor from '@lobehub/icons-static-svg/icons/volcengine-color.svg';
import zhipuIcon from '@lobehub/icons-static-svg/icons/zhipu-color.svg';

interface BrandEntry {
  src: string;
  mono?: boolean;
}

const BRAND_MAP: Record<string, BrandEntry> = {
  kimi: { src: kimiIcon },
  zhipu: { src: zhipuIcon },
  hunyuan: { src: hunyuanIcon },
  mistral: { src: mistralIcon },
  openrouter: { src: openrouterIcon },
  grok: { src: grokIcon, mono: true },
  ollama: { src: ollamaIcon, mono: true },
  deepseek: { src: deepseekColor },
  volcengine: { src: volcengineColor },
  doubao: { src: doubaoColor },
  bailian: { src: bailianColor },
  alibaba: { src: bailianColor },
  qwen: { src: qwenColor },
  wan: { src: qwenColor },
  siliconcloud: { src: siliconcloudColor },
  openai: { src: openaiMono, mono: true },
  anthropic: { src: claudeColor },
  claude: { src: claudeColor },
  gemini: { src: geminiColor },
  google: { src: geminiColor },
  flux: { src: fluxMono, mono: true },
  bfl: { src: fluxMono, mono: true },
  kling: { src: klingColor },
  vidu: { src: viduColor },
  minimax: { src: minimaxColor },
  hailuo: { src: hailuoColor },
  suno: { src: sunoMono, mono: true },
  elevenlabs: { src: elevenlabsMono, mono: true },
  fal: { src: falColor },
  stability: { src: stabilityColor },
  groq: { src: groqMono, mono: true },
};

export function resolveAiBrandEntry(...hints: Array<string | undefined | null>): BrandEntry | null {
  for (const raw of hints) {
    if (!raw) continue;
    const s = raw.toLowerCase().trim();
    if (!s) continue;
    if (Object.hasOwn(BRAND_MAP, s)) return BRAND_MAP[s];
    if (/kimi|moonshot|月之暗面/.test(s)) return BRAND_MAP.kimi;
    if (/glm|zhipu|智谱/.test(s)) return BRAND_MAP.zhipu;
    if (/hunyuan|混元/.test(s)) return BRAND_MAP.hunyuan;
    if (/mistral|mixtral/.test(s)) return BRAND_MAP.mistral;
    if (/grok|xai/.test(s)) return BRAND_MAP.grok;
    if (/lyria/.test(s)) return BRAND_MAP.google;
    if (/openrouter/.test(s)) return BRAND_MAP.openrouter;
    if (/ollama|vllm/.test(s)) return BRAND_MAP.ollama;

    if (s.includes('deepseek')) return BRAND_MAP.deepseek;
    if (s.includes('doubao') || s.includes('seedream') || s.includes('seedance') || s.includes('豆包') || s.includes('即梦')) {
      return BRAND_MAP.doubao;
    }
    if (s.includes('volc') || s.includes('火山') || s.includes('openspeech') || s.includes('auc')) {
      return BRAND_MAP.volcengine;
    }
    if (
      s.includes('qwen') ||
      s.includes('wanx') ||
      s.includes('wan-') ||
      s.includes('wan2') ||
      s.includes('cosyvoice') ||
      s.includes('paraformer') ||
      s.includes('sensevoice') ||
      s.includes('通义')
    ) {
      return BRAND_MAP.qwen;
    }
    if (s.includes('bailian') || s.includes('aliyun') || s.includes('dashscope') || s.includes('百炼') || s.includes('阿里')) {
      return BRAND_MAP.bailian;
    }
    if (s.includes('silicon') || s.includes('硅基')) return BRAND_MAP.siliconcloud;
    if (s.includes('claude') || s.includes('anthropic')) return BRAND_MAP.claude;
    if (s.includes('gemini') || s.includes('veo') || s.includes('imagen') || s.includes('google')) return BRAND_MAP.gemini;
    if (s.includes('flux') || s.includes('bfl')) return BRAND_MAP.flux;
    if (s.includes('kling') || s.includes('可灵')) return BRAND_MAP.kling;
    if (s.includes('vidu') || s.includes('生数')) return BRAND_MAP.vidu;
    if (s.includes('hailuo') || s.includes('海螺')) return BRAND_MAP.hailuo;
    if (s.includes('minimax')) return BRAND_MAP.minimax;
    if (s.includes('suno') || s.includes('chirp')) return BRAND_MAP.suno;
    if (s.includes('eleven')) return BRAND_MAP.elevenlabs;
    if (s.includes('stable-audio') || s.includes('stability')) return BRAND_MAP.stability;
    if (s.includes('fal')) return BRAND_MAP.fal;
    if (s.includes('groq')) return BRAND_MAP.groq;
    if (s.includes('openai') || s.includes('gpt-') || s.includes('whisper') || s.includes('sora') || s.includes('tts-1')) {
      return BRAND_MAP.openai;
    }
  }
  return null;
}

export function AiBrandIcon({
  brand,
  modelOrName,
  protocol,
  size = 16,
}: {
  brand?: string | null;
  modelOrName?: string | null;
  protocol?: string | null;
  size?: number;
}) {
  const entry = resolveAiBrandEntry(brand, modelOrName, protocol);
  if (!entry) {
    return <Plug className="shrink-0 opacity-65" style={{ width: size - 1, height: size - 1 }} />;
  }
  return (
    <img
      src={entry.src}
      alt=""
      width={size}
      height={size}
      className={`halo-brand-icon inline-block shrink-0 object-contain${entry.mono ? ' is-mono' : ''}`}
      style={{
        width: size,
        height: size,
        background: entry.mono ? 'white' : undefined,
        borderRadius: entry.mono ? 4 : undefined,
      }}
    />
  );
}
