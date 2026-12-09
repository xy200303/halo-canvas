import { useCallback, useEffect, useRef, useState } from 'react';
import { useSearchParams } from 'react-router-dom';
import {
  ArrowUpRight,
  CloudDownload,
  CloudUpload,
  HardDrive,
  HardDriveDownload,
  Mic,
  Scissors,
  Share2,
  SlidersHorizontal,
  Trash2,
  Upload,
} from 'lucide-react';
import { toast } from 'sonner';
import { Button } from '@infinite-canvas/plugin-sdk/ui/button';
import { Input } from '@infinite-canvas/plugin-sdk/ui/input';
import { cn } from '@infinite-canvas/plugin-sdk/ui/utils';
import { useCanvasStore } from '@workbench/stores/canvas/use-canvas-store';
import { useConfigStore } from '@workbench/stores/use-config-store';
import { haloLocalApi, haloLocalUploadBinary } from '../api/client';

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

interface ChannelModelOption {
  value: string;
  groupId: string;
  channelId: string;
  channelName: string;
  groupName: string;
  model: string;
  capability: 'audio' | 'text' | 'image' | 'video';
  scriptId: string;
  isOfficial: boolean;
}

interface VoiceProfileItem {
  id: string;
  name: string;
  voiceParam?: string;
  sampleStorageKey?: string;
  createdAt: string;
}

interface VoiceStatus {
  voices: VoiceProfileItem[];
  selectedVoiceId: string;
  selectedAudioModel: string;
  availableAudioModels: ChannelModelOption[];
  availableTextModels: ChannelModelOption[];
}

interface BackupItem {
  dateFolder: string;
  projectCount: number;
  totalBytes: number;
}

interface CloudProjectItem {
  id: string;
  title: string;
  node_count: number;
  version: number;
  size_bytes: number;
  updated_at: string;
}

type StudioTab = 'replica' | 'voice' | 'backup' | 'publisher';

function normalizeStudioTab(raw: string | null): StudioTab {
  if (raw === 'voice' || raw === 'backup' || raw === 'publisher') return raw;
  if (raw === 'pool') return 'backup';
  if (raw === 'publish') return 'publisher';
  return 'replica';
}

function formatModelLabel(item: ChannelModelOption): string {
  return `${item.model}（${item.isOfficial ? '哈喽官方云端' : item.channelName}）`;
}

const STUDIO_SELECT_CLASS =
  'h-9 w-full cursor-pointer rounded-lg border border-border bg-background px-3 text-sm font-normal text-foreground transition-colors outline-none hover:border-foreground/25 focus:border-foreground/45';

