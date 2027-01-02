import { Check, Palette } from 'lucide-react';
import { DropdownMenu } from 'radix-ui';
import { cn } from '@infinite-canvas/plugin-sdk/ui/utils';
import { haloT, type HaloLocale } from '../../../shared/i18n';
import { HALO_COLOR_PRESETS, useHaloPaletteStore } from './shiseTheme';

export function HaloPaletteMenu({
  locale = 'zh-CN',
  className,
}: {
  locale?: HaloLocale;
  className?: string;
}) {
  const palette = useHaloPaletteStore((s) => s.palette);
  const selectPalette = useHaloPaletteStore((s) => s.selectPalette);
  const title = haloT(locale, 'palette.title');

  return (
    <DropdownMenu.Root>
      <DropdownMenu.Trigger asChild>
        <button
          type="button"
          aria-label={title}
          title={`${title} · ${haloT(locale, palette.labelKey)}`}
          className={cn(
            'grid size-7 cursor-pointer place-items-center rounded-full text-muted-foreground transition-colors hover:bg-muted hover:text-foreground focus-visible:outline-2 focus-visible:outline-ring',
            className,
          )}
        >
          <Palette className="size-3.5" aria-hidden="true" />
        </button>
      </DropdownMenu.Trigger>

      <DropdownMenu.Portal>
        <DropdownMenu.Content
          align="end"
          sideOffset={8}
          className="z-[1250] min-w-42 origin-(--radix-dropdown-menu-content-transform-origin) rounded-[15px] bg-popover p-1.5 text-popover-foreground shadow-(--menu-shadow) outline-none data-[state=closed]:animate-out data-[state=closed]:fade-out-0 data-[state=closed]:zoom-out-95 data-[state=open]:animate-in data-[state=open]:fade-in-0 data-[state=open]:zoom-in-95"
        >
          <DropdownMenu.Label className="px-2.5 py-1.5 text-[11px] font-medium text-muted-foreground">
            {title}
          </DropdownMenu.Label>
          <DropdownMenu.RadioGroup value={palette.id} onValueChange={selectPalette}>
            {HALO_COLOR_PRESETS.map((item) => {
              const checked = item.id === palette.id;
              return (
                <DropdownMenu.RadioItem
                  key={item.id}
                  value={item.id}
                  className={cn(
                    'flex cursor-pointer items-center justify-between gap-2.5 rounded-[9px] px-2.5 py-1.5 text-[13px] outline-none transition-colors data-highlighted:bg-muted',
                    checked && 'bg-selection font-medium text-foreground',
                  )}
                >
                  <span className="inline-flex items-center gap-2">
                    <span
                      aria-hidden="true"
                      className="size-3.5 shrink-0 rounded-full ring-1 ring-inset ring-foreground/15"
                      style={{ backgroundColor: item.sample }}
                    />
                    <span>{haloT(locale, item.labelKey)}</span>
                  </span>
                  {checked ? <Check className="size-3.5 text-foreground" aria-hidden="true" /> : null}
                </DropdownMenu.RadioItem>
              );
            })}
          </DropdownMenu.RadioGroup>
        </DropdownMenu.Content>
      </DropdownMenu.Portal>
    </DropdownMenu.Root>
  );
}
