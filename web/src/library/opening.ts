// Opening a checkout with a program of this computer: which one is the
// person's, what a menu offers, and the worktree they used last.
import type { HomeCheckout, HomePrograms, HomeRepository, HomeWith } from '../api/home.ts';
import type { IconName } from '../design/icons.ts';

export type Way = HomeWith | 'board' | 'forge';
export interface Choice {
  way: Way;
  name: string;
  icon: IconName;
  key: string;
}

// what is opened: a repository, or one of its worktrees
export interface Thing {
  code: boolean; // it has a checkout here
  board: boolean;
  agent: boolean; // a tmux pane is in it
  forge: string; // its address there, '' for none
}

const nameOf = (list: HomePrograms['editors'], id: string) => list.find((p) => p.id === id)?.name ?? '';
export const editorOf = (p: HomePrograms | null) => (p?.editor ? nameOf(p.editors, p.editor) : '');

// the ways in their one order, each with its key: the first is what a press
// on Open does
export function waysOf(t: Thing, p: HomePrograms | null): Choice[] {
  const all: (Choice | false)[] = [
    t.code && !!p?.editor && { way: 'editor', name: nameOf(p.editors, p.editor), icon: 'editor', key: 'e' },
    t.code && !!p?.terminal && { way: 'terminal', name: nameOf(p.terminals, p.terminal), icon: 'terminal', key: 't' },
    t.code && !!p?.files && { way: 'files', name: 'Files', icon: 'files', key: 'f' },
    t.board && { way: 'board', name: 'Board', icon: 'board', key: 'b' },
    t.code && t.agent && !!p?.terminal && { way: 'agent', name: 'Its tmux session', icon: 'agent', key: 'a' },
    !!t.forge && { way: 'forge', name: `On ${t.forge.split('/')[0]}`, icon: 'forge', key: 'g' },
  ];
  return all.filter((w) => w !== false);
}

const KEY = 'gb.library.last';
function lasts(): Record<string, string> {
  try {
    const all: unknown = JSON.parse(localStorage.getItem(KEY) ?? '{}');
    return all && typeof all === 'object' ? (all as Record<string, string>) : {};
  } catch {
    return {};
  }
}
// the worktree of r that was opened last, while it is still there
export function lastOf(r: HomeRepository, trees: HomeCheckout[]): HomeCheckout | undefined {
  const dir = lasts()[r.path];
  return trees.find((t) => t.dir === dir);
}
// used notes what was opened: '' is the repository's own checkout
export function used(repository: string, dir: string): void {
  const all = lasts();
  delete all[repository];
  if (dir) all[repository] = dir;
  try {
    localStorage.setItem(KEY, JSON.stringify(Object.fromEntries(Object.entries(all).slice(-200))));
  } catch {
    // a private window: the next press opens the repository's own
  }
}
