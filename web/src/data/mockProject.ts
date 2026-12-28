import type { Asset } from '@/types/asset';
import type { VideoDSL } from '@/types/timeline';

const makeAsset = (
  id: string,
  fileName: string,
  thumb: string | null,
  duration: number | null,
  type: Asset['type'] = 'video',
  tags: string[] = []
): Asset => ({
  id,
  projectId: 'demo-tokyo',
  type,
  storagePath: thumb ? `/samples/${thumb}` : '',
  fileName,
  fileSize: 28_000_000,
  duration,
  width: type === 'video' ? 3840 : type === 'image' ? 1920 : null,
  height: type === 'video' ? 2160 : type === 'image' ? 1080 : null,
  thumbnailUrl: thumb ? `/samples/${thumb}` : null,
  fps: 25,
  codec: type === 'video' ? 'H.264' : type === 'audio' ? 'AAC' : null,
  playbackUrl: null,
  transcript: null,
  metadata: { tags },
  analysis: null,
  createdAt: '2026-12-20T08:00:00Z',
} as Asset);

export const MOCK_ASSETS: Asset[] = [
  makeAsset('asset-1', 'tokyo_street.mp4', 'tokyo-street.jpg', 14, 'video', ['城市夜景', '街头']),
  makeAsset('asset-2', 'shibuya_cross.mp4', 'shibuya.jpg', 22, 'video', ['城市夜景', '街头']),
  makeAsset('asset-3', 'ramen_shop.mp4', 'ramen.jpg', 12, 'video', ['美食']),
  makeAsset('asset-4', 'fuji_sunset.mp4', 'fuji.jpg', 19, 'video', ['日落', '自然']),
  makeAsset('asset-5', 'tower_dusk.mp4', 'tower.jpg', 9, 'video', ['日落', '街头']),
  makeAsset('asset-6', 'sensoji_walk.mp4', 'night-alley.jpg', 26, 'video', ['夜景', '街头']),
  makeAsset('asset-7', 'tokyo_neon.mp4', 'tokyo-night.jpg', 18, 'video', ['城市夜景', '霓虹']),
  makeAsset('asset-8', 'camera_broll.mp4', 'camera.jpg', 11, 'video', ['数码']),
  makeAsset('bgm-1', 'Lo-fi Tokyo Beat · 96BPM', null, 45, 'audio'),
  makeAsset('bgm-2', 'City Pop Synth · 112BPM', null, 48, 'audio'),
];

export const getAssetThumb = (assets: Asset[], assetId?: string): string => {
  if (!assetId) return '/samples/tokyo-night.jpg';
  return assets.find((a) => a.id === assetId)?.thumbnailUrl || '/samples/tokyo-night.jpg';
};

export const getAssetName = (assets: Asset[], assetId?: string): string => {
  if (!assetId) return 'tokyo_night.mp4';
  return assets.find((a) => a.id === assetId)?.fileName || 'tokyo_night.mp4';
};

