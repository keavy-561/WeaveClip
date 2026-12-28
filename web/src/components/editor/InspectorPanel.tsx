import { useState } from 'react';
import { SlidersHorizontal, Music2, Gauge, Sparkles, Wand2 } from 'lucide-react';
import { useAppTranslation } from '@/hooks/useAppTranslation';
import { useEditorStore } from '@/stores/editorStore';
import type { Clip } from '@/types/timeline';
import { Slider } from '@/components/ui/slider';
import { Switch } from '@/components/ui/switch';
import { Button } from '@/components/ui/button';
import { cn } from '@/lib/utils';

const param = (clip: Clip | undefined, key: string, fallback: number): number => {
  const v = clip?.params?.[key];
  return typeof v === 'number' ? v : fallback;
};

export function InspectorPanel() {
  const { t } = useAppTranslation();
  const [tab, setTab] = useState<'visual' | 'audio' | 'speed' | 'anim' | 'ai'>('visual');
  const [aiApplied, setAiApplied] = useState(false);

  const updateSelectedClip = useEditorStore((s) => s.updateSelectedClip);
  const updateSelectedClipTransient = useEditorStore((s) => s.updateSelectedClipTransient);
  const beginClipEdit = useEditorStore((s) => s.beginClipEdit);
  const endClipEdit = useEditorStore((s) => s.endClipEdit);

  // Re-read on version bump
  useEditorStore((s) => s.version);
  const selectedClip = useEditorStore((s) => {
    for (const tr of s.dsl.tracks) {
      const found = tr.clips.find((c) => c.id === s.selectedClipId);
      if (found) return found;
    }
    return undefined;
  });

  // 开关状态直接来自选中片段的 params（与 FFmpeg 编译器默认值保持一致：denoise/interp 默认关，pitch 默认开）
  const denoise = Boolean(selectedClip?.params?.denoise);
  const interp = Boolean(selectedClip?.params?.interp);
  const pitch = selectedClip?.params?.pitch !== false && selectedClip?.params?.pitch !== 0;

  const tabs = [
    { id: 'visual' as const, label: t('editor.inspector.visual'), icon: SlidersHorizontal },
    { id: 'audio' as const, label: t('editor.inspector.audio'), icon: Music2 },
    { id: 'speed' as const, label: t('editor.inspector.speed'), icon: Gauge },
    { id: 'anim' as const, label: t('editor.inspector.anim'), icon: Sparkles },
    { id: 'ai' as const, label: t('editor.inspector.ai'), icon: Wand2 },
  ];

  const renderRow = (
    label: string,
    value: number,
    min: number,
    max: number,
    step: number,
    patchFn: (v: number) => Partial<Clip>,
    unit = '',
    commitLabel = '调整参数'
  ) => (
    <div className="space-y-1.5 py-1.5" key={label}>
      <div className="flex items-center justify-between text-[12px]">
        <span className="text-weave-txt2">{label}</span>
        <span className="rounded bg-[#151619] px-2 py-0.5 font-mono text-[11px] text-weave-txt tabular-nums">
          {value}{unit}
        </span>
      </div>
      <Slider
        value={value}
        min={min}
        max={max}
        step={step}
        aria-label={label}
        onChange={(v) => {
          beginClipEdit();
          updateSelectedClipTransient(patchFn(v));
        }}
        onCommit={() => endClipEdit(commitLabel)}
      />
    </div>
  );

  return (
    <aside className="flex h-full flex-col border-l border-weave-line bg-weave-panel" data-testid="inspector-panel">
      <div className="grid grid-cols-5 border-b border-weave-line">
        {tabs.map((tb) => {
          const Icon = tb.icon;
          const active = tab === tb.id;
          return (
            <button
              key={tb.id}
              type="button"
              onClick={() => setTab(tb.id)}
              className={cn(
                'flex flex-col items-center gap-0.5 border-b-2 py-2 text-[11px] transition-colors cursor-pointer',
                active ? 'border-weave-teal bg-weave-teal/5 text-weave-teal' : 'border-transparent text-weave-txt3 hover:text-weave-txt'
              )}
            >
              <Icon size={14} />
              {tb.label}
            </button>
          );
        })}
      </div>

      <div className="weave-scroll flex-1 overflow-y-auto p-3.5">
        {!selectedClip ? (
          <div className="mt-8 rounded-xl border border-dashed border-weave-line2 p-4 text-center text-xs leading-relaxed text-weave-txt3">
            {t('editor.noSelection')}
          </div>
        ) : (
          <div className="mb-3 flex items-center justify-between rounded-lg border border-weave-line bg-weave-elev px-2.5 py-1.5">
            <span className="font-mono text-[11px] text-weave-txt">{selectedClip.id}</span>
            <span className="font-mono text-[11px] text-weave-teal">{selectedClip.duration.toFixed(2)}s</span>
          </div>
        )}

        {selectedClip && tab === 'visual' && (
          <div className="space-y-1">
            {renderRow(t('editor.inspector.scale'), param(selectedClip, 'scale', 100), 50, 200, 1, (v) => ({ params: { ...selectedClip.params, scale: v } }), '%')}
            {renderRow(t('editor.inspector.posX'), param(selectedClip, 'posX', 0), -500, 500, 1, (v) => ({ params: { ...selectedClip.params, posX: v } }), 'px')}
            {renderRow(t('editor.inspector.posY'), param(selectedClip, 'posY', 0), -500, 500, 1, (v) => ({ params: { ...selectedClip.params, posY: v } }), 'px')}
            {renderRow(t('editor.inspector.rotate'), param(selectedClip, 'rotate', 0), -180, 180, 1, (v) => ({ params: { ...selectedClip.params, rotate: v } }), '°')}
            {renderRow(t('editor.inspector.opacity'), param(selectedClip, 'opacity', 100), 0, 100, 1, (v) => ({ params: { ...selectedClip.params, opacity: v } }), '%')}
            {renderRow(t('editor.inspector.brightness'), selectedClip.brightness ?? 0, -100, 100, 1, (v) => ({ brightness: v }), '', t('editor.inspector.brightness'))}
            {renderRow(t('editor.inspector.contrast'), selectedClip.contrast ?? 0, -100, 100, 1, (v) => ({ contrast: v }), '', t('editor.inspector.contrast'))}
            <div className="flex items-center justify-between pt-3 text-xs text-weave-txt2">
              <span>{t('editor.inspector.blend')}</span>
              <span className="rounded bg-weave-elev px-2.5 py-1 text-xs text-weave-txt">{t('editor.inspector.normal')}</span>
            </div>
          </div>
        )}

        {selectedClip && tab === 'audio' && (
          <div className="space-y-2">
            {renderRow(t('editor.inspector.volume'), Math.round((selectedClip.volume ?? 1) * 100), 0, 200, 1, (v) => ({ volume: v / 100 }), '%', t('editor.inspector.volume'))}
            <div className="flex items-center justify-between rounded-lg border border-weave-line bg-weave-elev px-3 py-2.5 text-xs">
              <span>{t('editor.inspector.denoise')}</span>
              <Switch
                checked={denoise}
                onCheckedChange={(checked) => selectedClip && updateSelectedClip({ params: { ...selectedClip.params, denoise: checked } }, t('editor.inspector.denoise'))}
                aria-label={t('editor.inspector.denoise')}
              />
            </div>
          </div>
        )}

        {selectedClip && tab === 'speed' && (
          <div className="space-y-2">
            {renderRow(t('editor.inspector.speedRate'), selectedClip.speed ?? 1, 0.25, 4, 0.05, (v) => ({ speed: v }), 'x', t('editor.inspector.speedRate'))}
            <div className="flex items-center justify-between rounded-lg border border-weave-line bg-weave-elev px-3 py-2.5 text-xs">
              <span>{t('editor.inspector.speedDur')}</span>
              <span className="font-mono text-weave-teal">{selectedClip.duration.toFixed(2)}s</span>
            </div>
            <div className="flex items-center justify-between rounded-lg border border-weave-line bg-weave-elev px-3 py-2.5 text-xs">
              <span>{t('editor.inspector.interp')}</span>
              <Switch
                checked={interp}
                onCheckedChange={(checked) => selectedClip && updateSelectedClip({ params: { ...selectedClip.params, interp: checked } }, t('editor.inspector.interp'))}
                aria-label={t('editor.inspector.interp')}
              />
            </div>
            <div className="flex items-center justify-between rounded-lg border border-weave-line bg-weave-elev px-3 py-2.5 text-xs">
              <span>{t('editor.inspector.pitch')}</span>
              <Switch
                checked={pitch}
                onCheckedChange={(checked) => selectedClip && updateSelectedClip({ params: { ...selectedClip.params, pitch: checked } }, t('editor.inspector.pitch'))}
                aria-label={t('editor.inspector.pitch')}
              />
            </div>
          </div>
        )}

        {selectedClip && tab === 'anim' && (
          <div className="space-y-3">
            {[
              { field: 'animIn', title: t('editor.inspector.animIn'), items: [t('editor.inspector.animNone'), t('editor.inspector.animFade'), t('editor.inspector.animRise'), t('editor.inspector.animZoom')] },
              { field: 'animOut', title: t('editor.inspector.animOut'), items: [t('editor.inspector.animNone'), t('editor.inspector.animFade'), t('editor.inspector.animZoom')] },
            ].map((group) => (
              <div key={group.title}>
                <div className="mb-2 text-xs font-medium text-weave-txt2">{group.title}</div>
                <div className="grid grid-cols-2 gap-2">
                  {group.items.map((it) => (
                    <button
                      key={it}
                      type="button"
                      onClick={() => updateSelectedClip({ params: { ...selectedClip.params, [group.field]: it } }, group.title)}
                      className={cn('rounded-lg border border-weave-line bg-weave-elev py-2.5 text-xs hover:border-weave-teal/50 cursor-pointer', selectedClip.params?.[group.field] === it && 'border-weave-teal text-weave-teal')}
                    >
                      {it}
                    </button>
                  ))}
                </div>
              </div>
            ))}
          </div>
        )}

        {selectedClip && tab === 'ai' && (
          <div className="space-y-3">
            {[
              { title: t('editor.inspector.aiEnhance'), desc: t('editor.inspector.aiEnhanceDesc'), patch: { brightness: 8, contrast: 12 } },
              { title: t('editor.inspector.aiMatting'), desc: t('editor.inspector.aiMattingDesc'), patch: { params: { ...selectedClip.params, cutout: true, cutoutColor: selectedClip.params?.cutoutColor ?? '00FF00' } } },
            ].map((item) => (
              <div key={item.title} className="rounded-xl border border-weave-ai/30 bg-weave-ai/8 p-3">
                <div className="text-xs font-semibold text-[#D7D0FF]">{item.title}</div>
                <p className="mt-1 text-[11px] leading-relaxed text-weave-txt3">{item.desc}</p>
                <Button
                  variant="ai"
                  size="sm"
                  className="mt-2.5 w-full"
                  onClick={() => { updateSelectedClip(item.patch, item.title); setAiApplied(true); }}
                >
                  {t('editor.inspector.aiRun')}
                </Button>
              </div>
            ))}
            {selectedClip.params?.cutout === true || selectedClip.params?.cutout === 1 ? (
              <div className="rounded-xl border border-weave-line bg-weave-elev p-3 text-xs" data-testid="cutout-controls">
                <div className="flex items-center justify-between">
                  <span className="text-weave-txt2">{t('editor.inspector.cutoutColor')}</span>
                  <label className="flex items-center gap-2">
                    <span className="font-mono text-[11px] text-weave-txt3">#{String(selectedClip.params?.cutoutColor ?? '00FF00').replace('#', '').toUpperCase()}</span>
                    <input
                      type="color"
                      aria-label={t('editor.inspector.cutoutColor')}
                      value={`#${String(selectedClip.params?.cutoutColor ?? '00FF00').replace('#', '')}`}
                      onChange={(e) => updateSelectedClip({ params: { ...selectedClip.params, cutout: true, cutoutColor: e.target.value.replace('#', '').toUpperCase() } }, t('editor.inspector.cutoutColor'))}
                      className="h-7 w-10 cursor-pointer rounded border border-weave-line2 bg-transparent p-0.5"
                    />
                  </label>
                </div>
                <Button
                  variant="outline"
                  size="sm"
                  className="mt-2.5 w-full"
                  onClick={() => updateSelectedClip({ params: { ...selectedClip.params, cutout: false } }, t('editor.inspector.cutoutClear'))}
                >
                  {t('editor.inspector.cutoutClear')}
                </Button>
              </div>
            ) : null}
            {aiApplied && <div className="text-center text-xs text-weave-teal">{t('editor.inspector.aiApplied')}</div>}
          </div>
        )}
      </div>
    </aside>
  );
}
