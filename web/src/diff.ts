// The Review's diff (components/ChangesView.vue and DiffFile.vue):
// version 1's Changes tab on version 2's routes, GET
// /api/issues/{id}/cycle/changes and its /file (api/cycle.ts). Pure:
// node runs diff.test.ts.

export interface ChangedFile {
  path: string;
  from?: string; // renamed from
  status: 'added' | 'changed' | 'deleted' | 'renamed';
  added: number;
  deleted: number;
  binary?: boolean;
  generated?: boolean; // linguist-generated in .gitattributes
  large?: boolean; // more than 3,000 lines changed
  blob: string;
}

export interface Changes {
  branch: string;
  base_name: string;
  base: string; // where the branch left the base
  head: string;
  commit?: string; // one commit's changes alone
  since?: string; // what came after this commit, which a review read
  from: string;
  to: string;
  files: ChangedFile[];
}

export interface DiffLine {
  op: ' ' | '-' | '+';
  old?: number;
  new?: number;
  text: string;
}

export interface FileDiff {
  path: string;
  from?: string;
  hunks: { header: string; lines: DiffLine[] }[];
  truncated: boolean;
  command: string; // the git command that prints it whole
}

export type GroupKey = 'review' | 'large' | 'generated';
export interface Group {
  key: GroupKey;
  title: string;
  files: ChangedFile[];
}

// groups are version 1's: generated files apart whatever their size,
// large ones (the server's flag) apart, the rest To review. Empty groups
// left out.
export function groups(files: ChangedFile[]): Group[] {
  const of = (f: ChangedFile): GroupKey => (f.generated ? 'generated' : f.large ? 'large' : 'review');
  const titles: Record<GroupKey, string> = { review: 'To review', large: 'Large', generated: 'Generated' };
  return (['review', 'large', 'generated'] as const)
    .map((key) => ({ key, title: titles[key], files: files.filter((f) => of(f) === key) }))
    .filter((g) => g.files.length);
}

// total is the lines added and removed over the files.
export const total = (files: ChangedFile[]): [number, number] => files.reduce<[number, number]>((t, f) => [t[0] + f.added, t[1] + f.deleted], [0, 0]);

// lineKey is a line's address in a file's diff: its side and number,
// "new:12" or "old:7" (a removed line). Stable across reads: what a
// line comment points at.
export const lineKey = (l: DiffLine): string => (l.op === '-' ? `old:${l.old}` : `new:${l.new}`);

// firstFile is the file a review opens on: the first To review, else
// the first of the list. '' for none.
export const firstFile = (files: ChangedFile[]): string => (groups(files)[0]?.files[0]?.path ?? '');

// statusWord says a file's status beside its path.
export const statusWord = (f: ChangedFile): string => (f.status === 'renamed' && f.from ? `renamed from ${f.from}` : f.status);
