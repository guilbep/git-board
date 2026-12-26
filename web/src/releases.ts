// The words of the Releases page (pages/ReleasesPage.vue,
// components/ReleaseJob.vue, api/board.ts Releases): environment marks,
// releases grouped by version, the alerts' sentences, a job's steps; and
// of a release's page and its dialogs (ReleasePage.vue, CutReleaseDialog,
// RollbackDialog): the cut's tag and label, the checks, rollback targets.
// Pure, no "@/" imports: node runs releases.test.ts on it.
import type { Deployment, Draft, EnvState, ReleaseCheck, ReleasePublished, ReleaseScan, ReleaseJob, ReleaseRow, ReleaseStep, ReleaseVersion, TargetState } from './api/releases.ts';

// a tag the cut and promote flows know: v1.4.20, v1.4.20-rc.2. ParseTag
// also lists another label, v1.4.20-sync.8 (ReleaseVersion.pre)
export const tagPattern = /^v(\d+)\.(\d+)\.(\d+)(?:-rc\.(\d+))?$/;

// prod black, stage canard, dev outlined; off: not there
export type EnvMark = 'prod' | 'stage' | 'dev' | 'off';

export function envMark(role: EnvState['role'], here: boolean): EnvMark {
  if (!here) return 'off';
  return role === 'last' ? 'prod' : role === 'candidate' ? 'stage' : 'dev';
}

export interface VersionGroup {
  version: string; // 1.4.20
  final?: ReleaseRow;
  candidates: ReleaseRow[];
}

// groupReleases: a group per version, in the rows' order (newest first),
// its candidates under it
export function groupReleases(rows: ReleaseRow[]): VersionGroup[] {
  const groups = new Map<string, VersionGroup>();
  for (const r of rows) {
    const v = r.tag.version;
    const version = `${v.major}.${v.minor}.${v.patch}`;
    let g = groups.get(version);
    if (!g) groups.set(version, (g = { version, candidates: [] }));
    if (v.rc) g.candidates.push(r);
    else g.final = r;
  }
  return [...groups.values()];
}

// behindText: "Runs 2 merges behind the dev branch", for the followed
// environment; trunk: the trunk's name (Releases.trunk), else the
// environment's, which is named after it (dev)
export function behindText(env: EnvState, trunk = env.name): string {
  const n = env.behind.length;
  return `Runs ${n} merge${n === 1 ? '' : 's'} behind the ${trunk} branch`;
}

// byVersion: the targets, the highest version first: in a split, the one a
// deploy already moved (deploys only move forward). A release tag is above
// anything else, a final above its candidates. ponytail: two versions that
// aren't release tags (dev's 1.4.21-dev.3.gabc counts from the last tag,
// so it doesn't order) go by the overlay changed last
export function byVersion(targets: TargetState[]): TargetState[] {
  const rank = (t: TargetState) => {
    const m = tagPattern.exec(t.deployed.version);
    return m ? [1, +m[1]!, +m[2]!, +m[3]!, m[4] ? +m[4] : Infinity] : [0, t.since ? Date.parse(t.since.date) : 0];
  };
  const cmp = (a: number[], b: number[]) => a.reduce((d, x, i) => d || x - (b[i] ?? 0), 0);
  return [...targets].sort((a, b) => cmp(rank(b), rank(a)));
}

// newest: the newest of the targets' overlay changes, null when none
export function newest(targets: TargetState[]): TargetState['since'] {
  return targets.reduce<TargetState['since']>((n, t) => (t.since && (!n || Date.parse(t.since.date) > Date.parse(n.date)) ? t.since : n), null);
}

// runs: what a target runs, as said: its version, else its commit
export const runs = (t: TargetState): string => t.deployed.version || t.deployed.commit.slice(0, 7) || 'no known commit';

const counts = ['no', 'one', 'two', 'three', 'four', 'five'];

// splitParts: the split alert, its bold sentence and the rest: "prod runs
// two releases.", "enack8s is on v1.4.20, openshift still on v1.4.19."
// ponytail: a clause per target; three targets, two of them moved, read
// "b still on" the new one too
export function splitParts(env: EnvState): [string, string] {
  const [lead, ...rest] = byVersion(env.targets);
  if (!lead) return ['', ''];
  const n = new Set(env.targets.map(runs)).size;
  const parts = [`${lead.name} is on ${runs(lead)}`, ...rest.map((t) => `${t.name} still on ${runs(t)}`)];
  return [`${env.name} runs ${counts[n] ?? n} releases.`, `${parts.join(', ')}.`];
}

