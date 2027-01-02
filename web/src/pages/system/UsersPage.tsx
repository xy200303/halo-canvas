import { useCallback, useMemo, useState } from 'react';
import { useMutation, useQuery } from '@tanstack/react-query';
import type { ColumnDef } from '@tanstack/react-table';
import { Coins, KeyRound, Plus, ShieldCheck } from 'lucide-react';
import { useTranslation } from 'react-i18next';
import { toast } from 'sonner';
import { adminRequest, fetchAllAdminPages, normalizePage, queryClient } from '@/api/client';
import { DataTable } from '@/components/admin/data-table/DataTable';
import { RecordDetails, RecordId } from '@/components/admin/data-table/RecordDetails';
import { DeleteButton } from '@/components/admin/DeleteButton';
import { tablePage } from '@/components/admin/tablePage';
import { Field, FormDialog, PasswordInput } from '@/components/common/FormDialog';
import { Badge } from '@/components/ui/badge';
import { Button } from '@/components/ui/button';
import { Input } from '@/components/ui/input';
import { Select } from '@/components/ui/select';
import { Switch } from '@/components/ui/switch';
import { Textarea } from '@/components/ui/textarea';
import { useAdminSearch } from '@/hooks/useAdminSearch';
import { formatBeijingDateTime } from '@/shared/beijingTime';
import { formatYuan, toDecimal } from '@/shared/money';
import { useAdminStore } from '@/stores/useAdminStore';

interface AdminUserRowDTO {
  id?: string;
  user_id?: string;
  phone: string;
  name?: string;
  nickname?: string;
  role: string;
  status?: 'active' | 'disabled' | string;
  plan_code?: string;
  tier_level?: number;
  balance_yuan?: string;
  available_yuan?: string;
  frozen_yuan?: string;
  is_active?: boolean;
  created_at?: string;
  last_login_at?: string;
}

interface UserWalletSnapDTO {
  user_id: string;
  balance_yuan?: string;
  balance?: string;
  available_yuan?: string;
  available?: string;
  frozen_yuan?: string;
  frozen?: string;
}

interface UserSubscriptionSnapDTO {
  user_id: string;
  plan_code: string;
  plan_name?: string;
  tier_level?: number;
  status: string;
}

interface RoleBriefDTO {
  code: string;
  name: string;
}

function resolveUserTarget(u: AdminUserRowDTO): string {
  return u.id || u.user_id || u.phone;
}

function isUserActive(u: AdminUserRowDTO): boolean {
  if (typeof u.status === 'string' && u.status.length > 0) {
    return u.status !== 'disabled';
  }
  return u.is_active !== false;
}

