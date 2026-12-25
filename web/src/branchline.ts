// The words of an issue's branches (components/BranchLine.vue). Pure: node
// runs branchline.test.ts.
import type { IssueBranch } from './api/cycletypes.ts';

// whose move it is, as a chip says it
export const turnWords = (t: NonNullable<IssueBranch['turn']>): string => ({ author: 'the author’s move', reviewer: 'a reviewer’s move', machines: 'the machines run', anyone: 'anyone can merge' })[t];

// colorOf is whose move in a color (docs/design/issue-head): red what
// stops the author, yellow a reviewer's, blue the machines', green ready;
// plain work, a draft and what is over have none.
export function colorOf(b: Pick<IssueBranch, 'state' | 'turn'>): 'red' | 'yellow' | 'blue' | 'green' | 'plain' {
  if (['checks fail', 'conflicts', 'changes asked'].includes(b.state)) return 'red';
  return b.turn === 'reviewer' ? 'yellow' : b.turn === 'machines' ? 'blue' : b.turn === 'anyone' ? 'green' : 'plain';
}

// tail is a branch's name past its folder's kind: "12/2-save" of fix/12/2-save
export const tail = (name: string): string => name.split('/').slice(-2).join('/');

export const chipSays = (b: Pick<IssueBranch, 'name' | 'state' | 'turn'>): string => `${b.name}: ${b.state}${b.turn ? `, ${turnWords(b.turn)}` : ''}`;

const commits = (n: number) => `${n} commit${n === 1 ? '' : 's'}`;
export function aheadWords(b: Pick<IssueBranch, 'ahead' | 'behind'>, base: string): string {
  if (!b.ahead && !b.behind) return `At the same commit as ${base}: no work on it yet.`;
  return `${commits(b.ahead)} ahead of ${base}, ${b.behind} behind.`;
}
