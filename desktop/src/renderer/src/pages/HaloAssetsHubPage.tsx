import { useCallback, useEffect, useMemo, useRef, useState, useSyncExternalStore } from 'react';
import { useNavigate, useSearchParams } from 'react-router-dom';
import {
  ArrowUpRight,
  Clapperboard,
  Images,
  Mic,
  Plus,
  SlidersHorizontal,
  Sparkles,
  Trash2,
  Upload,
  UserRoundCheck,
} from 'lucide-react';
import { toast } from 'sonner';
import { Button } from '@infinite-canvas/plugin-sdk/ui/button';
import { Input } from '@infinite-canvas/plugin-sdk/ui/input';
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from '@infinite-canvas/plugin-sdk/ui/select';
import { cn } from '@infinite-canvas/plugin-sdk/ui/utils';
import AssetsPage from '@infinite-canvas/workbench/pages/assets';
import { saveMediaAsset } from '@workbench/services/asset-upload';
import {
  getImagePreviewRevision,
  loadImagePreview,
  subscribeImagePreviews,
} from '@workbench/services/image-storage';
import { assetCoverUrl, useAssetStore, type Asset } from '@workbench/stores/use-asset-store';
import { useConfigStore } from '@workbench/stores/use-config-store';
import { haloLocalApi, haloLocalUploadBinary } from '../api/client';

type AssetsHubTab = 'media' | 'anchors' | 'voices';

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

function normalizeAssetsTab(raw: string | null): AssetsHubTab {
  if (raw === 'anchors' || raw === 'voices') return raw;
  if (raw === 'voice') return 'voices';
  return 'media';
}

function formatModelLabel(item: ChannelModelOption): string {
  return `${item.model}（${item.isOfficial ? '哈喽官方云端' : item.channelName}）`;
}

function AnchorPreviewThumb({ asset }: { asset: Asset }) {
  useSyncExternalStore(subscribeImagePreviews, getImagePreviewRevision);
  useEffect(() => {
    if (asset.kind === 'image') {
      void loadImagePreview(asset.data.storageKey);
    }
  }, [asset]);
  const url = assetCoverUrl(asset);
  if (!url) {
    return (
      <div className="flex aspect-[4/3] w-full items-center justify-center bg-stone-200/60 text-xs text-stone-500 dark:bg-white/5">
        加载预览…
      </div>
    );
  }
  return <img src={url} alt={asset.title} className="aspect-[4/3] w-full object-cover" />;
}

export function HaloAssetsHubPage() {
  const navigate = useNavigate();
  const [searchParams, setSearchParams] = useSearchParams();
  const [activeTab, setActiveTab] = useState<AssetsHubTab>(() =>
    normalizeAssetsTab(searchParams.get('tab')),
  );

  useEffect(() => {
    setActiveTab(normalizeAssetsTab(searchParams.get('tab')));
  }, [searchParams]);

  const switchTab = (tab: AssetsHubTab) => {
    setActiveTab(tab);
    if (tab === 'media') {
      setSearchParams({}, { replace: true });
    } else {
      setSearchParams({ tab }, { replace: true });
    }
  };

  return (
    <div className="flex h-full flex-col overflow-hidden bg-background text-foreground">
      {/* Borderless top segmented pill bar — no stacked horizontal divider lines */}
      <div className="flex shrink-0 items-center justify-between gap-3 px-6 pt-2 pb-1">
        <div
          className="inline-flex items-center rounded-full border border-border bg-foreground/[0.03] p-1"
          role="tablist"
          aria-label="资产分类"
        >
          {(
            [
              ['media', '媒体文件', Images],
              ['anchors', '角色与商品锚点', UserRoundCheck],
              ['voices', '音色与克隆', Mic],
            ] as const
          ).map(([key, label, Icon]) => {
            const active = activeTab === key;
            return (
              <button
                key={key}
                type="button"
                role="tab"
                aria-selected={active}
                onClick={() => switchTab(key)}
                className={cn(
                  'inline-flex h-7 cursor-pointer items-center gap-1.5 rounded-full px-3.5 text-xs transition-colors',
                  active
                    ? 'bg-foreground font-medium text-background shadow-2xs'
                    : 'text-muted-foreground hover:text-foreground',
                )}
              >
                <Icon className="size-3.5" />
                <span>{label}</span>
              </button>
            );
          })}
        </div>
      </div>

      <div className="min-h-0 flex-1 overflow-hidden">
        {activeTab === 'media' ? (
          <AssetsPage />
        ) : activeTab === 'anchors' ? (
          <VisualAnchorsPanel
            onShootWithAnchor={(anchorId) =>
              navigate(`/?anchor=${encodeURIComponent(anchorId)}`)
            }
          />
        ) : (
          <VoiceStudioPanel />
        )}
      </div>
    </div>
  );
}

