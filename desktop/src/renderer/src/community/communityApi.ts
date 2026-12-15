import { nanoid } from 'nanoid';
import type { CanvasConnection, CanvasNodeData } from '@infinite-canvas/shared/canvas/schema/canvas';
import { useCanvasStore } from '@workbench/stores/canvas/use-canvas-store';
import { haloLocalApi } from '../api/client';

export type CommunityCategory = '电商广告' | '短剧漫剧' | '真人口播' | '品牌视觉';
export type CommunitySort = 'featured' | 'latest' | 'popular' | 'mine';

export const COMMUNITY_CATEGORIES: ReadonlyArray<CommunityCategory> = [
  '电商广告',
  '短剧漫剧',
  '真人口播',
  '品牌视觉',
];

export interface CommunityPreviewNode {
  id: string;
  type: string;
  title: string;
  x: number;
  y: number;
  width: number;
  height: number;
}

export interface CommunityPreviewEdge {
  from_node_id: string;
  to_node_id: string;
}

export interface CommunityCanvasSnapshot {
  id?: string;
  title?: string;
  schemaVersion?: number;
  nodes?: CanvasNodeData[];
  connections?: CanvasConnection[];
}

export interface CommunityCanvasItem {
  id: string;
  share_code: string;
  source_project_id?: string;
  author_name: string;
  is_official: boolean;
  title: string;
  summary: string;
  category: string;
  aspect_ratio: string;
  cover_url?: string;
  node_count: number;
  connection_count: number;
  models_used: string[];
  preview_nodes: CommunityPreviewNode[];
  preview_edges: CommunityPreviewEdge[];
  canvas_snapshot?: CommunityCanvasSnapshot;
  visibility: 'public' | 'unlisted';
  status: 'published' | 'hidden';
  is_featured: boolean;
  like_count: number;
  comment_count: number;
  remix_count: number;
  liked_by_me: boolean;
  is_mine: boolean;
  created_at: string;
  updated_at: string;
}

export interface CommunityCommentItem {
  id: string;
  canvas_id: string;
  author_name: string;
  content: string;
  parent_id?: string;
  can_delete: boolean;
  created_at: string;
}

export interface CommunityPageResponse {
  list: CommunityCanvasItem[];
  total: number;
  page: number;
  page_size: number;
}

export async function fetchCommunityCanvases(params: {
  sort?: CommunitySort;
  category?: string;
  q?: string;
  page?: number;
  pageSize?: number;
}): Promise<CommunityPageResponse> {
  const qs = new URLSearchParams();
  if (params.sort) qs.set('sort', params.sort);
  if (params.category && params.category !== '全部') qs.set('category', params.category);
  if (params.q?.trim()) qs.set('q', params.q.trim());
  qs.set('page', String(params.page ?? 1));
  qs.set('page_size', String(params.pageSize ?? 24));
  return haloLocalApi<CommunityPageResponse>(`/api/cloud/v1/community/canvases?${qs.toString()}`);
}

export async function fetchCommunityCanvasDetail(
  idOrShareCode: string,
): Promise<CommunityCanvasItem> {
  return haloLocalApi<CommunityCanvasItem>(
    `/api/cloud/v1/community/canvases/${encodeURIComponent(idOrShareCode.trim())}`,
  );
}

export async function publishCommunityCanvas(payload: {
  source_project_id: string;
  title: string;
  summary: string;
  category: string;
  aspect_ratio: string;
  visibility: 'public' | 'unlisted';
  cover_storage_key?: string;
  canvas_snapshot: unknown;
}): Promise<CommunityCanvasItem> {
  let coverUrl = '';
  if (payload.cover_storage_key?.trim()) {
    const up = await haloLocalApi<{ cover_url?: string }>('/api/halo/community/upload-cover', {
      method: 'POST',
      body: { cover_storage_key: payload.cover_storage_key.trim() },
    }).catch(() => ({ cover_url: '' }));
    coverUrl = up.cover_url || '';
  }
  return haloLocalApi<CommunityCanvasItem>('/api/cloud/v1/community/canvases', {
    method: 'POST',
    body: {
      source_project_id: payload.source_project_id,
      title: payload.title,
      summary: payload.summary,
      category: payload.category,
      aspect_ratio: payload.aspect_ratio,
      cover_url: coverUrl,
      visibility: payload.visibility,
      canvas_snapshot: payload.canvas_snapshot,
    },
  });
}

