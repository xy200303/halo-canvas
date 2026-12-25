import { useMemo, useState } from 'react';
import { useMutation, useQuery } from '@tanstack/react-query';
import type { ColumnDef } from '@tanstack/react-table';
import { Check, ShieldBan } from 'lucide-react';
import { useTranslation } from 'react-i18next';
import { toast } from 'sonner';
import { adminRequest, normalizePage, queryClient } from '@/api/client';
import { DataTable } from '@/components/admin/data-table/DataTable';
import { RecordDetails, RecordId } from '@/components/admin/data-table/RecordDetails';
import { DeleteButton } from '@/components/admin/DeleteButton';
import { tablePage } from '@/components/admin/tablePage';
import { Field, FormDialog } from '@/components/common/FormDialog';
import { Badge } from '@/components/ui/badge';
import { Button } from '@/components/ui/button';
import { Select } from '@/components/ui/select';
import { Textarea } from '@/components/ui/textarea';
import { useAdminSearch } from '@/hooks/useAdminSearch';
import { formatBeijingDateTime } from '@/shared/beijingTime';
import { useAdminStore } from '@/stores/useAdminStore';

interface ModerationLogDTO {
  id: string;
  user_id: string;
  user_phone?: string;
  scene?: string;
  content?: string;
  content_snippet?: string;
  reason?: string;
  hit_rule?: string;
  decision: 'pass' | 'review' | 'block' | 'blocked' | string;
  reviewer_id?: string;
  review_note?: string;
  reviewed_at?: string;
  created_at: string;
}

