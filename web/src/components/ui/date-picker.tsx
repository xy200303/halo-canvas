import { useMemo, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { Calendar, ChevronDown, ChevronLeft, ChevronRight, ChevronsLeft, ChevronsRight, X } from 'lucide-react';
import { Popover, PopoverContent, PopoverTrigger } from './popover';
import { Button } from './button';
import { cn } from '@/lib/utils';

export interface DatePickerProps {
  id?: string;
  value: string;
  onValueChange: (value: string) => void;
  min?: string;
  max?: string;
  placeholder?: string;
  disabled?: boolean;
  required?: boolean;
  clearable?: boolean;
  align?: 'start' | 'center' | 'end';
  'aria-label'?: string;
  'aria-invalid'?: boolean;
  className?: string;
}

export interface DateRangeValue {
  start: string;
  end: string;
}

export interface DateRangePickerProps {
  id?: string;
  value: DateRangeValue;
  onValueChange: (value: DateRangeValue) => void;
  min?: string;
  max?: string;
  startPlaceholder?: string;
  endPlaceholder?: string;
  disabled?: boolean;
  clearable?: boolean;
  align?: 'start' | 'center' | 'end';
  'aria-label'?: string;
  className?: string;
}

function pad2(num: number): string {
  return String(num).padStart(2, '0');
}

function formatYmd(year: number, monthIndex: number, day: number): string {
  return `${year}-${pad2(monthIndex + 1)}-${pad2(day)}`;
}

function parseYmd(value: string): { year: number; month: number; day: number } | null {
  const match = /^(\d{4})-(\d{2})-(\d{2})$/.exec(value.trim());
  if (!match) return null;
  const year = Number(match[1]);
  const month = Number(match[2]) - 1;
  const day = Number(match[3]);
  const probe = new Date(year, month, day);
  if (probe.getFullYear() !== year || probe.getMonth() !== month || probe.getDate() !== day) {
    return null;
  }
  return { year, month, day };
}

function todayYmd(): string {
  const now = new Date();
  return formatYmd(now.getFullYear(), now.getMonth(), now.getDate());
}

function shiftDaysYmd(baseYmd: string, deltaDays: number): string {
  const parsed = parseYmd(baseYmd);
  const d = parsed ? new Date(parsed.year, parsed.month, parsed.day + deltaDays) : new Date();
  return formatYmd(d.getFullYear(), d.getMonth(), d.getDate());
}

function buildMonthCells(year: number, month: number, min?: string, max?: string) {
  const firstOfMonth = new Date(year, month, 1);
  const mondayOffset = (firstOfMonth.getDay() + 6) % 7;
  return Array.from({ length: 42 }, (_, index) => {
    const date = new Date(year, month, 1 - mondayOffset + index);
    const ymd = formatYmd(date.getFullYear(), date.getMonth(), date.getDate());
    const inMonth = date.getMonth() === month && date.getFullYear() === year;
    const outOfRange = Boolean((min && ymd < min) || (max && ymd > max));
    return { ymd, day: date.getDate(), inMonth, outOfRange };
  });
}

function useWeekdays(language: string) {
  return useMemo(() => {
    const fmt = new Intl.DateTimeFormat(language, { weekday: 'short' });
    return Array.from({ length: 7 }, (_, i) => {
      const raw = fmt.format(new Date(2024, 0, 1 + i));
      const label = language.startsWith('zh') ? raw.replace(/^周|^星期/, '') : raw.slice(0, 2);
      return { key: `wd-${i + 1}`, label };
    });
  }, [language]);
}

export function DatePicker({
  id,
  value,
  onValueChange,
  min,
  max,
  placeholder,
  disabled,
  required,
  clearable,
  align = 'start',
  'aria-label': ariaLabel,
  'aria-invalid': ariaInvalid,
  className,
}: DatePickerProps) {
  const { t, i18n } = useTranslation();
  const [open, setOpen] = useState(false);
  const canClear = (clearable ?? !required) && !!value && !disabled;
  const today = todayYmd();

  const initialCursor = useMemo(() => {
    const parsed = parseYmd(value) ?? parseYmd(min && today < min ? min : max && today > max ? max : today);
    const now = new Date();
    return parsed ? { year: parsed.year, month: parsed.month } : { year: now.getFullYear(), month: now.getMonth() };
  }, [value, min, max, today]);

  const [cursor, setCursor] = useState(initialCursor);

  function handleOpenChange(next: boolean) {
    if (disabled && next) return;
    if (next) {
      setCursor(initialCursor);
    }
    setOpen(next);
  }

  function shiftMonth(deltaMonths: number) {
    setCursor((prev) => {
      const shifted = new Date(prev.year, prev.month + deltaMonths, 1);
      return { year: shifted.getFullYear(), month: shifted.getMonth() };
    });
  }

  const monthHeading = useMemo(
    () =>
      new Intl.DateTimeFormat(i18n.language, { year: 'numeric', month: 'long' }).format(
        new Date(cursor.year, cursor.month, 1),
      ),
    [cursor.year, cursor.month, i18n.language],
  );

  const weekdays = useWeekdays(i18n.language);
  const cells = useMemo(() => buildMonthCells(cursor.year, cursor.month, min, max), [cursor.year, cursor.month, min, max]);
  const todayDisabled = Boolean((min && today < min) || (max && today > max));

  return (
    <Popover open={open} onOpenChange={handleOpenChange}>
      <div className={cn('relative flex w-full min-w-0 items-center', className)}>
        <PopoverTrigger
          id={id}
          data-slot="date-picker-trigger"
          data-state={open ? 'open' : 'closed'}
          disabled={disabled}
          aria-label={ariaLabel}
          aria-invalid={ariaInvalid}
          aria-expanded={open}
          aria-haspopup="dialog"
          onKeyDown={(event) => {
            if (canClear && (event.key === 'Backspace' || event.key === 'Delete')) {
              event.preventDefault();
              onValueChange('');
            }
          }}
          className={cn(
            'group/datepicker inline-flex h-11 w-full min-w-0 cursor-pointer items-center gap-2 rounded-lg border border-solid border-[color-mix(in_srgb,var(--input)_48%,var(--border))] bg-background px-3 py-1 font-sans text-sm font-normal text-foreground shadow-[0_1px_2px_rgb(15_23_42/0.03)] outline-none transition-[border-color,box-shadow,background-color] duration-150 motion-reduce:transition-none pointer-fine:h-9',
            canClear && 'pr-8',
            'hover:border-input hover:bg-muted/25',
            'focus-visible:border-ring',
            'data-[popup-open]:border-ring',
            'aria-invalid:border-destructive',
            'disabled:pointer-events-none disabled:cursor-not-allowed disabled:opacity-50',
          )}
        >
          <Calendar className="size-4 shrink-0 text-muted-foreground" aria-hidden="true" />
          <span className={cn('min-w-0 flex-1 truncate text-start tabular-nums', !value && 'text-muted-foreground')}>
            {value || placeholder || t('common.selectDate')}
          </span>
          {!canClear && (
            <ChevronDown className="size-3.5 shrink-0 text-muted-foreground/80 transition-transform duration-150 motion-reduce:transition-none group-data-[popup-open]/datepicker:rotate-180" />
          )}
        </PopoverTrigger>
        {canClear && (
          <button
            type="button"
            aria-label={t('common.clearDate')}
            onClick={(event) => {
              event.stopPropagation();
              onValueChange('');
            }}
            className="absolute right-1.5 inline-flex size-6 cursor-pointer items-center justify-center rounded-md border-0 bg-transparent p-0 text-muted-foreground outline-none transition-colors hover:bg-muted hover:text-foreground focus-visible:ring-2 focus-visible:ring-ring"
          >
            <X className="size-3.5" />
          </button>
        )}
      </div>

      <PopoverContent align={align} className="w-[18.5rem] p-3.5 select-none">
        <div className="mb-2.5 flex items-center justify-between gap-1">
          <div className="flex items-center gap-0.5">
            <Button
              variant="ghost"
              size="icon"
              className="size-8 rounded-lg pointer-fine:size-7"
              aria-label={t('common.prevYear')}
              onClick={() => shiftMonth(-12)}
            >
              <ChevronsLeft className="size-4" />
            </Button>
            <Button
              variant="ghost"
              size="icon"
              className="size-8 rounded-lg pointer-fine:size-7"
              aria-label={t('common.prevMonth')}
              onClick={() => shiftMonth(-1)}
            >
              <ChevronLeft className="size-4" />
            </Button>
          </div>
          <strong className="text-sm font-semibold text-foreground tabular-nums">{monthHeading}</strong>
          <div className="flex items-center gap-0.5">
            <Button
              variant="ghost"
              size="icon"
              className="size-8 rounded-lg pointer-fine:size-7"
              aria-label={t('common.nextMonth')}
              onClick={() => shiftMonth(1)}
            >
              <ChevronRight className="size-4" />
            </Button>
            <Button
              variant="ghost"
              size="icon"
              className="size-8 rounded-lg pointer-fine:size-7"
              aria-label={t('common.nextYear')}
              onClick={() => shiftMonth(12)}
            >
              <ChevronsRight className="size-4" />
            </Button>
          </div>
        </div>

        <div className="mb-1 grid grid-cols-7 text-center text-xs font-medium text-muted-foreground">
          {weekdays.map((day) => (
            <span key={day.key} className="py-1">
              {day.label}
            </span>
          ))}
        </div>

        <div className="grid grid-cols-7 gap-1 tabular-nums">
          {cells.map((cell) => {
            const isSelected = cell.ymd === value;
            const isToday = cell.ymd === today;
            return (
              <button
                key={cell.ymd}
                type="button"
                disabled={cell.outOfRange}
                aria-label={cell.ymd}
                aria-pressed={isSelected}
                onClick={() => {
                  onValueChange(cell.ymd);
                  setOpen(false);
                }}
                className={cn(
                  'inline-flex size-9 cursor-pointer items-center justify-center rounded-lg border border-solid border-transparent bg-transparent p-0 font-sans text-[0.8125rem] outline-none transition-colors pointer-fine:size-8',
                  cell.inMonth ? 'text-foreground hover:bg-muted' : 'text-muted-foreground/45 hover:bg-muted/60 hover:text-muted-foreground',
                  isToday && !isSelected && 'border-primary/45 bg-accent/55 font-semibold text-primary',
                  isSelected && 'border-primary bg-primary font-semibold text-primary-foreground shadow-2xs hover:bg-primary/90 hover:text-primary-foreground',
                  'focus-visible:ring-2 focus-visible:ring-ring',
                  cell.outOfRange && 'pointer-events-none cursor-not-allowed opacity-30',
                )}
              >
                {cell.day}
              </button>
            );
          })}
        </div>

        <div className="mt-2.5 flex items-center justify-between gap-2 border-0 border-t border-solid border-border pt-2.5">
          <Button
            variant="ghost"
            className="h-8 px-2.5 text-xs text-primary hover:text-primary pointer-fine:min-h-7"
            disabled={todayDisabled}
            onClick={() => {
              onValueChange(today);
              setOpen(false);
            }}
          >
            {t('common.today')}
          </Button>
          {(clearable ?? !required) && (
            <Button
              variant="ghost"
              className="h-8 px-2.5 text-xs pointer-fine:min-h-7"
              disabled={!value}
              onClick={() => {
                onValueChange('');
                setOpen(false);
              }}
            >
              {t('common.clearDate')}
            </Button>
          )}
        </div>
      </PopoverContent>
    </Popover>
  );
}

export function DateRangePicker({
  id,
  value,
  onValueChange,
  min,
  max,
  startPlaceholder,
  endPlaceholder,
  disabled,
  clearable = true,
  align = 'start',
  'aria-label': ariaLabel,
  className,
}: DateRangePickerProps) {
  const { t, i18n } = useTranslation();
  const [open, setOpen] = useState(false);
  const [anchor, setAnchor] = useState<string | null>(null);
  const [hovered, setHovered] = useState<string | null>(null);
  const today = todayYmd();
  const hasValue = Boolean(value.start || value.end);
  const canClear = clearable && hasValue && !disabled;

  function computeInitialCursor() {
    const startParsed = parseYmd(value.start);
    if (startParsed) return { year: startParsed.year, month: startParsed.month };
    const endParsed = parseYmd(value.end);
    const base = endParsed ?? parseYmd(today)!;
    const dualVisible = typeof window !== 'undefined' && window.innerWidth >= 640;
    if (dualVisible) {
      const prev = new Date(base.year, base.month - 1, 1);
      return { year: prev.getFullYear(), month: prev.getMonth() };
    }
    return { year: base.year, month: base.month };
  }

  const [cursor, setCursor] = useState(computeInitialCursor);

  function handleOpenChange(next: boolean) {
    if (disabled && next) return;
    if (next) {
      setCursor(computeInitialCursor());
      setAnchor(null);
      setHovered(null);
    }
    setOpen(next);
  }

  function shiftMonth(deltaMonths: number) {
    setCursor((prev) => {
      const shifted = new Date(prev.year, prev.month + deltaMonths, 1);
      return { year: shifted.getFullYear(), month: shifted.getMonth() };
    });
  }

  const secondMonth = useMemo(() => {
    const shifted = new Date(cursor.year, cursor.month + 1, 1);
    return { year: shifted.getFullYear(), month: shifted.getMonth() };
  }, [cursor.year, cursor.month]);

  const weekdays = useWeekdays(i18n.language);
  const months = useMemo(() => {
    const fmt = new Intl.DateTimeFormat(i18n.language, { year: 'numeric', month: 'long' });
    return [cursor, secondMonth].map((m, idx) => ({
      key: `${m.year}-${m.month}`,
      secondary: idx === 1,
      heading: fmt.format(new Date(m.year, m.month, 1)),
      cells: buildMonthCells(m.year, m.month, min, max),
    }));
  }, [cursor, secondMonth, i18n.language, min, max]);

  const activeRange = useMemo(() => {
    if (anchor) {
      const target = hovered ?? anchor;
      return target < anchor ? { start: target, end: anchor } : { start: anchor, end: target };
    }
    return value;
  }, [anchor, hovered, value]);

  const presets = useMemo(() => {
    const nowParsed = parseYmd(today)!;
    const monthStart = formatYmd(nowParsed.year, nowParsed.month, 1);
    return [
      { key: 'today', label: t('common.today'), start: today, end: today },
      { key: '7d', label: t('dateRange.recentDays', { days: 7 }), start: shiftDaysYmd(today, -6), end: today },
      { key: '30d', label: t('dateRange.recentDays', { days: 30 }), start: shiftDaysYmd(today, -29), end: today },
      { key: 'month', label: t('dateRange.thisMonth'), start: monthStart, end: today },
    ];
  }, [today, t]);

  function selectDay(ymd: string) {
    if (!anchor) {
      setAnchor(ymd);
      setHovered(ymd);
      return;
    }
    const next = ymd < anchor ? { start: ymd, end: anchor } : { start: anchor, end: ymd };
    onValueChange(next);
    setAnchor(null);
    setHovered(null);
    setOpen(false);
  }

  const startLabel = startPlaceholder ?? t('dateRange.start');
  const endLabel = endPlaceholder ?? t('dateRange.end');

  return (
    <Popover open={open} onOpenChange={handleOpenChange}>
      <div className={cn('relative flex w-full min-w-0 items-center', className)}>
        <PopoverTrigger
          id={id}
          data-slot="date-range-picker-trigger"
          disabled={disabled}
          aria-label={ariaLabel ?? t('dateRange.label')}
          aria-expanded={open}
          aria-haspopup="dialog"
          onKeyDown={(event) => {
            if (canClear && (event.key === 'Backspace' || event.key === 'Delete')) {
              event.preventDefault();
              onValueChange({ start: '', end: '' });
            }
          }}
          className={cn(
            'group/daterange inline-flex h-11 w-full min-w-0 cursor-pointer items-center gap-2 rounded-lg border border-solid border-[color-mix(in_srgb,var(--input)_48%,var(--border))] bg-background px-3 py-1 font-sans text-sm font-normal text-foreground shadow-[0_1px_2px_rgb(15_23_42/0.03)] outline-none transition-[border-color,box-shadow,background-color] duration-150 motion-reduce:transition-none pointer-fine:h-9',
            canClear && 'pr-8',
            'hover:border-input hover:bg-muted/25',
            'focus-visible:border-ring',
            'data-[popup-open]:border-ring',
            'disabled:pointer-events-none disabled:cursor-not-allowed disabled:opacity-50',
          )}
        >
          <Calendar className="size-4 shrink-0 text-muted-foreground" aria-hidden="true" />
          <span className="flex min-w-0 flex-1 items-center gap-1.5 truncate text-start tabular-nums">
            <span className={cn('truncate', !value.start && 'text-muted-foreground/80')}>
              {value.start || startLabel}
            </span>
            <span className="shrink-0 text-xs text-muted-foreground/70" aria-hidden="true">→</span>
            <span className={cn('truncate', !value.end && 'text-muted-foreground/80')}>
              {value.end || endLabel}
            </span>
          </span>
          {!canClear && (
            <ChevronDown className="size-3.5 shrink-0 text-muted-foreground/80 transition-transform duration-150 motion-reduce:transition-none group-data-[popup-open]/daterange:rotate-180" />
          )}
        </PopoverTrigger>
        {canClear && (
          <button
            type="button"
            aria-label={t('common.clearDate')}
            onClick={(event) => {
              event.stopPropagation();
              onValueChange({ start: '', end: '' });
            }}
            className="absolute right-1.5 inline-flex size-6 cursor-pointer items-center justify-center rounded-md border-0 bg-transparent p-0 text-muted-foreground outline-none transition-colors hover:bg-muted hover:text-foreground focus-visible:ring-2 focus-visible:ring-ring"
          >
            <X className="size-3.5" />
          </button>
        )}
      </div>

      <PopoverContent align={align} className="w-[18.5rem] p-3.5 select-none sm:w-[36.5rem]">
        <div className="mb-3 flex flex-wrap items-center gap-1.5 border-0 border-b border-solid border-border/80 pb-2.5">
          {presets.map((preset) => {
            const matched = !anchor && value.start === preset.start && value.end === preset.end;
            return (
              <button
                key={preset.key}
                type="button"
                onClick={() => {
                  onValueChange({ start: preset.start, end: preset.end });
                  setAnchor(null);
                  setHovered(null);
                  setOpen(false);
                }}
                className={cn(
                  'cursor-pointer rounded-md border border-solid px-2.5 py-1 font-sans text-xs font-medium outline-none transition-colors focus-visible:ring-2 focus-visible:ring-ring',
                  matched
                    ? 'border-primary/30 bg-accent text-primary'
                    : 'border-border/80 bg-muted/40 text-muted-foreground hover:bg-muted hover:text-foreground',
                )}
              >
                {preset.label}
              </button>
            );
          })}
        </div>

        <div className="grid grid-cols-1 gap-4 sm:grid-cols-2">
          {months.map((month, idx) => (
            <div key={month.key} className={cn(month.secondary && 'hidden sm:block')}>
              <div className="mb-2 flex items-center justify-between gap-1">
                {idx === 0 ? (
                  <div className="flex items-center gap-0.5">
                    <Button
                      variant="ghost"
                      size="icon"
                      className="size-8 rounded-lg pointer-fine:size-7"
                      aria-label={t('common.prevYear')}
                      onClick={() => shiftMonth(-12)}
                    >
                      <ChevronsLeft className="size-4" />
                    </Button>
                    <Button
                      variant="ghost"
                      size="icon"
                      className="size-8 rounded-lg pointer-fine:size-7"
                      aria-label={t('common.prevMonth')}
                      onClick={() => shiftMonth(-1)}
                    >
                      <ChevronLeft className="size-4" />
                    </Button>
                  </div>
                ) : (
                  <span className="w-14" aria-hidden="true" />
                )}

                <strong className="text-sm font-semibold text-foreground tabular-nums">{month.heading}</strong>

                <div className={cn('flex items-center gap-0.5', idx === 0 && 'sm:invisible')}>
                  <Button
                    variant="ghost"
                    size="icon"
                    className="size-8 rounded-lg pointer-fine:size-7"
                    aria-label={t('common.nextMonth')}
                    onClick={() => shiftMonth(1)}
                  >
                    <ChevronRight className="size-4" />
                  </Button>
                  <Button
                    variant="ghost"
                    size="icon"
                    className="size-8 rounded-lg pointer-fine:size-7"
                    aria-label={t('common.nextYear')}
                    onClick={() => shiftMonth(12)}
                  >
                    <ChevronsRight className="size-4" />
                  </Button>
                </div>
              </div>

              <div className="mb-1 grid grid-cols-7 text-center text-xs font-medium text-muted-foreground">
                {weekdays.map((day) => (
                  <span key={day.key} className="py-1">
                    {day.label}
                  </span>
                ))}
              </div>

              <div
                className="grid grid-cols-7 gap-y-1 tabular-nums"
                onMouseLeave={() => {
                  if (anchor) setHovered(null);
                }}
              >
                {month.cells.map((cell) => {
                  const isStart = Boolean(activeRange.start && cell.ymd === activeRange.start);
                  const isEnd = Boolean(activeRange.end && cell.ymd === activeRange.end);
                  const isEndpoint = isStart || isEnd;
                  const inBand = Boolean(
                    cell.inMonth &&
                      activeRange.start &&
                      activeRange.end &&
                      cell.ymd > activeRange.start &&
                      cell.ymd < activeRange.end,
                  );
                  const isToday = cell.ymd === today;
                  return (
                    <button
                      key={cell.ymd}
                      type="button"
                      disabled={cell.outOfRange}
                      aria-label={cell.ymd}
                      aria-pressed={isEndpoint}
                      onMouseEnter={() => {
                        if (anchor && !cell.outOfRange) setHovered(cell.ymd);
                      }}
                      onClick={() => selectDay(cell.ymd)}
                      className={cn(
                        'inline-flex h-8 w-full cursor-pointer items-center justify-center rounded-lg border border-solid border-transparent bg-transparent p-0 font-sans text-[0.8125rem] outline-none transition-colors',
                        cell.inMonth
                          ? 'text-foreground hover:bg-muted'
                          : 'text-muted-foreground/40 hover:bg-muted/50 hover:text-muted-foreground',
                        inBand && 'rounded-none bg-accent/75 text-accent-foreground hover:bg-accent',
                        isStart && activeRange.end && activeRange.start !== activeRange.end && 'rounded-r-none',
                        isEnd && activeRange.start && activeRange.start !== activeRange.end && 'rounded-l-none',
                        isToday && !isEndpoint && !inBand && 'border-primary/45 bg-accent/45 font-semibold text-primary',
                        isEndpoint &&
                          'border-primary bg-primary font-semibold text-primary-foreground shadow-2xs hover:bg-primary/90 hover:text-primary-foreground',
                        'focus-visible:z-10 focus-visible:ring-2 focus-visible:ring-ring',
                        cell.outOfRange && 'pointer-events-none cursor-not-allowed opacity-30',
                      )}
                    >
                      {cell.day}
                    </button>
                  );
                })}
              </div>
            </div>
          ))}
        </div>

        <div className="mt-3 flex items-center justify-between gap-2 border-0 border-t border-solid border-border/80 pt-2.5 text-xs">
          <span className="text-muted-foreground tabular-nums">
            {anchor
              ? `${anchor} → ${t('dateRange.pickEndDate')}`
              : activeRange.start || activeRange.end
                ? `${activeRange.start || '…'} → ${activeRange.end || '…'}`
                : t('dateRange.hint')}
          </span>
          {clearable && (
            <Button
              variant="ghost"
              className="h-7 px-2.5 text-xs pointer-fine:min-h-7"
              disabled={!hasValue && !anchor}
              onClick={() => {
                setAnchor(null);
                setHovered(null);
                onValueChange({ start: '', end: '' });
                setOpen(false);
              }}
            >
              {t('common.clearDate')}
            </Button>
          )}
        </div>
      </PopoverContent>
    </Popover>
  );
}
