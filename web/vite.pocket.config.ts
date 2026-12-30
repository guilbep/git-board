// Pocket's build (docs/guide/pocket.md): files alone, for GitHub Pages, in the
// docs site's app/ folder. It is not in the program. Every address is relative:
// it works under any path.
import { createHash } from 'node:crypto';
import { readFileSync } from 'node:fs';
import { fileURLToPath, URL } from 'node:url';
import vue from '@vitejs/plugin-vue';
import { defineConfig, type Plugin } from 'vite';

const at = (p: string) => fileURLToPath(new URL(p, import.meta.url));
const version = (process.env.GITHUB_SHA ?? process.env.WORKERS_CI_COMMIT_SHA ?? 'local').slice(0, 8);
const shared = ['look.js', 'git-board.svg', 'icons/favicon-32x32.png', 'icons/apple-touch-icon.png', 'icons/icon-192x192.png', 'icons/icon-512x512.png'];

// the files beside the code, and the worker with the list of them all
function files(): Plugin {
  return {
    name: 'pocket-files',
    apply: 'build',
    enforce: 'post',
    generateBundle(_, bundle) {
      for (const f of shared) this.emitFile({ type: 'asset', fileName: f, source: readFileSync(at(`./public/${f}`)) });
      this.emitFile({ type: 'asset', fileName: 'manifest.webmanifest', source: readFileSync(at('./pocket/manifest.webmanifest')) });
      // what a page can't say of itself. Cloudflare reads this file; GitHub Pages does not
      this.emitFile({ type: 'asset', fileName: '_headers', source: '/*\n  X-Frame-Options: DENY\n  X-Content-Type-Options: nosniff\n  Referrer-Policy: no-referrer\n' });
      const names = [...new Set([...Object.keys(bundle), ...shared, 'manifest.webmanifest'])].filter((f) => f !== 'index.html' && f !== '_headers').sort();
      const html = bundle['index.html'];
      const worker = readFileSync(at('./pocket/sw.js'), 'utf8');
      const sum = createHash('sha256').update(worker + names.join() + (html?.type === 'asset' ? html.source : '')).digest('hex').slice(0, 12);
      if (!worker.includes('const FILES = [];')) this.error('pocket/sw.js has no FILES');
      this.emitFile({ type: 'asset', fileName: 'sw.js', source: worker.replace('git-board-pocket-VERSION', `git-board-pocket-${sum}`).replace('const FILES = [];', `const FILES = ${JSON.stringify(['./', ...names])};`) });
    },
  };
}

export default defineConfig({
  root: at('./pocket'),
  base: './',
  publicDir: false,
  plugins: [vue({ features: { optionsAPI: false } }), files()],
  define: { __VERSION__: JSON.stringify(version), __LOGIN__: JSON.stringify(!!process.env.POCKET_LOGIN) },
  resolve: { alias: { '@': at('./src') } },
  build: { outDir: process.env.POCKET_OUT ?? at('../site/app'), emptyOutDir: true, target: 'baseline-widely-available', reportCompressedSize: false },
});
