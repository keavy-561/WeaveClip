import { useEffect } from 'react';

/**
 * 官网 / 登录页使用独立的浅色主题与 16px 基准字号，
 * 编辑器等应用内页面仍保持 13px 暗色主题；离开页面时自动还原。
 */
export function useLightPageTheme(title?: string, options: { smoothScroll?: boolean } = {}) {
  const { smoothScroll = false } = options;
  useEffect(() => {
    const html = document.documentElement;
    const prev = {
      fontSize: html.style.fontSize,
      background: html.style.background,
      bodyBg: document.body.style.background,
      scrollBehavior: html.style.scrollBehavior,
      title: document.title,
    };
    html.style.fontSize = '16px';
    html.style.background = '#ffffff';
    document.body.style.background = '#ffffff';
    if (smoothScroll) html.style.scrollBehavior = 'smooth';
    if (title) document.title = title;
    return () => {
      html.style.fontSize = prev.fontSize;
      html.style.background = prev.background;
      html.style.scrollBehavior = prev.scrollBehavior;
      document.body.style.background = prev.bodyBg;
      document.title = prev.title;
    };
  }, [title, smoothScroll]);
}