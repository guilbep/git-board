// The home server's API (docs/rewrite/api.md, Home): the repositories of a
// folder, read on this computer, and the board of one opened.
import { get, send } from './http.ts';
import type { Looks } from '../design/looks.ts';
import type { DeviceLogin } from './sync.ts';
import type { Forge, IssueEvent, Person } from './types.ts';

export interface HomeStep {
  number: number;
  of: number;
  name: string;
}

export interface HomeWaiting {
  repository: string; // its path in the folder
  id: string;
  address: string;
  title: string;
  step?: HomeStep;
  what: string;
  yours: boolean;
  since: string;
  new?: HomeNews | undefined; // what is new on one of yours
}

export interface HomeNews {
  repository: string;
  id: string;
  address: string;
  title: string;
  what: string;
  who: string[];
  at: string;
  events: string[]; // the ids of what is new
  waits: boolean; // it waits for you too: shown there
  url?: string; // of a forge's own list: a link, and id is its address
}

// a host's own list of what is new for you
export interface HomeForgeList {
  host: string;
  url: string;
  read: string; // before 1970: never
  problem?: string;
  others: number; // in repositories of no organization here
  cut?: boolean;
}

export interface HomeCheckout {
  repository: string;
  dir: string;
  branch?: string;
  id?: string;
  address?: string;
  title?: string;
  step?: HomeStep;
  agent?: string;
  commit?: { sha: string; subject: string; at: string };
  terminal: boolean;
}

export interface HomeRepository {
  path: string;
  state: 'reading' | 'read' | 'no-board' | 'not-read' | 'broken' | 'listed'; // listed: it has no folder here
  reason?: string;
  open: number;
  yours: number;
  anyone: number;
  address?: string; // of an organization's: host/path
  made?: boolean; // home made its folder: it has no code
  archived?: boolean;
  fork?: boolean;
  issues?: boolean; // it has no board: the counts are of the issues read on its forge
  later?: string; // what of those is not read, and why
  level: 'code' | 'issues' | 'listed'; // how much of it is on this computer
  changed?: string;
  origin?: string; // host/path of a clone's origin
  about?: HomeAbout; // not read yet
  copied?: { copies: number; sent_at?: string; problem?: string }; // of a clone: none without a copy
}

// what a repository is, from its files or its forge's topics: the kind is a guess
export interface HomeAbout {
  kind?: string;
  yours?: boolean; // the kind is the person's word
  text?: string;
  languages: string[];
  stack: string[];
  icon?: boolean; // getIcon has it
}

export interface HomeOrganization {
  place: string; // host/organization
  repositories: number;
  boards: number;
  archived: number;
  refreshed: string; // before 1970: never to the end
  tried: string; // when a refresh last began
  problem?: string; // why that ended before
  later?: string; // what of the issues without a board is not read yet
}

// what asks a forge: one at a time, beside the requests
export interface HomeJob {
  kind: 'look' | 'add' | 'refresh' | 'get' | 'clone' | 'fork' | 'check' | 'sync' | 'copy';
  place: string;
  running: boolean;
  doing?: string;
  done: number;
  total: number;
  error?: string;
  adding?: { refused: string[] }; // a look's end: a person says yes to `says`
  syncing?: { boards: number; sends: { repository: string; lines: string[]; details: string[] }[]; failed: string[] }; // a check's end: the same
  says?: string;
}

export interface HomeRows {
  folder: string;
  waits: HomeWaiting[]; // the first 200 of yours, then of anyone's
  yours: number; // how many there are
  anyone: number;
  news: HomeNews[];
  work: HomeCheckout[];
  repositories: HomeRepository[];
  organizations: HomeOrganization[];
  on_forges: HomeNews[]; // what the forges' own lists have beside the news
  forge_lists: HomeForgeList[];
  job?: HomeJob;
  left?: number; // not read yet
  cut?: string; // why the walk stopped before the end
  reading: boolean;
  alone: boolean; // the organizations are refreshed every 15 minutes, by the page and by the app
}

// Home answers the browser that it opened (surface/http/homedoor.go). The
// address it opened holds a code after its #, which works once: given back,
// it sets a cookie that no script reads, and answers a key, which this
// page's port alone can read. Every request sends both.
const KEY = 'gb.home.key';
const headers = () => ({ 'X-Git-Board-Home': localStorage.getItem(KEY) ?? '' });

// enter gives back the address's code, and takes it out of the address.
// false: the address has none.
export async function enter(): Promise<boolean> {
  const [, code, to = ''] = /^#\/code=(\w+)(?:&to=([\w%.+-]*))?$/.exec(location.hash) ?? [];
  if (!code) return false;
  history.replaceState(null, '', `#/${decodeURIComponent(to)}`);
  const { key } = await send<{ key: string }>('POST', '/api/home/enter', { body: { code }, background: true });
  localStorage.setItem(KEY, key);
  return true;
}

