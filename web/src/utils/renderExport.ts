/**
 * 根据导出清晰度档位与当前时间线画布宽高计算后端要求的像素尺寸字符串（"WxH"）。
 * 输出取偶数以兼容 H.264 yuv420p；横屏长边取宽，竖屏/方形按比例缩放。
 */
export function resolveExportDimensions(resolutionLabel: string, canvasWidth: number, canvasHeight: number): string {
  const ratio = canvasWidth > 0 && canvasHeight > 0 ? canvasWidth / canvasHeight : 16 / 9;
  let w: number;
  let h: number;
  const shortSide = resolutionLabel === '2160p' ? 2160 : resolutionLabel === '720p' ? 720 : 1080;
  if (ratio >= 1) {
    h = shortSide;
    w = shortSide * ratio;
  } else {
    w = shortSide;
    h = shortSide / ratio;
  }
  let wi = Math.round(w);
  let hi = Math.round(h);
  if (wi % 2 !== 0) wi += 1;
  if (hi % 2 !== 0) hi += 1;
  return `${wi}x${hi}`;
}