function VisualAnchorsPanel({ onShootWithAnchor }: { onShootWithAnchor: (id: string) => void }) {
  const assets = useAssetStore((s) => s.assets);
  const updateAsset = useAssetStore((s) => s.updateAsset);
  const fileInputRef = useRef<HTMLInputElement>(null);

  const [anchorName, setAnchorName] = useState('');
  const [anchorType, setAnchorType] = useState<'character' | 'product' | 'scene'>('character');
  const [anchorTrait, setAnchorTrait] = useState('');
  const [uploading, setUploading] = useState(false);

  const imageAssets = useMemo(() => assets.filter((a) => a.kind === 'image'), [assets]);
  const anchorAssets = useMemo(
    () => imageAssets.filter((a) => Boolean(a.metadata?.haloAnchor)),
    [imageAssets],
  );
  const nonAnchorImages = useMemo(
    () => imageAssets.filter((a) => !a.metadata?.haloAnchor).slice(0, 6),
    [imageAssets],
  );

  const handleUploadAnchor = async (file?: File) => {
    if (!file) return;
    setUploading(true);
    try {
      const cleanTitle =
        anchorName.trim() || file.name.replace(/\.[^.]+$/, '') || '未命名视觉锚点';
      const trait =
        anchorTrait.trim() ||
        (anchorType === 'product'
          ? '保持商品外观结构、材质反光与包装标识严格一致'
          : anchorType === 'scene'
            ? '保持空间建筑布局、主光源色温与环境影调一致'
            : '保持人物五官轮廓、发型发色与服装造型严格一致');
      await saveMediaAsset(file, 'image', {
        title: cleanTitle,
        source: '一致性锚点',
        note: trait,
        metadata: {
          haloAnchor: true,
          anchorCategory: anchorType,
          visualPromptLock: trait,
        },
      });
      setAnchorName('');
      setAnchorTrait('');
      toast.success(`已创建视觉锚点：${cleanTitle}`);
    } catch (err) {
      toast.error(err instanceof Error ? err.message : '锚点图片保存失败');
    } finally {
      setUploading(false);
    }
  };

  const promoteExistingImage = (asset: Asset) => {
    updateAsset(asset.id, {
      source: '一致性锚点',
      metadata: {
        ...asset.metadata,
        haloAnchor: true,
        anchorCategory: 'character',
        visualPromptLock: asset.note || '保持主体外观特征、材质与造型跨镜头一致',
      },
    });
    toast.success(`已将「${asset.title}」设为一致性锚点`);
  };

  const unmarkAnchor = (asset: Asset) => {
    const nextMeta = { ...asset.metadata };
    delete nextMeta.haloAnchor;
    updateAsset(asset.id, { metadata: nextMeta });
    toast.success('已移出锚点列表');
  };

  return (
    <div className="thin-scrollbar h-full overflow-y-auto px-6 py-6">
      <div className="mx-auto flex max-w-6xl flex-col gap-7">
        <section className="rounded-2xl bg-[#f1eee8] p-5 dark:bg-white/[0.045]">
          <h2 className="text-base font-semibold">新建角色 / 商品一致性锚点</h2>
          <p className="mt-1 text-xs text-stone-600 dark:text-stone-400">
            上传主角定妆照或商品白底图，AI 导演建画布时会自动将其作为左侧基准节点扇出连线，避免跨镜头形象漂移。
          </p>

          <div className="mt-4 grid gap-2.5 sm:grid-cols-[150px_220px_minmax(0,1fr)_auto]">
            <Select
              value={anchorType}
              onValueChange={(v) => setAnchorType(v as typeof anchorType)}
            >
              <SelectTrigger className="w-full bg-background">
                <SelectValue />
              </SelectTrigger>
              <SelectContent>
                <SelectItem value="character">主角人物</SelectItem>
                <SelectItem value="product">电商商品</SelectItem>
                <SelectItem value="scene">固定场景</SelectItem>
              </SelectContent>
            </Select>

            <Input
              className="bg-background"
              value={anchorName}
              onChange={(e) => setAnchorName(e.target.value)}
              placeholder="锚点名称（如：冷萃茶瓶）"
            />

            <Input
              className="bg-background"
              value={anchorTrait}
              onChange={(e) => setAnchorTrait(e.target.value)}
              placeholder="特征锁定说明（选填）"
            />

            <input
              ref={fileInputRef}
              type="file"
              accept="image/*"
              className="hidden"
              onChange={(e) => {
                const file = e.target.files?.[0];
                e.target.value = '';
                void handleUploadAnchor(file);
              }}
            />
            <Button
              type="button"
              disabled={uploading}
              onClick={() => fileInputRef.current?.click()}
            >
              <Plus className="size-4" />
              <span>{uploading ? '保存中…' : '上传参考图'}</span>
            </Button>
          </div>
        </section>

        <section className="space-y-3.5">
          <h3 className="text-sm font-semibold">已固化锚点 ({anchorAssets.length})</h3>

          {anchorAssets.length > 0 ? (
            <div className="grid gap-4 sm:grid-cols-2 lg:grid-cols-3">
              {anchorAssets.map((item) => {
                const cat = String(item.metadata?.anchorCategory || 'character');
                const catLabel =
                  cat === 'product' ? '商品锚点' : cat === 'scene' ? '场景锚点' : '角色锚点';
                const lockText = String(
                  item.metadata?.visualPromptLock || item.note || '保持主体特征跨镜头一致',
                );
                return (
                  <div
                    key={item.id}
                    className="flex flex-col overflow-hidden rounded-2xl bg-[#f1eee8] p-3 transition hover:bg-[#ebe6dc] dark:bg-white/[0.045] dark:hover:bg-white/[0.075]"
                  >
                    <div className="overflow-hidden rounded-xl">
                      <AnchorPreviewThumb asset={item} />
                    </div>
                    <div className="flex flex-1 flex-col justify-between gap-3 px-1 pt-3">
                      <div>
                        <div className="flex items-center justify-between gap-2">
                          <span className="truncate text-sm font-semibold">{item.title}</span>
                          <span className="shrink-0 rounded bg-background/80 px-2 py-0.5 text-[11px] text-stone-600 dark:text-stone-300">
                            {catLabel}
                          </span>
                        </div>
                        <p className="mt-1 line-clamp-2 text-xs leading-5 text-stone-600 dark:text-stone-400">
                          {lockText}
                        </p>
                      </div>

                      <div className="flex items-center justify-between gap-2">
                        <Button
                          type="button"
                          size="xs"
                          className="flex-1"
                          onClick={() => onShootWithAnchor(item.id)}
                        >
                          <Clapperboard className="size-3.5" />
                          <span>带入首页开拍</span>
                        </Button>
                        <Button
                          type="button"
                          size="icon-xs"
                          variant="ghost"
                          title="移出锚点列表"
                          onClick={() => unmarkAnchor(item)}
                        >
                          <Trash2 className="size-3.5" />
                        </Button>
                      </div>
                    </div>
                  </div>
                );
              })}
            </div>
          ) : (
            <div className="rounded-2xl bg-[#f1eee8] px-6 py-12 text-center dark:bg-white/[0.04]">
              <UserRoundCheck className="mx-auto size-7 text-stone-400" />
              <div className="mt-2.5 text-sm font-medium">暂未设置角色或商品锚点</div>
              <p className="mx-auto mt-1 max-w-md text-xs leading-5 text-stone-500">
                点击上方「上传参考图」，或从下方近期图片资产中一键升级为锚点。
              </p>
            </div>
          )}
        </section>

        {nonAnchorImages.length > 0 ? (
          <section className="space-y-3">
            <h3 className="text-xs font-medium text-stone-500">从近期图片快速设为锚点</h3>
            <div className="grid gap-3 sm:grid-cols-3 lg:grid-cols-6">
              {nonAnchorImages.map((img) => (
                <div
                  key={img.id}
                  className="overflow-hidden rounded-xl bg-[#f1eee8] p-2 dark:bg-white/[0.045]"
                >
                  <div className="overflow-hidden rounded-lg">
                    <AnchorPreviewThumb asset={img} />
                  </div>
                  <div className="pt-2">
                    <div className="truncate text-xs font-medium">{img.title}</div>
                    <Button
                      type="button"
                      variant="outline"
                      size="xs"
                      className="mt-1.5 w-full bg-background"
                      onClick={() => promoteExistingImage(img)}
                    >
                      <Sparkles className="size-3" />
                      <span>设为锚点</span>
                    </Button>
                  </div>
                </div>
              ))}
            </div>
          </section>
        ) : null}
      </div>
    </div>
  );
}

