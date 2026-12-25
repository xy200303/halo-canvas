import { useId, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { Check, ChevronDown } from 'lucide-react';
import { Popover, PopoverContent, PopoverTrigger } from './popover';
import { Command, CommandEmpty, CommandInput, CommandItem, CommandList } from './command';
import { cn } from '@/lib/utils';

type Option = { label: string; value: string };

interface Props {
  label: string;
  options: Option[];
  value: string;
  onChange: (value: string) => void;
  disabled?: boolean;
  className?: string;
}

export function Combobox({ label, options, value, onChange, disabled, className }: Props) {
  const { t } = useTranslation();
  const id = useId();
  const [open, setOpen] = useState(false);
  const selected = options.find((item) => item.value === value);
  return (
    <Popover open={open} onOpenChange={setOpen}>
      <PopoverTrigger
        data-slot="combobox-trigger"
        data-state={open ? 'open' : 'closed'}
        disabled={disabled}
        aria-label={label}
        role="combobox"
        aria-controls={open ? id : undefined}
        aria-expanded={open}
        className={cn(
          'group/combobox inline-flex h-11 w-full min-w-0 cursor-pointer items-center justify-between gap-2 rounded-lg border border-solid border-input bg-background px-3 py-1 font-sans text-sm font-normal text-foreground shadow-[0_1px_2px_rgb(15_23_42/0.04)] outline-none transition-[border-color,box-shadow,background-color] duration-150 motion-reduce:transition-none pointer-fine:h-9',
          'hover:border-ring/70 hover:bg-muted/25 focus-visible:border-ring',
          'data-[popup-open]:border-ring',
          'disabled:pointer-events-none disabled:cursor-not-allowed disabled:opacity-50',
          className,
        )}
      >
        <span className={cn('min-w-0 flex-1 truncate text-start', !selected && 'text-muted-foreground')}>
          {selected?.label || label}
        </span>
        <ChevronDown className="size-4 shrink-0 text-muted-foreground transition-transform duration-150 motion-reduce:transition-none group-data-[popup-open]/combobox:rotate-180" />
      </PopoverTrigger>
      <PopoverContent align="start" className="w-[max(16rem,var(--anchor-width))] p-1.5" aria-label={label}>
        <Command loop label={label}>
          <CommandInput placeholder={t('common.search')} className="pointer-fine:h-9" />
          <CommandList id={id} className="mt-1 max-h-64 overflow-auto">
            <CommandEmpty className="px-3 py-4 text-center text-xs text-muted-foreground">
              {t('common.emptySearch')}
            </CommandEmpty>
            {options.map((item) => {
              const active = value === item.value;
              return (
                <CommandItem
                  key={item.value}
                  value={item.value}
                  keywords={[item.label]}
                  className={cn(active && 'bg-accent font-medium text-accent-foreground data-[selected=true]:bg-accent')}
                  onSelect={() => {
                    setOpen(false);
                    onChange(item.value);
                  }}
                >
                  <span className="min-w-0 flex-1 [overflow-wrap:anywhere]">{item.label}</span>
                  {active && <Check className="size-4 text-primary" />}
                </CommandItem>
              );
            })}
          </CommandList>
        </Command>
      </PopoverContent>
    </Popover>
  );
}
