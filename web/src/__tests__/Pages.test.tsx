import { beforeEach, afterEach, describe, it, expect } from 'vitest';
import { act, fireEvent, screen, within } from '@testing-library/react';
import { render } from '@/utils/test-utils';
import { EditorPage } from '@/pages/Editor';
import { HomePage } from '@/pages/Home';
import { useEditorStore } from '@/stores/editorStore';
import i18n from '@/locales/i18n';

describe('EditorPage', () => {
  beforeEach(async () => {
    await i18n.changeLanguage('zh');
    useEditorStore.getState().resetDemo();
  });

  afterEach(async () => {
    await i18n.changeLanguage('zh');
  });

  it('renders five-zone workspace and supports tool switching, caption insertion, export drawer and timeline ops', () => {
    render(<EditorPage />);
    expect(screen.getByTestId('editor-page')).toBeTruthy();
    expect(screen.getByTestId('weave-assistant-panel')).toBeTruthy();
    expect(screen.getByTestId('timeline-panel')).toBeTruthy();
    expect(screen.getByTestId('inspector-panel')).toBeTruthy();
    expect(screen.getByTestId('preview-stage')).toBeTruthy();

    // Switch left panel to text and insert a caption at playhead
    fireEvent.click(screen.getByTestId('tool-text'));
    const beforeCapCount = useEditorStore.getState().dsl.tracks.find((t) => t.type === 'caption')!.clips.length;
    fireEvent.click(screen.getByText('在播放头添加字幕'));
    expect(useEditorStore.getState().dsl.tracks.find((t) => t.type === 'caption')!.clips.length).toBe(beforeCapCount + 1);

    // Open export drawer from top bar and start export
    fireEvent.click(screen.getByTestId('open-export'));
    expect(screen.getByTestId('export-drawer')).toBeTruthy();
    fireEvent.click(screen.getByText('开始导出'));
    expect(screen.getAllByText(/正在渲染导出/).length).toBeGreaterThan(0);
    fireEvent.click(screen.getByLabelText('关闭'));
    expect(screen.queryByTestId('export-drawer')).toBeNull();

    // Split at playhead inside clip-3 (default playhead 8.72 -> move inside clip-3)
    act(() => {
      useEditorStore.getState().selectClip('clip-3');
      useEditorStore.getState().setPlayhead(9.5);
    });
    const v1Count = useEditorStore.getState().dsl.tracks.find((t) => t.id === 'v1-main')!.clips.length;
    fireEvent.click(screen.getByTestId('tl-split'));
    expect(useEditorStore.getState().dsl.tracks.find((t) => t.id === 'v1-main')!.clips.length).toBe(v1Count + 1);

    // Top undo reverts split
    fireEvent.click(screen.getByTestId('top-undo'));
    expect(useEditorStore.getState().dsl.tracks.find((t) => t.id === 'v1-main')!.clips.length).toBe(v1Count);
  });
});

describe('HomePage', () => {
  beforeEach(async () => {
    await i18n.changeLanguage('zh');
  });

  it('renders drafts, filters AI-assisted drafts and searches by title', () => {
    render(<HomePage />);
    expect(screen.getByTestId('home-page')).toBeTruthy();
    expect(screen.getByTestId('draft-d1')).toBeTruthy();
    expect(screen.getByTestId('draft-d3')).toBeTruthy();

    fireEvent.click(screen.getByRole('button', { name: 'AI 参与' }));
    expect(screen.getByTestId('draft-d1')).toBeTruthy();
    expect(screen.queryByTestId('draft-d3')).toBeNull();

    fireEvent.click(screen.getByRole('button', { name: '全部' }));
    const search = screen.getByPlaceholderText('搜索草稿名称…');
    fireEvent.change(search, { target: { value: '拉面' } });
    expect(screen.getByTestId('draft-d5')).toBeTruthy();
    expect(screen.queryByTestId('draft-d1')).toBeNull();
    expect(within(screen.getByTestId('home-page')).getAllByText(/深夜食堂拉面特辑/).length).toBeGreaterThan(0);
  });
});
