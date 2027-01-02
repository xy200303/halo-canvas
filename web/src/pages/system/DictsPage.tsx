import { useMemo, useState } from 'react';
import { useMutation, useQuery } from '@tanstack/react-query';
import type { ColumnDef } from '@tanstack/react-table';
import { Book, Pencil, Plus, Search, Trash2 } from 'lucide-react';
import { useTranslation } from 'react-i18next';
import { toast } from 'sonner';
import { adminRequest, normalizePage, queryClient } from '@/api/client';
import { DataTable } from '@/components/admin/data-table/DataTable';
import { DeleteButton } from '@/components/admin/DeleteButton';
import { ConfirmModal } from '@/components/common/ConfirmModal';
import { Field, FormDialog } from '@/components/common/FormDialog';
import { Badge } from '@/components/ui/badge';
import { Button } from '@/components/ui/button';
import { Input } from '@/components/ui/input';
import { Select } from '@/components/ui/select';
import { Switch } from '@/components/ui/switch';
import { Textarea } from '@/components/ui/textarea';
import { cn } from '@/lib/utils';
import {
  type DictItemDTO,
  type DictTypeDTO,
  invalidateDictOptionsCache,
} from '@/shared/useDictOptions';
import { useAdminStore } from '@/stores/useAdminStore';

const TAG_COLOR_OPTIONS = [
  { value: 'blue', label: '蓝色 (blue)' },
  { value: 'geekblue', label: '极客蓝 (geekblue)' },
  { value: 'purple', label: '紫罗兰 (purple)' },
  { value: 'cyan', label: '青色 (cyan)' },
  { value: 'green', label: '翠绿 (green)' },
  { value: 'gold', label: '琥珀金 (gold)' },
  { value: 'orange', label: '橙色 (orange)' },
  { value: 'magenta', label: '洋红 (magenta)' },
  { value: 'volcano', label: '火山橙 (volcano)' },
  { value: 'red', label: '玫红 (red)' },
  { value: 'default', label: '中性灰 (default)' },
];