export const splitText = (env: EnvState): string => splitParts(env).join(' ').trim();

// promotion: what the environment at i may promote, a candidate in the one
// before last, to the last as its final; null when nothing, or the last
// runs that final already
export function promotion(envs: EnvState[], i: number): { tag: string; final: string; to: string } | null {
  const e = envs[i];
  const last = envs[i + 1];
  const rc = tagPattern.exec(e?.version ?? '')?.[4];
  if (!e || e.role !== 'candidate' || last?.role !== 'last' || e.split || !rc) return null;
  const final = e.version.slice(0, -`-rc.${rc}`.length);
  return last.version === final ? null : { tag: e.version, final, to: last.name };
}

// stepState: a step as the plan list shows it. The server reports a step
// when it starts, so a step not reported yet is todo; a failed job's last
// step carries its failure, even one that failed between steps.
export function stepState(job: ReleaseJob | undefined, i: number): 'done' | 'now' | 'todo' | 'failed' {
  const step = job?.steps[i];
  if (!job || !step) return 'todo';
  if (step.state === 'failed' || (job.state === 'failed' && i === job.steps.length - 1)) return 'failed';
  return step.state === 'running' ? 'now' : 'done';
}

// stepLabel: what a job's step did, as the plan list says it: the engine
// names a step after an image, chart, tag, record, or "<env> on <repo>".
// Done, it says what was done; running or failed, what it is about.
export function stepLabel(s: ReleaseStep, names: Record<string, string> = {}): string {
  const done = s.state === 'done';
  const on = /^(\S+) on (.+)$/.exec(s.name);
  if (on) return `Pointing ${on[1]} at it (${names[on[2]!] ?? on[2]})`;
  switch (s.name) {
    case 'tag':
      return done ? `Tag ${s.detail.replace(/^pushed /, '')} pushed` : 'Tag';
    case 'chart':
      return done ? 'Chart packaged' : 'Chart';
    case 'record':
      return done ? 'Release record written' : 'Release record';
    case 'build':
      return done ? `Archives built (${s.detail})` : 'Archives';
    case 'publish':
      return done ? 'Published on GitHub' : 'GitHub release';
    case 'scan':
      return done ? `Images scanned (${s.detail})` : 'Scan';
  }
  if (/\s/.test(s.name)) return s.name; // no image name has a space: a step this page doesn't know
  if (!done) return `Image ${s.name}`;
  return s.detail.startsWith('reused ') ? `Image ${s.name} ready` : `Image ${s.name} built and pushed`;
}

const doing = { deploy: 'Deploying', cut: 'Cutting', promote: 'Promoting', rollback: 'Rolling back', finish: 'Finishing' };
const did = { deploy: 'Deployed', cut: 'Cut', promote: 'Promoted', rollback: 'Rolled back', finish: 'Finished' };
const what = { deploy: 'deploy', cut: 'cut', promote: 'promotion', rollback: 'rollback', finish: 'finish' };

// jobTitle: "Deploying dev", "Rolled back prod to v1.4.19", "The cut of
// v1.4.20 stopped"
export function jobTitle(j: ReleaseJob): string {
  const s = j.subject || 'a release';
  if (j.state === 'running') return `${doing[j.kind]} ${s}`;
  if (j.state === 'done') return `${did[j.kind]} ${s}`;
  return `The ${what[j.kind]} of ${s} stopped`;
}

// cutLabel: the cut dialog's button, "Cut v1.4.20-rc.3 and deploy to stage"
export function cutLabel(d: Draft, deploy: boolean, env: string): string {
  return `Cut ${d.tag}${deploy ? ` and deploy to ${env}` : ''}`;
}

// checkIcon: a check's mark: held, failed, or undefined: left to the
// action itself, which checks it then
export function checkIcon(ok: boolean | undefined): { name: 'check' | 'error' | 'info'; cls: string } {
  if (ok === undefined) return { name: 'info', cls: '' };
  return ok ? { name: 'check', cls: 'gb-state-ok' } : { name: 'error', cls: 'gb-state-warn' };
}

