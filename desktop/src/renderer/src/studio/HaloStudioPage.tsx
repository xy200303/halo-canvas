import { useEffect, useState } from 'react';
import { Clapperboard, CloudUpload, HardDriveDownload, Mic, Radio, Scissors, Share2, Sparkles } from 'lucide-react';
import { toast } from 'sonner';
import { Button } from '@infinite-canvas/plugin-sdk/ui/button';
import { Input } from '@infinite-canvas/plugin-sdk/ui/input';
import { haloLocalApi } from '../api/client';

interface PlatformSpec {
  id: string;
  name: string;
  titleMax: number;
  descMax: number;
  supportsCover: boolean;
  recommendedRatios: string[];
}

interface PublisherStatus {
  allowDirectPublish: boolean;
  maxAccountsPerPlatform: number;
  platforms: PlatformSpec[];
  accounts: Array<{ id: string; platform: string; nickname: string; handle: string; status: string }>;
  pendingDraft: {
    id: string;
    platform: string;
    accountNickname: string;
    videoNodeId: string;
    title: string;
    description: string;
  } | null;
  recentTasks: Array<{
    id: string;
    platform: string;
    accountNickname: string;
    title: string;
    description: string;
    status: string;
    createdAt: string;
  }>;
}

interface VoiceStatus {
  voices: Array<{ id: string; name: string; provider: string; createdAt: string }>;
  selectedVoiceId: string;
  qwenEndpoint: string;
  whisperEndpoint: string;
  offlinePackImported: boolean;
}

interface PoolStatus {
  quotas: { byokEnabled: boolean; maxMuseSlots: number; maxDoubaoSlots: number };
  accounts: Array<{
    id: string;
    provider: string;
    label: string;
    endpointOrProfile: string;
    tokenMasked: string;
    healthy: boolean;
    lastCheckedAt: string;
  }>;
}

interface BackupItem {
  dateFolder: string;
  projectCount: number;
  totalBytes: number;
}