export function UsersPage() {
  const { t } = useTranslation();
  const { search } = useAdminSearch();
  const sessionKey = useAdminStore((s) => s.sessionKey);
  const myUserId = useAdminStore((s) => s.userId);
  const myPhone = useAdminStore((s) => s.phone);
  const canWrite = useAdminStore((s) => s.hasPerm('system:write'));
  const canBillingRead = useAdminStore((s) => s.hasPerm('billing:read'));
  const canBillingWrite = useAdminStore((s) => s.hasPerm('billing:write'));
  const { page, pageSize } = tablePage(search, 'users', 20, 100);

  const [createModal, setCreateModal] = useState<{
    phone: string;
    name: string;
    password: string;
    role: string;
  } | null>(null);
  const [roleModal, setRoleModal] = useState<{ user: AdminUserRowDTO; role: string } | null>(null);
  const [pwdModal, setPwdModal] = useState<{ user: AdminUserRowDTO; new_password: string } | null>(null);
  const [adjustModal, setAdjustModal] = useState<{
    user: AdminUserRowDTO;
    delta_yuan: string;
    remark: string;
  } | null>(null);

  const rolesQuery = useQuery({
    queryKey: ['admin-system-roles-brief', sessionKey],
    queryFn: async () => {
      const raw = await adminRequest<unknown>('/admin/api/v1/roles', {
        query: { page: 1, page_size: 200 },
      });
      return normalizePage<RoleBriefDTO>(raw, 1, 200).items;
    },
  });

  const walletsSnapQuery = useQuery({
    queryKey: ['admin-billing-wallets', 'users-enrich', sessionKey],
    enabled: canBillingRead,
    queryFn: async () => {
      const raw = await adminRequest<unknown>('/admin/api/v1/wallets', {
        query: { page: 1, page_size: 200 },
      });
      return normalizePage<UserWalletSnapDTO>(raw, 1, 200).items;
    },
  });

  const subsSnapQuery = useQuery({
    queryKey: ['admin-billing-subscriptions', 'users-enrich', sessionKey],
    enabled: canBillingRead,
    queryFn: async () => {
      const raw = await adminRequest<unknown>('/admin/api/v1/subscriptions', {
        query: { status: 'active', page: 1, page_size: 200 },
      });
      return normalizePage<UserSubscriptionSnapDTO>(raw, 1, 200).items;
    },
  });

  const walletByUserId = useMemo(() => {
    const map = new Map<string, UserWalletSnapDTO>();
    for (const w of walletsSnapQuery.data ?? []) {
      if (w.user_id) map.set(w.user_id, w);
    }
    return map;
  }, [walletsSnapQuery.data]);

  const subByUserId = useMemo(() => {
    const map = new Map<string, UserSubscriptionSnapDTO>();
    for (const s of subsSnapQuery.data ?? []) {
      if (!s.user_id) continue;
      const prev = map.get(s.user_id);
      if (!prev || (s.tier_level ?? 0) >= (prev.tier_level ?? 0)) {
        map.set(s.user_id, s);
      }
    }
    return map;
  }, [subsSnapQuery.data]);

  const roleOptions = useMemo(() => {
    const list = rolesQuery.data ?? [];
    if (list.length > 0) {
      return list.map((r) => ({ value: r.code, label: `${r.name} (${r.code})` }));
    }
    return [
      { value: 'user', label: '普通画布用户 (user)' },
      { value: 'ops_admin', label: '运营管理员 (ops_admin)' },
      { value: 'finance_admin', label: '财务管理员 (finance_admin)' },
      { value: 'super_admin', label: '超级管理员 (super_admin)' },
    ];
  }, [rolesQuery.data]);

  const usersQuery = useQuery({
    queryKey: [
      'admin-system-users',
      sessionKey,
      page,
      pageSize,
      search.users_keyword ?? '',
      search.users_role ?? '',
    ],
    queryFn: async () => {
      const raw = await adminRequest<unknown>('/admin/api/v1/users', {
        query: {
          page,
          page_size: pageSize,
          keyword: search.users_keyword,
          phone: search.users_keyword,
          role: search.users_role,
        },
      });
      const normalized = normalizePage<AdminUserRowDTO>(raw, page, pageSize);
      return {
        ...normalized,
        items: normalized.items.map((u) => ({
          ...u,
          _key: resolveUserTarget(u),
        })),
      };
    },
  });

  const createMutation = useMutation({
    mutationFn: (payload: { phone: string; name: string; nickname: string; password: string; role: string }) =>
      adminRequest('/admin/api/v1/users', { method: 'POST', body: payload }),
    onSuccess: () => {
      toast.success('新账号已创建');
      setCreateModal(null);
      void queryClient.invalidateQueries({ queryKey: ['admin-system-users'] });
    },
    onError: (err) => toast.error(err instanceof Error ? err.message : t('common.actionFailed')),
  });

  const roleMutation = useMutation({
    mutationFn: (params: { target: string; role: string }) =>
      adminRequest(`/admin/api/v1/users/${encodeURIComponent(params.target)}/role`, {
        method: 'PUT',
        body: { role: params.role },
      }),
    onSuccess: () => {
      toast.success('用户角色已更新');
      setRoleModal(null);
      void queryClient.invalidateQueries({ queryKey: ['admin-system-users'] });
    },
    onError: (err) => toast.error(err instanceof Error ? err.message : t('common.actionFailed')),
  });

  const pwdMutation = useMutation({
    mutationFn: (params: { target: string; new_password: string }) =>
      adminRequest(`/admin/api/v1/users/${encodeURIComponent(params.target)}/reset-password`, {
        method: 'POST',
        body: { new_password: params.new_password, password: params.new_password },
      }),
    onSuccess: () => {
      toast.success('用户登录密码已重置');
      setPwdModal(null);
    },
    onError: (err) => toast.error(err instanceof Error ? err.message : t('common.actionFailed')),
  });

  const adjustMutation = useMutation({
    mutationFn: (params: { user: AdminUserRowDTO; amount_yuan: string; remark: string }) => {
      const uid = params.user.id || params.user.user_id || resolveUserTarget(params.user);
      if (canBillingWrite) {
        return adminRequest(`/admin/api/v1/wallets/${encodeURIComponent(uid)}/adjust`, {
          method: 'POST',
          body: { amount_yuan: params.amount_yuan, remark: params.remark },
        });
      }
      return adminRequest(`/admin/api/v1/users/${encodeURIComponent(resolveUserTarget(params.user))}/adjust-credits`, {
        method: 'POST',
        body: { delta_yuan: params.amount_yuan, remark: params.remark },
      });
    },
    onSuccess: () => {
      toast.success('用户钱包调额成功');
      setAdjustModal(null);
      void queryClient.invalidateQueries({ queryKey: ['admin-system-users'] });
      void queryClient.invalidateQueries({ queryKey: ['admin-billing-wallets'] });
      void queryClient.invalidateQueries({ queryKey: ['admin-billing-ledger'] });
    },
    onError: (err) => toast.error(err instanceof Error ? err.message : t('common.actionFailed')),
  });

  const statusMutation = useMutation({
    mutationFn: (params: { id: string; status: 'active' | 'disabled' }) =>
      adminRequest(`/admin/api/v1/users/${encodeURIComponent(params.id)}/status`, {
        method: 'PATCH',
        body: { status: params.status },
      }),
    onSuccess: () => {
      toast.success(t('common.savedSuccess'));
      void queryClient.invalidateQueries({ queryKey: ['admin-system-users'] });
    },
    onError: (err) => toast.error(err instanceof Error ? err.message : t('common.actionFailed')),
  });

  type UserRow = AdminUserRowDTO & { _key: string };

  const enrichUser = useCallback(
    (u: AdminUserRowDTO): UserRow => {
      const uid = u.id || u.user_id || '';
      const w = uid ? walletByUserId.get(uid) : undefined;
      const s = uid ? subByUserId.get(uid) : undefined;
      const avail = u.available_yuan ?? w?.available_yuan ?? w?.available;
      const frozen = u.frozen_yuan ?? w?.frozen_yuan ?? w?.frozen;
      const balance =
        u.balance_yuan ??
        w?.balance_yuan ??
        w?.balance ??
        (avail !== undefined ? toDecimal(avail).add(toDecimal(frozen)).toString() : undefined);
      return {
        ...u,
        plan_code: u.plan_code || s?.plan_code,
        tier_level: u.tier_level ?? s?.tier_level,
        balance_yuan: balance,
        available_yuan: avail,
        frozen_yuan: frozen,
        _key: resolveUserTarget(u),
      };
    },
    [subByUserId, walletByUserId],
  );

  const enrichedItems = useMemo(
    () => (usersQuery.data?.items ?? []).map(enrichUser),
    [enrichUser, usersQuery.data?.items],
  );

  const isSelf = useCallback(
    (u: AdminUserRowDTO): boolean => {
      const uid = u.id || u.user_id;
      if (uid && myUserId && uid === myUserId) return true;
      return Boolean(u.phone && myPhone && u.phone === myPhone);
    },
    [myPhone, myUserId],
  );

  const columns = useMemo<ColumnDef<UserRow>[]>(
    () => [
      {
        id: 'id',
        header: '用户 UUIDv7 (id)',
        size: 185,
        cell: ({ row }) => {
          const uid = row.original.id || row.original.user_id;
          return uid ? <RecordId label="用户 UUIDv7" value={uid} /> : <span className="text-xs text-muted-foreground">—</span>;
        },
      },
      {
        id: 'phone',
        header: '手机号 / 昵称',
        size: 185,
        cell: ({ row }) => (
          <div className="space-y-0.5">
            <RecordId label="手机号" value={row.original.phone} full />
            <div className="text-xs font-medium text-muted-foreground">
              {row.original.nickname || row.original.name || '—'}
            </div>
          </div>
        ),
      },
      {
        id: 'role',
        header: 'Casbin 角色',
        size: 135,
        cell: ({ row }) => {
          const r = row.original.role;
          const tone =
            r === 'super_admin' || r === 'admin' ? 'gold' : r.includes('admin') ? 'purple' : 'default';
          return <Badge tone={tone}>{r}</Badge>;
        },
      },
      {
        id: 'membership',
        header: '当前会员等级',
        size: 140,
        cell: ({ row }) => {
          const u = row.original;
          if (!u.plan_code && !u.tier_level) return <Badge tone="outline">免费版</Badge>;
          return (
            <Badge tone="blue">
              {u.plan_code || 'VIP'} {u.tier_level ? `(Lv.${u.tier_level})` : ''}
            </Badge>
          );
        },
      },
      {
        id: 'wallet',
        header: '钱包可用 / 冻结',
        size: 165,
        meta: { align: 'right' },
        cell: ({ row }) => {
          const u = row.original;
          const avail = u.available_yuan ?? u.balance_yuan;
          if (avail === undefined) return <span className="text-xs text-muted-foreground">—</span>;
          return (
            <div className="space-y-0.5 text-xs tabular-nums">
              <div className="font-semibold text-foreground">{formatYuan(avail, { minDecimals: 2, maxDecimals: 4 })}</div>
              {u.frozen_yuan && toDecimal(u.frozen_yuan).gt(0) && (
                <div className="text-warning">冻 {formatYuan(u.frozen_yuan)}</div>
              )}
            </div>
          );
        },
      },
      {
        id: 'status',
        header: t('common.status'),
        size: 120,
        cell: ({ row }) => {
          const u = row.original;
          const active = isUserActive(u);
          const protectedAccount = isSelf(u) || u.role === 'admin' || u.role === 'super_admin';
          const uid = u.id || u.user_id || resolveUserTarget(u);
          return (
            <div className="flex items-center gap-1.5">
              <Switch
                aria-label={`切换账号状态 ${u.phone}`}
                checked={active}
                disabled={!canWrite || statusMutation.isPending || protectedAccount}
                onCheckedChange={(checked) =>
                  statusMutation.mutate({
                    id: uid,
                    status: checked ? 'active' : 'disabled',
                  })
                }
              />
              <Badge tone={active ? 'success' : 'default'}>
                {active ? t('common.enabled') : t('common.disabled')}
              </Badge>
            </div>
          );
        },
      },
      {
        id: 'created_at',
        header: '注册时间',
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
        size: 270,
        enableHiding: false,
        cell: ({ row }) => {
          const u = row.original;
          const target = resolveUserTarget(u);
          const selfRow = isSelf(u);
          return (
            <div className="flex flex-wrap items-center justify-center gap-1">
              <RecordDetails
                title={`用户详情 · ${u.nickname || u.name || u.phone}`}
                fields={[
                  ['UUIDv7 (id)', <RecordId key="id" label="用户 ID" value={u.id || u.user_id} full />],
                  ['手机号', <RecordId key="p" label="手机号" value={u.phone} full />],
                  ['用户昵称', u.nickname || u.name || '—'],
                  ['系统角色', u.role],
                  ['账号状态', isUserActive(u) ? t('common.enabled') : t('common.disabled')],
                  ['会员套餐', u.plan_code ? `${u.plan_code} (Lv.${u.tier_level ?? 0})` : '未订阅'],
                  ['钱包总额', u.balance_yuan !== undefined ? formatYuan(u.balance_yuan) : '—'],
                  ['可用余额', u.available_yuan !== undefined ? formatYuan(u.available_yuan) : '—'],
                  ['预冻结额', u.frozen_yuan !== undefined ? formatYuan(u.frozen_yuan) : '—'],
                  ['注册时间', formatBeijingDateTime(u.created_at)],
                  ['最近登录', formatBeijingDateTime(u.last_login_at)],
                ]}
              />
              {canWrite && (
                <>
                  <Button
                    variant="link"
                    size="link"
                    disabled={selfRow}
                    title={selfRow ? '不可降级当前自身登录账号角色' : undefined}
                    onClick={() => setRoleModal({ user: u, role: u.role })}
                  >
                    <ShieldCheck />
                    改角色
                  </Button>
                  <Button
                    variant="link"
                    size="link"
                    onClick={() => setPwdModal({ user: u, new_password: '' })}
                  >
                    <KeyRound />
                    重置密码
                  </Button>
                </>
              )}
              {(canBillingWrite || canWrite) && (
                <Button
                  variant="link"
                  size="link"
                  onClick={() =>
                    setAdjustModal({
                      user: u,
                      delta_yuan: '10.00',
                      remark: '管理员后台用户调额',
                    })
                  }
                >
                  <Coins />
                  调额
                </Button>
              )}
              {canWrite && !selfRow && (
                <DeleteButton
                  onDelete={async () => {
                    await adminRequest(`/admin/api/v1/users/${encodeURIComponent(target)}`, { method: 'DELETE' });
                    toast.success(t('common.actionSuccess'));
                    void usersQuery.refetch();
                  }}
                />
              )}
            </div>
          );
        },
      },
    ],
    [canBillingWrite, canWrite, isSelf, statusMutation, t, usersQuery],
  );

  return (
    <>
      <DataTable
        title={t('menu.systemUsers')}
        description="统一采用 RFC 9562 UUIDv7 用户主键，会员权益（Plan）与后台 Casbin 角色权限严格正交隔离；兼容按 UUIDv7 id 或手机号执行角色变更、重置密码与钱包调额。"
        data={enrichedItems}
        rowKey="_key"
        columns={columns}
        urlPrefix="users"
        remotePage={{
          total: usersQuery.data?.total ?? 0,
          exportRows: async () => {
            const list = await fetchAllAdminPages<AdminUserRowDTO>('/admin/api/v1/users', {
              keyword: search.users_keyword,
              phone: search.users_keyword,
              role: search.users_role,
            });
            return list.map(enrichUser);
          },
        }}
        loading={usersQuery.isLoading}
        error={usersQuery.error instanceof Error ? usersQuery.error.message : null}
        onRefresh={() => {
          void usersQuery.refetch();
          if (canBillingRead) {
            void walletsSnapQuery.refetch();
            void subsSnapQuery.refetch();
          }
        }}
        exportFileName="halo_users"
        canSelect={(u) => !isSelf(u) && u.role !== 'admin' && u.role !== 'super_admin'}
        filters={[
          { name: 'keyword', label: '搜索用户', placeholder: '输入 UUIDv7、手机号或昵称…' },
          { name: 'role', label: '角色筛选', options: roleOptions },
        ]}
        actions={
          canWrite && (
            <Button
              id="create-user-btn"
              onClick={() =>
                setCreateModal({
                  phone: '',
                  name: '',
                  password: '',
                  role: 'user',
                })
              }
            >
              <Plus />
              新建账号
            </Button>
          )
        }
        bulkActions={
          canWrite
            ? (selected, clear) => (
                <DeleteButton
                  batch
                  onDelete={async () => {
                    for (const u of selected) {
                      await adminRequest(`/admin/api/v1/users/${encodeURIComponent(resolveUserTarget(u))}`, {
                        method: 'DELETE',
                      });
                    }
                    clear();
                    toast.success(t('common.actionSuccess'));
                    void usersQuery.refetch();
                  }}
                />
              )
            : undefined
        }
      />

      {createModal && (
        <FormDialog
          title="新建平台账号 / 管理员"
          triggerId="create-user-btn"
          busy={createMutation.isPending}
          onClose={() => setCreateModal(null)}
          onSubmit={(e) => {
            e.preventDefault();
            if (!createModal.phone.trim() || createModal.password.length < 6) {
              toast.error('请填写有效手机号且密码不少于 6 位');
              return;
            }
            const nick = createModal.name.trim() || createModal.phone.trim();
            createMutation.mutate({
              phone: createModal.phone.trim(),
              name: nick,
              nickname: nick,
              password: createModal.password,
              role: createModal.role,
            });
          }}
        >
          <Field id="cu-phone" label="手机号" required>
            <Input
              id="cu-phone"
              type="tel"
              placeholder="11 位手机号"
              value={createModal.phone}
              onChange={(e) => setCreateModal({ ...createModal, phone: e.target.value })}
            />
          </Field>
          <Field id="cu-name" label="展示昵称">
            <Input
              id="cu-name"
              placeholder="如 张三 / 财务专员"
              value={createModal.name}
              onChange={(e) => setCreateModal({ ...createModal, name: e.target.value })}
            />
          </Field>
          <Field id="cu-pwd" label="初始登录密码 (至少 6 位)" required>
            <PasswordInput
              id="cu-pwd"
              value={createModal.password}
              onChange={(e) => setCreateModal({ ...createModal, password: e.target.value })}
            />
          </Field>
          <Field id="cu-role" label="分配 Casbin 角色">
            <Select
              id="cu-role"
              value={createModal.role}
              options={roleOptions}
              onValueChange={(v) => setCreateModal({ ...createModal, role: v })}
            />
          </Field>
        </FormDialog>
      )}

      {roleModal && (
        <FormDialog
          title={`修改角色 · ${roleModal.user.name || roleModal.user.phone}`}
          busy={roleMutation.isPending}
          onClose={() => setRoleModal(null)}
          onSubmit={(e) => {
            e.preventDefault();
            roleMutation.mutate({
              target: resolveUserTarget(roleModal.user),
              role: roleModal.role,
            });
          }}
        >
          <Field id="ur-target" label="用户标识">
            <Input id="ur-target" disabled value={`${roleModal.user.phone} (${resolveUserTarget(roleModal.user)})`} />
          </Field>
          <Field id="ur-role" label="目标角色">
            <Select
              id="ur-role"
              value={roleModal.role}
              options={roleOptions}
              onValueChange={(v) => setRoleModal({ ...roleModal, role: v })}
            />
          </Field>
        </FormDialog>
      )}

      {pwdModal && (
        <FormDialog
          title={`重置登录密码 · ${pwdModal.user.name || pwdModal.user.phone}`}
          busy={pwdMutation.isPending}
          onClose={() => setPwdModal(null)}
          onSubmit={(e) => {
            e.preventDefault();
            if (pwdModal.new_password.length < 6) {
              toast.error('新密码长度不能少于 6 位');
              return;
            }
            pwdMutation.mutate({
              target: resolveUserTarget(pwdModal.user),
              new_password: pwdModal.new_password,
            });
          }}
        >
          <Field id="up-pwd" label="新密码 (至少 6 位)" required>
            <PasswordInput
              id="up-pwd"
              value={pwdModal.new_password}
              onChange={(e) => setPwdModal({ ...pwdModal, new_password: e.target.value })}
            />
          </Field>
        </FormDialog>
      )}

      {adjustModal && (
        <FormDialog
          title={`用户钱包调额 · ${adjustModal.user.name || adjustModal.user.phone}`}
          busy={adjustMutation.isPending}
          onClose={() => setAdjustModal(null)}
          onSubmit={(e) => {
            e.preventDefault();
            const d = toDecimal(adjustModal.delta_yuan);
            if (d.isZero() || !adjustModal.remark.trim()) {
              toast.error('请填写非零变动金额与审计备注');
              return;
            }
            adjustMutation.mutate({
              user: adjustModal.user,
              amount_yuan: d.toFixed(6).replace(/\.?0+$/, '') || '0',
              remark: adjustModal.remark.trim(),
            });
          }}
        >
          <Field id="ua-delta" label="调额金额 (¥，正数赠款 / 负数扣减)" required>
            <Input
              id="ua-delta"
              value={adjustModal.delta_yuan}
              onChange={(e) => setAdjustModal({ ...adjustModal, delta_yuan: e.target.value })}
            />
          </Field>
          <Field id="ua-remark" label="账本审计原因" required>
            <Textarea
              id="ua-remark"
              rows={3}
              value={adjustModal.remark}
              onChange={(e) => setAdjustModal({ ...adjustModal, remark: e.target.value })}
            />
          </Field>
        </FormDialog>
      )}
    </>
  );
}