export function ModerationPage() {
  const { t } = useTranslation();
  const { search } = useAdminSearch();
  const sessionKey = useAdminStore((s) => s.sessionKey);
  const canWrite = useAdminStore((s) => s.hasPerm('content:write'));
  const { page, pageSize } = tablePage(search, 'mod', 20, 100);

  const [reviewModal, setReviewModal] = useState<{
    ids: string[];
    decision: 'pass' | 'block';
    review_note: string;
    onDone?: () => void;
  } | null>(null);

  const modQuery = useQuery({
    queryKey: [
      'admin-content-moderation',
      sessionKey,
      page,
      pageSize,
      search.mod_user_id ?? '',
      search.mod_decision ?? '',
      search.mod_scene ?? '',
    ],
    queryFn: async () => {
      const raw = await adminRequest<unknown>('/admin/api/v1/moderation', {
        query: {
          page,
          page_size: pageSize,
          user_id: search.mod_user_id,
          decision: search.mod_decision,
          scene: search.mod_scene,
        },
      });
      return normalizePage<ModerationLogDTO>(raw, page, pageSize);
    },
  });

  const reviewMutation = useMutation({
    mutationFn: async (params: { ids: string[]; decision: 'pass' | 'block'; review_note: string }) => {
      for (const id of params.ids) {
        await adminRequest(`/admin/api/v1/moderation/${encodeURIComponent(id)}/review`, {
          method: 'POST',
          body: { decision: params.decision, review_note: params.review_note },
        });
      }
    },
    onSuccess: () => {
      toast.success('人工复核结论已生效');
      reviewModal?.onDone?.();
      setReviewModal(null);
      void queryClient.invalidateQueries({ queryKey: ['admin-content-moderation'] });
    },
    onError: (err) => toast.error(err instanceof Error ? err.message : t('common.actionFailed')),
  });

  const columns = useMemo<ColumnDef<ModerationLogDTO>[]>(
    () => [
      {
        id: 'id',
        header: '审核单号 / 用户',
        size: 175,
        cell: ({ row }) => (
          <div className="space-y-0.5">
            <RecordId label="审核 ID" value={row.original.id} />
            <div className="text-xs text-muted-foreground">
              用户 <RecordId label="用户 ID" value={row.original.user_id} />
            </div>
          </div>
        ),
      },
      {
        id: 'scene',
        header: '触发场景 / 命中规则',
        size: 165,
        cell: ({ row }) => (
          <div className="space-y-0.5">
            <Badge tone="blue">{row.original.scene || 'prompt'}</Badge>
            {(row.original.reason || row.original.hit_rule) && (
              <div className="font-mono text-xs text-muted-foreground">
                {row.original.reason || row.original.hit_rule}
              </div>
            )}
          </div>
        ),
      },
      {
        id: 'content_snippet',
        header: '送审内容片段',
        size: 290,
        cell: ({ row }) => (
          <div className="line-clamp-2 text-xs leading-relaxed text-foreground">
            {row.original.content || row.original.content_snippet || '—'}
          </div>
        ),
      },
      {
        id: 'decision',
        header: '审核判定',
        size: 120,
        cell: ({ row }) => {
          const d = row.original.decision;
          const isBlock = d === 'block' || d === 'blocked';
          const tone = d === 'pass' ? 'success' : isBlock ? 'error' : 'warning';
          return <Badge tone={tone}>{d === 'pass' ? '放行 (pass)' : isBlock ? '拦截 (blocked)' : '待复核 (review)'}</Badge>;
        },
      },
      {
        id: 'created_at',
        header: '触发时间',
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
        size: 210,
        enableHiding: false,
        cell: ({ row }) => {
          const item = row.original;
          return (
            <div className="flex flex-wrap items-center justify-center gap-1">
              <RecordDetails
                title={`内容审核 · ${item.id}`}
                fields={[
                  ['审核 ID', <RecordId key="id" label="审核 ID" value={item.id} full />],
                  ['用户 ID', <RecordId key="u" label="用户 ID" value={item.user_id} full />],
                  ['业务场景', item.scene || 'prompt'],
                  ['命中规则', item.reason || item.hit_rule || '—'],
                  ['完整送审摘要', item.content || item.content_snippet || '—'],
                  ['当前判定', item.decision],
                  ['复核人 / 备注', item.review_note ? `${item.reviewer_id || ''} ${item.review_note}` : '—'],
                  ['触发时间', formatBeijingDateTime(item.created_at)],
                  ['复核时间', formatBeijingDateTime(item.reviewed_at)],
                ]}
              />
              {canWrite && (
                <>
                  <Button
                    variant="link"
                    size="link"
                    onClick={() =>
                      setReviewModal({
                        ids: [item.id],
                        decision: item.decision === 'block' || item.decision === 'blocked' ? 'pass' : 'block',
                        review_note: '管理员人工复核改判',
                      })
                    }
                  >
                    <Check />
                    人工复核
                  </Button>
                  <DeleteButton
                    onDelete={async () => {
                      await adminRequest(`/admin/api/v1/moderation/${encodeURIComponent(item.id)}`, {
                        method: 'DELETE',
                      });
                      toast.success(t('common.actionSuccess'));
                      void modQuery.refetch();
                    }}
                  />
                </>
              )}
            </div>
          );
        },
      },
    ],
    [canWrite, modQuery, t],
  );

  return (
    <>
      <DataTable
        title={t('menu.contentModeration')}
        description="审计 AIGC 输入提示词、生成多媒体与社区发布内容合规拦截日志，支持人工复核放行或封禁。"
        data={modQuery.data?.items ?? []}
        rowKey="id"
        columns={columns}
        urlPrefix="mod"
        remotePage={{ total: modQuery.data?.total ?? 0 }}
        loading={modQuery.isLoading}
        error={modQuery.error instanceof Error ? modQuery.error.message : null}
        onRefresh={() => void modQuery.refetch()}
        exportFileName="halo_moderation_logs"
        filters={[
          { name: 'user_id', label: '用户 ID', placeholder: '输入用户标识…' },
          {
            name: 'decision',
            label: '审核结论',
            options: [
              { value: 'block', label: '已拦截 (block)' },
              { value: 'review', label: '待复核 (review)' },
              { value: 'pass', label: '已放行 (pass)' },
            ],
          },
          {
            name: 'scene',
            label: '业务场景',
            options: [
              { value: 'prompt', label: '提示词输入 (prompt)' },
              { value: 'output', label: '生成产物 (output)' },
              { value: 'community', label: '社区发布 (community)' },
            ],
          },
        ]}
        bulkActions={
          canWrite
            ? (selected, clear) => (
                <div className="flex flex-wrap items-center gap-2">
                  <Button
                    variant="outline"
                    size="sm"
                    onClick={() =>
                      setReviewModal({
                        ids: selected.map((s) => s.id),
                        decision: 'pass',
                        review_note: '批量复核放行',
                        onDone: clear,
                      })
                    }
                  >
                    <Check />
                    批量放行
                  </Button>
                  <Button
                    variant="outline"
                    size="sm"
                    onClick={() =>
                      setReviewModal({
                        ids: selected.map((s) => s.id),
                        decision: 'block',
                        review_note: '批量复核拦截',
                        onDone: clear,
                      })
                    }
                  >
                    <ShieldBan />
                    批量拦截
                  </Button>
                  <DeleteButton
                    batch
                    onDelete={async () => {
                      for (const item of selected) {
                        await adminRequest(`/admin/api/v1/moderation/${encodeURIComponent(item.id)}`, {
                          method: 'DELETE',
                        });
                      }
                      clear();
                      toast.success(t('common.actionSuccess'));
                      void modQuery.refetch();
                    }}
                  />
                </div>
              )
            : undefined
        }
      />

      {reviewModal && (
        <FormDialog
          title={`人工复核判定 (${reviewModal.ids.length} 条记录)`}
          busy={reviewMutation.isPending}
          onClose={() => setReviewModal(null)}
          onSubmit={(e) => {
            e.preventDefault();
            reviewMutation.mutate(reviewModal);
          }}
        >
          <Field id="rv-decision" label="复核结论">
            <Select
              id="rv-decision"
              value={reviewModal.decision}
              options={[
                { value: 'pass', label: '放行通过 (pass)' },
                { value: 'block', label: '违规拦截 (block)' },
              ]}
              onValueChange={(v) => setReviewModal({ ...reviewModal, decision: v })}
            />
          </Field>
          <Field id="rv-note" label="复核审计备注" required>
            <Textarea
              id="rv-note"
              rows={3}
              value={reviewModal.review_note}
              onChange={(e) => setReviewModal({ ...reviewModal, review_note: e.target.value })}
            />
          </Field>
        </FormDialog>
      )}
    </>
  );
}
