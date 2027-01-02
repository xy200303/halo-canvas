import { MonitorIcon, MoonIcon, SunIcon } from 'lucide-react';
import { motion } from 'motion/react';
import { useState } from 'react';
import { useTranslation } from 'react-i18next';
import { Button } from '@/components/ui/button';
import { Select } from '@/components/ui/select';
import { useAdminStore } from '@/stores/useAdminStore';
import { PaletteMenu } from './PaletteMenu';
import { SidePanelModal } from './SidePanelModal';

export function PreferencesModal({ onClose }: { onClose: () => void }) {
  const { t } = useTranslation();
  const locale = useAdminStore((s) => s.locale);
  const colorScheme = useAdminStore((s) => s.colorScheme);
  const setLocale = useAdminStore((s) => s.setLocale);
  const setColorScheme = useAdminStore((s) => s.setColorScheme);

  const [active, setActive] = useState<'interface'>('interface');
  const sections = [{ key: 'interface' as const, icon: <MonitorIcon />, label: t('settingsModal.interface') }];

  return (
    <SidePanelModal
      compact
      title={t('settingsModal.title')}
      active={active}
      sections={sections}
      onSelect={setActive}
      onClose={onClose}
    >
      <div className="grid gap-6">
        <h3 className="m-0 text-base font-semibold">{t('settingsModal.interface')}</h3>
        <div className="flex flex-wrap items-center justify-between gap-3">
          <div>
            <strong className="text-sm font-semibold">{t('settingsModal.appearanceLabel')}</strong>
            <p className="m-0 mt-1 text-sm text-muted-foreground">{t('settingsModal.appearanceDesc')}</p>
          </div>
          <div className="flex gap-1 rounded-xl bg-muted p-1" role="group" aria-label={t('settingsModal.appearanceLabel')}>
            {(['light', 'dark'] as const).map((value) => {
              const selected = colorScheme === value;
              return (
                <Button
                  key={value}
                  variant="ghost"
                  className="relative hover:bg-transparent aria-pressed:text-foreground pointer-fine:min-h-9"
                  aria-pressed={selected}
                  onClick={() => setColorScheme(value)}
                >
                  {selected && (
                    <motion.span
                      layoutId="halo-preferences-theme-pill"
                      transition={{ type: 'spring', stiffness: 500, damping: 38 }}
                      className="pointer-events-none absolute inset-0 rounded-lg bg-background shadow-sm dark:bg-[color-mix(in_srgb,var(--foreground)_11%,var(--muted))] dark:ring-1 dark:ring-white/10"
                    />
                  )}
                  <span className="relative z-1 inline-flex items-center gap-2">
                    {value === 'light' ? <SunIcon /> : <MoonIcon />}
                    {t(value === 'light' ? 'settingsModal.light' : 'settingsModal.dark')}
                  </span>
                </Button>
              );
            })}
          </div>
        </div>
        <div className="flex flex-wrap items-center justify-between gap-3 border-0 border-t border-solid border-border pt-6">
          <div>
            <strong className="text-sm font-semibold">{t('palette.title')}</strong>
            <p className="m-0 mt-1 text-sm text-muted-foreground">{t('palette.desc')}</p>
          </div>
          <PaletteMenu showName />
        </div>
        <div className="flex flex-wrap items-center justify-between gap-3 border-0 border-t border-solid border-border pt-6">
          <div>
            <label className="text-sm font-semibold" htmlFor="ui-language">
              {t('settingsModal.languageLabel')}
            </label>
            <p className="m-0 mt-1 text-sm text-muted-foreground">{t('settingsModal.languageDesc')}</p>
          </div>
          <Select
            id="ui-language"
            className="w-40"
            value={locale}
            options={[
              { value: 'zh-CN', label: t('common.langZh') },
              { value: 'en-US', label: t('common.langEn') },
            ]}
            onValueChange={(next) => setLocale(next === 'en-US' ? 'en-US' : 'zh-CN')}
          />
        </div>
      </div>
    </SidePanelModal>
  );
}
