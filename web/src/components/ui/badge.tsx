import type { ComponentProps } from 'react';
import { cn } from '@/lib/utils';

export type BadgeTone =
  | 'default'
  | 'primary'
  | 'blue'
  | 'geekblue'
  | 'purple'
  | 'cyan'
  | 'green'
  | 'success'
  | 'gold'
  | 'orange'
  | 'warning'
  | 'magenta'
  | 'volcano'
  | 'red'
  | 'error'
  | 'outline';

// 统一映射至通用智能体项目的克制语义色板（primary / success / warning / destructive / muted），杜绝多巴胺彩虹标签。
const TONE_CLASS_MAP: Record<BadgeTone, string> = {
  default: 'border-border bg-muted/70 text-muted-foreground',
  outline: 'border-border bg-transparent text-foreground/85',
  primary: 'border-primary/20 bg-accent text-primary',
  blue: 'border-primary/20 bg-accent text-primary',
  geekblue: 'border-primary/20 bg-accent text-primary',
  purple: 'border-primary/20 bg-accent text-primary',
  cyan: 'border-primary/20 bg-accent text-primary',
  green: 'border-success/22 bg-success/10 text-success',
  success: 'border-success/22 bg-success/10 text-success',
  gold: 'border-warning/22 bg-warning/10 text-warning',
  orange: 'border-warning/22 bg-warning/10 text-warning',
  warning: 'border-warning/22 bg-warning/10 text-warning',
  volcano: 'border-warning/22 bg-warning/10 text-warning',
  magenta: 'border-destructive/22 bg-destructive/10 text-destructive',
  red: 'border-destructive/22 bg-destructive/10 text-destructive',
  error: 'border-destructive/22 bg-destructive/10 text-destructive',
};

export function resolveBadgeTone(raw?: string | null): BadgeTone {
  if (!raw) return 'default';
  const normalized = raw.trim().toLowerCase();
  if (normalized in TONE_CLASS_MAP) {
    return normalized as BadgeTone;
  }
  return 'default';
}

export interface BadgeProps extends ComponentProps<'span'> {
  tone?: BadgeTone | string | null;
}

export function Badge({ tone = 'default', className, ...props }: BadgeProps) {
  const resolved = resolveBadgeTone(tone);
  return (
    <span
      data-slot="badge"
      className={cn(
        'inline-flex max-w-full items-center gap-1 rounded-md border border-solid px-1.5 py-0.5 text-xs font-medium whitespace-nowrap',
        TONE_CLASS_MAP[resolved],
        className,
      )}
      {...props}
    />
  );
}
