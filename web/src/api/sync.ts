// Where the board is kept, and its sync (docs/rewrite/api.md, routes 27 to
// 38, and 75).
import { call, enc, get, send } from './http.ts';
import type { Copied, Datastore, Numbered, RemoteResult, StartOverReport, SyncRequest, SyncRun, SyncStatus } from './types.ts';

export function getDatastore(): Promise<Datastore> {
  return get('/api/datastore');
}

// from and to are board.datastore values: '' is git, and from 'kept'
// the datastore the clone keeps its board in
export function copyDatastore(from: string, to: string): Promise<Copied> {
  return send('POST', '/api/datastore/copy', { body: { from, to } });
}

export function getSync(): Promise<SyncStatus> {
  return get('/api/sync');
}

// readDue asks for the read that nobody pressed for (POST /api/sync/read): the
// server does it when it is due, and sends nothing
export async function readDue(): Promise<void> {
  await send('POST', '/api/sync/read', { background: true });
}

// readAlone turns that on or off for this clone (loopback)
export async function readAlone(on: boolean): Promise<void> {
  await send('PUT', '/api/sync/alone', { body: { on } });
}

// stopSync stops this server's run at its next step (DELETE /api/sync):
// a sync keeps what it wrote and goes on from there next time
export async function stopSync(): Promise<void> {
  await call('DELETE', '/api/sync');
}

// a run in the background: its steps come as progress events. One that
// would send ends in asks first, with what it sends (run.sending)
export function startSync(r: SyncRequest): Promise<SyncRun> {
  return send('POST', '/api/sync', { body: r });
}

// a yes to a run's summary, by its id: that run goes on, and sends what the
// summary shows. Once: then, or when the server dropped it, 409 ask
export function confirmSync(id: string): Promise<SyncRun> {
  return send('POST', '/api/sync', { body: { confirm: id } });
}

export function remoteAction(name: string, action: 'fetch' | 'pull' | 'push'): Promise<RemoteResult> {
  return send('POST', `/api/remotes/${enc(name)}/${action}`, {});
}

// the page's fetch on open (GB-42): a bounded look with no prompt first,
// in the background, no act waiting on it
export function quietFetch(name: string): Promise<RemoteResult> {
  return send('POST', `/api/remotes/${enc(name)}/fetch`, { query: { quiet: 1 }, background: true });
}

// a board started over, settled with a remote: take makes this clone's
// board the remote's (git board reset --hard <remote>), give makes the
// remote's board this clone's (git board push --prune), empty empties
// this clone's board and sends nothing (git board reset --hard)
export function startOver(name: string, way: StartOverReport['way']): Promise<StartOverReport> {
  return send('POST', `/api/remotes/${enc(name)}/start-over`, { body: { way } });
}

// a git remote, added from the page: the name (origin most of the time)
// and its URL. A name the clone has already is refused.
export function addRemote(name: string, url: string): Promise<void> {
  return send('POST', `/api/remotes/${enc(name)}`, { body: { url } });
}

// where the project's own numbers stand, as this clone last read them
export interface NumbersNow {
  on: boolean;
  prefix?: string;
  start?: number;
  next?: number;
  numbered: number;
  waiting: number; // without one: the next numbering gives them next and on
  unpushed: number; // without one, and not on origin yet
  ahead: boolean; // this clone has numbers that origin hasn't
}
export function getNumbers(): Promise<NumbersNow> {
  return get('/api/numbers');
}

// {prefix, start} starts numbering; {} numbers the issues that have none
export function numbers(start?: { prefix: string; start: number }): Promise<Numbered> {
  return send('POST', '/api/numbers', { body: start ?? {} });
}

// a forge's [forges.<name>] table, its token to git's credential helper:
// the name written (gh, gh2… when none is given)
export interface NewForge {
  kind: string;
  url: string;
  name?: string;
  login?: string;
  token?: string;
  sync?: boolean;
  way?: ForgeWay; // '': both
}