export function DictsPage() {
  const { t } = useTranslation();
  const sessionKey = useAdminStore((s) => s.sessionKey);
  const canWrite = useAdminStore((s) => s.hasPerm('system:write'));

  const [typeKeyword, setTypeKeyword] = useState('');
  const [selectedCode, setSelectedCode] = useState<string>('media_modality');
  const [editingType, setEditingType] = useState<{ isNew: boolean; data: DictTypeDTO } | null>(null);
  const [deletingType, setDeletingType] = useState<DictTypeDTO | null>(null);
  const [editingItem, setEditingItem] = useState<DictItemDTO | null>(null);

  const typesQuery = useQuery({
    queryKey: ['admin-system-dict-types', sessionKey],
    queryFn: async () => {
      const raw = await adminRequest<unknown>('/admin/api/v1/dicts', {
        query: { page: 1, page_size: 200 },
      });
      return normalizePage<DictTypeDTO>(raw, 1, 200).items;
    },
  });

  const activeCode = useMemo(() => {
    const types = typesQuery.data ?? [];
    if (types.some((d) => d.code === selectedCode)) return selectedCode;
    return types[0]?.code ?? selectedCode;
  }, [selectedCode, typesQuery.data]);

  const activeType = useMemo(
    () => (typesQuery.data ?? []).find((d) => d.code === activeCode),
    [activeCode, typesQuery.data],
  );

  const itemsQuery = useQuery({
    queryKey: ['admin-system-dict-items', sessionKey, activeCode],
    enabled: Boolean(activeCode),
    queryFn: async () => {
      const raw = await adminRequest<unknown>(`/admin/api/v1/dicts/${encodeURIComponent(activeCode)}/items`, {
        query: { page: 1, page_size: 200 },
      });
      return normalizePage<DictItemDTO>(raw, 1, 200).items;
    },
  });

  const saveTypeMutation = useMutation({
    mutationFn: (payload: DictTypeDTO) =>
      adminRequest('/admin/api/v1/dicts', { method: 'POST', body: payload }),
    onSuccess: (_, vars) => {
      toast.success(t('common.savedSuccess'));
      setSelectedCode(vars.code);
      setEditingType(null);
      invalidateDictOptionsCache();
      void queryClient.invalidateQueries({ queryKey: ['admin-system-dict-types'] });
    },
    onError: (err) => toast.error(err instanceof Error ? err.message : t('common.actionFailed')),
  });

  const saveItemMutation = useMutation({
    mutationFn: (payload: DictItemDTO) =>
      adminRequest(`/admin/api/v1/dicts/${encodeURIComponent(activeCode)}/items`, {
        method: 'POST',
        body: payload,
      }),
    onSuccess: () => {
      toast.success(t('common.savedSuccess'));
      setEditingItem(null);
      invalidateDictOptionsCache();
      void queryClient.invalidateQueries({ queryKey: ['admin-system-dict-items'] });
      void queryClient.invalidateQueries({ queryKey: ['admin-system-dict-types'] });
    },
    onError: (err) => toast.error(err instanceof Error ? err.message : t('common.actionFailed')),
  });

  const filteredTypes = useMemo(() => {
    const kw = typeKeyword.trim().toLowerCase();
    const list = typesQuery.data ?? [];
    if (!kw) return list;
    return list.filter((d) => d.code.toLowerCase().includes(kw) || d.name.toLowerCase().includes(kw));
  }, [typeKeyword, typesQuery.data]);

  const itemColumns = useMemo<ColumnDef<DictItemDTO>[]>(
    () => [
      {
        id: 'preview',
        header: '标签展示效果',
        size: 165,
        cell: ({ row }) => <Badge tone={row.original.tag_color}>{row.original.item_label}</Badge>,
      },
      {
        id: 'item_value',
        header: '字典键值 (item_value)',
        size: 175,
        cell: ({ row }) => <code>{row.original.item_value}</code>,
      },
      {
        id: 'sort_order',
        header: '排序',
        size: 85,
        meta: { align: 'right' },
        cell: ({ row }) => row.original.sort_order,
      },
      {
        id: 'remark',
        header: '备注',
        size: 190,
        cell: ({ row }) => <span className="text-xs text-muted-foreground">{row.original.remark || '—'}</span>,
      },
      {
        id: 'is_active',
        header: '启用',
        size: 90,
        cell: ({ row }) => (
          <Switch
            aria-label={`切换字典项 ${row.original.item_label}`}
            disabled={!canWrite || saveItemMutation.isPending}
            checked={row.original.is_active}
            onCheckedChange={(checked) => saveItemMutation.mutate({ ...row.original, is_active: checked })}
          />
        ),
      },
      {
        id: 'actions',
        header: t('common.actions'),
        size: 150,
        enableHiding: false,
        cell: ({ row }) => (
          <div className="flex flex-wrap items-center justify-center gap-1">
            {canWrite && (
              <>
                <Button variant="link" size="link" onClick={() => setEditingItem({ ...row.original })}>
                  <Pencil />
                  {t('common.edit')}
                </Button>
                <DeleteButton
                  onDelete={async () => {
                    await adminRequest(
                      `/admin/api/v1/dicts/${encodeURIComponent(activeCode)}/items/${encodeURIComponent(row.original.id)}`,
                      { method: 'DELETE' },
                    );
                    toast.success(t('common.actionSuccess'));
                    invalidateDictOptionsCache();
                    void itemsQuery.refetch();
                  }}
                />
              </>
            )}
          </div>
        ),
      },
    ],
    [activeCode, canWrite, itemsQuery, saveItemMutation, t],
  );

  return (
    <div className="grid grid-cols-1 items-start gap-4 xl:grid-cols-[20.5rem_minmax(0,1fr)]">
      {/* Left Column: Dictionary Types */}
      <aside className="grid gap-3 rounded-2xl border border-solid border-border/85 bg-card p-4">
        <div className="flex items-center justify-between gap-2">
          <h1 className="m-0 flex items-center gap-2 text-base font-semibold">
            <Book className="size-4 text-primary" />
            字典分类 ({typesQuery.data?.length ?? 0})
          </h1>
          {canWrite && (
            <Button
              size="sm"
              variant="outline"
              onClick={() =>
                setEditingType({
                  isNew: true,
                  data: {
                    code: '',
                    name: '',
                    description: '',
                    is_builtin: false,
                    is_active: true,
                    sort_order: 10,
                    item_count: 0,
                  },
                })
              }
            >
              <Plus />
              新建
            </Button>
          )}
        </div>

        <div className="relative">
          <Search className="pointer-events-none absolute top-1/2 left-2.5 size-3.5 -translate-y-1/2 text-muted-foreground" />
          <Input
            type="search"
            className="pl-8 text-xs pointer-fine:h-8.5"
            placeholder="搜索字典编码或名称…"
            value={typeKeyword}
            onChange={(e) => setTypeKeyword(e.target.value)}
          />
        </div>

        <div className="grid max-h-[65vh] gap-1 overflow-y-auto pr-0.5">
          {filteredTypes.map((dt) => {
            const active = dt.code === activeCode;
            return (
              <div
                key={dt.code}
                onClick={() => setSelectedCode(dt.code)}
                role="button"
                tabIndex={0}
                onKeyDown={(e) => {
                  if (e.key === 'Enter' || e.key === ' ') {
                    e.preventDefault();
                    setSelectedCode(dt.code);
                  }
                }}
                className={cn(
                  'flex cursor-pointer items-center justify-between gap-2 rounded-xl border border-solid px-3 py-2.5 text-start transition-colors',
                  active
                    ? 'border-primary/35 bg-accent text-primary'
                    : 'border-transparent bg-transparent text-foreground hover:bg-muted/70',
                )}
              >
                <div className="min-w-0 flex-1">
                  <div className="flex items-center gap-1.5 truncate text-sm font-medium">
                    <span className="truncate">{dt.name}</span>
                    {dt.is_builtin && <Badge tone="outline">内置</Badge>}
                  </div>
                  <div className="truncate font-mono text-xs text-muted-foreground">{dt.code}</div>
                </div>
                <div className="flex shrink-0 items-center gap-1">
                  <span className="rounded bg-muted px-1.5 py-0.5 font-mono text-xs text-muted-foreground">
                    {dt.item_count}
                  </span>
                  {canWrite && (
                    <Button
                      size="icon"
                      variant="ghost"
                      className="pointer-fine:size-7"
                      aria-label={`编辑字典 ${dt.name}`}
                      onClick={(e) => {
                        e.stopPropagation();
                        setEditingType({ isNew: false, data: { ...dt } });
                      }}
                    >
                      <Pencil className="size-3.5" />
                    </Button>
                  )}
                  {canWrite && !dt.is_builtin && (
                    <Button
                      size="icon"
                      variant="ghost"
                      className="text-destructive pointer-fine:size-7"
                      aria-label={`删除字典 ${dt.name}`}
                      onClick={(e) => {
                        e.stopPropagation();
                        setDeletingType(dt);
                      }}
                    >
                      <Trash2 className="size-3.5" />
                    </Button>
                  )}
                </div>
              </div>
            );
          })}
        </div>
      </aside>

      {/* Right Column: Selected Dictionary Items */}
      <DataTable
        headingLevel="h2"
        title={activeType ? `${activeType.name} (${activeType.code})` : t('menu.systemDicts')}
        description={activeType?.description || '管理当前数据字典下的枚举键值、展示名称与主题色彩标签。'}
        data={itemsQuery.data ?? []}
        rowKey="id"
        columns={itemColumns}
        urlPrefix="dict_items"
        loading={itemsQuery.isLoading}
        error={itemsQuery.error instanceof Error ? itemsQuery.error.message : null}
        onRefresh={() => void itemsQuery.refetch()}
        exportFileName={`halo_dict_${activeCode}`}
        actions={
          canWrite &&
          activeCode && (
            <Button
              onClick={() =>
                setEditingItem({
                  id: '',
                  dict_code: activeCode,
                  item_value: '',
                  item_label: '',
                  tag_color: 'blue',
                  sort_order: 10,
                  is_active: true,
                  remark: '',
                })
              }
            >
              <Plus />
              新增字典项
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
                      await adminRequest(
                        `/admin/api/v1/dicts/${encodeURIComponent(activeCode)}/items/${encodeURIComponent(it.id)}`,
                        { method: 'DELETE' },
                      );
                    }
                    clear();
                    toast.success(t('common.actionSuccess'));
                    invalidateDictOptionsCache();
                    void itemsQuery.refetch();
                  }}
                />
              )
            : undefined
        }
      />

      {editingType && (
        <FormDialog
          title={editingType.isNew ? '新建数据字典类型' : `编辑字典类型 · ${editingType.data.name}`}
          busy={saveTypeMutation.isPending}
          onClose={() => setEditingType(null)}
          onSubmit={(e) => {
            e.preventDefault();
            if (!editingType.data.code.trim() || !editingType.data.name.trim()) {
              toast.error('请填写字典编码与名称');
              return;
            }
            saveTypeMutation.mutate({
              ...editingType.data,
              code: editingType.data.code.trim(),
              name: editingType.data.name.trim(),
            });
          }}
        >
          <Field id="dt-code" label="字典唯一编码" required>
            <Input
              id="dt-code"
              disabled={!editingType.isNew}
              placeholder="如 video_aspect_ratio"
              value={editingType.data.code}
              onChange={(e) =>
                setEditingType({ ...editingType, data: { ...editingType.data, code: e.target.value } })
              }
            />
          </Field>
          <Field id="dt-name" label="字典名称" required>
            <Input
              id="dt-name"
              value={editingType.data.name}
              onChange={(e) =>
                setEditingType({ ...editingType, data: { ...editingType.data, name: e.target.value } })
              }
            />
          </Field>
          <Field id="dt-desc" label="用途描述">
            <Textarea
              id="dt-desc"
              rows={2}
              value={editingType.data.description}
              onChange={(e) =>
                setEditingType({ ...editingType, data: { ...editingType.data, description: e.target.value } })
              }
            />
          </Field>
        </FormDialog>
      )}

      {editingItem && (
        <FormDialog
          title={editingItem.id ? `编辑字典项 · ${editingItem.item_label}` : `新增字典项 (${activeCode})`}
          busy={saveItemMutation.isPending}
          onClose={() => setEditingItem(null)}
          onSubmit={(e) => {
            e.preventDefault();
            if (!editingItem.item_value.trim() || !editingItem.item_label.trim()) {
              toast.error('请填写字典键值与展示名称');
              return;
            }
            saveItemMutation.mutate({
              ...editingItem,
              dict_code: activeCode,
              item_value: editingItem.item_value.trim(),
              item_label: editingItem.item_label.trim(),
            });
          }}
        >
          <div className="grid grid-cols-1 gap-4 sm:grid-cols-2">
            <Field id="di-val" label="字典键值 (item_value)" required>
              <Input
                id="di-val"
                value={editingItem.item_value}
                onChange={(e) => setEditingItem({ ...editingItem, item_value: e.target.value })}
              />
            </Field>
            <Field id="di-label" label="展示标签 (item_label)" required>
              <Input
                id="di-label"
                value={editingItem.item_label}
                onChange={(e) => setEditingItem({ ...editingItem, item_label: e.target.value })}
              />
            </Field>
          </div>
          <div className="grid grid-cols-1 gap-4 sm:grid-cols-2">
            <Field id="di-color" label="标签主题色">
              <Select
                id="di-color"
                value={editingItem.tag_color}
                options={TAG_COLOR_OPTIONS}
                onValueChange={(v) => setEditingItem({ ...editingItem, tag_color: v })}
              />
            </Field>
            <Field id="di-sort" label="排序权重">
              <Input
                id="di-sort"
                type="number"
                value={String(editingItem.sort_order)}
                onChange={(e) => setEditingItem({ ...editingItem, sort_order: Number(e.target.value) || 10 })}
              />
            </Field>
          </div>
          <Field id="di-remark" label="备注说明">
            <Input
              id="di-remark"
              value={editingItem.remark ?? ''}
              onChange={(e) => setEditingItem({ ...editingItem, remark: e.target.value })}
            />
          </Field>
          <label className="flex items-center gap-2.5 text-sm font-medium">
            <Switch
              checked={editingItem.is_active}
              onCheckedChange={(v) => setEditingItem({ ...editingItem, is_active: v })}
            />
            启用该字典项
          </label>
        </FormDialog>
      )}

      <ConfirmModal
        open={Boolean(deletingType)}
        title="确认删除该数据字典分类？"
        description={deletingType ? `字典 ${deletingType.name} (${deletingType.code}) 及其下属字典项将被移除。` : ''}
        onCancel={() => setDeletingType(null)}
        onConfirm={async () => {
          if (!deletingType) return;
          try {
            await adminRequest(`/admin/api/v1/dicts/${encodeURIComponent(deletingType.code)}`, { method: 'DELETE' });
            toast.success(t('common.actionSuccess'));
            setDeletingType(null);
            invalidateDictOptionsCache();
            void typesQuery.refetch();
          } catch (err) {
            toast.error(err instanceof Error ? err.message : t('common.actionFailed'));
          }
        }}
      />
    </div>
  );
}
