// The logins the server knows bad (GET /api/sync's logins, 7226651): the
// header's pill, the Sync page's box, and when the page asks the server
// to look again. A good login and an unknown one say nothing.
import type { BadLogin } from './api/types.ts';

const kindName = (k: string): string => ({ github: 'GitHub', gitlab: 'GitLab' })[k] ?? k;

// the pill's words: one, for the first bad login
export function pillWords(logins: BadLogin[] | undefined): string {
  const l = logins?.[0];
  return l ? `${kindName(l.kind)}: log in` : '';
}

// what the Sync page says before a run: the first bad login among the
// forges it needs (every one when none are named)
export function blockingLogin(logins: BadLogin[] | undefined, forges?: string[]): BadLogin | null {
  return logins?.find((l) => !forges?.length || forges.includes(l.forge)) ?? null;
}

export function blockWords(l: BadLogin): string {
  return l.state === 'refused' ? `${kindName(l.kind)} refused your token` : `No token for ${kindName(l.kind)}`;
}

// a page asks the server to look again when the window gets the focus,
// a minute or more after it opened and after it last asked: a login made
// in a terminal shows, and a page open asks nothing more
export const recheckEvery = 60_000;
export function shouldRecheck(openedAt: number, lastAsked: number, now: number): boolean {
  return now - openedAt >= recheckEvery && now - lastAsked >= recheckEvery;
}
