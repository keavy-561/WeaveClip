import { useRef, useState } from 'react';
import { useNavigate, useSearchParams } from 'react-router-dom';
import { Check, Sparkles, Upload, Wand2, ArrowRight, Film, Loader2 } from 'lucide-react';
import { useAppTranslation } from '@/hooks/useAppTranslation';
import { useEditorStore } from '@/stores/editorStore';
import { TopNav } from '@/components/TopNav';
import { Button } from '@/components/ui/button';
import { Badge } from '@/components/ui/badge';
import { Switch } from '@/components/ui/switch';
import { cn, isRealApiMode } from '@/lib/utils';
import { createProjectFromBrief } from '@/services/realWorkflow';
import { aiOutlineService, buildLocalOutline, type OutlineSceneItem } from '@/services/aiOutlineService';

const SCENE_IMAGES = ['tokyo-night.jpg', 'shibuya.jpg', 'ramen.jpg', 'fuji.jpg'];

const fmtClock = (sec: number) => {
  const s = Math.max(0, Math.round(sec));
  return `${String(Math.floor(s / 60)).padStart(2, '0')}:${String(s % 60).padStart(2, '0')}`;
};

export function CreatePage() {
  const { t, language } = useAppTranslation();
  const navigate = useNavigate();
  const [params] = useSearchParams();
  const setAspectRatio = useEditorStore((s) => s.setAspectRatio);

  const [prompt, setPrompt] = useState(params.get('prompt') || '');
  const [style, setStyle] = useState(1);
  const [ratio, setRatio] = useState<'16:9' | '9:16' | '1:1'>('16:9');
  const [duration, setDuration] = useState(1);
  const [autoCaption, setAutoCaption] = useState(true);
  const [autoMusic, setAutoMusic] = useState(true);
  const [extra, setExtra] = useState('');
  const [planning, setPlanning] = useState(false);
  const [generated, setGenerated] = useState(true);
  const [extraCount, setExtraCount] = useState(0);
  const [importCount, setImportCount] = useState(() => (isRealApiMode() ? 0 : 16));
  const [localFiles, setLocalFiles] = useState<File[]>([]);
  const [creating, setCreating] = useState(false);
  const [createError, setCreateError] = useState<string | null>(null);
  const fileRef = useRef<HTMLInputElement>(null);

  const durationSec = [15, 30, 45][duration] || 30;
  const styleLabels = [t('create.style1'), t('create.style2'), t('create.style3'), t('create.style4')];
  const styleLabel = styleLabels[style] || 'cinematic';
  const [scenes, setScenes] = useState<OutlineSceneItem[]>(() =>
    buildLocalOutline(params.get('prompt') || t('create.defaultPromptSeed'), '16:9', 30, 'cinematic').scenes
  );
  const [outlineSource, setOutlineSource] = useState<'llm' | 'heuristic' | null>(null);
  const [outlineError, setOutlineError] = useState<string | null>(null);

  const runOutline = async () => {
    setPlanning(true);
    setGenerated(false);
    setOutlineError(null);
    try {
      const fullPrompt = (extra ? `${prompt}（${extra}）` : prompt).trim();
      if (!fullPrompt) {
        setOutlineError(t('create.promptRequired'));
        setPlanning(false);
        setGenerated(true);
        return;
      }
      const res = await aiOutlineService.generate({
        prompt: fullPrompt,
        ratio,
        durationSec,
        style: styleLabel,
        language: language || 'zh',
      });
      if (res.scenes && res.scenes.length > 0) {
        setScenes(res.scenes);
        setOutlineSource(res.source);
      }
      setGenerated(true);
    } catch (err) {
      setOutlineError(err instanceof Error ? err.message : t('create.outlineError'));
      setGenerated(true);
    } finally {
      setPlanning(false);
    }
  };

  const enterEditor = async () => {
    setAspectRatio(ratio);
    if (!isRealApiMode()) {
      navigate('/editor/demo-tokyo');
      return;
    }
    setCreating(true);
    setCreateError(null);
    try {
      const durationSec = [15, 30, 45][duration] || 30;
      const styleLabel = [t('create.style1'), t('create.style2'), t('create.style3'), t('create.style4')][style] || 'cinematic';
      const fullPrompt = extra ? `${prompt} (${extra})` : prompt;
      const { projectId, warning } = await createProjectFromBrief({
        prompt: fullPrompt,
        styleLabel,
        ratio,
        durationSec,
        autoCaption,
        autoMusic,
        files: localFiles,
      });
      if (warning) {
        // 项目已建好：把提示带到编辑器（存 sessionStorage，刷新后可重看一次由用户忽略）
        try { sessionStorage.setItem(`weaveclip-notice-${projectId}`, warning); } catch { /* ignore */ }
      }
      navigate(`/editor/${projectId}`);
    } catch (err) {
      setCreateError(err instanceof Error ? err.message : t('create.createError'));
    } finally {
      setCreating(false);
    }
  };

  return (
    <div className="min-h-screen bg-weave-bg text-weave-txt" data-testid="create-page">
      <TopNav />

      <div className="mx-auto max-w-6xl px-6 py-8">
        {/* Steps */}
        <div className="flex flex-wrap items-center justify-between gap-4">
          <div>
            <Badge variant="ai"><Sparkles size={11} />{t('create.badge')}</Badge>
            <h1 className="mt-3 text-3xl font-extrabold tracking-tight">{t('create.title')}</h1>
            <p className="mt-2 text-xs text-weave-txt2">{t('create.subtitle')}</p>
          </div>
          <div className="flex items-center gap-2">
            {[
              { n: 1, label: t('create.step1') },
              { n: 2, label: t('create.step2') },
              { n: 3, label: t('create.step3') },
            ].map((s, idx) => (
              <div key={s.n} className="flex items-center gap-2">
                <div className={cn('flex items-center gap-2 rounded-full px-3 py-1.5 text-xs', s.n <= 2 ? 'bg-weave-teal/12 text-weave-teal' : 'bg-weave-panel text-weave-txt3')}>
                  <span className="flex h-5 w-5 items-center justify-center rounded-full bg-current/15 text-[11px] font-bold">
                    {s.n === 1 ? <Check size={12} /> : s.n}
                  </span>
                  {s.label}
                </div>
                {idx < 2 && <div className="h-px w-5 bg-weave-line2" />}
              </div>
            ))}
          </div>
        </div>

        <div className="mt-7 grid grid-cols-1 gap-6 lg:grid-cols-[1fr_1.05fr]">
          {/* Left brief form */}
          <div className="space-y-5 rounded-2xl border border-weave-line bg-weave-panel p-5">
            <div>
              <label className="mb-2 block text-xs font-semibold text-weave-txt">{t('create.promptLabel')}</label>
              <textarea
                value={prompt}
                onChange={(e) => setPrompt(e.target.value)}
                placeholder={t('create.promptPlaceholder')}
                rows={4}
                className="w-full resize-none rounded-xl border border-weave-line bg-[#131417] p-3 text-[13px] leading-relaxed text-weave-txt placeholder:text-weave-txt3 focus:border-weave-ai focus:outline-none"
              />
            </div>

            <div>
              <label className="mb-2 block text-xs font-medium text-weave-txt2">{t('create.styleLabel')}</label>
              <div className="grid grid-cols-4 gap-2">
                {[
                  t('create.style1'), t('create.style2'), t('create.style3'), t('create.style4'),
                ].map((label, idx) => (
                  <button
                    key={label}
                    type="button"
                    onClick={() => setStyle(idx)}
                    className={cn('rounded-lg border py-2 text-xs cursor-pointer', style === idx ? 'border-weave-teal bg-weave-teal/10 text-weave-teal' : 'border-weave-line bg-[#151619] text-weave-txt2 hover:text-weave-txt')}
                  >
                    {label}
                  </button>
                ))}
              </div>
            </div>

            <div className="grid grid-cols-2 gap-4">
              <div>
                <label className="mb-2 block text-xs font-medium text-weave-txt2">{t('create.ratioLabel')}</label>
                <div className="grid grid-cols-3 gap-1.5">
                  {(['16:9', '9:16', '1:1'] as const).map((r) => (
                    <button key={r} type="button" onClick={() => setRatio(r)} className={cn('rounded-lg border py-2 font-mono text-xs cursor-pointer', ratio === r ? 'border-weave-teal bg-weave-teal/10 text-weave-teal' : 'border-weave-line bg-[#151619] text-weave-txt2')}>
                      {r}
                    </button>
                  ))}
                </div>
              </div>
              <div>
                <label className="mb-2 block text-xs font-medium text-weave-txt2">{t('create.durationLabel')}</label>
                <div className="flex flex-col gap-1.5">
                  {[
                    t('create.dur1'), t('create.dur2'), t('create.dur3'),
                  ].map((label, idx) => (
                    <button key={label} type="button" onClick={() => setDuration(idx)} className={cn('rounded-md border px-2 py-1 text-left text-[11px] cursor-pointer', duration === idx ? 'border-weave-teal/60 bg-weave-teal/10 text-weave-teal' : 'border-weave-line bg-[#151619] text-weave-txt2')}>
                      {label}
                    </button>
                  ))}
                </div>
              </div>
            </div>

            <div className="space-y-2.5 rounded-xl border border-weave-line bg-[#151619] p-3">
              <div className="flex items-center justify-between text-xs text-weave-txt2">
                <span>{t('create.autoCaption')}</span>
                <Switch checked={autoCaption} onCheckedChange={setAutoCaption} aria-label={t('create.autoCaption')} />
              </div>
              <div className="flex items-center justify-between text-xs text-weave-txt2">
                <span>{t('create.autoMusic')}</span>
                <Switch checked={autoMusic} onCheckedChange={setAutoMusic} aria-label={t('create.autoMusic')} />
              </div>
            </div>

            <div>
              <div className="mb-2 flex items-center justify-between text-xs text-weave-txt2">
                <span>{t('create.selectedMaterials')} · <strong className="text-weave-teal">{importCount}</strong></span>
                <Button variant="ghost" size="sm" onClick={() => fileRef.current?.click()}>
                  <Upload size={13} />{t('create.importAssets')}
                </Button>
                <input ref={fileRef} type="file" multiple accept="video/*,image/*,audio/*" className="hidden" onChange={(e) => { if (e.target.files) { const fs = Array.from(e.target.files); setLocalFiles((prev) => [...prev, ...fs]); setImportCount((c) => c + fs.length); } }} />
              </div>
              <div className="grid grid-cols-6 gap-1.5">
                {['tokyo-night.jpg', 'shibuya.jpg', 'ramen.jpg', 'tower.jpg', 'night-alley.jpg', 'fuji.jpg'].map((img) => (
                  <img key={img} src={`/samples/${img}`} alt="ref" className="aspect-video rounded-md object-cover ring-1 ring-white/10" />
                ))}
              </div>
            </div>

            <div className="space-y-2">
              <label className="block text-xs font-medium text-weave-txt2">{t('create.adjustLabel')}</label>
              <input
                value={extra}
                onChange={(e) => setExtra(e.target.value)}
                placeholder={t('create.adjustPlaceholder')}
                className="h-9 w-full rounded-lg border border-weave-line bg-[#151619] px-3 text-xs text-weave-txt placeholder:text-weave-txt3 focus:border-weave-ai focus:outline-none"
              />
            </div>

            <Button variant="ai" size="lg" className="w-full" onClick={runOutline} disabled={planning}>
              {planning ? <Loader2 size={16} className="animate-spin" /> : <Wand2 size={16} />}
              {t('create.generateOutline')}
            </Button>
          </div>

          {/* Right storyboard preview */}
          <div className="flex flex-col rounded-2xl border border-weave-line bg-weave-panel p-5">
            <div className="flex items-center justify-between">
              <h2 className="flex items-center gap-2 text-base font-bold">
                <Film size={17} className="text-weave-teal" />
                {t('create.previewTitle')}
              </h2>
              <Badge variant="teal">{ratio} · {durationSec}s</Badge>
            </div>
            <p className="mt-1.5 text-xs text-weave-txt3">
              {outlineSource === 'llm' ? t('create.outlineSourceLlm') : outlineSource === 'heuristic' ? t('create.outlineSourceHeuristic') : t('create.outlineReady')}
            </p>
            {outlineError && (
              <div className="mt-3 rounded-lg border border-red-500/40 bg-red-500/10 px-3 py-2 text-xs text-red-300" data-testid="outline-error">
                {outlineError}
              </div>
            )}

            {planning ? (
              <div className="flex flex-1 flex-col items-center justify-center py-20 text-weave-ai">
                <Loader2 size={32} className="animate-spin" />
                <p className="mt-3 text-xs text-weave-txt3">{t('create.generateOutline')}…</p>
              </div>
            ) : (
              <div className="mt-4 space-y-3" data-testid="storyboard-list">
                {scenes.map((sc, idx) => {
                  const prevSum = scenes.slice(0, idx).reduce((acc, s) => acc + (s.durationSec || 0), 0);
                  const range = `${fmtClock(prevSum)} – ${fmtClock(prevSum + (sc.durationSec || 0))}`;
                  return (
                    <div key={`${sc.title}-${idx}`} className="flex items-center gap-3.5 rounded-xl border border-weave-line bg-[#151619] p-2.5 animate-fade-up" data-testid={`outline-scene-${idx}`}>
                      <div className="relative h-20 w-32 shrink-0 overflow-hidden rounded-lg">
                        <img src={`/samples/${SCENE_IMAGES[idx % SCENE_IMAGES.length]}`} alt={sc.title} className="h-full w-full object-cover" />
                        <span className="absolute left-1.5 top-1.5 flex h-5 w-5 items-center justify-center rounded bg-black/70 font-mono text-[10px] font-bold text-weave-teal">{idx + 1}</span>
                      </div>
                      <div className="min-w-0 flex-1">
                        <div className="truncate text-[13px] font-semibold text-weave-txt" title={sc.title}>{sc.title}</div>
                        <div className="mt-0.5 font-mono text-[11px] text-weave-teal tabular-nums">{range}</div>
                        <p className="mt-1 line-clamp-2 text-[11px] leading-snug text-weave-txt2">{sc.summary}</p>
                        <div className="mt-1 flex items-center gap-1.5 text-[10px] text-weave-txt3">
                          {autoCaption && <span>CC</span>}
                          {autoMusic && <span>BGM</span>}
                          <span className="truncate">{sc.visual}</span>
                          {extraCount > 0 && <span>· +{extraCount}</span>}
                        </div>
                      </div>
                    </div>
                  );
                })}
              </div>
            )}

            {extra && (
              <button
                type="button"
                onClick={() => { setExtraCount((c) => c + 1); setExtra(''); }}
                className="mt-3 self-start text-xs text-weave-ai hover:underline cursor-pointer"
              >
                + {t('create.adjustLabel')}: {extra}
              </button>
            )}

            <div className="mt-6 border-t border-weave-line pt-4">
              {createError && (
                <div className="mb-3 rounded-lg border border-red-500/40 bg-red-500/10 px-3 py-2 text-xs text-red-300" data-testid="create-error">
                  {createError}
                </div>
              )}
              <Button variant="default" size="lg" className="w-full text-sm" onClick={enterEditor} disabled={creating} data-testid="enter-editor-btn">
                {creating ? <Loader2 size={16} className="animate-spin" /> : null}
                {creating ? t('create.creatingProject') : t('create.openInEditor')}
                {!creating && <ArrowRight size={16} />}
              </Button>
              <p className="mt-2.5 text-center text-[11px] text-weave-txt3">{t('editor.proposal.footnote')}</p>
            </div>
            <span className="hidden">{generated ? 'ready' : 'draft'}</span>
          </div>
        </div>
      </div>
    </div>
  );
}
export default CreatePage;
