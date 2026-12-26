// The home server's API (docs/rewrite/api.md, Home): the repositories of a
// folder, read on this computer, and the board of one opened.
import { get, send } from './http.ts';
import type { Forge, IssueEvent, Person } from './types.ts';

export interface HomeStep {
  number: number;
  of: number;
  name: string;
}

export interface HomeWaiting {
  repository: string; // its path in the folder
  id: string;
  address: string;
  title: string;
  step?: HomeStep;
  what: string;
  yours: boolean;
  since: string;
  new?: HomeNews | undefined; // what is new on one of yours
}

export interface HomeNews {
  repository: string;
  id: string;
  address: string;
  title: string;
  what: string;
  who: string[];
  at: string;
  events: string[]; // the ids of what is new
  waits: boolean; // it waits for you too: shown there
}

export interface HomeCheckout {
  repository: string;
  dir: string;
  branch?: string;
  id?: string;
  address?: string;
  title?: string;
  step?: HomeStep;
  agent?: string;
  commit?: { sha: string; subject: string; at: string };
  terminal: boolean;
}

export interface HomeRepository {
  path: string;
  state: 'reading' | 'read' | 'no-board' | 'not-read' | 'broken';
  reason?: string;
  open: number;
  yours: number;
  anyone: number;
}

export interface HomeRows {
  folder: string;
  waits: HomeWaiting[];
  news: HomeNews[];
  work: HomeCheckout[];
  repositories: HomeRepository[];
  left?: number; // not read yet
  cut?: string; // why the walk stopped before the end
  reading: boolean;
}

// Home answers the browser that it opened (surface/http/homedoor.go). The
// address it opened holds a code after its #, which works once: given back,
// it sets a cookie that no script reads, and answers a key, which this
// page's port alone can read. Every request sends both.
const KEY = 'gb.home.key';
const headers = () => ({ 'X-Git-Board-Home': localStorage.getItem(KEY) ?? '' });

// enter gives back the address's code, and takes it out of the address.
// false: the address has none.
export async function enter(): Promise<boolean> {
  const code = /^#\/code=(\w+)$/.exec(location.hash)?.[1];
  if (!code) return false;
  history.replaceState(null, '', '#/');
  const { key } = await send<{ key: string }>('POST', '/api/home/enter', { body: { code }, background: true });
  localStorage.setItem(KEY, key);
  return true;
}

export const getHome = (again = false) => get<HomeRows>('/api/home', { query: { again: again || undefined }, background: true, headers: headers() });

// opening may take some seconds: no act of this page waits for it
export const openBoard = (repository: string, issue = '') => send<{ url: string }>('POST', '/api/home/open', { body: { repository, issue }, background: true, headers: headers() });

export interface HomeHit {
  repository: string;
  id: string;
  address: string; // a full one, else what a person calls it
  title: string;
  status: 'open' | 'closed';
  updated: string;
}

export interface HomeResults {
  issues: HomeHit[];
  total: number;
  missing: HomeRepository[]; // not searched, with the reason
  no_board?: number;
  left?: number; // not read yet: asked again
}

// what the person has read: the ids of the events they saw. It is kept on this
// computer, beside their settings
export const markRead = (issues: { repository: string; id: string; events: string[] }[]) => send<object>('POST', '/api/home/read', { body: { issues }, background: true, headers: headers() });

// one filter over every board, 50 answers at a time
export const searchHome = (filter: string, offset: number, signal: AbortSignal) => get<HomeResults>('/api/home/search', { query: { filter, offset }, background: true, headers: headers(), signal });

export interface HomeIssue {
  repository: string;
  id: string;
  address?: string;
  number?: string;
  shown_title: string;
  status: 'open' | 'closed';
  labels: string[];
  forges?: Forge[];
  author: Person;
  created_at: string;
  events: IssueEvent[] | null;
}

// how the API names an issue: its id in a repository of the list, as not
// each issue has an address
export const nameInHome = (x: { repository: string; id: string }) => `${x.repository}#${x.id}`;
export const getHomeIssue = (name: string) => get<HomeIssue>('/api/home/issue', { query: { name }, background: true, headers: headers() });
