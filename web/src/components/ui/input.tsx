import * as React from 'react';
import { cn } from '@/lib/utils';

export const Input = React.forwardRef<HTMLInputElement, React.InputHTMLAttributes<HTMLInputElement>>(
  ({ className, ...props }, ref) => (
    <input
      ref={ref}
      className={cn(
        'flex h-8 w-full rounded-md border border-weave-line bg-[#151619] px-2.5 text-xs text-weave-txt placeholder:text-weave-txt3 focus:outline-none focus:border-weave-teal focus:ring-2 focus:ring-weave-teal/15',
        className
      )}
      {...props}
    />
  )
);
Input.displayName = 'Input';
