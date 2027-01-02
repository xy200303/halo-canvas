import type { ComponentProps } from 'react';
import { cn } from '@/lib/utils';

export function Textarea({ className, ...props }: ComponentProps<'textarea'>) {
  return (
    <textarea
      data-slot="textarea"
      className={cn(
        'block w-full min-w-0 resize-none ui-field px-3 py-2 text-base text-foreground placeholder:text-muted-foreground/80 md:text-sm',
        className,
      )}
      {...props}
    />
  );
}