// nextTag: what a cut of version (1.4.20) pushes, as the engine's tagFor:
// the final, or one candidate past the highest taken; "" for a version
// that isn't M.m.p
export function nextTag(version: string, final: boolean, rows: ReleaseRow[]): string {
  const m = /^v?(\d+\.\d+\.\d+)$/.exec(version.trim());
  if (!m) return '';
  if (final) return `v${m[1]}`;
  const rc = rows.reduce((n, r) => (finalOf(r.tag.version) === m[1] && !r.tag.version.pre ? Math.max(n, r.tag.version.rc) : n), 0);
  return `v${m[1]}-rc.${rc + 1}`;
}

// finalOf: a version's final, as said: 1.4.20
export const finalOf = (v: ReleaseVersion): string => `${v.major}.${v.minor}.${v.patch}`;

// takenOf: what of version is cut already: its candidates (rc.1, rc.2),
// which a candidate's number goes past; for a final, the final itself,
// which can't be cut again
export function takenOf(version: string, final: boolean, rows: ReleaseRow[]): string[] {
  const v = version.trim().replace(/^v/, '');
  const of = rows.filter((r) => finalOf(r.tag.version) === v);
  if (final) return of.filter((r) => !r.tag.version.rc).map((r) => r.tag.name);
  return of.filter((r) => r.tag.version.rc && !r.tag.version.pre).map((r) => `rc.${r.tag.version.rc}`).reverse();
}

// draftGaps: what whoever cuts should look at in a draft: the issues that
// are still open, the merges that name none, what is breaking without the
// label, what was reverted, and how many commits are not read
export function draftGaps(d: Draft): { says: string; items: string[] }[] {
  const open = d.issues.filter((i) => i.open).map((i) => `${i.number} ${i.title}`);
  const nameless = d.nameless.map((m) => `${sha7(m.commit)} ${m.title || m.subject}`);
  const gaps = [
    { says: `${plural(open.length, 'issue')} still open:`, items: open },
    { says: nameless.length === 1 ? '1 merge names no issue, so the notes leave it out:' : `${nameless.length} merges name no issue, so the notes leave them out:`, items: nameless },
    { says: 'Breaking, but its issue has no `breaking` label, so the version does not count it:', items: (d.unlabelled ?? []).map((u) => `${sha7(u.merge)} ${u.number ? `${u.number} ${u.title}: ` : ''}${u.text}`) },
    { says: 'Reverted since, so not in the notes:', items: (d.reverted ?? []).map((i) => `${sha7(i.merge)} ${i.number} ${i.title}`) },
  ].filter((g) => g.items.length);
  if (d.direct) {
    const one = d.direct === 1;
    gaps.push({ says: `${plural(d.direct, 'commit')} made on the trunk without a merge (a squash, say) ${one ? 'is' : 'are'} not read: look at ${one ? 'it' : 'them'}, and add to the notes what they miss.`, items: [] });
  }
  return gaps;
}

const list = new Intl.ListFormat('en', { type: 'conjunction' });

// proposal: why the draft proposes its version
function proposal(d: Draft): string {
  const n = d.issues.length;
  const p = d.previous?.version;
  if (!p) return `Proposed: ${finalOf(d.proposed)}, the first release.`;
  if (d.proposed.major !== p.major) return 'Proposed: a major, because an issue is labelled breaking.';
  if (d.proposed.minor !== p.minor) return `Proposed: a minor, because ${n === 1 ? 'its issue' : 'one of the issues'} is a feat.`;
  if (!n) return 'Proposed: a patch, since no merge names an issue.';
  return `Proposed: a patch, because ${n === 1 ? 'its one issue isn’t' : `none of the ${n} issues is`} a feat.`;
}

// cutHint: the cut dialog's hint, around its bold tag: "Proposed: a patch,
// because none of the 5 issues is a feat. The tag will be", "v1.4.20-rc.3",
// ": rc.1 and rc.2 are taken."; tag "": the version typed isn't M.m.p
export function cutHint(d: Draft, tag: string, taken: string[], final: boolean): [string, string, string] {
  if (!tag) return [`${proposal(d)} A version is three numbers, like ${finalOf(d.proposed)}.`, '', ''];
  if (final && taken.length) return [`${proposal(d)} The tag`, tag, ' is cut already: choose another version.'];
  return [`${proposal(d)} The tag will be`, tag, taken.length ? `: ${list.format(taken)} ${taken.length === 1 ? 'is' : 'are'} taken.` : '.'];
}

