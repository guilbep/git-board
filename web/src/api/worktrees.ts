// The worktrees of the clone that this board is of (docs/rewrite/api.md).
import { get, send } from './http.ts';
import type { HomeCheckout, HomePrograms, HomeTree, HomeWith } from './home.ts';

export interface Worktrees {
  worktrees: HomeCheckout[];
  programs?: HomePrograms; // none for who is not at the server's computer
}
export const getWorktrees = () => get<Worktrees>('/api/worktrees', { background: true });
export const makeWorktree = (branch: string, go = false) => send<HomeTree>('POST', '/api/worktrees', { body: { branch, go }, background: true });
export const openWorktree = (dir: string, with_: HomeWith) => send<object>('POST', '/api/worktrees/open', { body: { dir, with: with_ }, background: true });
