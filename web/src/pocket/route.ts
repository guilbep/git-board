// The address says the page: #/, #/r/<repository>, #/i/<repository>/12,
// #/new/<repository>, #/waiting, #/settings. The repository is one part, its
// slashes written %2F: GitLab's have any number of them.
import { ref } from 'vue';
import type { Issue } from './types.ts';

const parse = () => location.hash.replace(/^#\/?/, '').split('/').map(decodeURIComponent);
export const route = ref(parse());
addEventListener('hashchange', () => {
  route.value = parse();
  scrollTo(0, 0);
});
export const go = (to: string) => void (location.hash = to);
export const hrefOf = (i: Pick<Issue, 'repo' | 'number'>) => `#/i/${encodeURIComponent(i.repo)}/${i.number}`;
export const hrefTo = (page: 'r' | 'new', repo: string) => `#/${page}/${encodeURIComponent(repo)}`;