export const getHome = (again = false) => get<HomeRows>('/api/home', { query: { again: again || undefined }, background: true, headers: headers() });

// a repository's own picture, as a data: address: it is shown by an <img>,
// where nothing in it runs
export const getIcon = (repository: string) => get<{ icon: string }>('/api/home/icon', { query: { repository }, background: true, headers: headers() });

export interface HomeProgram {
  id: string;
  name: string;
}
export interface HomePrograms {
  editors: HomeProgram[];
  terminals: HomeProgram[];
  editor: string; // the person's, by id; '' with none
  terminal: string;
  files: boolean;
  why?: string; // there is none of them
}
export const getPrograms = () => get<HomePrograms>('/api/home/programs', { background: true, headers: headers() });
export const choosePrograms = (editor: string, terminal: string) => send<HomePrograms>('PUT', '/api/home/programs', { body: { editor, terminal }, background: true, headers: headers() });
export const getHomeLooks = () => get<Looks>('/api/home/looks', { background: true, headers: headers() });
export const keepHomeLook = (look: string) => send<Looks>('PUT', '/api/home/looks', { body: { look }, background: true, headers: headers() });
export interface HomeSwitch {
  on: boolean;
  can: boolean; // it can be changed on this computer
}
export interface HomeSettings {
  at_login: HomeSwitch;
  notifications: HomeSwitch;
}
export const getSettings = () => get<HomeSettings>('/api/home/settings', { background: true, headers: headers() });
export const changeSettings = (to: { at_login?: boolean; notifications?: boolean }) => send<HomeSettings>('PUT', '/api/home/settings', { body: to, background: true, headers: headers() });
export const showNotification = () => send<object>('POST', '/api/home/notifications', { background: true, headers: headers() });

// who you are on a forge's host; without a login and a problem, no one yet
export interface HomeLogin {
  host: string;
  kind: string;
  login?: string;
  source?: string;
  problem?: string;
  device?: boolean; // it can log in in the browser
}
export const getLogins = () => get<{ items: HomeLogin[] }>('/api/home/logins', { background: true, headers: headers() });
export const keepToken = (host: string, kind: string, token: string) => send<HomeLogin>('POST', '/api/home/logins', { body: { host, kind, token }, background: true, headers: headers() });
// the copies on another forge: where they can be, and who you are there.
// Without a host, the copies that they have are filled
export const getCopyHosts = () => get<{ items: HomeLogin[] }>('/api/home/copies', { background: true, headers: headers() });
export const makeCopies = (repositories: string[], host = '', kind = '') => send<object>('POST', '/api/home/copies', { body: { repositories, host, kind }, background: true, headers: headers() });
export const startLogin = (host: string, kind: string) => send<DeviceLogin>('POST', '/api/home/logins/device', { body: { host, kind }, background: true, headers: headers() });
export const getLogin = () => get<DeviceLogin>('/api/home/logins/device', { background: true, headers: headers() });
export type HomeWith = 'editor' | 'terminal' | 'files' | 'agent';
export const startWith = (repository: string, dir: string, with_: HomeWith) => send<object>('POST', '/api/home/start', { body: { repository, dir, with: with_ }, background: true, headers: headers() });

// opening may take some seconds: no act of this page waits for it
export const openBoard = (repository: string, issue = '') => send<{ url: string }>('POST', '/api/home/open', { body: { repository, issue }, background: true, headers: headers() });

// the folder that home shows, or one looked at for it
export interface HomeFolder {
  folder: string;
  own: string; // the person's own folder, ~
  new: boolean; // it is not there: choosing it makes it
  inside?: string; // the repository that it is in
  others: string[]; // folders around it, in no repository
}
export const lookAtFolder = (folder = '') => get<HomeFolder>('/api/home/folder', { query: { folder: folder || undefined }, background: true, headers: headers() });
export const moveHome = (folder: string) => send<HomeFolder>('PUT', '/api/home/folder', { body: { folder }, background: true, headers: headers() });

// an organization, a group or an account: the look is a
// job that says what adding it does, and the second is yes to that
export const lookAtOrganization = (name: string, kind: string) => send<object>('POST', '/api/home/organizations', { body: { name, kind }, background: true, headers: headers() });
export const addOrganization = (name: string) => send<object>('POST', '/api/home/organizations', { body: { name, go: true }, background: true, headers: headers() });
export interface HomeRemoving {
  place: string;
  kept: { path: string; why: string }[];
  says: string;
  stays?: string; // why the organization is still in the list
}
export const removeOrganization = (place: string, go = false) => send<HomeRemoving>('DELETE', '/api/home/organizations', { query: { place, go: go || undefined }, background: true, headers: headers() });
export const refreshAlone = (alone: boolean) => send<object>('PUT', '/api/home/refresh', { body: { alone }, background: true, headers: headers() });
export const refreshHome = (place = '') => send<object>('POST', '/api/home/refresh', { body: { place }, background: true, headers: headers() });
export const syncHome = (place: string, go = false) => send<object>('POST', '/api/home/sync', { body: { place, go }, background: true, headers: headers() });
export const stopHome = () => send<object>('DELETE', '/api/home/refresh', { background: true, headers: headers() });
export const stopServer = () => send<object>('POST', '/api/home/stop', { background: true, headers: headers() });
export const getCode = (address: string) => send<object>('POST', '/api/home/get', { body: { address }, background: true, headers: headers() });
// all the code of an organization: what it is, then yes to that
export interface HomeWanted {
  says: string;
  repositories: number;
}
export const getAllCode = (address: string, go = false) => send<HomeWanted>('POST', '/api/home/get', { body: { address, go }, background: true, headers: headers() });

