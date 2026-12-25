import type { ComponentProps } from 'react';
import { Command as Primitive } from 'cmdk';
import { Search } from 'lucide-react';
import { cn } from '@/lib/utils';

export const Command = Primitive;
export const CommandList = Primitive.List;
export const CommandEmpty = Primitive.Empty;

export function CommandInput({ className, ...props }: ComponentProps<typeof Primitive.Input>) {
  return (
    <div className="mx-2 flex items-center gap-2 border-0 border-b border-solid border-border px-1 text-muted-foreground">
      <Search className="size-4" aria-hidden="true" />
      <Primitive.Input
        className={cn(
          'h-11 min-w-0 flex-1 border-0 bg-transparent font-sans text-sm text-foreground outline-none placeholder:text-muted-foreground',
          className,
        )}
        {...props}
      />
    </div>
  );
}

export function CommandItem({ className, ...props }: ComponentProps<typeof Primitive.Item>) {
  return (
    <Primitive.Item
      className={cn(
        'flex min-h-11 cursor-pointer items-center gap-2.5 rounded-lg px-3 py-2 outline-none pointer-fine:min-h-9 data-[selected=true]:bg-muted data-[disabled=true]:pointer-events-none [&_svg]:size-4 [&_svg]:shrink-0',
        className,
      )}
      {...props}
    />
  );
}
