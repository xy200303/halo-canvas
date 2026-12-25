import type { ComponentProps } from 'react';
import { cn } from '@/lib/utils';

export function Textarea({ className, ...props }: ComponentProps<'textarea'>) {
  return (
    <textarea
      data-slot="textarea"
      className={cn(
        'block w-full min-w-0 resize-y rounded-lg border border-solid border-[color-mix(in_srgb,var(--input)_48%,var(--border))] bg-background px-3 py-2 text-base text-foreground shadow-[0_1px_2px_rgb(15_23_42/0.03)] outline-none transition-[border-color,box-shadow,background-color] duration-150 motion-reduce:transition-none placeholder:text-muted-foreground/80 hover:border-input focus-visible:border-ring aria-invalid:border-destructive disabled:pointer-events-none disabled:opacity-55 md:text-sm',
        className,
      )}
      {...props}
    />
  );
}