// older: v before w, as SemVer has it: a final after its candidates, equal
// versions not older. Two labels go by byte order (rc before sync), then by number.
export function older(v: ReleaseVersion, w: ReleaseVersion): boolean {
  const rank = (x: ReleaseVersion) => [x.major, x.minor, x.patch, x.rc ? 0 : 1];
  const a = rank(v);
  const b = rank(w);
  const i = a.findIndex((x, j) => x !== b[j]);
  if (i >= 0) return a[i]! < b[i]!;
  const l = (x: ReleaseVersion) => x.pre || 'rc';
  return l(v) !== l(w) ? l(v) < l(w) : v.rc < w.rc;
}

// olderFinals: what env can roll back to: the finals before what it runs
// (the target ahead, in a split), yanked ones aside, newest first. Running
// what isn't a release tag, every final.
export function olderFinals(env: EnvState, rows: ReleaseRow[]): ReleaseRow[] {
  const now = rows.find((r) => r.tag.name === byVersion(env.targets)[0]?.deployed.version)?.tag.version;
  return rows.filter((r) => !r.tag.version.rc && !r.record?.yanked && (!now || older(r.tag.version, now)));
}

// bump: what v is to the final before it: a major, minor or patch release;
// "" without one
export function bump(prev: ReleaseVersion | null | undefined, v: ReleaseVersion): 'major' | 'minor' | 'patch' | '' {
  if (!prev) return '';
  return v.major !== prev.major ? 'major' : v.minor !== prev.minor ? 'minor' : 'patch';
}

// registryName: a registry as said: ghcr.io/epfl-enac/co2-calculator →
// ghcr. ponytail: its host without the top-level domain; a host without a
// dot (localhost:5000) stays whole
export const registryName = (r: string): string => (r.split('/')[0] ?? r).replace(/\.[^.:]+$/, '');

