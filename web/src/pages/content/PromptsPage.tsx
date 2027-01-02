import { useMemo, useState } from 'react';
import { useMutation, useQuery } from '@tanstack/react-query';
import type { ColumnDef } from '@tanstack/react-table';
import { BookOpen, Globe, Pencil, Plus, RefreshCw } from 'lucide-react';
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
import { Tabs, TabsList, TabsTrigger } from '@/components/ui/tabs';
import { Textarea } from '@/components/ui/textarea';
import { useAdminSearch } from '@/hooks/useAdminSearch';
import { formatBeijingDateTime } from '@/shared/beijingTime';
import { MODALITY_TABS } from '@/shared/modelPresets';
import { useDictOptions } from '@/shared/useDictOptions';
import { useAdminStore } from '@/stores/useAdminStore';

interface PromptTemplateDTO {
  id: string;
  title: string;
  category: string;
  media_type: string;
  prompt?: string;
  prompt_text: string;
  negative_prompt?: string;
  cover_url?: string;
  tags?: string[];
  source_id?: string;
  sort_order?: number;
  is_published?: boolean;
  is_active: boolean;
  updated_at?: string;
}

interface PromptSourceDTO {
  id: string;
  name: string;
  source_type?: string;
  url?: string;
  source_url: string;
  homepage?: string;
  category?: string;
  default_category: string;
  sync_interval_minutes?: number;
  last_synced_at?: string;
  last_sync_status?: string;
  last_error?: string;
  cached_count?: number;
  imported_count?: number;
  is_enabled?: boolean;
  is_active: boolean;
}

