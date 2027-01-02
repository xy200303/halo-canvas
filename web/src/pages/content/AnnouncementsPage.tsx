import { useMemo, useState } from 'react';
import { useMutation, useQuery } from '@tanstack/react-query';
import type { ColumnDef } from '@tanstack/react-table';
import { Pencil, Plus } from 'lucide-react';
import { useTranslation } from 'react-i18next';
import { toast } from 'sonner';
import { adminRequest, normalizePage, queryClient } from '@/api/client';
import { DataTable } from '@/components/admin/data-table/DataTable';
import { RecordDetails, RecordId } from '@/components/admin/data-table/RecordDetails';
import { DeleteButton } from '@/components/admin/DeleteButton';
import { Field, FormDialog } from '@/components/common/FormDialog';
import { Badge } from '@/components/ui/badge';
import { Button } from '@/components/ui/button';
import { DatePicker } from '@/components/ui/date-picker';
import { Input } from '@/components/ui/input';
import { Select } from '@/components/ui/select';
import { Switch } from '@/components/ui/switch';
import { Textarea } from '@/components/ui/textarea';
import { formatBeijingDate, formatBeijingDateTime } from '@/shared/beijingTime';
import { useAdminStore } from '@/stores/useAdminStore';

interface AnnouncementDTO {
  id: string;
  title: string;
  content: string;
  level: 'info' | 'warning' | 'critical' | string;
  target_client?: string;
  starts_at?: string;
  ends_at?: string;
  is_active: boolean;
  created_at?: string;
}