// repoName: a repository's URL's last part, without .git:
// git@github.com:EPFL-ENAC/enack8s-app-config.git → enack8s-app-config
export const repoName = (url: string): string => url.replace(/(\.git)?\/*$/, '').split(/[/:]/).at(-1) ?? '';

// releaseBadge: "Candidate · in stage", "Release · in prod", "Yanked".
// "Pre-release" is for a tag with another label than rc, which no cut made.
export function releaseBadge(r: ReleaseRow): { text: string; cls: string } {
  if (r.record?.yanked) return { text: 'Yanked', cls: 'gb-rel-badge-yanked' };
  const where = r.runsIn.length ? ` · in ${list.format(r.runsIn)}` : '';
  if (r.tag.version.pre) return { text: `Pre-release${where}`, cls: 'epfl-badge-tertiary' };
  return r.tag.version.rc ? { text: `Candidate${where}`, cls: 'epfl-badge-tertiary' } : { text: `Release${where}`, cls: 'epfl-badge-dark' };
}

// the release pages' small words
export const sha7 = (c: string): string => c.slice(0, 7);
export const plural = (n: number, w: string): string => `${n} ${w}${n === 1 ? '' : 's'}`;
export const releasePath = (tag: string): string => `/releases/${encodeURIComponent(tag)}`;
// an environment mark's classes; dev is the plain outlined one
export const markClass = (m: EnvMark): string[] => ['gb-envmark', m === 'dev' ? '' : `gb-envmark-${m}`];
// repoNames: each config repo's target name (enack8s), for the job steps
// that name the repo
export const repoNames = (envs: EnvState[]): Record<string, string> => Object.fromEntries(envs.flatMap((e) => e.targets.map((t) => [t.repo, t.name])));

// ReleaseSource: how a release's tag came to exist, as its row says it.
export interface ReleaseSource {
  source: 'cut' | 'forge' | 'tag' | '';
  text: string; // Made by: a person, "<account> on github.com", "tag only"
  url?: string; // a forge's release page
  warn?: string; // what the project expects and does not find
}

const rank = { cut: 3, forge: 2, tag: 1 } as const;

// releaseSource reads a row's named lines for its tag: a cut first, then a
// forge's release, then a plain tag. What the project expects and the
// record lacks is said: a release made on a forge is not completed in
// silence.
export function releaseSource(r: ReleaseRow): ReleaseSource {
  const s = source(r);
  const missing = r.missing ?? [];
  if (missing.length) {
    s.warn = `${s.source === 'forge' ? 'Made on the forge' : 'Incomplete'}: this project expects ${missing.join(', ')}, and the record has none. Finish makes them.`;
  }
  return s;
}

function source(r: ReleaseRow): ReleaseSource {
  const n = (r.record?.named ?? []).filter((x) => x.tag === r.tag.name).sort((a, b) => rank[b.source] - rank[a.source])[0];
  if (!n) return { source: '', text: r.beforeGitBoard ? 'before git-board' : (r.record?.author ?? '') };
  switch (n.source) {
    case 'cut':
      return { source: 'cut', text: r.record?.author || 'git-board' };
    case 'forge': {
      const host = (n.forge ?? '').split('/')[0] ?? '';
      const s: ReleaseSource = { source: 'forge', text: `${n.author || 'someone'} on ${host || 'the forge'}` };
      if (n.url) s.url = n.url;
      return s;
    }
    default:
      return { source: 'tag', text: 'tag only' };
  }
}

// ArtifactLine: one artifact at one place, as the release page lists it.
export interface ArtifactLine {
  type: string;
  name: string;
  version: string;
  place: string;
  url: string;
  digests: string[]; // two or more: two builds gave two digests
  built: boolean;
  unread: boolean; // a file the forge had: no digest read
  signers: string[]; // who vouches for a digest of it, by a signature that verifies
  rebuilt: boolean; // two of them built it and got one digest
}

// artifactLines groups a record's published lines by artifact and place.
// Two digests of one artifact stay apart in digests: the page says that
// they differ (ADR 0024, section 5).
export function artifactLines(published: ReleasePublished[] | null | undefined): ArtifactLine[] {
  const out: ArtifactLine[] = [];
  for (const p of published ?? []) {
    const key = (a: ArtifactLine) => a.type === p.type && a.name === p.name && a.version === (p.version ?? '') && a.place === p.place;
    let a = out.find(key);
    if (!a) {
      a = { type: p.type, name: p.name, version: p.version ?? '', place: p.place, url: '', digests: [], built: false, unread: true, signers: [], rebuilt: false };
      out.push(a);
    }
    if (p.url && !a.url) a.url = p.url;
    if (p.built) a.built = true;
    if (p.digest) {
      a.unread = false;
      if (!a.digests.includes(p.digest)) a.digests.push(p.digest);
    }
    const builders = new Set<string>();
    for (const s of p.sigs ?? []) {
      if (!s.signer) continue;
      if (!a.signers.includes(s.signer)) a.signers.push(s.signer);
      if (s.built) builders.add(s.signer);
    }
    if (builders.size > 1) a.rebuilt = true;
  }
  return out;
}

// proofText says how much the lines of one artifact prove (ADR 0024,
// section 7): recorded (someone said so), signed (a known signer vouches
// for the digest), or rebuilt (two known signers built it and got one
// digest).
export function proofText(lines: ArtifactLine[]): string {
  const signers = [...new Set(lines.flatMap((a) => a.signers))];
  if (!signers.length) return 'Recorded';
  const names = signers.length > 1 ? `${signers.slice(0, -1).join(', ')} and ${signers.at(-1)}` : signers[0];
  return lines.some((a) => a.rebuilt) ? `Rebuilt: ${names} signed, and two of them built the same digest` : `Signed by ${names}`;
}

// deploymentText says what Argo CD reports for one overlay, and whether
// it is as it must be: synced, healthy, and up to the overlay's newest
// commit.
export function deploymentText(d: Deployment | undefined): { text: string; ok: boolean } | null {
  if (!d) return null;
  if (!d.app) return { text: 'Argo CD: no application reads this overlay', ok: false };
  if (d.behind) return { text: `Argo CD (${d.app}): has not seen the last deploy yet`, ok: false };
  const words: Record<string, string> = { Synced: 'synced', OutOfSync: 'out of sync', Unknown: 'sync unknown' };
  const health: Record<string, string> = { Healthy: 'healthy', Progressing: 'progressing', Degraded: 'degraded', Suspended: 'suspended', Missing: 'missing', Unknown: 'health unknown' };
  return {
    text: `Argo CD (${d.app}): ${words[d.sync] ?? 'sync unknown'}, ${health[d.health] ?? 'health unknown'}`,
    ok: d.sync === 'Synced' && d.health === 'Healthy',
  };
}

// scanText says what the cut's scan found in an image at a digest: the
// findings that have a fix, by severity. warn when one is critical or
// high: a build refuses those, so they were found since.
export function scanText(scans: ReleaseScan[] | null | undefined, image: string, digest: string): { text: string; warn: boolean } {
  const s = (scans ?? []).find((x) => x.image === image && x.digest === digest);
  if (!s) return { text: 'No scan recorded', warn: false };
  const n = (k: string) => s.counts[k] ?? 0;
  const day = new Date(s.at * 1000).toISOString().slice(0, 10);
  return {
    text: `Scan (${s.tool}, ${day}): ${n('CRITICAL')} critical, ${n('HIGH')} high, ${n('MEDIUM')} medium, ${n('LOW')} low with a fix`,
    warn: n('CRITICAL') + n('HIGH') > 0,
  };
}

// checkText says what a check of the base proved at the release's commit.
export function checkText(c: ReleaseCheck): string {
  if (!c.verdict) return 'No signed result in this clone';
  const by = c.signer ? `, signed by ${c.signer}` : '';
  return (c.verdict === 'PASSED' ? 'Passed' : 'Failed') + by;
}

// installSteps is the default install text of a release, from its
// artifacts: a command for each kind the page knows, a link for a file.
export function installSteps(lines: ArtifactLine[]): { title: string; code?: string; url?: string }[] {
  const steps: { title: string; code?: string; url?: string }[] = [];
  const seen = new Set<string>();
  for (const a of lines) {
    const d = a.digests[0];
    switch (a.type) {
      case 'image': {
        const ref = `${a.place}/${a.name}${d ? '@' + d : ''}`;
        if (!seen.has(ref)) steps.push({ title: `Pull the ${a.name} image`, code: `docker pull ${ref}` });
        seen.add(ref);
        break;
      }
      case 'npm':
        steps.push({ title: `Install ${a.name}`, code: `npm install ${a.name}@${a.version}` });
        break;
      case 'pypi':
        steps.push({ title: `Install ${a.name}`, code: `pip install ${a.name}==${a.version}` });
        break;
      case 'archive':
        if (a.url) steps.push({ title: `Download ${a.name}`, url: a.url, ...(d ? { code: `sha256sum ${a.name}  # ${d.replace(/^sha256:/, '')}` } : {}) });
        break;
    }
  }
  return steps;
}

// errorParts is a failure's text made readable: a tool's failure carries
// its whole output (a docker build's log). reason is the line that says
// why, the output's last "ERROR:" line, else its last line, else its
// first; hint is what to do, for a failure the page knows; log is the
// whole text, when it has more than the reason.
export function errorParts(text: string): { reason: string; hint: string; log: string } {
  const lines = text.split('\n').map((l) => l.trim()).filter(Boolean);
  if (lines.length <= 1) return { reason: text.trim(), hint: registryHint(text), log: '' };
  const errs = lines.filter((l) => /\bERROR: /.test(l));
  const last = errs.length ? errs[errs.length - 1]!.replace(/^.*?\bERROR: /, '') : lines[lines.length - 1]!;
  // the command's name before its first colon says what failed: "backend: docker buildx build ..."
  const what = /^([\w./-]+): /.exec(lines[0]!)?.[1];
  // a build step's own error ("#17 1.394 Error: ENOENT: ...") says more than docker's "exit code: 1"
  const own = /^#\d+ [\d.]+ (\w*Error: .+)$/.exec(lines.find((l) => /^#\d+ [\d.]+ \w*Error: /.test(l)) ?? '')?.[1];
  const reason = what && !last.startsWith(what) ? `${what}: ${last}` : last;
  return { reason: own ? `${reason}. ${own}` : reason, hint: registryHint(text), log: text };
}

// a registry that refused a push: docker has no login for it, or its
// account cannot write there
function registryHint(text: string): string {
  if (!/failed to fetch anonymous token|unauthorized|denied: |401 Unauthorized|403 Forbidden/.test(text)) return '';
  const host = /failed to push ([\w.-]+)\//.exec(text)?.[1] ?? /https:\/\/([\w.-]+)\/token/.exec(text)?.[1];
  if (!host) return '';
  if (host === 'ghcr.io') return 'Docker has no login for ghcr.io on this machine, or its account cannot push there. In Settings › Sync, "Log in, and log Docker in to ghcr.io" does it, then try again.';
  return `Docker has no login for ${host} on this machine, or its account cannot push there. Log Docker in to ${host} with an account that can push, then try again.`;
}
