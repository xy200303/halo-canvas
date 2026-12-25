import { MonitorIcon, MoonIcon, SunIcon } from 'lucide-react';
import { useState } from 'react';
import { useTranslation } from 'react-i18next';
import { Button } from '@/components/ui/button';
import { Select } from '@/components/ui/select';
import { useAdminStore } from '@/stores/useAdminStore';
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
            {(['light', 'dark'] as const).map((value) => (
              <Button
                key={value}
                variant="ghost"
                className="aria-pressed:bg-background aria-pressed:text-foreground aria-pressed:shadow-sm dark:aria-pressed:bg-[color-mix(in_srgb,var(--foreground)_11%,var(--muted))] dark:aria-pressed:ring-1 dark:aria-pressed:ring-white/10 pointer-fine:min-h-9"
                aria-pressed={colorScheme === value}
                onClick={() => setColorScheme(value)}
              >
                {value === 'light' ? <SunIcon /> : <MoonIcon />}
                {t(value === 'light' ? 'settingsModal.light' : 'settingsModal.dark')}
              </Button>
            ))}
          </div>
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
