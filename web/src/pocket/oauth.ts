// The login at a forge with no token to paste: OAuth with PKCE, from the page.
// The forge sends the person back to this address only. GitLab needs no server
// of ours; GitHub wants a secret, so its login goes through worker.ts.
import { GITHUB_APP, GITLAB_COM_APP } from './apps.ts';
import { Limited, Offline, Refused } from './asking.ts';
import { one, write } from './db.ts';
import { hostOfLogin } from './forges.ts';
import type { Login } from './types.ts';

export interface Session { token: string; renew: string; until: number } // until: when token ends, in ms. No renew: it does not end

// the applications registered there. The address of the page must be one of
// theirs, so only a build that says so shows them (POCKET_LOGIN)
interface App { id: string; authorize: string; server: string; scope?: string }
const here = () => location.origin + location.pathname;
const apps: Record<string, App> = __LOGIN__
  ? {
      'github.com': { id: GITHUB_APP, authorize: 'https://github.com/login/oauth/authorize', server: `${here()}login/github` }, // its rights are the application's own
      'gitlab.com': { id: GITLAB_COM_APP, authorize: 'https://gitlab.com/oauth/authorize', server: 'https://gitlab.com/oauth', scope: 'api' },
    }
  : {};
// where a person chooses the repositories that GitHub's login may see: the list
// of all their accounts, each time. GitHub takes one account at a time
export const CHOOSE = 'https://github.com/apps/git-board-pocket/installations/select_target';
export const chooses = (l: Login) => l.until !== undefined && hostOfLogin(l) === 'github.com';
const nameOf = (host: string) => (host === 'github.com' ? 'GitHub' : host);
export const canLogIn = (host: string) => host in apps;

interface Begun { host: string; state: string; verifier: string; at: number }
const text = (b: Uint8Array) => btoa(String.fromCharCode(...b)).replaceAll('+', '-').replaceAll('/', '_').replaceAll('=', '');
const random = () => text(crypto.getRandomValues(new Uint8Array(32)));

export async function begin(host: string): Promise<void> {
  const b: Begun = { host, state: random(), verifier: random(), at: Date.now() };
  await write([{ store: 'kv', key: 'login', value: b }]);
  const challenge = text(new Uint8Array(await crypto.subtle.digest('SHA-256', new TextEncoder().encode(b.verifier))));
  const app = apps[host]!;
  location.assign(`${app.authorize}?${new URLSearchParams({ client_id: app.id, redirect_uri: here(), response_type: 'code', ...(app.scope ? { scope: app.scope } : {}), state: b.state, code_challenge: challenge, code_challenge_method: 'S256' })}`);
}

// finish reads what the forge sent back in the address, if it did. A login
// that this page did not begin is refused: it could be another person's
export async function finish(): Promise<{ host: string; session: Session } | undefined> {
  const q = new URLSearchParams(location.search);
  if (!q.has('code') && !q.has('error')) return undefined;
  history.replaceState(null, '', location.pathname + location.hash);
  if (!q.has('state') && q.has('installation_id')) return undefined; // back from choosing the repositories: a reading does the rest
  const b = await one<Begun>('kv', 'login');
  await write([{ store: 'kv', key: 'login' }]);
  if (!b || b.state !== q.get('state') || Date.now() - b.at > 900_000) throw new Refused(400, 'This login did not begin on this page, or it took too long. Log in again.');
  const code = q.get('code');
  if (!code) throw new Refused(403, `${nameOf(b.host)} did not log you in. Nothing changed.`);
  return { host: b.host, session: await ask(b.host, { grant_type: 'authorization_code', code, redirect_uri: here(), code_verifier: b.verifier }) };
}

// renew works once for each session: the answer must be kept before it is used
export const renew = (host: string, s: Session) => ask(host, { grant_type: 'refresh_token', refresh_token: s.renew, redirect_uri: here() });

// end tells the forge that this phone is logged out, if it can hear it
export async function end(host: string, s: Session): Promise<void> {
  await post(host, 'revoke', { token: s.token }).catch(() => undefined);
}

async function post(host: string, what: string, body: Record<string, string>): Promise<Response> {
  try {
    return await fetch(`${apps[host]?.server}/${what}`, { method: 'POST', body: new URLSearchParams({ client_id: apps[host]?.id ?? '', ...body }), signal: AbortSignal.timeout(25_000) });
  } catch {
    throw new Offline(`${nameOf(host)} does not answer.`);
  }
}
async function ask(host: string, body: Record<string, string>): Promise<Session> {
  const r = await post(host, 'token', body);
  if (r.status === 503 && ((await r.json().catch(() => ({}))) as { error?: string }).error === 'not_set_up') throw new Refused(403, 'This page can not log in at GitHub yet: its secret is missing. Use a token instead.');
  if (r.status >= 500) throw new Offline(`${nameOf(host)} has a problem (${r.status}).`);
  if (r.status === 429) {
    const { after } = (await r.json().catch(() => ({}))) as { after?: number }; // seconds
    throw new Limited(429, `${nameOf(host)} asks to wait${after ? ` ${Math.ceil(after / 60)} min` : ''}: too many logins. Try it again then.`);
  }
  if (!r.ok) throw new Refused(401, `Your login at ${nameOf(host)} has ended. Log in again in Settings.`);
  const a = (await r.json()) as { access_token: string; refresh_token?: string; expires_in?: number };
  return { token: a.access_token, renew: a.refresh_token ?? '', until: Date.now() + (a.expires_in ?? 0) * 1000 };
}
