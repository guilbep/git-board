import type { HomeRepository } from '@/api/home';

// placeOf is host/organization as a person writes it: with https:// or not,
// or a name alone, which is GitHub's (home.ParseOrganization).
export function placeOf(name: string): string {
  const s = name.trim().replace(/^https?:\/\//, '').replace(/\/+$/, '');
  if (!s) return '';
  if (!/[/.:]/.test(s)) return `github.com/${s}`;
  const [host = '', ...path] = s.split('/');
  return [host.toLowerCase(), ...path].join('/');
}

// tilde is a path as a person writes it, their own folder as ~.
export const tilde = (path: string, own: string) => (own && (path === own || path.startsWith(`${own}/`)) ? `~${path.slice(own.length)}` : path);

// placesOf are the organizations that the code here comes from and that
// are not added, those with the most code first.
export function placesOf(repos: HomeRepository[], added: string[]): { place: string; n: number }[] {
  const has = new Set(added.map((p) => p.toLowerCase()));
  const n = new Map<string, number>();
  for (const r of repos) {
    const [host, group, ...rest] = (r.origin ?? '').split('/');
    if (!host || !group || !rest.length || has.has(`${host}/${group}`.toLowerCase())) continue;
    n.set(`${host}/${group}`, (n.get(`${host}/${group}`) ?? 0) + 1);
  }
  return [...n].map(([place, count]) => ({ place, n: count })).sort((a, b) => b.n - a.n || a.place.localeCompare(b.place)).slice(0, 6);
}
