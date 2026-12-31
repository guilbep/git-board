// Pocket (docs/guide/pocket.md): a page of files alone.
import './policy.ts'; // before anything is asked
import { createApp, watch } from 'vue';
import '@/design/fonts.css';
import '@/design/tokens.css';
import '@/design/components.css';
import './pocket.css';
import '@/design/looks';
import PocketApp from './PocketApp.vue';
import { again } from './notices.ts';
import { ready, refresh, start, updated, waits } from './state.ts';

createApp(PocketApp).mount('#app');
void start();
// the phone's own bar has the colour of the page's top
const bar = document.querySelector('meta[name=theme-color]')!;
const tint = () => bar.setAttribute('content', getComputedStyle(document.body).backgroundColor);
tint();
new MutationObserver(tint).observe(document.documentElement, { attributeFilter: ['data-theme'] });
watch(updated, () => void again());
// how much waits, on the icon of the home screen: iOS shows it where notifications are allowed
watch([ready, () => waits.value.length], ([yes, n]) => yes && void navigator.setAppBadge?.(n).catch(() => {}));
// a notification was pressed while the page is open: its issue may be new
navigator.serviceWorker?.addEventListener('message', (e: MessageEvent<{ go?: string }>) => {
  if (!e.data.go) return;
  location.hash = new URL(e.data.go).hash;
  void refresh();
});
if (import.meta.env.PROD && 'serviceWorker' in navigator) {
  // an app on the home screen stays open for days. It looks for a new version
  // each time you come back, and takes it on the next time you do: never while
  // you look, and what you write is kept (draft.ts)
  let had = !!navigator.serviceWorker.controller;
  let newer = false;
  navigator.serviceWorker.addEventListener('controllerchange', () => {
    newer = had; // the first one ever is this version's own
    had = true;
  });
  void navigator.serviceWorker.register('sw.js').then((r) => document.addEventListener('visibilitychange', () => {
    if (document.hidden) return;
    if (newer && !document.querySelector('dialog[open]')) location.reload();
    else void r.update().catch(() => {});
  })).catch(() => {});
}
