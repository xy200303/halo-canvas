import { useCallback, useEffect, useState } from 'react';
import {
  Check,
  Copy,
  CopyPlus,
  Heart,
  LoaderCircle,
  MessageCircle,
  Send,
  Share2,
  Trash2,
  X,
} from 'lucide-react';
import { Dialog } from 'radix-ui';
import { toast } from 'sonner';
import { Button } from '@infinite-canvas/plugin-sdk/ui/button';
import { cn } from '@infinite-canvas/plugin-sdk/ui/utils';
import {
  buildCommunityShareCopyText,
  fetchCommunityComments,
  postCommunityComment,
  removeCommunityComment,
  unpublishCommunityCanvas,
  type CommunityCanvasItem,
  type CommunityCommentItem,
} from './communityApi';
import { CommunityTopologyPreview } from './CommunityTopologyPreview';

function formatRelativeDate(iso: string): string {
  const ts = Date.parse(iso);
  if (!Number.isFinite(ts)) return '';
  return new Date(ts).toLocaleString('zh-CN', {
    month: '2-digit',
    day: '2-digit',
    hour: '2-digit',
    minute: '2-digit',
  });
}

export function CommunityCanvasDetailDialog({
  item,
  onClose,
  onToggleLike,
  onRemix,
  onCommentCountChange,
  onDeleted,
  remixingId,
}: {
  item: CommunityCanvasItem | null;
  onClose: () => void;
  onToggleLike: (item: CommunityCanvasItem) => void;
  onRemix: (item: CommunityCanvasItem) => void;
  onCommentCountChange: (canvasId: string, count: number) => void;
  onDeleted: (canvasId: string) => void;
  remixingId: string;
}) {
  const [comments, setComments] = useState<CommunityCommentItem[]>([]);
  const [loadingComments, setLoadingComments] = useState(false);
  const [draft, setDraft] = useState('');
  const [submitting, setSubmitting] = useState(false);
  const [copiedCode, setCopiedCode] = useState(false);
  const [unpublishing, setUnpublishing] = useState(false);

  const canvasId = item?.id ?? '';

  const loadComments = useCallback(async (id: string) => {
    if (!id) return;
    setLoadingComments(true);
    try {
      const list = await fetchCommunityComments(id);
      setComments(list);
    } catch {
      setComments([]);
    } finally {
      setLoadingComments(false);
    }
  }, []);

  useEffect(() => {
    if (canvasId) {
      setDraft('');
      setCopiedCode(false);
      void loadComments(canvasId);
    }
  }, [canvasId, loadComments]);

  const handleSendComment = async () => {
    if (!item || submitting) return;
    const text = draft.trim();
    if (!text) return;
    setSubmitting(true);
    try {
      const created = await postCommunityComment(item.id, text);
      const next = [...comments, created];
      setComments(next);
      setDraft('');
      onCommentCountChange(item.id, next.length);
    } catch (err) {
      toast.error(err instanceof Error ? err.message : '评论发送失败');
    } finally {
      setSubmitting(false);
    }
  };

  const handleDeleteComment = async (commentId: string) => {
    if (!item) return;
    try {
      await removeCommunityComment(item.id, commentId);
      const next = comments.filter((c) => c.id !== commentId);
      setComments(next);
      onCommentCountChange(item.id, next.length);
      toast.success('评论已删除');
    } catch (err) {
      toast.error(err instanceof Error ? err.message : '无法删除评论');
    }
  };

  const handleCopyShare = async () => {
    if (!item) return;
    try {
      await navigator.clipboard.writeText(buildCommunityShareCopyText(item));
      setCopiedCode(true);
      toast.success(`分享口令 ${item.share_code} 已复制`);
      window.setTimeout(() => setCopiedCode(false), 1800);
    } catch {
      toast.info(item.share_code);
    }
  };

  const handleUnpublish = async () => {
    if (!item || unpublishing) return;
    setUnpublishing(true);
    try {
      await unpublishCommunityCanvas(item.id);
      toast.success('已取消分享该画布');
      onDeleted(item.id);
      onClose();
    } catch (err) {
      toast.error(err instanceof Error ? err.message : '下架失败');
    } finally {
      setUnpublishing(false);
    }
  };

  return (
    <Dialog.Root
      open={Boolean(item)}
      onOpenChange={(open) => {
        if (!open) onClose();
      }}
    >
      {item ? (
        <Dialog.Portal>
          <Dialog.Overlay className="fixed inset-0 z-[1050] bg-black/50 backdrop-blur-[1px]" />
          <Dialog.Content
            aria-describedby={undefined}
            className="workbench-dialog fixed top-1/2 left-1/2 z-[1051] flex h-[min(640px,calc(100dvh-32px))] w-[min(960px,calc(100vw-24px))] -translate-x-1/2 -translate-y-1/2 flex-col overflow-hidden rounded-2xl bg-(--workbench-elevated-panel) text-(--workbench-elevated-text) shadow-2xl outline-none md:flex-row"
          >
            <Dialog.Close
              aria-label="关闭"
              className="absolute top-3 right-3 z-20 grid size-8 cursor-pointer place-items-center rounded-lg text-muted-foreground transition-colors hover:bg-muted hover:text-foreground"
            >
              <X className="size-4" />
            </Dialog.Close>

            {/* Left Column: Visual Cover / Authentic Spatial Topology Preview & Remix Action */}
            <div className="flex min-h-0 flex-col justify-between border-b border-stone-200/80 bg-[#f6f4ef] p-5 md:w-[56%] md:border-r md:border-b-0 dark:border-white/10 dark:bg-stone-950/60">
              <div className="min-h-0 flex-1 space-y-4 overflow-y-auto pr-1">
                <div className="relative aspect-[16/10] w-full overflow-hidden rounded-xl border border-stone-200/80 dark:border-white/10">
                  {item.cover_url ? (
                    <img
                      src={item.cover_url}
                      alt={item.title}
                      className="size-full object-cover"
                    />
                  ) : (
                    <CommunityTopologyPreview
                      nodes={item.preview_nodes ?? []}
                      edges={item.preview_edges ?? []}
                      className="size-full"
                    />
                  )}
                  <span className="absolute top-2.5 left-2.5 rounded-md bg-background/85 px-2 py-0.5 text-[11px] font-medium text-foreground backdrop-blur-xs">
                    {item.category}
                  </span>
                  <span className="absolute top-2.5 right-2.5 rounded-md bg-background/85 px-2 py-0.5 text-[11px] tabular-nums text-muted-foreground backdrop-blur-xs">
                    {`${item.aspect_ratio} · ${item.node_count} 节点 · ${item.connection_count} 连线`}
                  </span>
                </div>

                <div>
                  <Dialog.Title className="text-lg font-semibold tracking-tight text-foreground">
                    {item.title}
                  </Dialog.Title>
                  {item.summary ? (
                    <p className="mt-2 text-xs leading-6 text-stone-600 dark:text-stone-300">
                      {item.summary}
                    </p>
                  ) : null}
                </div>

                {item.models_used?.length > 0 ? (
                  <div className="flex flex-wrap items-center gap-1.5">
                    {item.models_used.map((m) => (
                      <span
                        key={m}
                        className="rounded-md bg-background px-2 py-0.5 text-[11px] text-stone-600 dark:bg-white/[0.06] dark:text-stone-300"
                      >
                        {m}
                      </span>
                    ))}
                  </div>
                ) : null}
              </div>

              <div className="mt-4 flex flex-wrap items-center justify-between gap-2 border-t border-stone-200/80 pt-4 dark:border-white/10">
                <div className="flex items-center gap-1.5">
                  <Button type="button" variant="outline" size="sm" onClick={handleCopyShare}>
                    {copiedCode ? <Check className="size-3.5" /> : <Share2 className="size-3.5" />}
                    <span>{`口令 ${item.share_code}`}</span>
                  </Button>
                  {item.is_mine ? (
                    <Button
                      type="button"
                      variant="ghost"
                      size="sm"
                      disabled={unpublishing}
                      onClick={() => void handleUnpublish()}
                      className="text-destructive hover:text-destructive"
                    >
                      <Trash2 className="size-3.5" />
                      <span>取消分享</span>
                    </Button>
                  ) : null}
                </div>

                <Button
                  type="button"
                  size="sm"
                  disabled={remixingId === item.id}
                  onClick={() => onRemix(item)}
                >
                  {remixingId === item.id ? (
                    <LoaderCircle className="size-3.5 animate-spin" />
                  ) : (
                    <CopyPlus className="size-3.5" />
                  )}
                  <span>{`一键做同款 (${item.remix_count})`}</span>
                </Button>
              </div>
            </div>

            {/* Right Column: Author Bar, Like Button & Live Comment Thread */}
            <div className="flex min-h-0 flex-1 flex-col justify-between">
              <header className="flex items-center justify-between gap-3 border-b border-stone-200/80 px-5 py-3.5 pr-12 dark:border-white/10">
                <div className="flex min-w-0 items-center gap-2.5">
                  <span className="inline-flex size-8 shrink-0 items-center justify-center rounded-full bg-stone-200 text-xs font-semibold text-stone-800 dark:bg-stone-800 dark:text-stone-100">
                    {(item.author_name || '创').slice(0, 1)}
                  </span>
                  <div className="min-w-0">
                    <div className="flex items-center gap-1.5">
                      <span className="truncate text-sm font-medium text-foreground">
                        {item.author_name}
                      </span>
                      {item.is_featured ? (
                        <span className="shrink-0 rounded bg-foreground/[0.07] px-1.5 py-0.5 text-[10px] font-medium text-muted-foreground">
                          精选
                        </span>
                      ) : null}
                    </div>
                    <div className="text-[11px] text-muted-foreground">
                      {formatRelativeDate(item.created_at)}
                    </div>
                  </div>
                </div>

                <button
                  type="button"
                  onClick={() => onToggleLike(item)}
                  className={cn(
                    'inline-flex h-8 cursor-pointer items-center gap-1.5 rounded-full border px-3 text-xs font-medium transition-colors',
                    item.liked_by_me
                      ? 'border-rose-500/40 bg-rose-500/10 text-rose-600 dark:text-rose-400'
                      : 'border-border text-muted-foreground hover:text-foreground',
                  )}
                >
                  <Heart className={cn('size-3.5', item.liked_by_me && 'fill-current')} />
                  <span className="tabular-nums">{item.like_count}</span>
                </button>
              </header>

              <div className="thin-scrollbar min-h-0 flex-1 space-y-3 overflow-y-auto px-5 py-4">
                <div className="flex items-center gap-1.5 text-xs font-medium text-muted-foreground">
                  <MessageCircle className="size-3.5" />
                  <span>{`评论 (${comments.length})`}</span>
                </div>

                {loadingComments ? (
                  <div className="py-10 text-center text-xs text-muted-foreground">
                    正在读取评论…
                  </div>
                ) : comments.length > 0 ? (
                  <div className="space-y-3">
                    {comments.map((c) => (
                      <div key={c.id} className="group flex items-start gap-2.5 text-xs">
                        <span className="mt-0.5 inline-flex size-6 shrink-0 items-center justify-center rounded-full bg-foreground/[0.07] text-[11px] font-medium text-foreground">
                          {(c.author_name || '友').slice(0, 1)}
                        </span>
                        <div className="min-w-0 flex-1">
                          <div className="flex items-center justify-between gap-2">
                            <span className="font-medium text-foreground/90">{c.author_name}</span>
                            <div className="flex items-center gap-1.5">
                              <span className="text-[11px] text-muted-foreground">
                                {formatRelativeDate(c.created_at)}
                              </span>
                              {c.can_delete ? (
                                <button
                                  type="button"
                                  aria-label="删除评论"
                                  onClick={() => void handleDeleteComment(c.id)}
                                  className="cursor-pointer text-muted-foreground opacity-0 transition hover:text-destructive group-hover:opacity-100"
                                >
                                  <Trash2 className="size-3" />
                                </button>
                              ) : null}
                            </div>
                          </div>
                          <p className="mt-1 whitespace-pre-wrap leading-5 text-stone-700 dark:text-stone-300">
                            {c.content}
                          </p>
                        </div>
                      </div>
                    ))}
                  </div>
                ) : (
                  <div className="py-12 text-center text-xs text-muted-foreground">
                    还没有评论，聊聊你的复刻想法吧
                  </div>
                )}
              </div>

              <div className="flex items-center gap-2 border-t border-stone-200/80 px-4 py-3 dark:border-white/10">
                <input
                  type="text"
                  maxLength={500}
                  value={draft}
                  onChange={(e) => setDraft(e.target.value)}
                  onKeyDown={(e) => {
                    if (e.key === 'Enter' && !e.nativeEvent.isComposing) {
                      e.preventDefault();
                      void handleSendComment();
                    }
                  }}
                  placeholder="写下评论或替换经验…"
                  className="h-9 min-w-0 flex-1 rounded-full border border-border bg-background px-3.5 text-xs text-foreground placeholder:text-muted-foreground outline-none focus:border-foreground/35"
                />
                <Button
                  type="button"
                  size="icon-sm"
                  className="shrink-0 rounded-full"
                  disabled={submitting || !draft.trim()}
                  onClick={() => void handleSendComment()}
                  aria-label="发送评论"
                >
                  {submitting ? (
                    <LoaderCircle className="size-3.5 animate-spin" />
                  ) : (
                    <Send className="size-3.5" />
                  )}
                </Button>
              </div>
            </div>
          </Dialog.Content>
        </Dialog.Portal>
      ) : null}
    </Dialog.Root>
  );
}

export { Copy };
