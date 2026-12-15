import { invokeGatewayModelSse, listGatewayModelsByCapability } from './VoiceCloneService';

export type SocialPlatformId =
  | 'douyin'
  | 'xiaohongshu'
  | 'bilibili'
  | 'channels'
  | 'kuaishou'
  | 'youtube'
  | 'x';

export interface PlatformRuleSpec {
  id: SocialPlatformId;
  name: string;
  titleMax: number;
  descMax: number;
  supportsCover: boolean;
  recommendedRatios: string[];
  creatorUrl: string;
}

export const PLATFORM_SPECS: readonly PlatformRuleSpec[] = [
  { id: 'douyin', name: '抖音 Creator', titleMax: 30, descMax: 1000, supportsCover: true, recommendedRatios: ['9:16', '16:9'], creatorUrl: 'https://creator.douyin.com' },
  { id: 'xiaohongshu', name: '小红书创作服务', titleMax: 20, descMax: 1000, supportsCover: true, recommendedRatios: ['3:4', '9:16', '1:1'], creatorUrl: 'https://creator.xiaohongshu.com' },
  { id: 'bilibili', name: '哔哩哔哩创作中心', titleMax: 80, descMax: 2000, supportsCover: true, recommendedRatios: ['16:9', '9:16'], creatorUrl: 'https://member.bilibili.com' },
  { id: 'channels', name: '微信视频号助手', titleMax: 16, descMax: 1000, supportsCover: true, recommendedRatios: ['9:16', '16:9'], creatorUrl: 'https://channels.weixin.qq.com' },
  { id: 'kuaishou', name: '快手创作者服务', titleMax: 30, descMax: 500, supportsCover: true, recommendedRatios: ['9:16'], creatorUrl: 'https://cp.kuaishou.com' },
  { id: 'youtube', name: 'YouTube Studio', titleMax: 100, descMax: 5000, supportsCover: true, recommendedRatios: ['16:9', '9:16'], creatorUrl: 'https://studio.youtube.com' },
  { id: 'x', name: 'X (Twitter)', titleMax: 0, descMax: 280, supportsCover: false, recommendedRatios: ['16:9', '1:1', '9:16'], creatorUrl: 'https://x.com/compose/post' },
] as const;

export class PublisherService {
  private readonly getGatewayUrl?: () => string;

  constructor(getGatewayUrl?: () => string) {
    this.getGatewayUrl = getGatewayUrl;
  }

  getPlatforms() {
    return {
      platforms: PLATFORM_SPECS,
    };
  }

