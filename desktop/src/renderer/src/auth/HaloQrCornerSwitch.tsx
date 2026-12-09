import { useId } from 'react';

/**
 * Industry-standard SaaS Top-Right Corner Switcher (Feishu / DingTalk / Aliyun / JsDesign pattern):
 * 1. Floating beak callout badge ("微信扫码" <-> "密码登录") on the left;
 * 2. 45° diagonal half-revealed QR matrix (or Desktop terminal in QR mode) peeking out from the corner;
 * 3. Sculpted 3D dog-ear page-curl flap along the diagonal crease.
 */
export function HaloQrCornerSwitch({
  qrActive,
  label,
  ariaLabel,
  onToggle,
}: {
  qrActive: boolean;
  label: string;
  ariaLabel: string;
  onToggle: () => void;
}) {
  const uid = useId().replace(/:/g, '');
  const clipId = `halo-corner-reveal-${uid}`;
  const curlGradId = `halo-corner-curl-${uid}`;

  return (
    <div className="group/corner absolute top-0 right-0 z-20 flex items-start select-none">
      {/* Floating Speech Callout Pill with Right-Pointing Beak */}
      <button
        type="button"
        tabIndex={-1}
        onClick={onToggle}
        className="relative mt-3.5 mr-1.5 inline-flex h-7 cursor-pointer items-center rounded-[8px] border border-border/85 bg-foreground/[0.045] px-2.5 text-xs font-medium text-muted-foreground shadow-2xs transition-all duration-200 group-hover/corner:-translate-x-0.5 group-hover/corner:border-foreground/30 group-hover/corner:text-foreground dark:border-white/[0.11] dark:bg-white/[0.055] dark:group-hover/corner:border-white/[0.22]"
      >
        <span>{label}</span>
        <span
          aria-hidden="true"
          className="absolute -right-[4px] top-1/2 size-[7px] -translate-y-1/2 rotate-45 border-t border-r border-border/85 bg-card transition-colors group-hover/corner:border-foreground/30 dark:border-white/[0.11] dark:bg-[#1d1d20] dark:group-hover/corner:border-white/[0.22]"
        />
      </button>

      {/* 64x64 45° Half-Revealed QR / Terminal + 3D Dog-Ear Page-Curl Fold */}
      <button
        type="button"
        aria-label={ariaLabel}
        title={ariaLabel}
        onClick={onToggle}
        className="relative size-[64px] shrink-0 cursor-pointer text-foreground/80 outline-none focus-visible:ring-2 focus-visible:ring-foreground/30"
      >
        <svg
          aria-hidden="true"
          viewBox="0 0 64 64"
          fill="none"
          className="size-full origin-top-right transition-transform duration-200 ease-out group-hover/corner:scale-[1.05]"
        >
          <defs>
            {/* Upper-right triangle above the page-curl crease (8,0)->(64,56) */}
            <clipPath id={clipId}>
              <path d="M8 0H64V56L8 0Z" />
            </clipPath>
            <linearGradient id={curlGradId} x1="16" y1="16" x2="36" y2="38" gradientUnits="userSpaceOnUse">
              <stop offset="0%" stopColor="currentColor" stopOpacity="0.22" />
              <stop offset="100%" stopColor="currentColor" stopOpacity="0.06" />
            </linearGradient>
          </defs>

          {/* Recessed backing layer behind the peeled corner */}
          <path
            d="M8 0H64V56L8 0Z"
            fill="currentColor"
            fillOpacity="0.06"
            className="transition-opacity group-hover/corner:fill-opacity-10"
          />

          {/* Half-Revealed Graphics Clipped Strictly Along the 45° Diagonal */}
          <g clipPath={`url(#${clipId})`} className="text-foreground/75 transition-colors group-hover/corner:text-foreground">
            {qrActive ? (
              /* Half-Revealed Desktop Monitor + Password Dots */
              <g transform="translate(22, 8)">
                <rect
                  x="1.5"
                  y="2"
                  width="31"
                  height="22"
                  rx="3.5"
                  stroke="currentColor"
                  strokeWidth="2.1"
                />
                <circle cx="11" cy="13" r="1.7" fill="currentColor" />
                <circle cx="17" cy="13" r="1.7" fill="currentColor" />
                <circle cx="23" cy="13" r="1.7" fill="currentColor" />
                <path
                  d="M12 28.5H22M17 24V28.5"
                  stroke="currentColor"
                  strokeWidth="2.1"
                  strokeLinecap="round"
                />
              </g>
            ) : (
              /* Half-Revealed Authentic QR Finder Matrix (Top-Left, Top-Right, Bottom-Left + Data Modules) */
              <g transform="translate(20, 6)">
                {/* Top-left finder */}
                <rect x="2" y="2" width="12" height="12" rx="2" stroke="currentColor" strokeWidth="2.1" />
                <rect x="5.5" y="5.5" width="5" height="5" rx="0.8" fill="currentColor" />
                {/* Top-right finder */}
                <rect x="24" y="2" width="12" height="12" rx="2" stroke="currentColor" strokeWidth="2.1" />
                <rect x="27.5" y="5.5" width="5" height="5" rx="0.8" fill="currentColor" />
                {/* Bottom-left finder (diagonally sliced!) */}
                <rect x="2" y="24" width="12" height="12" rx="2" stroke="currentColor" strokeWidth="2.1" />
                <rect x="5.5" y="27.5" width="5" height="5" rx="0.8" fill="currentColor" />
                {/* Precision QR data modules */}
                <rect x="17" y="3" width="3.2" height="3.2" rx="0.6" fill="currentColor" />
                <rect x="17" y="9.5" width="3.2" height="4.5" rx="0.6" fill="currentColor" />
                <rect x="17" y="17" width="4" height="4" rx="0.7" fill="currentColor" />
                <rect x="24" y="17" width="4" height="4" rx="0.7" fill="currentColor" />
                <rect x="31.5" y="17" width="4.5" height="4" rx="0.7" fill="currentColor" />
                <rect x="24" y="24" width="4.5" height="4.5" rx="0.7" fill="currentColor" />
                <rect x="31.5" y="24" width="4.5" height="8.5" rx="0.7" fill="currentColor" />
                <rect x="17" y="24" width="3.5" height="8" rx="0.6" fill="currentColor" />
              </g>
            )}
          </g>

          {/* Soft Drop Shadow Under the Curled Flap */}
          <path
            d="M8 0Q23 19 23.5 40.5Q45 41 64 56L8 0Z"
            fill="#000000"
            fillOpacity="0.10"
            transform="translate(-1, 1.5)"
          />

          {/* 3D Dog-Ear Page-Curl Underside Flap */}
          <path
            d="M8 0Q23.5 18.5 24.5 39.5Q45.5 40.5 64 56L8 0Z"
            fill={`url(#${curlGradId})`}
            stroke="currentColor"
            strokeOpacity="0.22"
            strokeWidth="1"
            strokeLinejoin="round"
          />
        </svg>
      </button>
    </div>
  );
}

