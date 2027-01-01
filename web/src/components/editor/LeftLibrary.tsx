import { useEffect, useRef, useState } from 'react';
import {
  Clapperboard, Music, Type, Sticker, Sparkles, Shuffle, Filter, SlidersHorizontal, Wand2,
  Search, Upload, Plus, WandSparkles, Play, FileArchive,
} from 'lucide-react';
import { useAppTranslation } from '@/hooks/useAppTranslation';
import { useEditorStore, type LeftTool } from '@/stores/editorStore';
import type { Asset } from '@/types/asset';
import { Input } from '@/components/ui/input';
import { Button } from '@/components/ui/button';
import { Switch } from '@/components/ui/switch';
import { cn, isRealApiMode } from '@/lib/utils';
import { loadEditorProject, uploadProjectFiles } from '@/services/realWorkflow';
import { interchangeService } from '@/services/interchangeService';
import { sendPromptToAi } from '@/lib/events';
import { probeVideoThumbnail } from '@/utils/mediaImport';
import { AssetInsightSection } from './AssetInsightSection';

export function LeftLibrary() {
  const { t } = useAppTranslation();
  const activeTool = useEditorStore((s) => s.activeLeftTool);
  const setActiveLeftTool = useEditorStore((s) => s.setActiveLeftTool);
  const assets = useEditorStore((s) => s.assets);
  const addLocalAssets = useEditorStore((s) => s.addLocalAssets);
  const currentProjectId = useEditorStore((s) => s.projectId);
  const addAssetToTimeline = useEditorStore((s) => s.addAssetToTimeline);
  const changeMusic = useEditorStore((s) => s.changeMusic);
  const addCaptionAtPlayhead = useEditorStore((s) => s.addCaptionAtPlayhead);
  const updateSelectedClip = useEditorStore((s) => s.updateSelectedClip);
  const selectClip = useEditorStore((s) => s.selectClip);
  const playhead = useEditorStore((s) => s.playhead);
  const tracks = useEditorStore((s) => s.dsl.tracks);
  const selectedClipId = useEditorStore((s) => s.selectedClipId);
  const updateAsset = useEditorStore((s) => s.updateAsset);
  const brandColor = useEditorStore((s) => s.brandColor);

  const [query, setQuery] = useState('');
  const [category, setCategory] = useState<'all' | 'city' | 'food' | 'nature'>('all');
  const [captionText, setCaptionText] = useState(t('editor.textInputDefault'));
  const [fxToast, setFxToast] = useState<string | null>(null);
  const selectedClipForParams = tracks.flatMap((tr) => tr.clips).find((c) => c.id === selectedClipId);
  const fileInputRef = useRef<HTMLInputElement>(null);
  const audioInputRef = useRef<HTMLInputElement>(null);
  const audioAssets = assets.filter((a) => a.type === 'audio');

  const tools: Array<{ id: LeftTool; label: string; icon: typeof Clapperboard }> = [
    { id: 'media', label: t('editor.tool.media'), icon: Clapperboard },
    { id: 'audio', label: t('editor.tool.audio'), icon: Music },
    { id: 'text', label: t('editor.tool.text'), icon: Type },
    { id: 'sticker', label: t('editor.tool.sticker'), icon: Sticker },
    { id: 'effects', label: t('editor.tool.effects'), icon: Sparkles },
    { id: 'transition', label: t('editor.tool.transition'), icon: Shuffle },
    { id: 'filter', label: t('editor.tool.filter'), icon: Filter },
    { id: 'adjust', label: t('editor.tool.adjust'), icon: SlidersHorizontal },
    { id: 'ai', label: t('editor.tool.ai'), icon: Wand2 },
  ];

  const flash = (msg: string) => {
    setFxToast(msg);
    setTimeout(() => setFxToast((cur) => (cur === msg ? null : cur)), 2600);
  };

  useEffect(() => {
    const onToast = (e: Event) => {
      const detail = (e as CustomEvent<string>).detail;
      if (typeof detail === 'string' && detail) flash(detail);
    };
    window.addEventListener('weaveclip:toast', onToast);
    return () => window.removeEventListener('weaveclip:toast', onToast);
  }, []);

  const openFilmInputRef = useRef<HTMLInputElement>(null);
  const [importingOpenFilm, setImportingOpenFilm] = useState(false);

  // OpenFilm 工程（zip / film.html）导入：媒体入库为项目素材，时间线保存为新版本后重新加载编辑器
  const handleOpenFilmFile = (files: FileList | null) => {
    const file = files?.[0];
    if (!file) return;
    if (openFilmInputRef.current) openFilmInputRef.current.value = '';
    if (!isRealApiMode() || !/^\d+$/.test(currentProjectId)) return;
    setImportingOpenFilm(true);
    flash(t('editor.openFilm.importing'));
    void interchangeService
      .importOpenFilm(currentProjectId, file)
      .then(async (result) => {
        await loadEditorProject(currentProjectId);
        const n = result.warnings.length;
        flash(
          n > 0
            ? t('editor.openFilm.importedWithNotes', { version: result.version, clips: result.importedClips, notes: n })
            : t('editor.openFilm.imported', { version: result.version, clips: result.importedClips }),
        );
      })
      .catch((err: unknown) => {
        const msg = (err as { response?: { data?: { message?: string } } })?.response?.data?.message;
        flash(msg || (err instanceof Error ? err.message : t('editor.openFilm.importFailed')));
      })
      .finally(() => setImportingOpenFilm(false));
  };

  const catKeywords: Record<string, string[]> = {
    city: ['城市', '街头', '夜景', '霓虹'],
    food: ['美食'],
    nature: ['自然', '日落'],
  };
  const filteredAssets = assets.filter((a) => {
    if (a.type !== 'video' && a.type !== 'image') return false;
    const matchQ = !query || a.fileName.toLowerCase().includes(query.toLowerCase());
    const tags = (a.metadata?.tags as string[]) || [];
    const matchC = category === 'all' || tags.some((tg) => catKeywords[category].includes(tg));
    return matchQ && matchC;
  });

  const handleFiles = (files: FileList | null) => {
    if (!files?.length) return;
    if (isRealApiMode() && /^\d+$/.test(currentProjectId)) {
      // 真实模式：上传到当前后端项目（预签名直传 + confirm）
      const list = Array.from(files);
      if (fileInputRef.current) fileInputRef.current.value = '';
      if (audioInputRef.current) audioInputRef.current.value = '';
      flash(t('editor.uploadingAssets'));
      void uploadProjectFiles(currentProjectId, list)
        .then((uploaded) => {
          addLocalAssets(uploaded);
          flash(`${uploaded.length} ${t('editor.imported')}`);
        })
        .catch((err: unknown) => {
          flash(err instanceof Error ? err.message : t('create.createError'));
        });
      return;
    }
    const list = Array.from(files);
    const pairs = list.map((file, i) => {
      const type: Asset['type'] = file.type.startsWith('audio') ? 'audio' : file.type.startsWith('image') ? 'image' : 'video';
      const objectUrl = URL.createObjectURL(file);
      const asset: Asset = {
        id: `local-${Date.now()}-${i}`,
        projectId: 'local',
        type,
        storagePath: '',
        fileName: file.name,
        fileSize: file.size,
        duration: type === 'audio' ? 30 : 8,
        width: type === 'audio' ? null : 1920,
        height: type === 'audio' ? null : 1080,
        thumbnailUrl: type === 'image' ? objectUrl : null,
        fps: type === 'video' ? 30 : null,
        codec: type === 'audio' ? 'AAC' : 'H.264',
        playbackUrl: objectUrl,
        transcript: null,
        metadata: { tags: ['本地导入'] },
        analysis: null,
        createdAt: new Date().toISOString(),
      };
      return { file, asset };
    });
    addLocalAssets(pairs.map((p) => p.asset));
    flash(`${pairs.length} ${t('editor.imported')}`);

    // 视频不能直接把 Blob URL 塞进 <img>，异步抽帧生成封面缩略图并回填真实时长/尺寸
    for (const { file, asset } of pairs) {
      if (asset.type !== 'video') continue;
      void probeVideoThumbnail(file).then((meta) => {
        const patch: Partial<Asset> = {};
        if (meta.thumbnailUrl) patch.thumbnailUrl = meta.thumbnailUrl;
        if (meta.duration !== null) patch.duration = meta.duration;
        if (meta.width !== null) patch.width = meta.width;
        if (meta.height !== null) patch.height = meta.height;
        if (Object.keys(patch).length > 0) updateAsset(asset.id, patch);
      });
    }
    if (fileInputRef.current) fileInputRef.current.value = '';
    if (audioInputRef.current) audioInputRef.current.value = '';
  };

  return (
    <div className="flex h-full min-h-0 border-r border-weave-line bg-weave-bg" data-testid="left-library">
      {/* Icon rail */}
      <div className="flex w-14 shrink-0 flex-col items-center gap-1 border-r border-weave-line bg-[#16171B] py-2">
        {tools.map((item) => {
          const Icon = item.icon;
          const active = activeTool === item.id;
          return (
            <button
              key={item.id}
              type="button"
              onClick={() => setActiveLeftTool(item.id)}
              title={item.label}
              data-testid={`tool-${item.id}`}
              className={cn(
                'flex w-12 flex-col items-center gap-0.5 rounded-lg py-1.5 text-[10px] transition-colors cursor-pointer',
                active ? 'bg-weave-teal/12 text-weave-teal' : item.id === 'ai' ? 'text-[#C7BFFF] hover:bg-weave-ai/10' : 'text-weave-txt3 hover:bg-weave-elev hover:text-weave-txt'
              )}
            >
              <Icon size={17} />
              <span className="max-w-full truncate px-0.5 leading-tight">{item.label}</span>
            </button>
          );
        })}
      </div>

      {/* Panel body */}
      <div className="relative flex w-[272px] min-w-0 flex-col bg-weave-panel">
        {fxToast && (
          <div className="absolute inset-x-3 top-2 z-20 rounded-lg border border-weave-teal/40 bg-[#123330] px-3 py-2 text-[11.5px] text-weave-teal shadow-lg animate-fade-up">
            {fxToast}
          </div>
        )}

        {activeTool === 'media' && (
          <>
            <div className="space-y-2.5 p-3 pb-2">
              <div className="flex items-center justify-between">
                <h3 className="text-[13px] font-semibold text-weave-txt">{t('editor.tool.media')}</h3>
                <span className="text-[10.5px] text-weave-txt3">{assets.length}</span>
              </div>
              <div className="relative">
                <Search size={13} className="absolute left-2.5 top-2 text-weave-txt3" />
                <Input value={query} onChange={(e) => setQuery(e.target.value)} placeholder={t('editor.searchAsset')} className="pl-7" />
              </div>
              <div className="flex gap-1.5">
                {([
                  ['all', t('editor.all')],
                  ['city', t('editor.catCity')],
                  ['food', t('editor.catFood')],
                  ['nature', t('editor.catNature')],
                ] as const).map(([k, label]) => (
                  <button
                    key={k}
                    type="button"
                    onClick={() => setCategory(k)}
                    className={cn(
                      'rounded-full px-2.5 py-0.5 text-[11px] transition-colors cursor-pointer',
                      category === k ? 'bg-weave-teal/15 text-weave-teal' : 'bg-weave-elev text-weave-txt2 hover:text-weave-txt'
                    )}
                  >
                    {label}
                  </button>
                ))}
              </div>
            </div>

            <div className="weave-scroll flex-1 space-y-3 overflow-y-auto px-3 pb-3">
              <div className="grid grid-cols-2 gap-2">
                {filteredAssets.map((asset) => (
                  <div key={asset.id} className="group relative overflow-hidden rounded-lg border border-weave-line bg-weave-elev">
                    <div className="relative aspect-video w-full overflow-hidden bg-black">
                      {asset.thumbnailUrl ? (
                        <img src={asset.thumbnailUrl} alt={asset.fileName} className="h-full w-full object-cover transition-transform duration-300 group-hover:scale-105" />
                      ) : (
                        <div className="flex h-full items-center justify-center text-weave-txt3"><Music size={18} /></div>
                      )}
                      <span className="absolute bottom-1 right-1 rounded bg-black/75 px-1 font-mono text-[9.5px] text-white">
                        {asset.duration ? `${asset.duration.toFixed(0)}s` : '素材'}
                      </span>
                      <button
                        type="button"
                        onClick={() => addAssetToTimeline(asset.id)}
                        title={t('editor.addToTrack')}
                        className="absolute bottom-1 left-1 flex h-5 w-5 items-center justify-center rounded bg-weave-teal text-[#052523] opacity-0 transition-opacity group-hover:opacity-100 cursor-pointer"
                      >
                        <Plus size={13} />
                      </button>
                    </div>
                    <div className="truncate px-1.5 py-1 text-[10.5px] text-weave-txt2" title={asset.fileName}>
                      {asset.fileName}
                    </div>
                  </div>
                ))}
              </div>

              <div className="rounded-xl border border-weave-ai/25 bg-gradient-to-br from-weave-ai/12 to-transparent p-2.5">
                <div className="flex items-center gap-1.5 text-[11.5px] font-semibold text-[#D7D0FF]">
                  <WandSparkles size={13} className="text-weave-ai" />
                  {t('editor.aiUnderstand')}
                </div>
                <p className="mt-1 text-[11px] leading-relaxed text-weave-txt2">{t('editor.aiUnderstandDesc')}</p>
              </div>
            </div>

            <div className="border-t border-weave-line p-3">
              <input
                ref={fileInputRef}
                type="file"
                multiple
                accept="video/*,image/*,audio/*"
                className="hidden"
                onChange={(e) => handleFiles(e.target.files)}
              />
              <Button variant="outline" className="w-full" onClick={() => fileInputRef.current?.click()}>
                <Upload size={13} />
                {t('editor.import')}
              </Button>
              {isRealApiMode() && /^\d+$/.test(currentProjectId) && (
                <>
                  <input
                    ref={openFilmInputRef}
                    type="file"
                    accept=".zip,.html,.htm"
                    className="hidden"
                    data-testid="openfilm-file-input"
                    onChange={(e) => handleOpenFilmFile(e.target.files)}
                  />
                  <Button
                    variant="outline"
                    className="mt-2 w-full"
                    disabled={importingOpenFilm}
                    onClick={() => openFilmInputRef.current?.click()}
                    data-testid="openfilm-import-btn"
                  >
                    <FileArchive size={13} />
                    {importingOpenFilm ? t('editor.openFilm.importing') : t('editor.openFilm.import')}
                  </Button>
                </>
              )}
            </div>
          </>
        )}

        {activeTool === 'audio' && (
          <div className="weave-scroll flex-1 space-y-3 overflow-y-auto p-3">
            <div className="flex items-center justify-between">
              <h3 className="text-[13px] font-semibold">{t('editor.audioPanelTitle')}</h3>
              <Button size="sm" variant="outline" onClick={() => audioInputRef.current?.click()} data-testid="import-audio-btn">
                <Upload size={12} /> {t('editor.importAudio')}
              </Button>
            </div>
            <input
              ref={audioInputRef}
              type="file"
              multiple
              accept="audio/*"
              className="hidden"
              onChange={(e) => handleFiles(e.target.files)}
            />
            <p className="text-[11px] text-weave-txt3">{t('editor.audioPanelDesc')}</p>
            {audioAssets.map((m, idx) => {
              const isBuiltin = m.id === 'bgm-1' || m.id === 'bgm-2';
              const label = m.id === 'bgm-1' ? t('editor.bgm1') : m.id === 'bgm-2' ? t('editor.bgm2') : m.fileName;
              const color = idx % 2 === 0 ? 'bg-weave-teal' : 'bg-weave-ai';
              return (
                <div key={m.id} className="rounded-xl border border-weave-line bg-weave-elev p-3" data-testid={`audio-card-${m.id}`}>
                  <div className="flex items-center justify-between gap-2 text-xs font-medium text-weave-txt">
                    <span className="truncate" title={label}>{label}</span>
                    <div className="flex shrink-0 items-center gap-1.5">
                      {!isBuiltin && (
                        <Button size="sm" variant="outline" onClick={() => { addAssetToTimeline(m.id); flash(t('editor.audioAdded')); }}>
                          <Plus size={12} /> {t('editor.addToTrack')}
                        </Button>
                      )}
                      <Button size="sm" variant={idx === 0 ? 'default' : 'outline'} onClick={() => changeMusic(m.id)}>{t('editor.applyMusic')}</Button>
                    </div>
                  </div>
                  {m.playbackUrl && (
                    <audio controls preload="metadata" src={m.playbackUrl} className="mt-2 h-7 w-full" data-testid={`audio-player-${m.id}`} />
                  )}
                  <div className="mt-2.5 flex h-8 items-end gap-[2px]">
                    {Array.from({ length: 36 }).map((_, i) => (
                      <span key={i} className={cn('w-1.5 rounded-t opacity-70', color)} style={{ height: `${20 + ((i * 37 + idx * 19) % 75)}%` }} />
                    ))}
                  </div>
                </div>
              );
            })}
          </div>
        )}

        {activeTool === 'text' && (
          <div className="space-y-3 overflow-y-auto p-3 weave-scroll">
            <h3 className="text-[13px] font-semibold">{t('editor.textPanelTitle')}</h3>
            <label className="block text-[11px] text-weave-txt3">{t('editor.textInputLabel')}</label>
            <Input value={captionText} onChange={(e) => setCaptionText(e.target.value)} />
            <div className="grid grid-cols-1 gap-2">
              {[
                { label: t('editor.presetBold'), cls: 'bg-black text-white font-bold' },
                { label: t('editor.presetTeal'), cls: 'bg-[#123330] text-weave-teal font-semibold' },
                { label: t('editor.presetMovie'), cls: 'bg-[#1D1B2B] text-[#D7D0FF] tracking-widest' },
              ].map((p) => (
                <div key={p.label} className={cn('rounded-lg border border-weave-line py-4 text-center text-sm', p.cls)}>
                  {captionText || p.label}
                  <div className="mt-1 text-[10px] opacity-60">{p.label}</div>
                </div>
              ))}
            </div>
            <Button variant="default" className="w-full" onClick={() => { addCaptionAtPlayhead(captionText || 'WeaveClip'); flash(t('editor.fxApplied')); }}>
              <Plus size={13} />{t('editor.addText')}
            </Button>
          </div>
        )}

        {activeTool === 'sticker' && (
          <div className="space-y-3 overflow-y-auto p-3 weave-scroll">
            <h3 className="text-[13px] font-semibold">{t('editor.stickerPanelTitle')}</h3>
            <div className="grid grid-cols-2 gap-2">
              {[
                { icon: '✈️', text: 'TOKYO VLOG' },
                { icon: '🍜', text: '深夜食堂' },
                { icon: '📷', text: 'REC ● 25FPS' },
                { icon: '✨', text: 'BEST MOMENT' },
              ].map((s) => (
                <button
                  key={s.text}
                  type="button"
                  onClick={() => { addCaptionAtPlayhead(`${s.icon} ${s.text}`); flash(t('editor.stickerAdd')); }}
                  className="flex flex-col items-center gap-1.5 rounded-xl border border-weave-line bg-weave-elev p-3 hover:border-weave-teal/50 cursor-pointer"
                >
                  <span className="text-2xl">{s.icon}</span>
                  <span className="rounded px-1.5 py-0.5 text-[10px] font-semibold" style={{ backgroundColor: `${brandColor}22`, color: brandColor }}>{s.text}</span>
                </button>
              ))}
            </div>
          </div>
        )}

        {(activeTool === 'effects' || activeTool === 'filter' || activeTool === 'adjust') && (
          <div className="space-y-3 overflow-y-auto p-3 weave-scroll">
            <h3 className="text-[13px] font-semibold">
              {activeTool === 'effects' ? t('editor.effectsPanelTitle') : activeTool === 'filter' ? t('editor.filterPanelTitle') : t('editor.adjustPanelTitle')}
            </h3>
            <div className="grid grid-cols-2 gap-2">
              {[
                { label: t('editor.filter1'), img: 'tokyo-street.jpg', b: 0, c: 0 },
                { label: t('editor.filter2'), img: 'fuji.jpg', b: 8, c: 14 },
                { label: t('editor.filter3'), img: 'tokyo-night.jpg', b: 12, c: 26 },
                { label: t('editor.filter4'), img: 'cafe.jpg', b: 16, c: -8 },
              ].map((f) => (
                <button
                  key={f.label}
                  type="button"
                  onClick={() => { updateSelectedClip({ brightness: f.b, contrast: f.c }, '应用滤镜'); flash(t('editor.filterApplied')); }}
                  className="overflow-hidden rounded-lg border border-weave-line bg-weave-elev text-left hover:border-weave-teal/60 cursor-pointer"
                >
                  <img src={`/samples/${f.img}`} alt={f.label} className="aspect-video w-full object-cover" />
                  <div className="px-2 py-1.5 text-[11px] text-weave-txt2">{f.label}</div>
                </button>
              ))}
            </div>
            {activeTool === 'effects' && (
              <div>
                <div className="mb-2 text-xs font-medium text-weave-txt2">{t('editor.fxTitle')}</div>
                <div className="grid grid-cols-3 gap-2">
                  {[
                    { value: 'vivid', label: t('editor.fxVivid') },
                    { value: 'mono', label: t('editor.fxMono') },
                    { value: 'vintage', label: t('editor.fxVintage') },
                  ].map((fx) => (
                    <button
                      key={fx.value}
                      type="button"
                      onClick={() => {
                        const next = selectedClipForParams?.effectType === fx.value ? 'none' : fx.value;
                        updateSelectedClip({ effectType: next }, t('editor.fxLabel'));
                        flash(t('editor.fxApplied'));
                      }}
                      className={cn(
                        'rounded-lg border py-2 text-xs cursor-pointer',
                        selectedClipForParams?.effectType === fx.value
                          ? 'border-weave-teal bg-weave-teal/5 text-weave-teal'
                          : 'border-weave-line bg-weave-elev hover:border-weave-teal/50'
                      )}
                    >
                      {fx.label}
                    </button>
                  ))}
                </div>
              </div>
            )}
            <div className="flex items-center justify-between rounded-lg border border-weave-line bg-weave-elev px-3 py-2.5 text-xs">
              <span>{t('editor.inspector.denoise')}</span>
              <Switch
                checked={Boolean(selectedClipForParams?.params?.denoise)}
                onCheckedChange={(checked) => {
                  if (!selectedClipForParams) return;
                  updateSelectedClip({ params: { ...selectedClipForParams.params, denoise: checked } }, t('editor.inspector.denoise'));
                }}
                aria-label={t('editor.inspector.denoise')}
              />
            </div>
          </div>
        )}

        {activeTool === 'transition' && (
          <div className="space-y-3 overflow-y-auto p-3 weave-scroll">
            <h3 className="text-[13px] font-semibold">{t('editor.transPanelTitle')}</h3>
            <p className="text-xs leading-relaxed text-weave-txt3">{t('editor.transDesc')}</p>
            {[
              { value: 'fade', label: t('editor.transFade') },
              { value: 'fadewhite', label: t('editor.transWhite') },
              { value: 'circleopen', label: t('editor.transZoom') },
              { value: '', label: t('editor.transCut') },
            ].map((preset) => (
              <button
                key={preset.label}
                type="button"
                onClick={() => {
                  const targetId = selectedClipId || tracks.flatMap((t) => t.clips).find((c) => playhead >= c.start && playhead < c.start + c.duration)?.id;
                  if (!targetId) return;
                  if (targetId !== selectedClipId) selectClip(targetId);
                  updateSelectedClip({ transition: preset.value }, `转场：${preset.label}`);
                  flash(t('editor.transApplied'));
                }}
                className="flex w-full items-center justify-between rounded-lg border border-weave-line bg-weave-elev px-3 py-2.5 text-xs text-weave-txt hover:border-weave-teal/50 cursor-pointer"
              >
                <span>{preset.label}</span>
                <Play size={12} className="text-weave-teal" />
              </button>
            ))}
          </div>
        )}

        {activeTool === 'ai' && (
          <div className="space-y-3 overflow-y-auto p-3 weave-scroll">
            <h3 className="text-[13px] font-semibold text-[#D7D0FF]">{t('editor.aiPanelTitle')}</h3>
            {[
              { label: t('editor.aiAction1'), prompt: t('editor.proposal.chip1') },
              { label: t('editor.aiAction2'), prompt: t('editor.proposal.chip3') },
              { label: t('editor.aiAction3'), prompt: t('editor.proposal.chip2') },
            ].map((item) => (
              <button
                key={item.label}
                type="button"
                onClick={() => sendPromptToAi(item.prompt)}
                className="flex w-full items-center gap-2 rounded-xl border border-weave-ai/30 bg-weave-ai/10 px-3 py-2.5 text-left text-xs text-[#D7D0FF] hover:bg-weave-ai/20 cursor-pointer"
              >
                <Wand2 size={14} className="text-weave-ai" />
                <span>{item.label}</span>
              </button>
            ))}
            <AssetInsightSection projectId={currentProjectId} />
          </div>
        )}
      </div>
    </div>
  );
}
