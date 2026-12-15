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
