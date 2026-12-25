import { Switch as SwitchPrimitive } from '@base-ui/react/switch';
import { cn } from '@/lib/utils';

export function Switch({ className, ...props }: SwitchPrimitive.Root.Props) {
  return (
    <SwitchPrimitive.Root
      data-slot="switch"
      className={cn(
        'group inline-flex h-11 w-11 shrink-0 cursor-pointer touch-manipulation items-center justify-center rounded-lg border-0 bg-transparent p-0 outline-none focus-visible:ring-2 focus-visible:ring-ring data-[disabled]:cursor-not-allowed data-[disabled]:opacity-50 pointer-fine:h-8',
        className,
      )}
      {...props}
    >
      <span className="flex h-5 w-9 items-center rounded-full bg-input p-0.5 transition-colors group-hover:bg-input/85 group-data-[checked]:bg-primary group-data-[checked]:group-hover:bg-primary/90">
        <SwitchPrimitive.Thumb className="size-4 rounded-full bg-white shadow-sm transition-[transform,background-color] motion-reduce:transition-none group-data-[checked]:bg-primary-foreground data-[checked]:translate-x-4" />
      </span>
    </SwitchPrimitive.Root>
  );
}
