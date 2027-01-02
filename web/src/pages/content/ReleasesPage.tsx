import { useMemo, useState } from 'react';
import { useMutation, useQuery } from '@tanstack/react-query';
import type { ColumnDef } from '@tanstack/react-table';
import { ExternalLink, Pencil, Plus } from 'lucide-react';
import { useTranslation } from 'react-i18next';
import { toast } from 'sonner';
import { adminRequest, normalizePage, queryClient } from '@/api/client';
import { DataTable } from '@/components/admin/data-table/DataTable';
import { RecordDetails, RecordId } from '@/components/admin/data-table/RecordDetails';
import { DeleteButton } from '@/components/admin/DeleteButton';
import { Field, FormDialog } from '@/components/common/FormDialog';
import { Badge } from '@/components/ui/badge';
import { Button } from '@/components/ui/button';
import { Input } from '@/components/ui/input';
import { Select } from '@/components/ui/select';
import { Switch } from '@/components/ui/switch';
import { Textarea } from '@/components/ui/textarea';
import { formatBeijingDateTime } from '@/shared/beijingTime';
import { useDictOptions } from '@/shared/useDictOptions';
import { useAdminStore } from '@/stores/useAdminStore';

interface AppReleaseDTO {
  id: string;
  version: string;
  min_version?: string;
  channel: 'stable' | 'beta' | string;
  platform: string;
  download_url: string;
  sha256?: string;
  file_size_mb?: string | number;
  release_notes: string;
  is_mandatory: boolean;
  is_active: boolean;
  published_at?: string;
  created_at?: string;
}