function VoiceStudioPanel() {
  const isConfigOpen = useConfigStore((s) => s.isConfigOpen);
  const openConfigDialog = useConfigStore((s) => s.openConfigDialog);
  const sampleFileRef = useRef<HTMLInputElement>(null);

  const [busy, setBusy] = useState(false);
  const [voiceStatus, setVoiceStatus] = useState<VoiceStatus | null>(null);
  const [newVoiceName, setNewVoiceName] = useState('');
  const [newVoiceParam, setNewVoiceParam] = useState('');
  const [uploadedSampleKey, setUploadedSampleKey] = useState('');
  const [uploadedSampleName, setUploadedSampleName] = useState('');
  const [voiceConsent, setVoiceConsent] = useState(true);
  const [ttsSpeed, setTtsSpeed] = useState('1.0');
  const [ttsSampleText, setTtsSampleText] = useState(
    '欢迎使用哈喽画布多角色配音工坊，一句旁白即可自动对轨画布分镜时长。',
  );
  const [lastAudioKey, setLastAudioKey] = useState('');
  const [lastAudioMeta, setLastAudioMeta] = useState<{
    model: string;
    channel: string;
    durationMs: number;
  } | null>(null);

  const reloadVoices = useCallback(async () => {
    try {
      const vs = await haloLocalApi<VoiceStatus>('/api/halo/voice/status');
      setVoiceStatus(vs);
    } catch {
      // Best-effort hydration
    }
  }, []);

  useEffect(() => {
    void reloadVoices();
  }, [reloadVoices]);

  const prevConfigOpen = useRef(isConfigOpen);
  useEffect(() => {
    if (prevConfigOpen.current && !isConfigOpen) {
      void reloadVoices();
    }
    prevConfigOpen.current = isConfigOpen;
  }, [isConfigOpen, reloadVoices]);

  useEffect(() => {
    const onReload = () => void reloadVoices();
    window.addEventListener('halocanvas:channels-reload', onReload);
    return () => window.removeEventListener('halocanvas:channels-reload', onReload);
  }, [reloadVoices]);

  const audioModels = voiceStatus?.availableAudioModels ?? [];
  const openChannelSettings = () => openConfigDialog(false, 'builtin:channels');

  return (
    <div className="thin-scrollbar h-full overflow-y-auto px-6 py-6">
      <div className="mx-auto grid max-w-6xl gap-5 md:grid-cols-2">
        <section className="space-y-4 rounded-2xl bg-[#f1eee8] p-6 dark:bg-white/[0.045]">
          <div>
            <h2 className="text-base font-semibold">个人与角色音色库</h2>
            <p className="mt-1 text-xs leading-5 text-stone-600 dark:text-stone-400">
              保存常用音色标识或上传 10–30 秒干净人声样本进行零样本声音克隆；设为默认后画布配音将自动沿用该声线。
            </p>
          </div>

          <div className="grid gap-2.5 sm:grid-cols-2">
            <Input
              className="bg-background"
              value={newVoiceName}
              onChange={(e) => setNewVoiceName(e.target.value)}
              placeholder="音色名称（如：沉稳男声）"
            />
            <Input
              className="bg-background"
              value={newVoiceParam}
              onChange={(e) => setNewVoiceParam(e.target.value)}
              placeholder="音色 ID（选填，如 alloy）"
            />
          </div>

          <div className="flex flex-wrap items-center justify-between gap-2">
            <div>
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
                    toast.success('参考录音已保存');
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
                className="bg-background"
                disabled={busy}
                onClick={() => sampleFileRef.current?.click()}
              >
                <Upload className="size-3.5" />
                <span>
                  {uploadedSampleName ? `已选：${uploadedSampleName}` : '上传克隆参考干声'}
                </span>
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
                  await reloadVoices();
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

          <label className="flex items-center gap-2 text-xs text-stone-600 dark:text-stone-400">
            <input
              type="checkbox"
              className="accent-stone-950 dark:accent-stone-100"
              checked={voiceConsent}
              onChange={(e) => setVoiceConsent(e.target.checked)}
            />
            确认参考音频为本人录制或已获权利人明确授权
          </label>

          <div className="space-y-2 pt-1">
            {(voiceStatus?.voices ?? []).map((v) => (
              <div
                key={v.id}
                className="flex items-center justify-between gap-2 rounded-xl bg-background/85 px-3.5 py-2.5 text-sm dark:bg-white/[0.05]"
              >
                <div className="min-w-0">
                  <div className="truncate font-medium">{v.name}</div>
                  <div className="truncate text-xs text-muted-foreground">
                    {[
                      v.voiceParam ? `ID: ${v.voiceParam}` : '默认声线',
                      v.sampleStorageKey ? '含克隆样本' : null,
                    ]
                      .filter(Boolean)
                      .join(' · ')}
                  </div>
                </div>
                <div className="flex shrink-0 items-center gap-1.5">
                  <Button
                    type="button"
                    size="xs"
                    variant={voiceStatus?.selectedVoiceId === v.id ? 'default' : 'outline'}
                    onClick={async () => {
                      await haloLocalApi('/api/halo/voice/select', {
                        method: 'POST',
                        body: { voiceId: v.id },
                      });
                      await reloadVoices();
                      toast.success(`已设为默认音色：${v.name}`);
                    }}
                  >
                    {voiceStatus?.selectedVoiceId === v.id ? '默认' : '设为默认'}
                  </Button>
                  {(voiceStatus?.voices.length ?? 0) > 1 ? (
                    <Button
                      type="button"
                      size="icon-xs"
                      variant="ghost"
                      aria-label="删除音色"
                      onClick={async () => {
                        await haloLocalApi(
                          `/api/halo/voice/profiles/${encodeURIComponent(v.id)}`,
                          { method: 'DELETE' },
                        );
                        await reloadVoices();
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

        <section className="space-y-4 rounded-2xl bg-[#f1eee8] p-6 dark:bg-white/[0.045]">
          <div className="flex flex-wrap items-start justify-between gap-2">
            <div>
              <h2 className="text-base font-semibold">在线配音试听</h2>
              <p className="mt-1 text-xs leading-5 text-stone-600 dark:text-stone-400">
                支持官方云端配音通道，或切换为「设置 ➔ 模型渠道」中自配的 TTS 服务。
              </p>
            </div>
            <Button type="button" variant="ghost" size="sm" onClick={openChannelSettings}>
              <SlidersHorizontal className="size-3.5" />
              <span>配音渠道</span>
            </Button>
          </div>

          {audioModels.length > 0 && voiceStatus ? (
            <>
              <div className="grid gap-3 sm:grid-cols-[minmax(0,1fr)_136px]">
                <div className="space-y-1.5">
                  <span className="text-xs font-medium text-stone-600 dark:text-stone-400">
                    配音模型
                  </span>
                  <Select
                    value={voiceStatus.selectedAudioModel}
                    onValueChange={async (val) => {
                      await haloLocalApi('/api/halo/voice/select-model', {
                        method: 'POST',
                        body: { modelValue: val },
                      });
                      await reloadVoices();
                    }}
                  >
                    <SelectTrigger className="w-full bg-background">
                      <SelectValue />
                    </SelectTrigger>
                    <SelectContent>
                      {audioModels.map((m) => (
                        <SelectItem key={m.value} value={m.value}>
                          {formatModelLabel(m)}
                        </SelectItem>
                      ))}
                    </SelectContent>
                  </Select>
                </div>

                <div className="space-y-1.5">
                  <span className="text-xs font-medium text-stone-600 dark:text-stone-400">
                    朗读语速
                  </span>
                  <Select value={ttsSpeed} onValueChange={setTtsSpeed}>
                    <SelectTrigger className="w-full bg-background">
                      <SelectValue />
                    </SelectTrigger>
                    <SelectContent>
                      <SelectItem value="0.85">0.85x 舒缓</SelectItem>
                      <SelectItem value="1.0">1.0x 自然</SelectItem>
                      <SelectItem value="1.15">1.15x 明快</SelectItem>
                      <SelectItem value="1.3">1.3x 紧凑</SelectItem>
                    </SelectContent>
                  </Select>
                </div>
              </div>

              <textarea
                className="min-h-[112px] w-full rounded-xl border border-input bg-background p-3 text-sm leading-6 outline-none focus-visible:border-ring"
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
                      toast.success(`配音已生成（${(res.durationMs / 1000).toFixed(1)}s）`);
                    } catch (err) {
                      toast.error(err instanceof Error ? err.message : String(err));
                    } finally {
                      setBusy(false);
                    }
                  }}
                >
                  {busy ? '正在合成…' : '合成试听音频'}
                </Button>

                {lastAudioMeta ? (
                  <span className="text-xs tabular-nums text-muted-foreground">
                    {`${lastAudioMeta.model} · ${(lastAudioMeta.durationMs / 1000).toFixed(1)}s`}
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
            <div className="flex flex-col items-center justify-center gap-3 rounded-xl bg-background/80 px-6 py-12 text-center dark:bg-white/[0.04]">
              <Mic className="size-7 text-stone-400" />
              <div className="space-y-1">
                <div className="text-sm font-medium">当前暂无就绪的配音渠道</div>
                <p className="max-w-sm text-xs leading-5 text-stone-500">
                  可在「设置 ➔ 模型渠道」添加自有配音服务，或在运营后台启用官方配音模型。
                </p>
              </div>
              <Button type="button" size="sm" onClick={openChannelSettings}>
                <span>前往配置配音渠道</span>
                <ArrowUpRight className="size-3.5" />
              </Button>
            </div>
          )}
        </section>
      </div>
    </div>
  );
}