export async function unpublishCommunityCanvas(id: string): Promise<void> {
  await haloLocalApi(`/api/cloud/v1/community/canvases/${encodeURIComponent(id)}`, {
    method: 'DELETE',
  });
}

export async function toggleCommunityCanvasLike(
  id: string,
): Promise<{ liked: boolean; like_count: number }> {
  return haloLocalApi<{ liked: boolean; like_count: number }>(
    `/api/cloud/v1/community/canvases/${encodeURIComponent(id)}/like`,
    { method: 'POST' },
  );
}

export async function recordAndFetchCommunityRemix(
  idOrShareCode: string,
): Promise<CommunityCanvasItem> {
  return haloLocalApi<CommunityCanvasItem>(
    `/api/cloud/v1/community/canvases/${encodeURIComponent(idOrShareCode.trim())}/remix`,
    { method: 'POST' },
  );
}

export async function fetchCommunityComments(canvasId: string): Promise<CommunityCommentItem[]> {
  return haloLocalApi<CommunityCommentItem[]>(
    `/api/cloud/v1/community/canvases/${encodeURIComponent(canvasId)}/comments`,
  );
}

export async function postCommunityComment(
  canvasId: string,
  content: string,
  parentId?: string,
): Promise<CommunityCommentItem> {
  return haloLocalApi<CommunityCommentItem>(
    `/api/cloud/v1/community/canvases/${encodeURIComponent(canvasId)}/comments`,
    {
      method: 'POST',
      body: { content, parent_id: parentId ?? '' },
    },
  );
}

export async function removeCommunityComment(
  canvasId: string,
  commentId: string,
): Promise<void> {
  await haloLocalApi(
    `/api/cloud/v1/community/canvases/${encodeURIComponent(canvasId)}/comments/${encodeURIComponent(commentId)}`,
    { method: 'DELETE' },
  );
}

/**
 * Clones a sanitized CommunityCanvasSnapshot into a brand-new local infinite canvas project,
 * remapping node & connection IDs cleanly so multiple remixes never collide.
 */
export function cloneCommunitySnapshotToLocalProject(item: CommunityCanvasItem): string {
  const snap = item.canvas_snapshot;
  const rawNodes = Array.isArray(snap?.nodes) ? snap.nodes : [];
  const rawConnections = Array.isArray(snap?.connections) ? snap.connections : [];

  const idMap = new Map<string, string>();
  const clonedNodes: CanvasNodeData[] = rawNodes.map((n, index) => {
    const oldId = String(n.id || `node-${index}`);
    const nextId = nanoid();
    idMap.set(oldId, nextId);
    return {
      id: nextId,
      type: n.type || 'image',
      title: n.title || `节点 ${index + 1}`,
      position: {
        x: Number.isFinite(n.position?.x) ? n.position.x : 120 + index * 320,
        y: Number.isFinite(n.position?.y) ? n.position.y : 160,
      },
      width: Number.isFinite(n.width) && n.width > 0 ? n.width : 280,
      height: Number.isFinite(n.height) && n.height > 0 ? n.height : 220,
      metadata: {
        ...(n.metadata ?? {}),
        status: 'idle',
      },
    };
  });

  const clonedConnections: CanvasConnection[] = rawConnections
    .map((c) => {
      const fromNodeId = idMap.get(c.fromNodeId);
      const toNodeId = idMap.get(c.toNodeId);
      if (!fromNodeId || !toNodeId) return null;
      return {
        id: nanoid(),
        fromNodeId,
        toNodeId,
      };
    })
    .filter((c): c is CanvasConnection => c !== null);

  return useCanvasStore.getState().importProject({
    title: `${item.title} · 同款`,
    nodes: clonedNodes,
    connections: clonedConnections,
    backgroundMode: 'dots',
    viewport: { x: 40, y: 40, k: 0.72 },
  });
}

export function buildCommunityShareCopyText(item: {
  title: string;
  share_code: string;
}): string {
  return `【哈喽画布】分享画布《${item.title}》，打开客户端按 Ctrl+K 输入口令 ${item.share_code} 即可一键做同款`;
}
