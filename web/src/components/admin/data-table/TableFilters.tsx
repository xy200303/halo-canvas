import { useId, useState } from 'react';
import { ListFilter, RotateCcw, Search } from 'lucide-react';
import { useTranslation } from 'react-i18next';
import { Controller, useForm } from 'react-hook-form';
import { FormDialog } from '@/components/common/FormDialog';
import { cn } from '@/lib/utils';
import { Button } from '@/components/ui/button';
import { DatePicker } from '@/components/ui/date-picker';
import { Input } from '@/components/ui/input';
import { Select } from '@/components/ui/select';

export interface FilterField {
  name: string;
  label: string;
  type?: 'text' | 'date';
  placeholder?: string;
  options?: Array<{ value: string; label: string }>;
}

interface Props {
  fields: FilterField[];
  values: Record<string, string>;
  onApply: (filters: Record<string, string>) => void;
}

export function TableFilters({ fields, values, onApply }: Props) {
  const { t } = useTranslation();
  const baseId = useId();
  const [open, setOpen] = useState(false);
  const {
    control,
    register,
    handleSubmit,
    reset,
    formState: { isDirty },
  } = useForm<Record<string, string>>({ values });
  const visible = fields.filter((f) => !f.options || f.options.length || values[f.name]);
  const multiple = visible.length > 1;
  const hasText = visible.some((f) => !f.options && f.type !== 'date');
  const count = Object.values(values).filter((value) => value.trim()).length;

  function apply(next: Record<string, string>) {
    setOpen(false);
    onApply(next);
  }

  function clear() {
    const empty = Object.fromEntries(fields.map((f) => [f.name, '']));
    reset(empty);
    apply(empty);
  }

  if (!visible.length) return null;

  const controls = visible.map(({ name, label, options, type, placeholder }) => {
    const id = `${baseId}-${name}`;
    return (
      <div
        key={name}
        className={cn(
          'grid min-w-0 content-start gap-1 text-[0.8125rem] font-medium leading-5 text-muted-foreground',
          !open && (options ? 'w-32 @max-5xl/toolbar:w-28' : 'w-44 @max-5xl/toolbar:w-36'),
          !multiple && hasText && '@max-2xl/toolbar:flex-1',
        )}
      >
        <label htmlFor={id}>{label}</label>
        {options || type === 'date' ? (
          <Controller
            name={name}
            control={control}
            render={({ field }) => {
              function choose(next: string) {
                field.onChange(next);
                if (!open) void handleSubmit(apply)();
              }
              return options ? (
                <Select
                  id={id}
                  aria-label={label}
                  className="font-normal"
                  searchable={options.length > 8}
                  placeholder={field.value || undefined}
                  value={field.value ?? ''}
                  onValueChange={choose}
                  options={[{ value: '', label: placeholder ?? t('common.all') }, ...options]}
                />
              ) : (
                <DatePicker
                  id={id}
                  aria-label={label}
                  placeholder={placeholder}
                  value={field.value ?? ''}
                  onValueChange={choose}
                />
              );
            }}
          />
        ) : (
          <Input
            id={id}
            type="search"
            className="font-normal"
            aria-label={label}
            placeholder={placeholder}
            {...register(name)}
          />
        )}
      </div>
    );
  });

  return (
    <>
      {multiple && (
        <Button
          id={baseId}
          variant="outline"
          className="mr-auto @2xl/toolbar:hidden"
          aria-haspopup="dialog"
          aria-expanded={open}
          onClick={() => setOpen(true)}
        >
          <ListFilter />
          {t('common.filters')}
          {count > 0 && <span className="rounded-full bg-primary px-1.5 text-xs text-primary-foreground">{count}</span>}
        </Button>
      )}
      {open ? (
        <FormDialog
          title={t('common.filters')}
          triggerId={baseId}
          submitLabel={t('common.query')}
          onClose={() => {
            reset(values);
            setOpen(false);
          }}
          onSubmit={handleSubmit(apply)}
          footerStart={
            (count > 0 || isDirty) && (
              <Button variant="ghost" onClick={clear}>
                {t('common.reset')}
              </Button>
            )
          }
        >
          {controls}
        </FormDialog>
      ) : (
        <form
          role="search"
          className={cn(
            'flex min-w-0 max-w-full flex-wrap items-end gap-2',
            multiple ? '@max-2xl/toolbar:hidden' : hasText && '@max-2xl/toolbar:w-full',
          )}
          onSubmit={handleSubmit(apply)}
        >
          {controls}
          {(hasText || multiple) && (
            <div className="flex items-center gap-1">
              {hasText && (
                <Button variant="outline" type="submit">
                  <Search />
                  {t('common.query')}
                </Button>
              )}
              <Button
                variant="ghost"
                size="icon"
                title={t('common.reset')}
                aria-label={t('common.reset')}
                className={!isDirty && !count ? 'invisible' : ''}
                onClick={clear}
              >
                <RotateCcw />
              </Button>
            </div>
          )}
        </form>
      )}
    </>
  );
}
