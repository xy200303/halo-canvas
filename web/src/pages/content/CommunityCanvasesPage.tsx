import { useMemo, useState } from 'react';
import { useMutation, useQuery } from '@tanstack/react-query';
import type { ColumnDef } from '@tanstack/react-table';
import { Heart, LoaderCircle, MessageSquare, Sparkles, X } from 'lucide-react';
import { useTranslation } from 'react-i18next';
import { toast } from 'sonner';
import { adminRequest, fetchAllAdminPages, normalizePage, queryClient } from '@/api/client';
import { DataTable } from '@/components/admin/data-table/DataTable';
import { RecordDetails, RecordId } from '@/components/admin/data-table/RecordDetails';
import { DeleteButton } from '@/components/admin/DeleteButton';
import { tablePage } from '@/components/admin/tablePage';
import { Badge } from '@/components/ui/badge';
import { Button } from '@/components/ui/button';
import { Sheet, SheetClose, SheetContent, SheetTitle } from '@/components/ui/sheet';
import { Switch } from '@/components/ui/switch';
import { useAdminSearch } from '@/hooks/useAdminSearch';
import { formatBeijingDateTime } from '@/shared/beijingTime';
import { useAdminStore } from '@/stores/useAdminStore';

interface CommunityCanvasDTO {
  id: string;
  author_id?: string;
  author_phone?: string;
  user_id?: string;
  author_name?: string;
  title: string;
  summary?: string;
  description?: string;
  category?: string;
  cover_url?: string;
  models_used?: string[];
  tags?: string[];
  like_count?: number;
  likes_count?: number;
  remix_count?: number;
  forks_count?: number;
  comment_count?: number;
  comments_count?: number;
  is_featured: boolean;
  status: 'published' | 'hidden' | string;
  created_at: string;
  updated_at?: string;
}

interface CommunityCommentDTO {
  id: string;
  canvas_id: string;
  author_id?: string;
  author_phone?: string;
  user_id?: string;
  author_name?: string;
  content: string;
  created_at: string;
}

