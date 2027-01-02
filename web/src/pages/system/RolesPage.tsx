import { useMemo, useState } from 'react';
import { useMutation, useQuery } from '@tanstack/react-query';
import type { ColumnDef } from '@tanstack/react-table';
import { LockKeyhole, Pencil, Plus, ShieldCheck } from 'lucide-react';
import { useTranslation } from 'react-i18next';
import { toast } from 'sonner';
import { adminRequest, normalizePage, queryClient } from '@/api/client';
import { DataTable } from '@/components/admin/data-table/DataTable';
import { RecordDetails, RecordId } from '@/components/admin/data-table/RecordDetails';
import { DeleteButton } from '@/components/admin/DeleteButton';
import { Field, FormDialog } from '@/components/common/FormDialog';
import { Badge } from '@/components/ui/badge';
import { Button } from '@/components/ui/button';
import { Checkbox } from '@/components/ui/checkbox';
import { Input } from '@/components/ui/input';
import { Textarea } from '@/components/ui/textarea';
import { useAdminStore } from '@/stores/useAdminStore';

interface RoleDefinitionDTO {
  code: string;
  name: string;
  description?: string;
  is_builtin?: boolean;
  permissions?: string[];
  user_count?: number;
}

interface PermissionSpecDTO {
  code: string;
  domain: string;
  kind?: string;
  name?: string;
  description?: string;
}

const FALLBACK_PERMISSIONS: PermissionSpecDTO[] = [
  { code: 'client:workspace', domain: 'client', name: '客户端工作台访问' },
  { code: 'menu.dashboard', domain: 'dashboard', name: '数据看板菜单' },
  { code: 'dashboard:read', domain: 'dashboard', name: '查看经营看板数据' },
  { code: 'menu.billing.plans', domain: 'billing', name: '套餐管理菜单' },
  { code: 'menu.billing.packs', domain: 'billing', name: '算力充值菜单' },
  { code: 'menu.billing.subscriptions', domain: 'billing', name: '订阅钱包菜单' },
  { code: 'menu.billing.orders', domain: 'billing', name: '支付订单菜单' },
  { code: 'menu.billing.invoices', domain: 'billing', name: '电子发票菜单' },
  { code: 'menu.billing.redeems', domain: 'billing', name: '兑换卡密菜单' },
  { code: 'menu.billing.ledger', domain: 'billing', name: '账本流水菜单' },
  { code: 'billing:read', domain: 'billing', name: '商业计费只读查询' },
  { code: 'billing:write', domain: 'billing', name: '商业计费变更/退款/调额' },
  { code: 'menu.models.providers', domain: 'models', name: '上游渠道菜单' },
  { code: 'menu.models.catalog', domain: 'models', name: '模型目录菜单' },
  { code: 'menu.models.tasks', domain: 'models', name: '调用日志菜单' },
  { code: 'models:read', domain: 'models', name: '模型与调用日志只读' },
  { code: 'models:write', domain: 'models', name: '模型定价与渠道变更' },
  { code: 'menu.content.community', domain: 'content', name: '作品广场菜单' },
  { code: 'menu.content.prompts', domain: 'content', name: '提示词库菜单' },
  { code: 'menu.content.moderation', domain: 'content', name: '内容审核菜单' },
  { code: 'menu.content.announcements', domain: 'content', name: '系统公告菜单' },
  { code: 'menu.content.releases', domain: 'content', name: '版本发布菜单' },
  { code: 'content:read', domain: 'content', name: '内容运营只读' },
  { code: 'content:write', domain: 'content', name: '内容运营发布与审核' },
  { code: 'menu.system.users', domain: 'system', name: '用户管理菜单' },
  { code: 'menu.system.roles', domain: 'system', name: '角色权限菜单' },
  { code: 'menu.system.dicts', domain: 'system', name: '数据字典菜单' },
  { code: 'menu.system.audit', domain: 'system', name: '操作审计菜单' },
  { code: 'menu.system.settings', domain: 'system', name: '系统设置菜单' },
  { code: 'system:read', domain: 'system', name: '系统管理只读' },
  { code: 'system:write', domain: 'system', name: '系统管理写入与赋权' },
];

const BUILTIN_ROLE_CODES = new Set(['admin', 'super_admin', 'ops_admin', 'finance_admin', 'user']);

function isSuperAdminRole(code: string): boolean {
  return code === 'admin' || code === 'super_admin';
}

function isProtectedMatrixRole(code: string): boolean {
  return isSuperAdminRole(code) || code === 'user';
}

