import { Switch as SwitchPrimitive } from 'radix-ui';
import { cn } from '@/lib/utils';

export interface SwitchProps {
  checked: boolean;
  onCheckedChange: (checked: boolean) => void;
  'aria-label'?: string;
}

export function Switch({ checked, onCheckedChange, ...rest }: SwitchProps) {
  return (
    <SwitchPrimitive.Root
      checked={checked}
      onCheckedChange={onCheckedChange}
      aria-label={rest['aria-label']}
      className={cn(
        'inline-flex h-[19px] w-[34px] shrink-0 cursor-pointer items-center rounded-full transition-colors focus:outline-none',
        checked ? 'bg-weave-teal' : 'bg-[#3A3D45]'
      )}
    >
      <SwitchPrimitive.Thumb
        className={cn(
          'block h-[15px] w-[15px] rounded-full bg-white shadow transition-transform',
          checked ? 'translate-x-[16px] bg-[#062825]' : 'translate-x-[2px] bg-[#C9CDD6]'
        )}
      />
    </SwitchPrimitive.Root>
  );
}
