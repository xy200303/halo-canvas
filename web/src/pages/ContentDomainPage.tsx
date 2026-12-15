import { EditOutlined, EyeOutlined } from '@ant-design/icons';
import {
  App as AntdApp,
  Badge,
  Button,
  Col,
  Form,
  Input,
  Modal,
  Popconfirm,
  Row,
  Select,
  Space,
  Switch,
  Tabs,
  Tag,
} from 'antd';
import { useCallback, useEffect, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { useLocation, useSearchParams } from 'react-router-dom';
import { adminRequest, type PagePayload } from '../api/client';
import { DetailDrawer } from '../components/DetailDrawer';
import { EnterpriseTable, useUrlPaginationParams } from '../components/EnterpriseTable';
import { formatBeijingDateTime } from '../shared/beijingTime';
import { useDictOptions } from '../shared/useDictOptions';
import { useAdminStore } from '../stores/useAdminStore';
import { CommunityCanvasesAdminView } from './CommunityCanvasesAdminView';

interface PromptDTO {
  id: string;
  category: string;
  title: string;
  prompt: string;
  media_type: string;
  tags?: string[];
  is_published: boolean;
}

interface PromptSourceDTO {
  id: string;
  name: string;
  url: string;
  homepage: string;
  category: string;
  is_enabled: boolean;
  is_builtin: boolean;
  cached_count: number;
  last_synced_at?: string;
  last_error?: string;
}

interface ModerationDTO {
  id: string;
  user_id: string;
  content: string;
  decision: string;
  reason: string;
  created_at?: string;
}

interface AnnouncementDTO {
  id: string;
  title: string;
  content: string;
  is_active: boolean;
  created_at?: string;
}

interface ReleaseDTO {
  id: string;
  platform: string;
  version: string;
  min_version: string;
  download_url: string;
  release_notes?: string;
  is_mandatory: boolean;
  published_at?: string;
}

type ContentViewTarget =
  | { kind: 'prompt'; data: PromptDTO }
  | { kind: 'source'; data: PromptSourceDTO }
  | { kind: 'moderation'; data: ModerationDTO }
  | { kind: 'announcement'; data: AnnouncementDTO }
  | { kind: 'release'; data: ReleaseDTO }
  | null;

export function ContentDomainPage() {
  const { t } = useTranslation();
  const { message } = AntdApp.useApp();
  const location = useLocation();
  const [searchParams, setSearchParams] = useSearchParams();
  const token = useAdminStore((s) => s.token);
  const { selectOptions, findDictItem } = useDictOptions();

  const subView = location.pathname.split('/')[2] || 'community';
  const promptTab = searchParams.get('tab') === 'sources' ? 'sources' : 'templates';
  const { page, pageSize } = useUrlPaginationParams(20);

  const [prompts, setPrompts] = useState<PromptDTO[]>([]);
  const [promptSources, setPromptSources] = useState<PromptSourceDTO[]>([]);
  const [moderations, setModerations] = useState<ModerationDTO[]>([]);
  const [announcements, setAnnouncements] = useState<AnnouncementDTO[]>([]);
  const [releases, setReleases] = useState<ReleaseDTO[]>([]);
  const [totalCount, setTotalCount] = useState(0);
  const [syncingSourceId, setSyncingSourceId] = useState<string | null>(null);

  const [modalOpen, setModalOpen] = useState(false);
  const [editingPrompt, setEditingPrompt] = useState<PromptDTO | null>(null);
  const [editingAnnouncement, setEditingAnnouncement] = useState<AnnouncementDTO | null>(null);
  const [editingRelease, setEditingRelease] = useState<ReleaseDTO | null>(null);
  const [sourceModalOpen, setSourceModalOpen] = useState(false);
  const [editingSource, setEditingSource] = useState<PromptSourceDTO | null>(null);
  const [viewTarget, setViewTarget] = useState<ContentViewTarget>(null);

  const [form] = Form.useForm();
  const [sourceForm] = Form.useForm();

  const loadData = useCallback(async () => {
    if (!token) return;
    const qs = `?page=${page}&page_size=${pageSize}`;
    if (subView === 'prompts') {
      if (promptTab === 'sources') {
        const res = await adminRequest<PagePayload<PromptSourceDTO>>(`/admin/api/v1/prompt-sources${qs}`, { token });
        setPromptSources(res.list ?? []);
        setTotalCount(res.total ?? 0);
      } else {
        const res = await adminRequest<PagePayload<PromptDTO>>(`/admin/api/v1/prompts${qs}`, { token });
        setPrompts(res.list ?? []);
        setTotalCount(res.total ?? 0);
      }
    } else if (subView === 'moderation') {
      const res = await adminRequest<PagePayload<ModerationDTO>>(`/admin/api/v1/moderation${qs}`, { token });
      setModerations(res.list ?? []);
      setTotalCount(res.total ?? 0);
    } else if (subView === 'announcements') {
      const res = await adminRequest<PagePayload<AnnouncementDTO>>(`/admin/api/v1/announcements${qs}`, { token });
      setAnnouncements(res.list ?? []);
      setTotalCount(res.total ?? 0);
    } else if (subView === 'releases') {
      const res = await adminRequest<PagePayload<ReleaseDTO>>(`/admin/api/v1/releases${qs}`, { token });
      setReleases(res.list ?? []);
      setTotalCount(res.total ?? 0);
    }
  }, [page, pageSize, promptTab, subView, token]);

  useEffect(() => {
    void loadData().catch(() => undefined);
  }, [loadData]);

  const clearEditingModalState = () => {
    setEditingPrompt(null);
    setEditingAnnouncement(null);
    setEditingRelease(null);
  };

  const openEditPromptModal = (r: PromptDTO) => {
    clearEditingModalState();
    setEditingPrompt(r);
    form.setFieldsValue({
      title: r.title,
      category: r.category,
      mediaType: r.media_type,
      content: r.prompt,
      isActive: r.is_published,
    });
    setModalOpen(true);
  };

  const openEditSourceModal = (r: PromptSourceDTO) => {
    setEditingSource(r);
    sourceForm.setFieldsValue(r);
    setSourceModalOpen(true);
  };

  const openEditAnnouncementModal = (r: AnnouncementDTO) => {
    clearEditingModalState();
    setEditingAnnouncement(r);
    form.setFieldsValue({
      title: r.title,
      content: r.content,
      isActive: r.is_active,
    });
    setModalOpen(true);
  };

  const openEditReleaseModal = (r: ReleaseDTO) => {
    clearEditingModalState();
    setEditingRelease(r);
    form.setFieldsValue({
      platform: r.platform,
      version: r.version,
      minVersion: r.min_version,
      downloadUrl: r.download_url,
      releaseNotes: r.release_notes ?? '',
      isMandatory: Boolean(r.is_mandatory),
    });
    setModalOpen(true);
  };

  const renderDictColoredTag = (dictCode: string, val: string) => {
    const matched = findDictItem(dictCode, val);
    return <Tag color={matched?.tag_color || 'default'}>{matched?.item_label || val}</Tag>;
  };

  return (
    <div>
      {subView === 'community' && <CommunityCanvasesAdminView />}

      {subView === 'prompts' && (
        <div>
          <Tabs
            activeKey={promptTab}
            onChange={(key) => {
              const next = new URLSearchParams(searchParams);
              next.set('tab', key);
              next.set('page', '1');
              setSearchParams(next);
            }}
            items={[
              { key: 'templates', label: '官方精选提示词' },
              { key: 'sources', label: '外部词库订阅渠道（客户端只读下发）' },
            ]}
          />

          {promptTab === 'templates' ? (
            <EnterpriseTable<PromptDTO>
              rowKey="id"
              headerTitle={t('menu.contentPrompts')}
              data={prompts}
              serverTotal={totalCount}
              onRefresh={loadData}
              exportFileName="halocanvas_prompts"
              filterFields={[
                { name: 'kw', label: '模板标题', width: 185 },
                {
                  name: 'category',
                  label: '场景分类',
                  type: 'select',
                  width: 145,
                  options: selectOptions('prompt_template_category'),
                },
                {
                  name: 'media',
                  label: '模态',
                  type: 'select',
                  width: 155,
                  options: selectOptions('media_modality'),
                },
              ]}
              matchFilter={(r, f) => {
                if (f.kw && !`${r.title} ${r.prompt}`.toLowerCase().includes(f.kw.toLowerCase())) return false;
                if (f.category && r.category !== f.category) return false;
                if (f.media && r.media_type !== f.media) return false;
                return true;
              }}
              primaryAction={{
                label: '新建模板',
                onClick: () => {
                  clearEditingModalState();
                  form.setFieldsValue({
                    title: '',
                    category: selectOptions('prompt_template_category')[0]?.value || '影视分镜',
                    mediaType: 'video',
                    content: '',
                    isActive: true,
                  });
                  setModalOpen(true);
                },
              }}
              onBatchDelete={async (ids) => {
                if (!token) return;
                await Promise.all(
                  ids.map((id) =>
                    adminRequest(`/admin/api/v1/prompts/${encodeURIComponent(id)}`, {
                      method: 'DELETE',
                      token,
                    }),
                  ),
                );
                setViewTarget(null);
                await loadData();
              }}
              columns={[
                {
                  title: '分类',
                  dataIndex: 'category',
                  render: (v: string) => renderDictColoredTag('prompt_template_category', v),
                },
                { title: '模板标题', dataIndex: 'title', render: (v: string) => <strong>{v}</strong> },
                {
                  title: '模态',
                  dataIndex: 'media_type',
                  render: (v: string) => renderDictColoredTag('media_modality', v),
                },
                { title: '提示词正文', dataIndex: 'prompt', ellipsis: true },
                {
                  title: '状态',
                  dataIndex: 'is_published',
                  render: (v: boolean, r) => (
                    <Switch
                      size="small"
                      checked={Boolean(v)}
                      checkedChildren="上架"
                      unCheckedChildren="草稿"
                      onChange={async (checked) => {
                        if (!token) return;
                        try {
                          await adminRequest('/admin/api/v1/prompts', {
                            method: 'POST',
                            token,
                            body: { ...r, is_published: checked },
                          });
                          void message.success(checked ? '模板已上架' : '模板已转为草稿');
                          await loadData();
                        } catch (err) {
                          void message.error(err instanceof Error ? err.message : '更新状态失败');
                        }
                      }}
                    />
                  ),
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
                        onClick={() => setViewTarget({ kind: 'prompt', data: r })}
                      >
                        查看
                      </Button>
                      <Button size="small" icon={<EditOutlined />} onClick={() => openEditPromptModal(r)}>
                        编辑
                      </Button>
                      <Popconfirm
                        title="确认删除该提示词模板？"
                        onConfirm={async () => {
                          if (!token) return;
                          try {
                            await adminRequest(`/admin/api/v1/prompts/${encodeURIComponent(r.id)}`, {
                              method: 'DELETE',
                              token,
                            });
                            if (viewTarget?.kind === 'prompt' && viewTarget.data.id === r.id) {
                              setViewTarget(null);
                            }
                            void message.success('已删除提示词模板');
                            await loadData();
                          } catch (err) {
                            void message.error(err instanceof Error ? err.message : '删除模板失败');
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
          ) : (
            <EnterpriseTable<PromptSourceDTO>
              rowKey="id"
              headerTitle="外部词库订阅渠道"
              data={promptSources}
              serverTotal={totalCount}
              onRefresh={loadData}
              exportFileName="halocanvas_prompt_sources"
              filterFields={[
                { name: 'kw', label: '渠道名称', width: 190 },
                {
                  name: 'category',
                  label: '展示分类',
                  type: 'select',
                  width: 150,
                  options: selectOptions('prompt_source_category'),
                },
              ]}
              matchFilter={(r, f) => {
                if (f.kw && !`${r.name} ${r.url}`.toLowerCase().includes(f.kw.toLowerCase())) return false;
                if (f.category && r.category !== f.category) return false;
                return true;
              }}
              primaryAction={{
                label: '新增词库渠道',
                onClick: () => {
                  setEditingSource(null);
                  sourceForm.setFieldsValue({
                    name: '',
                    url: '',
                    homepage: '',
                    category: selectOptions('prompt_source_category')[0]?.value || '社区精选',
                    is_enabled: true,
                  });
                  setSourceModalOpen(true);
                },
              }}
              onBatchDelete={async (ids) => {
                if (!token) return;
                await Promise.all(
                  ids.map((id) =>
                    adminRequest(`/admin/api/v1/prompt-sources/${encodeURIComponent(id)}`, {
                      method: 'DELETE',
                      token,
                    }),
                  ),
                );
                setViewTarget(null);
                await loadData();
              }}
              columns={[
                {
                  title: '渠道名称',
                  dataIndex: 'name',
                  render: (v: string, r) => (
                    <Space size={6}>
                      <strong>{v}</strong>
                      {r.is_builtin ? <Tag>系统预置</Tag> : null}
                    </Space>
                  ),
                },
                {
                  title: '展示分类',
                  dataIndex: 'category',
                  render: (v: string) => renderDictColoredTag('prompt_source_category', v || '社区精选'),
                },
                { title: '远程 JSON 数据源地址', dataIndex: 'url', ellipsis: true },
                {
                  title: '服务端缓存条数',
                  dataIndex: 'cached_count',
                  render: (v: number) => <span className="tabular-nums">{`${v ?? 0} 条`}</span>,
                },
                {
                  title: '同步状态',
                  key: 'sync_status',
                  render: (_, r) =>
                    r.last_error ? (
                      <Tag color="error" title={r.last_error}>
                        拉取失败
                      </Tag>
                    ) : r.last_synced_at ? (
                      <Badge status="success" text="已缓存" />
                    ) : (
                      <Badge status="default" text="待同步" />
                    ),
                },
                {
                  title: '客户端下发',
                  dataIndex: 'is_enabled',
                  render: (enabled: boolean, r) => (
                    <Switch
                      size="small"
                      checked={enabled}
                      onChange={async (checked) => {
                        if (!token) return;
                        try {
                          await adminRequest('/admin/api/v1/prompt-sources', {
                            method: 'POST',
                            token,
                            body: { ...r, is_enabled: checked },
                          });
                          void message.success(checked ? '已启用下发' : '已停用下发');
                          await loadData();
                        } catch (err) {
                          void message.error(err instanceof Error ? err.message : '更新下发状态失败');
                        }
                      }}
                    />
                  ),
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
                        onClick={() => setViewTarget({ kind: 'source', data: r })}
                      >
                        查看
                      </Button>
                      <Button
                        size="small"
                        loading={syncingSourceId === r.id}
                        onClick={async () => {
                          if (!token) return;
                          setSyncingSourceId(r.id);
                          try {
                            const synced = await adminRequest<PromptSourceDTO>(
                              `/admin/api/v1/prompt-sources/${r.id}/sync`,
                              { method: 'POST', token },
                            );
                            if (synced.last_error) {
                              void message.warning(`同步异常：${synced.last_error}`);
                            } else {
                              void message.success(`已同步 ${synced.cached_count} 条提示词`);
                            }
                            await loadData();
                          } catch (err) {
                            void message.error(err instanceof Error ? err.message : '同步词库失败');
                          } finally {
                            setSyncingSourceId(null);
                          }
                        }}
                      >
                        同步
                      </Button>
                      <Button size="small" icon={<EditOutlined />} onClick={() => openEditSourceModal(r)}>
                        编辑
                      </Button>
                      <Popconfirm
                        title="确认移除该词库渠道？"
                        onConfirm={async () => {
                          if (!token) return;
                          try {
                            await adminRequest(`/admin/api/v1/prompt-sources/${r.id}`, {
                              method: 'DELETE',
                              token,
                            });
                            void message.success('已删除词库渠道');
                            await loadData();
                          } catch (err) {
                            void message.error(err instanceof Error ? err.message : '删除词库渠道失败');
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
          )}
        </div>
      )}

      {subView === 'moderation' && (
        <EnterpriseTable<ModerationDTO>
          rowKey="id"
          headerTitle={t('menu.contentModeration')}
          data={moderations}
          serverTotal={totalCount}
          onRefresh={loadData}
          onBatchDelete={async (ids) => {
            if (!token) return;
            await Promise.all(
              ids.map((id) =>
                adminRequest(`/admin/api/v1/moderation/${encodeURIComponent(id)}`, {
                  method: 'DELETE',
                  token,
                }),
              ),
            );
            setViewTarget(null);
            await loadData();
          }}
          batchActions={[
            {
              key: 'batch-approve',
              label: '批量误判放行',
              onClick: async (ids, _, clear) => {
                if (!token) return;
                await Promise.all(
                  ids.map((id) =>
                    adminRequest(`/admin/api/v1/moderation/${id}/review`, {
                      method: 'POST',
                      token,
                      body: { decision: 'approved_override' },
                    }),
                  ),
                );
                clear();
                void message.success(`已批量放行 ${ids.length} 条审核记录`);
                await loadData();
              },
            },
          ]}
          columns={[
            { title: '记录 ID', dataIndex: 'id', width: 120, render: (v: string) => <code>{v.slice(0, 8)}</code> },
            { title: '用户手机号', dataIndex: 'user_id' },
            { title: '命中文本', dataIndex: 'content', ellipsis: true },
            { title: '拦截原因', dataIndex: 'reason' },
            {
              title: '处置状态',
              dataIndex: 'decision',
              render: (v: string) => (
                <Tag color={v === 'blocked' ? 'error' : 'success'}>
                  {v === 'blocked' ? '已拦截（0 扣费）' : '人工复核放行'}
                </Tag>
              ),
            },
            {
              title: '操作',
              key: 'act',
              fixed: 'right',
              render: (_, r) => (
                <Space size={6}>
                  <Button
                    size="small"
                    icon={<EyeOutlined />}
                    onClick={() => setViewTarget({ kind: 'moderation', data: r })}
                  >
                    查看
                  </Button>
                  {r.decision === 'blocked' ? (
                    <Button
                      size="small"
                      onClick={async () => {
                        if (!token) return;
                        try {
                          await adminRequest(`/admin/api/v1/moderation/${r.id}/review`, {
                            method: 'POST',
                            token,
                            body: { decision: 'approved_override' },
                          });
                          void message.success('已标记为误判放行');
                          await loadData();
                        } catch (err) {
                          void message.error(err instanceof Error ? err.message : '复核操作失败');
                        }
                      }}
                    >
                      误判放行
                    </Button>
                  ) : null}
                  <Popconfirm
                    title="确认删除该审核记录？"
                    onConfirm={async () => {
                      if (!token) return;
                      try {
                        await adminRequest(`/admin/api/v1/moderation/${encodeURIComponent(r.id)}`, {
                          method: 'DELETE',
                          token,
                        });
                        if (viewTarget?.kind === 'moderation' && viewTarget.data.id === r.id) {
                          setViewTarget(null);
                        }
                        void message.success('已删除审核记录');
                        await loadData();
                      } catch (err) {
                        void message.error(err instanceof Error ? err.message : '删除审核记录失败');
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
      )}

      {subView === 'announcements' && (
        <EnterpriseTable<AnnouncementDTO>
          rowKey="id"
          headerTitle={t('menu.contentAnnouncements')}
          data={announcements}
          serverTotal={totalCount}
          onRefresh={loadData}
          primaryAction={{
            label: '发布公告',
            onClick: () => {
              clearEditingModalState();
              form.setFieldsValue({ title: '', content: '', isActive: true });
              setModalOpen(true);
            },
          }}
          onBatchDelete={async (ids) => {
            if (!token) return;
            await Promise.all(
              ids.map((id) =>
                adminRequest(`/admin/api/v1/announcements/${encodeURIComponent(id)}`, {
                  method: 'DELETE',
                  token,
                }),
              ),
            );
            setViewTarget(null);
            await loadData();
          }}
          columns={[
            { title: '公告标题', dataIndex: 'title', render: (v: string) => <strong>{v}</strong> },
            { title: '公告正文', dataIndex: 'content', ellipsis: true },
            {
              title: '状态',
              dataIndex: 'is_active',
              render: (v: boolean, r) => (
                <Switch
                  size="small"
                  checked={Boolean(v)}
                  checkedChildren="展示中"
                  unCheckedChildren="已下线"
                  onChange={async (checked) => {
                    if (!token) return;
                    try {
                      await adminRequest('/admin/api/v1/announcements', {
                        method: 'POST',
                        token,
                        body: { ...r, is_active: checked },
                      });
                      void message.success(checked ? '公告已上线展示' : '公告已下线');
                      await loadData();
                    } catch (err) {
                      void message.error(err instanceof Error ? err.message : '更新公告状态失败');
                    }
                  }}
                />
              ),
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
                    onClick={() => setViewTarget({ kind: 'announcement', data: r })}
                  >
                    查看
                  </Button>
                  <Button size="small" icon={<EditOutlined />} onClick={() => openEditAnnouncementModal(r)}>
                    编辑
                  </Button>
                  <Popconfirm
                    title="确认删除该系统公告？"
                    onConfirm={async () => {
                      if (!token) return;
                      try {
                        await adminRequest(`/admin/api/v1/announcements/${encodeURIComponent(r.id)}`, {
                          method: 'DELETE',
                          token,
                        });
                        if (viewTarget?.kind === 'announcement' && viewTarget.data.id === r.id) {
                          setViewTarget(null);
                        }
                        void message.success('已删除系统公告');
                        await loadData();
                      } catch (err) {
                        void message.error(err instanceof Error ? err.message : '删除公告失败');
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
      )}

      {subView === 'releases' && (
        <EnterpriseTable<ReleaseDTO>
          rowKey="id"
          headerTitle={t('menu.contentReleases')}
          data={releases}
          serverTotal={totalCount}
          onRefresh={loadData}
          filterFields={[
            {
              name: 'platform',
              label: '目标平台',
              type: 'select',
              width: 185,
              options: selectOptions('release_platform'),
            },
          ]}
          matchFilter={(r, f) => !f.platform || r.platform === f.platform}
          primaryAction={{
            label: '发布新版本',
            onClick: () => {
              clearEditingModalState();
              form.setFieldsValue({
                platform: selectOptions('release_platform')[0]?.value || 'win32',
                version: '',
                minVersion: '',
                downloadUrl: '',
                releaseNotes: '',
                isMandatory: false,
              });
              setModalOpen(true);
            },
          }}
          onBatchDelete={async (ids) => {
            if (!token) return;
            await Promise.all(
              ids.map((id) =>
                adminRequest(`/admin/api/v1/releases/${encodeURIComponent(id)}`, {
                  method: 'DELETE',
                  token,
                }),
              ),
            );
            setViewTarget(null);
            await loadData();
          }}
          columns={[
            {
              title: '平台',
              dataIndex: 'platform',
              render: (v: string) => renderDictColoredTag('release_platform', v),
            },
            { title: '最新版本号', dataIndex: 'version', render: (v: string) => <code>{v}</code> },
            { title: '最低兼容版本', dataIndex: 'min_version', render: (v: string) => <code>{v}</code> },
            { title: '安装包下载地址', dataIndex: 'download_url', ellipsis: true },
            { title: '更新说明', dataIndex: 'release_notes', ellipsis: true },
            {
              title: '更新策略',
              dataIndex: 'is_mandatory',
              render: (v: boolean) => <Tag color={v ? 'error' : 'default'}>{v ? '强制升级' : '可选更新'}</Tag>,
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
                    onClick={() => setViewTarget({ kind: 'release', data: r })}
                  >
                    查看
                  </Button>
                  <Button size="small" icon={<EditOutlined />} onClick={() => openEditReleaseModal(r)}>
                    编辑
                  </Button>
                  <Popconfirm
                    title={`确认删除 ${r.platform} v${r.version} 版本记录？`}
                    onConfirm={async () => {
                      if (!token) return;
                      try {
                        await adminRequest(`/admin/api/v1/releases/${encodeURIComponent(r.id)}`, {
                          method: 'DELETE',
                          token,
                        });
                        if (viewTarget?.kind === 'release' && viewTarget.data.id === r.id) {
                          setViewTarget(null);
                        }
                        void message.success('已删除版本记录');
                        await loadData();
                      } catch (err) {
                        void message.error(err instanceof Error ? err.message : '删除版本记录失败');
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
      )}

      {/* 新建 / 编辑 提示词模板、公告、客户端版本弹窗 */}
      <Modal
        centered
        width={580}
        title={
          subView === 'prompts'
            ? editingPrompt
              ? `编辑提示词模板 · ${editingPrompt.title}`
              : '新建模板'
            : subView === 'announcements'
              ? editingAnnouncement
                ? '编辑系统公告'
                : '发布系统公告'
              : editingRelease
                ? `编辑版本 · ${editingRelease.version}`
                : '发布新版本'
        }
        okText={
          subView === 'prompts'
            ? editingPrompt
              ? '保存模板'
              : '创建模板'
            : subView === 'announcements'
              ? editingAnnouncement
                ? '保存公告'
                : '发布公告'
              : editingRelease
                ? '保存版本'
                : '发布版本'
        }
        open={modalOpen}
        onCancel={() => {
          setModalOpen(false);
          clearEditingModalState();
        }}
        onOk={async () => {
          if (!token) return;
          const vals = await form.validateFields();
          try {
            if (subView === 'prompts') {
              await adminRequest('/admin/api/v1/prompts', {
                method: 'POST',
                token,
                body: {
                  ...(editingPrompt ?? {}),
                  id: editingPrompt?.id || '',
                  category: vals.category || '影视分镜',
                  title: String(vals.title).trim(),
                  prompt: String(vals.content).trim(),
                  media_type: vals.mediaType || 'video',
                  is_published: vals.isActive !== false,
                },
              });
            } else if (subView === 'announcements') {
              await adminRequest('/admin/api/v1/announcements', {
                method: 'POST',
                token,
                body: {
                  ...(editingAnnouncement ?? {}),
                  id: editingAnnouncement?.id || '',
                  title: String(vals.title).trim(),
                  content: String(vals.content).trim(),
                  is_active: vals.isActive !== false,
                },
              });
            } else if (subView === 'releases') {
              await adminRequest('/admin/api/v1/releases', {
                method: 'POST',
                token,
                body: {
                  ...(editingRelease ?? {}),
                  id: editingRelease?.id || '',
                  platform: vals.platform || 'win32',
                  version: String(vals.version).trim(),
                  min_version: String(vals.minVersion || vals.version).trim(),
                  download_url: String(vals.downloadUrl).trim(),
                  release_notes: String(vals.releaseNotes ?? '').trim(),
                  is_mandatory: Boolean(vals.isMandatory),
                },
              });
            }
            setModalOpen(false);
            clearEditingModalState();
            form.resetFields();
            void message.success('保存成功');
            await loadData();
          } catch (err) {
            void message.error(err instanceof Error ? err.message : '保存失败');
            throw err;
          }
        }}
      >
        <Form
          form={form}
          layout="vertical"
          initialValues={{ platform: 'win32', mediaType: 'video', category: '影视分镜', isActive: true }}
        >
          {subView === 'releases' ? (
            <>
              <Row gutter={12}>
                <Col span={8}>
                  <Form.Item name="platform" label="目标平台" rules={[{ required: true }]}>
                    <Select showSearch options={selectOptions('release_platform')} />
                  </Form.Item>
                </Col>
                <Col span={8}>
                  <Form.Item name="version" label="最新版本号" rules={[{ required: true }]}>
                    <Input placeholder="1.1.0" />
                  </Form.Item>
                </Col>
                <Col span={8}>
                  <Form.Item name="minVersion" label="最低兼容版本">
                    <Input placeholder="1.0.0" />
                  </Form.Item>
                </Col>
              </Row>
              <Form.Item name="downloadUrl" label="安装包下载地址" rules={[{ required: true }]}>
                <Input placeholder="https://…" />
              </Form.Item>
              <Form.Item name="releaseNotes" label="版本更新说明">
                <Input.TextArea rows={3} placeholder="[新增] 支持全屏无限画布&#10;[优化] 提升视频合成速度" />
              </Form.Item>
              <Form.Item name="isMandatory" label="更新策略" valuePropName="checked">
                <Switch checkedChildren="强制升级" unCheckedChildren="可选更新" />
              </Form.Item>
            </>
          ) : (
            <>
              <Form.Item name="title" label="标题" rules={[{ required: true }]}>
                <Input />
              </Form.Item>
              {subView === 'prompts' && (
                <Row gutter={12}>
                  <Col span={12}>
                    <Form.Item name="category" label="场景分类" rules={[{ required: true }]}>
                      <Select showSearch options={selectOptions('prompt_template_category')} />
                    </Form.Item>
                  </Col>
                  <Col span={12}>
                    <Form.Item name="mediaType" label="适用模型类型" rules={[{ required: true }]}>
                      <Select options={selectOptions('media_modality')} />
                    </Form.Item>
                  </Col>
                </Row>
              )}
              <Form.Item name="content" label="正文 / 提示词内容" rules={[{ required: true }]}>
                <Input.TextArea rows={4} />
              </Form.Item>
              <Form.Item
                name="isActive"
                label={subView === 'prompts' ? '上架状态' : '客户端展示'}
                valuePropName="checked"
              >
                <Switch checkedChildren="已启用" unCheckedChildren="已停用" />
              </Form.Item>
            </>
          )}
        </Form>
      </Modal>

      {/* 新增 / 编辑 外部词库渠道弹窗（展示分类接入数据字典选择） */}
      <Modal
        centered
        width={560}
        title={editingSource ? `编辑外部词库渠道 · ${editingSource.name}` : '新增外部词库渠道'}
        okText={editingSource ? '保存渠道' : '添加渠道'}
        open={sourceModalOpen}
        onCancel={() => setSourceModalOpen(false)}
        onOk={async () => {
          if (!token) return;
          const vals = await sourceForm.validateFields();
          try {
            await adminRequest('/admin/api/v1/prompt-sources', {
              method: 'POST',
              token,
              body: {
                ...(editingSource ?? {}),
                name: vals.name,
                url: vals.url,
                homepage: vals.homepage || '',
                category: vals.category || '社区精选',
                is_enabled: Boolean(vals.is_enabled),
              },
            });
            setSourceModalOpen(false);
            void message.success('词库渠道已保存');
            await loadData();
          } catch (err) {
            void message.error(err instanceof Error ? err.message : '保存词库渠道失败');
            throw err;
          }
        }}
      >
        <Form form={sourceForm} layout="vertical" initialValues={{ is_enabled: true, category: '社区精选' }}>
          <Row gutter={12}>
            <Col span={14}>
              <Form.Item name="name" label="渠道名称" rules={[{ required: true }]}>
                <Input placeholder="例如：Banana Prompt Quicker 精选集" />
              </Form.Item>
            </Col>
            <Col span={10}>
              <Form.Item name="category" label="展示分类" rules={[{ required: true }]}>
                <Select showSearch placeholder="请选择分类" options={selectOptions('prompt_source_category')} />
              </Form.Item>
            </Col>
          </Row>
          <Form.Item name="url" label="JSON 数据源 URL" rules={[{ required: true }]}>
            <Input placeholder="https://…/prompts.json" />
          </Form.Item>
          <Form.Item name="homepage" label="来源主页链接（选填）">
            <Input placeholder="https://…" />
          </Form.Item>
          <Form.Item name="is_enabled" label="启用并下发至客户端" valuePropName="checked">
            <Switch checkedChildren="启用" unCheckedChildren="停用" />
          </Form.Item>
        </Form>
      </Modal>

      {/* 统一规范：查看详情一律使用右侧侧边栏 DetailDrawer */}
      <DetailDrawer
        open={Boolean(viewTarget)}
        onClose={() => setViewTarget(null)}
        title={
          viewTarget?.kind === 'prompt'
            ? `提示词模板详情 · ${viewTarget.data.title}`
            : viewTarget?.kind === 'source'
              ? `外部词库渠道 · ${viewTarget.data.name}`
              : viewTarget?.kind === 'moderation'
                ? `内容审核记录 · ${viewTarget.data.id.slice(0, 8)}`
                : viewTarget?.kind === 'announcement'
                  ? `系统公告详情`
                  : viewTarget?.kind === 'release'
                    ? `客户端发版详情 · ${viewTarget.data.version}`
                    : '详情'
        }
        onEdit={
          viewTarget?.kind === 'prompt'
            ? () => openEditPromptModal(viewTarget.data)
            : viewTarget?.kind === 'source'
              ? () => openEditSourceModal(viewTarget.data)
              : viewTarget?.kind === 'announcement'
                ? () => openEditAnnouncementModal(viewTarget.data)
                : viewTarget?.kind === 'release'
                  ? () => openEditReleaseModal(viewTarget.data)
                  : undefined
        }
        sections={
          viewTarget?.kind === 'prompt'
            ? [
                {
                  key: 'prompt',
                  title: '提示词元数据',
                  items: [
                    { key: 'id', label: '模板 ID', children: <code>{viewTarget.data.id}</code> },
                    { key: 'title', label: '标题', children: viewTarget.data.title },
                    {
                      key: 'cat',
                      label: '分类',
                      children: renderDictColoredTag('prompt_template_category', viewTarget.data.category),
                    },
                    {
                      key: 'media',
                      label: '模态',
                      children: renderDictColoredTag('media_modality', viewTarget.data.media_type),
                    },
                    {
                      key: 'status',
                      label: '发布状态',
                      children: viewTarget.data.is_published ? '已上架' : '草稿',
                    },
                  ],
                },
              ]
            : viewTarget?.kind === 'source'
              ? [
                  {
                    key: 'source',
                    title: '词库订阅源详情',
                    items: [
                      { key: 'name', label: '渠道名称', children: viewTarget.data.name },
                      {
                        key: 'cat',
                        label: '展示分类',
                        children: renderDictColoredTag('prompt_source_category', viewTarget.data.category),
                      },
                      { key: 'url', label: 'JSON 数据源', children: <code style={{ wordBreak: 'break-all' }}>{viewTarget.data.url}</code> },
                      { key: 'home', label: '来源主页', children: viewTarget.data.homepage || '-' },
                      { key: 'cnt', label: '缓存条数', children: `${viewTarget.data.cached_count ?? 0} 条` },
                      {
                        key: 'sync',
                        label: '最近同步时间',
                        children: viewTarget.data.last_synced_at
                          ? formatBeijingDateTime(viewTarget.data.last_synced_at)
                          : '尚未同步',
                      },
                      { key: 'err', label: '最近同步异常', children: viewTarget.data.last_error || '无' },
                    ],
                  },
                ]
              : viewTarget?.kind === 'moderation'
                ? [
                    {
                      key: 'mod',
                      title: '合规拦截审计',
                      items: [
                        { key: 'id', label: '记录 ID', children: <code>{viewTarget.data.id}</code> },
                        { key: 'user', label: '用户手机号', children: viewTarget.data.user_id },
                        { key: 'reason', label: '命中策略', children: viewTarget.data.reason },
                        {
                          key: 'dec',
                          label: '处置状态',
                          children: viewTarget.data.decision === 'blocked' ? '已拦截（零扣费）' : '人工复核放行',
                        },
                      ],
                    },
                  ]
                : viewTarget?.kind === 'announcement'
                  ? [
                      {
                        key: 'ann',
                        title: '系统公告信息',
                        items: [
                          { key: 'title', label: '公告标题', children: viewTarget.data.title },
                          { key: 'status', label: '展示状态', children: viewTarget.data.is_active ? '客户端展示中' : '已下线' },
                        ],
                      },
                    ]
                  : viewTarget?.kind === 'release'
                    ? [
                        {
                          key: 'rel',
                          title: '版本安装包信息',
                          items: [
                            {
                              key: 'plat',
                              label: '目标平台',
                              children: renderDictColoredTag('release_platform', viewTarget.data.platform),
                            },
                            { key: 'ver', label: '最新版本号', children: <code>{viewTarget.data.version}</code> },
                            { key: 'min', label: '最低兼容版本', children: <code>{viewTarget.data.min_version}</code> },
                            {
                              key: 'url',
                              label: '下载地址',
                              children: <code style={{ wordBreak: 'break-all' }}>{viewTarget.data.download_url}</code>,
                            },
                            {
                              key: 'force',
                              label: '更新策略',
                              children: viewTarget.data.is_mandatory ? '强制升级' : '可选更新',
                            },
                          ],
                        },
                      ]
                    : []
        }
      >
        {(viewTarget?.kind === 'prompt' ||
          viewTarget?.kind === 'moderation' ||
          viewTarget?.kind === 'announcement' ||
          viewTarget?.kind === 'release') && (
          <div>
            <div style={{ fontWeight: 600, marginBottom: 8 }}>
              {viewTarget.kind === 'prompt'
                ? '完整提示词正文'
                : viewTarget.kind === 'moderation'
                  ? '完整提交文本'
                  : viewTarget.kind === 'announcement'
                    ? '完整公告正文'
                    : '版本更新说明'}
            </div>
            <pre
              style={{
                margin: 0,
                padding: 14,
                borderRadius: 8,
                background: 'var(--ant-color-fill-quaternary)',
                border: '1px solid var(--ant-color-border-secondary)',
                whiteSpace: 'pre-wrap',
                wordBreak: 'break-word',
                fontSize: 13,
                lineHeight: 1.65,
              }}
            >
              {viewTarget.kind === 'prompt'
                ? viewTarget.data.prompt
                : viewTarget.kind === 'moderation'
                  ? viewTarget.data.content
                  : viewTarget.kind === 'announcement'
                    ? viewTarget.data.content
                    : viewTarget.data.release_notes || '暂无更新说明'}
            </pre>
          </div>
        )}
      </DetailDrawer>
    </div>
  );
}
