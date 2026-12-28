import * as React from 'react';
import { Slot as SlotPrimitive } from 'radix-ui';
import { cva, type VariantProps } from 'class-variance-authority';
import { cn } from '@/lib/utils';

const buttonVariants = cva(
  'inline-flex items-center justify-center gap-1.5 whitespace-nowrap rounded-md font-medium transition-colors focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-weave-teal/50 disabled:pointer-events-none disabled:opacity-45 cursor-pointer select-none',
  {
    variants: {
      variant: {
        default: 'bg-weave-teal text-[#062825] font-semibold hover:brightness-105',
        ai: 'bg-weave-ai text-white font-semibold shadow-[0_4px_16px_rgba(139,124,255,0.25)] hover:brightness-110',
        outline: 'border border-weave-line2 bg-transparent text-weave-txt hover:bg-weave-elev',
        secondary: 'border border-weave-line bg-weave-elev text-weave-txt hover:bg-weave-elev2',
        ghost: 'text-weave-txt2 hover:bg-weave-elev hover:text-weave-txt',
        link: 'text-weave-teal underline-offset-4 hover:underline p-0 h-auto',
      },
      size: {
        sm: 'h-7 px-2.5 text-xs',
        default: 'h-8 px-3 text-[12.5px]',
        lg: 'h-11 px-5 text-sm rounded-[10px]',
        icon: 'h-8 w-8 p-0',
      },
    },
    defaultVariants: {
      variant: 'secondary',
      size: 'default',
    },
  }
);

export interface ButtonProps
  extends React.ButtonHTMLAttributes<HTMLButtonElement>,
    VariantProps<typeof buttonVariants> {
  asChild?: boolean;
}

export const Button = React.forwardRef<HTMLButtonElement, ButtonProps>(
  ({ className, variant, size, asChild = false, ...props }, ref) => {
    const Comp: React.ElementType = asChild ? SlotPrimitive.Root : 'button';
    return <Comp ref={ref} className={cn(buttonVariants({ variant, size }), className)} {...props} />;
  }
);
Button.displayName = 'Button';
