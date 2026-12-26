import type { ComponentProps } from 'react';
import { cva, type VariantProps } from 'class-variance-authority';
import { cn } from '@/lib/utils';

export const buttonVariants = cva(
  'inline-flex shrink-0 cursor-pointer touch-manipulation items-center justify-center gap-2 rounded-lg border-0 text-sm font-medium outline-none transition-[background-color,border-color,color,box-shadow,transform] duration-150 motion-reduce:transition-none focus-visible:ring-2 focus-visible:ring-ring focus-visible:ring-offset-2 focus-visible:ring-offset-background disabled:pointer-events-none disabled:opacity-55 [&_svg]:pointer-events-none [&_svg]:shrink-0 [&_svg:not([class*="size-"])]:size-4',
  {
    variants: {
      variant: {
        default:
          'bg-primary text-primary-foreground shadow-[0_1px_2px_rgb(15_23_42/0.12),inset_0_1px_0_rgb(255_255_255/0.14)] hover:bg-primary/92 active:scale-[0.98] motion-reduce:active:scale-100',
        destructive:
          'bg-destructive text-background shadow-[0_1px_2px_rgb(15_23_42/0.12)] hover:bg-destructive/90 active:scale-[0.98] motion-reduce:active:scale-100',
        outline:
          'border border-solid border-[color-mix(in_srgb,var(--input)_42%,var(--border))] bg-background text-foreground shadow-[0_1px_2px_rgb(15_23_42/0.03)] hover:border-input/80 hover:bg-muted/65 active:scale-[0.98] motion-reduce:active:scale-100',
        ghost:
          'bg-transparent text-muted-foreground hover:bg-muted/80 hover:text-foreground active:scale-[0.98] motion-reduce:active:scale-100',
        link: 'bg-transparent text-primary underline-offset-4 hover:underline',
      },
      size: {
        default: 'min-h-11 px-3.5 py-1.5 pointer-fine:min-h-9',
        sm: 'min-h-9 px-2.5 py-1 text-[0.8125rem] pointer-fine:min-h-8',
        icon: 'size-11 p-0 pointer-fine:size-9',
        link: 'min-h-11 p-0 pointer-fine:min-h-7',
      },
    },
    defaultVariants: { variant: 'default', size: 'default' },
  },
);

export function Button({
  className,
  variant,
  size,
  type = 'button',
  ...props
}: ComponentProps<'button'> & VariantProps<typeof buttonVariants>) {
  return (
    <button
      data-slot="button"
      type={type}
      className={cn(buttonVariants({ variant, size, className }))}
      {...props}
    />
  );
}
