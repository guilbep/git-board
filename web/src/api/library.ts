// The Library of a server (docs/rewrite/api.md): the boards that a person may
// see, and what waits for them.
import { get, send } from './http.ts';

export interface LibraryProject {
  path: string; // lab/maps
  about?: string;
  open: number;
  changed?: string;
  late?: string; // why what was written is not at the forge yet
  broken?: boolean;
}

export interface LibraryIssue {
  project: string;
  id: string;
  number?: string;
  title: string;
  status: string;
  what?: string;
  at: string;
}

export interface Library {
  host: string;
  me: { name: string; login?: string };
  reading: boolean; // the forge has not said yet what there is
  looking: boolean; // it is asked now
  problem?: string;
  projects: LibraryProject[];
  waits: LibraryIssue[];
  news: LibraryIssue[];
}

export interface LibraryHits {
  hits: LibraryIssue[];
  total: number;
  missing: string[]; // the projects without a field that the filter names
}

export interface BareProject {
  path: string;
  about?: string;
  start: boolean; // this person can give it a board
}

export const lookForProjects = () => send<object>('POST', '/api/library/look');
export const getBare = () => get<{ projects: BareProject[] }>('/api/library/bare');
export const startBoard = (project: string) => send<object>('POST', '/api/library/start', { body: { project } });
export const getLibrary = () => get<Library>('/api/library');
export const searchLibrary = (q: string, signal: AbortSignal) => get<LibraryHits>('/api/library/search', { query: { q }, signal });