export function ReleasesPage() {
  const { t } = useTranslation();
  const sessionKey = useAdminStore((s) => s.sessionKey);
  const canWrite = useAdminStore((s) => s.hasPerm('content:write'));
  const { selectOptions, findDictItem } = useDictOptions();
  const [editing, setEditing] = useState<AppReleaseDTO | null>(null);

  const releasesQuery = useQuery({
    queryKey: ['admin-content-releases', sessionKey],
    queryFn: async () => {
      const raw = await adminRequest<unknown>('/admin/api/v1/releases', {
        query: { page: 1, page_size: 200 },
      });
      return normalizePage<AppReleaseDTO>(raw, 1, 200).items.map((row) => ({
        ...row,
        channel: row.channel || 'stable',
        min_version: row.min_version ?? '',
        is_active: row.is_active ?? true,
      }));
    },
  });

  const saveMutation = useMutation({
    mutationFn: (payload: AppReleaseDTO) =>
      adminRequest('/admin/api/v1/releases', { method: 'POST', body: payload }),
    onSuccess: () => {
      toast.success(t('common.savedSuccess'));
      setEditing(null);
      void queryClient.invalidateQueries({ queryKey: ['admin-content-releases'] });
    },
    onError: (err) => toast.error(err instanceof Error ? err.message : t('common.actionFailed')),
  });

  const platformOptions = selectOptions('release_platform');

  const columns = useMemo<ColumnDef<AppReleaseDTO>[]>(
    () => [
      {
        id: 'version',
        header: '版本号 / 通道',
        size: 185,
        cell: ({ row }) => {
          const ch = row.original.channel || 'stable';
          return (
            <div className="space-y-1">
              <div className="flex items-center gap-1.5 font-mono font-semibold text-foreground">
                v{row.original.version.replace(/^v/i, '')}
                {row.original.is_mandatory && <Badge tone="red">强更</Badge>}
              </div>
              <div className="flex flex-wrap items-center gap-1">
                <Badge tone={ch === 'stable' ? 'green' : 'purple'}>{ch}</Badge>
                {row.original.min_version && (
                  <Badge tone="outline">最低 v{row.original.min_version.replace(/^v/i, '')}</Badge>
                )}
              </div>
            </div>
          );
        },
      },
      {
        id: 'platform',
        header: '目标操作系统',
        size: 175,
        cell: ({ row }) => {
          const item = findDictItem('release_platform', row.original.platform);
          return <Badge tone={item?.tag_color || 'blue'}>{item?.item_label || row.original.platform}</Badge>;
        },
      },
      {
        id: 'download_url',
        header: '安装包地址 & SHA256',
        size: 250,
        cell: ({ row }) => (
          <div className="space-y-0.5 text-xs">
            <a
              href={row.original.download_url}
              target="_blank"
              rel="noreferrer"
              className="inline-flex max-w-full items-center gap-1 truncate font-mono text-primary no-underline hover:underline"
            >
              <span className="truncate">{row.original.download_url}</span>
              <ExternalLink className="size-3 shrink-0" />
            </a>
            {row.original.sha256 && (
              <div className="truncate font-mono text-muted-foreground" title={row.original.sha256}>
                SHA256: {row.original.sha256}
              </div>
            )}
          </div>
        ),
      },
      {
        id: 'release_notes',
        header: '更新日志摘要',
        size: 220,
        cell: ({ row }) => (
          <div className="line-clamp-2 text-xs text-muted-foreground">{row.original.release_notes}</div>
        ),
      },
      {
        id: 'is_active',
        header: '分发启用',
        size: 95,
        cell: ({ row }) => (
          <Switch
            aria-label={`切换版本 ${row.original.version}`}
            disabled={!canWrite || saveMutation.isPending}
            checked={row.original.is_active ?? true}
            onCheckedChange={(checked) =>
              saveMutation.mutate({
                ...row.original,
                channel: row.original.channel || 'stable',
                min_version: row.original.min_version ?? '',
                is_active: checked,
              })
            }
          />
        ),
      },
      {
        id: 'published_at',
        header: '发布时间',
        size: 165,
        cell: ({ row }) => (
          <span className="text-xs text-muted-foreground tabular-nums">
            {formatBeijingDateTime(row.original.published_at || row.original.created_at)}
          </span>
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
                title={`v${item.version.replace(/^v/i, '')} (${item.platform})`}
                fields={[
                  ['记录 ID', <RecordId key="id" label="版本 ID" value={item.id} full />],
                  ['版本号', item.version],
                  ['最低兼容版本 (min_version)', item.min_version || '—'],
                  ['发布通道', item.channel || 'stable'],
                  ['运行平台', item.platform],
                  ['强制更新', item.is_mandatory ? '是（低于此版本强制升级）' : '否'],
                  ['下载地址', <code key="u">{item.download_url}</code>],
                  ['SHA-256 校验和', <code key="s">{item.sha256 || '—'}</code>],
                  ['更新日志', item.release_notes],
                  ['发布时间', formatBeijingDateTime(item.published_at || item.created_at)],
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
                        channel: item.channel || 'stable',
                        min_version: item.min_version ?? '',
                        is_active: item.is_active ?? true,
                      })
                    }
                  >
                    <Pencil />
                    {t('common.edit')}
                  </Button>
                  <DeleteButton
                    onDelete={async () => {
                      await adminRequest(`/admin/api/v1/releases/${encodeURIComponent(item.id)}`, { method: 'DELETE' });
                      toast.success(t('common.actionSuccess'));
                      void releasesQuery.refetch();
                    }}
                  />
                </>
              )}
            </div>
          );
        },
      },
    ],
    [canWrite, findDictItem, releasesQuery, saveMutation, t],
  );

  return (
    <>
      <DataTable
        title={t('menu.contentReleases')}
        description="管理 Electron 桌面客户端与 halo CLI 多平台安装包自动热更新源、SHA-256 签名摘要与官网下载直链。"
        data={releasesQuery.data ?? []}
        rowKey="id"
        columns={columns}
        urlPrefix="rel"
        loading={releasesQuery.isLoading}
        error={releasesQuery.error instanceof Error ? releasesQuery.error.message : null}
        onRefresh={() => void releasesQuery.refetch()}
        exportFileName="halo_app_releases"
        filters={[
          { name: 'version', label: '版本号', placeholder: '如 1.2.0…' },
          { name: 'platform', label: '操作系统', options: platformOptions },
          {
            name: 'channel',
            label: '发布通道',
            options: [
              { value: 'stable', label: '正式版 (stable)' },
              { value: 'beta', label: '内测版 (beta)' },
            ],
          },
        ]}
        matchFilter={(row, filters) => {
          if (filters.version && !row.version.toLowerCase().includes(filters.version.toLowerCase())) return false;
          if (filters.platform && row.platform !== filters.platform) return false;
          if (filters.channel && row.channel !== filters.channel) return false;
          return true;
        }}
        actions={
          canWrite && (
            <Button
              onClick={() =>
                setEditing({
                  id: '',
                  version: '0.1.0',
                  min_version: '',
                  channel: 'stable',
                  platform: platformOptions[0]?.value || 'win32',
                  download_url: '',
                  sha256: '',
                  release_notes: '',
                  is_mandatory: false,
                  is_active: true,
                })
              }
            >
              <Plus />
              发布新版本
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
                      await adminRequest(`/admin/api/v1/releases/${encodeURIComponent(item.id)}`, { method: 'DELETE' });
                    }
                    clear();
                    toast.success(t('common.actionSuccess'));
                    void releasesQuery.refetch();
                  }}
                />
              )
            : undefined
        }
      />

      {editing && (
        <FormDialog
          wide
          title={editing.id ? `编辑客户端版本 · v${editing.version}` : '发布新客户端版本'}
          busy={saveMutation.isPending}
          onClose={() => setEditing(null)}
          onSubmit={(e) => {
            e.preventDefault();
            if (!editing.version.trim() || !editing.download_url.trim()) {
              toast.error('请填写版本号与安装包下载 URL');
              return;
            }
            saveMutation.mutate({
              ...editing,
              channel: editing.channel || 'stable',
              version: editing.version.trim(),
              min_version: editing.min_version?.trim() || '',
              download_url: editing.download_url.trim(),
              sha256: editing.sha256?.trim() || '',
              is_active: editing.is_active ?? true,
            });
          }}
        >
          <div className="grid grid-cols-1 gap-4 sm:grid-cols-2 lg:grid-cols-4">
            <Field id="rel-ver" label="语义化版本号 (SemVer)" required>
              <Input
                id="rel-ver"
                placeholder="1.2.0"
                value={editing.version}
                onChange={(e) => setEditing({ ...editing, version: e.target.value })}
              />
            </Field>
            <Field id="rel-min-ver" label="最低兼容版本 (min_version)">
              <Input
                id="rel-min-ver"
                placeholder="如 1.0.0（选填）"
                value={editing.min_version ?? ''}
                onChange={(e) => setEditing({ ...editing, min_version: e.target.value })}
              />
            </Field>
            <Field id="rel-plat" label="运行平台">
              <Select
                id="rel-plat"
                value={editing.platform}
                options={platformOptions}
                onValueChange={(v) => setEditing({ ...editing, platform: v })}
              />
            </Field>
            <Field id="rel-chan" label="更新通道">
              <Select
                id="rel-chan"
                value={editing.channel || 'stable'}
                options={[
                  { value: 'stable', label: '正式稳定通道 (stable)' },
                  { value: 'beta', label: '抢先体验通道 (beta)' },
                ]}
                onValueChange={(v) => setEditing({ ...editing, channel: v })}
              />
            </Field>
          </div>

          <Field id="rel-url" label="安装包 CDN / OSS 下载直链" required>
            <Input
              id="rel-url"
              placeholder="https://cdn.halocanvas.com/releases/HaloCanvas-Setup-1.2.0.exe"
              value={editing.download_url}
              onChange={(e) => setEditing({ ...editing, download_url: e.target.value })}
            />
          </Field>

          <Field id="rel-sha" label="安装包 SHA-256 完整性校验值">
            <Input
              id="rel-sha"
              className="font-mono text-xs"
              placeholder="64 位十六进制 SHA-256 摘要…"
              value={editing.sha256 ?? ''}
              onChange={(e) => setEditing({ ...editing, sha256: e.target.value })}
            />
          </Field>

          <Field id="rel-notes" label="版本更新说明 (Release Notes)" required>
            <Textarea
              id="rel-notes"
              rows={4}
              value={editing.release_notes}
              onChange={(e) => setEditing({ ...editing, release_notes: e.target.value })}
            />
          </Field>

          <div className="flex flex-wrap items-center gap-6">
            <label className="flex items-center gap-2.5 text-sm font-medium">
              <Switch
                checked={editing.is_mandatory}
                onCheckedChange={(v) => setEditing({ ...editing, is_mandatory: v })}
              />
              强制更新（旧版本启动需升级）
            </label>
            <label className="flex items-center gap-2.5 text-sm font-medium">
              <Switch
                checked={editing.is_active}
                onCheckedChange={(v) => setEditing({ ...editing, is_active: v })}
              />
              立即对外开放下载
            </label>
          </div>
        </FormDialog>
      )}
    </>
  );
}
