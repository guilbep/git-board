// What Pocket keeps on the phone (docs/guide/pocket.md): GitHub's issues as
// its API gives them, cut to what a page shows.
// no host: GitHub. renew and until: a login that renews itself (oauth.ts), not a pasted token
export interface Login { token: string; login: string; host?: string | undefined; renew?: string | undefined; until?: number | undefined }
export interface Repo { full: string; owner: string; name: string; login: string; since: string; error?: string | undefined; about?: About | undefined }
export interface About { text?: string | undefined; language?: string | undefined; topics?: string[] | undefined; changed?: string | undefined } // what its forge says of it
export interface Label { name: string; color: string }
export interface Issue {
  key: string; // owner/repo#12, or gitlab.example.org/group/project#12
  repo: string;
  number: number;
  title: string;
  html: string; // the text rendered, cleaned before it shows (clean.ts)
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

interface Queued { id: string; repo: string; at: string; after?: number | undefined; /* not before: it can be undone until then */ tried?: string | undefined; error?: string | undefined }
// what was written here and GitHub does not have yet
export type Waiting =
  | (Queued & { kind: 'new'; title: string; body: string })
  | (Queued & { kind: 'comment'; number: number; body: string })
  | (Queued & { kind: 'state'; number: number; open: boolean })
  | (Queued & Edit);
// An edit says what to add and what to take away, never the whole list: what
// another person changed meanwhile stays. was is the title it replaces; theirs
// is the one GitHub has now, when that is another.
// a box of the text: its words, and which one of those that say the same
export interface Tick { say: string; n: number; on: boolean }
export interface Edit {
  kind: 'edit';
  number: number;
  title?: { to: string; was: string; theirs?: string | undefined } | undefined;
  labels?: { add: Label[]; drop: string[] } | undefined;
  people?: { add: string[]; drop: string[] } | undefined;
  ticks?: Tick[] | undefined;
}
export interface Choices { labels: Label[]; people: string[]; at: string } // what a repository has to choose from

export const keyOf = (repo: string, number: number) => `${repo}#${number}`;
// a GitLab merge request is a negative number here: !5 beside the issue #5
export const sayNumber = (n: number) => (n < 0 ? `!${-n}` : `#${n}`);

// edited is an issue as it will be once an edit is sent
export function edited(i: Issue, e: Edit): Issue {
  const drop = new Set(e.labels?.drop);
  const labels = [...i.labels.filter((l) => !drop.has(l.name)), ...(e.labels?.add ?? []).filter((l) => !i.labels.some((x) => x.name === l.name))];
  const assignees = [...new Set([...i.assignees.filter((p) => !e.people?.drop.includes(p)), ...(e.people?.add ?? [])])];
  return { ...i, title: e.title?.to ?? i.title, labels, assignees };
}

export type Way = 'merge' | 'squash' | 'rebase'; // how a repository takes the commits in
export interface Check { name: string; is: 'passed' | 'failed' | 'running' | 'skipped'; url: string }
export interface Changed { name: string; was?: string | undefined; how: string; add: number; cut: number; patch: string } // no patch: too big, or no text
export interface Review { author: string; is: 'approved' | 'changes' | 'comment'; sha: string; html: string; at: string }
export interface Note { path: string; line: number; old: boolean; text: string } // on one line; old: a line taken out
// yes approves, no asks for changes, note says something
export type Say = 'yes' | 'no' | 'note';
// a pull request as read then: at is the phone's time, sha the commit it was
export interface Pull {
  key: string; at: string; sha: string; author: string; from: string; into: string;
  is: 'open' | 'draft' | 'merged' | 'closed'; conflicts: boolean; blocked?: string | undefined; // why it can't be merged now, by the branch's rules
  add: number; cut: number; count: number;
  files: Changed[]; reviews: Review[]; checks: Check[]; noChecks?: string | undefined; // why the checks are not here
}
