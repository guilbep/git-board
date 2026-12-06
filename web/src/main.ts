// The web app: Vue, its router, the app's CSS (the EPFL design system's
// tokens and the app's own: src/css/app.css).
import { createApp } from 'vue';
import '@/css/app.css';
import App from './App.vue';
import router from './router';

createApp(App).use(router).mount('#app');

// the service worker (public/sw.js): the page and the last board without a
// network. A built page only, not under Vite's dev server. It registers
// once the page has loaded, so it takes nothing from the first draw.
if (import.meta.env.PROD && 'serviceWorker' in navigator) {
  addEventListener('load', () => navigator.serviceWorker.register('sw.js').catch(() => {}));
}