  validatePlatformCopy(input: {
    platform: SocialPlatformId;
    videoNodeId: string;
    coverNodeId?: string;
    title?: string;
    description: string;
    topics?: string[];
  }) {
    const spec = PLATFORM_SPECS.find((p) => p.id === input.platform);
    if (!spec) throw new Error(`不支持的发布平台：${input.platform}`);
    if (!input.videoNodeId?.trim()) throw new Error('缺少成片视频节点 ID (videoNodeId)');

    const title = (input.title ?? '').trim();
    const topics = (input.topics ?? []).map((t) => t.replace(/^#/, '').trim()).filter(Boolean);
    const topicSuffix = topics.length ? ` ${topics.map((t) => `#${t}`).join(' ')}` : '';
    const fullDesc = `${(input.description ?? '').trim()}${topicSuffix}`.trim();

    if (spec.titleMax > 0 && title.length > spec.titleMax) {
      throw new Error(`${spec.name} 标题字数超限：当前 ${title.length} 字，上限 ${spec.titleMax} 字`);
    }
    if (fullDesc.length > spec.descMax) {
      throw new Error(`${spec.name} 正文+话题字数超限：当前 ${fullDesc.length} 字，上限 ${spec.descMax} 字`);
    }
    if (!spec.supportsCover && input.coverNodeId) {
      throw new Error(`${spec.name} 不支持自定义封面图（请移除 coverNodeId 参数后重试）`);
    }

    return {
      platform: spec.id,
      platformName: spec.name,
      creatorUrl: spec.creatorUrl,
      videoNodeId: input.videoNodeId.trim(),
      coverNodeId: spec.supportsCover ? input.coverNodeId : undefined,
      title: spec.titleMax > 0 ? title : '',
      description: fullDesc,
      topics,
    };
  }

  /**
   * Generates real, platform-tailored publish copy & hashtags via the user's active LLM
   * for Douyin, Xiaohongshu, Bilibili, and WeChat Channels (strictly respecting titleMax / descMax),
   * paired with official creator center upload URLs.
   */
  async generatePlatformPublishKit(input: {
    projectTitle: string;
    scriptSummary: string;
    textModelValue?: string;
  }): Promise<{
    usedModel: string;
    items: Array<{
      platform: SocialPlatformId;
      platformName: string;
      creatorUrl: string;
      titleMax: number;
      title: string;
      description: string;
      hashtags: string[];
    }>;
  }> {
    if (!this.getGatewayUrl) {
      throw new Error('本地模型网关未就绪');
    }
    const textModels = await listGatewayModelsByCapability(this.getGatewayUrl(), 'text');
    if (textModels.length === 0) {
      throw new Error('请先在「设置 → 模型渠道」配置可用的文本大模型后再生成宣发文案');
    }
    const target =
      (input.textModelValue
        ? textModels.find(
            (m) => m.value === input.textModelValue || m.model === input.textModelValue,
          )
        : undefined) ?? textModels[0];

    const targetIds: SocialPlatformId[] = ['douyin', 'xiaohongshu', 'bilibili', 'channels'];
    const specs = targetIds
      .map((id) => PLATFORM_SPECS.find((p) => p.id === id)!)
      .filter(Boolean);

    const prompt = [
      '你是资深新媒体短视频运营总监。请根据以下短片工程标题与分镜脚本内容，为 4 个平台定制符合其算法调性与字数上限的发布文案包：',
      `作品标题：${input.projectTitle || '未命名短片'}`,
      `分镜与台词摘要：\n${input.scriptSummary || input.projectTitle}`,
      '',
      '平台字数硬性约束：',
      '- douyin（抖音）：标题 <= 28 字（强悬念或痛点钩子），正文简短有互动感，3~5 个热门话题词；',
      '- xiaohongshu（小红书）：标题 <= 18 字（高审美种草感），正文分段自然真实，4~6 个精准标签；',
      '- bilibili（B站）：标题 <= 50 字（信息量足、有梗或专业感），正文含看点简介，4~6 个分区标签；',
      '- channels（微信视频号）：标题 <= 15 字（简洁大气适合社交转发），正文温暖克制，3 个话题词。',
      '',
      '请严格只输出 JSON 数组，格式如下（不要包含任何额外解释）：',
      '[{"platform":"douyin","title":"...","description":"...","hashtags":["话题1","话题2"]}]',
    ].join('\n');

    const raw = await invokeGatewayModelSse<string>(
      this.getGatewayUrl(),
      {
        action: 'text',
        call: {
          groupId: target.groupId,
          model: target.model,
          scriptId: target.scriptId,
        },
        messages: [{ role: 'user', content: prompt }],
      },
      45000,
    );

    const arrMatch = String(raw || '').match(/\[[\s\S]*\]/);
    if (!arrMatch) {
      throw new Error('大模型返回的文案结构无法解析，请重试');
    }
    const parsed = JSON.parse(arrMatch[0]) as Array<{
      platform?: string;
      title?: string;
      description?: string;
      hashtags?: string[];
    }>;

    const items = specs.map((spec) => {
      const found = parsed.find((p) => p.platform === spec.id) ?? {};
      const rawTitle = String(found.title || input.projectTitle || '全新短片发布').trim();
      const clampedTitle =
        spec.titleMax > 0 ? Array.from(rawTitle).slice(0, spec.titleMax).join('') : '';
      const hashtags = (Array.isArray(found.hashtags) ? found.hashtags : [])
        .map((h) => String(h).replace(/^#/, '').trim())
        .filter(Boolean)
        .slice(0, 6);
      const rawDesc = String(found.description || input.scriptSummary || '').trim();
      const clampedDesc = Array.from(rawDesc).slice(0, Math.max(80, spec.descMax - 60)).join('');
      return {
        platform: spec.id,
        platformName: spec.name,
        creatorUrl: spec.creatorUrl,
        titleMax: spec.titleMax,
        title: clampedTitle,
        description: clampedDesc,
        hashtags,
      };
    });

    return {
      usedModel: `${target.model} (${target.isOfficial ? '哈喽官方云端' : target.channelName})`,
      items,
    };
  }
}
