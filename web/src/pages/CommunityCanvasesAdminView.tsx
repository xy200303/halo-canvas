import { DeleteOutlined, EyeOutlined } from '@ant-design/icons';
import { App as AntdApp, Button, Empty, List, Popconfirm, Space, Switch, Tag, Typography } from 'antd';
import { useCallback, useEffect, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { useSearchParams } from 'react-router-dom';
import { adminRequest, type PagePayload } from '../api/client';
import { DetailDrawer } from '../components/DetailDrawer';
import { EnterpriseTable, useUrlPaginationParams } from '../components/EnterpriseTable';
import { formatBeijingDateTime } from '../shared/beijingTime';
import { useAdminStore } from '../stores/useAdminStore';

interface AdminCommunityCanvasDTO {
  id: string;
  share_code: string;
  author_phone?: string;
  author_name: string;
  is_official: boolean;
  title: string;
  summary: string;
  category: string;
  aspect_ratio: string;
  node_count: number;
  connection_count: number;
  models_used: string[];
  visibility: 'public' | 'unlisted';
  status: 'published' | 'hidden';
  is_featured: boolean;
  like_count: number;
  comment_count: number;
  remix_count: number;
  created_at: string;
}

interface AdminCommunityCommentDTO {
  id: string;
  canvas_id: string;
  author_phone?: string;
  author_name: string;
  content: string;
  created_at: string;
}

export function CommunityCanvasesAdminView() {
  const { t } = useTranslation();
  const { message } = AntdApp.useApp();
  const [searchParams] = useSearchParams();
  const token = useAdminStore((s) => s.token);
  const { page, pageSize } = useUrlPaginationParams(20);

  const kw = searchParams.get('kw') ?? '';
  const category = searchParams.get('category') ?? '';
  const statusFilter = searchParams.get('status') ?? '';

  const [rows, setRows] = useState<AdminCommunityCanvasDTO[]>([]);
  const [total, setTotal] = useState(0);
  const [viewing, setViewing] = useState<AdminCommunityCanvasDTO | null>(null);
  const [comments, setComments] = useState<AdminCommunityCommentDTO[]>([]);
  const [loadingComments, setLoadingComments] = useState(false);

  const loadList = useCallback(async () => {
    if (!token) return;
    const qs = new URLSearchParams({
      page: String(page),
      page_size: String(pageSize),
    });
    if (kw.trim()) qs.set('q', kw.trim());
    if (category) qs.set('category', category);
    if (statusFilter) qs.set('status', statusFilter);

    const res = await adminRequest<PagePayload<AdminCommunityCanvasDTO>>(
      `/admin/api/v1/community/canvases?${qs.toString()}`,
      { token },
    );
    setRows(res.list ?? []);
    setTotal(res.total ?? 0);
  }, [category, kw, page, pageSize, statusFilter, token]);

  useEffect(() => {
    void loadList().catch(() => undefined);
  }, [loadList]);

  const loadComments = useCallback(
    async (canvasId: string) => {
      if (!token) return;
      setLoadingComments(true);
      try {
        const list = await adminRequest<AdminCommunityCommentDTO[]>(
          `/admin/api/v1/community/canvases/${encodeURIComponent(canvasId)}/comments`,
          { token },
        );
        setComments(list ?? []);
      } catch {
        setComments([]);
      } finally {
        setLoadingComments(false);
      }
    },
    [token],
  );

  const openDetailDrawer = (record: AdminCommunityCanvasDTO) => {
    setViewing(record);
    void loadComments(record.id);
  };

  const handlePatchCanvas = async (
    id: string,
    patch: { is_featured?: boolean; status?: 'published' | 'hidden' },
  ) => {
    if (!token) return;
    try {
      await adminRequest(`/admin/api/v1/community/canvases/${encodeURIComponent(id)}`, {
        method: 'PATCH',
        token,
        body: patch,
      });
      void message.success(t('common.actionSuccess'));
      await loadList();
    } catch (err) {
      void message.error(err instanceof Error ? err.message : String(err));
    }
  };

  const handleDeleteCanvas = async (id: string) => {
    if (!token) return;
    try {
      await adminRequest(`/admin/api/v1/community/canvases/${encodeURIComponent(id)}`, {
        method: 'DELETE',
        token,
      });
      if (viewing?.id === id) setViewing(null);
      void message.success(t('common.actionSuccess'));
      await loadList();
    } catch (err) {
      void message.error(err instanceof Error ? err.message : String(err));
    }
  };

  const handleDeleteComment = async (canvasId: string, commentId: string) => {
    if (!token) return;
    try {
      await adminRequest(
        `/admin/api/v1/community/canvases/${encodeURIComponent(canvasId)}/comments/${encodeURIComponent(commentId)}`,
        { method: 'DELETE', token },
      );
      setComments((prev) => prev.filter((c) => c.id !== commentId));
      void message.success(t('common.actionSuccess'));
      await loadList();
    } catch (err) {
      void message.error(err instanceof Error ? err.message : String(err));
    }
  };

  return (
    <>
      <EnterpriseTable<AdminCommunityCanvasDTO>
        rowKey="id"
        headerTitle={t('menu.contentCommunity')}
        data={rows}
        serverTotal={total}
        onRefresh={loadList}
        exportFileName="halocanvas_community_canvases"
        filterFields={[
          { name: 'kw', label: '标题 / 口令 / 作者', width: 200 },
          {
            name: 'category',
            label: '分类',
            type: 'select',
            width: 140,
            options: [
              { value: '电商广告', label: '电商广告' },
              { value: '短剧漫剧', label: '短剧漫剧' },
              { value: '真人口播', label: '真人口播' },
              { value: '品牌视觉', label: '品牌视觉' },
            ],
          },
          {
            name: 'status',
            label: '状态',
            type: 'select',
            width: 130,
            options: [
              { value: 'published', label: '展示中' },
              { value: 'hidden', label: '已隐藏' },
            ],
          },
        ]}
        onBatchDelete={async (keys) => {
          for (const id of keys) {
            await handleDeleteCanvas(id);
          }
        }}
        columns={[
          {
            title: '作品标题 / 分享口令',
            dataIndex: 'title',
            width: 250,
            render: (_, r) => (
              <div>
                <Typography.Text strong>{r.title}</Typography.Text>
                <div>
                  <Typography.Text type="secondary" code style={{ fontSize: 12 }}>
                    {r.share_code}
                  </Typography.Text>
                  {r.visibility === 'unlisted' ? (
                    <Tag style={{ marginLeft: 6 }}>仅口令</Tag>
                  ) : null}
                </div>
              </div>
            ),
          },
          {
            title: '创作者',
            dataIndex: 'author_name',
            width: 150,
            render: (_, r) => (
              <Space size={4}>
                <span>{r.author_name}</span>
                {r.is_official ? <Tag color="blue">官方</Tag> : null}
              </Space>
            ),
          },
          {
            title: '分类 / 画幅',
            dataIndex: 'category',
            width: 140,
            render: (_, r) => (
              <Space size={4}>
                <Tag>{r.category}</Tag>
                <Typography.Text type="secondary" style={{ fontSize: 12 }}>
                  {r.aspect_ratio}
                </Typography.Text>
              </Space>
            ),
          },
          {
            title: '拓扑规模',
            dataIndex: 'node_count',
            width: 130,
            render: (_, r) => `${r.node_count} 节点 · ${r.connection_count} 连线`,
          },
          {
            title: '互动数据',
            key: 'stats',
            width: 170,
            render: (_, r) => `点赞 ${r.like_count} · 评论 ${r.comment_count} · 同款 ${r.remix_count}`,
          },
          {
            title: '分享时间',
            dataIndex: 'created_at',
            width: 176,
            render: (v: string) => <span className="tabular-nums">{formatBeijingDateTime(v)}</span>,
          },
          {
            title: '首页精选',
            dataIndex: 'is_featured',
            width: 100,
            render: (val: boolean, r) => (
              <Switch
                size="small"
                checked={val}
                onChange={(checked) => void handlePatchCanvas(r.id, { is_featured: checked })}
              />
            ),
          },
          {
            title: '上架状态',
            dataIndex: 'status',
            width: 105,
            render: (st: string, r) => (
              <Switch
                size="small"
                checked={st === 'published'}
                checkedChildren="上架"
                unCheckedChildren="下架"
                onChange={(checked) =>
                  void handlePatchCanvas(r.id, { status: checked ? 'published' : 'hidden' })
                }
              />
            ),
          },
          {
            title: '操作',
            key: 'actions',
            width: 150,
            fixed: 'right',
            render: (_, r) => (
              <Space size={6}>
                <Button
                  type="link"
                  size="small"
                  icon={<EyeOutlined />}
                  onClick={() => openDetailDrawer(r)}
                >
                  评论与详情
                </Button>
                <Popconfirm
                  title="确认永久删除该共享画布？"
                  onConfirm={() => void handleDeleteCanvas(r.id)}
                >
                  <Button type="link" size="small" danger icon={<DeleteOutlined />}>
                    删除
                  </Button>
                </Popconfirm>
              </Space>
            ),
          },
        ]}
      />

      <DetailDrawer
        open={Boolean(viewing)}
        title={viewing ? `共享画布详情 · ${viewing.title}` : ''}
        width={580}
        onClose={() => setViewing(null)}
        sections={
          viewing
            ? [
                {
                  key: 'basic',
                  title: '作品与作者信息',
                  column: 2,
                  items: [
                    { key: 'code', label: '分享口令', children: <Typography.Text code>{viewing.share_code}</Typography.Text> },
                    { key: 'author', label: '作者', children: `${viewing.author_name}${viewing.author_phone ? ` (${viewing.author_phone})` : ''}` },
                    { key: 'cat', label: '分类 / 画幅', children: `${viewing.category} · ${viewing.aspect_ratio}` },
                    { key: 'vis', label: '可见范围', children: viewing.visibility === 'public' ? '公开广场' : '仅口令私密分享' },
                    { key: 'graph', label: '节点拓扑', children: `${viewing.node_count} 个节点 · ${viewing.connection_count} 条连线` },
                    { key: 'models', label: '涉及模型', children: viewing.models_used?.length ? viewing.models_used.join(', ') : '-' },
                    { key: 'created', label: '分享时间', children: formatBeijingDateTime(viewing.created_at) },
                    { key: 'summary', label: '创作说明', span: 2, children: viewing.summary || '-' },
                  ],
                },
              ]
            : []
        }
      >
        {viewing ? (
          <div style={{ marginTop: 16 }}>
            <Typography.Title level={5} style={{ marginBottom: 12 }}>
              {`用户评论 (${comments.length})`}
            </Typography.Title>
            {comments.length > 0 ? (
              <List
                loading={loadingComments}
                size="small"
                bordered
                dataSource={comments}
                renderItem={(c) => (
                  <List.Item
                    actions={[
                      <Popconfirm
                        key="del"
                        title="确认删除该条评论？"
                        onConfirm={() => void handleDeleteComment(viewing.id, c.id)}
                      >
                        <Button type="link" size="small" danger>
                          删除
                        </Button>
                      </Popconfirm>,
                    ]}
                  >
                    <List.Item.Meta
                      title={`${c.author_name}${c.author_phone ? ` (${c.author_phone})` : ''} · ${formatBeijingDateTime(c.created_at)}`}
                      description={c.content}
                    />
                  </List.Item>
                )}
              />
            ) : (
              <Empty image={Empty.PRESENTED_IMAGE_SIMPLE} description="暂无评论" />
            )}
          </div>
        ) : null}
      </DetailDrawer>
    </>
  );
}
