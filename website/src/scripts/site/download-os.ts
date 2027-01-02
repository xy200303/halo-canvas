type DesktopOS = 'win32' | 'darwin' | 'linux';

interface LiveReleaseItem {
  platform: string;
  version: string;
  download_url: string;
  is_active?: boolean;
  release_notes?: string;
  published_at?: string;
}

function detectClientOS(): DesktopOS {
  const ua = navigator.userAgent.toLowerCase();
  const plat = (navigator.platform || '').toLowerCase();
  if (ua.includes('mac') || plat.includes('mac')) return 'darwin';
  if (ua.includes('linux') && !ua.includes('android')) return 'linux';
  return 'win32';
}

function isInAppWebView(): boolean {
  const ua = navigator.userAgent.toLowerCase();
  return ua.includes('micromessenger') || ua.includes('qq/') || ua.includes('weibo');
}

export function initCopyButtons(): void {
  document.addEventListener('click', (event) => {
    const btn = (event.target as Element | null)?.closest<HTMLButtonElement>('[data-copy]');
    if (!btn) return;
    const text = btn.dataset.copy ?? '';
    if (!text) return;
    const labelEl = btn.querySelector<HTMLElement>('[data-copy-label]');
    const original = labelEl?.textContent ?? '';
    void navigator.clipboard?.writeText(text).then(() => {
      btn.setAttribute('data-copied', 'true');
      if (labelEl) labelEl.textContent = '已复制';
      window.setTimeout(() => {
        btn.removeAttribute('data-copied');
        if (labelEl) labelEl.textContent = original;
      }, 1800);
    });
  });
}

export function initSmartDownload(): void {
  if (isInAppWebView()) {
    const banner = document.querySelector<HTMLElement>('[data-inapp-tip]');
    if (banner) banner.hidden = false;
  }

  const os = detectClientOS();
  const osLabels: Record<DesktopOS, string> = {
    win32: 'Windows x64 版',
    darwin: 'macOS Apple Silicon 版',
    linux: 'Linux AppImage 版',
  };

  // Highlight visitor's detected OS card & update smart primary CTA buttons
  document.querySelectorAll<HTMLElement>('[data-platform-card]').forEach((card) => {
    const isMatch = card.dataset.platformCard === os;
    card.setAttribute('data-recommended', String(isMatch));
    const badge = card.querySelector<HTMLElement>('[data-os-match-badge]');
    if (badge) badge.hidden = !isMatch;
  });

  const applyPrimaryLink = (url: string, version: string, fileName?: string) => {
    document.querySelectorAll<HTMLAnchorElement>('[data-smart-download]').forEach((anchor) => {
      const urlAttr = anchor.getAttribute(`data-url-${os}`);
      const targetUrl = url || urlAttr;
      if (targetUrl) anchor.href = targetUrl;
      const textSlot = anchor.querySelector<HTMLElement>('[data-smart-download-label]');
      if (textSlot) {
        textSlot.textContent = `下载 ${osLabels[os]} v${version}`;
      }
    });
    const subMeta = document.querySelector<HTMLElement>('[data-smart-download-meta]');
    if (subMeta && fileName) {
      subMeta.textContent = `已自动匹配你的当前系统 · ${fileName}`;
    }
  };

  const defaultCard = document.querySelector<HTMLElement>(`[data-platform-card="${os}"]`);
  applyPrimaryLink(
    defaultCard?.dataset.defaultUrl ?? '',
    defaultCard?.dataset.defaultVersion ?? '0.1.0',
    defaultCard?.dataset.defaultFile ?? '',
  );

  // Progressively hydrate latest release links from live backend API (/api/v1/app/check-update) when served on same origin
  const hydratePlatform = async (platform: DesktopOS) => {
    try {
      const resp = await fetch(`/api/v1/app/check-update?platform=${platform}`, {
        headers: { Accept: 'application/json' },
      });
      if (!resp.ok) return;
      const json = (await resp.json()) as {
        ok?: boolean;
        data?: { releases?: LiveReleaseItem[] };
      };
      const releases = Array.isArray(json?.data?.releases) ? json.data.releases : [];
      const latest = releases.find(
        (item) =>
          Boolean(item?.version) &&
          Boolean(item?.download_url) &&
          item.is_active !== false &&
          typeof item.platform === 'string' &&
          item.platform.trim().toLowerCase() === platform &&
          /^https?:\/\//i.test(item.download_url.trim()),
      );
      if (!latest?.version || !latest?.download_url) return;

      const card = document.querySelector<HTMLElement>(`[data-platform-card="${platform}"]`);
      if (card) {
        const verEl = card.querySelector<HTMLElement>('[data-release-version]');
        if (verEl) verEl.textContent = `v${latest.version.replace(/^v/i, '')}`;
        const linkEl = card.querySelector<HTMLAnchorElement>('[data-release-primary-link]');
        if (linkEl) linkEl.href = latest.download_url;
        const noteEl = card.querySelector<HTMLElement>('[data-release-note]');
        if (noteEl && latest.release_notes?.trim()) {
          noteEl.textContent = latest.release_notes.trim();
        }
      }
      if (platform === os) {
        const cleanVer = latest.version.replace(/^v/i, '');
        const file = latest.download_url.split('/').pop() || '';
        applyPrimaryLink(latest.download_url, cleanVer, file);
      }
    } catch {
      // Offline or standalone static hosting without backend: gracefully keep baked-in GitHub Release links
    }
  };

  if (
    document.querySelector('[data-smart-download]') ||
    document.querySelector('[data-platform-card]')
  ) {
    for (const p of ['win32', 'darwin', 'linux'] as const) {
      void hydratePlatform(p);
    }
  }
}
