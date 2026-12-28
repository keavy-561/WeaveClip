import type { Asset } from '@/types/asset';
import type { Project } from '@/types/project';
import type { VideoDSL } from '@/types/timeline';
import { projectService } from './projectService';
import { timelineService } from './timelineService';
import { assetService } from './assetService';
import { generateService } from './generateService';
import { backendToFront, createEmptyEditorDSL, frontToBackend, normalizeEditorLanes } from '@/utils/dslAdapter';
import { probeVideoThumbnail } from '@/utils/mediaImport';
import { useEditorStore } from '@/stores/editorStore';

const toRatio = (raw?: string): '16:9' | '9:16' | '1:1' =>
  raw === '9:16' || raw === '1:1' || raw === '16:9' ? raw : '16:9';

/**
 * 真实模式：按路由 projectId 从后端加载项目元信息、最新时间线版本与项目素材，并写入编辑器 store。
 * 若项目尚无时间线（404），使用按项目画幅/时长生成的空白时间线骨架，绝不套用 Mock 示例片段。
 */
export async function loadEditorProject(projectId: string): Promise<{ project: Project; version: number }> {
  const [project, timeline, assets] = await Promise.all([
    projectService.get(projectId),
    timelineService.get(projectId),
    assetService.list(projectId).catch(() => [] as Asset[]),
  ]);
  const aspectRatio = toRatio(project.aspectRatio);
  const rawDsl = timeline?.timelineJson ? backendToFront(timeline.timelineJson as Parameters<typeof backendToFront>[0]) : createEmptyEditorDSL(project.duration || 30, aspectRatio);
  const dsl = normalizeEditorLanes(rawDsl, project.duration || undefined);
  const size = aspectRatio === '16:9' ? { width: 1920, height: 1080 } : aspectRatio === '9:16' ? { width: 1080, height: 1920 } : { width: 1080, height: 1080 };
  dsl.width = size.width;
  dsl.height = size.height;

  useEditorStore.getState().hydrateProject({
    projectId: String(project.id ?? projectId),
    title: project.name,
    dsl,
    assets,
    aspectRatio,
  });
  return { project, version: useEditorStore.getState().version };
}

/** 真实模式：把当前编辑器 DSL 保存为项目的新时间线版本 */
export async function saveEditorTimeline(projectId: string, dsl: VideoDSL, label = 'Editor save'): Promise<number> {
  const saved = await timelineService.save(projectId, frontToBackend(dsl), label);
  return saved?.version ?? 0;
}

/** 真实模式：预签名直传文件 → 确认入库，返回后端确认的素材列表 */
export async function uploadProjectFiles(projectId: string, files: File[]): Promise<Asset[]> {
  const result: Asset[] = [];
  for (const file of files) {
    const type: Asset['type'] = file.type.startsWith('audio') ? 'audio' : file.type.startsWith('image') ? 'image' : 'video';
    const presigned = await assetService.presign(projectId, { type, fileName: file.name, fileSize: file.size });
    await assetService.uploadToPresigned(presigned.uploadUrl, file, file.type || 'application/octet-stream');
    const confirmed = await assetService.confirm(projectId, presigned.assetId);

    // 附加本地即时预览 URL（后端转码/封面就绪前也能立刻看到素材）
    let localThumb: string | null = confirmed.thumbnailUrl || null;
    let localDuration = confirmed.duration;
    if (type === 'video') {
      const meta = await probeVideoThumbnail(file).catch(() => null);
      if (meta?.thumbnailUrl) localThumb = meta.thumbnailUrl;
      if (meta?.duration) localDuration = meta.duration;
    } else if (type === 'image') {
      localThumb = URL.createObjectURL(file);
    }
    result.push({
      ...confirmed,
      thumbnailUrl: localThumb,
      duration: localDuration,
      playbackUrl: URL.createObjectURL(file),
    });
  }
  return result;
}

/**
 * 真实模式创作流程：创建项目 → 上传用户选择的素材 → （有素材时）触发 AI 生成。
 * 返回真实 projectId 供跳转 `/editor/:projectId` 加载；生成失败不阻塞进入编辑器（仅给出提示）。
 */
export async function createProjectFromBrief(opts: {
  prompt: string;
  styleLabel: string;
  ratio: '16:9' | '9:16' | '1:1';
  durationSec: number;
  autoCaption?: boolean;
  autoMusic?: boolean;
  files: File[];
}): Promise<{ projectId: string; warning: string | null }> {
  const cleanPrompt = opts.prompt.trim() || '未命名视频创作';
  const project = await projectService.create({
    name: cleanPrompt.slice(0, 30),
    duration: opts.durationSec,
    aspectRatio: opts.ratio,
    style: opts.styleLabel,
  });
  const projectId = String(project.id);

  let uploadedCount = 0;
  if (opts.files.length > 0) {
    const uploaded = await uploadProjectFiles(projectId, opts.files);
    uploadedCount = uploaded.length;
    if (uploaded.length > 0) {
      useEditorStore.getState().addLocalAssets(uploaded);
    }
  }

  let warning: string | null = null;
  if (uploadedCount > 0) {
    try {
      const res = await generateService.start(projectId, {
        prompt: cleanPrompt,
        aspectRatio: opts.ratio,
        durationSec: opts.durationSec,
        autoCaption: opts.autoCaption ?? true,
        autoMusic: opts.autoMusic ?? true,
      });
      try {
        sessionStorage.setItem(`weaveclip-gen-${projectId}`, JSON.stringify({ generationId: String(res.generationId), startedAt: Date.now() }));
      } catch { /* ignore */ }
    } catch (err) {
      warning = err instanceof Error ? err.message : 'AI generation could not be started automatically.';
    }
  }

  return { projectId, warning };
}
