import type { ReactNode } from 'react';
import { ChevronRight } from 'lucide-react';

export function AdminDisclosure({ title, children }: { title: ReactNode; children: ReactNode }) {
  return (
    <details className="group min-w-0 rounded-xl border border-solid border-border/80 text-sm">
      <summary className="flex min-h-11 cursor-pointer list-none items-center justify-between gap-2 rounded-xl px-3 font-medium hover:bg-muted focus-visible:outline-2 focus-visible:outline-ring pointer-fine:min-h-10 [&::-webkit-details-marker]:hidden">
        <span>{title}</span>
        <ChevronRight className="size-4 shrink-0 text-muted-foreground transition-transform group-open:rotate-90 motion-reduce:transition-none" />
      </summary>
      <div className="px-3 pb-3 text-muted-foreground [overflow-wrap:anywhere]">{children}</div>
    </details>
  );
}
