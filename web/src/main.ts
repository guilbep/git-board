// The web app: Vue, its router, the app's CSS (the EPFL design system's
// tokens and the app's own: src/css/app.css).
import { createApp } from 'vue';
import '@/css/app.css';
import { getLooks, keepLook } from '@/api/looks';
import { share } from '@/design/looks';
import App from './App.vue';
import router from './router';

// git board home's server has one page of its own, under /home/
const home = location.pathname.startsWith('/home');
if (home) void import('./pages/HomePage.vue').then((p) => createApp(p.default).mount('#app'));
else {
  createApp(App).use(router).mount('#app');
  share(getLooks, keepLook, false); // loadMe tells it first
}

// the service worker (public/sw.js): the page and the last board without a
// network. A built page only, not under Vite's dev server. It registers
// once the page has loaded (a Library's boards keep nothing), so it takes nothing from the first draw.
if (!home && !location.pathname.startsWith('/r/') && import.meta.env.PROD && 'serviceWorker' in navigator) {
  addEventListener('load', () => navigator.serviceWorker.register('sw.js').catch(() => {}));
}
