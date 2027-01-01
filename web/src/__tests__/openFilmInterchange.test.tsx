import { describe, it, expect, vi, afterEach } from 'vitest';
import { screen, fireEvent, waitFor } from '@testing-library/react';
import { render } from '@/utils/test-utils';
import { interchangeService } from '@/services/interchangeService';
import { timelineService } from '@/services/timelineService';
import * as realWorkflow from '@/services/realWorkflow';
import { useEditorStore } from '@/stores/editorStore';
import { LeftLibrary } from '@/components/editor/LeftLibrary';
import { ExportDrawer } from '@/components/editor/ExportDrawer';
import api from '@/services/api';

describe('OpenFilm interchange (WO16)', () => {
  afterEach(() => {
    vi.unstubAllEnvs();
    vi.restoreAllMocks();
    localStorage.clear();
  });

  it('importOpenFilm posts the raw file as a zip to the project import endpoint', async () => {
    const post = vi.spyOn(api, 'post').mockResolvedValue({
      data: { import: { version: 3, importedClips: 5, assets: [], warnings: ['x is not a project asset'] } },
    } as never);
    const file = new File(['PK\u0003\u0004zip'], 'film.zip', { type: 'application/zip' });
    const result = await interchangeService.importOpenFilm('12', file);
    expect(result.version).toBe(3);
    expect(result.warnings).toEqual(['x is not a project asset']);
    expect(post).toHaveBeenCalledWith(
      '/projects/12/interchange/openfilm/import',
      file,
      { headers: { 'Content-Type': 'application/zip' } },
    );
  });

  it('exportOpenFilm reads the warnings count from the response header', async () => {
    vi.spyOn(api, 'post').mockResolvedValue({
      data: new Blob(['PK'], { type: 'application/zip' }),
      headers: { 'x-weaveclip-warnings': '2' },
    } as never);
    const out = await interchangeService.exportOpenFilm('12');
    expect(out.warnings).toBe(2);
    expect(out.blob.size).toBeGreaterThan(0);
  });

  it('LeftLibrary offers OpenFilm import in real mode, reloads the project and reports conversion notes', async () => {
    vi.stubEnv('VITE_API_MODE', 'real');
    useEditorStore.getState().resetDemo();
    useEditorStore.setState({ projectId: '77', activeLeftTool: 'media' });
    const importSpy = vi.spyOn(interchangeService, 'importOpenFilm').mockResolvedValue({
      version: 4, importedClips: 6, assets: [], warnings: ['a', 'b'],
    });
    const loadSpy = vi.spyOn(realWorkflow, 'loadEditorProject').mockResolvedValue({ project: {} as never, version: 4 });

    render(<LeftLibrary />);
    const input = screen.getByTestId('openfilm-file-input') as HTMLInputElement;
    fireEvent.change(input, { target: { files: [new File(['PK'], 'film.zip')] } });
    await waitFor(() => expect(importSpy).toHaveBeenCalledWith('77', expect.any(File)));
    await waitFor(() => expect(loadSpy).toHaveBeenCalledWith('77'));
    await waitFor(() => expect(screen.getByTestId('openfilm-import-btn').textContent).toContain('导入 OpenFilm'));
    expect(screen.getByText(/2 项未能完整转换/)).toBeTruthy();
  });

  it('LeftLibrary hides OpenFilm import outside real API mode', () => {
    vi.stubEnv('VITE_API_MODE', 'mock');
    useEditorStore.getState().resetDemo();
    useEditorStore.setState({ projectId: '77', activeLeftTool: 'media' });
    render(<LeftLibrary />);
    expect(screen.queryByTestId('openfilm-import-btn')).toBeNull();
  });

  it('ExportDrawer saves the latest timeline, exports the OpenFilm zip and downloads it', async () => {
    vi.stubEnv('VITE_API_MODE', 'real');
    const order: string[] = [];
    vi.spyOn(timelineService, 'save').mockImplementation(async () => {
      order.push('save');
      return { version: 9 } as never;
    });
    vi.spyOn(interchangeService, 'exportOpenFilm').mockImplementation(async () => {
      order.push('export');
      return { blob: new Blob(['PK'], { type: 'application/zip' }), warnings: 1 };
    });
    URL.createObjectURL = vi.fn(() => 'blob:openfilm');
    URL.revokeObjectURL = vi.fn();
    const clickSpy = vi.spyOn(HTMLAnchorElement.prototype, 'click').mockImplementation(() => {});

    useEditorStore.getState().resetDemo();
    useEditorStore.getState().setExportOpen(true);
    render(<ExportDrawer projectId="66" />);
    fireEvent.click(screen.getByTestId('openfilm-export-btn'));
    await waitFor(() => expect(screen.getByTestId('openfilm-export-msg').textContent).toContain('README'));
    expect(order).toEqual(['save', 'export']);
    expect(clickSpy).toHaveBeenCalledTimes(1);
    useEditorStore.getState().setExportOpen(false);
  });
});