export function HaloStudioPage() {
  const [activeTab, setActiveTab] = useState<'replica' | 'voice' | 'pool' | 'publisher'>('replica');
  const [busy, setBusy] = useState(false);

  // Replica & Speech-Led state
  const [shareUrl, setShareUrl] = useState('');
  const [importedSummary, setImportedSummary] = useState('');
  const [scriptText, setScriptText] = useState('第一镜：凌晨四点的城市街头，霓虹灯倒映在潮湿路面。\n第二镜：主角推开咖啡馆木门，暖光洒在肩头。\n第三镜：特写手冲咖啡升起热气，节奏沉稳治愈。');
  const [replicaShots, setReplicaShots] = useState<Array<{ shotIndex: number; narrationText: string; visualPrompt: string }>>([]);
  const [ffmpegReady, setFfmpegReady] = useState<boolean | null>(null);

  // Voice Cloning state
  const [voiceStatus, setVoiceStatus] = useState<VoiceStatus | null>(null);
  const [newVoiceName, setNewVoiceName] = useState('');
  const [voiceConsent, setVoiceConsent] = useState(true);
  const [ttsSampleText, setTtsSampleText] = useState('欢迎使用哈喽画布声音复刻，一句旁白自动对轨一段十秒分镜。');
  const [lastAudioKey, setLastAudioKey] = useState('');

  // Pool & Backup state
  const [poolStatus, setPoolStatus] = useState<PoolStatus | null>(null);
  const [poolProvider, setPoolProvider] = useState<'muse_direct' | 'muse_browser' | 'doubao'>('muse_direct');
  const [poolLabel, setPoolLabel] = useState('');
  const [poolEndpoint, setPoolEndpoint] = useState('http://127.0.0.1:18610/v1');
  const [poolToken, setPoolToken] = useState('');
  const [backups, setBackups] = useState<BackupItem[]>([]);

  // Publisher state
  const [pubStatus, setPubStatus] = useState<PublisherStatus | null>(null);
  const [pubPlatform, setPubPlatform] = useState('douyin');
  const [pubNickname, setPubNickname] = useState('');

  const reloadAll = async () => {
    try {
      const [ff, vs, ps, bk, pub] = await Promise.all([
        haloLocalApi<{ ffmpegAvailable: boolean }>('/api/halo/media/capabilities'),
        haloLocalApi<VoiceStatus>('/api/halo/voice/status'),
        haloLocalApi<PoolStatus>('/api/halo/pool/status'),
        haloLocalApi<BackupItem[]>('/api/halo/backups'),
        haloLocalApi<PublisherStatus>('/api/halo/publisher/status'),
      ]);
      setFfmpegReady(ff.ffmpegAvailable);
      setVoiceStatus(vs);
      setPoolStatus(ps);
      setBackups(bk);
      setPubStatus(pub);
    } catch {
      // Initial hydration best-effort
    }
  };

  useEffect(() => {
    void reloadAll();
  }, []);

  return (
    <div className="mx-auto flex h-full max-w-6xl flex-col gap-5 overflow-y-auto p-6">
      <div className="flex flex-wrap items-center justify-between gap-4 border-b border-border pb-4">
        <div>
          <h1 className="text-xl font-semibold tracking-tight">创作工坊 · 全流程分镜复刻、声音复刻、流量池与多平台发布</h1>
          <p className="mt-1 text-xs text-muted-foreground">
            所有能力均同步暴露至本机单端口 MCP / Go 原生 halo CLI，支持一句话全自动编排成片。
            {ffmpegReady !== null ? ` · 本地 FFmpeg 引擎：${ffmpegReady ? '已就绪' : '按需检测模式'}` : ''}
          </p>
        </div>
        <div className="flex flex-wrap gap-1.5">
          {(
            [
              ['replica', '拆段复刻与口播合成', Scissors],
              ['voice', '千问声音复刻与转写', Mic],
              ['pool', '螺旋流量池与自动备份', Radio],
              ['publisher', '多平台发布中心', Share2],
            ] as const
          ).map(([key, label, Icon]) => (
            <Button
              key={key}
              type="button"
              size="sm"
              variant={activeTab === key ? 'default' : 'outline'}
              onClick={() => setActiveTab(key)}
            >
              <Icon className="mr-1.5 size-3.5" />
              {label}
            </Button>
          ))}
        </div>
      </div>

      {activeTab === 'replica' ? (
        <div className="grid gap-4 md:grid-cols-2">
          <div className="space-y-3 rounded-xl border border-border bg-card p-5">
            <div className="flex items-center gap-2 text-sm font-semibold">
              <Clapperboard className="size-4 text-amber-500" />
              1. 分享链接导入（抖音 / 小红书 / B站 / YouTube / X）
            </div>
            <div className="flex gap-2">
              <Input
                value={shareUrl}
                onChange={(e) => setShareUrl(e.target.value)}
                placeholder="粘贴短视频分享口令文案或 https:// 媒体链接..."
              />
              <Button
                type="button"
                disabled={busy || !shareUrl.trim()}
                onClick={async () => {
                  setBusy(true);
                  try {
                    const res = await haloLocalApi<{ summaryText: string }>('/api/halo/replica/import-link', {
                      method: 'POST',
                      body: { url: shareUrl },
                    });
                    setImportedSummary(res.summaryText);
                    toast.success('链接解析完成，可在画布直接调用 canvas_import_from_link 自动落盘成节点');
                  } catch (err) {
                    toast.error(err instanceof Error ? err.message : String(err));
                  } finally {
                    setBusy(false);
                  }
                }}
              >
                解析导入
              </Button>
            </div>
            {importedSummary ? (
              <pre className="whitespace-pre-wrap rounded-lg bg-muted p-3 text-xs">{importedSummary}</pre>
            ) : null}

            <div className="pt-2 text-xs leading-relaxed text-muted-foreground">
              自然口播对轨准则：每句旁白控制在 35~40 字（9 秒内），配音与 10 秒无字幕视频并发生成；合成时默认
              <code className="mx-1 rounded bg-muted px-1 py-0.5">fit=&quot;audio&quot;</code>
              在每句配音说完后 +0.4 秒自动裁切多余画面，并垫入 20% 音量背景音乐。
            </div>
          </div>

          <div className="space-y-3 rounded-xl border border-border bg-card p-5">
            <div className="flex items-center gap-2 text-sm font-semibold">
              <Sparkles className="size-4 text-amber-500" />
              2. 一键拆段复刻（内置 YuNet 人脸构图锚点防裁脸）
            </div>
            <textarea
              className="min-h-[110px] w-full rounded-lg border border-border bg-background p-2.5 text-xs outline-none"
              value={scriptText}
              onChange={(e) => setScriptText(e.target.value)}
            />
            <Button
              type="button"
              size="sm"
              disabled={busy}
              onClick={async () => {
                setBusy(true);
                try {
                  const lines = scriptText.split('\n').map((l) => l.trim()).filter(Boolean);
                  const res = await haloLocalApi<{
                    shots: Array<{ shotIndex: number; narrationText: string; visualPrompt: string }>;
                  }>('/api/halo/replica/split-shots', {
                    method: 'POST',
                    body: { transcriptLines: lines, shotCount: lines.length || 3 },
                  });
                  setReplicaShots(res.shots);
                  toast.success(`已生成 ${res.shots.length} 组带人脸构图锚点的分镜复刻方案`);
                } catch (err) {
                  toast.error(err instanceof Error ? err.message : String(err));
                } finally {
                  setBusy(false);
                }
              }}
            >
              生成分镜复刻方案
            </Button>

            {replicaShots.length > 0 ? (
              <div className="max-h-56 space-y-2 overflow-y-auto pt-1">
                {replicaShots.map((s) => (
                  <div key={s.shotIndex} className="rounded-lg border border-border p-2.5 text-xs">
                    <div className="font-medium">镜头 #{s.shotIndex}：{s.narrationText}</div>
                    <div className="mt-1 text-muted-foreground">{s.visualPrompt}</div>
                  </div>
                ))}
              </div>
            ) : null}
          </div>
        </div>
      ) : null}

      {activeTab === 'voice' && voiceStatus ? (
        <div className="grid gap-4 md:grid-cols-2">
          <div className="space-y-3 rounded-xl border border-border bg-card p-5">
            <div className="text-sm font-semibold">「我的声音」个人音色库（默认配音自动代入）</div>
            <div className="flex gap-2">
              <Input
                value={newVoiceName}
                onChange={(e) => setNewVoiceName(e.target.value)}
                placeholder="输入自定义声音名称（如：创始人真人口播）"
              />
              <Button
                type="button"
                disabled={busy || !newVoiceName.trim()}
                onClick={async () => {
                  setBusy(true);
                  try {
                    await haloLocalApi('/api/halo/voice/profiles', {
                      method: 'POST',
                      body: { name: newVoiceName, consentConfirmed: voiceConsent, provider: 'qwen_local' },
                    });
                    setNewVoiceName('');
                    await reloadAll();
                    toast.success('已保存并设为当前默认「我的声音」');
                  } catch (err) {
                    toast.error(err instanceof Error ? err.message : String(err));
                  } finally {
                    setBusy(false);
                  }
                }}
              >
                保存音色
              </Button>
            </div>
            <label className="flex items-center gap-2 text-xs text-muted-foreground">
              <input
                type="checkbox"
                checked={voiceConsent}
                onChange={(e) => setVoiceConsent(e.target.checked)}
              />
              我确认参考声音为本人录制或已获权利人明确授权
            </label>

            <div className="space-y-2 pt-2">
              {voiceStatus.voices.map((v) => (
                <div key={v.id} className="flex items-center justify-between rounded-lg border border-border px-3 py-2 text-xs">
                  <div>
                    <span className="font-medium">{v.name}</span>
                    <span className="ml-2 text-muted-foreground">({v.provider})</span>
                  </div>
                  <Button
                    type="button"
                    size="sm"
                    variant={voiceStatus.selectedVoiceId === v.id ? 'default' : 'outline'}
                    onClick={async () => {
                      await haloLocalApi('/api/halo/voice/select', { method: 'POST', body: { voiceId: v.id } });
                      await reloadAll();
                      toast.success(`已选定默认配音：${v.name}`);
                    }}
                  >
                    {voiceStatus.selectedVoiceId === v.id ? '当前默认' : '设为默认'}
                  </Button>
                </div>
              ))}
            </div>
          </div>

          <div className="space-y-3 rounded-xl border border-border bg-card p-5">
            <div className="text-sm font-semibold">千问声音复刻 (Qwen3-TTS) 试听与本地/云端转写</div>
            <Input
              value={voiceStatus.qwenEndpoint}
              onChange={(e) => setVoiceStatus({ ...voiceStatus, qwenEndpoint: e.target.value })}
              placeholder="本机 Qwen3-TTS 地址 (http://127.0.0.1:18613)"
            />
            <div className="flex flex-wrap gap-2">
              <Button
                type="button"
                size="sm"
                variant="outline"
                onClick={async () => {
                  await haloLocalApi('/api/halo/voice/endpoints', {
                    method: 'POST',
                    body: { qwenEndpoint: voiceStatus.qwenEndpoint, offlinePackImported: true },
                  });
                  await reloadAll();
                  toast.success('已保存本机千问声音复刻与语音转文字端点');
                }}
              >
                保存本机语音端点 / 标记离线分卷就绪
              </Button>
            </div>
            <textarea
              className="min-h-[84px] w-full rounded-lg border border-border bg-background p-2.5 text-xs outline-none"
              value={ttsSampleText}
              onChange={(e) => setTtsSampleText(e.target.value)}
            />
            <Button
              type="button"
              size="sm"
              disabled={busy || !ttsSampleText.trim()}
              onClick={async () => {
                setBusy(true);
                try {
                  const res = await haloLocalApi<{ storageKey: string; durationMs: number; actualVoice: string }>(
                    '/api/halo/voice/synthesize',
                    { method: 'POST', body: { text: ttsSampleText } },
                  );
                  setLastAudioKey(res.storageKey);
                  toast.success(`配音生成完成（音色：${res.actualVoice}，精确时长：${res.durationMs}ms）`);
                } catch (err) {
                  toast.error(err instanceof Error ? err.message : String(err));
                } finally {
                  setBusy(false);
                }
              }}
            >
              立即合成试听音频
            </Button>
            {lastAudioKey ? (
              <audio controls className="mt-2 h-9 w-full" src={`/api/assets/media/${lastAudioKey}`} />
            ) : null}
          </div>
        </div>
      ) : null}

      {activeTab === 'pool' && poolStatus ? (
        <div className="grid gap-4 md:grid-cols-2">
          <div className="space-y-3 rounded-xl border border-border bg-card p-5">
            <div className="flex items-center justify-between">
              <div className="text-sm font-semibold">
                Muse 新老接口 / 豆包螺旋流量池（Muse 上限 {poolStatus.quotas.maxMuseSlots} · 豆包上限 {poolStatus.quotas.maxDoubaoSlots}）
              </div>
              <Button
                type="button"
                size="sm"
                variant="outline"
                onClick={async () => {
                  const res = await haloLocalApi<{ checked: number; healthy: number }>('/api/halo/pool/self-check', {
                    method: 'POST',
                  });
                  await reloadAll();
                  toast.success(`网络自检完成：${res.healthy}/${res.checked} 个通道健康可用`);
                }}
              >
                网络自检
              </Button>
            </div>
            <div className="grid gap-2 sm:grid-cols-3">
              <select
                className="h-9 rounded-md border border-border bg-background px-2 text-xs"
                value={poolProvider}
                onChange={(e) => setPoolProvider(e.target.value as 'muse_direct' | 'muse_browser' | 'doubao')}
              >
                <option value="muse_direct">Muse 新接口（直连免浏览器）</option>
                <option value="muse_browser">Muse 老接口（浏览器会话）</option>
                <option value="doubao">豆包生成池</option>
              </select>
              <Input value={poolLabel} onChange={(e) => setPoolLabel(e.target.value)} placeholder="账号备注（如 Muse主号1）" />
              <Input value={poolEndpoint} onChange={(e) => setPoolEndpoint(e.target.value)} placeholder="直连地址或 Profile" />
            </div>
            <div className="flex gap-2">
              <Input
                type="password"
                value={poolToken}
                onChange={(e) => setPoolToken(e.target.value)}
                placeholder="可选访问密钥 / Session Token（仅加密保存在本机）"
              />
              <Button
                type="button"
                disabled={busy}
                onClick={async () => {
                  setBusy(true);
                  try {
                    await haloLocalApi('/api/halo/pool/accounts', {
                      method: 'POST',
                      body: { provider: poolProvider, label: poolLabel, endpointOrProfile: poolEndpoint, token: poolToken },
                    });
                    setPoolLabel('');
                    setPoolToken('');
                    await reloadAll();
                    toast.success('已加入本地并发分流流量池');
                  } catch (err) {
                    toast.error(err instanceof Error ? err.message : String(err));
                  } finally {
                    setBusy(false);
                  }
                }}
              >
                加入流量池
              </Button>
            </div>

            <div className="space-y-2 pt-1">
              {poolStatus.accounts.map((acc) => (
                <div key={acc.id} className="flex items-center justify-between rounded-lg border border-border px-3 py-2 text-xs">
                  <div>
                    <span className="font-medium">{acc.label}</span>
                    <span className="ml-2 text-muted-foreground">[{acc.provider}] {acc.endpointOrProfile}</span>
                  </div>
                  <Button
                    type="button"
                    size="sm"
                    variant="ghost"
                    onClick={async () => {
                      await haloLocalApi(`/api/halo/pool/accounts/${acc.id}`, { method: 'DELETE' });
                      await reloadAll();
                    }}
                  >
                    移除
                  </Button>
                </div>
              ))}
            </div>
          </div>

          <div className="space-y-3 rounded-xl border border-border bg-card p-5">
            <div className="text-sm font-semibold">画布每日自动备份（保留 14 天）与多云拓扑同步（COS / OSS）</div>
            <div className="flex flex-wrap gap-2">
              <Button
                type="button"
                size="sm"
                onClick={async () => {
                  await haloLocalApi('/api/halo/backups/run', { method: 'POST' });
                  await reloadAll();
                  toast.success('已执行本地画布快照备份');
                }}
              >
                <HardDriveDownload className="mr-1.5 size-3.5" />
                立即备份本机画布
              </Button>
              <Button
                type="button"
                size="sm"
                variant="outline"
                onClick={async () => {
                  try {
                    const res = await haloLocalApi<{ syncedCount: number }>('/api/halo/backups/cloud-sync', {
                      method: 'POST',
                    });
                    toast.success(`已同步 ${res.syncedCount} 个轻量画布拓扑至云端存储（COS/OSS）`);
                  } catch (err) {
                    toast.error(err instanceof Error ? err.message : String(err));
                  }
                }}
              >
                <CloudUpload className="mr-1.5 size-3.5" />
                同步轻量拓扑至云端
              </Button>
            </div>
            <div className="space-y-2 pt-2">
              {backups.map((b) => (
                <div key={b.dateFolder} className="flex items-center justify-between rounded-lg border border-border px-3 py-2 text-xs">
                  <span>{b.dateFolder} · {b.projectCount} 个画布工程（{(b.totalBytes / 1024).toFixed(1)} KB）</span>
                  <Button
                    type="button"
                    size="sm"
                    variant="outline"
                    onClick={async () => {
                      const res = await haloLocalApi<{ restoredProjects: number }>('/api/halo/backups/restore', {
                        method: 'POST',
                        body: { dateFolder: b.dateFolder },
                      });
                      toast.success(`已恢复 ${res.restoredProjects} 个画布工程`);
                    }}
                  >
                    恢复此日备份
                  </Button>
                </div>
              ))}
            </div>
          </div>
        </div>
      ) : null}

      {activeTab === 'publisher' && pubStatus ? (
        <div className="grid gap-4 md:grid-cols-2">
          <div className="space-y-3 rounded-xl border border-border bg-card p-5">
            <div className="flex items-center justify-between">
              <div className="text-sm font-semibold">7 大主流创作平台账号与字数护栏</div>
              <label className="flex items-center gap-1.5 text-xs">
                <input
                  type="checkbox"
                  checked={pubStatus.allowDirectPublish}
                  onChange={async (e) => {
                    await haloLocalApi('/api/halo/publisher/settings', {
                      method: 'POST',
                      body: { allowDirectPublish: e.target.checked },
                    });
                    await reloadAll();
                  }}
                />
                允许 Agent 直接发布（关闭时需人工确认）
              </label>
            </div>

            <div className="flex gap-2">
              <select
                className="h-9 rounded-md border border-border bg-background px-2 text-xs"
                value={pubPlatform}
                onChange={(e) => setPubPlatform(e.target.value)}
              >
                {pubStatus.platforms.map((p) => (
                  <option key={p.id} value={p.id}>
                    {p.name}（标题≤{p.titleMax} · 正文≤{p.descMax}{p.supportsCover ? '' : ' · 无自选封面'}）
                  </option>
                ))}
              </select>
              <Input
                value={pubNickname}
                onChange={(e) => setPubNickname(e.target.value)}
                placeholder="绑定创作者账号名称"
              />
              <Button
                type="button"
                onClick={async () => {
                  try {
                    await haloLocalApi('/api/halo/publisher/accounts', {
                      method: 'POST',
                      body: { platform: pubPlatform, nickname: pubNickname },
                    });
                    setPubNickname('');
                    await reloadAll();
                    toast.success('已绑定发布账号');
                  } catch (err) {
                    toast.error(err instanceof Error ? err.message : String(err));
                  }
                }}
              >
                绑定账号
              </Button>
            </div>

            <div className="space-y-1.5 pt-1">
              {pubStatus.accounts.map((a) => (
                <div key={a.id} className="flex items-center justify-between rounded-lg border border-border px-3 py-2 text-xs">
                  <span>[{a.platform.toUpperCase()}] {a.nickname} ({a.handle})</span>
                  <Button
                    type="button"
                    size="sm"
                    variant="ghost"
                    onClick={async () => {
                      await haloLocalApi(`/api/halo/publisher/accounts/${a.id}`, { method: 'DELETE' });
                      await reloadAll();
                    }}
                  >
                    解绑
                  </Button>
                </div>
              ))}
            </div>
          </div>

          <div className="space-y-3 rounded-xl border border-border bg-card p-5">
            <div className="text-sm font-semibold">待确认发布窗口与历史发布记录</div>
            {pubStatus.pendingDraft ? (
              <div className="space-y-2 rounded-xl border border-amber-500/40 bg-amber-500/10 p-3.5 text-xs">
                <div className="font-semibold">
                  待确认发布：[{pubStatus.pendingDraft.platform.toUpperCase()}] 账号 {pubStatus.pendingDraft.accountNickname}
                </div>
                {pubStatus.pendingDraft.title ? <div>标题：{pubStatus.pendingDraft.title}</div> : null}
                <div className="text-muted-foreground">文案：{pubStatus.pendingDraft.description}</div>
                <Button
                  type="button"
                  size="sm"
                  onClick={async () => {
                    await haloLocalApi(`/api/halo/publisher/confirm/${pubStatus.pendingDraft!.id}`, { method: 'POST' });
                    await reloadAll();
                    toast.success('已确认并完成发布');
                  }}
                >
                  确认并立即发布
                </Button>
              </div>
            ) : (
              <div className="rounded-lg border border-dashed border-border p-4 text-xs text-muted-foreground">
                暂无待确认草稿。可在画布或通过 Agent 调用 <code>canvas_publish</code> 自动生成符合平台字数上限的标题、文案与话题并填入此处。
              </div>
            )}

            <div className="space-y-1.5 pt-2">
              {pubStatus.recentTasks.map((t) => (
                <div key={t.id} className="rounded-lg border border-border px-3 py-2 text-xs">
                  <div className="flex justify-between font-medium">
                    <span>[{t.platform.toUpperCase()}] {t.title || t.description.slice(0, 24)}</span>
                    <span>{t.status === 'published' ? '已发布' : '待确认'}</span>
                  </div>
                </div>
              ))}
            </div>
          </div>
        </div>
      ) : null}
    </div>
  );
}
