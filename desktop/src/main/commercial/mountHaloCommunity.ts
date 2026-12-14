import express, { type Express } from 'express';
import type { SqliteCommercialStore } from './SqliteCommercialStore';

export interface CommunityGatewayDeps {
  sqliteStore: SqliteCommercialStore;
  getLocalGatewayUrl: () => string;
  cloudFetchJson: (
    baseUrl: string,
    endpoint: string,
    options?: {
      method?: string;
      token?: string;
      locale?: string;
      body?: unknown;
      timeoutMs?: number;
    },
  ) => Promise<unknown>;
  uploadMediaViaBackend: (
    sqliteStore: SqliteCommercialStore,
    rawBytes: Uint8Array,
    rawContentType: string,
  ) => Promise<string>;
  sendError: (
    res: { status: (code: number) => { json: (payload: unknown) => void } },
    error: unknown,
    sqliteStore: SqliteCommercialStore,
    clearSessionOn401?: boolean,
  ) => void;
}

async function resolveCoverUrlFromLocalAsset(
  deps: CommunityGatewayDeps,
  coverStorageKey: string,
): Promise<string> {
  const key = coverStorageKey.trim();
  if (!key) return '';
  const base = deps.getLocalGatewayUrl().replace(/\/+$/, '');
  for (const collection of ['previews', 'images'] as const) {
    try {
      const resp = await fetch(
        `${base}/api/assets/${collection}/${encodeURIComponent(key)}`,
        { signal: AbortSignal.timeout(5000) },
      );
      if (!resp.ok) continue;
      const buf = new Uint8Array(await resp.arrayBuffer());
      if (buf.byteLength === 0 || buf.byteLength > 8 * 1024 * 1024) continue;
      const ct = resp.headers.get('content-type') || 'image/webp';
      return await deps.uploadMediaViaBackend(deps.sqliteStore, buf, ct);
    } catch {
      // Best-effort thumbnail upload; fall back to topology preview if unavailable
    }
  }
  return '';
}