export function HaloStudioPage() {
  const [searchParams, setSearchParams] = useSearchParams();
  const [activeTab, setActiveTab] = useState<StudioTab>(() => normalizeStudioTab(searchParams.get('tab')));
  const [busy, setBusy] = useState(false);

  const isConfigOpen = useConfigStore((s) => s.isConfigOpen);
  const openConfigDialog = useConfigStore((s) => s.openConfigDialog);

  useEffect(() => {
    setActiveTab(normalizeStudioTab(searchParams.get('tab')));
  }, [searchParams]);

  // Replica & Speech-Led state
  const [shareUrl, setShareUrl] = useState('');
  const [importedSummary, setImportedSummary] = useState('');
  const [scriptText, setScriptText] = useState(
    '第一镜：凌晨四点的城市街头，霓虹灯倒映在潮湿路面。\n第二镜：主角推开咖啡馆木门，暖光洒在肩头。\n第三镜：特写手冲咖啡升起热气，节奏沉稳治愈。',
  );
  const [selectedTextModel, setSelectedTextModel] = useState('');
  const [replicaShots, setReplicaShots] = useState<Array<{ shotIndex: number; narrationText: string; visualPrompt: string }>>([]);
  const [ffmpegReady, setFfmpegReady] = useState<boolean | null>(null);

  // Voice & Dubbing state
  const [voiceStatus, setVoiceStatus] = useState<VoiceStatus | null>(null);
  const [newVoiceName, setNewVoiceName] = useState('');
  const [newVoiceParam, setNewVoiceParam] = useState('');
  const [uploadedSampleKey, setUploadedSampleKey] = useState('');
  const [uploadedSampleName, setUploadedSampleName] = useState('');
  const [voiceConsent, setVoiceConsent] = useState(true);
  const [ttsSpeed, setTtsSpeed] = useState('1.0');
  const [ttsSampleText, setTtsSampleText] = useState('欢迎使用哈喽画布声音与配音，一句旁白自动对轨一段十秒分镜。');
  const [lastAudioKey, setLastAudioKey] = useState('');
  const [lastAudioMeta, setLastAudioMeta] = useState<{ model: string; channel: string; durationMs: number } | null>(null);
  const sampleFileRef = useRef<HTMLInputElement>(null);

  // Backup & Cloud Sync state
  const [backups, setBackups] = useState<BackupItem[]>([]);
  const [cloudProjects, setCloudProjects] = useState<CloudProjectItem[]>([]);

  // Publisher state
  const [pubStatus, setPubStatus] = useState<PublisherStatus | null>(null);
  const [pubPlatform, setPubPlatform] = useState('douyin');
  const [pubNickname, setPubNickname] = useState('');

  const reloadAll = useCallback(async () => {
    try {
      const [ff, vs, bk, cp, pub] = await Promise.all([
        haloLocalApi<{ ffmpegAvailable: boolean }>('/api/halo/media/capabilities'),
        haloLocalApi<VoiceStatus>('/api/halo/voice/status'),
        haloLocalApi<BackupItem[]>('/api/halo/backups'),
        haloLocalApi<CloudProjectItem[]>('/api/halo/backups/cloud-projects').catch(() => [] as CloudProjectItem[]),
        haloLocalApi<PublisherStatus>('/api/halo/publisher/status'),
      ]);
      setFfmpegReady(ff.ffmpegAvailable);
      setVoiceStatus(vs);
      setSelectedTextModel((prev) => {
        if (prev === 'none') return 'none';
        if (prev && vs.availableTextModels.some((m) => m.value === prev)) return prev;
        return vs.availableTextModels[0]?.value ?? '';
      });
      setBackups(bk);
      setCloudProjects(cp);
      setPubStatus(pub);
    } catch {
      // Initial hydration best-effort
    }
  }, []);

  useEffect(() => {
    void reloadAll();
  }, [reloadAll]);

  // Refresh available channel models automatically whenever the Settings modal closes or channels reload
  const prevConfigOpen = useRef(isConfigOpen);
  useEffect(() => {
    if (prevConfigOpen.current && !isConfigOpen) {
      void reloadAll();
    }
    prevConfigOpen.current = isConfigOpen;
  }, [isConfigOpen, reloadAll]);

  useEffect(() => {
    const onReload = () => void reloadAll();
    window.addEventListener('halocanvas:channels-reload', onReload);
    return () => window.removeEventListener('halocanvas:channels-reload', onReload);
  }, [reloadAll]);

  const audioModels = voiceStatus?.availableAudioModels ?? [];
  const textModels = voiceStatus?.availableTextModels ?? [];
  const openChannelSettings = () => openConfigDialog(false, 'builtin:channels');

  return (
    <main className="thin-scrollbar h-full overflow-y-auto bg-background text-foreground">
      <div className="mx-auto flex w-full max-w-6xl flex-col gap-8 px-6 py-10">
        {/* Studio Page Header — Direct Heading + Inline Engine Status Pill */}
        <header className="flex flex-wrap items-center justify-between gap-4 border-b border-border/70 pb-6">
          <div className="flex flex-wrap items-center gap-3">
            <h1 className="text-2xl font-semibold tracking-tight sm:text-[28px]">分镜复刻与配音发布</h1>
            {ffmpegReady !== null ? (
              <span
                className={cn(
                  'inline-flex items-center gap-1.5 rounded-full px-2.5 py-0.5 text-xs font-medium',
                  ffmpegReady
                    ? 'bg-emerald-500/10 text-emerald-600 dark:text-emerald-400'
                    : 'bg-foreground/[0.06] text-muted-foreground',
                )}
              >
                <span
                  aria-hidden="true"
                  className={cn('size-1.5 rounded-full', ffmpegReady ? 'bg-emerald-500' : 'bg-muted-foreground/60')}
                />
                {ffmpegReady ? '本地 FFmpeg 已就绪' : 'FFmpeg 按需检测'}
              </span>
            ) : null}
          </div>

          <div
            className="inline-flex flex-wrap items-center rounded-full border border-border bg-foreground/[0.03] p-1"
            role="tablist"
            aria-label="创作工坊模块"
          >
            {(
              [
                ['replica', '拆镜复刻', Scissors],
                ['voice', '声音与配音', Mic],
                ['backup', '备份与云同步', HardDrive],
                ['publisher', '多平台发布', Share2],
              ] as const
            ).map(([key, label, Icon]) => {
              const active = activeTab === key;
              return (
                <button
                  key={key}
                  type="button"
                  role="tab"
                  aria-selected={active}
                  onClick={() => {
                    setActiveTab(key);
                    setSearchParams({ tab: key }, { replace: true });
                  }}
                  className={cn(
                    'inline-flex h-9 cursor-pointer items-center gap-1.5 rounded-full px-4 text-sm transition-colors',
                    active
                      ? 'bg-foreground font-medium text-background shadow-xs'
                      : 'text-muted-foreground hover:text-foreground',
                  )}
                >
                  <Icon className="size-3.5" />
                  <span>{label}</span>
                </button>
              );
            })}
          </div>
        </header>

        {/* 1. 拆镜复刻 */}
        {activeTab === 'replica' ? (
          <div className="grid gap-5 md:grid-cols-2">
            <section className="space-y-4 rounded-2xl border border-border bg-card p-6">
              <div>
                <h2 className="text-base font-semibold">分享链接解析导入</h2>
                <p className="mt-1 text-xs text-muted-foreground">
                  支持抖音、小红书、B 站、YouTube、X 等视频链接或口令文本。
                </p>
              </div>
              <div className="flex gap-2">
                <Input
                  value={shareUrl}
                  onChange={(e) => setShareUrl(e.target.value)}
                  placeholder="粘贴视频分享口令或 https:// 链接…"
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
                      toast.success('链接解析完成，可在画布中直接落盘为视频节点');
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
                <pre className="whitespace-pre-wrap rounded-xl bg-muted p-3.5 text-xs leading-5">
                  {importedSummary}
                </pre>
              ) : null}

              <p className="text-xs leading-5 text-muted-foreground">
                自然口播对轨：单句旁白建议控制在 35–40 字（9 秒内），配音与 10 秒视频并发生成；合成时默认按配音时长加 0.4 秒气口自动裁切画面，并混入 20% 音量背景音乐。
              </p>
            </section>

            <section className="space-y-4 rounded-2xl border border-border bg-card p-6">
              <div className="flex flex-wrap items-start justify-between gap-2">
                <div>
                  <h2 className="text-base font-semibold">台词拆镜与画面提示词生成</h2>
                  <p className="mt-1 text-xs text-muted-foreground">
                    直接调用已配置的文本模型拆解镜头提示词，也可切换为本地构图规则生成。
                  </p>
                </div>
                <Button type="button" variant="ghost" size="sm" onClick={openChannelSettings}>
                  <SlidersHorizontal className="size-3.5" />
                  <span>管理模型渠道</span>
                </Button>
              </div>

              <div className="space-y-1.5">
                <div className="text-xs font-medium text-muted-foreground">拆镜编剧模型</div>
                {textModels.length > 0 ? (
                  <select
                    className={STUDIO_SELECT_CLASS}
                    value={selectedTextModel}
                    onChange={(e) => setSelectedTextModel(e.target.value)}
                  >
                    {textModels.map((m) => (
                      <option key={m.value} value={m.value}>
                        {formatModelLabel(m)}
                      </option>
                    ))}
                    <option value="none">仅使用本地构图锚点模板（不调用大模型）</option>
                  </select>
                ) : (
                  <div className="flex flex-wrap items-center justify-between gap-2 rounded-xl border border-dashed border-border bg-background/60 px-3.5 py-2.5 text-xs text-muted-foreground">
                    <span>当前未配置文本编剧模型（默认按本地构图模板拆镜）</span>
                    <Button type="button" variant="outline" size="xs" onClick={openChannelSettings}>
                      <span>去配置文本渠道</span>
                      <ArrowUpRight className="size-3" />
                    </Button>
                  </div>
                )}
              </div>

              <textarea
                className="min-h-[112px] w-full rounded-xl border border-border bg-background p-3 text-sm leading-6 outline-none focus:border-foreground/40"
                value={scriptText}
                onChange={(e) => setScriptText(e.target.value)}
              />
              <Button
                type="button"
                disabled={busy}
                onClick={async () => {
                  setBusy(true);
                  try {
                    const lines = scriptText
                      .split('\n')
                      .map((l) => l.trim())
                      .filter(Boolean);
                    const res = await haloLocalApi<{
                      shots: Array<{ shotIndex: number; narrationText: string; visualPrompt: string }>;
                      usedModel?: string;
                    }>('/api/halo/replica/split-shots', {
                      method: 'POST',
                      body: {
                        transcriptLines: lines,
                        shotCount: lines.length || 3,
                        textModelValue: textModels.length > 0 ? selectedTextModel : 'none',
                      },
                    });
                    setReplicaShots(res.shots);
                    toast.success(
                      res.usedModel
                        ? `已通过 ${res.usedModel} 生成 ${res.shots.length} 组分镜方案`
                        : `已生成 ${res.shots.length} 组分镜方案`,
                    );
                  } catch (err) {
                    toast.error(err instanceof Error ? err.message : String(err));
                  } finally {
                    setBusy(false);
                  }
                }}
              >
                {busy ? '正在生成分镜…' : '生成分镜方案'}
              </Button>

              {replicaShots.length > 0 ? (
                <div className="max-h-60 space-y-2.5 overflow-y-auto pt-1">
                  {replicaShots.map((s) => (
                    <div key={s.shotIndex} className="rounded-xl border border-border bg-background/60 p-3 text-xs">
                      <div className="font-medium text-foreground">
                        镜头 {s.shotIndex}：{s.narrationText}
                      </div>
                      <div className="mt-1 leading-5 text-muted-foreground">{s.visualPrompt}</div>
                    </div>
                  ))}
                </div>
              ) : null}
            </section>
          </div>
        ) : null}

        {/* 2. 声音与配音（统一复用模型渠道：有官方显示官方+自配，无官方仅显示自配或引导去设置） */}
        {activeTab === 'voice' && voiceStatus ? (
          <div className="grid gap-5 md:grid-cols-2">
            <section className="space-y-4 rounded-2xl border border-border bg-card p-6">
              <div>
                <h2 className="text-base font-semibold">「我的声音」音色库</h2>
                <p className="mt-1 text-xs text-muted-foreground">
                  管理常用音色标识与个人参考录音样本；设为默认后，画布配音与 Agent 生成将自动沿用该声线。
                </p>
              </div>

              <div className="grid gap-2.5 sm:grid-cols-2">
                <Input
                  value={newVoiceName}
                  onChange={(e) => setNewVoiceName(e.target.value)}
                  placeholder="显示名称（如：创始人真人口播）…"
                />
                <Input
                  value={newVoiceParam}
                  onChange={(e) => setNewVoiceParam(e.target.value)}
                  placeholder="上游音色 ID（选填，如 alloy / female-1）…"
                />
              </div>

              <div className="flex flex-wrap items-center justify-between gap-2">
                <div className="flex items-center gap-2">
                  <input
                    ref={sampleFileRef}
                    type="file"
                    accept="audio/*,.wav,.mp3,.m4a,.flac"
                    className="hidden"
                    onChange={async (e) => {
                      const file = e.target.files?.[0];
                      e.target.value = '';
                      if (!file) return;
                      setBusy(true);
                      try {
                        const up = await haloLocalUploadBinary<{ storageKey: string }>(
                          '/api/halo/voice/upload-sample',
                          file,
                        );
                        setUploadedSampleKey(up.storageKey);
                        setUploadedSampleName(file.name);
                        toast.success('参考录音已保存，可用于支持声音复刻的模型渠道');
                      } catch (err) {
                        toast.error(err instanceof Error ? err.message : String(err));
                      } finally {
                        setBusy(false);
                      }
                    }}
                  />
                  <Button
                    type="button"
                    variant="outline"
                    size="sm"
                    disabled={busy}
                    onClick={() => sampleFileRef.current?.click()}
                  >
                    <Upload className="size-3.5" />
                    <span>{uploadedSampleName ? `已选：${uploadedSampleName}` : '上传参考录音（选填）'}</span>
                  </Button>
                </div>

                <Button
                  type="button"
                  size="sm"
                  disabled={busy || !newVoiceName.trim()}
                  onClick={async () => {
                    setBusy(true);
                    try {
                      await haloLocalApi('/api/halo/voice/profiles', {
                        method: 'POST',
                        body: {
                          name: newVoiceName,
                          voiceParam: newVoiceParam,
                          sampleStorageKey: uploadedSampleKey || undefined,
                          consentConfirmed: voiceConsent,
                        },
                      });
                      setNewVoiceName('');
                      setNewVoiceParam('');
                      setUploadedSampleKey('');
                      setUploadedSampleName('');
                      await reloadAll();
                      toast.success('已保存并设为默认音色');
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
                  className="accent-stone-950 dark:accent-stone-100"
                  checked={voiceConsent}
                  onChange={(e) => setVoiceConsent(e.target.checked)}
                />
                确认参考音频为本人录制或已获权利人明确授权
              </label>

              <div className="space-y-2 pt-1">
                {voiceStatus.voices.map((v) => (
                  <div
                    key={v.id}
                    className="flex items-center justify-between gap-2 rounded-xl border border-border bg-background/60 px-3.5 py-2.5 text-sm"
                  >
                    <div className="min-w-0">
                      <div className="truncate font-medium">{v.name}</div>
                      <div className="truncate text-xs text-muted-foreground">
                        {[
                          v.voiceParam ? `音色 ID: ${v.voiceParam}` : '默认参数',
                          v.sampleStorageKey ? '含参考录音' : null,
                        ]
                          .filter(Boolean)
                          .join(' · ')}
                      </div>
                    </div>
                    <div className="flex shrink-0 items-center gap-1.5">
                      <Button
                        type="button"
                        size="sm"
                        variant={voiceStatus.selectedVoiceId === v.id ? 'default' : 'outline'}
                        onClick={async () => {
                          await haloLocalApi('/api/halo/voice/select', { method: 'POST', body: { voiceId: v.id } });
                          await reloadAll();
                          toast.success(`已选定默认音色：${v.name}`);
                        }}
                      >
                        {voiceStatus.selectedVoiceId === v.id ? '当前默认' : '设为默认'}
                      </Button>
                      {voiceStatus.voices.length > 1 ? (
                        <Button
                          type="button"
                          size="sm"
                          variant="ghost"
                          aria-label="删除音色"
                          onClick={async () => {
                            await haloLocalApi(`/api/halo/voice/profiles/${encodeURIComponent(v.id)}`, {
                              method: 'DELETE',
                            });
                            await reloadAll();
                          }}
                        >
                          <Trash2 className="size-3.5" />
                        </Button>
                      ) : null}
                    </div>
                  </div>
                ))}
              </div>
            </section>

            <section className="space-y-4 rounded-2xl border border-border bg-card p-6">
              <div className="flex flex-wrap items-start justify-between gap-2">
                <div>
                  <h2 className="text-base font-semibold">语音合成与试听</h2>
                  <p className="mt-1 text-xs text-muted-foreground">
                    支持直接使用官方云端配音模型，或切换为你在「设置 → 模型渠道」中自配的配音服务。
                  </p>
                </div>
                <Button type="button" variant="ghost" size="sm" onClick={openChannelSettings}>
                  <SlidersHorizontal className="size-3.5" />
                  <span>配置配音渠道</span>
                </Button>
              </div>

              {audioModels.length > 0 ? (
                <>
                  <div className="grid gap-3 sm:grid-cols-[minmax(0,1fr)_128px]">
                    <label className="grid gap-1.5 text-xs font-medium text-muted-foreground">
                      配音模型
                      <select
                        className={STUDIO_SELECT_CLASS}
                        value={voiceStatus.selectedAudioModel}
                        onChange={async (e) => {
                          const val = e.target.value;
                          await haloLocalApi('/api/halo/voice/select-model', {
                            method: 'POST',
                            body: { modelValue: val },
                          });
                          await reloadAll();
                        }}
                      >
                        {audioModels.map((m) => (
                          <option key={m.value} value={m.value}>
                            {formatModelLabel(m)}
                          </option>
                        ))}
                      </select>
                    </label>

                    <label className="grid gap-1.5 text-xs font-medium text-muted-foreground">
                      朗读语速
                      <select
                        className={STUDIO_SELECT_CLASS}
                        value={ttsSpeed}
                        onChange={(e) => setTtsSpeed(e.target.value)}
                      >
                        <option value="0.85">0.85x 舒缓</option>
                        <option value="1.0">1.0x 自然</option>
                        <option value="1.15">1.15x 明快</option>
                        <option value="1.3">1.3x 紧凑</option>
                      </select>
                    </label>
                  </div>

                  <textarea
                    className="min-h-[104px] w-full rounded-xl border border-border bg-background p-3 text-sm leading-6 outline-none focus:border-foreground/40"
                    value={ttsSampleText}
                    onChange={(e) => setTtsSampleText(e.target.value)}
                  />

                  <div className="flex flex-wrap items-center justify-between gap-3">
                    <Button
                      type="button"
                      disabled={busy || !ttsSampleText.trim()}
                      onClick={async () => {
                        setBusy(true);
                        try {
                          const res = await haloLocalApi<{
                            storageKey: string;
                            durationMs: number;
                            actualModel: string;
                            actualChannel: string;
                            actualVoice: string;
                          }>('/api/halo/voice/synthesize', {
                            method: 'POST',
                            body: {
                              text: ttsSampleText,
                              modelValue: voiceStatus.selectedAudioModel,
                              speed: Number(ttsSpeed) || 1.0,
                            },
                          });
                          setLastAudioKey(res.storageKey);
                          setLastAudioMeta({
                            model: res.actualModel,
                            channel: res.actualChannel,
                            durationMs: res.durationMs,
                          });
                          toast.success(`配音已生成（${res.durationMs} ms · ${res.actualChannel}）`);
                        } catch (err) {
                          toast.error(err instanceof Error ? err.message : String(err));
                        } finally {
                          setBusy(false);
                        }
                      }}
                    >
                      {busy ? '正在合成配音…' : '合成试听音频'}
                    </Button>

                    {lastAudioMeta ? (
                      <span className="text-xs tabular-nums text-muted-foreground">
                        {`${lastAudioMeta.model}（${lastAudioMeta.channel}）· ${(lastAudioMeta.durationMs / 1000).toFixed(1)}s`}
                      </span>
                    ) : null}
                  </div>

                  {lastAudioKey ? (
                    <audio
                      controls
                      className="mt-2 h-10 w-full"
                      src={`/api/assets/media/${encodeURIComponent(lastAudioKey)}`}
                    />
                  ) : null}
                </>
              ) : (
                <div className="flex flex-col items-center justify-center gap-3 rounded-xl border border-dashed border-border bg-background/60 px-6 py-12 text-center">
                  <Mic className="size-7 text-muted-foreground/60" />
                  <div className="space-y-1">
                    <div className="text-sm font-medium">当前暂无可用的配音模型</div>
                    <p className="max-w-sm text-xs leading-5 text-muted-foreground">
                      云端未启用官方配音模型，且本地尚未添加自定义配音渠道。请在「设置 → 模型渠道」中添加语音模型（支持海螺 MiniMax、OpenAI Speech、Fish Audio 或本机 Qwen3-TTS 声音复刻预设）。
                    </p>
                  </div>
                  <Button type="button" size="sm" onClick={openChannelSettings}>
                    <span>前往设置配置配音渠道</span>
                    <ArrowUpRight className="size-3.5" />
                  </Button>
                </div>
              )}
            </section>
          </div>
        ) : null}

        {/* 3. 备份与云同步（模型渠道统一收归「设置 → 模型渠道」，此处专注画布本地快照与跨端云同步） */}
        {activeTab === 'backup' ? (
          <div className="grid gap-5 md:grid-cols-2">
            <section className="space-y-4 rounded-2xl border border-border bg-card p-6">
              <div className="flex flex-wrap items-start justify-between gap-3">
                <div>
                  <h2 className="text-base font-semibold">本机画布自动快照</h2>
                  <p className="mt-1 text-xs text-muted-foreground">
                    客户端每日启动自动备份画布拓扑 JSON，本机滚动保留最近 14 天快照。
                  </p>
                </div>
                <Button
                  type="button"
                  size="sm"
                  onClick={async () => {
                    await haloLocalApi('/api/halo/backups/run', { method: 'POST' });
                    await reloadAll();
                    toast.success('已创建本机画布备份');
                  }}
                >
                  <HardDriveDownload className="size-4" />
                  立即备份本机
                </Button>
              </div>

              <div className="space-y-2 pt-1">
                {backups.length > 0 ? (
                  backups.map((b) => (
                    <div
                      key={b.dateFolder}
                      className="flex items-center justify-between rounded-xl border border-border bg-background/60 px-3.5 py-2.5 text-sm"
                    >
                      <span className="tabular-nums">
                        {b.dateFolder} · {b.projectCount} 个工程（{(b.totalBytes / 1024).toFixed(1)} KB）
                      </span>
                      <Button
                        type="button"
                        size="sm"
                        variant="outline"
                        onClick={async () => {
                          const res = await haloLocalApi<{ restoredProjects: number }>('/api/halo/backups/restore', {
                            method: 'POST',
                            body: { dateFolder: b.dateFolder },
                          });
                          await useCanvasStore.getState().load();
                          toast.success(`已恢复 ${res.restoredProjects} 个画布工程`);
                        }}
                      >
                        恢复到本地
                      </Button>
                    </div>
                  ))
                ) : (
                  <div className="rounded-xl border border-dashed border-border p-8 text-center text-xs text-muted-foreground">
                    暂无本机历史快照，点击右上角「立即备份本机」即可生成今日快照
                  </div>
                )}
              </div>
            </section>

            <section className="space-y-4 rounded-2xl border border-border bg-card p-6">
              <div className="flex flex-wrap items-start justify-between gap-3">
                <div>
                  <h2 className="text-base font-semibold">云端画布同步与跨设备恢复</h2>
                  <p className="mt-1 text-xs text-muted-foreground">
                    仅上传轻量画布节点拓扑至哈喽云端，更换电脑登录后可一键拉取恢复。
                  </p>
                </div>
                <Button
                  type="button"
                  size="sm"
                  variant="outline"
                  onClick={async () => {
                    try {
                      const res = await haloLocalApi<{ syncedCount: number }>('/api/halo/backups/cloud-sync', {
                        method: 'POST',
                      });
                      await reloadAll();
                      toast.success(`已同步 ${res.syncedCount} 个画布拓扑至云端`);
                    } catch (err) {
                      toast.error(err instanceof Error ? err.message : String(err));
                    }
                  }}
                >
                  <CloudUpload className="size-4" />
                  同步本地画布至云端
                </Button>
              </div>

              <div className="space-y-2 pt-1">
                {cloudProjects.length > 0 ? (
                  cloudProjects.map((cp) => (
                    <div
                      key={cp.id}
                      className="flex items-center justify-between gap-2 rounded-xl border border-border bg-background/60 px-3.5 py-2.5 text-sm"
                    >
                      <div className="min-w-0">
                        <div className="truncate font-medium">{cp.title || cp.id}</div>
                        <div className="text-xs tabular-nums text-muted-foreground">
                          {`v${cp.version} · ${cp.node_count} 节点 · ${(cp.size_bytes / 1024).toFixed(1)} KB`}
                        </div>
                      </div>
                      <div className="flex shrink-0 items-center gap-1.5">
                        <Button
                          type="button"
                          size="sm"
                          variant="outline"
                          onClick={async () => {
                            try {
                              const pulled = await haloLocalApi<{ id: string; title: string }>(
                                '/api/halo/backups/cloud-pull',
                                { method: 'POST', body: { projectId: cp.id } },
                              );
                              await useCanvasStore.getState().load();
                              toast.success(`已从云端拉取画布：${pulled.title}`);
                            } catch (err) {
                              toast.error(err instanceof Error ? err.message : String(err));
                            }
                          }}
                        >
                          <CloudDownload className="size-3.5" />
                          拉取到本地
                        </Button>
                        <Button
                          type="button"
                          size="sm"
                          variant="ghost"
                          aria-label="删除云端快照"
                          onClick={async () => {
                            try {
                              await haloLocalApi(`/api/halo/backups/cloud-projects/${encodeURIComponent(cp.id)}`, {
                                method: 'DELETE',
                              });
                              await reloadAll();
                              toast.success('已删除云端画布快照');
                            } catch (err) {
                              toast.error(err instanceof Error ? err.message : String(err));
                            }
                          }}
                        >
                          <Trash2 className="size-3.5" />
                        </Button>
                      </div>
                    </div>
                  ))
                ) : (
                  <div className="rounded-xl border border-dashed border-border p-8 text-center text-xs text-muted-foreground">
                    云端暂无已同步画布，在画布中创作后可点击右上角「同步本地画布至云端」
                  </div>
                )}
              </div>
            </section>
          </div>
        ) : null}

        {/* 4. 多平台发布 */}
        {activeTab === 'publisher' && pubStatus ? (
          <div className="grid gap-5 md:grid-cols-2">
            <section className="space-y-4 rounded-2xl border border-border bg-card p-6">
              <div className="flex flex-wrap items-center justify-between gap-2">
                <div>
                  <h2 className="text-base font-semibold">创作平台账号绑定</h2>
                  <p className="mt-1 text-xs text-muted-foreground">按各平台标题与正文字数规范自动校验发布内容。</p>
                </div>
                <label className="flex items-center gap-2 text-xs text-muted-foreground">
                  <input
                    type="checkbox"
                    className="accent-stone-950 dark:accent-stone-100"
                    checked={pubStatus.allowDirectPublish}
                    onChange={async (e) => {
                      await haloLocalApi('/api/halo/publisher/settings', {
                        method: 'POST',
                        body: { allowDirectPublish: e.target.checked },
                      });
                      await reloadAll();
                    }}
                  />
                  允许 Agent 直接发布
                </label>
              </div>

              <div className="flex flex-wrap gap-2 sm:flex-nowrap">
                <select
                  className={cn(STUDIO_SELECT_CLASS, 'sm:w-64 sm:shrink-0')}
                  value={pubPlatform}
                  onChange={(e) => setPubPlatform(e.target.value)}
                >
                  {pubStatus.platforms.map((p) => (
                    <option key={p.id} value={p.id}>
                      {p.name}（标题≤{p.titleMax} · 正文≤{p.descMax}）
                    </option>
                  ))}
                </select>
                <Input
                  value={pubNickname}
                  onChange={(e) => setPubNickname(e.target.value)}
                  placeholder="创作者账号昵称…"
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
                  绑定
                </Button>
              </div>

              <div className="space-y-2 pt-1">
                {pubStatus.accounts.map((a) => (
                  <div
                    key={a.id}
                    className="flex items-center justify-between rounded-xl border border-border bg-background/60 px-3.5 py-2.5 text-sm"
                  >
                    <span>
                      [{a.platform.toUpperCase()}] {a.nickname} ({a.handle})
                    </span>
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
            </section>

            <section className="space-y-4 rounded-2xl border border-border bg-card p-6">
              <div>
                <h2 className="text-base font-semibold">待确认草稿与发布记录</h2>
                <p className="mt-1 text-xs text-muted-foreground">
                  在画布内发起发布后，可在此核对标题文案并确认推送。
                </p>
              </div>
              {pubStatus.pendingDraft ? (
                <div className="space-y-2.5 rounded-xl border border-foreground/25 bg-foreground/[0.03] p-4 text-sm">
                  <div className="font-semibold">
                    待确认：[{pubStatus.pendingDraft.platform.toUpperCase()}] {pubStatus.pendingDraft.accountNickname}
                  </div>
                  {pubStatus.pendingDraft.title ? <div>标题：{pubStatus.pendingDraft.title}</div> : null}
                  <div className="text-xs leading-5 text-muted-foreground">
                    文案：{pubStatus.pendingDraft.description}
                  </div>
                  <Button
                    type="button"
                    size="sm"
                    onClick={async () => {
                      await haloLocalApi(`/api/halo/publisher/confirm/${pubStatus.pendingDraft!.id}`, {
                        method: 'POST',
                      });
                      await reloadAll();
                      toast.success('已确认并完成发布');
                    }}
                  >
                    确认发布
                  </Button>
                </div>
              ) : (
                <div className="rounded-xl border border-dashed border-border p-6 text-center text-xs text-muted-foreground">
                  暂无待确认草稿
                </div>
              )}

              <div className="space-y-2 pt-1">
                {pubStatus.recentTasks.map((t) => (
                  <div
                    key={t.id}
                    className="flex items-center justify-between rounded-xl border border-border bg-background/60 px-3.5 py-2.5 text-sm"
                  >
                    <span className="truncate">
                      [{t.platform.toUpperCase()}] {t.title || t.description.slice(0, 24)}
                    </span>
                    <span className="shrink-0 text-xs text-muted-foreground">
                      {t.status === 'published' ? '已发布' : '待确认'}
                    </span>
                  </div>
                ))}
              </div>
            </section>
          </div>
        ) : null}
      </div>
    </main>
  );
}
