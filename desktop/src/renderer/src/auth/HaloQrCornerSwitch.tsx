import { useId } from 'react';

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
    <div className="group/corner absolute top-2.5 right-2.5 z-20 flex items-start select-none">
      <button
        type="button"
        tabIndex={-1}
        onClick={onToggle}
        className="relative mt-2 mr-1 inline-flex h-6 cursor-pointer items-center rounded-full bg-tile px-2.5 text-[11px] font-medium text-muted-foreground transition-all duration-150 group-hover/corner:-translate-x-0.5 group-hover/corner:bg-tile-hover group-hover/corner:text-foreground"
      >
        <span>{label}</span>
      </button>

      <button
        type="button"
        aria-label={ariaLabel}
        title={ariaLabel}
        onClick={onToggle}
        className="relative size-12 shrink-0 cursor-pointer rounded-tr-[12px] text-foreground/70 outline-none focus-visible:ring-2 focus-visible:ring-ring"
      >
        <svg
          aria-hidden="true"
          viewBox="0 0 64 64"
          fill="none"
          className="size-full origin-top-right transition-transform duration-150 ease-out group-hover/corner:scale-[1.04]"
        >
          <defs>
            <clipPath id={clipId}>
              <path d="M8 0H64V56L8 0Z" />
            </clipPath>
            <linearGradient id={curlGradId} x1="16" y1="16" x2="36" y2="38" gradientUnits="userSpaceOnUse">
              <stop offset="0%" stopColor="currentColor" stopOpacity="0.18" />
              <stop offset="100%" stopColor="currentColor" stopOpacity="0.04" />
            </linearGradient>
          </defs>

          <path
            d="M8 0H64V56L8 0Z"
            fill="currentColor"
            fillOpacity="0.05"
          />

          <g
            clipPath={`url(#${clipId})`}
            className="text-foreground/75 transition-colors group-hover/corner:text-foreground"
          >
            {qrActive ? (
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
              <g transform="translate(20, 6)">
                <rect x="2" y="2" width="12" height="12" rx="2" stroke="currentColor" strokeWidth="2.1" />
                <rect x="5.5" y="5.5" width="5" height="5" rx="0.8" fill="currentColor" />
                <rect x="24" y="2" width="12" height="12" rx="2" stroke="currentColor" strokeWidth="2.1" />
                <rect x="27.5" y="5.5" width="5" height="5" rx="0.8" fill="currentColor" />
                <rect x="2" y="24" width="12" height="12" rx="2" stroke="currentColor" strokeWidth="2.1" />
                <rect x="5.5" y="27.5" width="5" height="5" rx="0.8" fill="currentColor" />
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

          <path
            d="M8 0Q23.5 18.5 24.5 39.5Q45.5 40.5 64 56L8 0Z"
            fill={`url(#${curlGradId})`}
            stroke="currentColor"
            strokeOpacity="0.16"
            strokeWidth="1"
            strokeLinejoin="round"
          />
        </svg>
      </button>
    </div>
  );
}
