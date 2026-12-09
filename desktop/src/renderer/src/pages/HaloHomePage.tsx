import { useEffect, useState } from 'react';
import { Link, useNavigate } from 'react-router-dom';
import {
  ArrowUpRight,
  Clapperboard,
  Copy,
  Link2,
  Mic,
  Plus,
  Share2,
  SlidersHorizontal,
  Sparkles,
  Terminal,
} from 'lucide-react';
import { toast } from 'sonner';
import { Button } from '@infinite-canvas/plugin-sdk/ui/button';
import { cn } from '@infinite-canvas/plugin-sdk/ui/utils';
import { CanvasDeleteProjectsDialog } from '@workbench/components/canvas/canvas-delete-projects-dialog';
import { CanvasProjectCard } from '@workbench/components/canvas/canvas-project-card';
import { greeting } from '@workbench/lib/greeting';
import { useCanvasStore } from '@workbench/stores/canvas/use-canvas-store';
import { useConfigStore } from '@workbench/stores/use-config-store';
import { haloLocalApi } from '../api/client';
import { useHaloCommercialStore } from '../commercial/useHaloCommercialStore';

interface MediaCapState {
  ffmpegAvailable: boolean;
  ffprobeAvailable: boolean;
}

type HomeTab = 'canvas' | 'create' | 'replica';

const QUICK_PROMPTS = [
  '国风新茶饮 15 秒竖屏短片，微距水珠与茶汤光影',
  '三幕科幻悬疑短剧第一集分镜清单与主角设定',
  '手冲咖啡品牌故事旁白与 4 镜自然口播节奏',
  '极简工业风数码耳机产品高光旋转展示短片',
];

const STORYBOARD_TEMPLATES = [
  {
    id: 'viral-replica',
    category: '拆镜复刻',
    title: '短视频对标拆镜与改编',
    desc: '粘贴抖音、小红书或 B 站链接，自动提取镜头景别、人物构图与台词节奏',
    projectTitle: '短视频拆镜改编',
  },
  {
    id: 'narration-cut',
    category: '自然口播',
    title: '真人口播对轨成片',
    desc: '克隆个人音色驱动多镜头画面时长，句尾自动留出 0.4 秒自然呼吸气口',
    projectTitle: '真人口播短片',
  },
  {
    id: 'drama-series',
    category: '连续短剧',
    title: '多角色一致性分镜续拍',
    desc: '锁定角色服装与面部特征锚点，在无限画布串联远近景与首尾帧过渡',
    projectTitle: '连续短剧第一集',
  },
  {
    id: 'brand-tvc',
    category: '商业视觉',
    title: '产品高光 TVC 分镜',
    desc: '组合商品参考图、镜头运动提示词与多比例导出，成片直发主流平台',
    projectTitle: '品牌 TVC 分镜',
  },
];