// what changes the code on this computer: a look says what it does, go does it
export const cloneRepository = (address: string) => send<object>('POST', '/api/home/clones', { body: { address }, background: true, headers: headers() });
export interface HomeDeclone {
  repository: string;
  dir: string;
  blocks: { where: string; why: string; ref?: string; main?: boolean }[]; // what is here alone, or in use: it is not removed
  ignored: string[]; // files in no commit, which go too
  stays: boolean; // its organization lists it: its issues stay
}
export const removeCode = (repository: string, go = false) => send<HomeDeclone>('DELETE', '/api/home/clones', { query: { repository, go: go || undefined }, background: true, headers: headers() });
export const setKind = (repository: string, kind: string) => send<object>('PUT', '/api/home/kinds', { body: { repository, kind }, background: true, headers: headers() });
export const sendRefs = (repository: string, refs: string[]) => send<object>('POST', '/api/home/sends', { body: { repository, refs }, background: true, headers: headers() });
export interface HomeTree {
  dir?: string;
  command: string[];
  terminal: boolean; // its tool runs in the person's terminal
}
export const newWorktree = (repository: string, branch: string, go = false) => send<HomeTree>('POST', '/api/home/worktrees', { body: { repository, branch, go }, background: true, headers: headers() });
// a copy in the person's own account: the one thing home writes on a forge
export const forkRepository = (repository: string, go = false) => send<{ from: string; to: string }>('POST', '/api/home/forks', { body: { repository, go }, background: true, headers: headers() });
// a command that the checkout's own files give; a request names it by its id
export interface HomeRecipe {
  id: string;
  what: 'start' | 'stop' | 'install' | 'build' | 'test';
  command: string[];
  in: string; // a folder of the checkout, '' for its own
  from: string;
  does?: string; // a package script's own text
}
export const getRecipes = (repository: string, dir: string) => get<{ recipes: HomeRecipe[] }>('/api/home/recipes', { query: { repository, dir }, background: true, headers: headers() });
export const runRecipe = (repository: string, dir: string, id: string) => send<HomeRecipe>('POST', '/api/home/recipes', { body: { repository, dir, id }, background: true, headers: headers() });
export interface HomeDone {
  repository: string;
  dir: string;
  branch: string;
  ignored: string[];
}
export const doneWorktrees = () => get<{ worktrees: HomeDone[] }>('/api/home/tidy', { background: true, headers: headers() });
export const removeWorktrees = (dirs: string[]) => send<{ worktrees: HomeDone[] }>('POST', '/api/home/tidy', { body: { dirs }, background: true, headers: headers() });

export interface HomeHit {
  repository: string;
  id: string;
  address: string; // a full one, else what a person calls it
  title: string;
  status: 'open' | 'closed';
  updated: string;
}

export interface HomeResults {
  issues: HomeHit[];
  total: number;
  missing: HomeRepository[]; // not searched, with the reason
  no_board?: number;
  left?: number; // not read yet: asked again
  comments?: number; // issues whose comments are not read yet
}

// what the person has read: the ids of the events they saw. It is kept on this
// computer, beside their settings
export const markRead = (issues: { repository: string; id: string; events: string[] }[]) => send<object>('POST', '/api/home/read', { body: { issues }, background: true, headers: headers() });

// one filter over every board, 50 answers at a time
export const searchHome = (filter: string, offset: number, signal: AbortSignal) => get<HomeResults>('/api/home/search', { query: { filter, offset }, background: true, headers: headers(), signal });

export interface HomeIssue {
  repository: string;
  id: string;
  address?: string;
  number?: string;
  shown_title: string;
  status: 'open' | 'closed';
  labels: string[];
  forges?: Forge[];
  author: Person;
  created_at: string;
  events: IssueEvent[] | null;
  branch?: string; // the name that a branch for it gets
  read?: boolean; // its repository has no board: it was read on its forge
  later?: string; // its comments are not read yet
}

// how the API names an issue: its id in a repository of the list, as not
// each issue has an address
export const nameInHome = (x: { repository: string; id: string }) => `${x.repository}#${x.id}`;
export const getHomeIssue = (name: string) => get<HomeIssue>('/api/home/issue', { query: { name }, background: true, headers: headers() });
