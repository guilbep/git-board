import { nameInHome } from '../api/home.ts';

// an issue read in home itself: on the page before, until this one has it
export const issueHref = (n: { repository: string; id: string }) => `/home/old/#/issue/${encodeURIComponent(nameInHome(n))}`;
