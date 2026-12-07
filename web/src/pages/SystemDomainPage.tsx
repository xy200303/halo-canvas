import { Button, Card, Form, Input, InputNumber, Modal, Select, Space, Switch, Table, Tag, message } from 'antd';
import { useEffect, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { useLocation } from 'react-router-dom';
import { adminRequest, type PagePayload } from '../api/client';
import { useUrlTableState } from '../hooks/useUrlTableState';
import { useAdminStore } from '../stores/useAdminStore';

interface UserRowDTO {
  phone: string;
  nickname: string;
  wechat_bound?: boolean;
  status: string;
  created_at?: string;
}

interface AdminRowDTO {
  phone: string;
  name: string;
  role: string;
  is_active: boolean;
}

interface AuditLogDTO {
  id: number;
  admin_id: string;
  action: string;
  target_type: string;
  target_id: string;
  ip: string;
  created_at: string;
}

interface AuthSettingsDTO {
  register_enabled: boolean;
  sms_login_enabled: boolean;
  sms_env_configured: boolean;
  wechat_login_enabled: boolean;
  wechat_web_configured: boolean;
  wechat_app_id_masked: string;
  wechat_app_configured: boolean;
  wechat_redirect_uri: string;
}

export function SystemDomainPage() {
  const { t } = useTranslation();
  const location = useLocation();
  const token = useAdminStore((s) => s.token);
  const { page, pageSize, updateQuery } = useUrlTableState(20);
  const subView = location.pathname.split('/')[2] || 'users';

  const [users, setUsers] = useState<UserRowDTO[]>([
    { phone: '13800138000', nickname: '默认创作者', wechat_bound: true, status: 'active' },
  ]);
  const [admins, setAdmins] = useState<AdminRowDTO[]>([
    { phone: '13800000000', name: '系统管理员', role: 'super_admin', is_active: true },
  ]);
  const [audits, setAudits] = useState<AuditLogDTO[]>([]);
  const [settings, setSettings] = useState<AuthSettingsDTO>({
    register_enabled: true,
    sms_login_enabled: false,
    sms_env_configured: false,
    wechat_login_enabled: true,
    wechat_web_configured: false,
    wechat_app_id_masked: '',
    wechat_app_configured: false,
    wechat_redirect_uri: '',
  });

  const [createOpen, setCreateOpen] = useState(false);
  const [adjustTargetPhone, setAdjustTargetPhone] = useState<string | null>(null);
  const [createForm] = Form.useForm();
  const [adjustForm] = Form.useForm();

  useEffect(() => {
    if (!token) return;
    const ac = new AbortController();
    const qs = `?page=${page}&page_size=${pageSize}`;
    if (subView === 'users') {
      void adminRequest<PagePayload<UserRowDTO>>(`/admin/api/v1/users${qs}`, { token, signal: ac.signal })
        .then((res) => setUsers(res.list))
        .catch(() => {});
    } else if (subView === 'roles') {
      void adminRequest<PagePayload<AdminRowDTO>>(`/admin/api/v1/admins${qs}`, { token, signal: ac.signal })
        .then((res) => setAdmins(res.list))
        .catch(() => {});
    } else if (subView === 'audit-logs') {
      void adminRequest<PagePayload<AuditLogDTO>>(`/admin/api/v1/audit-logs${qs}`, { token, signal: ac.signal })
        .then((res) => setAudits(res.list))
        .catch(() => {});
    } else if (subView === 'settings') {
      void adminRequest<AuthSettingsDTO>('/admin/api/v1/auth/settings', { token, signal: ac.signal })
        .then((res) => setSettings(res))
        .catch(() => {});
    }
    return () => ac.abort();
  }, [token, subView, page, pageSize]);

  const updateSetting = async (patch: Partial<AuthSettingsDTO>) => {
    const next = { ...settings, ...patch };
    setSettings(next);
    if (token) {
      const saved = await adminRequest<AuthSettingsDTO>('/admin/api/v1/auth/settings', {
        method: 'PUT',
        token,
        body: patch,
      });
      setSettings(saved);
    }
    void message.success('系统认证配置已更新');
  };

  return (
    <div className="halo-admin-page">
      {subView === 'users' ? (
        <Card
          title={`${t('menu.system')} · ${t('menu.systemUsers')}（手机号全局主键）`}
          extra={
            <Button type="primary" onClick={() => setCreateOpen(true)}>
              初始化 / 新建用户账号
            </Button>
          }
        >
          <Table
            rowKey="phone"
            dataSource={users}
            scroll={{ x: 'max-content' }}
            pagination={{ current: page, pageSize, total: users.length, onChange: (p, ps) => updateQuery({ page: p, pageSize: ps }) }}
            columns={[
              { title: '手机号（主键 PK）', dataIndex: 'phone' },
              { title: '昵称 / 姓名', dataIndex: 'nickname' },
              {
                title: '微信绑定',
                dataIndex: 'wechat_bound',
                render: (v?: boolean) => <Tag color={v ? 'green' : 'default'}>{v ? '已绑定 UnionID' : '未绑定'}</Tag>,
              },
              { title: '状态', dataIndex: 'status', render: (v: string) => <Tag color={v === 'active' ? 'green' : 'red'}>{v}</Tag> },
              {
                title: '账号治理',
                render: (_, r) => (
                  <Space>
                    <Button size="small" onClick={() => setAdjustTargetPhone(r.phone)}>
                      积分调账
                    </Button>
                    <Button
                      size="small"
                      onClick={async () => {
                        if (token) {
                          await adminRequest(`/admin/api/v1/users/${r.phone}/reset-password`, {
                            method: 'POST',
                            token,
                            body: {},
                          });
                        }
                        void message.success(`已将手机号 ${r.phone} 密码重置为默认初始密码`);
                      }}
                    >
                      重置密码
                    </Button>
                  </Space>
                ),
              },
            ]}
          />
        </Card>
      ) : null}

      {subView === 'roles' ? (
        <Card
          title={`${t('menu.system')} · ${t('menu.systemRoles')}（管理员手机号主键与 RBAC 权限）`}
          extra={
            <Button type="primary" onClick={() => setCreateOpen(true)}>
              初始化 / 新建管理员
            </Button>
          }
        >
          <Table
            rowKey="phone"
            dataSource={admins}
            pagination={{ current: page, pageSize, total: admins.length, onChange: (p, ps) => updateQuery({ page: p, pageSize: ps }) }}
            columns={[
              { title: '管理员手机号（PK）', dataIndex: 'phone' },
              { title: '姓名', dataIndex: 'name' },
              {
                title: 'RBAC 角色',
                dataIndex: 'role',
                render: (r: string) => <Tag color={r === 'super_admin' ? 'red' : r === 'finance' ? 'gold' : 'blue'}>{r}</Tag>,
              },
              { title: '状态', dataIndex: 'is_active', render: (v: boolean) => <Tag color={v ? 'green' : 'default'}>{v ? '启用' : '停用'}</Tag> },
            ]}
          />
        </Card>
      ) : null}

      {subView === 'audit-logs' ? (
        <Card title={`${t('menu.system')} · ${t('menu.systemAuditLogs')}`}>
          <Table
            rowKey="id"
            dataSource={audits}
            pagination={{ current: page, pageSize, total: audits.length, onChange: (p, ps) => updateQuery({ page: p, pageSize: ps }) }}
            columns={[
              { title: 'ID', dataIndex: 'id' },
              { title: '操作管理员手机号', dataIndex: 'admin_id' },
              { title: '动作', dataIndex: 'action', render: (v: string) => <Tag color="geekblue">{v}</Tag> },
              { title: '对象类型', dataIndex: 'target_type' },
              { title: '对象标识', dataIndex: 'target_id' },
              { title: '来源 IP', dataIndex: 'ip' },
            ]}
          />
        </Card>
      ) : null}

      {subView === 'settings' ? (
        <Card title={`${t('menu.system')} · ${t('menu.systemSettings')}（短信 / 微信登录 / COS & OSS 存储）`}>
          <Space direction="vertical" size={16} style={{ width: '100%' }}>
            <div>
              手机号自助注册开关：
              <Switch
                checked={settings.register_enabled}
                onChange={(v) => void updateSetting({ register_enabled: v })}
              />
            </div>
            <div>
              腾讯云短信验证码登录（Fail-Closed 六要素状态：
              <Tag color={settings.sms_env_configured ? 'green' : 'orange'}>
                {settings.sms_env_configured ? '环境变量已就绪' : '待配置 TENCENT_SMS_*'}
              </Tag>
              ）：
              <Switch
                checked={settings.sms_login_enabled}
                onChange={(v) => void updateSetting({ sms_login_enabled: v })}
              />
            </div>
            <div>
              微信开放平台扫码 / App 授权登录（网站应用：
              <Tag color={settings.wechat_web_configured ? 'green' : 'orange'}>
                {settings.wechat_web_configured ? settings.wechat_app_id_masked : '待配置 WECHAT_WEB_*'}
              </Tag>
              ）：
              <Switch
                checked={settings.wechat_login_enabled}
                onChange={(v) => void updateSetting({ wechat_login_enabled: v })}
              />
            </div>
            <div>
              多云对象存储支持：<Tag color="blue">UPLOAD_MODE = local | cos (腾讯云 COS) | oss (阿里云 OSS)</Tag>
            </div>
          </Space>
        </Card>
      ) : null}

      <Modal
        title={subView === 'roles' ? '初始化 / 新建管理员账号（手机号主键）' : '初始化 / 新建用户账号（手机号主键）'}
        open={createOpen}
        onCancel={() => setCreateOpen(false)}
        onOk={async () => {
          const vals = await createForm.validateFields();
          if (subView === 'roles') {
            if (token) {
              const created = await adminRequest<AdminRowDTO>('/admin/api/v1/admins', {
                method: 'POST',
                token,
                body: { phone: vals.phone, name: vals.name, password: vals.password, role: vals.role },
              });
              setAdmins((prev) => [created, ...prev]);
            } else {
              setAdmins((prev) => [{ phone: vals.phone, name: vals.name, role: vals.role, is_active: true }, ...prev]);
            }
          } else {
            if (token) {
              const created = await adminRequest<UserRowDTO>('/admin/api/v1/users', {
                method: 'POST',
                token,
                body: { phone: vals.phone, nickname: vals.name, password: vals.password },
              });
              setUsers((prev) => [created, ...prev]);
            } else {
              setUsers((prev) => [{ phone: vals.phone, nickname: vals.name, status: 'active' }, ...prev]);
            }
          }
          setCreateOpen(false);
          createForm.resetFields();
          void message.success(`已创建手机号主键账号：${vals.phone}`);
        }}
      >
        <Form form={createForm} layout="vertical" initialValues={{ role: 'operator', password: 'User@2026' }}>
          <Form.Item
            name="phone"
            label="11 位手机号（唯一主键 PK）"
            rules={[{ required: true }, { pattern: /^1\d{10}$/, message: '请输入有效的 11 位手机号' }]}
          >
            <Input placeholder="13900001234" />
          </Form.Item>
          <Form.Item name="name" label="姓名 / 昵称" rules={[{ required: true }]}>
            <Input />
          </Form.Item>
          {subView === 'roles' ? (
            <Form.Item name="role" label="RBAC 角色" rules={[{ required: true }]}>
              <Select
                options={[
                  { value: 'operator', label: '内容与模型运营 (operator)' },
                  { value: 'finance', label: '财务计费专员 (finance)' },
                  { value: 'super_admin', label: '超级管理员 (super_admin)' },
                ]}
              />
            </Form.Item>
          ) : null}
          <Form.Item name="password" label="初始登录密码" rules={[{ required: true, min: 6 }]}>
            <Input.Password />
          </Form.Item>
        </Form>
      </Modal>

      <Modal
        title={`人工积分调账 · 手机号 ${adjustTargetPhone ?? ''}`}
        open={Boolean(adjustTargetPhone)}
        onCancel={() => setAdjustTargetPhone(null)}
        onOk={async () => {
          const vals = await adjustForm.validateFields();
          if (token && adjustTargetPhone) {
            await adminRequest(`/admin/api/v1/users/${adjustTargetPhone}/adjust-credits`, {
              method: 'POST',
              token,
              body: { bucket: vals.bucket, delta: Number(vals.delta), remark: vals.remark },
            });
          }
          setAdjustTargetPhone(null);
          adjustForm.resetFields();
          void message.success('积分调账已写入不可变账本与操作审计日志');
        }}
      >
        <Form form={adjustForm} layout="vertical" initialValues={{ bucket: 'topup', delta: 500, remark: '客服补偿积分' }}>
          <Form.Item name="bucket" label="目标积分桶" rules={[{ required: true }]}>
            <Select options={[{ value: 'topup', label: '永久充值积分桶 (topup)' }, { value: 'grant', label: '30天周期赠送桶 (grant)' }]} />
          </Form.Item>
          <Form.Item name="delta" label="增减积分数（负数代表扣减）" rules={[{ required: true }]}>
            <InputNumber style={{ width: '100%' }} />
          </Form.Item>
          <Form.Item name="remark" label="审计备注（必填）" rules={[{ required: true }]}>
            <Input />
          </Form.Item>
        </Form>
      </Modal>
    </div>
  );
}