export function HaloHomePage() {
  const navigate = useNavigate();
  const projects = useCanvasStore((s) => s.projects);
  const hydratedProjects = useCanvasStore((s) => s.hydrated);
  const createProject = useCanvasStore((s) => s.createProject);
  const openConfigDialog = useConfigStore((s) => s.openConfigDialog);

  const locale = useHaloCommercialStore((s) => s.locale);
  const mcpEndpoint = useHaloCommercialStore((s) => s.mcpEndpoint);

  const [tab, setTab] = useState<HomeTab>('canvas');
  const [composerText, setComposerText] = useState('');
  const [busy, setBusy] = useState(false);
  const [mediaCap, setMediaCap] = useState<MediaCapState | null>(null);

  useEffect(() => {
    void haloLocalApi<MediaCapState>('/api/halo/media/capabilities')
      .then((res) => setMediaCap(res))
      .catch(() => {});
  }, []);

  const isShareLink = /^https?:\/\//i.test(composerText.trim());

  const handleCreateBlankCanvas = () => {
    const nextIdx = projects.length + 1;
    const id = createProject(locale === 'en-US' ? `Canvas ${nextIdx}` : `无限画布 ${nextIdx}`);
    navigate(`/canvas/${id}`);
  };

  const handleSubmit = async () => {
    const raw = composerText.trim();
    if (!raw) {
      if (tab === 'create') {
        navigate('/create');
        return;
      }
      if (tab === 'replica') {
        navigate('/studio?tab=replica');
        return;
      }
      handleCreateBlankCanvas();
      return;
    }

    if (isShareLink || tab === 'replica') {
      if (isShareLink) {
        setBusy(true);
        try {
          await haloLocalApi('/api/halo/replica/import-link', {
            method: 'POST',
            body: { url: raw },
          });
          toast.success('已解析作品链接，进入创作工坊继续拆镜');
          navigate('/studio?tab=replica');
        } catch (err) {
          toast.error(err instanceof Error ? err.message : '链接解析失败');
        } finally {
          setBusy(false);
        }
        return;
      }
      const id = createProject(raw.slice(0, 24));
      navigate(`/canvas/${id}`);
      return;
    }

    if (tab === 'create') {
      navigate(`/create?prompt=${encodeURIComponent(raw)}&type=agent&run=1`);
      return;
    }

    const title = raw.length > 26 ? `${raw.slice(0, 26)}…` : raw;
    const id = createProject(title);
    navigate(`/canvas/${id}`);
  };

  const recentProjects = [...projects]
    .sort((a, b) => String(b.updatedAt || b.createdAt || '').localeCompare(String(a.updatedAt || a.createdAt || '')))
    .slice(0, 6);

  const copyMcpUrl = async () => {
    try {
      await navigator.clipboard.writeText(mcpEndpoint);
      toast.success(`已复制本地 MCP 地址：${mcpEndpoint}`);
    } catch {
      toast.info(mcpEndpoint);
    }
  };

  return (
    <main className="thin-scrollbar h-full overflow-y-auto bg-background bg-[radial-gradient(#e5e7eb_1px,transparent_1px)] [background-size:18px_18px] text-foreground dark:bg-[radial-gradient(rgba(237,240,247,0.09)_1px,transparent_1px)]">
      <div className="mx-auto flex w-full max-w-6xl flex-col gap-12 px-6 pb-16 pt-12 sm:pt-14">
        {/* Centered Editorial Greeting & Mode Pill Switcher */}
        <header className="mx-auto w-full max-w-3xl text-center">
          <h1 className="text-balance text-3xl font-semibold tracking-tight sm:text-[36px]">
            {locale === 'en-US' ? 'What would you like to create today?' : `${greeting()}，今天想创作什么？`}
          </h1>

          <div
            className="mt-7 inline-flex items-center rounded-full border border-border bg-foreground/[0.03] p-1"
            role="tablist"
            aria-label="创作模式"
          >
            {(
              [
                ['canvas', locale === 'en-US' ? 'Canvas' : '画布分镜'],
                ['create', locale === 'en-US' ? 'Agent Create' : '对话直出'],
                ['replica', locale === 'en-US' ? 'Video Replica' : '链接拆镜'],
              ] as const
            ).map(([key, label]) => {
              const active = tab === key;
              return (
                <button
                  key={key}
                  type="button"
                  role="tab"
                  aria-selected={active}
                  onClick={() => setTab(key)}
                  className={cn(
                    'h-9 min-w-28 cursor-pointer rounded-full px-5 text-sm transition-colors',
                    active
                      ? 'bg-foreground font-medium text-background shadow-xs'
                      : 'text-muted-foreground hover:text-foreground',
                  )}
                >
                  {label}
                </button>
              );
            })}
          </div>

          {/* Native Monochrome Composer Surface */}
          <div className="mt-6 rounded-2xl border border-border bg-card p-3.5 text-left shadow-xs transition-colors focus-within:border-foreground/30">
            <textarea
              rows={3}
              value={composerText}
              onChange={(e) => setComposerText(e.target.value)}
              onKeyDown={(e) => {
                if (e.key === 'Enter' && !e.shiftKey && !e.nativeEvent.isComposing) {
                  e.preventDefault();
                  void handleSubmit();
                }
              }}
              placeholder={
                tab === 'replica'
                  ? '粘贴抖音 / 小红书 / B站视频分享链接，自动拆解镜头景别与口播台词…'
                  : tab === 'create'
                    ? '描述你想生成的画面、分镜方案或配音旁白，交由 Agent 直接出片…'
                    : '输入短片主题新建画布（或直接粘贴视频链接一键拆镜复刻）…'
              }
              className="w-full resize-none bg-transparent px-2 py-1.5 text-sm leading-6 text-foreground placeholder:text-muted-foreground focus:outline-none"
            />

            <div className="mt-2 flex flex-wrap items-center justify-between gap-2 border-t border-border/70 pt-2.5">
              <div className="flex flex-wrap items-center gap-1.5">
                <button
                  type="button"
                  onClick={() => navigate('/prompts')}
                  className="inline-flex h-8 cursor-pointer items-center gap-1.5 rounded-lg px-2.5 text-xs text-muted-foreground transition hover:bg-foreground/[0.05] hover:text-foreground"
                >
                  <Sparkles className="size-3.5" />
                  <span>提示词库</span>
                </button>
                <button
                  type="button"
                  onClick={() => navigate('/studio?tab=replica')}
                  className="inline-flex h-8 cursor-pointer items-center gap-1.5 rounded-lg px-2.5 text-xs text-muted-foreground transition hover:bg-foreground/[0.05] hover:text-foreground"
                >
                  <Link2 className="size-3.5" />
                  <span>拆镜工坊</span>
                </button>
                <button
                  type="button"
                  onClick={() => openConfigDialog(false, 'builtin:channels')}
                  className="inline-flex h-8 cursor-pointer items-center gap-1.5 rounded-lg px-2.5 text-xs text-muted-foreground transition hover:bg-foreground/[0.05] hover:text-foreground"
                >
                  <SlidersHorizontal className="size-3.5" />
                  <span>模型渠道</span>
                </button>
              </div>

              <div className="flex items-center gap-2">
                {tab === 'canvas' && composerText.trim() && !isShareLink ? (
                  <Button
                    type="button"
                    variant="outline"
                    size="sm"
                    onClick={() =>
                      navigate(`/create?prompt=${encodeURIComponent(composerText.trim())}&type=agent&run=1`)
                    }
                  >
                    对话直出
                  </Button>
                ) : null}
                <Button type="button" size="sm" disabled={busy} onClick={() => void handleSubmit()}>
                  {isShareLink || tab === 'replica'
                    ? '解析拆镜'
                    : tab === 'create'
                      ? '开始创作'
                      : composerText.trim()
                        ? '创建并打开画布'
                        : '新建空白画布'}
                </Button>
              </div>
            </div>
          </div>

          {/* Quiet Prompt Inspiration Chips */}
          <div className="mt-4 flex flex-wrap items-center justify-center gap-2">
            {QUICK_PROMPTS.map((item) => (
              <button
                key={item}
                type="button"
                onClick={() => setComposerText(item)}
                className="cursor-pointer rounded-full border border-border bg-background/85 px-3.5 py-1.5 text-xs text-muted-foreground transition hover:border-foreground/30 hover:text-foreground"
              >
                {item}
              </button>
            ))}
          </div>
        </header>

        {/* Recent Infinite Canvas Projects — uses infinite-canvas's genuine CanvasProjectCard */}
        <section aria-labelledby="halo-home-canvases">
          <div className="flex flex-wrap items-end justify-between gap-4 border-b border-border/70 pb-4">
            <div>
              <h2 id="halo-home-canvases" className="text-lg font-semibold tracking-tight">
                {locale === 'en-US' ? 'Recent Canvases' : '最近画布'}
              </h2>
              <p className="mt-1 text-xs text-muted-foreground">
                继续编辑本地无限画布工程，节点、连线与媒体自动持久化保存
              </p>
            </div>
            <div className="flex items-center gap-2">
              <Button type="button" variant="outline" size="sm" onClick={() => navigate('/canvas')}>
                {`全部画布 (${projects.length})`}
              </Button>
              <Button type="button" size="sm" onClick={handleCreateBlankCanvas}>
                <Plus className="size-4" />
                新建画布
              </Button>
            </div>
          </div>

          {!hydratedProjects ? (
            <p className="py-12 text-center text-sm text-muted-foreground">正在读取画布…</p>
          ) : recentProjects.length > 0 ? (
            <div className="mt-5 grid gap-5 sm:grid-cols-2 xl:grid-cols-3">
              {recentProjects.map((project) => (
                <CanvasProjectCard key={project.id} project={project} />
              ))}
            </div>
          ) : (
            <div className="mt-5 flex flex-col items-center justify-center rounded-2xl border border-dashed border-border bg-background/60 py-12 text-center">
              <p className="text-base font-medium">还没有画布工程</p>
              <p className="mt-2 text-sm text-muted-foreground">
                新建一个画布后，即可自由编排剧本、参考图、配音与视频生成节点。
              </p>
              <Button type="button" size="sm" className="mt-5" onClick={handleCreateBlankCanvas}>
                <Plus className="size-4" />
                新建画布
              </Button>
            </div>
          )}
          <CanvasDeleteProjectsDialog />
        </section>

        {/* Storyboard Starter Templates */}
        <section aria-labelledby="halo-home-templates">
          <div className="flex flex-wrap items-end justify-between gap-4 border-b border-border/70 pb-4">
            <div>
              <h2 id="halo-home-templates" className="text-lg font-semibold tracking-tight">
                分镜工作流模板
              </h2>
              <p className="mt-1 text-xs text-muted-foreground">
                按短片创作场景快速开启画布或进入专项工坊
              </p>
            </div>
            <Link
              to="/studio"
              className="inline-flex items-center gap-1 text-xs font-medium text-muted-foreground transition hover:text-foreground"
            >
              <span>打开创作工坊</span>
              <ArrowUpRight className="size-3.5" />
            </Link>
          </div>

          <div className="mt-5 grid gap-4 sm:grid-cols-2 lg:grid-cols-4">
            {STORYBOARD_TEMPLATES.map((tpl) => (
              <button
                key={tpl.id}
                type="button"
                onClick={() => {
                  if (tpl.id === 'viral-replica') {
                    navigate('/studio?tab=replica');
                    return;
                  }
                  const id = createProject(tpl.projectTitle);
                  navigate(`/canvas/${id}`);
                }}
                className="group flex cursor-pointer flex-col justify-between rounded-2xl border border-border bg-card p-5 text-left transition hover:border-foreground/30 hover:bg-foreground/[0.02]"
              >
                <div>
                  <span className="inline-block rounded-md bg-foreground/[0.06] px-2 py-0.5 text-xs font-medium text-muted-foreground">
                    {tpl.category}
                  </span>
                  <h3 className="mt-3 text-base font-semibold text-foreground">{tpl.title}</h3>
                  <p className="mt-2 text-xs leading-5 text-muted-foreground">{tpl.desc}</p>
                </div>
                <div className="mt-5 inline-flex items-center gap-1 text-xs font-medium text-foreground">
                  <span>使用模板</span>
                  <ArrowUpRight className="size-3.5 opacity-60 transition group-hover:translate-x-0.5 group-hover:-translate-y-0.5 group-hover:opacity-100" />
                </div>
              </button>
            ))}
          </div>
        </section>

        {/* Studio Tooling Strip — consistent monochrome icon vocabulary */}
        <section className="grid gap-4 sm:grid-cols-3">
          <Link
            to="/studio?tab=replica"
            className="flex items-start gap-3.5 rounded-2xl border border-border bg-card p-5 transition-colors hover:border-foreground/25 hover:bg-foreground/[0.015]"
          >
            <span className="grid size-9 shrink-0 place-items-center rounded-xl border border-border/80 bg-foreground/[0.03] text-foreground">
              <Clapperboard className="size-[18px]" />
            </span>
            <div>
              <div className="text-sm font-semibold">视频拆镜与口播合成</div>
              <p className="mt-1 text-xs leading-5 text-muted-foreground">
                提取对标视频镜头结构，按每句配音时长自动对齐裁剪成片
              </p>
            </div>
          </Link>

          <Link
            to="/studio?tab=voice"
            className="flex items-start gap-3.5 rounded-2xl border border-border bg-card p-5 transition-colors hover:border-foreground/25 hover:bg-foreground/[0.015]"
          >
            <span className="grid size-9 shrink-0 place-items-center rounded-xl border border-border/80 bg-foreground/[0.03] text-foreground">
              <Mic className="size-[18px]" />
            </span>
            <div>
              <div className="text-sm font-semibold">个人音色库与配音</div>
              <p className="mt-1 text-xs leading-5 text-muted-foreground">
                管理「我的声音」参考样本，生成旁白并自动写入精确毫秒时长
              </p>
            </div>
          </Link>

          <Link
            to="/studio?tab=publisher"
            className="flex items-start gap-3.5 rounded-2xl border border-border bg-card p-5 transition-colors hover:border-foreground/25 hover:bg-foreground/[0.015]"
          >
            <span className="grid size-9 shrink-0 place-items-center rounded-xl border border-border/80 bg-foreground/[0.03] text-foreground">
              <Share2 className="size-[18px]" />
            </span>
            <div>
              <div className="text-sm font-semibold">多平台成片分发</div>
              <p className="mt-1 text-xs leading-5 text-muted-foreground">
                按平台标题与字数规范校验草稿，一键分发至抖音、小红书、B 站
              </p>
            </div>
          </Link>
        </section>

        {/* Quiet Hairline Footer */}
        <footer className="flex flex-wrap items-center justify-between gap-3 border-t border-border/70 pt-5 text-xs text-muted-foreground">
          <span>
            {mediaCap?.ffmpegAvailable
              ? '本地 FFmpeg 音画合成引擎已就绪'
              : '本地画布数据库与媒体存储运行中'}
          </span>

          <div className="flex flex-wrap items-center gap-2">
            <Button
              type="button"
              variant="ghost"
              size="sm"
              onClick={() => openConfigDialog(false, 'builtin:external-agent')}
            >
              <Terminal className="size-3.5" />
              <span>MCP 接入设置</span>
            </Button>
            <Button type="button" variant="outline" size="sm" onClick={() => void copyMcpUrl()}>
              <span>复制本机 MCP 地址</span>
              <Copy className="size-3 opacity-60" />
            </Button>
          </div>
        </footer>
      </div>
    </main>
  );
}
