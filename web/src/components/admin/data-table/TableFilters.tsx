import { useId, useState } from 'react';
import { ChevronDown, ChevronUp, RotateCcw, Search } from 'lucide-react';
import { useTranslation } from 'react-i18next';
import { Controller, useForm } from 'react-hook-form';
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
  const [expanded, setExpanded] = useState(false);
  const { control, register, handleSubmit, reset } = useForm<Record<string, string>>({ values });

  function clear() {
    const empty = Object.fromEntries(fields.map((field) => [field.name, '']));
    reset(empty);
    onApply(empty);
  }

  return (
    <form className="flex flex-wrap items-end gap-3" onSubmit={handleSubmit(onApply)}>
      {fields.map(({ name, label, type, options, placeholder }, i) => {
        const fieldId = `${baseId}-${name}`;
        return (
          <div
            key={name}
            className={
              i > 2 && !expanded
                ? 'hidden'
                : 'grid min-w-0 flex-[1_1_10rem] gap-1.5 text-[0.8125rem] font-medium text-muted-foreground md:max-w-60'
            }
          >
            <label htmlFor={fieldId}>{label}</label>
            {options ? (
              <Controller
                control={control}
                name={name}
                render={({ field }) => (
                  <Select
                    id={fieldId}
                    aria-label={label}
                    value={field.value ?? ''}
                    options={[{ value: '', label: placeholder ?? t('common.all') }, ...options]}
                    onValueChange={(next) => {
                      field.onChange(next);
                      void handleSubmit(onApply)();
                    }}
                  />
                )}
              />
            ) : type === 'date' ? (
              <Controller
                control={control}
                name={name}
                render={({ field }) => (
                  <DatePicker
                    id={fieldId}
                    aria-label={label}
                    placeholder={placeholder}
                    value={field.value ?? ''}
                    onValueChange={(next) => {
                      field.onChange(next);
                      void handleSubmit(onApply)();
                    }}
                  />
                )}
              />
            ) : (
              <Input
                id={fieldId}
                type="search"
                className="font-normal pointer-fine:h-9"
                aria-label={label}
                placeholder={placeholder ?? label}
                {...register(name)}
              />
            )}
          </div>
        );
      })}
      <div className="flex flex-wrap items-center gap-2">
        <Button type="submit" className="px-3 pointer-fine:min-h-9">
          <Search />
          {t('common.query')}
        </Button>
        <Button variant="outline" className="px-3 pointer-fine:min-h-9" onClick={clear}>
          <RotateCcw />
          {t('common.reset')}
        </Button>
        {fields.length > 3 && (
          <Button
            variant="ghost"
            className="px-2 pointer-fine:min-h-9"
            aria-expanded={expanded}
            onClick={() => setExpanded((v) => !v)}
          >
            {expanded ? <ChevronUp /> : <ChevronDown />}
            {t(expanded ? 'common.collapse' : 'common.expand')}
          </Button>
        )}
      </div>
    </form>
  );
}
