import { cn } from '@/lib/utils';
import { BrandMark } from '@/components/BrandLogo';

export function LandingMark({ size = 28, className }: { size?: number; className?: string }) {
  return <BrandMark size={size} className={className} />;
}

export function LandingWordmark({
  className,
  markSize = 28,
  tone = 'dark',
}: {
  className?: string;
  markSize?: number;
  tone?: 'dark' | 'light';
}) {
  return (
    <span className={cn('inline-flex items-center gap-2.5', className)}>
      <BrandMark size={markSize} />
      <span
        className={cn(
          'text-[20px] font-bold tracking-tight leading-none',
          tone === 'light' ? 'text-white' : 'text-[#101828]',
        )}
      >
        Weave
      </span>
    </span>
  );
}
