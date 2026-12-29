// 把 web/dist 复制为 Tauri 资源 web-dist（Go sidecar 通过 STATIC_DIR 托管），并注入桌面端运行时配置。
// 桌面端前端以“真实 API + 同源”方式构建：API 走 http://127.0.0.1:<port>，由 Go 进程托管页面本身。
import fs from 'node:fs';
import path from 'node:path';

const here = path.dirname(new URL(import.meta.url).pathname);
const desktop = path.resolve(here, '..');
const webDist = path.resolve(desktop, '..', 'web', 'dist');
const out = path.resolve(desktop, 'src-tauri', 'resources', 'web-dist');
if (!fs.existsSync(path.join(webDist, 'index.html'))) {
  console.error('web/dist not found; run `pnpm -C web build` first');
  process.exit(1);
}
fs.rmSync(out, { recursive: true, force: true });
fs.mkdirSync(out, { recursive: true });
fs.cpSync(webDist, out, { recursive: true });
console.log('staged frontend ->', out);
