// What Pocket keeps on the phone (docs/guide/pocket.md): GitHub's issues as
// its API gives them, cut to what a page shows.
export interface Login { token: string; login: string }
export interface Repo { full: string; owner: string; name: string; private: boolean; login: string; since: string; error?: string | undefined }
export interface Label { name: string; color: string }
export interface Issue {
  key: string; // owner/repo#12
  repo: string;
  number: number;
  title: string;
  html: string; // GitHub's own rendering, cleaned again before it shows (clean.ts)
  open: boolean;
  pull: boolean;
  author: string;
  assignees: string[];
  labels: Label[];
  comments: number;
  created: string;
  updated: string;
}
export interface Comment { id: number; author: string; html: string; created: string }
export interface Talk { key: string; list: Comment[]; at: string } // all the comments of an issue, as read then

interface Queued { id: string; repo: string; at: string; tried?: string | undefined; error?: string | undefined }
// what was written here and GitHub does not have yet
export type Waiting =
  | (Queued & { kind: 'new'; title: string; body: string })
  | (Queued & { kind: 'comment'; number: number; body: string })
  | (Queued & { kind: 'state'; number: number; open: boolean });

export const keyOf = (repo: string, number: number) => `${repo}#${number}`;
