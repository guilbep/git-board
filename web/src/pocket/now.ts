// What an issue waits for, and which step it is at: rules alone, no state.
import type { Issue, Label, Pull } from './types.ts';

// what the phone knows of an issue beside the issue itself, from the last
// time it read its pull request and its comments
export interface Facts {
  pass?: number; total?: number; bad?: string[]; // its checks; bad: the names of those that failed
  hold?: boolean; // it can't be merged now: a check runs, a draft, a conflict, a rule
  sha?: string; told?: string | undefined; // its commit, and the one that the agent was asked to repair
  last?: string | undefined; // who wrote the latest comment
}
export const factsOf = (p: Pull): Facts => {
  const told = p.checks.filter((c) => c.is !== 'skipped');
  return {
    pass: told.filter((c) => c.is === 'passed').length, total: told.length, bad: told.filter((c) => c.is === 'failed').map((c) => c.name),
    sha: p.sha, hold: p.is !== 'open' || p.conflicts || !!p.blocked || !!p.noChecks || told.some((c) => c.is === 'running'),
  };
};

export type Kind = 'read' | 'merge' | 'repair' | 'answer' | 'do' | 'going'; // going: yours, and nothing waits for you
export interface Later { until: string; updated: string }
export interface Around { asked: boolean; me: (name: string) => boolean; facts?: Facts | undefined; later?: Later | undefined; now: string; answers?: boolean; agent?: string }

// undefined: it is not about you
export function kindOf(i: Issue, a: Around): Kind | 'later' | undefined {
  if (!i.open) return undefined;
  const wrote = a.me(i.author);
  const given = i.assignees.some(a.me);
  if (!a.asked && !wrote && !given) return undefined;
  // later ends at its hour, or when something happens there
  if (a.later && a.later.until > a.now && a.later.updated >= i.updated) return 'later';
  if (a.asked) return 'read';
  if (i.pull) {
    const f = a.facts;
    if (f?.bad?.length) return f.told && f.told === f.sha ? 'going' : 'repair';
    return f?.total !== undefined && !f.hold ? 'merge' : 'going';
  }
  // a bot asks nothing, but for your agent
  const last = a.facts?.last;
  if (last && !a.me(last) && !a.answers && !(last.endsWith('[bot]') && !last.startsWith(a.agent ?? 'claude'))) return 'answer';
  return given ? 'do' : 'going';
}

// when later can be, on this phone's clock: at eight in the morning, or this evening
export function laters(now = new Date()): { word: string; until: string }[] {
  const at = (days: number, hour = 8) => {
    const d = new Date(now);
    d.setDate(d.getDate() + days);
    d.setHours(hour, 0, 0, 0);
    return d.toISOString();
  };
  const monday = (8 - now.getDay()) % 7 || 7;
  return [
    ...(now.getHours() < 17 ? [{ word: 'Tonight', until: at(0, 18) }] : []),
    { word: 'Tomorrow', until: at(1) },
    { word: monday === 1 ? 'Next Monday' : 'Monday', until: at(monday === 1 ? 8 : monday) },
    { word: 'In a month', until: at(30) },
  ];
}
export const tomorrow = (now = new Date()): string => laters(now).find((l) => l.word === 'Tomorrow')!.until;

// The steps are git-board's status labels, status:in-progress, GitLab's
// status::in-progress too. A board has names of its own: these are the known ones.
export const LANES = ['To do', 'Doing', 'Review', 'Done'] as const;
const NAMES = [
  ['ready', 'todo', 'to-do', 'backlog', 'triage', 'planned', 'draft'],
  ['in-progress', 'doing', 'wip', 'started', 'blocked', 'waiting'],
  ['in-review', 'review', 'qa', 'ready-for-validation', 'validation', 'testing'],
  ['done', 'validated', 'closed'],
];
const stepIn = (label: string) => /^status::?(.+)$/i.exec(label)?.[1]?.toLowerCase().replaceAll(/[\s_]+/g, '-');
export const isStep = (l: Label) => stepIn(l.name) !== undefined;
export function laneOf(i: Issue): number {
  if (!i.open) return 3;
  if (i.pull) return 2;
  const at = i.labels.map((l) => stepIn(l.name)).find((s) => s !== undefined);
  return at === undefined ? 0 : Math.max(0, NAMES.findIndex((n) => n.includes(at)));
}
// toLane is the change of labels that moves an issue: known are the labels of
// its repository. A step of its board that is there already is taken first
export function toLane(i: Issue, lane: number, known: Label[]): { add: Label[]; drop: string[] } {
  const steps = [...i.labels, ...known].filter(isStep);
  const find = NAMES[lane]!.map((n) => steps.find((l) => stepIn(l.name) === n)).find((l) => l);
  const sign = steps.some((l) => /^status::/i.test(l.name)) ? '::' : ':';
  // a closed issue needs no label for it, where the board has none
  const to = find ?? (lane === 3 ? undefined : { name: `status${sign}${NAMES[lane]![0]!}`, color: '' });
  if (!to) return { add: [], drop: [] };
  return { add: i.labels.some((l) => l.name === to.name) ? [] : [{ ...to }], drop: i.labels.filter((l) => isStep(l) && l.name !== to.name).map((l) => l.name) };
}
