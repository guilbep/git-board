import { nameInHome } from '../api/home.ts';

// an issue read in home itself
export const issueHref = (n: { repository: string; id: string }) => `#/issue/${encodeURIComponent(nameInHome(n))}`;
