import { cn } from '@/lib/utils';

export function BrandMark({ size = 28, className }: { size?: number; className?: string }) {
  return (
    <svg width={size} height={size} viewBox="0 0 32 32" fill="none" className={cn('shrink-0', className)}>
      <rect x="1" y="1" width="30" height="30" rx="8" fill="#1B1C20" stroke="#3A3D45" />
      <path d="M7 11L25 22" stroke="#2DD4BF" strokeWidth="3.2" strokeLinecap="round" />
      <path d="M7 22L25 11" stroke="#8B7CFF" strokeWidth="3.2" strokeLinecap="round" />
      <rect x="14.4" y="14.4" width="3.2" height="3.2" rx="0.6" transform="rotate(45 16 16)" fill="#F3F4F6" />
    </svg>
  );
}

export function BrandLogo({ subtitle, className }: { subtitle?: string; className?: string }) {
  return (
    <div className={cn('flex items-center gap-2.5', className)}>
      <BrandMark size={30} />
      <div className="leading-tight">
        <div className="text-[15px] font-bold tracking-wide text-weave-txt">
          织影 <span className="font-semibold text-weave-txt2">WeaveClip</span>
        </div>
        {subtitle && <div className="mt-0.5 text-[10.5px] text-weave-txt3">{subtitle}</div>}
      </div>
    </div>
  );
}
