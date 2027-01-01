#!/usr/bin/env node
// WeaveClip effects-mode render adapter (WO17).
//
// This file contains NO renderer logic. It drives the OpenFilm render pipeline
// (openfilm npm package, MIT — https://github.com/openfilm/openfilm) headlessly
// over an exported OpenFilm Protocol 0.1 bundle (film.html + assets/ + subtitles/),
// and translates its progress/report lines into JSON lines for the Go backend:
//
//   {type:"progress", progress:0..1}
//   {type:"note", text:"..."}
//   {type:"result", ok:true, out, seconds, frames, notes:[...]}
//   {type:"error",  ok:false, message, notes:[...]}
//
// Usage:
//   node render.mjs --check
//   node render.mjs --bundle <dir> --out <file.mp4> [--fps 30] [--scale 1]
//                   [--loudness -14] [--workers N] [--timeout 1800]
//
// Environment:
//   PLAYWRIGHT_BROWSERS_PATH  where Playwright keeps chromium-headless-shell
//                             (default: ~/.cache/ms-playwright)
//   PLAYWRIGHT_DOWNLOAD_HOST  optional mirror for the first-run browser download
//   OPENFILM_BIN              override the openfilm CLI entry (tests)

import { spawn, spawnSync } from 'node:child_process';
import { existsSync, mkdirSync, writeFileSync, readdirSync, readFileSync } from 'node:fs';
import { homedir } from 'node:os';
import { dirname, join, resolve } from 'node:path';
import { createRequire } from 'node:module';
import { fileURLToPath, pathToFileURL } from 'node:url';

const here = dirname(fileURLToPath(import.meta.url));
const require = createRequire(import.meta.url);

/** Parse `--key value` / `--flag` argv into a map. Exported for tests. */
export function parseArgs(argv) {
  const out = {};
  for (let i = 0; i < argv.length; i++) {
    const a = argv[i];
    if (!a.startsWith('--')) continue;
    const key = a.slice(2);
    const next = argv[i + 1];
    if (next === undefined || next.startsWith('--')) out[key] = true;
    else { out[key] = next; i++; }
  }
  return out;
}

/** OpenFilm's frame progress line: "  27/90 frames · about 5 s left". Exported for tests. */
export function parseProgressLine(line) {
  const m = /(\d+)\s*\/\s*(\d+)\s+frames/.exec(line);
  if (!m) return null;
  const done = Number(m[1]);
  const total = Number(m[2]);
  if (!total) return null;
  return Math.min(1, done / total);
}

/** Build the openfilm CLI arguments for one render. Exported for tests. */
export function buildRenderArgs(opts) {
  const args = ['film', 'render', 'film.html', '--out', opts.out, '--no-studio'];
  if (opts.fps) args.push('--fps', String(opts.fps));
  if (opts.scale && Number(opts.scale) !== 1) args.push('--scale', String(opts.scale));
  if (opts.loudness !== undefined && opts.loudness !== '') args.push('--loudness', String(opts.loudness));
  if (opts.workers) args.push('--workers', String(opts.workers));
  return args;
}

function emit(obj) {
  process.stdout.write(JSON.stringify(obj) + '\n');
}

function browsersPath() {
  return process.env.PLAYWRIGHT_BROWSERS_PATH || join(homedir(), '.cache', 'ms-playwright');
}

function headlessShellInstalled() {
  const root = browsersPath();
  if (!existsSync(root)) return false;
  // Match the exact build playwright-core expects (browsers.json), not just any shell:
  // a stale preinstalled build would pass a prefix check and fail at render time.
  try {
    const pwRoot = dirname(require.resolve('playwright-core/package.json'));
    const browsers = JSON.parse(readFileSync(join(pwRoot, 'browsers.json'), 'utf8'));
    const shell = browsers.browsers.find((b) => b.name === 'chromium-headless-shell');
    if (shell) return existsSync(join(root, `chromium_headless_shell-${shell.revision}`));
  } catch { /* fall back to prefix check */ }
  try {
    return readdirSync(root).some((name) => name.startsWith('chromium_headless_shell-'));
  } catch {
    return false;
  }
}

function openfilmBin() {
  if (process.env.OPENFILM_BIN) return process.env.OPENFILM_BIN;
  // Resolve the package root from its package.json (exports map allows this subpath).
  const pkg = require.resolve('openfilm/package.json');
  return join(dirname(pkg), 'bin', 'openfilm.mjs');
}

function hasBinary(name) {
  const r = spawnSync(name, ['-version'], { stdio: 'ignore' });
  return !r.error && r.status === 0;
}

