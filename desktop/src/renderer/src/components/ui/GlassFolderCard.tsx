import type { ReactNode } from 'react';
import { cn } from '@infinite-canvas/plugin-sdk/ui/utils';

/**
 * LeiBox `glass-folder` inspired frosted paper folder preview tile.
 * On hover or keyboard focus, three inner paper sheets fan open with smooth cubic-bezier motion.
 */
export function GlassFolderCard({
  title,
  subtitle,
  countLabel,
  icon,
  onClick,
  className,
}: {
  title: string;
  subtitle?: string;
  countLabel?: string;
  icon?: ReactNode;
  onClick?: () => void;
  className?: string;
}) {
  return (
    <button
      type="button"
      onClick={onClick}
      className={cn(
        'group/folder ui-panel relative flex w-full cursor-pointer items-center gap-3.5 p-4 text-left transition-transform duration-200 ease-[cubic-bezier(0.22,1,0.36,1)] outline-none hover:-translate-y-0.5 active:scale-[0.99] focus-visible:ring-3 focus-visible:ring-ring/18 motion-reduce:transition-none motion-reduce:hover:translate-y-0',
        className,
      )}
    >
      {/* Frosted Fan Folder Pocket */}
      <div
        aria-hidden="true"
        className="relative grid size-12 shrink-0 place-items-center rounded-[12px] bg-tile"
      >
        {/* Sheet 1 (left fan) */}
        <span className="absolute bottom-2.5 h-6 w-7 origin-bottom rounded-[5px] bg-card shadow-[0_1px_3px_rgb(0_0_0/0.08)] transition-transform duration-280 ease-[cubic-bezier(0.22,1,0.36,1)] group-hover/folder:-translate-x-1.5 group-hover/folder:-translate-y-1 group-hover/folder:-rotate-12 group-focus-visible/folder:-translate-x-1.5 group-focus-visible/folder:-rotate-12 motion-reduce:transition-none" />
        {/* Sheet 2 (center lift) */}
        <span className="absolute bottom-2.5 h-6.5 w-7 origin-bottom rounded-[5px] bg-card shadow-[0_1px_4px_rgb(0_0_0/0.1)] transition-transform duration-280 ease-[cubic-bezier(0.22,1,0.36,1)] group-hover/folder:-translate-y-2 group-focus-visible/folder:-translate-y-2 motion-reduce:transition-none" />
        {/* Sheet 3 (right fan) */}
        <span className="absolute bottom-2.5 h-6 w-7 origin-bottom rounded-[5px] bg-card shadow-[0_1px_3px_rgb(0_0_0/0.08)] transition-transform duration-280 ease-[cubic-bezier(0.22,1,0.36,1)] group-hover/folder:translate-x-1.5 group-hover/folder:-translate-y-1 group-hover/folder:rotate-12 group-focus-visible/folder:translate-x-1.5 group-focus-visible/folder:rotate-12 motion-reduce:transition-none" />
        {/* Frosted Front Pocket Lip */}
        <span className="relative z-10 mt-3 flex h-6 w-9 items-center justify-center rounded-[6px] bg-tile-hover/88 backdrop-blur-[4px] text-muted-foreground transition-colors group-hover/folder:text-foreground">
          {icon}
        </span>
      </div>

      <div className="min-w-0 flex-1">
        <div className="flex items-center justify-between gap-2">
          <span className="truncate text-[13.5px] font-semibold text-foreground">{title}</span>
          {countLabel ? (
            <span className="shrink-0 rounded-full bg-tile px-2 py-0.5 text-[11px] font-medium tabular-nums text-muted-foreground">
              {countLabel}
            </span>
          ) : null}
        </div>
        {subtitle ? (
          <p className="mt-0.5 line-clamp-1 text-xs text-muted-foreground">{subtitle}</p>
        ) : null}
      </div>
    </button>
  );
}
