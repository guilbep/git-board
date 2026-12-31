// A repository in one line.
import { when } from '../when.ts';
import { kindOf, kinds } from './kind.ts';
import type { Repo } from './types.ts';

export function lineOf(r: Repo, owner = false): string {
  const kind = kindOf(r.name, r.about);
  return [owner && r.owner, kind && kinds[kind], r.about?.language, r.about?.changed && when(r.about.changed)].filter(Boolean).join(' · ');
}