const DOMAIN_LABELS: Record<string, string> = {
  client: '桌面客户端域',
  dashboard: '数据看板域',
  billing: '商业计费域',
  models: '模型管理域',
  content: '内容运营域',
  system: '系统管理域',
};

export function RolesPage() {
  const { t } = useTranslation();
  const sessionKey = useAdminStore((s) => s.sessionKey);
  const myRole = useAdminStore((s) => s.role);
  const refreshProfile = useAdminStore((s) => s.refreshProfile);
  const canWrite = useAdminStore((s) => s.hasPerm('system:write'));

  const [editingRole, setEditingRole] = useState<{
    isNew: boolean;
    code: string;
    name: string;
    description: string;
  } | null>(null);

  const [matrixTarget, setMatrixTarget] = useState<{
    role: RoleDefinitionDTO;
    selected: Set<string>;
  } | null>(null);

  const rolesQuery = useQuery({
    queryKey: ['admin-system-roles', sessionKey],
    queryFn: async () => {
      const raw = await adminRequest<unknown>('/admin/api/v1/roles', {
        query: { page: 1, page_size: 200 },
      });
      return normalizePage<RoleDefinitionDTO>(raw, 1, 200).items;
    },
  });

  const permsQuery = useQuery({
    queryKey: ['admin-system-permissions', sessionKey],
    queryFn: async () => {
      const raw = await adminRequest<unknown>('/admin/api/v1/permissions', {
        query: { page: 1, page_size: 200 },
      });
      const items = normalizePage<PermissionSpecDTO>(raw, 1, 200).items;
      return items.length > 0 ? items : FALLBACK_PERMISSIONS;
    },
  });

  const groupedPermissions = useMemo(() => {
    const list = permsQuery.data ?? FALLBACK_PERMISSIONS;
    const groups = new Map<string, PermissionSpecDTO[]>();
    for (const p of list) {
      const dom = p.domain || p.code.split(/[:.]/)[0] || 'other';
      const arr = groups.get(dom) ?? [];
      arr.push(p);
      groups.set(dom, arr);
    }
    return Array.from(groups.entries());
  }, [permsQuery.data]);

  const saveRoleMutation = useMutation({
    mutationFn: (payload: { code: string; name: string; description: string }) =>
      adminRequest('/admin/api/v1/roles', { method: 'POST', body: payload }),
    onSuccess: () => {
      toast.success(t('common.savedSuccess'));
      setEditingRole(null);
      void queryClient.invalidateQueries({ queryKey: ['admin-system-roles'] });
      void queryClient.invalidateQueries({ queryKey: ['admin-system-roles-brief'] });
    },
    onError: (err) => toast.error(err instanceof Error ? err.message : t('common.actionFailed')),
  });

  const saveMatrixMutation = useMutation({
    mutationFn: (params: { code: string; permissions: string[] }) =>
      adminRequest(`/admin/api/v1/roles/${encodeURIComponent(params.code)}/permissions`, {
        method: 'PUT',
        body: { permissions: params.permissions },
      }),
    onSuccess: (_, vars) => {
      toast.success('Casbin 权限策略已即时热重载');
      setMatrixTarget(null);
      void queryClient.invalidateQueries({ queryKey: ['admin-system-roles'] });
      if (vars.code === myRole) {
        void refreshProfile();
      }
    },
    onError: (err) => toast.error(err instanceof Error ? err.message : t('common.actionFailed')),
  });

  const columns = useMemo<ColumnDef<RoleDefinitionDTO>[]>(
    () => [
      {
        id: 'code',
        header: '角色编码',
        size: 160,
        cell: ({ row }) => <RecordId label="角色编码" value={row.original.code} full />,
      },
      {
        id: 'name',
        header: '角色名称 / 类型',
        size: 185,
        cell: ({ row }) => {
          const builtin = row.original.is_builtin ?? BUILTIN_ROLE_CODES.has(row.original.code);
          return (
            <div className="flex flex-wrap items-center gap-1.5">
              <span className="font-semibold text-foreground">{row.original.name}</span>
              <Badge tone={builtin ? 'blue' : 'outline'}>{builtin ? '系统内置' : '自定义'}</Badge>
            </div>
          );
        },
      },
      {
        id: 'description',
        header: '职责说明',
        size: 250,
        cell: ({ row }) => <span className="text-xs text-muted-foreground">{row.original.description || '—'}</span>,
      },
      {
        id: 'permissions_count',
        header: '已授权权限点',
        size: 145,
        cell: ({ row }) => {
          if (isSuperAdminRole(row.original.code)) {
            return <Badge tone="gold">全量特权 (All Ops)</Badge>;
          }
          const cnt = row.original.permissions?.length ?? 0;
          return <Badge tone={cnt > 0 ? 'purple' : 'default'}>{cnt} 项权限码</Badge>;
        },
      },
      {
        id: 'actions',
        header: t('common.actions'),
        size: 235,
        enableHiding: false,
        cell: ({ row }) => {
          const r = row.original;
          const builtin = r.is_builtin ?? BUILTIN_ROLE_CODES.has(r.code);
          return (
            <div className="flex flex-wrap items-center justify-center gap-1">
              <RecordDetails
                title={`${r.name} (${r.code})`}
                fields={[
                  ['角色编码', <RecordId key="c" label="编码" value={r.code} full />],
                  ['角色名称', r.name],
                  ['角色类型', builtin ? '系统内置角色' : '自定义角色'],
                  ['职责描述', r.description || '—'],
                  [
                    'Casbin 权限码列表',
                    <div key="p" className="flex flex-wrap gap-1">
                      {(r.permissions ?? []).length === 0
                        ? '—'
                        : r.permissions!.map((p) => (
                            <code key={p} className="rounded bg-muted px-1.5 py-0.5 text-xs">
                              {p}
                            </code>
                          ))}
                    </div>,
                  ],
                ]}
              />
              {canWrite && (
                <>
                  <Button
                    id={`matrix-role-${r.code}`}
                    variant="link"
                    size="link"
                    onClick={() =>
                      setMatrixTarget({
                        role: r,
                        selected: new Set(
                          isSuperAdminRole(r.code)
                            ? (permsQuery.data ?? FALLBACK_PERMISSIONS).map((p) => p.code)
                            : r.code === 'user'
                              ? (r.permissions?.length ? r.permissions : ['client:workspace'])
                              : (r.permissions ?? []),
                        ),
                      })
                    }
                  >
                    <LockKeyhole />
                    权限矩阵
                  </Button>
                  <Button
                    variant="link"
                    size="link"
                    onClick={() =>
                      setEditingRole({
                        isNew: false,
                        code: r.code,
                        name: r.name,
                        description: r.description ?? '',
                      })
                    }
                  >
                    <Pencil />
                    {t('common.edit')}
                  </Button>
                  {!builtin && (
                    <DeleteButton
                      onDelete={async () => {
                        await adminRequest(`/admin/api/v1/roles/${encodeURIComponent(r.code)}`, { method: 'DELETE' });
                        toast.success(t('common.actionSuccess'));
                        void rolesQuery.refetch();
                      }}
                    />
                  )}
                </>
              )}
            </div>
          );
        },
      },
    ],
    [canWrite, permsQuery.data, rolesQuery, t],
  );

  return (
    <>
      <DataTable
        title={t('menu.systemRoles')}
        description="基于 Casbin v3（casbin_rule）管理运营后台五大业务域菜单与读写权限矩阵，修改后全集群实时生效。"
        data={rolesQuery.data ?? []}
        rowKey="code"
        columns={columns}
        urlPrefix="roles"
        selectable={false}
        loading={rolesQuery.isLoading}
        error={rolesQuery.error instanceof Error ? rolesQuery.error.message : null}
        onRefresh={() => void rolesQuery.refetch()}
        exportFileName="halo_casbin_roles"
        actions={
          canWrite && (
            <Button
              id="create-role-btn"
              onClick={() =>
                setEditingRole({
                  isNew: true,
                  code: '',
                  name: '',
                  description: '',
                })
              }
            >
              <Plus />
              新建角色
            </Button>
          )
        }
      />

      {editingRole && (
        <FormDialog
          title={editingRole.isNew ? '新建自定义角色' : `编辑角色 · ${editingRole.name}`}
          triggerId={editingRole.isNew ? 'create-role-btn' : undefined}
          busy={saveRoleMutation.isPending}
          onClose={() => setEditingRole(null)}
          onSubmit={(e) => {
            e.preventDefault();
            if (!editingRole.code.trim() || !editingRole.name.trim()) {
              toast.error('请填写角色编码与名称');
              return;
            }
            saveRoleMutation.mutate({
              code: editingRole.code.trim(),
              name: editingRole.name.trim(),
              description: editingRole.description.trim(),
            });
          }}
        >
          <Field id="rl-code" label="角色编码 (英文下划线)" required>
            <Input
              id="rl-code"
              disabled={!editingRole.isNew}
              placeholder="如 content_auditor"
              value={editingRole.code}
              onChange={(e) => setEditingRole({ ...editingRole, code: e.target.value })}
            />
          </Field>
          <Field id="rl-name" label="角色名称" required>
            <Input
              id="rl-name"
              placeholder="如 内容审核员"
              value={editingRole.name}
              onChange={(e) => setEditingRole({ ...editingRole, name: e.target.value })}
            />
          </Field>
          <Field id="rl-desc" label="职责描述">
            <Textarea
              id="rl-desc"
              rows={3}
              value={editingRole.description}
              onChange={(e) => setEditingRole({ ...editingRole, description: e.target.value })}
            />
          </Field>
        </FormDialog>
      )}

      {/* Casbin Permission Checkbox Matrix Dialog */}
      {matrixTarget && (
        <FormDialog
          extraWide
          title={`Casbin 角色权限勾选矩阵 · ${matrixTarget.role.name} (${matrixTarget.role.code})`}
          triggerId={`matrix-role-${matrixTarget.role.code}`}
          busy={saveMatrixMutation.isPending}
          disabled={isProtectedMatrixRole(matrixTarget.role.code)}
          submitLabel="保存 Casbin 权限策略"
          onClose={() => setMatrixTarget(null)}
          onSubmit={(e) => {
            e.preventDefault();
            if (isProtectedMatrixRole(matrixTarget.role.code)) return;
            saveMatrixMutation.mutate({
              code: matrixTarget.role.code,
              permissions: Array.from(matrixTarget.selected),
            });
          }}
        >
          {isSuperAdminRole(matrixTarget.role.code) && (
            <div className="flex items-center gap-2 rounded-xl border border-solid border-warning/22 bg-warning/10 p-3 text-xs text-warning">
              <ShieldCheck className="size-4 shrink-0" />
              超级管理员（{matrixTarget.role.code}）具备防自锁全量权限保护，无需也不允许移除基础系统权限。
            </div>
          )}

          {matrixTarget.role.code === 'user' && (
            <div className="flex items-center gap-2 rounded-xl border border-solid border-warning/22 bg-warning/10 p-3 text-xs text-warning">
              <ShieldCheck className="size-4 shrink-0" />
              内置普通用户角色（user）仅限客户端工作台权限（client:workspace），禁止授予运营管理台权限。
            </div>
          )}

          <div className="grid gap-4">
            {groupedPermissions.map(([domain, items]) => {
              const allChecked = items.every((it) => matrixTarget.selected.has(it.code));
              const someChecked = !allChecked && items.some((it) => matrixTarget.selected.has(it.code));
              const locked = isProtectedMatrixRole(matrixTarget.role.code);

              return (
                <div key={domain} className="rounded-xl border border-solid border-border bg-muted/20 p-4">
                  <div className="mb-3 flex items-center justify-between border-0 border-b border-solid border-border/70 pb-2">
                    <label className="flex cursor-pointer items-center gap-2 font-semibold text-foreground">
                      <Checkbox
                        disabled={locked}
                        checked={allChecked}
                        indeterminate={someChecked}
                        onCheckedChange={(checked) => {
                          const next = new Set(matrixTarget.selected);
                          for (const it of items) {
                            if (checked) next.add(it.code);
                            else next.delete(it.code);
                          }
                          setMatrixTarget({ ...matrixTarget, selected: next });
                        }}
                      />
                      {DOMAIN_LABELS[domain] || domain}
                    </label>
                    <span className="text-xs text-muted-foreground">
                      {items.filter((it) => matrixTarget.selected.has(it.code)).length} / {items.length}
                    </span>
                  </div>

                  <div className="grid grid-cols-1 gap-2.5 sm:grid-cols-2 lg:grid-cols-3">
                    {items.map((perm) => {
                      const checked = matrixTarget.selected.has(perm.code);
                      return (
                        <label
                          key={perm.code}
                          className="flex cursor-pointer items-start gap-2 rounded-lg border border-solid border-border/70 bg-background px-3 py-2 text-xs transition-colors hover:border-primary/40"
                        >
                          <Checkbox
                            disabled={locked}
                            checked={checked}
                            onCheckedChange={(nextChecked) => {
                              const next = new Set(matrixTarget.selected);
                              if (nextChecked) next.add(perm.code);
                              else next.delete(perm.code);
                              setMatrixTarget({ ...matrixTarget, selected: next });
                            }}
                          />
                          <div className="min-w-0">
                            <div className="font-medium text-foreground">{perm.name || perm.description || perm.code}</div>
                            <code className="text-[11px] text-muted-foreground">{perm.code}</code>
                          </div>
                        </label>
                      );
                    })}
                  </div>
                </div>
              );
            })}
          </div>
        </FormDialog>
      )}
    </>
  );
}
