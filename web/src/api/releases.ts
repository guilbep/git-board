// Releases (docs/rewrite/api.md, routes 43 to 48; tools/ship): what
// runs where, the releases, a release's page and its record's writes, and
// the jobs that move releases (cut, promote, deploy, rollback), one at a
// time in the background, each step a `release` event. A write while a
// job runs answers 409 busy.
import { enc, get, send } from './http.ts';

export interface ReleaseVersion {
  major: number;
  minor: number;
  patch: number;
  rc: number; // 0: a final
  pre?: string; // a label other than rc, sync in v1.4.20-sync.8: listed, never cut
}

export interface ReleaseTag {
  name: string; // v1.4.20, v1.4.20-rc.2
  commit: string;
  message: string;
  version: ReleaseVersion;
  date: string;
}

// a commit that touched an overlay
export interface OverlayChange {
  commit: string;
  author: string;
  version: string;
  date: string;
}

export interface TargetState {
  name: string; // enack8s; with the registry's host when two targets share one
  repo: string;
  path: string; // the overlay's directory
  deployed: { commit: string; version: string; images: Record<string, { tag: string; digest: string }>; chart: string }; // commit "": not adopted
  since: OverlayChange | null; // the overlay's newest commit
}

export interface EnvState {
  name: string;
  role: 'follow' | 'candidate' | 'last' | ''; // "": before the followed one
  targets: TargetState[];
  commit: string; // the targets' when they agree
  version: string; // the targets' when they agree
  split: boolean; // targets run different commits
  adopted: boolean; // every target has git-board/commit
  behind: string[]; // follow only: subjects of the trunk's merges it doesn't run
}

export interface ReleaseRecord {
  id: string;
  commit: string;
  previous: string; // the previous final's tag
  artifacts: { image: string; registry: string; digest: string }[];
  chart: { version: string; digest: string };
  assets: { name: string; sha256: string }[] | null; // the archives published with the tag, binaries only
  notes: string; // markdown
  comments: { author: string; message: string; date: string }[];
  yanked: string; // the reason, "" when not
  author: string;
  created: string;
  named: ReleaseNamed[] | null; // how each tag on its commit came to exist (ADR 0024)
  published: ReleasePublished[] | null; // each artifact at each place, the create's first
  scans?: ReleaseScan[] | null; // what a scan found in each image, the latest of each digest
}

// ReleaseScan: the findings that have a fix in an image, by severity
// (CRITICAL, HIGH, MEDIUM, LOW), as the cut's scan counted them.
export interface ReleaseScan {
  image: string;
  digest: string;
  tool: string; // trivy
  counts: Record<string, number>;
  at: number; // unix seconds
}

// ReleaseNamed: how a tag came to exist. A forge's release brings where it
// is, and its account and date there (unix seconds).
export interface ReleaseNamed {
  tag: string;
  source: 'cut' | 'forge' | 'tag';
  forge?: string; // the project's key: github.com/owner/repo
  url?: string;
  author?: string;
  date?: number;
}

// ReleasePublished: one artifact at one place.
export interface ReleasePublished {
  type: string; // image, chart, archive, npm, ...
  name: string;
  version?: string;
  digest?: string;
  place: string; // a registry, "forge", "chart"
  url?: string;
  built?: boolean;
  sigs?: ReleaseSignature[] | null; // one per writer
}

// ReleaseSignature: a writer's signature of a published line. A release's
// page alone names its signer, as the base branch's signers file does:
// none when the signature doesn't verify there (ADR 0024, section 7).
export interface ReleaseSignature {
  by: string; // the writer, a person's id
  sig: string;
  built?: boolean; // the signer built the artifact from the commit
  signer?: string;
}

export interface ReleaseRow {
  tag: ReleaseTag;
  names: string[]; // every release tag on its commit, newest first
  record: ReleaseRecord | null; // null until reconciled
  runsIn: string[]; // environments running its commit
  beforeGitBoard: boolean; // its tag wasn't cut by git-board (no " (git-board)" in its subject)
  missing?: string[] | null; // what its project expects and its record lacks (ADR 0024)
}

export interface ReleaseStep {
  name: string;
  detail: string;
  state: 'running' | 'done' | 'failed';
}

