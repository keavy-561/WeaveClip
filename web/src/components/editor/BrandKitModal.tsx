import { Palette, Check } from 'lucide-react';
import { useState } from 'react';
import { useAppTranslation } from '@/hooks/useAppTranslation';
import { useEditorStore } from '@/stores/editorStore';
import { Dialog, DialogContent, DialogClose } from '@/components/ui/dialog';
import { Button } from '@/components/ui/button';
import { cn } from '@/lib/utils';

export function BrandKitModal({ open, onClose }: { open: boolean; onClose: () => void }) {
  const { t } = useAppTranslation();
  const brandColor = useEditorStore((s) => s.brandColor);
  const setBrandColor = useEditorStore((s) => s.setBrandColor);
  const [picked, setPicked] = useState(brandColor);
  const presets = ['#2DD4BF', '#3B82F6', '#F59E0B', '#EC4899', '#8B7CFF', '#22C55E'];

  return (
    <Dialog open={open} onOpenChange={(o) => !o && onClose()}>
      <DialogContent title={t('editor.brand.title')}>
        <div className="space-y-4">
          <p className="text-xs leading-relaxed text-weave-txt2">{t('editor.brand.desc')}</p>
          <div>
            <div className="mb-2 text-xs font-medium text-weave-txt2">{t('editor.brand.presets')}</div>
            <div className="flex gap-2.5">
              {presets.map((c) => (
                <button
                  key={c}
                  type="button"
                  onClick={() => setPicked(c)}
                  className="flex h-10 w-10 items-center justify-center rounded-lg transition-transform hover:scale-105 cursor-pointer"
                  style={{ backgroundColor: c }}
                  aria-label={c}
                >
                  {picked === c && <Check size={16} className="text-black/75" />}
                </button>
              ))}
            </div>
          </div>
          <div className="flex items-center justify-between rounded-xl border border-weave-line bg-weave-elev p-3.5">
            <span className="flex items-center gap-2 text-xs text-weave-txt2">
              <Palette size={14} />
              {t('editor.brand.primary')}
            </span>
            <div className="flex items-center gap-2">
              <input type="color" value={picked} onChange={(e) => setPicked(e.target.value)} className="h-7 w-9 cursor-pointer rounded bg-transparent" />
              <span className={cn('font-mono text-xs text-weave-txt')}>{picked.toUpperCase()}</span>
            </div>
          </div>
          <div className="flex justify-end gap-2">
            <DialogClose asChild>
              <Button variant="ghost">{t('common.cancel')}</Button>
            </DialogClose>
            <Button
              variant="default"
              style={{ backgroundColor: picked }}
              onClick={() => { setBrandColor(picked); document.documentElement.style.setProperty('--brand-color', picked); onClose(); }}
            >
              {t('editor.brand.apply')}
            </Button>
          </div>
        </div>
      </DialogContent>
    </Dialog>
  );
}
