import {
  ArrowLeftOutlined,
  CloudServerOutlined,
  CrownOutlined,
  EditOutlined,
  EyeOutlined,
  KeyOutlined,
  LinkOutlined,
  LockOutlined,
  PlusOutlined,
  SaveOutlined,
  SettingOutlined,
  UnorderedListOutlined,
  UserSwitchOutlined,
} from '@ant-design/icons';
import {
  Alert,
  App as AntdApp,
  Badge,
  Button,
  Col,
  Flex,
  Form,
  Input,
  InputNumber,
  Modal,
  Popconfirm,
  Row,
  Select,
  Space,
  Switch,
  Tabs,
  Tag,
  Tree,
} from 'antd';
import type { TreeDataNode } from 'antd';
import { type ReactNode, type Key, useCallback, useEffect, useMemo, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { useLocation, useSearchParams } from 'react-router-dom';
import { adminRequest, type PagePayload } from '../api/client';
import { DetailDrawer } from '../components/DetailDrawer';
import { EnterpriseTable, useUrlPaginationParams } from '../components/EnterpriseTable';
import { formatBeijingDateTime } from '../shared/beijingTime';
import type { PricingSyncConfigDTO } from '../shared/modelPresets';
import { toFixedDecimalString } from '../shared/money';
import {
  type DictItemDTO,
  type DictTypeDTO,
  invalidateDictOptionsCache,
  useDictOptions,
} from '../shared/useDictOptions';
import { useAdminStore } from '../stores/useAdminStore';

interface UserRowDTO {
  phone: string;
  nickname: string;
  role: string;
  wechat_bound?: boolean;
  status: string;
  created_at?: string;
}

interface RoleRecordDTO {
  code: string;
  name: string;
  description: string;
  is_builtin: boolean;
  status: string;
  user_count: number;
  permissions: string[];
  updated_at: string;
}

interface AuditLogDTO {
  id: number;
  admin_id: string;
  action: string;
  target_type: string;
  target_id: string;
  detail?: Record<string, unknown>;
  ip: string;
  created_at: string;
}

const DICT_TAG_COLORS = [
  { value: 'blue', label: '科技蓝 (blue)' },
  { value: 'geekblue', label: '极客蓝 (geekblue)' },
  { value: 'purple', label: '创意紫 (purple)' },
  { value: 'cyan', label: '青碧色 (cyan)' },
  { value: 'green', label: '翠绿色 (green)' },
  { value: 'gold', label: '鎏金色 (gold)' },
  { value: 'orange', label: '活力橙 (orange)' },
  { value: 'magenta', label: '洋红色 (magenta)' },
  { value: 'volcano', label: '火山红 (volcano)' },
  { value: 'red', label: '警示红 (red)' },
  { value: 'default', label: '中性灰 (default)' },
];

interface AuthSettingsDTO {
  register_enabled: boolean;
  sms_login_enabled?: boolean;
  sms_env_configured?: boolean;
  wechat_login_enabled: boolean;
  wechat_web_configured?: boolean;
  wechat_app_configured?: boolean;
  wechat_app_id_masked?: string;
}

interface SystemSettingsDTO {
  upload_mode: 'local' | 'cos' | 'oss';
  official_channel_enabled: boolean;
  topology_backup_days: number;
  media_cache_ttl_days: number;
  max_canvas_snapshot_mb: number;
  offline_license_ttl_hours: number;
  new_user_welcome_yuan: string | number;
  default_trial_yuan: string | number;
  billing_display_mode: 'credits' | 'cny';
  credits_per_yuan: string | number;
  moderation_zero_charge: boolean;
  aigc_watermark_trace_enabled: boolean;
  free_tier_brand_watermark: boolean;
  local_gateway_default_port: number;
  support_contact: string;
  plugin_registry_url: string;
  docs_url: string;
}

interface UnifiedSettingsFormValues extends SystemSettingsDTO {
  register_enabled: boolean;
  price_source: 'hybrid' | 'models_dev' | 'litellm' | 'custom_newapi';
  custom_pricing_url: string;
  usd_to_cny_rate: number;
}

function SettingRow({ label, children }: { label: string; children: ReactNode }) {
  return (
    <div className="pm-settings-row">
      <span className="pm-settings-label">{label}</span>
      <div className="pm-settings-control">{children}</div>
    </div>
  );
}

interface PermTreeDef {
  key: string;
  title: string;
  kind: 'group' | 'menu' | 'action' | 'client';
  children?: PermTreeDef[];
}

const CASBIN_PERMISSION_TREE: PermTreeDef[] = [
  {
    key: 'group:client',
    title: '桌面客户端工作台',
    kind: 'group',
    children: [
      {
        key: 'client:workspace',
        title: '无限画布、创作工坊与个人中心',
        kind: 'client',
      },
    ],
  },
  {
    key: 'group:dashboard',
    title: '数据看板',
    kind: 'group',
    children: [
      { key: 'menu.dashboard', title: '数据看板页面', kind: 'menu' },
      { key: 'dashboard:read', title: '查询经营汇总与通道状态', kind: 'action' },
    ],
  },
  {
    key: 'group:billing',
    title: '商业计费',
    kind: 'group',
    children: [
      { key: 'menu.billing.plans', title: '套餐配置', kind: 'menu' },
      { key: 'menu.billing.packs', title: '充值套餐', kind: 'menu' },
      { key: 'menu.billing.subscriptions', title: '订阅记录', kind: 'menu' },
      { key: 'menu.billing.orders', title: '订单发票', kind: 'menu' },
      { key: 'menu.billing.redeems', title: '兑换卡密', kind: 'menu' },
      { key: 'menu.billing.ledger', title: '流水账单', kind: 'menu' },
      { key: 'billing:read', title: '查看计费数据', kind: 'action' },
      { key: 'billing:write', title: '编辑套餐、退款与生成卡密', kind: 'action' },
    ],
  },
  {
    key: 'group:models',
    title: '模型管理',
    kind: 'group',
    children: [
      { key: 'menu.models.providers', title: '渠道配置', kind: 'menu' },
      { key: 'menu.models.catalog', title: '模型列表', kind: 'menu' },
      { key: 'menu.models.tasks', title: '调用明细', kind: 'menu' },
      { key: 'models:read', title: '查看渠道、模型与调用明细', kind: 'action' },
      { key: 'models:write', title: '管理渠道负载、模型倍率同步与调用操作', kind: 'action' },
    ],
  },
  {
    key: 'group:content',
    title: '内容运营',
    kind: 'group',
    children: [
      { key: 'menu.content.prompts', title: '词库模板', kind: 'menu' },
      { key: 'menu.content.moderation', title: '审核记录', kind: 'menu' },
      { key: 'menu.content.announcements', title: '公告管理', kind: 'menu' },
      { key: 'menu.content.releases', title: '版本发布', kind: 'menu' },
      { key: 'content:read', title: '查看内容与版本', kind: 'action' },
      { key: 'content:write', title: '发布模板、公告、复核与发版', kind: 'action' },
    ],
  },
  {
    key: 'group:system',
    title: '系统管理',
    kind: 'group',
    children: [
      { key: 'menu.system.users', title: '用户管理', kind: 'menu' },
      { key: 'menu.system.roles', title: '角色权限', kind: 'menu' },
      { key: 'menu.system.dicts', title: '数据字典', kind: 'menu' },
      { key: 'menu.system.audit', title: '审计日志', kind: 'menu' },
      { key: 'menu.system.settings', title: '系统配置', kind: 'menu' },
      { key: 'system:read', title: '查看系统数据', kind: 'action' },
      { key: 'system:write', title: '管理用户、角色权限、数据字典与系统配置', kind: 'action' },
    ],
  },
];

function collectLeafPermCodes(nodes: readonly PermTreeDef[]): string[] {
  const out: string[] = [];
  for (const n of nodes) {
    if (n.children && n.children.length > 0) {
      out.push(...collectLeafPermCodes(n.children));
    } else {
      out.push(n.key);
    }
  }
  return out;
}

const ALL_LEAF_PERM_CODES = new Set(collectLeafPermCodes(CASBIN_PERMISSION_TREE));

function buildAntdPermTree(nodes: readonly PermTreeDef[], lockedAdmin: boolean): TreeDataNode[] {
  const antiLockoutCodes = new Set([
    'menu.dashboard',
    'dashboard:read',
    'menu.system.roles',
    'menu.system.users',
    'system:read',
    'system:write',
  ]);
  return nodes.map((n) => {
    const tagText =
      n.kind === 'menu' ? '菜单' : n.kind === 'action' ? '接口' : n.kind === 'client' ? '客户端' : null;
    return {
      key: n.key,
      disableCheckbox: lockedAdmin && antiLockoutCodes.has(n.key),
      title: (
        <span style={{ display: 'inline-flex', alignItems: 'center', gap: 8, fontSize: 14 }}>
          {tagText && (
            <Tag style={{ margin: 0, paddingInline: 6, fontSize: 12, lineHeight: '20px' }}>
              {tagText}
            </Tag>
          )}
          <span style={{ fontWeight: n.kind === 'group' ? 600 : 400 }}>{n.title}</span>
        </span>
      ),
      children: n.children ? buildAntdPermTree(n.children, lockedAdmin) : undefined,
    };
  });
}

export function SystemDomainPage() {
  const { t } = useTranslation();
  const { message } = AntdApp.useApp();
  const location = useLocation();
  const [searchParams, setSearchParams] = useSearchParams();
  const token = useAdminStore((s) => s.token);
  const currentPhone = useAdminStore((s) => s.phone);
  const currentRole = useAdminStore((s) => s.role);
  const refreshProfile = useAdminStore((s) => s.refreshProfile);

  const subView = location.pathname.split('/')[2] || 'users';
  const rawTabParam = searchParams.get('tab') || 'access';
  const settingsTab =
    rawTabParam === 'basic'
      ? 'access'
      : rawTabParam === 'client'
        ? 'billing'
        : ['access', 'billing', 'storage', 'links'].includes(rawTabParam)
          ? rawTabParam
          : 'access';
  const activeDictCode = (searchParams.get('dict') || '').trim();
  const { page, pageSize } = useUrlPaginationParams(20);
  const { page: itemPage, pageSize: itemPageSize } = useUrlPaginationParams(20, 'item');

  const [users, setUsers] = useState<UserRowDTO[]>([]);
  const [usersTotal, setUsersTotal] = useState(0);
  const [roles, setRoles] = useState<RoleRecordDTO[]>([]);
  const [audits, setAudits] = useState<AuditLogDTO[]>([]);
  const [auditsTotal, setAuditsTotal] = useState(0);
  const [savingSettings, setSavingSettings] = useState(false);
  const [authEnvStatus, setAuthEnvStatus] = useState<AuthSettingsDTO | null>(null);
  const [storageDriverMode, setStorageDriverMode] = useState<'local' | 'cos' | 'oss'>('local');
  const [pricingCfgBase, setPricingCfgBase] = useState<PricingSyncConfigDTO | null>(null);

  const [createUserOpen, setCreateUserOpen] = useState(false);
  const [adjustTargetPhone, setAdjustTargetPhone] = useState<string | null>(null);
  const [roleAssignTarget, setRoleAssignTarget] = useState<UserRowDTO | null>(null);

  const [roleModalOpen, setRoleModalOpen] = useState(false);
  const [editingRoleMeta, setEditingRoleMeta] = useState<RoleRecordDTO | null>(null);
  const [permModalRole, setPermModalRole] = useState<RoleRecordDTO | null>(null);
  const [checkedPermKeys, setCheckedPermKeys] = useState<string[]>([]);
  const [savingPerms, setSavingPerms] = useState(false);

  const [dictTypes, setDictTypes] = useState<DictTypeDTO[]>([]);
  const [dictTypesTotal, setDictTypesTotal] = useState<number>(0);
  const [dictItems, setDictItems] = useState<DictItemDTO[]>([]);
  const [dictItemsTotal, setDictItemsTotal] = useState<number>(0);
  const [dictTypeModalOpen, setDictTypeModalOpen] = useState(false);
  const [editingDictType, setEditingDictType] = useState<DictTypeDTO | null>(null);
  const [dictItemModalOpen, setDictItemModalOpen] = useState(false);
  const [editingDictItem, setEditingDictItem] = useState<DictItemDTO | null>(null);

  const [viewingUser, setViewingUser] = useState<UserRowDTO | null>(null);
  const [viewingRole, setViewingRole] = useState<RoleRecordDTO | null>(null);
  const [viewingAudit, setViewingAudit] = useState<AuditLogDTO | null>(null);
  const [viewingDictType, setViewingDictType] = useState<DictTypeDTO | null>(null);
  const [viewingDictItem, setViewingDictItem] = useState<DictItemDTO | null>(null);

  const [userForm] = Form.useForm();
  const [adjustForm] = Form.useForm();
  const [assignRoleForm] = Form.useForm();
  const [roleForm] = Form.useForm();
  const [dictTypeForm] = Form.useForm();
  const [dictItemForm] = Form.useForm();
  const [settingsForm] = Form.useForm<UnifiedSettingsFormValues>();
  const watchedDisplayMode = Form.useWatch('billing_display_mode', settingsForm);
  const watchedPriceSource = Form.useWatch('price_source', settingsForm);
  const { reloadDicts } = useDictOptions();

  const enterDictDetail = useCallback(
    (code: string) => {
      const next = new URLSearchParams(searchParams);
      next.set('dict', code);
      next.delete('item_page');
      next.delete('item_kw');
      next.delete('item_status');
      setSearchParams(next);
    },
    [searchParams, setSearchParams],
  );

  const backToDictList = useCallback(() => {
    const next = new URLSearchParams(searchParams);
    next.delete('dict');
    next.delete('item_page');
    next.delete('item_page_size');
    next.delete('item_kw');
    next.delete('item_status');
    setSearchParams(next);
  }, [searchParams, setSearchParams]);

  const loadDictItemsForCode = useCallback(
    async (code: string) => {
      if (!token || !code) return;
      const res = await adminRequest<PagePayload<DictItemDTO>>(
        `/admin/api/v1/dicts/${encodeURIComponent(code)}/items?page=${itemPage}&page_size=${itemPageSize}`,
        { token },
      );
      setDictItems(res.list ?? []);
      setDictItemsTotal(res.total ?? 0);
    },
    [itemPage, itemPageSize, token],
  );

  const loadData = useCallback(async () => {
    if (!token) return;
    const qs = `?page=${page}&page_size=${pageSize}`;
    if (subView === 'users') {
      const [uRes, rRes] = await Promise.all([
        adminRequest<PagePayload<UserRowDTO>>(`/admin/api/v1/users${qs}`, { token }),
        adminRequest<RoleRecordDTO[]>('/admin/api/v1/roles', { token }),
      ]);
      setUsers(uRes.list ?? []);
      setUsersTotal(uRes.total ?? 0);
      setRoles(rRes ?? []);
    } else if (subView === 'roles') {
      const rRes = await adminRequest<RoleRecordDTO[]>('/admin/api/v1/roles', { token });
      setRoles(rRes ?? []);
    } else if (subView === 'dicts') {
      if (activeDictCode) {
        const [typesRes] = await Promise.all([
          adminRequest<PagePayload<DictTypeDTO>>('/admin/api/v1/dicts?page=1&page_size=200', {
            token,
          }),
          loadDictItemsForCode(activeDictCode),
        ]);
        setDictTypes(typesRes.list ?? []);
        setDictTypesTotal(typesRes.total ?? 0);
      } else {
        const typesRes = await adminRequest<PagePayload<DictTypeDTO>>(
          `/admin/api/v1/dicts${qs}`,
          { token },
        );
        setDictTypes(typesRes.list ?? []);
        setDictTypesTotal(typesRes.total ?? 0);
      }
    } else if (subView === 'audit-logs') {
      const aRes = await adminRequest<PagePayload<AuditLogDTO>>(`/admin/api/v1/audit-logs${qs}`, {
        token,
      });
      setAudits(aRes.list ?? []);
      setAuditsTotal(aRes.total ?? 0);
    } else if (subView === 'settings') {
      const [aCfg, sCfg, pCfg] = await Promise.all([
        adminRequest<AuthSettingsDTO>('/admin/api/v1/auth/settings', { token }),
        adminRequest<SystemSettingsDTO>('/admin/api/v1/system/settings', { token }),
        adminRequest<PricingSyncConfigDTO>('/admin/api/v1/models/pricing-config', { token }).catch(
          () => null,
        ),
      ]);
      setAuthEnvStatus(aCfg);
      setStorageDriverMode(sCfg.upload_mode || 'local');
      if (pCfg) setPricingCfgBase(pCfg);
      settingsForm.setFieldsValue({
        ...sCfg,
        new_user_welcome_yuan: Number(toFixedDecimalString(sCfg.new_user_welcome_yuan ?? '1.00', 2)),
        default_trial_yuan: Number(toFixedDecimalString(sCfg.default_trial_yuan ?? '2.00', 2)),
        credits_per_yuan: Number(sCfg.credits_per_yuan ?? 100),
        register_enabled: aCfg.register_enabled,
        price_source: pCfg?.price_source ?? 'hybrid',
        custom_pricing_url: pCfg?.custom_pricing_url ?? '',
        usd_to_cny_rate: Number(toFixedDecimalString(pCfg?.usd_to_cny_rate ?? '7.25', 2)),
      });
    }
  }, [activeDictCode, loadDictItemsForCode, page, pageSize, settingsForm, subView, token]);

  useEffect(() => {
    void loadData().catch(() => undefined);
  }, [loadData]);

  const handleSaveSettings = async () => {
    if (!token) return;
    const all = settingsForm.getFieldsValue(true) as UnifiedSettingsFormValues;
    setSavingSettings(true);
    try {
      const nextPricingConfig: PricingSyncConfigDTO = {
        price_source: all.price_source || 'hybrid',
        custom_pricing_url: String(all.custom_pricing_url ?? '').trim(),
        usd_to_cny_rate: toFixedDecimalString(all.usd_to_cny_rate ?? 7.25, 2),
        text_multiplier: pricingCfgBase?.text_multiplier ?? '2.00',
        image_multiplier: pricingCfgBase?.image_multiplier ?? '2.50',
        video_multiplier: pricingCfgBase?.video_multiplier ?? '2.20',
        tts_multiplier: pricingCfgBase?.tts_multiplier ?? pricingCfgBase?.audio_multiplier ?? '2.50',
        music_multiplier: pricingCfgBase?.music_multiplier ?? '2.20',
        asr_multiplier: pricingCfgBase?.asr_multiplier ?? '2.00',
      };
      const [savedAuth, savedSys, savedPriceRes] = await Promise.all([
        adminRequest<AuthSettingsDTO>('/admin/api/v1/auth/settings', {
          method: 'PUT',
          token,
          body: {
            register_enabled: Boolean(all.register_enabled),
          },
        }),
        adminRequest<SystemSettingsDTO>('/admin/api/v1/system/settings', {
          method: 'PUT',
          token,
          body: {
            ...all,
            new_user_welcome_yuan: toFixedDecimalString(all.new_user_welcome_yuan ?? 0, 2),
            default_trial_yuan: toFixedDecimalString(all.default_trial_yuan ?? 0, 2),
            credits_per_yuan: String(all.credits_per_yuan ?? '100'),
          },
        }),
        adminRequest<{ config: PricingSyncConfigDTO }>('/admin/api/v1/models/pricing-config', {
          method: 'PUT',
          token,
          body: {
            config: nextPricingConfig,
            recalculate_following: false,
          },
        }),
      ]);
      setAuthEnvStatus(savedAuth);
      setStorageDriverMode(savedSys.upload_mode || 'local');
      setPricingCfgBase(savedPriceRes.config);
      settingsForm.setFieldsValue({
        ...savedSys,
        new_user_welcome_yuan: Number(toFixedDecimalString(savedSys.new_user_welcome_yuan ?? '1.00', 2)),
        default_trial_yuan: Number(toFixedDecimalString(savedSys.default_trial_yuan ?? '2.00', 2)),
        credits_per_yuan: Number(savedSys.credits_per_yuan ?? 100),
        register_enabled: savedAuth.register_enabled,
        price_source: savedPriceRes.config.price_source,
        custom_pricing_url: savedPriceRes.config.custom_pricing_url,
        usd_to_cny_rate: Number(toFixedDecimalString(savedPriceRes.config.usd_to_cny_rate ?? '7.25', 2)),
      });
      void message.success(t('common.savedSuccess'));
    } catch (err) {
      void message.error(err instanceof Error ? err.message : '保存配置失败');
    } finally {
      setSavingSettings(false);
    }
  };

  const permTreeNodes = useMemo(
    () => buildAntdPermTree(CASBIN_PERMISSION_TREE, permModalRole?.code === 'admin'),
    [permModalRole?.code],
  );

  const selectedDictType = useMemo(
    () => dictTypes.find((d) => d.code === activeDictCode) ?? null,
    [activeDictCode, dictTypes],
  );

  const openCreateDictType = () => {
    setEditingDictType(null);
    dictTypeForm.setFieldsValue({
      code: '',
      name: '',
      description: '',
      sort_order: (dictTypesTotal || dictTypes.length) + 1,
      is_active: true,
    });
    setDictTypeModalOpen(true);
  };

  const openEditDictType = (dt: DictTypeDTO) => {
    setEditingDictType(dt);
    dictTypeForm.setFieldsValue({
      code: dt.code,
      name: dt.name,
      description: dt.description,
      sort_order: dt.sort_order,
      is_active: dt.is_active !== false,
    });
    setDictTypeModalOpen(true);
  };

  const openCreateDictItem = () => {
    setEditingDictItem(null);
    dictItemForm.setFieldsValue({
      item_value: '',
      item_label: '',
      tag_color: 'blue',
      sort_order: dictItems.length + 1,
      is_active: true,
      remark: '',
    });
    setDictItemModalOpen(true);
  };

  const openEditDictItem = (it: DictItemDTO) => {
    setEditingDictItem(it);
    dictItemForm.setFieldsValue({
      item_value: it.item_value,
      item_label: it.item_label,
      tag_color: it.tag_color || 'blue',
      sort_order: it.sort_order,
      is_active: it.is_active !== false,
      remark: it.remark || '',
    });
    setDictItemModalOpen(true);
  };

  return (
    <div>
      {/* 1. 用户管理 (/system/users) */}
      {subView === 'users' && (
        <EnterpriseTable<UserRowDTO>
          rowKey="phone"
          headerTitle={t('menu.systemUsers')}
          data={users}
          serverTotal={usersTotal}
          onRefresh={loadData}
          exportFileName="halocanvas_users"
          filterFields={[
            { name: 'phone', label: '手机号', placeholder: '输入手机号', width: 165 },
            { name: 'nickname', label: '昵称', placeholder: '输入昵称', width: 150 },
            {
              name: 'role',
              label: '角色',
              type: 'select',
              width: 140,
              options: (roles.length > 0
                ? roles
                : [
                    { code: 'admin', name: '管理员' },
                    { code: 'user', name: '普通用户' },
                  ]
              ).map((r) => ({ value: r.code, label: r.name })),
            },
          ]}
          matchFilter={(row, filters) => {
            if (filters.phone && !row.phone.toLowerCase().includes(filters.phone.toLowerCase())) return false;
            if (filters.nickname && !row.nickname.toLowerCase().includes(filters.nickname.toLowerCase())) {
              return false;
            }
            if (filters.role && (row.role || 'user') !== filters.role) return false;
            return true;
          }}
          primaryAction={{
            label: '新建用户',
            icon: <PlusOutlined />,
            onClick: () => {
              userForm.resetFields();
              setCreateUserOpen(true);
            },
          }}
          getCheckboxProps={(r) => ({ disabled: r.phone === currentPhone })}
          onBatchDelete={async (_, rows) => {
            if (!token) return;
            const deletable = rows.filter((r) => r.phone !== currentPhone);
            if (deletable.length === 0) {
              throw new Error('不可删除当前登录管理员自身账号');
            }
            await Promise.all(
              deletable.map((r) =>
                adminRequest(`/admin/api/v1/users/${encodeURIComponent(r.phone)}`, {
                  method: 'DELETE',
                  token,
                }),
              ),
            );
            setViewingUser(null);
            await loadData();
          }}
          batchActions={[
            {
              key: 'batch-role-user',
              label: '设为普通用户',
              icon: <UserSwitchOutlined />,
              onClick: async (phones, _, clear) => {
                if (!token) return;
                await Promise.all(
                  phones.map((ph) =>
                    adminRequest(`/admin/api/v1/users/${ph}/role`, {
                      method: 'PUT',
                      token,
                      body: { role: 'user' },
                    }),
                  ),
                );
                clear();
                void message.success('角色已批量更新');
                await loadData();
              },
            },
            {
              key: 'batch-reset-pwd',
              label: '重置密码',
              icon: <KeyOutlined />,
              onClick: async (phones, _, clear) => {
                if (!token) return;
                await Promise.all(
                  phones.map((ph) =>
                    adminRequest(`/admin/api/v1/users/${ph}/reset-password`, {
                      method: 'POST',
                      token,
                      body: {},
                    }),
                  ),
                );
                clear();
                void message.success('密码已批量重置');
              },
            },
          ]}
          columns={[
            {
              title: '手机号',
              dataIndex: 'phone',
              render: (v: string) => <strong className="tabular-nums">{v}</strong>,
            },
            { title: '昵称', dataIndex: 'nickname' },
            {
              title: '角色',
              dataIndex: 'role',
              render: (r: string) => {
                const code = r || 'user';
                const label = code === 'admin' ? '管理员' : code === 'user' ? '普通用户' : code;
                return <Tag color={code === 'admin' ? 'warning' : 'default'}>{label}</Tag>;
              },
            },
            {
              title: '微信绑定',
              dataIndex: 'wechat_bound',
              render: (v?: boolean) => (
                <Badge status={v ? 'success' : 'default'} text={v ? '已绑定' : '未绑定'} />
              ),
            },
            {
              title: '状态',
              dataIndex: 'status',
              render: (v: string) => (
                <Badge status={v === 'active' ? 'success' : 'error'} text={v === 'active' ? '正常' : v} />
              ),
            },
            {
              title: '操作',
              fixed: 'right',
              render: (_, r) => (
                <Space size={6}>
                  <Button size="small" icon={<EyeOutlined />} onClick={() => setViewingUser(r)}>
                    查看
                  </Button>
                  <Button
                    size="small"
                    icon={<UserSwitchOutlined />}
                    onClick={() => {
                      setRoleAssignTarget(r);
                      assignRoleForm.setFieldsValue({ role: r.role || 'user' });
                    }}
                  >
                    角色
                  </Button>
                  <Button size="small" onClick={() => setAdjustTargetPhone(r.phone)}>
                    调账
                  </Button>
                  <Popconfirm
                    title={`确认重置 ${r.phone} 的密码？`}
                    onConfirm={async () => {
                      if (!token) return;
                      try {
                        await adminRequest(`/admin/api/v1/users/${r.phone}/reset-password`, {
                          method: 'POST',
                          token,
                          body: {},
                        });
                        void message.success('密码已重置');
                      } catch (err) {
                        void message.error(err instanceof Error ? err.message : '重置密码失败');
                      }
                    }}
                  >
                    <Button size="small">重置密码</Button>
                  </Popconfirm>
                  {r.phone !== currentPhone ? (
                    <Popconfirm
                      title={`确认删除用户 ${r.phone}？`}
                      onConfirm={async () => {
                        if (!token) return;
                        try {
                          await adminRequest(`/admin/api/v1/users/${encodeURIComponent(r.phone)}`, {
                            method: 'DELETE',
                            token,
                          });
                          if (viewingUser?.phone === r.phone) {
                            setViewingUser(null);
                          }
                          void message.success(`已删除用户 ${r.phone}`);
                          await loadData();
                        } catch (err) {
                          void message.error(err instanceof Error ? err.message : '删除用户失败');
                        }
                      }}
                    >
                      <Button size="small" danger>
                        删除
                      </Button>
                    </Popconfirm>
                  ) : null}
                </Space>
              ),
            },
          ]}
        />
      )}

      {/* 2. 角色权限 (/system/roles) */}
      {subView === 'roles' && (
        <EnterpriseTable<RoleRecordDTO>
          rowKey="code"
          headerTitle={t('menu.systemRoles')}
          data={roles}
          onRefresh={loadData}
          exportFileName="halocanvas_roles"
          getCheckboxProps={(r) => ({ disabled: r.is_builtin })}
          filterFields={[{ name: 'kw', label: '角色', placeholder: '编码或名称', width: 180 }]}
          matchFilter={(row, filters) => {
            const kw = (filters.kw || '').toLowerCase();
            if (!kw) return true;
            return row.code.toLowerCase().includes(kw) || row.name.toLowerCase().includes(kw);
          }}
          primaryAction={{
            label: '新增角色',
            icon: <PlusOutlined />,
            onClick: () => {
              setEditingRoleMeta(null);
              roleForm.resetFields();
              setRoleModalOpen(true);
            },
          }}
          onBatchDelete={async (_, selectedRows) => {
            if (!token) return;
            const deletable = selectedRows.filter((r) => !r.is_builtin);
            if (deletable.length === 0) {
              void message.warning('系统内置角色不可删除');
              return;
            }
            await Promise.all(
              deletable.map((r) =>
                adminRequest(`/admin/api/v1/roles/${r.code}`, { method: 'DELETE', token }),
              ),
            );
            void message.success('已删除所选角色');
            await loadData();
          }}
          columns={[
            {
              title: '角色编码',
              dataIndex: 'code',
              render: (code: string) => <code>{code}</code>,
            },
            {
              title: '角色名称',
              dataIndex: 'name',
              render: (nm: string, r) => (
                <Space size={6}>
                  <strong>{nm}</strong>
                  {r.is_builtin && <Tag>内置</Tag>}
                </Space>
              ),
            },
            {
              title: '关联账号',
              dataIndex: 'user_count',
              align: 'right',
              render: (cnt: number) => <span className="tabular-nums">{cnt}</span>,
            },
            {
              title: '权限数量',
              key: 'perm_count',
              align: 'right',
              render: (_, r) => <span className="tabular-nums">{`${r.permissions?.length ?? 0} 项`}</span>,
            },
            {
              title: '说明',
              dataIndex: 'description',
              ellipsis: true,
            },
            {
              title: '操作',
              fixed: 'right',
              render: (_, r) => (
                <Space size={6}>
                  <Button size="small" icon={<EyeOutlined />} onClick={() => setViewingRole(r)}>
                    查看
                  </Button>
                  <Button
                    type="primary"
                    ghost
                    size="small"
                    icon={<LockOutlined />}
                    onClick={() => {
                      setPermModalRole(r);
                      setCheckedPermKeys(r.permissions ?? []);
                    }}
                  >
                    权限树
                  </Button>
                  <Button
                    size="small"
                    icon={<EditOutlined />}
                    onClick={() => {
                      setEditingRoleMeta(r);
                      roleForm.setFieldsValue({
                        code: r.code,
                        name: r.name,
                        description: r.description,
                      });
                      setRoleModalOpen(true);
                    }}
                  >
                    编辑
                  </Button>
                  {!r.is_builtin && (
                    <Popconfirm
                      title={`确认删除角色 ${r.name}？`}
                      onConfirm={async () => {
                        if (!token) return;
                        try {
                          await adminRequest(`/admin/api/v1/roles/${r.code}`, {
                            method: 'DELETE',
                            token,
                          });
                          void message.success('角色已删除');
                          await loadData();
                        } catch (err) {
                          void message.error(err instanceof Error ? err.message : '删除角色失败');
                        }
                      }}
                    >
                      <Button size="small" danger>
                        删除
                      </Button>
                    </Popconfirm>
                  )}
                </Space>
              ),
            },
          ]}
        />
      )}

      {/* 2.5 数据字典 (/system/dicts) — 标准二级钻取：一级「字典分类列表」→ 点击进入二级「字典项详细列表」 */}
      {subView === 'dicts' && !activeDictCode && (
        <EnterpriseTable<DictTypeDTO>
          rowKey="code"
          headerTitle={t('menu.systemDicts')}
          data={dictTypes}
          serverTotal={dictTypesTotal}
          onRefresh={loadData}
          exportFileName="halocanvas_dict_types"
          getCheckboxProps={(r) => ({ disabled: r.is_builtin })}
          onBatchDelete={async (_, selectedRows) => {
            if (!token) return;
            const deletable = selectedRows.filter((r) => !r.is_builtin);
            if (deletable.length === 0) {
              void message.warning('系统内置字典分类不可删除');
              return;
            }
            await Promise.all(
              deletable.map((r) =>
                adminRequest(`/admin/api/v1/dicts/${encodeURIComponent(r.code)}`, {
                  method: 'DELETE',
                  token,
                }),
              ),
            );
            invalidateDictOptionsCache();
            await reloadDicts();
            void message.success(`已删除 ${deletable.length} 个字典分类`);
            await loadData();
          }}
          filterFields={[
            { name: 'kw', label: '字典检索', placeholder: '字典名称、编码或说明', width: 210 },
            {
              name: 'status',
              label: '启用状态',
              type: 'select',
              width: 135,
              options: [
                { value: 'active', label: '启用' },
                { value: 'inactive', label: '停用' },
              ],
            },
          ]}
          matchFilter={(row, filters) => {
            const kw = (filters.kw || '').toLowerCase();
            if (
              kw &&
              !row.code.toLowerCase().includes(kw) &&
              !row.name.toLowerCase().includes(kw) &&
              !(row.description || '').toLowerCase().includes(kw)
            ) {
              return false;
            }
            if (filters.status === 'active' && row.is_active === false) return false;
            if (filters.status === 'inactive' && row.is_active !== false) return false;
            return true;
          }}
          primaryAction={{
            label: '新增字典分类',
            icon: <PlusOutlined />,
            onClick: openCreateDictType,
          }}
          columns={[
            {
              title: '字典名称',
              dataIndex: 'name',
              render: (nm: string, r) => (
                <Space size={6}>
                  <a
                    onClick={(e) => {
                      e.preventDefault();
                      enterDictDetail(r.code);
                    }}
                    style={{ fontWeight: 600 }}
                  >
                    {nm}
                  </a>
                  {r.is_builtin && <Tag style={{ margin: 0 }}>内置</Tag>}
                </Space>
              ),
            },
            {
              title: '字典编码',
              dataIndex: 'code',
              render: (code: string) => (
                <Button
                  type="link"
                  size="small"
                  style={{ padding: 0, height: 'auto', fontFamily: 'monospace', fontWeight: 500 }}
                  onClick={() => enterDictDetail(code)}
                >
                  {code}
                </Button>
              ),
            },
            {
              title: '字典项数',
              dataIndex: 'item_count',
              width: 105,
              align: 'right',
              render: (cnt: number, r) => (
                <Tag
                  color="blue"
                  style={{ margin: 0, cursor: 'pointer' }}
                  onClick={() => enterDictDetail(r.code)}
                >
                  {`${cnt ?? 0} 项`}
                </Tag>
              ),
            },
            {
              title: '排序',
              dataIndex: 'sort_order',
              width: 80,
              align: 'right',
              render: (v: number) => <span className="tabular-nums">{v}</span>,
            },
            {
              title: '状态',
              dataIndex: 'is_active',
              width: 100,
              render: (active: boolean, r) => (
                <Switch
                  size="small"
                  checked={active !== false}
                  checkedChildren="启用"
                  unCheckedChildren="停用"
                  onChange={async (checked) => {
                    if (!token) return;
                    try {
                      await adminRequest('/admin/api/v1/dicts', {
                        method: 'POST',
                        token,
                        body: { ...r, is_active: checked },
                      });
                      invalidateDictOptionsCache();
                      await reloadDicts();
                      void message.success(checked ? '字典分类已启用' : '字典分类已停用');
                      await loadData();
                    } catch (err) {
                      void message.error(
                        err instanceof Error ? err.message : '更新字典分类状态失败',
                      );
                    }
                  }}
                />
              ),
            },
            {
              title: '用途说明',
              dataIndex: 'description',
              ellipsis: true,
              render: (v?: string) => v || '-',
            },
            {
              title: '操作',
              key: 'actions',
              fixed: 'right',
              render: (_, r) => (
                <Space size={6}>
                  <Button
                    type="primary"
                    ghost
                    size="small"
                    icon={<UnorderedListOutlined />}
                    onClick={() => enterDictDetail(r.code)}
                  >
                    字典数据
                  </Button>
                  <Button
                    size="small"
                    icon={<EyeOutlined />}
                    onClick={() => setViewingDictType(r)}
                  >
                    查看
                  </Button>
                  <Button
                    size="small"
                    icon={<EditOutlined />}
                    onClick={() => openEditDictType(r)}
                  >
                    编辑
                  </Button>
                  {!r.is_builtin && (
                    <Popconfirm
                      title={`确认删除字典分类「${r.name}」及其下全部字典项？`}
                      onConfirm={async () => {
                        if (!token) return;
                        try {
                          await adminRequest(
                            `/admin/api/v1/dicts/${encodeURIComponent(r.code)}`,
                            { method: 'DELETE', token },
                          );
                          invalidateDictOptionsCache();
                          await reloadDicts();
                          void message.success('字典分类已删除');
                          await loadData();
                        } catch (err) {
                          void message.error(
                            err instanceof Error ? err.message : '删除字典分类失败',
                          );
                        }
                      }}
                    >
                      <Button size="small" danger>
                        删除
                      </Button>
                    </Popconfirm>
                  )}
                </Space>
              ),
            },
          ]}
        />
      )}

      {subView === 'dicts' && Boolean(activeDictCode) && (
        <div>
          <div className="pm-table-card" style={{ padding: '12px 16px', marginBottom: 14 }}>
            <Flex align="center" justify="space-between" wrap gap={12}>
              <Space size={10} wrap>
                <Button icon={<ArrowLeftOutlined />} onClick={backToDictList}>
                  返回字典列表
                </Button>
                <span style={{ opacity: 0.35 }}>/</span>
                <strong style={{ fontSize: 15 }}>
                  {selectedDictType?.name ?? activeDictCode}
                </strong>
                <Tag color="blue" style={{ margin: 0 }}>
                  <code>{activeDictCode}</code>
                </Tag>
                {selectedDictType?.description && (
                  <span style={{ fontSize: 13, opacity: 0.65 }}>
                    {selectedDictType.description}
                  </span>
                )}
              </Space>

              <Space size={8}>
                <span style={{ fontSize: 13, opacity: 0.72 }}>切换字典：</span>
                <Select
                  showSearch
                  style={{ width: 250 }}
                  value={activeDictCode}
                  optionFilterProp="label"
                  options={dictTypes.map((d) => ({
                    value: d.code,
                    label: `${d.name} (${d.code})`,
                  }))}
                  onChange={(nextCode) => enterDictDetail(nextCode)}
                />
              </Space>
            </Flex>
          </div>

          <EnterpriseTable<DictItemDTO>
            urlPrefix="item"
            rowKey="id"
            headerTitle={`字典数据明细 · ${selectedDictType?.name ?? activeDictCode}`}
            data={dictItems}
            serverTotal={dictItemsTotal}
            onRefresh={() => loadData()}
            exportFileName={`halocanvas_dict_${activeDictCode}`}
            onBatchDelete={async (_, selectedRows) => {
              if (!token || !activeDictCode || selectedRows.length === 0) return;
              await Promise.all(
                selectedRows.map((r) =>
                  adminRequest(
                    `/admin/api/v1/dicts/${encodeURIComponent(activeDictCode)}/items/${encodeURIComponent(r.id)}`,
                    { method: 'DELETE', token },
                  ),
                ),
              );
              invalidateDictOptionsCache();
              await reloadDicts();
              void message.success(`已批量删除 ${selectedRows.length} 个字典项`);
              await loadData();
            }}
            filterFields={[
              { name: 'kw', label: '字典项检索', placeholder: '字典值、展示名称或备注', width: 210 },
              {
                name: 'status',
                label: '启用状态',
                type: 'select',
                width: 135,
                options: [
                  { value: 'active', label: '启用' },
                  { value: 'inactive', label: '停用' },
                ],
              },
            ]}
            matchFilter={(row, filters) => {
              const kw = (filters.kw || '').toLowerCase();
              if (
                kw &&
                !row.item_value.toLowerCase().includes(kw) &&
                !row.item_label.toLowerCase().includes(kw) &&
                !(row.remark || '').toLowerCase().includes(kw)
              ) {
                return false;
              }
              if (filters.status === 'active' && row.is_active === false) return false;
              if (filters.status === 'inactive' && row.is_active !== false) return false;
              return true;
            }}
            primaryAction={{
              label: '新增字典项',
              icon: <PlusOutlined />,
              onClick: openCreateDictItem,
            }}
            columns={[
              {
                title: '标签预览',
                key: 'preview',
                render: (_, r) => <Tag color={r.tag_color || 'default'}>{r.item_label}</Tag>,
              },
              {
                title: '字典值 (Value)',
                dataIndex: 'item_value',
                render: (v: string) => <code>{v}</code>,
              },
              {
                title: '展示名称 (Label)',
                dataIndex: 'item_label',
                render: (v: string) => <strong>{v}</strong>,
              },
              {
                title: '排序',
                dataIndex: 'sort_order',
                width: 80,
                align: 'right',
                render: (v: number) => <span className="tabular-nums">{v}</span>,
              },
              {
                title: '状态',
                dataIndex: 'is_active',
                width: 100,
                render: (active: boolean, r) => (
                  <Switch
                    size="small"
                    checked={active !== false}
                    checkedChildren="启用"
                    unCheckedChildren="停用"
                    onChange={async (checked) => {
                      if (!token || !activeDictCode) return;
                      try {
                        await adminRequest(
                          `/admin/api/v1/dicts/${encodeURIComponent(activeDictCode)}/items`,
                          {
                            method: 'POST',
                            token,
                            body: { ...r, is_active: checked },
                          },
                        );
                        invalidateDictOptionsCache();
                        await reloadDicts();
                        void message.success(checked ? '字典项已启用' : '字典项已停用');
                        await loadDictItemsForCode(activeDictCode);
                      } catch (err) {
                        void message.error(
                          err instanceof Error ? err.message : '更新字典项状态失败',
                        );
                      }
                    }}
                  />
                ),
              },
              {
                title: '备注',
                dataIndex: 'remark',
                ellipsis: true,
                render: (v?: string) => v || '-',
              },
              {
                title: '操作',
                key: 'actions',
                fixed: 'right',
                render: (_, r) => (
                  <Space size={6}>
                    <Button
                      size="small"
                      icon={<EyeOutlined />}
                      onClick={() => setViewingDictItem(r)}
                    >
                      查看
                    </Button>
                    <Button
                      size="small"
                      icon={<EditOutlined />}
                      onClick={() => openEditDictItem(r)}
                    >
                      编辑
                    </Button>
                    <Popconfirm
                      title={`确认删除字典项「${r.item_label}」？`}
                      onConfirm={async () => {
                        if (!token || !activeDictCode) return;
                        try {
                          await adminRequest(
                            `/admin/api/v1/dicts/${encodeURIComponent(activeDictCode)}/items/${encodeURIComponent(r.id)}`,
                            { method: 'DELETE', token },
                          );
                          invalidateDictOptionsCache();
                          await reloadDicts();
                          void message.success('字典项已删除');
                          await loadData();
                        } catch (err) {
                          void message.error(err instanceof Error ? err.message : '删除字典项失败');
                        }
                      }}
                    >
                      <Button size="small" danger>
                        删除
                      </Button>
                    </Popconfirm>
                  </Space>
                ),
              },
            ]}
          />
        </div>
      )}

      {/* 3. 审计日志 (/system/audit-logs) */}
      {subView === 'audit-logs' && (
        <EnterpriseTable<AuditLogDTO>
          rowKey="id"
          headerTitle={t('menu.systemAuditLogs')}
          enableSelection={false}
          data={audits}
          serverTotal={auditsTotal}
          onRefresh={loadData}
          exportFileName="halocanvas_audit_logs"
          filterFields={[
            { name: 'admin_id', label: '操作人', placeholder: '手机号', width: 160 },
            { name: 'action', label: '动作', placeholder: '动作标识', width: 165 },
          ]}
          matchFilter={(row, filters) => {
            if (filters.admin_id && !row.admin_id.includes(filters.admin_id)) return false;
            if (filters.action && !row.action.toLowerCase().includes(filters.action.toLowerCase())) {
              return false;
            }
            return true;
          }}
          columns={[
            { title: 'ID', dataIndex: 'id', width: 80 },
            { title: '操作人', dataIndex: 'admin_id' },
            {
              title: '动作',
              dataIndex: 'action',
              render: (v: string) => <Tag>{v}</Tag>,
            },
            { title: '对象类型', dataIndex: 'target_type' },
            { title: '对象标识', dataIndex: 'target_id' },
            { title: 'IP', dataIndex: 'ip' },
            {
              title: '时间',
              dataIndex: 'created_at',
              width: 176,
              render: (v: string) => <span className="tabular-nums">{formatBeijingDateTime(v)}</span>,
            },
            {
              title: '操作',
              key: 'actions',
              fixed: 'right',
              render: (_, r) => (
                <Button size="small" icon={<EyeOutlined />} onClick={() => setViewingAudit(r)}>
                  查看
                </Button>
              ),
            },
          ]}
        />
      )}

      {/* 4. 系统配置 (/system/settings) — 单行键值对齐，无冗余说明小字，微信/短信/存储由 .env 自动识别 */}
      {subView === 'settings' && (
        <div className="pm-table-card">
          <div style={{ marginBottom: 8 }}>
            <h2 className="pm-block-title">{t('menu.systemSettings')}</h2>
          </div>

          <Form form={settingsForm} component={false}>
            <Tabs
              activeKey={settingsTab}
              onChange={(nextKey) => {
                const next = new URLSearchParams(searchParams);
                next.set('tab', nextKey);
                setSearchParams(next);
              }}
              items={[
                {
                  key: 'access',
                  label: (
                    <Space size={6}>
                      <SettingOutlined />
                      <span>登录与渠道</span>
                    </Space>
                  ),
                  children: (
                    <div className="pm-settings-stack">
                      <div className="pm-settings-group">
                        <SettingRow label="允许新用户注册">
                          <Form.Item name="register_enabled" valuePropName="checked" noStyle>
                            <Switch />
                          </Form.Item>
                        </SettingRow>
                        <SettingRow label="启用官方云端全部渠道">
                          <Form.Item name="official_channel_enabled" valuePropName="checked" noStyle>
                            <Switch />
                          </Form.Item>
                        </SettingRow>
                        <SettingRow label="客户端本地网关端口">
                          <Form.Item name="local_gateway_default_port" noStyle>
                            <InputNumber min={1024} max={65535} style={{ width: 140 }} />
                          </Form.Item>
                        </SettingRow>
                        <SettingRow label="离线授权有效时长">
                          <Form.Item name="offline_license_ttl_hours" noStyle>
                            <InputNumber min={12} max={720} addonAfter="小时" style={{ width: 160 }} />
                          </Form.Item>
                        </SettingRow>
                      </div>

                      <div className="pm-settings-group">
                        <SettingRow label="微信扫码登录（环境变量自动识别）">
                          <span className="pm-settings-env-value">
                            {authEnvStatus?.wechat_login_enabled
                              ? `已自动启用${authEnvStatus.wechat_app_id_masked ? ` (${authEnvStatus.wechat_app_id_masked})` : ''}`
                              : '未配置 WECHAT_WEB_APP_ID，已自动隐藏'}
                          </span>
                        </SettingRow>
                        <SettingRow label="腾讯云短信登录（环境变量自动识别）">
                          <span className="pm-settings-env-value">
                            {authEnvStatus?.sms_env_configured
                              ? '已自动启用'
                              : '未配置 TENCENT_SMS_*，已自动隐藏'}
                          </span>
                        </SettingRow>
                      </div>
                    </div>
                  ),
                },
                {
                  key: 'billing',
                  label: (
                    <Space size={6}>
                      <CrownOutlined />
                      <span>计费与汇率</span>
                    </Space>
                  ),
                  children: (
                    <div className="pm-settings-stack">
                      <div className="pm-settings-group">
                        <SettingRow label="客户端计费展示单位">
                          <Form.Item name="billing_display_mode" noStyle>
                            <Select
                              style={{ width: 200 }}
                              options={[
                                { value: 'credits', label: '积分' },
                                { value: 'cny', label: '人民币 (¥)' },
                              ]}
                            />
                          </Form.Item>
                        </SettingRow>
                        <SettingRow label="积分换算比例">
                          <Form.Item name="credits_per_yuan" noStyle>
                            <InputNumber
                              min={1}
                              max={100000}
                              disabled={watchedDisplayMode === 'cny'}
                              addonBefore="1 元 ="
                              addonAfter="积分"
                              style={{ width: 210 }}
                            />
                          </Form.Item>
                        </SettingRow>
                        <SettingRow label="新用户注册赠送额度">
                          <Form.Item name="new_user_welcome_yuan" noStyle>
                            <InputNumber min={0} max={1000} precision={2} addonBefore="¥" style={{ width: 160 }} />
                          </Form.Item>
                        </SettingRow>
                        <SettingRow label="体验卡附赠额度">
                          <Form.Item name="default_trial_yuan" noStyle>
                            <InputNumber min={0} max={1000} precision={2} addonBefore="¥" style={{ width: 160 }} />
                          </Form.Item>
                        </SettingRow>
                      </div>

                      <div className="pm-settings-group">
                        <SettingRow label="公开模型价格同步源">
                          <Form.Item name="price_source" noStyle>
                            <Select
                              style={{ width: 260 }}
                              options={[
                                { value: 'hybrid', label: '官方刊例 + models.dev + LiteLLM' },
                                { value: 'models_dev', label: 'models.dev 公开库' },
                                { value: 'litellm', label: 'LiteLLM 公开库' },
                                { value: 'custom_newapi', label: '自定义 New API 站点' },
                              ]}
                            />
                          </Form.Item>
                        </SettingRow>
                        {watchedPriceSource === 'custom_newapi' && (
                          <SettingRow label="New API 定价接口地址">
                            <Form.Item name="custom_pricing_url" noStyle>
                              <Input
                                allowClear
                                placeholder="https://your-newapi.com/api/pricing"
                                style={{ width: 380 }}
                              />
                            </Form.Item>
                          </SettingRow>
                        )}
                        <SettingRow label="美元公开价折算汇率">
                          <Form.Item name="usd_to_cny_rate" noStyle>
                            <InputNumber
                              min={1}
                              max={20}
                              step={0.05}
                              precision={2}
                              addonBefore="1 USD = ¥"
                              style={{ width: 200 }}
                            />
                          </Form.Item>
                        </SettingRow>
                      </div>
                    </div>
                  ),
                },
                {
                  key: 'storage',
                  label: (
                    <Space size={6}>
                      <CloudServerOutlined />
                      <span>存储与合规</span>
                    </Space>
                  ),
                  children: (
                    <div className="pm-settings-stack">
                      <div className="pm-settings-group">
                        <SettingRow label="当前云端存储驱动（环境变量自动识别）">
                          <span className="pm-settings-env-value">
                            {storageDriverMode === 'cos'
                              ? '腾讯云对象存储 (COS)'
                              : storageDriverMode === 'oss'
                                ? '阿里云对象存储 (OSS)'
                                : '服务端本地存储 (local)'}
                          </span>
                        </SettingRow>
                        <SettingRow label="画布历史保留时长">
                          <Form.Item name="topology_backup_days" noStyle>
                            <InputNumber min={1} max={365} addonAfter="天" style={{ width: 150 }} />
                          </Form.Item>
                        </SettingRow>
                        <SettingRow label="生成与参考素材缓存时长">
                          <Form.Item name="media_cache_ttl_days" noStyle>
                            <InputNumber min={1} max={90} addonAfter="天" style={{ width: 150 }} />
                          </Form.Item>
                        </SettingRow>
                        <SettingRow label="单画布体积上限">
                          <Form.Item name="max_canvas_snapshot_mb" noStyle>
                            <InputNumber min={1} max={200} addonAfter="MB" style={{ width: 150 }} />
                          </Form.Item>
                        </SettingRow>
                      </div>

                      <div className="pm-settings-group">
                        <SettingRow label="审核拦截零扣费保护">
                          <Form.Item name="moderation_zero_charge" valuePropName="checked" noStyle>
                            <Switch />
                          </Form.Item>
                        </SettingRow>
                        <SettingRow label="免费版导出品牌水印">
                          <Form.Item name="free_tier_brand_watermark" valuePropName="checked" noStyle>
                            <Switch />
                          </Form.Item>
                        </SettingRow>
                        <SettingRow label="合成内容元数据标识">
                          <Form.Item name="aigc_watermark_trace_enabled" valuePropName="checked" noStyle>
                            <Switch />
                          </Form.Item>
                        </SettingRow>
                      </div>
                    </div>
                  ),
                },
                {
                  key: 'links',
                  label: (
                    <Space size={6}>
                      <LinkOutlined />
                      <span>客户端外链</span>
                    </Space>
                  ),
                  children: (
                    <div className="pm-settings-stack">
                      <div className="pm-settings-group">
                        <SettingRow label="客户端插件下载源">
                          <Form.Item name="plugin_registry_url" noStyle>
                            <Input
                              allowClear
                              placeholder="https://.../index.json"
                              style={{ width: 400 }}
                            />
                          </Form.Item>
                        </SettingRow>
                        <SettingRow label="客户端帮助文档地址">
                          <Form.Item name="docs_url" noStyle>
                            <Input
                              allowClear
                              placeholder="https://docs.example.com"
                              style={{ width: 400 }}
                            />
                          </Form.Item>
                        </SettingRow>
                        <SettingRow label="客服支持邮箱">
                          <Form.Item name="support_contact" noStyle>
                            <Input placeholder="support@halocanvas.com" style={{ width: 280 }} />
                          </Form.Item>
                        </SettingRow>
                      </div>
                    </div>
                  ),
                },
              ]}
            />

            <div className="pm-settings-stack">
              <div className="pm-settings-footer">
                <Button
                  type="primary"
                  icon={<SaveOutlined />}
                  loading={savingSettings}
                  onClick={() => void handleSaveSettings()}
                >
                  保存设置
                </Button>
              </div>
            </div>
          </Form>
        </div>
      )}

      {/* Modal: 新建用户 */}
      <Modal
        centered
        width={520}
        title="新建用户"
        okText="创建用户"
        open={createUserOpen}
        onCancel={() => setCreateUserOpen(false)}
        onOk={async () => {
          if (!token) return;
          const vals = await userForm.validateFields();
          try {
            await adminRequest<UserRowDTO>('/admin/api/v1/users', {
              method: 'POST',
              token,
              body: { phone: vals.phone, nickname: vals.nickname, password: vals.password },
            });
            if (vals.role && vals.role !== 'user') {
              await adminRequest(`/admin/api/v1/users/${vals.phone}/role`, {
                method: 'PUT',
                token,
                body: { role: vals.role },
              });
            }
            setCreateUserOpen(false);
            void message.success(`已创建用户 ${vals.phone}`);
            await loadData();
          } catch (err) {
            void message.error(err instanceof Error ? err.message : '创建用户失败');
            throw err;
          }
        }}
      >
        <Form form={userForm} layout="vertical" initialValues={{ password: 'User@2026', role: 'user' }}>
          <Row gutter={12}>
            <Col span={12}>
              <Form.Item
                name="phone"
                label="手机号"
                rules={[{ required: true }, { pattern: /^1\d{10}$/, message: '请输入 11 位手机号' }]}
              >
                <Input placeholder="13900001234" />
              </Form.Item>
            </Col>
            <Col span={12}>
              <Form.Item name="nickname" label="用户昵称" rules={[{ required: true }]}>
                <Input placeholder="用户昵称" />
              </Form.Item>
            </Col>
          </Row>
          <Row gutter={12}>
            <Col span={12}>
              <Form.Item name="password" label="初始密码" rules={[{ required: true, min: 6 }]}>
                <Input.Password />
              </Form.Item>
            </Col>
            <Col span={12}>
              <Form.Item name="role" label="所属角色" rules={[{ required: true }]}>
                <Select
                  options={(roles.length > 0
                    ? roles
                    : [
                        { code: 'user', name: '普通用户' },
                        { code: 'admin', name: '管理员' },
                      ]
                  ).map((r) => ({ value: r.code, label: r.name }))}
                />
              </Form.Item>
            </Col>
          </Row>
        </Form>
      </Modal>

      {/* Modal: 分配角色 */}
      <Modal
        centered
        title={`分配角色 · ${roleAssignTarget?.phone ?? ''}`}
        okText="保存角色"
        open={Boolean(roleAssignTarget)}
        onCancel={() => setRoleAssignTarget(null)}
        onOk={async () => {
          if (!token || !roleAssignTarget) return;
          const vals = await assignRoleForm.validateFields();
          try {
            await adminRequest(`/admin/api/v1/users/${roleAssignTarget.phone}/role`, {
              method: 'PUT',
              token,
              body: { role: vals.role },
            });
            setRoleAssignTarget(null);
            void message.success('角色已更新');
            await loadData();
          } catch (err) {
            void message.error(err instanceof Error ? err.message : '分配角色失败');
            throw err;
          }
        }}
      >
        <Form form={assignRoleForm} layout="vertical">
          <Form.Item name="role" label="角色" rules={[{ required: true }]}>
            <Select
              options={roles.map((r) => ({
                value: r.code,
                label: r.name,
              }))}
            />
          </Form.Item>
        </Form>
      </Modal>

      {/* Modal: 算力余额调账（单钱包不过期） */}
      <Modal
        centered
        title={`算力余额调账 (¥) · ${adjustTargetPhone ?? ''}`}
        okText="确认调账"
        open={Boolean(adjustTargetPhone)}
        onCancel={() => setAdjustTargetPhone(null)}
        onOk={async () => {
          if (!token || !adjustTargetPhone) return;
          const vals = await adjustForm.validateFields();
          try {
            await adminRequest(`/admin/api/v1/users/${adjustTargetPhone}/adjust-credits`, {
              method: 'POST',
              token,
              body: {
                delta_yuan: toFixedDecimalString(vals.deltaYuan, 2),
                remark: vals.remark,
              },
            });
            setAdjustTargetPhone(null);
            adjustForm.resetFields();
            void message.success('账户余额调账已完成');
          } catch (err) {
            void message.error(err instanceof Error ? err.message : '余额调账失败');
            throw err;
          }
        }}
      >
        <Form form={adjustForm} layout="vertical" initialValues={{ deltaYuan: 10, remark: '人工调账' }}>
          <Form.Item
            name="deltaYuan"
            label="变动金额 (¥，正数充值增加 / 负数扣减回收)"
            rules={[{ required: true }]}
          >
            <InputNumber step={1} precision={2} addonBefore="¥" style={{ width: '100%' }} />
          </Form.Item>
          <Form.Item name="remark" label="调账原因备注（计入资金审计账本）" rules={[{ required: true }]}>
            <Input />
          </Form.Item>
        </Form>
      </Modal>

      {/* Modal: 新增/编辑角色 */}
      <Modal
        centered
        width={520}
        title={editingRoleMeta ? `编辑角色 · ${editingRoleMeta.name}` : '新增角色'}
        okText={editingRoleMeta ? '保存角色' : '创建角色'}
        open={roleModalOpen}
        onCancel={() => setRoleModalOpen(false)}
        onOk={async () => {
          if (!token) return;
          const vals = await roleForm.validateFields();
          try {
            await adminRequest<RoleRecordDTO>('/admin/api/v1/roles', {
              method: 'POST',
              token,
              body: {
                code: vals.code,
                name: vals.name,
                description: vals.description,
              },
            });
            setRoleModalOpen(false);
            void message.success('角色已保存');
            await loadData();
          } catch (err) {
            void message.error(err instanceof Error ? err.message : '保存角色失败');
            throw err;
          }
        }}
      >
        <Form form={roleForm} layout="vertical">
          <Row gutter={12}>
            <Col span={10}>
              <Form.Item
                name="code"
                label="角色编码"
                rules={[
                  { required: true },
                  { pattern: /^[a-z][a-z0-9_]{1,31}$/, message: '小写字母开头，仅含字母、数字或下划线' },
                ]}
              >
                <Input disabled={Boolean(editingRoleMeta)} placeholder="content_ops" />
              </Form.Item>
            </Col>
            <Col span={14}>
              <Form.Item name="name" label="角色名称" rules={[{ required: true }]}>
                <Input placeholder="内容运营" />
              </Form.Item>
            </Col>
          </Row>
          <Form.Item name="description" label="角色说明">
            <Input.TextArea rows={2} />
          </Form.Item>
        </Form>
      </Modal>

      {/* Modal: 角色权限树（编辑统一使用弹窗） */}
      <Modal
        centered
        width={560}
        title={permModalRole ? `权限配置 · ${permModalRole.name}` : '权限配置'}
        open={Boolean(permModalRole)}
        onCancel={() => setPermModalRole(null)}
        confirmLoading={savingPerms}
        okText="保存权限"
        onOk={async () => {
          if (!token || !permModalRole) return;
          setSavingPerms(true);
          try {
            const leafOnly = checkedPermKeys.filter((k) => ALL_LEAF_PERM_CODES.has(k));
            await adminRequest<RoleRecordDTO>(
              `/admin/api/v1/roles/${permModalRole.code}/permissions`,
              {
                method: 'PUT',
                token,
                body: { permissions: leafOnly },
              },
            );
            if (permModalRole.code === currentRole) {
              await refreshProfile();
            }
            void message.success('权限配置已保存');
            setPermModalRole(null);
            await loadData();
          } catch (err) {
            void message.error(err instanceof Error ? err.message : '保存权限配置失败');
            throw err;
          } finally {
            setSavingPerms(false);
          }
        }}
      >
        <Flex align="center" justify="space-between" style={{ marginBottom: 10 }}>
          <span style={{ fontSize: 13, opacity: 0.72 }}>勾选该角色可访问的后台菜单与接口操作点</span>
          <Space size={8}>
            <Button size="small" onClick={() => setCheckedPermKeys(Array.from(ALL_LEAF_PERM_CODES))}>
              全选
            </Button>
            <Button size="small" onClick={() => setCheckedPermKeys(['client:workspace'])}>
              仅客户端
            </Button>
          </Space>
        </Flex>
        {permModalRole?.code === 'admin' && (
          <Alert
            type="warning"
            showIcon
            style={{ marginBottom: 10, paddingBlock: 6 }}
            message="内置管理员的核心系统管理权限已锁定防误删"
          />
        )}
        <div style={{ maxHeight: 420, overflowY: 'auto', paddingRight: 4 }}>
          <Tree
            className="pm-perm-tree"
            checkable
            defaultExpandAll
            selectable={false}
            checkedKeys={checkedPermKeys}
            treeData={permTreeNodes}
            onCheck={(checked) => {
              const keys = (Array.isArray(checked) ? checked : checked.checked) as Key[];
              setCheckedPermKeys(keys.map(String));
            }}
          />
        </div>
      </Modal>

      {/* Modal: 新增/编辑字典分类 */}
      <Modal
        centered
        width={540}
        title={editingDictType ? `编辑字典分类 · ${editingDictType.name}` : '新增字典分类'}
        okText={editingDictType ? '保存分类' : '创建分类'}
        open={dictTypeModalOpen}
        onCancel={() => {
          setDictTypeModalOpen(false);
          setEditingDictType(null);
        }}
        onOk={async () => {
          if (!token) return;
          const vals = await dictTypeForm.validateFields();
          try {
            await adminRequest<DictTypeDTO>('/admin/api/v1/dicts', {
              method: 'POST',
              token,
              body: {
                code: String(vals.code).trim(),
                name: String(vals.name).trim(),
                description: String(vals.description ?? '').trim(),
                sort_order: Number(vals.sort_order ?? 1),
                is_active: vals.is_active !== false,
              },
            });
            setDictTypeModalOpen(false);
            setEditingDictType(null);
            invalidateDictOptionsCache();
            await reloadDicts();
            void message.success(editingDictType ? '字典分类已更新' : '字典分类已创建');
            await loadData();
          } catch (err) {
            void message.error(err instanceof Error ? err.message : '保存字典分类失败');
            throw err;
          }
        }}
      >
        <Form form={dictTypeForm} layout="vertical">
          <Row gutter={12}>
            <Col span={12}>
              <Form.Item
                name="code"
                label="分类编码 (code)"
                rules={[
                  { required: true },
                  {
                    pattern: /^[a-z][a-z0-9_]{1,47}$/,
                    message: '小写字母开头，仅含小写字母、数字或下划线',
                  },
                ]}
              >
                <Input
                  disabled={Boolean(editingDictType)}
                  placeholder="例如：prompt_source_category"
                />
              </Form.Item>
            </Col>
            <Col span={12}>
              <Form.Item name="name" label="分类名称" rules={[{ required: true }]}>
                <Input placeholder="例如：外部词库渠道分类" />
              </Form.Item>
            </Col>
          </Row>
          <Row gutter={12}>
            <Col span={12}>
              <Form.Item name="sort_order" label="显示排序">
                <InputNumber min={1} max={999} style={{ width: '100%' }} />
              </Form.Item>
            </Col>
            <Col span={12}>
              <Form.Item name="is_active" label="启用状态" valuePropName="checked">
                <Switch checkedChildren="启用" unCheckedChildren="停用" />
              </Form.Item>
            </Col>
          </Row>
          <Form.Item name="description" label="用途说明">
            <Input.TextArea rows={2} placeholder="说明该字典在哪些表单或列表中引用" />
          </Form.Item>
        </Form>
      </Modal>

      {/* Modal: 新增/编辑字典项 */}
      <Modal
        centered
        width={540}
        title={
          editingDictItem
            ? `编辑字典项 · ${editingDictItem.item_label}`
            : `新增字典项 · ${selectedDictType?.name ?? activeDictCode}`
        }
        okText={editingDictItem ? '保存字典项' : '添加字典项'}
        open={dictItemModalOpen}
        onCancel={() => {
          setDictItemModalOpen(false);
          setEditingDictItem(null);
        }}
        onOk={async () => {
          if (!token || !activeDictCode) return;
          const vals = await dictItemForm.validateFields();
          try {
            await adminRequest<DictItemDTO>(
              `/admin/api/v1/dicts/${encodeURIComponent(activeDictCode)}/items`,
              {
                method: 'POST',
                token,
                body: {
                  id: editingDictItem?.id ?? '',
                  dict_code: activeDictCode,
                  item_value: String(vals.item_value).trim(),
                  item_label: String(vals.item_label).trim(),
                  tag_color: vals.tag_color || 'blue',
                  sort_order: Number(vals.sort_order ?? 1),
                  is_active: vals.is_active !== false,
                  remark: String(vals.remark ?? '').trim(),
                },
              },
            );
            setDictItemModalOpen(false);
            setEditingDictItem(null);
            invalidateDictOptionsCache();
            await reloadDicts();
            void message.success(editingDictItem ? '字典项已更新' : '字典项已添加');
            await loadData();
          } catch (err) {
            void message.error(err instanceof Error ? err.message : '保存字典项失败');
            throw err;
          }
        }}
      >
        <Form form={dictItemForm} layout="vertical">
          <Row gutter={12}>
            <Col span={12}>
              <Form.Item
                name="item_value"
                label="字典值 (Value)"
                rules={[{ required: true }]}
              >
                <Input placeholder="例如：社区精选 或 1080p" />
              </Form.Item>
            </Col>
            <Col span={12}>
              <Form.Item
                name="item_label"
                label="展示名称 (Label)"
                rules={[{ required: true }]}
              >
                <Input placeholder="例如：社区精选 或 1080p 全高清" />
              </Form.Item>
            </Col>
          </Row>
          <Row gutter={12}>
            <Col span={12}>
              <Form.Item name="tag_color" label="标签配色">
                <Select
                  options={DICT_TAG_COLORS.map((c) => ({
                    value: c.value,
                    label: (
                      <Space size={6}>
                        <Tag color={c.value} style={{ margin: 0 }}>
                          示例
                        </Tag>
                        <span>{c.label}</span>
                      </Space>
                    ),
                  }))}
                />
              </Form.Item>
            </Col>
            <Col span={6}>
              <Form.Item name="sort_order" label="排序权重">
                <InputNumber min={1} max={999} style={{ width: '100%' }} />
              </Form.Item>
            </Col>
            <Col span={6}>
              <Form.Item name="is_active" label="启用状态" valuePropName="checked">
                <Switch checkedChildren="启用" unCheckedChildren="停用" />
              </Form.Item>
            </Col>
          </Row>
          <Form.Item name="remark" label="备注说明（选填）">
            <Input placeholder="补充适用场景或说明" />
          </Form.Item>
        </Form>
      </Modal>

      {/* DetailDrawers: 查看统一使用右侧抽屉 */}
      <DetailDrawer
        open={Boolean(viewingUser)}
        title={`用户详情 · ${viewingUser?.phone ?? ''}`}
        onClose={() => setViewingUser(null)}
        editLabel="分配角色"
        onEdit={
          viewingUser
            ? () => {
                setRoleAssignTarget(viewingUser);
                assignRoleForm.setFieldsValue({ role: viewingUser.role || 'user' });
              }
            : undefined
        }
        sections={
          viewingUser
            ? [
                {
                  key: 'user',
                  title: '账户与鉴权信息',
                  items: [
                    { key: 'phone', label: '手机号码', children: <strong>{viewingUser.phone}</strong> },
                    { key: 'nickname', label: '用户昵称', children: viewingUser.nickname },
                    {
                      key: 'role',
                      label: '所属角色',
                      children: (
                        <Tag color={viewingUser.role === 'admin' ? 'warning' : 'default'}>
                          {viewingUser.role === 'admin'
                            ? '管理员 (admin)'
                            : viewingUser.role === 'user'
                              ? '普通用户 (user)'
                              : viewingUser.role}
                        </Tag>
                      ),
                    },
                    {
                      key: 'wechat',
                      label: '微信扫码绑定',
                      children: (
                        <Badge
                          status={viewingUser.wechat_bound ? 'success' : 'default'}
                          text={viewingUser.wechat_bound ? '已绑定微信 OpenID' : '未绑定'}
                        />
                      ),
                    },
                    {
                      key: 'status',
                      label: '账户状态',
                      children: (
                        <Badge
                          status={viewingUser.status === 'active' ? 'success' : 'error'}
                          text={viewingUser.status === 'active' ? '正常' : viewingUser.status}
                        />
                      ),
                    },
                    ...(viewingUser.created_at
                      ? [
                          {
                            key: 'created',
                            label: '注册时间',
                            children: formatBeijingDateTime(viewingUser.created_at),
                          },
                        ]
                      : []),
                  ],
                },
              ]
            : []
        }
      />

      <DetailDrawer
        open={Boolean(viewingRole)}
        title={`角色详情 · ${viewingRole?.name ?? ''}`}
        width={600}
        onClose={() => setViewingRole(null)}
        editLabel="编辑角色"
        onEdit={
          viewingRole
            ? () => {
                setEditingRoleMeta(viewingRole);
                roleForm.setFieldsValue({
                  code: viewingRole.code,
                  name: viewingRole.name,
                  description: viewingRole.description,
                });
                setRoleModalOpen(true);
              }
            : undefined
        }
        sections={
          viewingRole
            ? [
                {
                  key: 'role',
                  title: '角色定义',
                  column: 2,
                  items: [
                    { key: 'code', label: '角色编码', children: <code>{viewingRole.code}</code> },
                    {
                      key: 'name',
                      label: '角色名称',
                      children: (
                        <Space size={6}>
                          <strong>{viewingRole.name}</strong>
                          {viewingRole.is_builtin && <Tag>内置</Tag>}
                        </Space>
                      ),
                    },
                    { key: 'users', label: '关联账号数', children: `${viewingRole.user_count} 人` },
                    {
                      key: 'perm_cnt',
                      label: '授权节点数',
                      children: `${viewingRole.permissions?.length ?? 0} 项`,
                    },
                    {
                      key: 'desc',
                      label: '角色说明',
                      span: 2,
                      children: viewingRole.description || '-',
                    },
                  ],
                },
              ]
            : []
        }
      >
        {viewingRole && (
          <div>
            <Flex align="center" justify="space-between" style={{ marginBottom: 8 }}>
              <span style={{ fontWeight: 600 }}>已授权 Casbin 权限节点清单</span>
              <Button
                size="small"
                icon={<LockOutlined />}
                onClick={() => {
                  const target = viewingRole;
                  setViewingRole(null);
                  setPermModalRole(target);
                  setCheckedPermKeys(target.permissions ?? []);
                }}
              >
                打开权限配置弹窗
              </Button>
            </Flex>
            <Flex wrap gap={6}>
              {(viewingRole.permissions ?? []).map((p) => (
                <Tag key={p}>
                  <code>{p}</code>
                </Tag>
              ))}
            </Flex>
          </div>
        )}
      </DetailDrawer>

      <DetailDrawer
        open={Boolean(viewingAudit)}
        title={`审计日志详情 · #${viewingAudit?.id ?? ''}`}
        onClose={() => setViewingAudit(null)}
        sections={
          viewingAudit
            ? [
                {
                  key: 'audit',
                  title: '审计事件元数据',
                  items: [
                    { key: 'id', label: '日志 ID', children: `#${viewingAudit.id}` },
                    { key: 'admin', label: '操作管理员', children: viewingAudit.admin_id },
                    { key: 'action', label: '操作动作', children: <Tag>{viewingAudit.action}</Tag> },
                    { key: 'type', label: '目标对象类型', children: viewingAudit.target_type },
                    { key: 'target', label: '目标对象标识', children: <code>{viewingAudit.target_id}</code> },
                    { key: 'ip', label: '客户端 IP', children: viewingAudit.ip },
                    {
                      key: 'time',
                      label: '操作时间',
                      children: formatBeijingDateTime(viewingAudit.created_at),
                    },
                  ],
                },
              ]
            : []
        }
      >
        {viewingAudit?.detail && Object.keys(viewingAudit.detail).length > 0 && (
          <div>
            <div style={{ fontWeight: 600, marginBottom: 8 }}>变更载荷详情 (JSON)</div>
            <pre
              style={{
                margin: 0,
                padding: 12,
                borderRadius: 8,
                fontSize: 12,
                overflow: 'auto',
                background: 'var(--ant-color-fill-quaternary)',
              }}
            >
              {JSON.stringify(viewingAudit.detail, null, 2)}
            </pre>
          </div>
        )}
      </DetailDrawer>

      <DetailDrawer
        open={Boolean(viewingDictType)}
        title={`字典分类详情 · ${viewingDictType?.name ?? ''}`}
        onClose={() => setViewingDictType(null)}
        onEdit={viewingDictType ? () => openEditDictType(viewingDictType) : undefined}
        sections={
          viewingDictType
            ? [
                {
                  key: 'dict_type',
                  title: '字典分类属性',
                  items: [
                    { key: 'code', label: '分类编码', children: <code>{viewingDictType.code}</code> },
                    { key: 'name', label: '分类名称', children: <strong>{viewingDictType.name}</strong> },
                    {
                      key: 'builtin',
                      label: '来源属性',
                      children: viewingDictType.is_builtin ? <Tag color="blue">系统内置</Tag> : <Tag>自定义扩展</Tag>,
                    },
                    { key: 'count', label: '包含字典项', children: `${viewingDictType.item_count} 项` },
                    { key: 'sort', label: '显示排序', children: viewingDictType.sort_order },
                    {
                      key: 'active',
                      label: '启用状态',
                      children: (
                        <Badge
                          status={viewingDictType.is_active !== false ? 'success' : 'default'}
                          text={viewingDictType.is_active !== false ? '启用中' : '已停用'}
                        />
                      ),
                    },
                    {
                      key: 'desc',
                      label: '用途说明',
                      children: viewingDictType.description || '-',
                    },
                  ],
                },
              ]
            : []
        }
      >
        {viewingDictType && (
          <Button
            type="primary"
            ghost
            block
            icon={<UnorderedListOutlined />}
            onClick={() => {
              const code = viewingDictType.code;
              setViewingDictType(null);
              enterDictDetail(code);
            }}
          >
            {`查看「${viewingDictType.name}」字典数据列表 (${viewingDictType.item_count ?? 0} 项)`}
          </Button>
        )}
      </DetailDrawer>

      <DetailDrawer
        open={Boolean(viewingDictItem)}
        title={`字典项详情 · ${viewingDictItem?.item_label ?? ''}`}
        onClose={() => setViewingDictItem(null)}
        onEdit={viewingDictItem ? () => openEditDictItem(viewingDictItem) : undefined}
        sections={
          viewingDictItem
            ? [
                {
                  key: 'dict_item',
                  title: '字典项配置',
                  items: [
                    { key: 'dict', label: '所属字典编码', children: <code>{viewingDictItem.dict_code}</code> },
                    { key: 'val', label: '存储值 (Value)', children: <code>{viewingDictItem.item_value}</code> },
                    {
                      key: 'label',
                      label: '展示预览 (Label)',
                      children: (
                        <Tag color={viewingDictItem.tag_color || 'default'}>
                          {viewingDictItem.item_label}
                        </Tag>
                      ),
                    },
                    { key: 'color', label: '标签配色', children: viewingDictItem.tag_color || 'default' },
                    { key: 'sort', label: '排序权重', children: viewingDictItem.sort_order },
                    {
                      key: 'active',
                      label: '启用状态',
                      children: (
                        <Badge
                          status={viewingDictItem.is_active !== false ? 'success' : 'default'}
                          text={viewingDictItem.is_active !== false ? '启用中' : '已停用'}
                        />
                      ),
                    },
                    { key: 'remark', label: '备注说明', children: viewingDictItem.remark || '-' },
                  ],
                },
              ]
            : []
        }
      />
    </div>
  );
}
