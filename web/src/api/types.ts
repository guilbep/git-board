// The nouns of v2's API (docs/rewrite/api.md), as the CLI's --json prints
// them. Types only: node's tests import them freely.
import type { Looks } from '../design/looks.ts';

// A page of a list: GET /api/issues. next is absent on the last page.
export interface Page<T> {
  items: T[];
  total: number;
  next?: string;
}

export interface Items<T> {
  items: T[];
}

// a person, as `me --json`
export interface Person {
  id: string;
  name: string;
  login?: string;
  avatar_url?: string;
}

// one user on one forge server
export interface Account {
  server: string;
  id: string;
  login: string;
}

// a person in Settings › People: its own name and accounts; shown_as is
// the person every list shows it as, when it shares an account with them
export interface ListedPerson extends Person {
  accounts: Account[];
  shown_as?: string;
  you?: boolean;
}

export interface Everyone {
  items: ListedPerson[];
  servers: string[]; // where an account can be found by its login
}

// where an issue is on a forge
export interface Forge {
  name: string; // GitHub, GitLab, or the host
  url: string;
  number?: string;
  left?: string; // why the last sync left it out (an issue's page alone)
  conflict?: boolean; // a value here stands over an edit made there (idem)
  came_in?: number; // the changes the last whole sync brought into it from there (idem)
}

// an issue, as `ls --json`, and its version
export interface Issue {
  id: string;
  title: string;
  shown_title: string; // the title the board shows
  status: string; // open or closed
  labels: string[];
  inherited?: string[]; // from the project's [roles], for the roles it doesn't set
  github_url?: string;
  forges?: Forge[];
  opened_by?: string; // who opened it, by name
  number?: string; // its project number, CO2-3075
  counted?: boolean; // the project numbers its issues
  updated_at: string;
  created_at: string;
  closed_at?: string;
  comments: number;
  version: string;
}

// a comment's review metadata (M6, the cycle's)
export interface Review {
  path?: string;
  line?: number;
  side?: 'old' | 'new';
  commit?: string;
  pr?: string;
  reply_to?: string;
  state?: 'APPROVE' | 'REQUEST_CHANGES' | 'COMMENT';
  resolved?: boolean;
  branch?: string;
  outdated?: boolean;
  head_line?: number;
  text?: string;
}

export interface TextVersion {
  id?: string;
  author: Person;
  at: string;
  body: string;
  html?: string;
  seal?: Seal;
}

// one item of a thread: created (the description), comment, labels,
// status, title
// who signed a change: good is its author's own key, or their agent's
export interface Seal {
  state: 'good' | 'unlisted' | 'bad' | 'none';
  by?: string;
  agent?: string;
  why?: string;
}

export interface IssueEvent {
  kind: 'created' | 'comment' | 'labels' | 'status' | 'title' | 'version' | 'unknown';
  id: string; // created, comment: the comment's id in the routes
  author: Person;
  at: string;
  body?: string;
  html?: string;
  edited?: boolean;
  history?: TextVersion[];
  pending?: string[]; // the forges the next sync takes this change to
  edit_pending?: string[];
  edit_was?: string;
  added?: string[];
  removed?: string[];
  status?: 'open' | 'closed';
  title?: string;
  was?: string;
  meta?: Record<string, string>;
  meta_history?: { id: string; author: Person; at: string; meta: Record<string, string> }[];
  review?: Review;
  seal?: Seal; // none where nobody of the project can sign
}

// a thread, as `show --json`, and its version
export interface Thread extends Issue {
  address?: string; // its full address: github.com/guilbep/git-board#222
  markdown?: string; // a Markdown link to it that holds its id, to copy
  tag: string; // the version, and what the thread shows besides its log: asked again with it
  author: Person;
  edited_at: string;
  participants: Person[] | null;
  events: IssueEvent[];
  kept_off?: string[]; // the forges that did not get all of it: something came from a project that is not public
}

// a log entry, as `log --json`
export interface LogEntry {
  at: string;
  author: Person;
  kind: string; // created, comment, edit, title, state, labels
  id: string;
  target?: string;
  title?: string;
  was?: string;
  state?: string;
  added?: string[];
  removed?: string[];
  body?: string;
}

