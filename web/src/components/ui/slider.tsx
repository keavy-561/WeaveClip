import { Slider as SliderPrimitive } from 'radix-ui';
import { cn } from '@/lib/utils';

export interface SliderProps {
  value: number;
  min?: number;
  max?: number;
  step?: number;
  onChange: (value: number) => void;
  onCommit?: (value: number) => void;
  className?: string;
  'aria-label'?: string;
}

export function Slider({ value, min = 0, max = 100, step = 1, onChange, onCommit, className, ...rest }: SliderProps) {
  return (
    <SliderPrimitive.Root
      className={cn('relative flex h-4 w-full touch-none select-none items-center cursor-pointer', className)}
      value={[value]}
      min={min}
      max={max}
      step={step}
      onValueChange={(v) => onChange(v[0])}
      onValueCommit={(v) => onCommit?.(v[0])}
      aria-label={rest['aria-label']}
    >
      <SliderPrimitive.Track className="relative h-1 w-full grow overflow-hidden rounded-full bg-[#34373F]">
        <SliderPrimitive.Range className="absolute h-full bg-weave-teal" />
      </SliderPrimitive.Track>
      <SliderPrimitive.Thumb className="block h-3 w-3 rounded-full border-2 border-weave-teal bg-white shadow focus:outline-none focus:ring-2 focus:ring-weave-teal/30" />
    </SliderPrimitive.Root>
  );
}
