import { useEffect, useMemo, useState } from 'react';
import { useMutation, useQuery } from '@tanstack/react-query';
import type { ColumnDef } from '@tanstack/react-table';
import { ExternalLink, FolderTree, HardDrive, LoaderCircle, Save, SlidersHorizontal } from 'lucide-react';
import { useTranslation } from 'react-i18next';
import { toast } from 'sonner';
import { adminRequest, fetchAllAdminPages, normalizePage, queryClient } from '@/api/client';
import { DataTable } from '@/components/admin/data-table/DataTable';
import { RecordDetails, RecordId } from '@/components/admin/data-table/RecordDetails';
import { DeleteButton } from '@/components/admin/DeleteButton';
import { tablePage } from '@/components/admin/tablePage';
import { Field } from '@/components/common/FormDialog';
import { Badge } from '@/components/ui/badge';
import { Button } from '@/components/ui/button';
import { Input } from '@/components/ui/input';
import { Select } from '@/components/ui/select';
import { Switch } from '@/components/ui/switch';
import { Tabs, TabsContent, TabsList, TabsTrigger } from '@/components/ui/tabs';
import { TreeView, type TreeNode } from '@/components/ui/tree-view';
import { useAdminSearch } from '@/hooks/useAdminSearch';
import { formatBeijingDateTime } from '@/shared/beijingTime';
import { useAdminStore } from '@/stores/useAdminStore';

interface SystemSettingsDTO {
  billing_display_mode: 'credits' | 'cny' | string;
  credits_per_yuan: string;
  new_user_welcome_yuan?: string;
  default_trial_yuan?: string;
  register_enabled: boolean;
  sms_login_enabled: boolean;
  wechat_login_enabled: boolean;
  official_channel_enabled?: boolean;
  local_gateway_default_port?: number;
  offline_license_ttl_hours?: number;
  upload_mode?: string;
  topology_backup_days?: number;
  media_cache_ttl_days?: number;
  max_canvas_snapshot_mb?: number;
  moderation_zero_charge?: boolean;
  aigc_watermark_trace_enabled?: boolean;
  free_tier_brand_watermark?: boolean;
  plugin_registry_url?: string;
  docs_url?: string;
  support_contact?: string;
  [key: string]: unknown;
}

interface RawFileTreeNode {
  id?: string;
  key?: string;
  path?: string;
  name?: string;
  title?: string;
  label?: string;
  count?: number;
  file_count?: number;
  children?: RawFileTreeNode[];
}

interface ManagedFileDTO {
  file_id?: string;
  id?: string;
  user_id?: string;
  user_phone?: string;
  scene?: string;
  category?: string;
  folder_path?: string;
  folder?: string;
  object_key?: string;
  path?: string;
  file_name?: string;
  name?: string;
  content_type?: string;
  mime_type?: string;
  size_bytes?: number;
  signed_url?: string;
  url?: string;
  download_url?: string;
  created_at?: string;
}

const DEFAULT_SETTINGS: SystemSettingsDTO = {
  billing_display_mode: 'credits',
  credits_per_yuan: '100',
  new_user_welcome_yuan: '1.00',
  default_trial_yuan: '2.00',
  register_enabled: true,
  sms_login_enabled: false,
  wechat_login_enabled: false,
  official_channel_enabled: true,
  local_gateway_default_port: 19527,
  offline_license_ttl_hours: 72,
  upload_mode: 'local',
  topology_backup_days: 14,
  media_cache_ttl_days: 30,
  max_canvas_snapshot_mb: 25,
  moderation_zero_charge: true,
  aigc_watermark_trace_enabled: true,
  free_tier_brand_watermark: true,
  plugin_registry_url: '',
  docs_url: '',
  support_contact: '',
};

function mapRawFileTree(nodes: readonly RawFileTreeNode[]): TreeNode[] {
  return nodes.map((n, idx) => {
    const id = String(n.path ?? n.key ?? n.id ?? n.name ?? `dir-${idx}`);
    const label = String(n.name ?? n.title ?? n.label ?? id);
    const count = n.file_count ?? n.count;
    return {
      id,
      label,
      badge: count !== undefined ? String(count) : undefined,
      children: n.children?.length ? mapRawFileTree(n.children) : undefined,
    };
  });
}