export interface ReleaseJob {
  kind: 'deploy' | 'cut' | 'promote' | 'rollback' | 'finish';
  subject: string; // dev, v1.0.1-rc.1 to stage, prod to v1.0.0, the rc promoted, a cut's tag
  state: 'running' | 'done' | 'failed';
  error?: string;
  code?: 'taken' | 'older' | 'not-adopted'; // a failed job's
  tag?: string; // the tag a cut or promote pushed or tried, once known
  steps: ReleaseStep[]; // each once, as last reported
  started_at: string;
  ended_at?: string;
}

export interface Releases {
  enabled: boolean;
  remote: string; // the authority remote, [release] remote (origin)
  repo: string; // its repository, host/owner/name
  trunk: string; // the trunk branch (dev)
  environments: EnvState[];
  binaries: string[]; // [release] binaries: a cut builds and publishes their archives
  tagBuilds?: string[]; // the trunk's CI files that build on a tag (ADR 0024)
  argocd?: boolean; // [release] argocd is set: getDeployments has something to say
  releases: ReleaseRow[]; // newest first
  job: ReleaseJob | null; // running, or the last one
  proposals: Proposal[]; // the commits the overlays not adopted run, proposed
}

export interface DraftIssue {
  number: string; // CO2-3075, #2518
  title: string;
  kind: string;
  merge: string;
  open?: boolean; // still open: a merge can be a part of the work
  breaking?: boolean; // it has the label
  toDo?: string; // a breaking one's, as its commits say
}

export interface Draft {
  from: string; // the followed environment's commit, else the trunk's head
  fromVersion: string;
  undeployed: string[]; // trunk merges after from
  previous: ReleaseTag | null;
  proposed: ReleaseVersion;
  tag: string; // what a cut would push
  issues: DraftIssue[];
  nameless: { commit: string; subject: string; title?: string }[]; // the merges that name no issue
  unlabelled: { number: string; title: string; text: string; merge: string }[]; // breaking as a commit says, with no issue that has the label; number '' for none
  reverted: DraftIssue[]; // named only by what was reverted since: not in the notes
  direct: number; // commits on the trunk without a merge: not read
  notes: string;
  checks: { ok: boolean; text: string; detail: string }[];
}

// ReleaseCheck: a check of the base branch at the release's commit, by
// the signed results that verify.
export interface ReleaseCheck {
  name: string;
  verdict?: 'PASSED' | 'FAILED'; // none: no result verifies at this commit
  proven: boolean;
  signer?: string;
  result?: { at: string } | null;
}

export interface ReleaseDetail {
  row: ReleaseRow;
  issues: DraftIssue[];
  candidates: ReleaseRow[]; // the rc rows of its final, but itself
  tagSigner?: string; // who signed its tag, by the base branch's signers file; "" for no one known
  checks?: ReleaseCheck[] | null; // the base branch's checks at its commit (ADR 0001)
  history: Record<string, (OverlayChange & { target: string })[]>; // environment → its overlays' changes naming this version
}

// the commit an overlay is thought to run, for adopt
export interface Proposal {
  env: string;
  repo: string;
  path: string;
  runs: string;
  commit: string; // "": unknown, to type in
  from: 'tag' | 'label' | 'branch' | '';
}

const tagPath = (tag: string) => `/api/releases/${enc(tag)}`;
const envPath = (env: string) => `/api/environments/${enc(env)}/deploy`;

const releaseRow = (r: ReleaseRow): ReleaseRow => ({
  ...r,
  names: r.names ?? [],
  runsIn: r.runsIn ?? [],
  record: r.record && { ...r.record, artifacts: r.record.artifacts ?? [], comments: r.record.comments ?? [] },
});
const envState = (e: EnvState): EnvState => ({
  ...e,
  behind: e.behind ?? [],
  targets: (e.targets ?? []).map((t) => ({ ...t, deployed: { ...t.deployed, images: t.deployed.images ?? {} } })),
});
const releaseJob = (j: ReleaseJob | null): ReleaseJob | null => j && { ...j, steps: j.steps ?? [] };

// local: what this clone has, at once, without fetching origin and the overlays
export async function getReleases(local = false): Promise<Releases> {
  const r = await get<Partial<Releases>>('/api/releases', { query: { local: local || undefined } });
  return {
    enabled: !!r.enabled,
    remote: r.remote ?? '',
    repo: r.repo ?? '',
    trunk: r.trunk ?? '',
    environments: (r.environments ?? []).map(envState),
    binaries: r.binaries ?? [],
    releases: (r.releases ?? []).map(releaseRow),
    job: releaseJob(r.job ?? null),
    proposals: r.proposals ?? [],
  };
}

