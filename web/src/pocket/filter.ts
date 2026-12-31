// The filter of Now, the board, Search and a repository's page: rules alone,
// no state (filtering.ts). As in git board home, each choice says how many
// are left.
import type { Issue } from './types.ts';

export interface Filter { owner: string; repo: string; labels: string[]; people: string[] } // '' and []: any
export const none = (): Filter => ({ owner: '', repo: '', labels: [], people: [] });
export const count = (f: Filter) => Number(!!f.repo) + f.labels.length + f.people.length; // the owner has buttons of its own
export const same = (a: Filter, b: Filter) => key(a) === key(b);
const key = (f: Filter) => JSON.stringify([f.owner, f.repo, [...f.labels].sort(), [...f.people].sort()]);
export const nameOf = (f: Filter) => [f.repo.split('/').at(-1) || f.owner.split('/').at(-1), ...f.labels, ...f.people].filter(Boolean).join(', ');

const people = (i: Issue) => [...new Set([i.author, ...i.assignees])];
// every label, and every person: more of them leave fewer
export function matches(i: Issue, f: Filter, ownerOf: (repo: string) => string | undefined): boolean {
  if (f.repo ? i.repo !== f.repo : f.owner && ownerOf(i.repo) !== f.owner) return false;
  return f.labels.every((l) => i.labels.some((x) => x.name === l)) && f.people.every((p) => people(i).includes(p));
}

export interface Choice { name: string; left: number; color?: string }
// those that are on, then the most used
function most(all: Iterable<Choice>, on: string[]): Choice[] {
  const by = new Map<string, Choice>();
  for (const c of all) {
    const had = by.get(c.name);
    if (had) had.left++;
    else by.set(c.name, { ...c, left: 1 });
  }
  const first = on.map((name) => by.get(name) ?? { name, left: 0 });
  return [...first, ...[...by.values()].filter((c) => !on.includes(c.name)).sort((a, b) => b.left - a.left || a.name.localeCompare(b.name))];
}
// what is left to choose from, among the issues that the filter shows. Another
// repository takes the place of the one chosen, so those are counted without it
export function choices(all: Issue[], f: Filter, ownerOf: (repo: string) => string | undefined) {
  const left = all.filter((i) => matches(i, f, ownerOf));
  const any = f.repo ? all.filter((i) => matches(i, { ...f, repo: '' }, ownerOf)) : left;
  return {
    repos: most(any.map((i) => ({ name: i.repo, left: 1 })), f.repo ? [f.repo] : []),
    labels: most(left.flatMap((i) => i.labels.map((l) => ({ name: l.name, left: 1, color: l.color }))), f.labels),
    people: most(left.flatMap((i) => people(i).map((name) => ({ name, left: 1 }))), f.people),
    left: left.length,
  };
}