export interface Undone {
  issue: string;
  title: string;
  undone: string;
  what: string;
}

export interface FollowState {
  following: boolean;
  reasons: string[];
  set: boolean | null; // what you chose; null: automatic
}

// a label in use, counted among the issues a filter matches
export interface LabelCount {
  label: string;
  field?: string; // status for status:ready; absent for a plain label
  value: string;
  open: number;
  closed: number;
}

// a field and its type: GET /api/fields
export interface FieldConfig {
  type?: string; // select, iteration, person, number, date, issue, text (always, from v2's server)
  single: boolean;
  numeric: boolean;
  options: string[] | null;
  unit?: string;
  current?: string; // an iteration's sprint today
  inherits?: string; // a role's project value
  team?: string[]; // its people, when that is a team ([teams])
  people?: string[]; // who a person field offers
  colors?: Record<string, string>; // a value's color, as the file sets it
}

export type AvatarsMode = 'forge' | 'gravatar' | 'none';

// what the forge lets the person do; the server refuses the rest
export interface ForgeLogin {
  host: string;
  login: string;
  code: boolean; // see what the code says
  fields: boolean; // set the fields: they push, or have a role
  push: boolean;
  write: boolean; // issues and comments
  library?: boolean; // the server has more boards, at /
}

export interface MeResponse {
  me: Person | null;
  avatars: AvatarsMode;
  login?: ForgeLogin; // on a server where people log in at the forge
  looks?: Looks; // for who is at the server's computer
}

export interface BoardInfo {
  git_dir: string;
  dir: string;
  version: string;
  datastore: { name: string; where: string };
  experimental: string[];
  // this clone opened with no board, and the server pulled origin's, or
  // couldn't (ADR 0023, section 7)
  first_pull?: { remote: string; issues: number; error?: string; refused?: boolean };
}

// the inbox, as `status --json`
export interface InboxRow {
  issue: Issue;
  reasons: string[];
  news: string[];
  who: Person[];
  latest: string;
  first: string;
}

export interface InboxResponse {
  me: { id: string; login: string };
  assigned: Issue[];
  opened: InboxRow[];
  follows: InboxRow[];
}

// .git-board.toml
export interface ConfigFile {
  schema_version: number;
  path: string;
  version: string;
  exists: boolean;
  text: string;
  keys: { key: string; value: string }[];
  problems: { table: string; message: string }[];
}

export interface Datastore {
  name: string; // git, Markdown files, PostgreSQL
  where: string;
  replica: boolean; // pulled and pushed (git)
  counter: boolean; // hands out project numbers
}

export interface Copied {
  to: string;
  entities: number;
  counter: boolean;
}

// sync: the forges, the remotes, the run
export interface SyncForge {
  name: string;
  kind: string; // github, gitlab, forgejo
  project: string;
  host: string;
  login?: string;
  sync: boolean;
  way: string; // push (a backup), pull (read-only), or both
  discovered?: boolean; // found in origin's URLs, no [forges] table
  read_at?: string; // when this clone last read its issues
}

export interface SyncStep {
  name?: 'pull' | 'forges' | 'project' | 'push'; // a whole sync's step
  state?: 'running' | 'done' | 'skipped' | 'failed';
  forge?: string;
  way?: string;
  what?: string; // created, updated, linked, posted, pushed, warning, waiting, left, held, kept, note
  issue?: string;
  line?: string;
  done?: number;
  total?: number;
  part?: SyncPart; // the part an issue counts in
  title?: string; // the issue's forge number and title, "#12 Export CSV"
}

// the parts of a sync, which a person picks after a check: a part left
// out is left for the next sync
export type SyncPart = 'pull-changes' | 'pull-new' | 'create' | 'send';

// how many of one thing a run did on one forge, one way: a write
// (create-comment…), an issue pulled or pushed, or a warning of one
// reason; its first few as examples
export interface SyncTally {
  forge?: string;
  way?: string;
  what: string;
  n: number;
  examples: SyncStep[];
}