function formatBytes(bytes?: number): string {
  if (!bytes || bytes <= 0) return '0 B';
  if (bytes < 1024) return `${bytes} B`;
  if (bytes < 1024 * 1024) return `${(bytes / 1024).toFixed(1)} KB`;
  return `${(bytes / (1024 * 1024)).toFixed(2)} MB`;
}

export function SettingsPage() {
  const { t } = useTranslation();
  const { search, updateSearch } = useAdminSearch();
  const sessionKey = useAdminStore((s) => s.sessionKey);
  const canWrite = useAdminStore((s) => s.hasPerm('system:write'));

  const activeTab = search.stab || 'billing';
  const [draft, setDraft] = useState<SystemSettingsDTO>(DEFAULT_SETTINGS);
  const [selectedFolder, setSelectedFolder] = useState<string>('');

  const settingsQuery = useQuery({
    queryKey: ['admin-system-settings', sessionKey],
    queryFn: async () => {
      const [sys, auth] = await Promise.all([
        adminRequest<SystemSettingsDTO>('/admin/api/v1/settings'),
        adminRequest<{
          register_enabled?: boolean;
          sms_login_enabled?: boolean;
          wechat_login_enabled?: boolean;
        }>('/admin/api/v1/auth/settings').catch(() => ({
          register_enabled: true,
          sms_login_enabled: false,
          wechat_login_enabled: false,
        })),
      ]);
      return {
        ...sys,
        register_enabled: auth.register_enabled ?? sys.register_enabled ?? true,
        sms_login_enabled: auth.sms_login_enabled ?? sys.sms_login_enabled ?? false,
        wechat_login_enabled: auth.wechat_login_enabled ?? sys.wechat_login_enabled ?? false,
      };
    },
  });

  useEffect(() => {
    if (settingsQuery.data) {
      setDraft({ ...DEFAULT_SETTINGS, ...settingsQuery.data });
    }
  }, [settingsQuery.data]);

  const saveSettingsMutation = useMutation({
    mutationFn: async (payload: SystemSettingsDTO) => {
      await Promise.all([
        adminRequest('/admin/api/v1/settings', { method: 'PUT', body: payload }),
        adminRequest('/admin/api/v1/auth/settings', {
          method: 'PUT',
          body: { register_enabled: Boolean(payload.register_enabled) },
        }),
      ]);
    },
    onSuccess: () => {
      toast.success(t('common.savedSuccess'));
      void queryClient.invalidateQueries({ queryKey: ['admin-system-settings'] });
      void queryClient.invalidateQueries({ queryKey: ['admin-settings-brief'] });
    },
    onError: (err) => toast.error(err instanceof Error ? err.message : t('common.actionFailed')),
  });

  const filePage = tablePage(search, 'files', 20, 100);

  const fileTreeQuery = useQuery({
    queryKey: ['admin-system-file-tree', sessionKey],
    enabled: activeTab === 'files',
    queryFn: async () => {
      const raw = await adminRequest<unknown>('/admin/api/v1/files/tree');
      if (Array.isArray(raw)) return mapRawFileTree(raw as RawFileTreeNode[]);
      if (raw && typeof raw === 'object' && 'tree' in raw && Array.isArray((raw as { tree: unknown }).tree)) {
        return mapRawFileTree((raw as { tree: RawFileTreeNode[] }).tree);
      }
      return mapRawFileTree(normalizePage<RawFileTreeNode>(raw).items);
    },
  });

  const filesQuery = useQuery({
    queryKey: [
      'admin-system-files',
      sessionKey,
      filePage.page,
      filePage.pageSize,
      selectedFolder,
      search.files_keyword ?? '',
    ],
    enabled: activeTab === 'files',
    queryFn: async () => {
      const raw = await adminRequest<unknown>('/admin/api/v1/files', {
        query: {
          page: filePage.page,
          page_size: filePage.pageSize,
          prefix: selectedFolder || undefined,
          category: selectedFolder || undefined,
          folder: selectedFolder || undefined,
          keyword: search.files_keyword,
        },
      });
      const res = normalizePage<ManagedFileDTO>(raw, filePage.page, filePage.pageSize);
      return {
        ...res,
        items: res.items.map((f, i) => ({
          ...f,
          _id: String(f.file_id || f.id || f.path || `f-${i}`),
        })),
      };
    },
  });

  type FileRow = ManagedFileDTO & { _id: string };

  const fileColumns = useMemo<ColumnDef<FileRow>[]>(
    () => [
      {
        id: 'name',
        header: '文件名 / 存储标识',
        size: 230,
        cell: ({ row }) => (
          <div className="space-y-0.5">
            <div className="truncate font-medium text-foreground">
              {row.original.file_name || row.original.name || row.original.path || row.original._id}
            </div>
            <RecordId label="文件 ID" value={row.original._id} />
          </div>
        ),
      },
      {
        id: 'mime_type',
        header: 'MIME 类型 / 目录',
        size: 165,
        cell: ({ row }) => (
          <div className="space-y-0.5">
            <Badge tone="outline">
              {row.original.content_type || row.original.mime_type || 'application/octet-stream'}
            </Badge>
            {(row.original.folder_path || row.original.scene || row.original.category || row.original.folder) && (
              <div className="font-mono text-xs text-muted-foreground">
                {row.original.scene
                  ? `${row.original.scene}:${row.original.folder_path || ''}`
                  : row.original.folder_path || row.original.category || row.original.folder}
              </div>
            )}
          </div>
        ),
      },
      {
        id: 'size_bytes',
        header: '文件大小',
        size: 110,
        meta: { align: 'right' },
        cell: ({ row }) => <span className="tabular-nums">{formatBytes(row.original.size_bytes)}</span>,
      },
      {
        id: 'user_id',
        header: '归属用户',
        size: 155,
        cell: ({ row }) =>
          row.original.user_id ? <RecordId label="用户 ID" value={row.original.user_id} /> : '系统公共',
      },
      {
        id: 'created_at',
        header: '上传时间',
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
        size: 185,
        enableHiding: false,
        cell: ({ row }) => {
          const f = row.original;
          const link = f.signed_url || f.url || f.download_url;
          return (
            <div className="flex flex-wrap items-center justify-center gap-1">
              <RecordDetails
                title={f.file_name || f.name || f._id}
                fields={[
                  ['文件 ID', <RecordId key="id" label="文件 ID" value={f._id} full />],
                  ['存储路径', f.object_key || f.folder_path || f.path || f.folder || f.category || '—'],
                  ['MIME 类型', f.content_type || f.mime_type || '—'],
                  ['字节大小', `${formatBytes(f.size_bytes)} (${f.size_bytes ?? 0} B)`],
                  ['归属用户', f.user_phone ? `${f.user_phone} (${f.user_id || ''})` : f.user_id || '—'],
                  ['上传时间', formatBeijingDateTime(f.created_at)],
                ]}
              />
              {link && (
                <a
                  href={link}
                  target="_blank"
                  rel="noreferrer"
                  className="inline-flex items-center gap-1 px-1 text-xs font-medium text-primary no-underline hover:underline"
                >
                  预览 <ExternalLink className="size-3" />
                </a>
              )}
              {canWrite && (
                <DeleteButton
                  onDelete={async () => {
                    await adminRequest(`/admin/api/v1/files/${encodeURIComponent(f._id)}`, { method: 'DELETE' });
                    toast.success(t('common.actionSuccess'));
                    void filesQuery.refetch();
                    void fileTreeQuery.refetch();
                  }}
                />
              )}
            </div>
          );
        },
      },
    ],
    [canWrite, fileTreeQuery, filesQuery, t],
  );

  return (
    <div className="grid gap-4">
      <div className="flex flex-wrap items-center justify-between gap-3 rounded-2xl border border-solid border-border/85 bg-card px-5 py-4">
        <div className="flex items-center gap-2.5">
          <SlidersHorizontal className="size-5 text-primary" />
          <div>
            <h1 className="m-0 text-lg font-semibold tracking-tight">{t('menu.systemSettings')}</h1>
            <p className="m-0 text-xs text-muted-foreground">
              配置全局计费展示单位与汇率、注册/短信/微信登录开关、AIGC 合规策略与云存储文件树管理
            </p>
          </div>
        </div>
        {activeTab !== 'files' && canWrite && (
          <Button
            disabled={saveSettingsMutation.isPending || settingsQuery.isLoading}
            onClick={() => saveSettingsMutation.mutate(draft)}
          >
            {saveSettingsMutation.isPending ? <LoaderCircle className="motion-safe:animate-spin" /> : <Save />}
            保存全局设置
          </Button>
        )}
      </div>

      <Tabs value={activeTab} onValueChange={(next) => updateSearch({ ...search, stab: next })}>
        <TabsList variant="line" className="px-1">
          <TabsTrigger value="billing">计费单位与汇率</TabsTrigger>
          <TabsTrigger value="auth">注册与登录认证</TabsTrigger>
          <TabsTrigger value="compliance">存储、合规与外链</TabsTrigger>
          <TabsTrigger value="files">
            <FolderTree className="size-4" />
            云存储文件树管理
          </TabsTrigger>
        </TabsList>

        <TabsContent value="billing" className="mt-4">
          <section className="grid gap-5 rounded-2xl border border-solid border-border/85 bg-card p-5">
            <div className="grid grid-cols-1 gap-4 sm:grid-cols-2 lg:grid-cols-3">
              <Field
                id="st-display-mode"
                label="客户端计费展示单位 (billing_display_mode)"
                hint="底层账本始终为 6 位小数人民币 (NUMERIC 20,6)，此处仅控制客户端界面展示形态"
              >
                <Select
                  id="st-display-mode"
                  disabled={!canWrite}
                  value={String(draft.billing_display_mode || 'credits')}
                  options={[
                    { value: 'credits', label: '算力积分模式 (credits，如 100 积分)' },
                    { value: 'cny', label: '人民币直显模式 (cny，如 ¥1.00)' },
                  ]}
                  onValueChange={(v) => setDraft({ ...draft, billing_display_mode: v })}
                />
              </Field>
              <Field id="st-cpy" label="人民币兑积分汇率 (1 元 = N 积分)" hint="默认 100，即 ¥1.00 = 100 积分">
                <Input
                  id="st-cpy"
                  disabled={!canWrite}
                  value={draft.credits_per_yuan}
                  onChange={(e) => setDraft({ ...draft, credits_per_yuan: e.target.value })}
                />
              </Field>
              <Field id="st-welcome" label="新用户首次注册体验赠金 (¥)">
                <Input
                  id="st-welcome"
                  disabled={!canWrite}
                  value={draft.new_user_welcome_yuan ?? '0.00'}
                  onChange={(e) => setDraft({ ...draft, new_user_welcome_yuan: e.target.value })}
                />
              </Field>
              <Field id="st-trial" label="26h 试用默认赠送基准 (¥)">
                <Input
                  id="st-trial"
                  disabled={!canWrite}
                  value={draft.default_trial_yuan ?? '0.00'}
                  onChange={(e) => setDraft({ ...draft, default_trial_yuan: e.target.value })}
                />
              </Field>
            </div>
          </section>
        </TabsContent>

        <TabsContent value="auth" className="mt-4">
          <section className="grid gap-5 rounded-2xl border border-solid border-border/85 bg-card p-5">
            <div className="grid grid-cols-1 gap-4 sm:grid-cols-2">
              <label className="flex items-center justify-between rounded-xl border border-solid border-border p-4">
                <div>
                  <div className="font-semibold">允许新用户开放注册 (register_enabled)</div>
                  <div className="text-xs text-muted-foreground">关闭后仅允许已存在账号或后台手动开通账号登录</div>
                </div>
                <Switch
                  disabled={!canWrite}
                  checked={Boolean(draft.register_enabled)}
                  onCheckedChange={(v) => setDraft({ ...draft, register_enabled: v })}
                />
              </label>

              <label className="flex items-center justify-between rounded-xl border border-solid border-border p-4 opacity-85">
                <div>
                  <div className="font-semibold">手机短信验证码登录状态 (sms_login_enabled)</div>
                  <div className="text-xs text-muted-foreground">由服务端 TENCENT_SMS_ENABLED 环境变量自动探测决定</div>
                </div>
                <Switch disabled checked={Boolean(draft.sms_login_enabled)} />
              </label>

              <label className="flex items-center justify-between rounded-xl border border-solid border-border p-4 opacity-85">
                <div>
                  <div className="font-semibold">微信开放平台扫码登录状态 (wechat_login_enabled)</div>
                  <div className="text-xs text-muted-foreground">由服务端 WECHAT_AUTH_ENABLED 环境变量自动探测决定</div>
                </div>
                <Switch disabled checked={Boolean(draft.wechat_login_enabled)} />
              </label>

              <label className="flex items-center justify-between rounded-xl border border-solid border-border p-4">
                <div>
                  <div className="font-semibold">启用官方云端算力网关 (official_channel_enabled)</div>
                  <div className="text-xs text-muted-foreground">关闭时客户端仅允许会员使用本地 BYOK 密钥调用</div>
                </div>
                <Switch
                  disabled={!canWrite}
                  checked={draft.official_channel_enabled !== false}
                  onCheckedChange={(v) => setDraft({ ...draft, official_channel_enabled: v })}
                />
              </label>
            </div>

            <div className="grid grid-cols-1 gap-4 sm:grid-cols-2">
              <Field id="st-port" label="桌面单端口本地网关默认端口" hint="架构基线默认 127.0.0.1:19527">
                <Input
                  id="st-port"
                  type="number"
                  disabled={!canWrite}
                  value={String(draft.local_gateway_default_port ?? 19527)}
                  onChange={(e) =>
                    setDraft({ ...draft, local_gateway_default_port: Number(e.target.value) || 19527 })
                  }
                />
              </Field>
              <Field id="st-ttl" label="客户端离线授权缓存有效期 (小时)">
                <Input
                  id="st-ttl"
                  type="number"
                  disabled={!canWrite}
                  value={String(draft.offline_license_ttl_hours ?? 72)}
                  onChange={(e) =>
                    setDraft({ ...draft, offline_license_ttl_hours: Number(e.target.value) || 72 })
                  }
                />
              </Field>
            </div>
          </section>
        </TabsContent>

        <TabsContent value="compliance" className="mt-4">
          <section className="grid gap-5 rounded-2xl border border-solid border-border/85 bg-card p-5">
            <div className="grid grid-cols-1 gap-4 sm:grid-cols-3">
              <Field id="st-upload" label="对象存储驱动模式">
                <Select
                  id="st-upload"
                  disabled={!canWrite}
                  value={String(draft.upload_mode || 'local')}
                  options={[
                    { value: 'local', label: '本地签名磁盘存储 (local)' },
                    { value: 'cos', label: '腾讯云对象存储 COS (cos)' },
                    { value: 'oss', label: '阿里云对象存储 OSS (oss)' },
                  ]}
                  onValueChange={(v) => setDraft({ ...draft, upload_mode: v })}
                />
              </Field>
              <Field id="st-ret" label="画布云备份保留天数 (topology_backup_days)">
                <Input
                  id="st-ret"
                  type="number"
                  disabled={!canWrite}
                  value={String(draft.topology_backup_days ?? 14)}
                  onChange={(e) =>
                    setDraft({ ...draft, topology_backup_days: Number(e.target.value) || 14 })
                  }
                />
              </Field>
              <Field id="st-snap" label="单画布快照体积上限 (MB)">
                <Input
                  id="st-snap"
                  type="number"
                  disabled={!canWrite}
                  value={String(draft.max_canvas_snapshot_mb ?? 25)}
                  onChange={(e) =>
                    setDraft({ ...draft, max_canvas_snapshot_mb: Number(e.target.value) || 25 })
                  }
                />
              </Field>
            </div>

            <div className="grid grid-cols-1 gap-4 sm:grid-cols-2">
              <label className="flex items-center justify-between rounded-xl border border-solid border-border p-4">
                <div>
                  <div className="font-semibold">合规审核拦截零扣费保护 (moderation_zero_charge)</div>
                  <div className="text-xs text-muted-foreground">输入触发合规拦截时自动全额释放预冻结资金</div>
                </div>
                <Switch
                  disabled={!canWrite}
                  checked={draft.moderation_zero_charge !== false}
                  onCheckedChange={(v) => setDraft({ ...draft, moderation_zero_charge: v })}
                />
              </label>

              <label className="flex items-center justify-between rounded-xl border border-solid border-border p-4">
                <div>
                  <div className="font-semibold">强制写入 AIGC 隐式溯源元数据标识</div>
                  <div className="text-xs text-muted-foreground">满足生成式人工智能服务合成内容标识合规要求</div>
                </div>
                <Switch
                  disabled={!canWrite}
                  checked={draft.aigc_watermark_trace_enabled !== false}
                  onCheckedChange={(v) => setDraft({ ...draft, aigc_watermark_trace_enabled: v })}
                />
              </label>
            </div>

            <div className="grid grid-cols-1 gap-4 sm:grid-cols-3">
              <Field id="st-docs" label="官方文档中心 URL">
                <Input
                  id="st-docs"
                  disabled={!canWrite}
                  placeholder="https://docs.halocanvas.com"
                  value={draft.docs_url ?? ''}
                  onChange={(e) => setDraft({ ...draft, docs_url: e.target.value })}
                />
              </Field>
              <Field id="st-plugin" label="插件与 Skill 市场源 URL">
                <Input
                  id="st-plugin"
                  disabled={!canWrite}
                  value={draft.plugin_registry_url ?? ''}
                  onChange={(e) => setDraft({ ...draft, plugin_registry_url: e.target.value })}
                />
              </Field>
              <Field id="st-support" label="客服与技术支持联系方式">
                <Input
                  id="st-support"
                  disabled={!canWrite}
                  value={draft.support_contact ?? ''}
                  onChange={(e) => setDraft({ ...draft, support_contact: e.target.value })}
                />
              </Field>
            </div>
          </section>
        </TabsContent>

        <TabsContent value="files" className="mt-4">
          <div className="grid grid-cols-1 items-start gap-4 xl:grid-cols-[19rem_minmax(0,1fr)]">
            <aside className="rounded-2xl border border-solid border-border/85 bg-card p-4">
              <div className="mb-3 flex items-center gap-2 text-sm font-semibold">
                <HardDrive className="size-4 text-primary" />
                存储目录树
              </div>
              <TreeView
                nodes={fileTreeQuery.data ?? []}
                value={selectedFolder}
                ariaLabel="云存储目录树"
                loading={fileTreeQuery.isLoading}
                defaultExpandDepth={2}
                allOption={{ label: '全部存储文件' }}
                onValueChange={(id) => {
                  setSelectedFolder(id);
                  updateSearch({ ...search, files_page: '1' });
                }}
              />
            </aside>

            <DataTable
              headingLevel="h2"
              title={selectedFolder ? `文件列表 · ${selectedFolder}` : '全部云存储文件'}
              description="查看与清理画布多媒体附件、生成产物缓存与云同步快照对象。"
              data={filesQuery.data?.items ?? []}
              rowKey="_id"
              columns={fileColumns}
              urlPrefix="files"
              remotePage={{
                total: filesQuery.data?.total ?? 0,
                exportRows: async () => {
                  const list = await fetchAllAdminPages<ManagedFileDTO>('/admin/api/v1/files', {
                    prefix: selectedFolder || undefined,
                    category: selectedFolder || undefined,
                    folder: selectedFolder || undefined,
                    keyword: search.files_keyword,
                  });
                  return list.map((f, i) => ({
                    ...f,
                    _id: String(f.file_id || f.id || f.path || `f-${i}`),
                  }));
                },
              }}
              loading={filesQuery.isLoading}
              error={filesQuery.error instanceof Error ? filesQuery.error.message : null}
              onRefresh={() => {
                void filesQuery.refetch();
                void fileTreeQuery.refetch();
              }}
              exportFileName="halo_storage_files"
              filters={[{ name: 'keyword', label: '文件名 / 用户 ID', placeholder: '搜索文件名或归属用户…' }]}
              bulkActions={
                canWrite
                  ? (selected, clear) => (
                      <DeleteButton
                        batch
                        onDelete={async () => {
                          for (const f of selected) {
                            await adminRequest(`/admin/api/v1/files/${encodeURIComponent(f._id)}`, {
                              method: 'DELETE',
                            });
                          }
                          clear();
                          toast.success(t('common.actionSuccess'));
                          void filesQuery.refetch();
                          void fileTreeQuery.refetch();
                        }}
                      />
                    )
                  : undefined
              }
            />
          </div>
        </TabsContent>
      </Tabs>
    </div>
  );
}
