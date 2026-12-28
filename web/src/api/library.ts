// The Library of a server (docs/rewrite/api.md): the boards that a person may
// see, and what waits for them.
import { get } from './http.ts';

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

export const getLibrary = () => get<Library>('/api/library');
export const searchLibrary = (q: string, signal: AbortSignal) => get<LibraryHits>('/api/library/search', { query: { q }, signal });
