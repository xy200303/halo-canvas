import { useEffect, useId, useMemo, useRef, useState, type KeyboardEvent } from 'react';
import { useTranslation } from 'react-i18next';
import { Check, ChevronDown } from 'lucide-react';
import { Popover, PopoverContent, PopoverTrigger } from './popover';
import { cn } from '@/lib/utils';

export interface MultiSelectOption<V extends string = string> {
  value: V;
  label: string;
  disabled?: boolean;
}

export interface MultiSelectProps<V extends string = string> {
  id?: string;
  value: ReadonlyArray<V>;
  onValueChange: (value: V[]) => void;
  options: ReadonlyArray<MultiSelectOption<V>>;
  placeholder?: string;
  maxVisibleBadges?: number;
  disabled?: boolean;
  align?: 'start' | 'center' | 'end';
  'aria-label'?: string;
  'aria-invalid'?: boolean;
  className?: string;
  contentClassName?: string;
}

export function MultiSelect<V extends string = string>({
  id,
  value,
  onValueChange,
  options,
  placeholder,
  maxVisibleBadges = 3,
  disabled,
  align = 'start',
  'aria-label': ariaLabel,
  'aria-invalid': ariaInvalid,
  className,
  contentClassName,
}: MultiSelectProps<V>) {
  const { t } = useTranslation();
  const listboxId = useId();
  const [open, setOpen] = useState(false);
  const [activeIndex, setActiveIndex] = useState(-1);
  const listRef = useRef<HTMLDivElement | null>(null);

  const selectedSet = useMemo(() => new Set(value), [value]);
  const selectedOptions = useMemo(
    () => options.filter((item) => selectedSet.has(item.value)),
    [options, selectedSet],
  );
  const enabledOptions = useMemo(
    () => options.filter((item) => !item.disabled),
    [options],
  );

  function handleOpenChange(next: boolean) {
    if (disabled && next) return;
    setOpen(next);
    if (!next) return;
    const firstSelected = options.findIndex((item) => selectedSet.has(item.value) && !item.disabled);
    const fallback = options.findIndex((item) => !item.disabled);
    setActiveIndex(firstSelected >= 0 ? firstSelected : fallback);
  }

  useEffect(() => {
    if (!open || activeIndex < 0) return;
    const node = listRef.current?.querySelector<HTMLElement>(`[data-option-index="${activeIndex}"]`);
    node?.scrollIntoView({ block: 'nearest' });
  }, [open, activeIndex]);

  function moveFocus(step: 1 | -1 | 'first' | 'last') {
    if (!options.length) return;
    if (step === 'first') {
      const idx = options.findIndex((item) => !item.disabled);
      if (idx >= 0) setActiveIndex(idx);
      return;
    }
    if (step === 'last') {
      for (let i = options.length - 1; i >= 0; i -= 1) {
        if (!options[i].disabled) {
          setActiveIndex(i);
          return;
        }
      }
      return;
    }
    const total = options.length;
    let cursor = activeIndex < 0 ? (step === 1 ? -1 : total) : activeIndex;
    for (let count = 0; count < total; count += 1) {
      cursor = (cursor + step + total) % total;
      if (!options[cursor]?.disabled) {
        setActiveIndex(cursor);
        return;
      }
    }
  }

  function toggleIndex(index: number) {
    const target = options[index];
    if (!target || target.disabled) return;
    const next = new Set(value);
    if (next.has(target.value)) {
      next.delete(target.value);
    } else {
      next.add(target.value);
    }
    onValueChange(options.filter((opt) => next.has(opt.value)).map((opt) => opt.value));
  }

  function handleListKeyDown(event: KeyboardEvent<HTMLElement>) {
    if (event.key === 'ArrowDown') {
      event.preventDefault();
      moveFocus(1);
    } else if (event.key === 'ArrowUp') {
      event.preventDefault();
      moveFocus(-1);
    } else if (event.key === 'Home') {
      event.preventDefault();
      moveFocus('first');
    } else if (event.key === 'End') {
      event.preventDefault();
      moveFocus('last');
    } else if (event.key === 'Enter' || event.key === ' ') {
      event.preventDefault();
      if (activeIndex >= 0) toggleIndex(activeIndex);
    }
  }

  const visibleBadges = selectedOptions.slice(0, maxVisibleBadges);
  const overflowCount = Math.max(0, selectedOptions.length - visibleBadges.length);

  return (
    <Popover open={open} onOpenChange={handleOpenChange}>
      <PopoverTrigger
        id={id}
        data-slot="multi-select-trigger"
        data-state={open ? 'open' : 'closed'}
        role="combobox"
        aria-expanded={open}
        aria-haspopup="listbox"
        aria-controls={open ? listboxId : undefined}
        aria-label={ariaLabel}
        aria-invalid={ariaInvalid}
        disabled={disabled}
        onKeyDown={(event) => {
          if (!open && (event.key === 'ArrowDown' || event.key === 'ArrowUp')) {
            event.preventDefault();
            handleOpenChange(true);
          }
        }}
        className={cn(
          'group/select inline-flex min-h-11 w-full min-w-0 cursor-pointer touch-manipulation items-center justify-between gap-2 rounded-lg border border-solid border-[color-mix(in_srgb,var(--input)_48%,var(--border))] bg-background px-2.5 py-1 font-sans text-sm font-normal text-foreground shadow-[0_1px_2px_rgb(15_23_42/0.03)] outline-none transition-[border-color,box-shadow,background-color] duration-150 motion-reduce:transition-none pointer-fine:min-h-9',
          'hover:border-input hover:bg-muted/25',
          'focus-visible:border-ring',
          'data-[popup-open]:border-ring',
          'aria-invalid:border-destructive',
          'disabled:pointer-events-none disabled:cursor-not-allowed disabled:opacity-50',
          className,
        )}
      >
        {selectedOptions.length === 0 ? (
          <span className="min-w-0 flex-1 truncate px-0.5 text-start text-muted-foreground">
            {placeholder ?? t('multiSelect.placeholder')}
          </span>
        ) : (
          <span className="flex min-w-0 flex-1 flex-wrap items-center gap-1 text-start">
            {visibleBadges.map((item) => (
              <span
                key={item.value}
                className="inline-flex max-w-full items-center truncate rounded-md bg-accent px-2 py-0.5 text-xs font-medium text-accent-foreground"
              >
                {item.label}
              </span>
            ))}
            {overflowCount > 0 && (
              <span className="inline-flex items-center rounded-md bg-muted px-1.5 py-0.5 text-xs font-medium text-muted-foreground tabular-nums">
                +{overflowCount}
              </span>
            )}
          </span>
        )}
        <ChevronDown className="size-4 shrink-0 text-muted-foreground transition-transform duration-150 motion-reduce:transition-none group-data-[popup-open]/select:rotate-180" />
      </PopoverTrigger>
      <PopoverContent
        align={align}
        initialFocus={listRef}
        className={cn(
          'w-auto min-w-[max(12rem,var(--anchor-width))] max-w-[min(26rem,92vw)] p-1',
          contentClassName,
        )}
      >
        {enabledOptions.length > 1 && (
          <div className="mb-1 flex items-center justify-between gap-2 border-0 border-b border-solid border-border/70 px-2.5 py-1.5 text-xs">
            <span className="text-muted-foreground tabular-nums">
              {t('multiSelect.selectedCount', { count: selectedOptions.length, total: options.length })}
            </span>
            <div className="flex items-center gap-2">
              <button
                type="button"
                className="cursor-pointer border-0 bg-transparent p-0 font-sans text-xs font-medium text-primary hover:underline disabled:pointer-events-none disabled:opacity-45"
                disabled={selectedOptions.length === enabledOptions.length}
                onClick={() => onValueChange(enabledOptions.map((opt) => opt.value))}
              >
                {t('multiSelect.selectAll')}
              </button>
              <button
                type="button"
                className="cursor-pointer border-0 bg-transparent p-0 font-sans text-xs text-muted-foreground hover:text-foreground hover:underline disabled:pointer-events-none disabled:opacity-45"
                disabled={selectedOptions.length === 0}
                onClick={() => onValueChange([])}
              >
                {t('multiSelect.clear')}
              </button>
            </div>
          </div>
        )}
        <div
          ref={listRef}
          id={listboxId}
          role="listbox"
          aria-multiselectable="true"
          aria-label={ariaLabel}
          tabIndex={-1}
          onKeyDown={handleListKeyDown}
          className="max-h-64 overflow-y-auto outline-none [scrollbar-width:thin]"
        >
          {options.map((option, index) => {
            const isSelected = selectedSet.has(option.value);
            const isHighlighted = index === activeIndex;
            return (
              <button
                key={option.value}
                type="button"
                role="option"
                tabIndex={-1}
                data-option-index={index}
                aria-selected={isSelected}
                aria-disabled={option.disabled || undefined}
                disabled={option.disabled}
                onMouseEnter={() => {
                  if (!option.disabled) setActiveIndex(index);
                }}
                onClick={() => toggleIndex(index)}
                className={cn(
                  'flex min-h-10 w-full cursor-pointer items-center gap-2.5 rounded-lg border-0 bg-transparent px-2.5 py-1.5 text-start font-sans text-sm text-popover-foreground outline-none transition-colors select-none pointer-fine:min-h-8',
                  isHighlighted && 'bg-muted text-foreground',
                  isSelected && 'font-medium',
                  option.disabled && 'pointer-events-none cursor-not-allowed opacity-45',
                )}
              >
                <span
                  aria-hidden="true"
                  className={cn(
                    'inline-flex size-4 shrink-0 items-center justify-center rounded-[4px] border border-solid transition-colors',
                    isSelected
                      ? 'border-primary bg-primary text-primary-foreground'
                      : 'border-input bg-background text-transparent',
                  )}
                >
                  <Check className="size-3 stroke-[2.5]" />
                </span>
                <span className="min-w-0 flex-1 truncate">{option.label}</span>
              </button>
            );
          })}
        </div>
      </PopoverContent>
    </Popover>
  );
}
