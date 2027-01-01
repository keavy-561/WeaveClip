import { test } from 'node:test';
import assert from 'node:assert/strict';
import { parseArgs, parseProgressLine, buildRenderArgs } from '../render.mjs';

test('parseArgs reads --key value and flags', () => {
  assert.deepEqual(parseArgs(['--bundle', '/tmp/b', '--out', '/tmp/o.mp4', '--check']), {
    bundle: '/tmp/b', out: '/tmp/o.mp4', check: true,
  });
});

test('parseProgressLine understands OpenFilm frame reports', () => {
  assert.equal(parseProgressLine('  27/90 frames · about 5 s left'), 0.3);
  assert.equal(parseProgressLine('90/90 frames'), 1);
  assert.equal(parseProgressLine('rendering 90 frames with 1 browser…'), null);
  assert.equal(parseProgressLine('→ out.mp4'), null);
});

test('buildRenderArgs always renders headless without Studio', () => {
  const args = buildRenderArgs({ out: '/tmp/o.mp4', fps: 30, scale: 1, loudness: -14, workers: 2 });
  assert.deepEqual(args, ['film', 'render', 'film.html', '--out', '/tmp/o.mp4', '--no-studio', '--fps', '30', '--loudness', '-14', '--workers', '2']);
  const scaled = buildRenderArgs({ out: '/tmp/o.mp4', scale: 0.5 });
  assert.ok(scaled.includes('--scale') && scaled.includes('0.5'));
});
