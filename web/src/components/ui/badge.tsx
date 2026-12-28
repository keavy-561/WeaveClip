import * as React from 'react';
import { cn } from '@/lib/utils';

export interface BadgeProps extends React.HTMLAttributes<HTMLSpanElement> {
  variant?: 'teal' | 'ai' | 'neutral' | 'dark';
}

export function Badge({ className, variant = 'neutral', ...props }: BadgeProps) {
  const styles = {
    teal: 'bg-weave-teal/12 text-weave-teal border border-weave-teal/25',
    ai: 'bg-weave-ai/14 text-[#C7BFFF] border border-weave-ai/30',
    neutral: 'bg-weave-elev text-weave-txt2 border border-weave-line',
    dark: 'bg-black/65 text-zinc-100',
  }[variant];
  return (
    <span
      className={cn('inline-flex items-center gap-1 rounded px-1.5 py-0.5 text-[11px] font-medium leading-4 whitespace-nowrap', styles, className)}
      {...props}
    />
  );
}