/**
 * Deterministic 21x21 Version-1 QR Matrix SVG used when previewing WeChat QR scan in local dev sandbox
 * before production WECHAT_WEB_APP_ID credentials are configured.
 */
export function HaloSandboxQrSvg({ seed }: { seed: string }) {
  let hash = 2166136261;
  for (let i = 0; i < seed.length; i += 1) {
    hash ^= seed.charCodeAt(i);
    hash = Math.imul(hash, 16777619);
  }

  const isFinderZone = (r: number, c: number) =>
    (r <= 7 && c <= 7) || (r <= 7 && c >= 13) || (r >= 13 && c <= 7);
  const isCenterLogoZone = (r: number, c: number) => r >= 8 && r <= 12 && c >= 8 && c <= 12;

  const cells: Array<{ r: number; c: number }> = [];
  for (let r = 0; r < 21; r += 1) {
    for (let c = 0; c < 21; c += 1) {
      if (isFinderZone(r, c) || isCenterLogoZone(r, c)) continue;
      if (r === 6 || c === 6) {
        if ((r + c) % 2 === 0) cells.push({ r, c });
        continue;
      }
      const bit = ((hash >>> ((r * 7 + c * 13) % 24)) ^ (r * 31 + c * 17)) & 1;
      if (bit === 1) cells.push({ r, c });
    }
  }

  const renderFinder = (x: number, y: number) => (
    <g key={`${x}-${y}`} transform={`translate(${x * 8}, ${y * 8})`}>
      <rect x="0.6" y="0.6" width="54.8" height="54.8" rx="9" stroke="#18181b" strokeWidth="6.8" fill="none" />
      <rect x="16" y="16" width="24" height="24" rx="4" fill="#18181b" />
    </g>
  );

  return (
    <svg viewBox="0 0 168 168" className="size-[168px]" aria-label="微信扫码二维码">
      {renderFinder(0, 0)}
      {renderFinder(14, 0)}
      {renderFinder(0, 14)}
      {cells.map(({ r, c }) => (
        <rect
          key={`${r}-${c}`}
          x={c * 8 + 0.8}
          y={r * 8 + 0.8}
          width="6.4"
          height="6.4"
          rx="1.6"
          fill="#18181b"
        />
      ))}
      {/* Center Brand Badge */}
      <rect x="65" y="65" width="38" height="38" rx="9" fill="#ffffff" stroke="#e4e4e7" strokeWidth="1.5" />
      <g transform="translate(71, 71) scale(0.406)" fill="#18181b">
        <path d="M51.25 19.11A23 23 0 1 0 51.25 44.89A18.2 18.2 0 1 1 51.25 19.11Z" />
        <path d="M37.3 21.3Q39.8 18.8 42.3 21.3L50.5 29.5Q53 32 50.5 34.5L42.3 42.7Q39.8 45.2 37.3 42.7L29.1 34.5Q26.6 32 29.1 29.5Z" />
      </g>
    </svg>
  );
}
