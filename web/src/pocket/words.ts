// A repository in one line.
import { when } from '../when.ts';
import { kindOf, kinds } from './kind.ts';
import type { Repo } from './types.ts';

// Map.groupBy, for the phones that lack it (before iOS 17.4)
export function by<T>(list: T[], of: (t: T) => string): Map<string, T[]> {
  const m = new Map<string, T[]>();
  for (const t of list) m.set(of(t), [...(m.get(of(t)) ?? []), t]);
  return m;
}
export function lineOf(r: Repo, owner = false): string {
  const kind = kindOf(r.name, r.about);
  return [owner && r.owner, kind && kinds[kind], r.about?.language, r.about?.changed && when(r.about.changed)].filter(Boolean).join(' · ');
}
