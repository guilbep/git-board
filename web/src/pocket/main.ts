// Pocket (docs/guide/pocket.md): a page of files alone.
import { createApp, watch } from 'vue';
import '@/design/fonts.css';
import '@/design/tokens.css';
import '@/design/components.css';
import './pocket.css';
import '@/design/looks';
import PocketApp from './PocketApp.vue';
import { again } from './notices.ts';
import { refresh, start, updated } from './state.ts';

createApp(PocketApp).mount('#app');
void start();
// the phone's own bar has the colour of the page's top
const bar = document.querySelector('meta[name=theme-color]')!;
const tint = () => bar.setAttribute('content', getComputedStyle(document.body).backgroundColor);
tint();
new MutationObserver(tint).observe(document.documentElement, { attributeFilter: ['data-theme'] });
watch(updated, () => void again());
// a notification was pressed while the page is open: its issue may be new
navigator.serviceWorker?.addEventListener('message', (e: MessageEvent<{ go?: string }>) => {
  if (!e.data.go) return;
  location.hash = new URL(e.data.go).hash;
  void refresh();
});
if (import.meta.env.PROD && 'serviceWorker' in navigator) navigator.serviceWorker.register('sw.js').catch(() => {});