// the draft of the next cut: the tag next
// Deployment: what Argo CD says of one overlay (ADR 0024). app is "" when
// no application reads the overlay.
export interface Deployment {
  env: string;
  target: string;
  app: string;
  sync: 'Synced' | 'OutOfSync' | 'Unknown' | '';
  health: 'Healthy' | 'Progressing' | 'Degraded' | 'Suspended' | 'Missing' | 'Unknown' | '';
  behind: boolean; // Argo CD hasn't seen the overlay's newest commit yet
}

export interface Deployments {
  configured: boolean; // [release] argocd is set
  problem: string; // why Argo CD says nothing, "" when it does
  targets: Deployment[];
}

// getDeployments asks Argo CD, read-only, what really runs: after the
// page shows, never in its way.
export function getDeployments(): Promise<Deployments> {
  return get<Deployments>('/api/deployments');
}

export async function getDraft(final = false): Promise<Draft> {
  const d = await get<Draft>(tagPath('next'), { query: { final: final || undefined } });
  return { ...d, undeployed: d.undeployed ?? [], issues: d.issues ?? [], nameless: d.nameless ?? [], unlabelled: d.unlabelled ?? [], reverted: d.reverted ?? [], direct: d.direct ?? 0, checks: d.checks ?? [] };
}

export async function getRelease(tag: string): Promise<ReleaseDetail> {
  const d = await get<ReleaseDetail>(tagPath(tag));
  const history = Object.fromEntries(Object.entries(d.history ?? {}).map(([env, h]) => [env, h ?? []]));
  return { row: releaseRow(d.row), issues: d.issues ?? [], candidates: (d.candidates ?? []).map(releaseRow), history };
}

// version: the final form (1.4.20), "" the draft's; the rc number is the
// server's. commit, notes: "" the draft's
export interface CutRequest {
  version?: string;
  final?: boolean;
  hotfix?: boolean;
  commit?: string;
  notes?: string;
  deploy?: boolean;
}

export async function cutRelease(c: CutRequest): Promise<ReleaseJob> {
  return releaseJob(await send<ReleaseJob>('POST', '/api/releases', { body: c }))!;
}

export async function promoteRelease(tag: string): Promise<ReleaseJob> {
  return releaseJob(await send<ReleaseJob>('PATCH', tagPath(tag), { body: { state: 'promoted' } }))!;
}

// tag "": the trunk's head, to the followed environment only
// finishRelease makes sure of what a release lacks, as `git-board release
// cut <tag>` does: no tag made, no environment moved.
export async function finishRelease(tag: string): Promise<ReleaseJob> {
  return releaseJob(await send<ReleaseJob>('PATCH', tagPath(tag), { body: { state: 'finished' } }))!;
}

export async function deployEnvironment(env: string, tag = ''): Promise<ReleaseJob> {
  return releaseJob(await send<ReleaseJob>('POST', envPath(env), { body: tag ? { tag } : {} }))!;
}

// a rollback is a deploy of an older tag, with a reason
export async function rollbackEnvironment(env: string, tag: string, reason: string): Promise<ReleaseJob> {
  return releaseJob(await send<ReleaseJob>('POST', envPath(env), { body: { tag, reason } }))!;
}


// the overlays adopt the commits they run: a PATCH of the release they
// run (the first's, as the server takes every proposal sent)
export function adoptOverlays(proposals: Proposal[]): Promise<object> {
  return send('PATCH', tagPath(proposals[0]?.runs || 'next'), { body: { adopt: proposals } });
}

export function setReleaseNotes(tag: string, notes: string): Promise<object> {
  return send('PATCH', tagPath(tag), { body: { notes } });
}

export function commentRelease(tag: string, body: string): Promise<object> {
  return send('POST', `${tagPath(tag)}/comments`, { body: { body } });
}

export function yankRelease(tag: string, reason: string): Promise<object> {
  return send('PATCH', tagPath(tag), { body: { state: 'yanked', reason } });
}

// Discovered is what the repository's files say of a [release] table: a
// part not found is empty, notes say where each part comes from, missing
// what the files do not tell.
export interface Discovered {
  environments: string[] | null;
  checks: string;
  images: { name: string; context: string }[] | null;
  chart_path: string;
  prepare: string;
  remote: string; // another remote, when the configured one refuses a push
  deploy: { repo: string; path: string; registry: string }[] | null;
  binaries: string[] | null;
  notes: string[] | null;
  missing: string[] | null;
}

export function discoverRelease(): Promise<Discovered> {
  return get('/api/releases/discover');
}