export interface SyncRequest {
  scope: 'forges' | 'all' | 'copies';
  way?: 'sync' | 'pull' | 'push';
  forges?: string[];
  remote?: string;
  dry_run?: boolean;
  allow_create?: boolean;
  only?: SyncPart[]; // the parts a sync runs, absent for every one
  issue?: string; // one issue alone, by id: scope forges only
}

// what a run would send (app.Sending, numbers and all), in the command
// line's words, which the page shows
export interface Sending {
  id: string; // POST /api/sync's confirm, once
  unknown?: string; // why it can't be listed
  words: SendingWords;
}

export interface SendingWords {
  places: SendingPlace[];
  left: string[]; // a line for each forge that couldn't be read
  git?: SendingPlace; // the push that comes last
  question: string;
}

export interface SendingPlace {
  where: string;
  readers: string; // who may read it there, '' for the Project
  says: string[];
  writes: string[]; // the first ones, a line each
  more: number;
  note?: string;
}

export interface SyncRun {
  id: string;
  scope: 'forges' | 'all' | 'copies';
  way: 'sync' | 'pull' | 'push';
  dry_run: boolean;
  started_at: string;
  ended_at?: string;
  // asks: it looked at what it would send, wrote nothing, and waits for a
  // yes to sending
  state: 'running' | 'done' | 'failed' | 'stopped' | 'asks';
  checking?: boolean; // at that look, or ended there: nothing was written
  sending?: Sending; // the summary, once the run asks
  unsent?: string[]; // what it left for the next question, a line each
  steps: SyncStep[]; // what a person reads whole: notes, holds, waits, a whole sync's steps
  tallies: SyncTally[];
  current?: SyncStep; // the page's own: the last count heard
  report?: { created: number; updated: number; unchanged: number; posted: number; pushed: number; restored?: number };
  only?: SyncPart[]; // the parts it writes, empty for every one
  issue?: string; // the one issue it syncs, its full id
  parts?: Partial<Record<SyncPart, SyncStep[]>>; // each part's issues, every one: GET /api/sync's alone
  error?: string;
}

export interface SyncStatus {
  forges: SyncForge[];
  remotes: string[];
  run: SyncRun | null;
  alone?: boolean; // this clone reads the forges by itself
  logins?: BadLogin[]; // the tokens the server knows bad: absent when every one is good or unknown
}

// a forge's posting token that the forge refused, or that is missing on a
// forge of .git-board.toml (the server's look at startup, after a login,
// on a 401)
export interface BadLogin {
  forge: string;
  kind: string;
  host: string;
  login?: string;
  state: 'refused' | 'missing';
  reason?: string;
  source?: string;
  device?: boolean; // a login in the browser fixes it
}

export interface Ahead {
  receive: number;
  send: number;
}

export interface RemoteResult {
  remote: string;
  action: 'fetch' | 'pull' | 'push';
  note?: string;
  issues?: Ahead;
  people?: Ahead;
  releases?: Ahead; // release records
}

// a board started over between this clone and a remote (route 75): take,
// this clone takes the remote's board; give, the remote takes this
// clone's. The old board is kept in the bundle at backup.
export interface StartOverReport {
  remote: string;
  way: 'take' | 'give' | 'empty';
  deleted: number; // refs deleted, or moved to the remote's
  backup?: string;
  me: boolean; // board.me was unset: its person is gone
  warn?: string; // the publish guard's warning of a give
}

export interface Numbered {
  where?: string;
  numbered: number;
}

export interface UploadStatus {
  enabled: boolean;
  where?: string;
}

// a change event: GET /api/events
export interface ChangeEvent {
  kind: 'issue' | 'person' | 'config' | 'config-error' | 'me' | 'inbox' | 'sync' | 'progress' | 'release' | 'cycle'; // cycle: what this clone keeps of an issue's security step
  id?: string;
  error?: string; // config-error: why .git-board.toml, edited by hand, does not open
  version?: string;
  by?: string;
  step?: SyncStep;
  tallies?: SyncTally[]; // progress: the run's tallies so far
  issue?: string;
}