export function createDefaultDSL(): VideoDSL {
  const v1Spans: Array<[number, number, string]> = [
    [0, 4.2, 'asset-1'],
    [4.2, 8.0, 'asset-2'],
    [8.0, 12.6, 'asset-7'],
    [12.6, 16.4, 'asset-3'],
    [16.4, 20.4, 'asset-6'],
    [20.4, 24.4, 'asset-5'],
    [24.4, 29.6, 'asset-4'],
    [29.6, 45.0, 'asset-2'],
  ];
  return {
    version: '1.0',
    fps: 25,
    duration: 45,
    width: 1920,
    height: 1080,
    tracks: [
      {
        id: 't1-caption',
        type: 'caption',
        clips: [
          { id: 'cap-0', start: 0, duration: 3.5, text: '东京的雨夜' },
          { id: 'cap-1', start: 4.4, duration: 3.4, text: '在东京的街头' },
          { id: 'cap-2', start: 8.4, duration: 3.4, text: '偶遇一场雨' },
          { id: 'cap-3', start: 12.8, duration: 3.2, text: '一碗热拉面' },
          { id: 'cap-4', start: 24.6, duration: 3.5, text: '黄昏与富士山' },
        ],
      },
      {
        id: 'v2-pip',
        type: 'video',
        clips: [
          { id: 'pip-1', assetId: 'asset-8', start: 9.0, duration: 3.5, sourceStart: 0, params: { pip: true } },
          { id: 'pip-2', assetId: 'asset-3', start: 21.0, duration: 3.2, sourceStart: 0, params: { pip: true } },
        ],
      },
      {
        id: 'v1-main',
        type: 'video',
        clips: v1Spans.map(([start, end, assetId], idx) => ({
          id: `clip-${idx + 1}`,
          assetId,
          start,
          duration: Number((end - start).toFixed(2)),
          sourceStart: 0,
          speed: 1,
          volume: 1,
          brightness: 0,
          contrast: 0,
        })),
      },
      {
        id: 'a1-music',
        type: 'audio',
        clips: [
          { id: 'bgm-clip-1', assetId: 'bgm-1', start: 0, duration: 45, sourceStart: 0, volume: 0.75 },
        ],
      },
    ],
  };
}

export interface DraftCardItem {
  id: string;
  title: string;
  updatedLabel: string;
  resolution: string;
  duration: string;
  ratio: string;
  thumb: string;
  aiAssisted?: boolean;
  projectId: string;
}

export const MOCK_DRAFTS: DraftCardItem[] = [
  { id: 'd1', title: '东京旅行 Vlog · 草稿 03', updatedLabel: '2 分钟前', resolution: '1080P', duration: '00:45', ratio: '16:9', thumb: '/samples/tokyo-street.jpg', aiAssisted: true, projectId: 'demo-tokyo' },
  { id: 'd2', title: '上海探店口播精简版', updatedLabel: '1 小时前', resolution: '4K', duration: '01:12', ratio: '9:16', thumb: '/samples/cafe.jpg', aiAssisted: true, projectId: 'demo-cafe' },
  { id: 'd3', title: '降噪耳机开箱快剪', updatedLabel: '昨天', resolution: '4K', duration: '00:58', ratio: '16:9', thumb: '/samples/headphones.jpg', projectId: 'demo-headphones' },
  { id: 'd4', title: '雪山徒步电影感混剪', updatedLabel: '昨天', resolution: '4K', duration: '01:35', ratio: '16:9', thumb: '/samples/snow.jpg', aiAssisted: true, projectId: 'demo-snow' },
  { id: 'd5', title: '深夜食堂拉面特辑', updatedLabel: '3 天前', resolution: '1080P', duration: '00:38', ratio: '9:16', thumb: '/samples/ramen.jpg', projectId: 'demo-ramen' },
  { id: 'd6', title: '城市骑行第一视角', updatedLabel: '4 天前', resolution: '4K', duration: '02:10', ratio: '16:9', thumb: '/samples/bike.jpg', projectId: 'demo-bike' },
  { id: 'd7', title: '布偶猫的日常碎片', updatedLabel: '上周', resolution: '1080P', duration: '00:52', ratio: '1:1', thumb: '/samples/cat.jpg', aiAssisted: true, projectId: 'demo-cat' },
  { id: 'd8', title: '海边婚礼旅拍预告', updatedLabel: '上周', resolution: '4K', duration: '01:20', ratio: '16:9', thumb: '/samples/wedding.jpg', projectId: 'demo-wedding' },
];

export const MOCK_TEMPLATES = [
  { id: 'tp1', title: '爆款美食卡点模板', users: '12.4w', thumb: '/samples/food.jpg' },
  { id: 'tp2', title: '赛博都市夜景转场', users: '8.9w', thumb: '/samples/city.jpg' },
  { id: 'tp3', title: '数码开箱高级感片头', users: '5.2w', thumb: '/samples/camera.jpg' },
];
