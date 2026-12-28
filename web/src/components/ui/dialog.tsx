import * as React from 'react';
import { Dialog as DialogPrimitive } from 'radix-ui';
import { X } from 'lucide-react';
import { cn } from '@/lib/utils';

export const Dialog = DialogPrimitive.Root;
export const DialogTrigger = DialogPrimitive.Trigger;
export const DialogClose = DialogPrimitive.Close;

export function DialogContent({
  className,
  children,
  title,
  ...props
}: React.ComponentPropsWithoutRef<typeof DialogPrimitive.Content> & { title?: string }) {
  return (
    <DialogPrimitive.Portal>
      <DialogPrimitive.Overlay className="fixed inset-0 z-50 bg-black/60 backdrop-blur-[2px]" />
      <DialogPrimitive.Content
        className={cn(
          'fixed left-1/2 top-1/2 z-50 w-full max-w-md -translate-x-1/2 -translate-y-1/2 rounded-xl border border-weave-line2 bg-weave-panel p-5 shadow-2xl focus:outline-none',
          className
        )}
        {...props}
      >
        {title && (
          <div className="mb-4 flex items-center justify-between">
            <DialogPrimitive.Title className="text-base font-bold text-weave-txt">{title}</DialogPrimitive.Title>
            <DialogPrimitive.Close className="rounded p-1 text-weave-txt3 hover:bg-weave-elev hover:text-weave-txt">
              <X size={16} />
            </DialogPrimitive.Close>
          </div>
        )}
        {children}
      </DialogPrimitive.Content>
    </DialogPrimitive.Portal>
  );
}
