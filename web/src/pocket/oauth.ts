// The login at a forge with no token to paste: OAuth with PKCE, from the page
// alone. No server of ours, and no secret: the forge sends the person back to
// this address only.
import { Limited, Offline, Refused } from './asking.ts';
import { one, write } from './db.ts';

export interface Session { token: string; renew: string; until: number } // until: when token ends, in ms

// the applications registered there. The address of the page must be one of
// theirs, so only a build that says so shows them (POCKET_LOGIN)
const apps: Record<string, string> = __LOGIN__ ? { 'gitlab.com': '5aab5df4568a5e8d3c473555181cd45b70992a02f65305455060de3df6ae1aae' } : {};
export const canLogIn = (host: string) => host in apps;

interface Begun { host: string; state: string; verifier: string; at: number }
const here = () => location.origin + location.pathname;
const text = (b: Uint8Array) => btoa(String.fromCharCode(...b)).replaceAll('+', '-').replaceAll('/', '_').replaceAll('=', '');
const random = () => text(crypto.getRandomValues(new Uint8Array(32)));

export async function begin(host: string): Promise<void> {
  const b: Begun = { host, state: random(), verifier: random(), at: Date.now() };
  await write([{ store: 'kv', key: 'login', value: b }]);
  const challenge = text(new Uint8Array(await crypto.subtle.digest('SHA-256', new TextEncoder().encode(b.verifier))));
  location.assign(`https://${host}/oauth/authorize?${new URLSearchParams({ client_id: apps[host]!, redirect_uri: here(), response_type: 'code', scope: 'api', state: b.state, code_challenge: challenge, code_challenge_method: 'S256' })}`);
}

// finish reads what the forge sent back in the address, if it did. A login
// that this page did not begin is refused: it could be another person's
export async function finish(): Promise<{ host: string; session: Session } | undefined> {
  const q = new URLSearchParams(location.search);
  if (!q.has('state') || !(q.has('code') || q.has('error'))) return undefined;
  history.replaceState(null, '', location.pathname + location.hash);
  const b = await one<Begun>('kv', 'login');
  await write([{ store: 'kv', key: 'login' }]);
  if (!b || b.state !== q.get('state') || Date.now() - b.at > 900_000) throw new Refused(400, 'This login did not begin on this page, or it took too long. Log in again.');
  const code = q.get('code');
  if (!code) throw new Refused(403, `${b.host} did not log you in. Nothing changed.`);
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
    return await fetch(`https://${host}/oauth/${what}`, { method: 'POST', body: new URLSearchParams({ client_id: apps[host] ?? '', ...body }), signal: AbortSignal.timeout(15_000) });
  } catch {
    throw new Offline(`${host} does not answer.`);
  }
}
async function ask(host: string, body: Record<string, string>): Promise<Session> {
  const r = await post(host, 'token', body);
  if (r.status >= 500) throw new Offline(`${host} has a problem (${r.status}).`);
  if (r.status === 429) throw new Limited(429, `${host} asks to wait: too many requests.`);
  if (!r.ok) throw new Refused(401, `Your login at ${host} has ended. Log in again in Settings.`);
  const a = (await r.json()) as { access_token: string; refresh_token: string; expires_in: number };
  return { token: a.access_token, renew: a.refresh_token, until: Date.now() + a.expires_in * 1000 };
}
