import type { ReactNode } from 'react';
import { Info } from 'lucide-react';
import { useTranslation } from 'react-i18next';
import { Button } from '@/components/ui/button';
import { Popover, PopoverContent, PopoverTrigger } from '@/components/ui/popover';

export function AdminHelp({ children }: { children: ReactNode }) {
  const { t } = useTranslation();
  const label = t('common.tableHelp');
  return (
    <Popover>
      <PopoverTrigger render={<Button variant="ghost" size="icon" className="pointer-fine:size-8" aria-label={label} title={label} />}>
        <Info />
      </PopoverTrigger>
      <PopoverContent align="end" className="max-w-80 text-sm leading-relaxed">
        {children}
      </PopoverContent>
    </Popover>
  );
}