export function mountHaloCommunityRoutes(app: Express, deps: CommunityGatewayDeps): void {
  const { sqliteStore, cloudFetchJson, sendError } = deps;

  app.get('/api/halo/community/canvases', async (req, res) => {
    try {
      const st = sqliteStore.readState();
      const qs = new URLSearchParams();
      for (const field of ['sort', 'category', 'q', 'page', 'page_size'] as const) {
        const val = typeof req.query[field] === 'string' ? req.query[field].trim() : '';
        if (val) qs.set(field, val);
      }
      const querySuffix = qs.toString() ? `?${qs.toString()}` : '';
      const data = await cloudFetchJson(
        st.cloudApiBase,
        `/api/v1/community/canvases${querySuffix}`,
        {
          token: st.accessToken || undefined,
          locale: st.locale,
        },
      );
      res.json({ ok: true, data });
    } catch (error) {
      sendError(res, error, sqliteStore, false);
    }
  });

  app.get('/api/halo/community/canvases/:id', async (req, res) => {
    try {
      const st = sqliteStore.readState();
      const data = await cloudFetchJson(
        st.cloudApiBase,
        `/api/v1/community/canvases/${encodeURIComponent(req.params.id)}`,
        {
          token: st.accessToken || undefined,
          locale: st.locale,
        },
      );
      res.json({ ok: true, data });
    } catch (error) {
      sendError(res, error, sqliteStore, false);
    }
  });

  app.get('/api/halo/community/canvases/:id/comments', async (req, res) => {
    try {
      const st = sqliteStore.readState();
      const data = await cloudFetchJson(
        st.cloudApiBase,
        `/api/v1/community/canvases/${encodeURIComponent(req.params.id)}/comments`,
        {
          token: st.accessToken || undefined,
          locale: st.locale,
        },
      );
      res.json({ ok: true, data });
    } catch (error) {
      sendError(res, error, sqliteStore, false);
    }
  });

  app.post(
    '/api/halo/community/canvases',
    express.json({ limit: '16mb' }),
    async (req, res) => {
      try {
        const st = sqliteStore.readState();
        if (!st.accessToken) throw new Error('请先登录哈喽画布账号后再分享画布');

        let coverUrl = typeof req.body?.cover_url === 'string' ? req.body.cover_url.trim() : '';
        const coverStorageKey =
          typeof req.body?.cover_storage_key === 'string'
            ? req.body.cover_storage_key.trim()
            : '';
        if (!coverUrl && coverStorageKey) {
          coverUrl = await resolveCoverUrlFromLocalAsset(deps, coverStorageKey);
        }

        const data = await cloudFetchJson(st.cloudApiBase, '/api/v1/community/canvases', {
          method: 'POST',
          token: st.accessToken,
          locale: st.locale,
          timeoutMs: 15000,
          body: {
            source_project_id: req.body?.source_project_id ?? '',
            title: req.body?.title ?? '',
            summary: req.body?.summary ?? '',
            category: req.body?.category ?? '电商广告',
            aspect_ratio: req.body?.aspect_ratio ?? '9:16',
            cover_url: coverUrl,
            visibility: req.body?.visibility === 'unlisted' ? 'unlisted' : 'public',
            canvas_snapshot: req.body?.canvas_snapshot ?? {},
          },
        });
        res.json({ ok: true, data });
      } catch (error) {
        sendError(res, error, sqliteStore, true);
      }
    },
  );

  app.delete('/api/halo/community/canvases/:id', async (req, res) => {
    try {
      const st = sqliteStore.readState();
      if (!st.accessToken) throw new Error('请先登录账号');
      const data = await cloudFetchJson(
        st.cloudApiBase,
        `/api/v1/community/canvases/${encodeURIComponent(req.params.id)}`,
        {
          method: 'DELETE',
          token: st.accessToken,
          locale: st.locale,
        },
      );
      res.json({ ok: true, data });
    } catch (error) {
      sendError(res, error, sqliteStore, true);
    }
  });

  app.post('/api/halo/community/canvases/:id/like', async (req, res) => {
    try {
      const st = sqliteStore.readState();
      if (!st.accessToken) throw new Error('请先登录账号后再点赞');
      const data = await cloudFetchJson(
        st.cloudApiBase,
        `/api/v1/community/canvases/${encodeURIComponent(req.params.id)}/like`,
        {
          method: 'POST',
          token: st.accessToken,
          locale: st.locale,
        },
      );
      res.json({ ok: true, data });
    } catch (error) {
      sendError(res, error, sqliteStore, true);
    }
  });

  app.post('/api/halo/community/canvases/:id/remix', async (req, res) => {
    try {
      const st = sqliteStore.readState();
      if (!st.accessToken) throw new Error('请先登录账号后再复刻同款画布');
      const data = await cloudFetchJson(
        st.cloudApiBase,
        `/api/v1/community/canvases/${encodeURIComponent(req.params.id)}/remix`,
        {
          method: 'POST',
          token: st.accessToken,
          locale: st.locale,
        },
      );
      res.json({ ok: true, data });
    } catch (error) {
      sendError(res, error, sqliteStore, true);
    }
  });

  app.post('/api/halo/community/canvases/:id/comments', async (req, res) => {
    try {
      const st = sqliteStore.readState();
      if (!st.accessToken) throw new Error('请先登录账号后再发表评论');
      const data = await cloudFetchJson(
        st.cloudApiBase,
        `/api/v1/community/canvases/${encodeURIComponent(req.params.id)}/comments`,
        {
          method: 'POST',
          token: st.accessToken,
          locale: st.locale,
          body: {
            content: req.body?.content ?? '',
            parent_id: req.body?.parent_id ?? '',
          },
        },
      );
      res.json({ ok: true, data });
    } catch (error) {
      sendError(res, error, sqliteStore, true);
    }
  });

  app.delete('/api/halo/community/canvases/:id/comments/:commentId', async (req, res) => {
    try {
      const st = sqliteStore.readState();
      if (!st.accessToken) throw new Error('请先登录账号');
      const data = await cloudFetchJson(
        st.cloudApiBase,
        `/api/v1/community/canvases/${encodeURIComponent(req.params.id)}/comments/${encodeURIComponent(req.params.commentId)}`,
        {
          method: 'DELETE',
          token: st.accessToken,
          locale: st.locale,
        },
      );
      res.json({ ok: true, data });
    } catch (error) {
      sendError(res, error, sqliteStore, true);
    }
  });
}