function check() {
  const details = { node: process.version, browsersPath: browsersPath() };
  const [major, minor] = process.versions.node.split('.').map(Number);
  if (major < 22 || (major === 22 && minor < 2)) {
    return { ok: false, reason: `node >= 22.2 required (found ${process.versions.node})`, details };
  }
  let bin;
  try {
    bin = openfilmBin();
  } catch {
    return { ok: false, reason: 'openfilm package not installed; run npm ci in effects-renderer/', details };
  }
  if (!existsSync(bin)) return { ok: false, reason: `openfilm CLI missing at ${bin}`, details };
  details.openfilm = bin;
  if (!hasBinary('ffmpeg') || !hasBinary('ffprobe')) {
    return { ok: false, reason: 'ffmpeg/ffprobe not on PATH', details };
  }
  if (!headlessShellInstalled()) {
    return {
      ok: false,
      reason: 'chromium-headless-shell not installed; run: npx playwright-core install chromium-headless-shell (in effects-renderer/)',
      details,
    };
  }
  return { ok: true, details };
}

async function render(opts) {
  const bundle = resolve(String(opts.bundle ?? ''));
  const out = resolve(String(opts.out ?? ''));
  if (!opts.bundle || !opts.out) throw new Error('--bundle and --out are required');
  if (!existsSync(join(bundle, 'film.html'))) throw new Error(`film.html not found in ${bundle}`);
  // OpenFilm recognises a project by its .openfilm/id marker (project-folder.mjs).
  const marker = join(bundle, '.openfilm');
  mkdirSync(marker, { recursive: true });
  const idFile = join(marker, 'id');
  if (!existsSync(idFile)) writeFileSync(idFile, `weaveclip-${Date.now()}\n`);

  const bin = openfilmBin();
  const args = [bin, ...buildRenderArgs({ ...opts, out })];
  const env = { ...process.env };
  if (!env.PLAYWRIGHT_BROWSERS_PATH) env.PLAYWRIGHT_BROWSERS_PATH = browsersPath();
  const timeoutSec = Number(opts.timeout ?? 1800);
  const started = Date.now();
  const notes = [];
  const seen = new Set();
  const note = (text) => {
    const t = text.trim();
    if (!t || seen.has(t) || notes.length >= 60) return;
    seen.add(t);
    notes.push(t);
    emit({ type: 'note', text: t });
  };

  const child = spawn(process.execPath, args, { cwd: bundle, env, stdio: ['ignore', 'pipe', 'pipe'] });
  let stderrTail = [];
  let stdoutTail = [];
  let killed = false;
  const timer = setTimeout(() => {
    killed = true;
    child.kill('SIGKILL');
  }, timeoutSec * 1000);

  const onLine = (line, isErr) => {
    const tail = isErr ? stderrTail : stdoutTail;
    tail.push(line);
    if (tail.length > 40) tail.shift();
    const p = parseProgressLine(line);
    if (p !== null) {
      emit({ type: 'progress', progress: p });
      return;
    }
    // OpenFilm's own advisories (dissolve checks, retries, fallbacks) are surfaced, not swallowed.
    if (isErr && line.trim() && !/^\s*\d+\/\d+ frames/.test(line)) note(line);
  };
  const wire = (stream, isErr) => {
    let buf = '';
    stream.setEncoding('utf8');
    stream.on('data', (chunk) => {
      buf += chunk;
      let idx;
      while ((idx = buf.indexOf('\n')) >= 0) {
        onLine(buf.slice(0, idx), isErr);
        buf = buf.slice(idx + 1);
      }
    });
    stream.on('end', () => { if (buf) onLine(buf, isErr); });
  };
  wire(child.stderr, true);
  wire(child.stdout, false);

  const code = await new Promise((done) => {
    child.on('error', (e) => { note(String(e.message ?? e)); done(-1); });
    child.on('close', done);
  });
  clearTimeout(timer);
  const seconds = (Date.now() - started) / 1000;
  if (killed) {
    emit({ type: 'error', ok: false, message: `render timed out after ${timeoutSec}s`, notes });
    process.exitCode = 1;
    return;
  }
  if (code !== 0 || !existsSync(out)) {
    const tail = [...stderrTail, ...stdoutTail].slice(-12).join('\n');
    emit({ type: 'error', ok: false, message: `openfilm render exited ${code}${existsSync(out) ? '' : ' (no output file)'}:\n${tail}`, notes });
    process.exitCode = 1;
    return;
  }
  emit({ type: 'result', ok: true, out, seconds, notes });
}

// CLI entry only when executed directly (importing for tests must not run a render).
const isMain = process.argv[1] && import.meta.url === pathToFileURL(process.argv[1]).href;
const opts = isMain ? parseArgs(process.argv.slice(2)) : {};
if (!isMain) {
  // imported as a library: helpers only
} else if (opts.check) {
  emit(check());
} else if (opts.help || (!opts.bundle && !opts.out)) {
  console.error('usage: node render.mjs --check | --bundle <dir> --out <file> [--fps N] [--scale F] [--loudness L] [--workers N] [--timeout S]');
  process.exitCode = opts.help ? 0 : 2;
} else {
  render(opts).catch((e) => {
    emit({ type: 'error', ok: false, message: String(e.message ?? e), notes: [] });
    process.exitCode = 1;
  });
}
