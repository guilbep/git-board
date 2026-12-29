// What Cloudflare gives the server, and what its parts share.
import { GITHUB_APP } from '../apps.ts';

export interface Stub { fetch(url: string, init: RequestInit): Promise<Response> }
export interface Env {
  GITHUB_SECRET?: string; // the application's client secret
  GITHUB_HOOK_SECRET?: string; // what GitHub signs its news with
  PEOPLE?: { idFromName(name: string): unknown; get(id: unknown): Stub }; // person.ts
}
export type Ask = (url: string, init: RequestInit) => Promise<Response>;

export const say = (v: unknown, status = 200) => Response.json(v, { status, headers: { 'Cache-Control': 'no-store', 'X-Content-Type-Options': 'nosniff' } });
// app is how the application itself speaks to GitHub
export const app = (env: Env) => ({ Authorization: `Basic ${btoa(`${GITHUB_APP}:${env.GITHUB_SECRET}`)}`, Accept: 'application/vnd.github+json', 'Content-Type': 'application/json', 'User-Agent': 'git-board-pocket' });
// one object for each person, and one that has the keys of the push
export const tell = (env: Env, who: string, what: string, body: unknown) => env.PEOPLE!.get(env.PEOPLE!.idFromName(who)).fetch(`https://person/${what}`, { method: 'POST', body: JSON.stringify(body) });
export const KEYS = '/keys'; // no login has a slash