export function PromptsPage() {
  const { t } = useTranslation();
  const { search, updateSearch } = useAdminSearch();
  const sessionKey = useAdminStore((s) => s.sessionKey);
  const canWrite = useAdminStore((s) => s.hasPerm('content:write'));
  const { selectOptions, findDictItem } = useDictOptions();

  const activeTab = search.ptab === 'sources' ? 'sources' : 'templates';
  const [editingTpl, setEditingTpl] = useState<PromptTemplateDTO | null>(null);
  const [editingSrc, setEditingSrc] = useState<PromptSourceDTO | null>(null);
  const [syncingId, setSyncingId] = useState<string | null>(null);

  const promptsQuery = useQuery({
    queryKey: ['admin-content-prompts', sessionKey],
    enabled: activeTab === 'templates',
    queryFn: async () => {
      const raw = await adminRequest<unknown>('/admin/api/v1/prompts', {
        query: { page: 1, page_size: 200 },
      });
      return normalizePage<PromptTemplateDTO>(raw, 1, 200).items.map((it) => ({
        ...it,
        prompt_text: it.prompt_text ?? it.prompt ?? '',
        is_active: it.is_active ?? it.is_published ?? true,
      }));
    },
  });

  const sourcesQuery = useQuery({
    queryKey: ['admin-content-prompt-sources', sessionKey],
    enabled: activeTab === 'sources',
    queryFn: async () => {
      const raw = await adminRequest<unknown>('/admin/api/v1/prompt-sources', {
        query: { page: 1, page_size: 200 },
      });
      return normalizePage<PromptSourceDTO>(raw, 1, 200).items.map((it) => ({
        ...it,
        source_type: it.source_type || 'github_json',
        source_url: it.source_url ?? it.url ?? '',
        default_category: it.default_category ?? it.category ?? '社区精选',
        imported_count: it.imported_count ?? it.cached_count ?? 0,
        is_active: it.is_active ?? it.is_enabled ?? true,
      }));
    },
  });

  const saveTplMutation = useMutation({
    mutationFn: (payload: PromptTemplateDTO) =>
      adminRequest('/admin/api/v1/prompts', {
        method: 'POST',
        body: {
          ...payload,
          prompt: payload.prompt_text,
          is_published: payload.is_active,
        },
      }),
    onSuccess: () => {
      toast.success(t('common.savedSuccess'));
      setEditingTpl(null);
      void queryClient.invalidateQueries({ queryKey: ['admin-content-prompts'] });
    },
    onError: (err) => toast.error(err instanceof Error ? err.message : t('common.actionFailed')),
  });

  const saveSrcMutation = useMutation({
    mutationFn: (payload: PromptSourceDTO) =>
      adminRequest('/admin/api/v1/prompt-sources', {
        method: 'POST',
        body: {
          ...payload,
          url: payload.source_url,
          category: payload.default_category,
          is_enabled: payload.is_active,
        },
      }),
    onSuccess: () => {
      toast.success(t('common.savedSuccess'));
      setEditingSrc(null);
      void queryClient.invalidateQueries({ queryKey: ['admin-content-prompt-sources'] });
    },
    onError: (err) => toast.error(err instanceof Error ? err.message : t('common.actionFailed')),
  });

  async function triggerSourceSync(id: string) {
    setSyncingId(id);
    try {
      const res = await adminRequest<{ imported?: number; cached_count?: number; message?: string; last_error?: string }>(
        `/admin/api/v1/prompt-sources/${encodeURIComponent(id)}/sync`,
        { method: 'POST' },
      );
      if (res.last_error) {
        toast.warning(`拉取遇到异常：${res.last_error}`);
      } else {
        toast.success(res.message || `订阅源同步完成（入库 ${res.cached_count ?? res.imported ?? 0} 条）`);
      }
      void sourcesQuery.refetch();
      void queryClient.invalidateQueries({ queryKey: ['admin-content-prompts'] });
    } catch (err) {
      toast.error(err instanceof Error ? err.message : '订阅源同步失败');
    } finally {
      setSyncingId(null);
    }
  }

  const tplCategoryOptions = selectOptions('prompt_template_category');
  const srcCategoryOptions = selectOptions('prompt_source_category');

  const tplColumns = useMemo<ColumnDef<PromptTemplateDTO>[]>(
    () => [
      {
        id: 'title',
        header: '模板标题',
        size: 195,
        cell: ({ row }) => (
          <div className="space-y-0.5">
            <div className="font-semibold text-foreground">{row.original.title}</div>
            <RecordId label="模板 ID" value={row.original.id} />
          </div>
        ),
      },
      {
        id: 'category',
        header: '分类 / 适用模态',
        size: 165,
        cell: ({ row }) => {
          const catItem = findDictItem('prompt_template_category', row.original.category);
          const modTab = MODALITY_TABS.find((m) => m.key === row.original.media_type);
          return (
            <div className="flex flex-wrap gap-1">
              <Badge tone={catItem?.tag_color || 'blue'}>{catItem?.item_label || row.original.category}</Badge>
              <Badge tone={modTab?.tagColor || 'outline'}>{modTab?.shortLabel || row.original.media_type}</Badge>
            </div>
          );
        },
      },
      {
        id: 'prompt_text',
        header: '提示词正文摘要',
        size: 300,
        cell: ({ row }) => (
          <div className="line-clamp-2 text-xs text-muted-foreground">{row.original.prompt_text}</div>
        ),
      },
      {
        id: 'is_active',
        header: '上架',
        size: 90,
        cell: ({ row }) => (
          <Switch
            aria-label={`切换提示词 ${row.original.title}`}
            disabled={!canWrite || saveTplMutation.isPending}
            checked={row.original.is_active}
            onCheckedChange={(checked) => saveTplMutation.mutate({ ...row.original, is_active: checked })}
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
                  ['模板 ID', <RecordId key="id" label="模板 ID" value={item.id} full />],
                  ['分类', item.category],
                  ['适用模态', item.media_type],
                  ['正向提示词', item.prompt_text],
                  ['负向提示词', item.negative_prompt || '—'],
                  ['更新时间', formatBeijingDateTime(item.updated_at)],
                ]}
              />
              {canWrite && (
                <>
                  <Button variant="link" size="link" onClick={() => setEditingTpl({ ...item })}>
                    <Pencil />
                    {t('common.edit')}
                  </Button>
                  <DeleteButton
                    onDelete={async () => {
                      await adminRequest(`/admin/api/v1/prompts/${encodeURIComponent(item.id)}`, { method: 'DELETE' });
                      toast.success(t('common.actionSuccess'));
                      void promptsQuery.refetch();
                    }}
                  />
                </>
              )}
            </div>
          );
        },
      },
    ],
    [canWrite, findDictItem, promptsQuery, saveTplMutation, t],
  );

  const srcColumns = useMemo<ColumnDef<PromptSourceDTO>[]>(
    () => [
      {
        id: 'name',
        header: '订阅源名称',
        size: 190,
        cell: ({ row }) => (
          <div className="space-y-0.5">
            <div className="font-semibold text-foreground">{row.original.name}</div>
            <Badge tone="outline">{row.original.source_type}</Badge>
          </div>
        ),
      },
      {
        id: 'source_url',
        header: '远程 JSON / Feed 地址',
        size: 270,
        cell: ({ row }) => (
          <code className="block truncate text-xs" title={row.original.source_url}>
            {row.original.source_url}
          </code>
        ),
      },
      {
        id: 'default_category',
        header: '默认归属分类',
        size: 135,
        cell: ({ row }) => {
          const d = findDictItem('prompt_source_category', row.original.default_category);
          return <Badge tone={d?.tag_color || 'blue'}>{d?.item_label || row.original.default_category}</Badge>;
        },
      },
      {
        id: 'sync_state',
        header: '最近同步记录',
        size: 185,
        cell: ({ row }) => (
          <div className="space-y-0.5 text-xs">
            <div className="tabular-nums">{formatBeijingDateTime(row.original.last_synced_at)}</div>
            <div className="text-muted-foreground">累计入库 {row.original.imported_count ?? 0} 条</div>
          </div>
        ),
      },
      {
        id: 'is_active',
        header: '自动同步',
        size: 95,
        cell: ({ row }) => (
          <Switch
            aria-label={`切换订阅源 ${row.original.name}`}
            disabled={!canWrite || saveSrcMutation.isPending}
            checked={row.original.is_active}
            onCheckedChange={(checked) => saveSrcMutation.mutate({ ...row.original, is_active: checked })}
          />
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
              {canWrite && (
                <Button
                  variant="link"
                  size="link"
                  disabled={syncingId === item.id}
                  onClick={() => void triggerSourceSync(item.id)}
                >
                  <RefreshCw className={syncingId === item.id ? 'motion-safe:animate-spin' : ''} />
                  立即拉取
                </Button>
              )}
              {canWrite && (
                <>
                  <Button variant="link" size="link" onClick={() => setEditingSrc({ ...item })}>
                    <Pencil />
                    {t('common.edit')}
                  </Button>
                  <DeleteButton
                    onDelete={async () => {
                      await adminRequest(`/admin/api/v1/prompt-sources/${encodeURIComponent(item.id)}`, {
                        method: 'DELETE',
                      });
                      toast.success(t('common.actionSuccess'));
                      void sourcesQuery.refetch();
                    }}
                  />
                </>
              )}
            </div>
          );
        },
      },
    ],
    [canWrite, findDictItem, saveSrcMutation, sourcesQuery, syncingId, t],
  );

  const tabHeader = (
    <Tabs value={activeTab} onValueChange={(v) => updateSearch({ ...search, ptab: v })}>
      <TabsList variant="pill">
        <TabsTrigger value="templates">
          <BookOpen className="size-3.5" />
          提示词模板库
        </TabsTrigger>
        <TabsTrigger value="sources">
          <Globe className="size-3.5" />
          外部订阅源同步
        </TabsTrigger>
      </TabsList>
    </Tabs>
  );

  return (
    <>
      {activeTab === 'templates' ? (
        <DataTable
          title={t('menu.contentPrompts')}
          description="维护无限画布灵感面板内置的分镜脚本、图像构图与配音提示词模板，或切换至外部订阅源定时拉取。"
          topSlot={tabHeader}
          data={promptsQuery.data ?? []}
          rowKey="id"
          columns={tplColumns}
          urlPrefix="prompts"
          loading={promptsQuery.isLoading}
          error={promptsQuery.error instanceof Error ? promptsQuery.error.message : null}
          onRefresh={() => void promptsQuery.refetch()}
          exportFileName="halo_prompt_templates"
          filters={[
            { name: 'keyword', label: '搜索模板', placeholder: '标题或提示词正文…' },
            { name: 'category', label: '模板分类', options: tplCategoryOptions },
          ]}
          matchFilter={(row, filters) => {
            const kw = (filters.keyword || '').toLowerCase();
            if (kw && !row.title.toLowerCase().includes(kw) && !row.prompt_text.toLowerCase().includes(kw)) return false;
            if (filters.category && row.category !== filters.category) return false;
            return true;
          }}
          actions={
            canWrite && (
              <Button
                onClick={() =>
                  setEditingTpl({
                    id: '',
                    title: '',
                    category: tplCategoryOptions[0]?.value || '影视分镜',
                    media_type: 'image',
                    prompt_text: '',
                    negative_prompt: '',
                    cover_url: '',
                    sort_order: 10,
                    is_active: true,
                  })
                }
              >
                <Plus />
                新建模板
              </Button>
            )
          }
          bulkActions={
            canWrite
              ? (selected, clear) => (
                  <DeleteButton
                    batch
                    onDelete={async () => {
                      for (const it of selected) {
                        await adminRequest(`/admin/api/v1/prompts/${encodeURIComponent(it.id)}`, { method: 'DELETE' });
                      }
                      clear();
                      toast.success(t('common.actionSuccess'));
                      void promptsQuery.refetch();
                    }}
                  />
                )
              : undefined
          }
        />
      ) : (
        <DataTable
          title="外部提示词订阅源"
          description="订阅开源社区或企业远程 JSON 提示词源，支持定时自动同步与一键手工拉取。"
          topSlot={tabHeader}
          data={sourcesQuery.data ?? []}
          rowKey="id"
          columns={srcColumns}
          urlPrefix="psrc"
          loading={sourcesQuery.isLoading}
          error={sourcesQuery.error instanceof Error ? sourcesQuery.error.message : null}
          onRefresh={() => void sourcesQuery.refetch()}
          exportFileName="halo_prompt_sources"
          actions={
            canWrite && (
              <Button
                onClick={() =>
                  setEditingSrc({
                    id: '',
                    name: '',
                    source_type: 'github_json',
                    source_url: '',
                    default_category: srcCategoryOptions[0]?.value || '社区精选',
                    sync_interval_minutes: 360,
                    is_active: true,
                  })
                }
              >
                <Plus />
                新增订阅源
              </Button>
            )
          }
          bulkActions={
            canWrite
              ? (selected, clear) => (
                  <DeleteButton
                    batch
                    onDelete={async () => {
                      for (const it of selected) {
                        await adminRequest(`/admin/api/v1/prompt-sources/${encodeURIComponent(it.id)}`, {
                          method: 'DELETE',
                        });
                      }
                      clear();
                      toast.success(t('common.actionSuccess'));
                      void sourcesQuery.refetch();
                    }}
                  />
                )
              : undefined
          }
        />
      )}

      {editingTpl && (
        <FormDialog
          wide
          title={editingTpl.id ? `编辑提示词 · ${editingTpl.title}` : '新建提示词模板'}
          busy={saveTplMutation.isPending}
          onClose={() => setEditingTpl(null)}
          onSubmit={(e) => {
            e.preventDefault();
            if (!editingTpl.title.trim() || !editingTpl.prompt_text.trim()) {
              toast.error('请填写模板标题和提示词内容');
              return;
            }
            saveTplMutation.mutate({
              ...editingTpl,
              title: editingTpl.title.trim(),
              prompt_text: editingTpl.prompt_text.trim(),
            });
          }}
        >
          <div className="grid grid-cols-1 gap-4 sm:grid-cols-3">
            <Field id="tpl-title" label="模板标题" required>
              <Input
                id="tpl-title"
                value={editingTpl.title}
                onChange={(e) => setEditingTpl({ ...editingTpl, title: e.target.value })}
              />
            </Field>
            <Field id="tpl-cat" label="所属分类">
              <Select
                id="tpl-cat"
                value={editingTpl.category}
                options={tplCategoryOptions}
                onValueChange={(v) => setEditingTpl({ ...editingTpl, category: v })}
              />
            </Field>
            <Field id="tpl-mod" label="适用模态">
              <Select
                id="tpl-mod"
                value={editingTpl.media_type}
                options={MODALITY_TABS.map((m) => ({ value: m.key, label: m.label }))}
                onValueChange={(v) => setEditingTpl({ ...editingTpl, media_type: v })}
              />
            </Field>
          </div>
          <Field id="tpl-prompt" label="正向提示词 (Prompt)" required>
            <Textarea
              id="tpl-prompt"
              rows={4}
              value={editingTpl.prompt_text}
              onChange={(e) => setEditingTpl({ ...editingTpl, prompt_text: e.target.value })}
            />
          </Field>
          <Field id="tpl-neg" label="负向提示词 (Negative Prompt)">
            <Textarea
              id="tpl-neg"
              rows={2}
              value={editingTpl.negative_prompt ?? ''}
              onChange={(e) => setEditingTpl({ ...editingTpl, negative_prompt: e.target.value })}
            />
          </Field>
          <div className="grid grid-cols-1 gap-4 sm:grid-cols-2">
            <Field id="tpl-cover" label="封面预览图 URL (可选)">
              <Input
                id="tpl-cover"
                value={editingTpl.cover_url ?? ''}
                onChange={(e) => setEditingTpl({ ...editingTpl, cover_url: e.target.value })}
              />
            </Field>
            <Field id="tpl-sort" label="排序权重">
              <Input
                id="tpl-sort"
                type="number"
                value={String(editingTpl.sort_order ?? 10)}
                onChange={(e) => setEditingTpl({ ...editingTpl, sort_order: Number(e.target.value) || 10 })}
              />
            </Field>
          </div>
          <label className="flex items-center gap-2.5 text-sm font-medium">
            <Switch
              checked={editingTpl.is_active}
              onCheckedChange={(v) => setEditingTpl({ ...editingTpl, is_active: v })}
            />
            启用并在画布灵感库展示
          </label>
        </FormDialog>
      )}

      {editingSrc && (
        <FormDialog
          title={editingSrc.id ? `编辑订阅源 · ${editingSrc.name}` : '新增外部提示词订阅源'}
          busy={saveSrcMutation.isPending}
          onClose={() => setEditingSrc(null)}
          onSubmit={(e) => {
            e.preventDefault();
            if (!editingSrc.name.trim() || !editingSrc.source_url.trim()) {
              toast.error('请填写订阅源名称与 URL');
              return;
            }
            saveSrcMutation.mutate({
              ...editingSrc,
              name: editingSrc.name.trim(),
              source_url: editingSrc.source_url.trim(),
            });
          }}
        >
          <Field id="src-name" label="订阅源名称" required>
            <Input
              id="src-name"
              value={editingSrc.name}
              onChange={(e) => setEditingSrc({ ...editingSrc, name: e.target.value })}
            />
          </Field>
          <div className="grid grid-cols-1 gap-4 sm:grid-cols-2">
            <Field id="src-type" label="数据源协议类型">
              <Select
                id="src-type"
                value={editingSrc.source_type || 'github_json'}
                options={[
                  { value: 'github_json', label: 'GitHub / 远程 JSON 数组' },
                  { value: 'remote_api', label: '标准 REST API' },
                ]}
                onValueChange={(v) => setEditingSrc({ ...editingSrc, source_type: v })}
              />
            </Field>
            <Field id="src-cat" label="默认入库分类">
              <Select
                id="src-cat"
                value={editingSrc.default_category}
                options={srcCategoryOptions}
                onValueChange={(v) => setEditingSrc({ ...editingSrc, default_category: v })}
              />
            </Field>
          </div>
          <Field id="src-url" label="远程数据 URL" required>
            <Input
              id="src-url"
              placeholder="https://..."
              value={editingSrc.source_url}
              onChange={(e) => setEditingSrc({ ...editingSrc, source_url: e.target.value })}
            />
          </Field>
          <Field id="src-interval" label="自动同步间隔 (分钟)">
            <Input
              id="src-interval"
              type="number"
              min={15}
              value={String(editingSrc.sync_interval_minutes ?? 360)}
              onChange={(e) =>
                setEditingSrc({ ...editingSrc, sync_interval_minutes: Number(e.target.value) || 360 })
              }
            />
          </Field>
          <label className="flex items-center gap-2.5 text-sm font-medium">
            <Switch
              checked={editingSrc.is_active}
              onCheckedChange={(v) => setEditingSrc({ ...editingSrc, is_active: v })}
            />
            开启后台定时自动同步
          </label>
        </FormDialog>
      )}
    </>
  );
}