export function addForge(f: NewForge): Promise<{ name: string }> {
  return send('POST', '/api/forges', { body: f });
}

// The forges' tokens as forge status reads them (routes 59, 55): each
// forge, and for each of its accounts whether a token is found, and
// where. check asks each forge whose each token is (the network). Never
// a token's value.
export interface ForgeToken {
  login: string;
  role: string; // posting (the forge's table's login) or you
  found: boolean;
  source?: string; // an environment variable, git's credential helper, or gh's login
  owner?: string; // checked: the login the forge says the token is
  error?: string; // checked: what the forge answered instead
}

export interface ForgeAuth {
  name: string;
  kind: string;
  host: string;
  project: string;
  sync: boolean;
  way: string; // push (a backup), pull (read-only), or both
  discovered?: boolean; // found in origin's URLs, no [forges] table
  device?: boolean; // logs in in the browser (the OAuth device flow, routes 62 and 63)
  tokens: ForgeToken[];
}

export function getForgeAuth(check = false): Promise<{ items: ForgeAuth[] }> {
  return get(`/api/forges/auth${check ? '?check=1' : ''}`);
}

// a token stored in git's credential helper (forge login, ADR 0010): on
// the request's body alone, never shown again
export interface NewToken {
  forge: string;
  login?: string; // '' : yours on the host, else the forge's posting account
  token: string;
}

export function storeForgeToken(t: NewToken): Promise<{ forge: string; host: string; login: string }> {
  return send('POST', '/api/forges/auth', { body: t });
}

// a login in the browser (the OAuth device flow): the code to type at
// verification_uri, then the outcome. The token never reaches the page.
export interface DeviceLogin {
  forge?: string;
  state: 'none' | 'waiting' | 'done' | 'failed';
  user_code?: string;
  verification_uri?: string;
  expires_at?: string;
  login?: string; // done: whose token was stored
  error?: string; // failed: why
  docker?: string; // done, asked with packages: the registry docker is logged in to (ghcr.io)
  docker_error?: string; // done: why docker's login failed; the token is stored all the same
}

// packages: the token can also write packages, and the server logs docker
// in to ghcr.io with it
export function startDeviceLogin(forge: string, packages = false): Promise<DeviceLogin> {
  return send('POST', '/api/forges/auth/device', { body: { forge, packages } });
}

export function getDeviceLogin(): Promise<DeviceLogin> {
  return get('/api/forges/auth/device');
}

// gh becomes git's credential helper for the forge's host (gh auth
// setup-git, which changes ~/.gitconfig): nothing sent, no token seen
export function useGhLogin(forge: string): Promise<{ forge: string; host: string }> {
  return send('POST', `/api/forges/${enc(forge)}/use-gh`);
}

// the server looks at the logins again, at most once a minute: the
// answer comes as a sync event (GET /api/sync's logins)
export function recheckLogins(): Promise<void> {
  return send('POST', '/api/logins/check');
}

// the datastore this clone keeps its board in, as board.datastore in its
// own git config: '' or 'git' for git, else the value (a postgres:// URL,
// markdown:<dir>). The value is opened first, so a name no datastore
// understands is refused and the board still opens. No restart.
export function setDatastore(value: string): Promise<{ name: string; where: string; replica: boolean; counter: boolean }> {
  return send('PUT', '/api/datastore', { body: { value } });
}

// the default .git-board.toml, written as `git board init` does: the
// template ('' the default), seeded with origin's labels and its
// Project's fields when it can read them. Never overwrites one.
export function initConfig(template = ''): Promise<{ path: string; lines: string[] }> {
  return send('POST', '/api/config/init', { body: template ? { template } : {} });
}

// a forge's way, its direction: push (a backup: the issues go there, and
// nothing comes back), pull (read-only), or both
export type ForgeWay = 'push' | 'pull' | 'both';

export function setForgeWay(name: string, way: ForgeWay): Promise<{ name: string; sync: boolean; way: string }> {
  return send('PATCH', `/api/forges/${enc(name)}`, { body: { way } });
}