export function CommunityCanvasesPage() {
  const { t } = useTranslation();
  const { search } = useAdminSearch();
  const sessionKey = useAdminStore((s) => s.sessionKey);
  const canWrite = useAdminStore((s) => s.hasPerm('content:write'));
  const { page, pageSize } = tablePage(search, 'comm', 20, 100);

  const [commentCanvas, setCommentCanvas] = useState<CommunityCanvasDTO | null>(null);

  const canvasesQuery = useQuery({
    queryKey: [
      'admin-content-community',
      sessionKey,
      page,
      pageSize,
      search.comm_keyword ?? '',
      search.comm_status ?? '',
      search.comm_is_featured ?? '',
    ],
    queryFn: async () => {
      const raw = await adminRequest<unknown>('/admin/api/v1/community/canvases', {
        query: {
          page,
          page_size: pageSize,
          q: search.comm_keyword,
          keyword: search.comm_keyword,
          status: search.comm_status,
          is_featured: search.comm_is_featured,
        },
      });
      return normalizePage<CommunityCanvasDTO>(raw, page, pageSize);
    },
  });

  const patchMutation = useMutation({
    mutationFn: (params: { id: string; body: Record<string, unknown> }) =>
      adminRequest(`/admin/api/v1/community/canvases/${encodeURIComponent(params.id)}`, {
        method: 'PATCH',
        body: params.body,
      }),
    onSuccess: () => {
      toast.success(t('common.savedSuccess'));
      void queryClient.invalidateQueries({ queryKey: ['admin-content-community'] });
    },
    onError: (err) => toast.error(err instanceof Error ? err.message : t('common.actionFailed')),
  });

  const commentsQuery = useQuery({
    queryKey: ['admin-community-comments', sessionKey, commentCanvas?.id ?? ''],
    enabled: Boolean(commentCanvas),
    queryFn: async () => {
      const raw = await adminRequest<unknown>(
        `/admin/api/v1/community/canvases/${encodeURIComponent(commentCanvas!.id)}/comments`,
        { query: { page: 1, page_size: 200 } },
      );
      return normalizePage<CommunityCommentDTO>(raw, 1, 200).items;
    },
  });

  const columns = useMemo<ColumnDef<CommunityCanvasDTO>[]>(
    () => [
      {
        id: 'title',
        header: '作品标题 / ID',
        size: 230,
        cell: ({ row }) => {
          const item = row.original;
          return (
            <div className="space-y-0.5">
              <div className="flex items-center gap-1.5 font-semibold text-foreground">
                {item.is_featured && <Sparkles className="size-3.5 shrink-0 text-warning" />}
                <span className="truncate">{item.title}</span>
              </div>
              <RecordId label="作品 ID" value={item.id} />
            </div>
          );
        },
      },
      {
        id: 'author',
        header: '创作者',
        size: 165,
        cell: ({ row }) => (
          <div className="space-y-0.5">
            {row.original.author_name && <div className="text-xs font-medium">{row.original.author_name}</div>}
            <RecordId label="用户 ID" value={row.original.author_id || row.original.user_id || row.original.author_phone} />
          </div>
        ),
      },
      {
        id: 'stats',
        header: '互动数据',
        size: 165,
        cell: ({ row }) => {
          const item = row.original;
          const likes = item.like_count ?? item.likes_count ?? 0;
          const remixes = item.remix_count ?? item.forks_count ?? 0;
          const comments = item.comment_count ?? item.comments_count ?? 0;
          return (
            <div className="flex flex-wrap items-center gap-2 text-xs text-muted-foreground tabular-nums">
              <span className="inline-flex items-center gap-1">
                <Heart className="size-3.5 text-destructive" />
                {likes}
              </span>
              <span>同款 {remixes}</span>
              <span>评论 {comments}</span>
            </div>
          );
        },
      },
      {
        id: 'is_featured',
        header: '官方精选',
        size: 105,
        cell: ({ row }) => (
          <Switch
            aria-label={`精选 ${row.original.title}`}
            disabled={!canWrite || patchMutation.isPending}
            checked={row.original.is_featured}
            onCheckedChange={(checked) =>
              patchMutation.mutate({ id: row.original.id, body: { is_featured: checked } })
            }
          />
        ),
      },
      {
        id: 'status',
        header: '公开状态',
        size: 130,
        cell: ({ row }) => {
          const published = row.original.status === 'published';
          return (
            <div className="flex items-center gap-2">
              <Switch
                aria-label={`切换可见性 ${row.original.title}`}
                disabled={!canWrite || patchMutation.isPending}
                checked={published}
                onCheckedChange={(checked) =>
                  patchMutation.mutate({
                    id: row.original.id,
                    body: { status: checked ? 'published' : 'hidden' },
                  })
                }
              />
              <Badge tone={published ? 'success' : 'default'}>{published ? '公开展示' : '已下架隐藏'}</Badge>
            </div>
          );
        },
      },
      {
        id: 'created_at',
        header: '发布时间',
        size: 165,
        cell: ({ row }) => (
          <span className="text-xs text-muted-foreground tabular-nums">
            {formatBeijingDateTime(row.original.created_at)}
          </span>
        ),
      },
      {
        id: 'actions',
        header: t('common.actions'),
        size: 205,
        enableHiding: false,
        cell: ({ row }) => {
          const item = row.original;
          const likes = item.like_count ?? item.likes_count ?? 0;
          const remixes = item.remix_count ?? item.forks_count ?? 0;
          const comments = item.comment_count ?? item.comments_count ?? 0;
          return (
            <div className="flex flex-wrap items-center justify-center gap-1">
              <RecordDetails
                title={`社区作品 · ${item.title}`}
                fields={[
                  ['作品 ID', <RecordId key="id" label="作品 ID" value={item.id} full />],
                  ['创作者 ID', <RecordId key="u" label="用户 ID" value={item.author_id || item.user_id} full />],
                  ['创作者昵称', item.author_name || '—'],
                  ['作品简介', item.summary || item.description || '—'],
                  ['分类 / 模型', (item.models_used ?? item.tags ?? []).join(', ') || item.category || '—'],
                  ['点赞 / 同款 / 评论', `${likes} / ${remixes} / ${comments}`],
                  ['精选状态', item.is_featured ? '官方精选' : '普通作品'],
                  ['可见状态', item.status],
                  ['发布时间', formatBeijingDateTime(item.created_at)],
                ]}
              />
              <Button variant="link" size="link" onClick={() => setCommentCanvas(item)}>
                <MessageSquare />
                评论 ({comments})
              </Button>
              {canWrite && (
                <DeleteButton
                  onDelete={async () => {
                    await adminRequest(`/admin/api/v1/community/canvases/${encodeURIComponent(item.id)}`, {
                      method: 'DELETE',
                    });
                    toast.success(t('common.actionSuccess'));
                    void canvasesQuery.refetch();
                  }}
                />
              )}
            </div>
          );
        },
      },
    ],
    [canWrite, canvasesQuery, patchMutation, t],
  );

  return (
    <>
      <DataTable
        title={t('menu.contentCommunity')}
        description="管理公开作品广场分享画布，支持一键设为官方精选、违规作品隐藏下架及评论内容治理。"
        data={canvasesQuery.data?.items ?? []}
        rowKey="id"
        columns={columns}
        urlPrefix="comm"
        remotePage={{
          total: canvasesQuery.data?.total ?? 0,
          exportRows: () =>
            fetchAllAdminPages<CommunityCanvasDTO>('/admin/api/v1/community/canvases', {
              q: search.comm_keyword,
              keyword: search.comm_keyword,
              status: search.comm_status,
              is_featured: search.comm_is_featured,
            }),
        }}
        loading={canvasesQuery.isLoading}
        error={canvasesQuery.error instanceof Error ? canvasesQuery.error.message : null}
        onRefresh={() => void canvasesQuery.refetch()}
        exportFileName="halo_community_canvases"
        filters={[
          { name: 'keyword', label: '作品标题 / 作者', placeholder: '输入作品名或用户标识…' },
          {
            name: 'status',
            label: '展示状态',
            options: [
              { value: 'published', label: '公开展示 (published)' },
              { value: 'hidden', label: '已隐藏 (hidden)' },
            ],
          },
          {
            name: 'is_featured',
            label: '精选筛选',
            options: [
              { value: 'true', label: '官方精选' },
              { value: 'false', label: '普通作品' },
            ],
          },
        ]}
        bulkActions={
          canWrite
            ? (selected, clear) => (
                <DeleteButton
                  batch
                  onDelete={async () => {
                    for (const c of selected) {
                      await adminRequest(`/admin/api/v1/community/canvases/${encodeURIComponent(c.id)}`, {
                        method: 'DELETE',
                      });
                    }
                    clear();
                    toast.success(t('common.actionSuccess'));
                    void canvasesQuery.refetch();
                  }}
                />
              )
            : undefined
        }
      />

      {/* Comments Governance Drawer */}
      <Sheet open={Boolean(commentCanvas)} onOpenChange={(open) => { if (!open) setCommentCanvas(null); }}>
        <SheetContent side="right" className="w-[min(34rem,100vw)] gap-0 p-0">
          <div className="flex items-center justify-between border-0 border-b border-solid border-border px-6 py-4">
            <SheetTitle className="m-0 text-base font-semibold">
              评论管理 · {commentCanvas?.title}
            </SheetTitle>
            <SheetClose render={<Button variant="ghost" size="icon" aria-label={t('common.close')} />}>
              <X />
            </SheetClose>
          </div>
          <div className="flex-1 overflow-y-auto p-6">
            {commentsQuery.isLoading ? (
              <div className="flex items-center justify-center gap-2 py-12 text-xs text-muted-foreground">
                <LoaderCircle className="size-4 motion-safe:animate-spin" />
                {t('common.loading')}
              </div>
            ) : (commentsQuery.data?.length ?? 0) === 0 ? (
              <div className="py-12 text-center text-xs text-muted-foreground">暂无用户评论</div>
            ) : (
              <div className="grid gap-3">
                {commentsQuery.data!.map((cm) => (
                  <div
                    key={cm.id}
                    className="rounded-xl border border-solid border-border bg-muted/25 p-3.5 text-sm"
                  >
                    <div className="mb-1.5 flex items-center justify-between gap-2 text-xs text-muted-foreground">
                      <span>{cm.author_name || cm.author_phone || cm.author_id || cm.user_id}</span>
                      <span className="tabular-nums">{formatBeijingDateTime(cm.created_at)}</span>
                    </div>
                    <p className="m-0 text-sm leading-relaxed [overflow-wrap:anywhere]">{cm.content}</p>
                    {canWrite && commentCanvas && (
                      <div className="mt-2 flex justify-end">
                        <DeleteButton
                          onDelete={async () => {
                            await adminRequest(
                              `/admin/api/v1/community/canvases/${encodeURIComponent(commentCanvas.id)}/comments/${encodeURIComponent(cm.id)}`,
                              { method: 'DELETE' },
                            );
                            toast.success('评论已删除');
                            void commentsQuery.refetch();
                            void canvasesQuery.refetch();
                          }}
                        />
                      </div>
                    )}
                  </div>
                ))}
              </div>
            )}
          </div>
        </SheetContent>
      </Sheet>
    </>
  );
}
