// The page in front of a server's boards (docs/spec/forge.md, The hosted
// Library). It has the new design alone, as the Library of a computer.
import { createApp } from 'vue';
import '@/design/fonts.css';
import '@/design/tokens.css';
import '@/design/components.css';
import '@/library/library.css';
import '@/design/looks';
import HostedPage from './HostedPage.vue';

createApp(HostedPage).mount('#app');
