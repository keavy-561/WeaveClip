import { cn } from '@/lib/utils';

/** 官网/登录页专用的织剪品牌图形：蓝色渐变水滴 + 织线 + 眼睛，呼应参考站的蓝色主视觉。 */
export function LandingMark({ size = 32, className }: { size?: number; className?: string }) {
  return (
    <svg
      width={size}
      height={size}
      viewBox="0 0 96 96"
      fill="none"
      className={cn('shrink-0', className)}
      aria-hidden
    >
      <defs>
        <linearGradient id="wc-mark-grad" x1="14" y1="8" x2="84" y2="90" gradientUnits="userSpaceOnUse">
          <stop stopColor="#5B9BFF" />
          <stop offset="0.55" stopColor="#2B7FFF" />
          <stop offset="1" stopColor="#155DFC" />
        </linearGradient>
      </defs>
      <path
        d="M50 5.5c14.5 0 38 13.5 38 40.5 0 25-17 44.5-40 44.5C25 90.5 6.5 75 6.5 51.5 6.5 28.5 29 5.5 50 5.5Z"
        fill="url(#wc-mark-grad)"
      />
      <path d="M27 36 69 62" stroke="#FFFFFF" strokeOpacity="0.92" strokeWidth="6" strokeLinecap="round" />
      <path d="M27 62 69 36" stroke="#FFFFFF" strokeOpacity="0.72" strokeWidth="6" strokeLinecap="round" />
      <rect x="43.2" y="45.2" width="9.6" height="9.6" rx="1.6" transform="rotate(45 48 50)" fill="#FFFFFF" />
      <rect x="62" y="40" width="5" height="9" rx="2.5" fill="#FFFFFF" fillOpacity="0.92" />
      <rect x="71.5" y="36" width="5" height="9" rx="2.5" fill="#FFFFFF" fillOpacity="0.78" />
    </svg>
  );
}

export function LandingWordmark({
  className,
  markSize = 30,
  tone = 'dark',
}: {
  className?: string;
  markSize?: number;
  tone?: 'dark' | 'light';
}) {
  return (
    <span className={cn('inline-flex items-center gap-2', className)}>
      <LandingMark size={markSize} />
      <span
        className={cn(
          'text-[19px] font-bold tracking-tight leading-none',
          tone === 'light' ? 'text-white' : 'text-[#101828]',
        )}
      >
        WeaveClip
      </span>
      <span
        className={cn(
          'hidden rounded-full px-1.5 py-0.5 text-[10px] font-semibold leading-none sm:inline-block',
          tone === 'light' ? 'bg-white/12 text-white/80' : 'bg-[#eff4ff] text-[#155dfc]',
        )}
      >
        织剪
      </span>
    </span>
  );
}