// The copies of the repositories whose code is here: which have one, and which
// a person would want one of. Pure: node runs its test.
import type { HomeRepository } from '../api/home.ts';

const hostOf = (r: HomeRepository) => (r.origin ?? '').split('/')[0]!.toLowerCase();

// those with code here and an origin: the others have nothing to copy
export const copyable = (all: HomeRepository[]) => all.filter((r) => r.level === 'code' && r.state !== 'broken' && !!r.origin);

// lacking are those that can have one on host, and the ones chosen for a
// person to begin with: a project of its own, still worked on
export function lacking(all: HomeRepository[], host: string) {
  const can = copyable(all).filter((r) => !r.copied && hostOf(r) !== host.toLowerCase());
  return { can, first: can.filter((r) => !r.fork && !r.archived).map((r) => r.path) };
}
