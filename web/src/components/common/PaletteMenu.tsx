import { ChevronDown, Palette } from 'lucide-react';
import { useTranslation } from 'react-i18next';
import { palettes, usePalette } from '@/theme/palette';
import { Button } from '@/components/ui/button';
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuLabel,
  DropdownMenuRadioGroup,
  DropdownMenuRadioItem,
  DropdownMenuTrigger,
} from '@/components/ui/dropdown-menu';

export function PaletteMenu({ showName = false }: { showName?: boolean }) {
  const { t } = useTranslation();
  const { palette, select } = usePalette();
  const title = t('palette.title');

  return (
    <DropdownMenu>
      <DropdownMenuTrigger
        render={
          showName ? (
            <Button variant="outline" className="w-40 justify-between" aria-label={title + ' · ' + t(palette.label)} />
          ) : (
            <Button variant="ghost" size="icon" className="pointer-fine:size-9" aria-label={title} title={title} />
          )
        }
      >
        <Palette className="text-primary" />
        {showName && (
          <>
            {t(palette.label)}
            <ChevronDown className="text-muted-foreground" />
          </>
        )}
      </DropdownMenuTrigger>
      <DropdownMenuContent align="end" className="min-w-40">
        <DropdownMenuLabel>{title}</DropdownMenuLabel>
        <DropdownMenuRadioGroup value={palette.id} onValueChange={select} aria-label={title}>
          {palettes.map(({ id, label, sample }) => (
            <DropdownMenuRadioItem
              key={id}
              value={id}
              className="data-[checked]:bg-selection data-[checked]:text-primary"
            >
              <span
                aria-hidden="true"
                className="size-4 rounded-full ring-1 ring-inset ring-foreground/10"
                style={{ backgroundColor: sample }}
              />
              {t(label)}
            </DropdownMenuRadioItem>
          ))}
        </DropdownMenuRadioGroup>
      </DropdownMenuContent>
    </DropdownMenu>
  );
}
