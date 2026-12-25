import type { ReactNode } from 'react';
import { useTranslation } from 'react-i18next';
import { HaloAdminLogo } from '@/components/HaloAdminLogo';
import './auth.css';

function Horizon() {
  return (
    <svg className="auth-horizon" viewBox="0 0 640 470" preserveAspectRatio="none" fill="none" aria-hidden="true">
      <defs>
        <linearGradient id="crest" x1="0" y1="0" x2="1" y2=".1">
          <stop stopColor="currentColor" stopOpacity=".28" />
          <stop offset=".56" stopColor="currentColor" />
          <stop offset="1" stopColor="currentColor" stopOpacity=".6" />
        </linearGradient>
        <path id="spark" d="M0 -30 C4 -8 7 -5 25 0 C7 5 4 8 0 30 C-4 8 -7 5 -25 0 C-7 -5 -4 -8 0 -30Z" />
      </defs>
      <g fill="currentColor">
        <use href="#spark" transform="translate(372 105)" />
        <use href="#spark" transform="translate(413 74) scale(.39)" opacity=".7" />
        <use href="#spark" transform="translate(338 142) scale(.29)" opacity=".8" />
      </g>
      <g stroke="url(#crest)" strokeWidth="1.1">
        {Array.from({ length: 52 }, (_, i) => (
          <path
            key={i}
            opacity={0.85 - i * 0.012}
            d={
              'M-10 ' +
              (155 + i * 6) +
              ' C180 ' +
              (115 + i * 4) +
              ' 230 ' +
              (430 - i * 2) +
              ' 430 ' +
              (215 + i * 4) +
              ' S680 ' +
              (110 + i * 8) +
              ' 730 ' +
              (135 + i * 6)
            }
          />
        ))}
      </g>
      <g stroke="currentColor" strokeWidth="1" opacity=".32">
        {Array.from({ length: 32 }, (_, i) => (
          <path
            key={i}
            d={
              'M-10 ' +
              (296 + i * 6) +
              ' Q170 ' +
              (44 + i * 11) +
              ' 356 ' +
              (227 + i * 6) +
              ' T680 ' +
              (175 + i * 8)
            }
          />
        ))}
      </g>
    </svg>
  );
}

export function AuthLayout({ children, controls }: { children: ReactNode; controls: ReactNode }) {
  const { t } = useTranslation();
  return (
    <div className="auth-shell">
      <header className="auth-header">
        <div className="flex min-w-0 items-center gap-2.5">
          <HaloAdminLogo size={34} />
          <span className="truncate text-lg font-semibold tracking-tight">{t('brand.name')}</span>
        </div>
        {controls}
      </header>
      <aside className="auth-cover">
        <div className="auth-intro">
          <p>{t('auth.heroHeading')}</p>
          <span>{t('auth.heroDesc')}</span>
        </div>
        <Horizon />
      </aside>
      <main className="auth-main">
        <div className="w-full min-w-0 max-w-[376px]">{children}</div>
      </main>
    </div>
  );
}
