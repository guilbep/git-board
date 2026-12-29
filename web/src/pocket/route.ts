// The address says the page: #/, #/r/owner/repo, #/i/owner/repo/12,
// #/new/owner/repo, #/waiting, #/settings.
import { ref } from 'vue';
import type { Issue } from './types.ts';

const parse = () => location.hash.replace(/^#\/?/, '').split('/').map(decodeURIComponent);
export const route = ref(parse());
addEventListener('hashchange', () => {
  route.value = parse();
  scrollTo(0, 0);
});
export const go = (to: string) => void (location.hash = to);
export const hrefOf = (i: Pick<Issue, 'repo' | 'number'>) => `#/i/${i.repo}/${i.number}`;
