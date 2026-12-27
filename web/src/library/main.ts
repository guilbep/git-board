// The Library: git board home's page (docs/guide/home.md). It has the new
// design alone (src/design), so it is a page of its own, without the CSS of
// the others.
import { createApp } from 'vue';
import '@/design/fonts.css';
import '@/design/tokens.css';
import '@/design/components.css';
import './library.css';
import '@/design/looks';
import LibraryPage from './LibraryPage.vue';

createApp(LibraryPage).mount('#app');
