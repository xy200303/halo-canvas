import { Button, Card, Form, Input, Modal, Select, Space, Switch, Table, Tag, message } from 'antd';
import { useEffect, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { useLocation } from 'react-router-dom';
import { adminRequest, type PagePayload } from '../api/client';
import { useUrlTableState } from '../hooks/useUrlTableState';
import { useAdminStore } from '../stores/useAdminStore';

interface PromptDTO {
  id: string;
  category: string;
  title: string;
  prompt: string;
  media_type: string;
  is_published: boolean;
}

interface ModerationDTO {
  id: string;
  user_id: string;
  content: string;
  decision: string;
  reason: string;
}

interface AnnouncementDTO {
  id: string;
  title: string;
  content: string;
  is_active: boolean;
}

interface ReleaseDTO {
  id: string;
  platform: string;
  version: string;
  min_version: string;
  download_url: string;
  is_mandatory: boolean;
}

export function ContentDomainPage() {
  const { t } = useTranslation();
  const location = useLocation();
  const token = useAdminStore((s) => s.token);
  const { page, pageSize, updateQuery } = useUrlTableState(20);
  const subView = location.pathname.split('/')[2] || 'prompts';

  const [prompts, setPrompts] = useState<PromptDTO[]>([
    { id: 'tpl_1', category: 'cinematic', title: '电影级赛博雨夜推镜', prompt: '35mm anamorphic lens, dolly-in shot, neon rain reflections', media_type: 'video', is_published: true },
    { id: 'tpl_2', category: 'commercial', title: '高级香水微距流体光影', prompt: 'Macro studio product shot, crystal glass perfume bottle', media_type: 'image', is_published: true },
  ]);
  const [moderations, setModerations] = useState<ModerationDTO[]>([]);
  const [announcements, setAnnouncements] = useState<AnnouncementDTO[]>([
    { id: 'ann_1', title: '哈喽画布 V1.0 正式上线：永久权益早鸟限量开启', content: '支持官方云端模型与本地 0 积分 BYOK 流量池双轨创作。', is_active: true },
  ]);
  const [releases, setReleases] = useState<ReleaseDTO[]>([
    { id: 'rel_1', platform: 'win32', version: '1.0.0', min_version: '1.0.0', download_url: 'https://releases.halocanvas.com/win32/HaloCanvas-Setup-1.0.0.exe', is_mandatory: false },
  ]);

  const [modalOpen, setModalOpen] = useState(false);
  const [form] = Form.useForm();

  useEffect(() => {
    if (!token) return;
    const ac = new AbortController();
    const qs = `?page=${page}&page_size=${pageSize}`;
    if (subView === 'prompts') {
      void adminRequest<PagePayload<PromptDTO>>(`/admin/api/v1/prompts${qs}`, { token, signal: ac.signal })
        .then((res) => setPrompts(res.list))
        .catch(() => {});
    } else if (subView === 'moderation') {
      void adminRequest<PagePayload<ModerationDTO>>(`/admin/api/v1/moderation${qs}`, { token, signal: ac.signal })
        .then((res) => setModerations(res.list))
        .catch(() => {});
    } else if (subView === 'announcements') {
      void adminRequest<PagePayload<AnnouncementDTO>>(`/admin/api/v1/announcements${qs}`, { token, signal: ac.signal })
        .then((res) => setAnnouncements(res.list))
        .catch(() => {});
    } else if (subView === 'releases') {
      void adminRequest<PagePayload<ReleaseDTO>>(`/admin/api/v1/releases${qs}`, { token, signal: ac.signal })
        .then((res) => setReleases(res.list))
        .catch(() => {});
    }
    return () => ac.abort();
  }, [token, subView, page, pageSize]);

  return (
    <div className="halo-admin-page">
      {subView === 'prompts' ? (
        <Card
          title={`${t('menu.content')} · ${t('menu.contentPrompts')}`}
          extra={
            <Button type="primary" onClick={() => setModalOpen(true)}>
              发布精选提示词模板
            </Button>
          }
        >
          <Table
            rowKey="id"
            dataSource={prompts}
            pagination={{ current: page, pageSize, total: prompts.length, onChange: (p, ps) => updateQuery({ page: p, pageSize: ps }) }}
            columns={[
              { title: '分类', dataIndex: 'category' },
              { title: '标题', dataIndex: 'title' },
              { title: '模态', dataIndex: 'media_type', render: (v: string) => <Tag color="purple">{v}</Tag> },
              { title: '提示词正文', dataIndex: 'prompt', ellipsis: true },
              { title: '状态', dataIndex: 'is_published', render: (v: boolean) => <Tag color={v ? 'green' : 'default'}>{v ? '已上架' : '草稿'}</Tag> },
            ]}
          />
        </Card>
      ) : null}

      {subView === 'moderation' ? (
        <Card title={`${t('menu.content')} · ${t('menu.contentModeration')}（拦截零扣费保护）`}>
          <Table
            rowKey="id"
            dataSource={moderations}
            pagination={{ current: page, pageSize, total: moderations.length, onChange: (p, ps) => updateQuery({ page: p, pageSize: ps }) }}
            columns={[
              { title: '用户手机号（PK）', dataIndex: 'user_id' },
              { title: '触发内容', dataIndex: 'content', ellipsis: true },
              { title: '命中规则', dataIndex: 'reason' },
              { title: '处置结论', dataIndex: 'decision', render: (v: string) => <Tag color={v === 'blocked' ? 'red' : 'green'}>{v}</Tag> },
              {
                title: '人工复核',
                render: (_, r) => (
                  <Space>
                    <Button
                      size="small"
                      onClick={async () => {
                        if (token) {
                          await adminRequest(`/admin/api/v1/moderation/${r.id}/review`, {
                            method: 'POST',
                            token,
                            body: { decision: 'approved_override' },
                          });
                        }
                        setModerations((prev) => prev.map((m) => (m.id === r.id ? { ...m, decision: 'approved_override' } : m)));
                        void message.success('已人工复核标记误判');
                      }}
                    >
                      标记误判放行
                    </Button>
                  </Space>
                ),
              },
            ]}
          />
        </Card>
      ) : null}

      {subView === 'announcements' ? (
        <Card
          title={`${t('menu.content')} · ${t('menu.contentAnnouncements')}`}
          extra={
            <Button type="primary" onClick={() => setModalOpen(true)}>
              发布双语系统公告
            </Button>
          }
        >
          <Table
            rowKey="id"
            dataSource={announcements}
            pagination={{ current: page, pageSize, total: announcements.length, onChange: (p, ps) => updateQuery({ page: p, pageSize: ps }) }}
            columns={[
              { title: '公告标题', dataIndex: 'title' },
              { title: '公告正文', dataIndex: 'content', ellipsis: true },
              { title: '启用状态', dataIndex: 'is_active', render: (v: boolean) => <Tag color={v ? 'green' : 'default'}>{v ? '生效中' : '已下线'}</Tag> },
            ]}
          />
        </Card>
      ) : null}

      {subView === 'releases' ? (
        <Card
          title={`${t('menu.content')} · ${t('menu.contentReleases')}`}
          extra={
            <Button type="primary" onClick={() => setModalOpen(true)}>
              发布客户端新版本
            </Button>
          }
        >
          <Table
            rowKey="id"
            dataSource={releases}
            pagination={{ current: page, pageSize, total: releases.length, onChange: (p, ps) => updateQuery({ page: p, pageSize: ps }) }}
            columns={[
              { title: '平台', dataIndex: 'platform', render: (v: string) => <Tag color="blue">{v}</Tag> },
              { title: '版本号', dataIndex: 'version' },
              { title: '最低兼容版本', dataIndex: 'min_version' },
              { title: '安装包下载地址', dataIndex: 'download_url', ellipsis: true },
              { title: '强制更新', dataIndex: 'is_mandatory', render: (v: boolean) => <Tag color={v ? 'red' : 'default'}>{v ? '强更' : '可选'}</Tag> },
            ]}
          />
        </Card>
      ) : null}

      <Modal
        title={
          subView === 'prompts'
            ? '发布精选提示词模板'
            : subView === 'announcements'
              ? '发布系统公告'
              : '发布客户端安装包版本'
        }
        open={modalOpen}
        onCancel={() => setModalOpen(false)}
        onOk={async () => {
          const vals = await form.validateFields();
          if (subView === 'prompts') {
            const item: PromptDTO = {
              id: `tpl_${Date.now()}`,
              category: vals.category || 'cinematic',
              title: vals.title,
              prompt: vals.content,
              media_type: vals.mediaType || 'video',
              is_published: true,
            };
            if (token) await adminRequest('/admin/api/v1/prompts', { method: 'POST', token, body: item });
            setPrompts((prev) => [item, ...prev]);
          } else if (subView === 'announcements') {
            const item: AnnouncementDTO = { id: `ann_${Date.now()}`, title: vals.title, content: vals.content, is_active: true };
            if (token) await adminRequest('/admin/api/v1/announcements', { method: 'POST', token, body: item });
            setAnnouncements((prev) => [item, ...prev]);
          } else if (subView === 'releases') {
            const item: ReleaseDTO = {
              id: `rel_${Date.now()}`,
              platform: vals.platform || 'win32',
              version: vals.version,
              min_version: vals.minVersion || vals.version,
              download_url: vals.downloadUrl,
              is_mandatory: Boolean(vals.isMandatory),
            };
            if (token) await adminRequest('/admin/api/v1/releases', { method: 'POST', token, body: item });
            setReleases((prev) => [item, ...prev]);
          }
          setModalOpen(false);
          form.resetFields();
          void message.success('发布成功');
        }}
      >
        <Form form={form} layout="vertical" initialValues={{ platform: 'win32', mediaType: 'video', category: 'cinematic' }}>
          {subView === 'releases' ? (
            <>
              <Form.Item name="platform" label="操作系统平台" rules={[{ required: true }]}>
                <Select options={[{ value: 'win32', label: 'Windows x64' }, { value: 'darwin', label: 'macOS Apple Silicon' }, { value: 'linux', label: 'Linux x64' }]} />
              </Form.Item>
              <Form.Item name="version" label="最新版本号" rules={[{ required: true }]}>
                <Input placeholder="1.1.0" />
              </Form.Item>
              <Form.Item name="minVersion" label="最低兼容版本号">
                <Input placeholder="1.0.0" />
              </Form.Item>
              <Form.Item name="downloadUrl" label="安装包 CDN / COS / OSS 地址" rules={[{ required: true }]}>
                <Input placeholder="https://..." />
              </Form.Item>
              <Form.Item name="isMandatory" label="开启强制升级" valuePropName="checked">
                <Switch />
              </Form.Item>
            </>
          ) : (
            <>
              <Form.Item name="title" label="标题" rules={[{ required: true }]}>
                <Input />
              </Form.Item>
              {subView === 'prompts' ? (
                <Space>
                  <Form.Item name="category" label="分类">
                    <Input />
                  </Form.Item>
                  <Form.Item name="mediaType" label="模态">
                    <Select style={{ width: 120 }} options={[{ value: 'video' }, { value: 'image' }]} />
                  </Form.Item>
                </Space>
              ) : null}
              <Form.Item name="content" label="正文 / 提示词内容" rules={[{ required: true }]}>
                <Input.TextArea rows={4} />
              </Form.Item>
            </>
          )}
        </Form>
      </Modal>
    </div>
  );
}
