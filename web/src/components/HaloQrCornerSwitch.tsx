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
  const clipId = `halo-adm-corner-reveal-${uid}`;
  const curlGradId = `halo-adm-corner-curl-${uid}`;

  return (
    <div className="halo-qr-corner-wrap">
      <button type="button" tabIndex={-1} className="halo-qr-corner-callout" onClick={onToggle}>
        <span>{label}</span>
      </button>

      <button
        type="button"
        aria-label={ariaLabel}
        title={ariaLabel}
        className="halo-qr-corner-btn"
        onClick={onToggle}
      >
        <svg aria-hidden="true" viewBox="0 0 64 64" fill="none">
          <defs>
            <clipPath id={clipId}>
              <path d="M8 0H64V56L8 0Z" />
            </clipPath>
            <linearGradient id={curlGradId} x1="16" y1="16" x2="36" y2="38" gradientUnits="userSpaceOnUse">
              <stop offset="0%" stopColor="currentColor" stopOpacity="0.20" />
              <stop offset="100%" stopColor="currentColor" stopOpacity="0.06" />
            </linearGradient>
          </defs>

          <path d="M8 0H64V56L8 0Z" fill="currentColor" fillOpacity="0.06" />

          <g clipPath={`url(#${clipId})`} opacity="0.82">
            {qrActive ? (
              <g transform="translate(22, 8)">
                <rect x="1.5" y="2" width="31" height="22" rx="3.5" stroke="currentColor" strokeWidth="2.1" />
                <circle cx="11" cy="13" r="1.7" fill="currentColor" />
                <circle cx="17" cy="13" r="1.7" fill="currentColor" />
                <circle cx="23" cy="13" r="1.7" fill="currentColor" />
                <path d="M12 28.5H22M17 24V28.5" stroke="currentColor" strokeWidth="2.1" strokeLinecap="round" />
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
            d="M8 0Q23 19 23.5 40.5Q45 41 64 56L8 0Z"
            fill="#000000"
            fillOpacity="0.09"
            transform="translate(-1, 1.5)"
          />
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
