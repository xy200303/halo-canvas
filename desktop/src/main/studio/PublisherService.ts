import { randomUUID } from 'node:crypto';
import type { SqliteCommercialStore } from '../commercial/SqliteCommercialStore';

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

export interface PublisherAccount {
  id: string;
  platform: SocialPlatformId;
  nickname: string;
  handle: string;
  status: 'connected' | 'expired';
  boundAt: string;
}

export interface PublishTaskRecord {
  id: string;
  platform: SocialPlatformId;
  accountId: string;
  accountNickname: string;
  videoNodeId: string;
  videoStorageKey?: string;
  coverNodeId?: string;
  coverStorageKey?: string;
  title: string;
  description: string;
  topics: string[];
  status: 'awaiting_confirmation' | 'published';
  createdAt: string;
  publishedAt?: string;
}

export class PublisherService {
  private readonly store: SqliteCommercialStore;

  constructor(store: SqliteCommercialStore) {
    this.store = store;
  }

  private readAccounts(): PublisherAccount[] {
    const raw = this.store.get('publisher_accounts_json', '[]');
    try {
      return JSON.parse(raw) as PublisherAccount[];
    } catch {
      return [];
    }
  }

  private writeAccounts(list: PublisherAccount[]): void {
    this.store.set('publisher_accounts_json', JSON.stringify(list));
  }

  private readTasks(): PublishTaskRecord[] {
    const raw = this.store.get('publisher_tasks_json', '[]');
    try {
      return JSON.parse(raw) as PublishTaskRecord[];
    } catch {
      return [];
    }
  }

  private writeTasks(list: PublishTaskRecord[]): void {
    this.store.set('publisher_tasks_json', JSON.stringify(list.slice(0, 100)));
  }

  isDirectPublishAllowed(): boolean {
    return this.store.get('publisher_allow_direct', 'false') === 'true';
  }

  setDirectPublishAllowed(allow: boolean): void {
    this.store.set('publisher_allow_direct', allow ? 'true' : 'false');
  }

  getStatus(maxAccountsPerPlatform: number) {
    const accounts = this.readAccounts();
    const tasks = this.readTasks();
    return {
      allowDirectPublish: this.isDirectPublishAllowed(),
      maxAccountsPerPlatform,
      platforms: PLATFORM_SPECS,
      accounts,
      pendingDraft: tasks.find((t) => t.status === 'awaiting_confirmation') ?? null,
      recentTasks: tasks.slice(0, 20),
    };
  }

  addAccount(
    input: { platform: SocialPlatformId; nickname: string; handle?: string },
    maxPerPlatform: number,
  ): PublisherAccount {
    const spec = PLATFORM_SPECS.find((p) => p.id === input.platform);
    if (!spec) throw new Error(`不支持的发布平台：${input.platform}`);
    if (!input.nickname?.trim()) throw new Error('请输入创作者账号昵称');

    const accounts = this.readAccounts();
    const samePlatformCount = accounts.filter((a) => a.platform === input.platform).length;
    if (samePlatformCount >= Math.max(1, maxPerPlatform)) {
      throw new Error(`当前会员等级在 ${spec.name} 最多绑定 ${Math.max(1, maxPerPlatform)} 个发布账号，请升级套餐解锁更多矩阵号`);
    }

    const created: PublisherAccount = {
      id: `pub_acc_${randomUUID().slice(0, 10)}`,
      platform: input.platform,
      nickname: input.nickname.trim(),
      handle: input.handle?.trim() || `@${input.nickname.trim()}`,
      status: 'connected',
      boundAt: new Date().toISOString(),
    };
    this.writeAccounts([created, ...accounts]);
    return created;
  }

  removeAccount(accountId: string): void {
    this.writeAccounts(this.readAccounts().filter((a) => a.id !== accountId));
  }

  /**
   * Stages or executes a publish task (`canvas_publish`).
   * Enforces exact MuseCanvas platform rules:
   * - Validates `titleMax` & `descMax`;
   * - Rejects `coverNodeId` on X (`supportsCover: false`);
   * - Defaults to `awaiting_confirmation` unless user explicitly enabled `allowDirectPublish`.
   */
  stageOrPublish(input: {
    platform: SocialPlatformId;
    accountId?: string;
    videoNodeId: string;
    videoStorageKey?: string;
    coverNodeId?: string;
    coverStorageKey?: string;
    title?: string;
    description: string;
    topics?: string[];
  }): PublishTaskRecord {
    const spec = PLATFORM_SPECS.find((p) => p.id === input.platform);
    if (!spec) throw new Error(`不支持的发布平台：${input.platform}`);
    if (!input.videoNodeId?.trim()) throw new Error('缺少成片视频节点 ID (videoNodeId)');

    const accounts = this.readAccounts().filter((a) => a.platform === input.platform && a.status === 'connected');
    if (accounts.length === 0) {
      throw new Error(`尚未绑定可用的 ${spec.name} 账号，请先在「多平台发布」面板添加创作者账号`);
    }
    const account = input.accountId ? accounts.find((a) => a.id === input.accountId) : accounts[0];
    if (!account) throw new Error(`未找到指定的 ${spec.name} 账号 (${input.accountId})`);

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
    if (!spec.supportsCover && (input.coverNodeId || input.coverStorageKey)) {
      throw new Error(`${spec.name} 不支持自定义封面图（请移除 coverNodeId 参数后重试）`);
    }

    const direct = this.isDirectPublishAllowed();
    const now = new Date().toISOString();
    const task: PublishTaskRecord = {
      id: `pub_task_${randomUUID().slice(0, 10)}`,
      platform: input.platform,
      accountId: account.id,
      accountNickname: account.nickname,
      videoNodeId: input.videoNodeId.trim(),
      videoStorageKey: input.videoStorageKey,
      coverNodeId: spec.supportsCover ? input.coverNodeId : undefined,
      coverStorageKey: spec.supportsCover ? input.coverStorageKey : undefined,
      title: spec.titleMax > 0 ? title : '',
      description: fullDesc,
      topics,
      status: direct ? 'published' : 'awaiting_confirmation',
      createdAt: now,
      publishedAt: direct ? now : undefined,
    };

    const existing = this.readTasks().filter((t) => !(t.status === 'awaiting_confirmation' && !direct));
    this.writeTasks([task, ...existing]);
    return task;
  }

  confirmPendingTask(taskId: string): PublishTaskRecord {
    const tasks = this.readTasks();
    const target = tasks.find((t) => t.id === taskId);
    if (!target) throw new Error('未找到待确认的发布草稿');
    target.status = 'published';
    target.publishedAt = new Date().toISOString();
    this.writeTasks(tasks);
    return target;
  }
}
