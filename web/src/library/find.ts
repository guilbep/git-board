// Finding a repository among hundreds: words, a kind, and tags. The words
// are read as git board home repos reads them (home/about.go, Matches).
import type { HomeRepository } from '../api/home.ts';

export const kinds = { map: 'Maps', form: 'Forms', web: 'Web apps', database: 'Databases', data: 'Data flows', cli: 'Commands', library: 'Libraries', infra: 'Servers', docs: 'Documents' } as const;
export type Kind = keyof typeof kinds;
export const levels = { code: 'Code', issues: 'Issues', listed: 'Listed' } as const;

export interface Filter {
  words: string;
  kind: string; // '' for all
  tags: string[]; // languages and stack
  here: boolean; // with its code alone
}

// what is read of a repository again and again, at each key: kept with it
const once = <T>(f: (r: HomeRepository) => T) => {
  const kept = new WeakMap<HomeRepository, T>();
  return (r: HomeRepository): T => {
    if (!kept.has(r)) kept.set(r, f(r));
    return kept.get(r)!;
  };
};

export const tagsOf = once((r) => [...new Set([...(r.about?.languages ?? []), ...(r.about?.stack ?? [])])]);

const textOf = once((r) => [r.path, r.address, r.level, r.about?.kind, r.about?.kind ? kinds[r.about.kind as Kind] : '', r.about?.text, ...tagsOf(r)].join('\n').toLowerCase());

let words = { of: '', all: [''] };
const wordsOf = (s: string) => (words.of === s ? words : (words = { of: s, all: s.toLowerCase().split(/\s+/) })).all;

export function matches(r: HomeRepository, f: Filter): boolean {
  if (f.kind && r.about?.kind !== f.kind) return false;
  if (f.here && r.level !== 'code') return false;
  const tags = tagsOf(r);
  if (!f.tags.every((t) => tags.includes(t))) return false;
  const text = textOf(r);
  return wordsOf(f.words).every((w) => text.includes(w));
}

// what waits first would jump about while one reads: the last changed is first
export const sorted = (rows: HomeRepository[]) => [...rows].sort((a, b) => (b.changed ?? '').localeCompare(a.changed ?? '') || a.path.localeCompare(b.path));

export interface Shelf {
  kind: Kind | '';
  name: string;
  rows: HomeRepository[];
}
// a shelf for each kind that there is, those without a kind last
export const shelvesOf = (rows: HomeRepository[]): Shelf[] =>
  ([...Object.keys(kinds), ''] as (Kind | '')[])
    .map((kind) => ({ kind, name: kind ? kinds[kind] : 'Others', rows: rows.filter((r) => (Object.hasOwn(kinds, r.about?.kind ?? '') ? r.about?.kind : '') === kind) }))
    .filter((s) => s.rows.length);

export interface Choice {
  tag: string;
  left: number; // the repositories left, were it pressed
}

// the tags worth a button: those pressed, then the most used of what is
// shown. One that all of them have parts nothing.
export function choices(all: HomeRepository[], f: Filter, most = 8): Choice[] {
  const rows = all.filter((r) => matches(r, f));
  const n = new Map<string, number>();
  for (const r of rows) for (const t of tagsOf(r)) n.set(t, (n.get(t) ?? 0) + 1);
  const more = [...n].filter(([t, left]) => !f.tags.includes(t) && left < rows.length && (left > 1 || rows.length < 20));
  more.sort(([a, x], [b, y]) => y - x || a.localeCompare(b));
  return [...f.tags, ...more.slice(0, Math.max(0, most - f.tags.length)).map(([t]) => t)].map((tag) => ({ tag, left: n.get(tag) ?? 0 }));
}

// the filter is in the address: Back and a bookmark have it
export function toQuery(f: Filter): string {
  const q = new URLSearchParams();
  if (f.words.trim()) q.set('q', f.words.trim());
  if (f.kind) q.set('kind', f.kind);
  for (const t of f.tags) q.append('with', t);
  if (f.here) q.set('here', '1');
  return q.toString();
}
export function fromQuery(text: string): Filter {
  const q = new URLSearchParams(text);
  const kind = q.get('kind') ?? '';
  return { words: q.get('q') ?? '', kind: Object.hasOwn(kinds, kind) ? kind : '', tags: q.getAll('with'), here: q.has('here') };
}