export function AnnouncementsPage() {
  const { t } = useTranslation();
  const sessionKey = useAdminStore((s) => s.sessionKey);
  const canWrite = useAdminStore((s) => s.hasPerm('content:write'));
  const [editing, setEditing] = useState<AnnouncementDTO | null>(null);

  const annQuery = useQuery({
    queryKey: ['admin-content-announcements', sessionKey],
    queryFn: async () => {
      const raw = await adminRequest<unknown>('/admin/api/v1/announcements', {
        query: { page: 1, page_size: 200 },
      });
      return normalizePage<AnnouncementDTO>(raw, 1, 200).items;
    },
  });

  const saveMutation = useMutation({
    mutationFn: (payload: AnnouncementDTO) =>
      adminRequest('/admin/api/v1/announcements', { method: 'POST', body: payload }),
    onSuccess: () => {
      toast.success(t('common.savedSuccess'));
      setEditing(null);
      void queryClient.invalidateQueries({ queryKey: ['admin-content-announcements'] });
    },
    onError: (err) => toast.error(err instanceof Error ? err.message : t('common.actionFailed')),
  });

  const columns = useMemo<ColumnDef<AnnouncementDTO>[]>(
    () => [
      {
        id: 'title',
        header: '公告标题',
        size: 220,
        cell: ({ row }) => (
          <div className="space-y-0.5">
            <div className="font-semibold text-foreground">{row.original.title}</div>
            <RecordId label="公告 ID" value={row.original.id} />
          </div>
        ),
      },
      {
        id: 'level',
        header: '级别 / 触达端',
        size: 145,
        cell: ({ row }) => {
          const lv = row.original.level || 'info';
          const tone = lv === 'critical' ? 'red' : lv === 'warning' ? 'warning' : 'blue';
          return (
            <div className="flex flex-wrap gap-1">
              <Badge tone={tone}>{lv}</Badge>
              <Badge tone="outline">{row.original.target_client || 'all'}</Badge>
            </div>
          );
        },
      },
      {
        id: 'content',
        header: '公告正文',
        size: 280,
        cell: ({ row }) => <div className="line-clamp-2 text-xs text-muted-foreground">{row.original.content}</div>,
      },
      {
        id: 'window',
        header: '展示时间窗',
        size: 185,
        cell: ({ row }) => (
          <div className="space-y-0.5 text-xs text-muted-foreground tabular-nums">
            <div>起：{formatBeijingDate(row.original.starts_at, '立即生效')}</div>
            <div>止：{formatBeijingDate(row.original.ends_at, '长期有效')}</div>
          </div>
        ),
      },
      {
        id: 'is_active',
        header: '发布状态',
        size: 100,
        cell: ({ row }) => (
          <Switch
            aria-label={`切换公告 ${row.original.title}`}
            disabled={!canWrite || saveMutation.isPending}
            checked={row.original.is_active}
            onCheckedChange={(checked) => saveMutation.mutate({ ...row.original, is_active: checked })}
          />
        ),
      },
      {
        id: 'actions',
        header: t('common.actions'),
        size: 175,
        enableHiding: false,
        cell: ({ row }) => {
          const item = row.original;
          return (
            <div className="flex flex-wrap items-center justify-center gap-1">
              <RecordDetails
                title={item.title}
                fields={[
                  ['公告 ID', <RecordId key="id" label="公告 ID" value={item.id} full />],
                  ['级别', item.level],
                  ['触达终端', item.target_client || 'all'],
                  ['公告内容', item.content],
                  ['开始时间', formatBeijingDateTime(item.starts_at)],
                  ['结束时间', formatBeijingDateTime(item.ends_at)],
                  ['创建时间', formatBeijingDateTime(item.created_at)],
                ]}
              />
              {canWrite && (
                <>
                  <Button
                    variant="link"
                    size="link"
                    onClick={() =>
                      setEditing({
                        ...item,
                        starts_at: item.starts_at ? formatBeijingDate(item.starts_at, '') : '',
                        ends_at: item.ends_at ? formatBeijingDate(item.ends_at, '') : '',
                      })
                    }
                  >
                    <Pencil />
                    {t('common.edit')}
                  </Button>
                  <DeleteButton
                    onDelete={async () => {
                      await adminRequest(`/admin/api/v1/announcements/${encodeURIComponent(item.id)}`, {
                        method: 'DELETE',
                      });
                      toast.success(t('common.actionSuccess'));
                      void annQuery.refetch();
                    }}
                  />
                </>
              )}
            </div>
          );
        },
      },
    ],
    [annQuery, canWrite, saveMutation, t],
  );

  return (
    <>
      <DataTable
        title={t('menu.contentAnnouncements')}
        description="向哈喽画布桌面客户端与官网推送全局横幅通知、模型上新动态与维护升级公告。"
        data={annQuery.data ?? []}
        rowKey="id"
        columns={columns}
        urlPrefix="ann"
        loading={annQuery.isLoading}
        error={annQuery.error instanceof Error ? annQuery.error.message : null}
        onRefresh={() => void annQuery.refetch()}
        exportFileName="halo_announcements"
        filters={[{ name: 'keyword', label: '搜索公告', placeholder: '标题或内容关键词…' }]}
        matchFilter={(row, filters) => {
          const kw = (filters.keyword || '').toLowerCase();
          return !kw || row.title.toLowerCase().includes(kw) || row.content.toLowerCase().includes(kw);
        }}
        actions={
          canWrite && (
            <Button
              onClick={() =>
                setEditing({
                  id: '',
                  title: '',
                  content: '',
                  level: 'info',
                  target_client: 'all',
                  starts_at: '',
                  ends_at: '',
                  is_active: true,
                })
              }
            >
              <Plus />
              发布公告
            </Button>
          )
        }
        bulkActions={
          canWrite
            ? (selected, clear) => (
                <DeleteButton
                  batch
                  onDelete={async () => {
                    for (const item of selected) {
                      await adminRequest(`/admin/api/v1/announcements/${encodeURIComponent(item.id)}`, {
                        method: 'DELETE',
                      });
                    }
                    clear();
                    toast.success(t('common.actionSuccess'));
                    void annQuery.refetch();
                  }}
                />
              )
            : undefined
        }
      />

      {editing && (
        <FormDialog
          wide
          title={editing.id ? `编辑系统公告 · ${editing.title}` : '发布新系统公告'}
          busy={saveMutation.isPending}
          onClose={() => setEditing(null)}
          onSubmit={(e) => {
            e.preventDefault();
            if (!editing.title.trim() || !editing.content.trim()) {
              toast.error('请填写公告标题和正文内容');
              return;
            }
            saveMutation.mutate({
              ...editing,
              title: editing.title.trim(),
              content: editing.content.trim(),
              starts_at: editing.starts_at ? `${editing.starts_at}T00:00:00+08:00` : undefined,
              ends_at: editing.ends_at ? `${editing.ends_at}T23:59:59+08:00` : undefined,
            });
          }}
        >
          <Field id="ann-title" label="公告标题" required>
            <Input
              id="ann-title"
              value={editing.title}
              onChange={(e) => setEditing({ ...editing, title: e.target.value })}
            />
          </Field>
          <div className="grid grid-cols-1 gap-4 sm:grid-cols-2">
            <Field id="ann-level" label="公告重要级别">
              <Select
                id="ann-level"
                value={editing.level}
                options={[
                  { value: 'info', label: '常规通知 (info)' },
                  { value: 'warning', label: '重要提醒 (warning)' },
                  { value: 'critical', label: '紧急维护 (critical)' },
                ]}
                onValueChange={(v) => setEditing({ ...editing, level: v })}
              />
            </Field>
            <Field id="ann-client" label="触达目标端">
              <Select
                id="ann-client"
                value={editing.target_client || 'all'}
                options={[
                  { value: 'all', label: '全端推送 (桌面端 + Web)' },
                  { value: 'desktop', label: '仅 Electron 桌面客户端' },
                  { value: 'web', label: '仅官方网站' },
                ]}
                onValueChange={(v) => setEditing({ ...editing, target_client: v })}
              />
            </Field>
          </div>
          <Field id="ann-content" label="公告正文 (支持纯文本 / Markdown)" required>
            <Textarea
              id="ann-content"
              rows={4}
              value={editing.content}
              onChange={(e) => setEditing({ ...editing, content: e.target.value })}
            />
          </Field>
          <div className="grid grid-cols-1 gap-4 sm:grid-cols-2">
            <Field id="ann-start" label="生效起始日期 (可选)">
              <DatePicker
                id="ann-start"
                value={editing.starts_at ?? ''}
                onValueChange={(v) => setEditing({ ...editing, starts_at: v })}
              />
            </Field>
            <Field id="ann-end" label="自动下线日期 (可选)">
              <DatePicker
                id="ann-end"
                value={editing.ends_at ?? ''}
                onValueChange={(v) => setEditing({ ...editing, ends_at: v })}
              />
            </Field>
          </div>
          <label className="flex items-center gap-2.5 text-sm font-medium">
            <Switch
              checked={editing.is_active}
              onCheckedChange={(v) => setEditing({ ...editing, is_active: v })}
            />
            立即上线启用
          </label>
        </FormDialog>
      )}
    </>
  );
}
