// The cycle's steps (experimental), as the thread's flow divides an issue's
// history by them (flow.ts): the project's list, else the default seven.
// The rest of v1's cycle words come back with the cycle's page and its
// route (M6: GET /api/issues/{id}/cycle). Pure: node runs cycle.test.ts.
import type { CycleStages, StageStep } from './api/cycletypes.ts';

export const STEPS = ['', 'Intent', 'Risk', 'Plan', 'Tests', 'Code', 'Review', 'Verify'];
// the default list's ids by number: "6" is review
export const DEFAULT_IDS: readonly string[] = ['', 'intent', 'risk', 'plan', 'tests', 'code', 'review', 'verify'];
// listOf is the project's list ([cycle] steps), the default seven when the
// server sends none (domain/cycle's list)
export const listOf = (s: CycleStages | undefined): StageStep[] =>
  s?.steps?.length ? s.steps : DEFAULT_IDS.slice(1).map((id, i) => ({ id, kind: id === 'verify' ? 'signoff' : id, name: STEPS[i + 1]! }));
// SECURITY is the security step's number (domain/cycle SecurityStep): it
// is in no default list, and comes after Review, whose status it shares
export const SECURITY = 8;
// kindOf is an entry's kind as the step's number, 1 to 8: what its gate,
// evidence and workspace are read by
export const kindOf = (s: StageStep): number => (s.kind === 'signoff' ? 7 : s.kind === 'security' ? SECURITY : DEFAULT_IDS.indexOf(s.kind));

// linesLabel says a commit's +N −M in words, for a screen reader
export const linesLabel = (added: number, removed: number): string => `${added} line${added === 1 ? '' : 's'} added, ${removed} removed`;

// withSecurity is a [cycle] steps with the security step after review, or
// without it. No list written is the default one (domain/cycle's
// defaultSteps), and a list equal to it goes back to none.
export function withSecurity(steps: readonly string[] | null | undefined, on: boolean, validation: readonly string[], signoffs: readonly string[]): string[] | undefined {
  const base = signoffs.length ? [...DEFAULT_IDS.slice(1, 7), ...new Set([...validation, ...[...signoffs].sort()])] : DEFAULT_IDS.slice(1);
  const list = (steps?.length ? steps : base).filter((s) => s !== 'security');
  if (on) {
    // after the last built-in the list has
    const at = list.findLastIndex((s) => DEFAULT_IDS.slice(1, 7).includes(s)) + 1;
    list.splice(at, 0, 'security');
  }
  return list.join() === base.join() ? undefined : list;
}
