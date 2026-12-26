// The home server's API (docs/rewrite/api.md, Home): the repositories of a
// folder, read on this computer, and the board of one opened.
import { get, send } from './http.ts';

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
  work: HomeCheckout[];
  repositories: HomeRepository[];
  left?: number; // not read yet
  cut?: string; // why the walk stopped before the end
  reading: boolean;
}

export const getHome = (again = false) => get<HomeRows>('/api/home', { query: { again: again || undefined }, background: true });

// opening may take some seconds: no act of this page waits for it
export const openBoard = (repository: string, issue = '') => send<{ url: string }>('POST', '/api/home/open', { body: { repository, issue }, background: true });
