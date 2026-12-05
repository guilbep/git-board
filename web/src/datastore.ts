// Settings › Datastore's pure part: which kind a board.datastore value is,
// and what the page says of each. No "@/" imports: node runs
// datastore.test.ts on it.

export type StoreKind = 'git' | 'postgres' | 'markdown' | 'forge';

// kindOf is the kind a board.datastore value names; anything else is git's.
export function kindOf(setting: string): StoreKind {
  if (setting === 'forge') return 'forge';
  if (setting.startsWith('markdown:')) return 'markdown';
  if (/^postgres(ql)?:\/\//.test(setting)) return 'postgres';
  return 'git';
}

// valueOf is the board.datastore value a kind and a URL (or, for
// Markdown, a folder) make.
export function valueOf(kind: StoreKind, url: string): string {
  if (kind === 'postgres') return url.trim();
  if (kind === 'markdown') return 'markdown:' + url.trim();
  return kind;
}

// folderOf is a markdown:<dir> value's folder.
export function folderOf(setting: string): string {
  return setting.startsWith('markdown:') ? setting.slice('markdown:'.length) : '';
}

// folderProblem says what's wrong with a Markdown folder, '' when none.
export function folderProblem(dir: string): string {
  const d = dir.trim();
  if (!d) return 'A folder in the checkout: issues';
  // an absolute path is another repository's checkout (#102): its issues
  // kept and edited as text there, and numbered on its default branch
  if (d.split('/').includes('..')) return 'A folder inside the checkout, from its top (issues), or a full path (/home/me/board-issues)';
  return '';
}

// urlProblem says what's wrong with a PostgreSQL URL, '' when none.
export function urlProblem(url: string): string {
  const u = url.trim();
  if (!u) return 'A URL: postgres://user@host:5432/database';
  if (!/^postgres(ql)?:\/\//.test(u)) return 'It starts with postgres://';
  if (!/^postgres(ql)?:\/\/[^/]+\/[^/?]+/.test(u)) return 'Name the database: postgres://user@host/database';
  return '';
}

// kinds are the choices, each with what it gives and gives up (ADR 0002).
export const kinds: { kind: StoreKind; label: string; gives: string; givesUp: string }[] = [
  {
    kind: 'git',
    label: 'Git',
    gives: 'The board in this repository (refs/board/*): offline work, pull and push with remotes, git log of the board.',
    givesUp: 'Every clone holds a copy; it moves with a pull and a push.',
  },
  {
    kind: 'postgres',
    label: 'PostgreSQL',
    gives: 'One shared server: every writer sees each write at once, and the index (lists, search) is kept there for every machine.',
    givesUp: 'No offline work unless the server is local; pull, push and start over don’t apply.',
  },
  {
    kind: 'markdown',
    label: 'Markdown files',
    gives: 'A folder in the checkout: one file per issue to read and edit, committed and reviewed with the code; the packs beside them in .board.',
    givesUp: 'No project numbers but the forges’; a hand edit goes in with the next write; branches merge their boards with git.',
  },
  {
    kind: 'forge',
    label: 'The forges alone',
    gives: 'No store of your own: a copy in .git/board that sync fills, each write sent to the forges at once.',
    givesUp: 'No project numbers but the forges’; the history is what the pulls saw; every write needs the network.',
  },
];

// canCopy says the page copies the board kept in from into to, before it
// keeps it there: into another kind, git included, but never into the
// forges alone, whose copy the sync fills (ADR 0002, 4).
export function canCopy(from: StoreKind, to: StoreKind): boolean {
  return from !== to && to !== 'forge';
}

const copyNames: Record<StoreKind, string> = { git: 'git', postgres: 'PostgreSQL', markdown: 'the Markdown folder', forge: 'the forges’ copy' };

// copyFrom is what the copy button says.
export function copyFrom(from: StoreKind): string {
  return `Copy the board from ${copyNames[from]}`;
}

// copyNotes are what the page says before a copy from from into to:
// what goes, what stays, and, from Markdown, the hand edit a write has
// not read in (only an issue write or a sync reads the files in:
// mdfiles' Writing; opening the board reads none).
export function copyNotes(from: StoreKind, to: StoreKind): string[] {
  const src = copyNames[from];
  const notes = [
    `Every issue with its comments, every person and every record goes from ${src} into ${copyNames[to]}, with the same ids. What is there already is left alone.`,
    `${src.charAt(0).toUpperCase()}${src.slice(1)} is left as it is.`,
  ];
  if (from === 'markdown') notes.push('A hand edit in a .md file that no write has read in yet stays behind. Change any issue on the board first: that write reads every edited file in.');
  return notes;
}

// What a board kept elsewhere than git can't do (ADR 0002, 3: the UI
// doesn't offer what can't work): pull, push, a remote's fetch and
// ahead/behind, start over. The server refuses them with 409 missing and
// the sentence v1's internal/store/datastore.go's missing writes; the page
// disables them up front, that sentence their title.
export type Kept = { name: string; replica: boolean }; // GET /api/datastore

// needsGit is that sentence for what, '' on a board kept in git or while
// GET /api/datastore hasn't answered: the control stays as it was.
export function needsGit(d: Kept | null | undefined, what: string): string {
  if (!d || d.replica) return '';
  return `${what} needs a board kept in git; this board is kept in ${d.name}`;
}

// keptIn is "the board is kept in PostgreSQL", '' on a board kept in git.
export function keptIn(d: Kept | null | undefined): string {
  return !d || d.replica ? '' : `the board is kept in ${d.name}`;
}

// datastoreSummary is the tab's line in the menu.
export function datastoreSummary(d: { name: string; where: string }): string {
  return d.where && d.where !== d.name ? `${d.name}, ${d.where}` : d.name;
}
