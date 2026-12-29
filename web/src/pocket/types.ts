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
  | (Queued & { kind: 'state'; number: number; open: boolean })
  | (Queued & Edit);
// An edit says what to add and what to take away, never the whole list: what
// another person changed meanwhile stays. was is the title it replaces; theirs
// is the one GitHub has now, when that is another.
export interface Edit {
  kind: 'edit';
  number: number;
  title?: { to: string; was: string; theirs?: string | undefined } | undefined;
  labels?: { add: Label[]; drop: string[] } | undefined;
  people?: { add: string[]; drop: string[] } | undefined;
}
export interface Choices { labels: Label[]; people: string[]; at: string } // what a repository has to choose from

export const keyOf = (repo: string, number: number) => `${repo}#${number}`;

// edited is an issue as it will be once an edit is sent
export function edited(i: Issue, e: Edit): Issue {
  const drop = new Set(e.labels?.drop);
  const labels = [...i.labels.filter((l) => !drop.has(l.name)), ...(e.labels?.add ?? []).filter((l) => !i.labels.some((x) => x.name === l.name))];
  const assignees = [...new Set([...i.assignees.filter((p) => !e.people?.drop.includes(p)), ...(e.people?.add ?? [])])];
  return { ...i, title: e.title?.to ?? i.title, labels, assignees };
}
