// Pocket (docs/guide/pocket.md): a page of files alone, on GitHub Pages.
import { createApp } from 'vue';
import '@/design/fonts.css';
import '@/design/tokens.css';
import '@/design/components.css';
import './pocket.css';
import '@/design/looks';
import PocketApp from './PocketApp.vue';
import { start } from './state.ts';

createApp(PocketApp).mount('#app');
void start();
if (import.meta.env.PROD && 'serviceWorker' in navigator) navigator.serviceWorker.register('sw.js').catch(() => {});
