// A release: Pocket presses the button of the repository's own workflow,
// .github/workflows/release.yml. That one makes the tag and all the rest.
import { Offline, Refused, about } from './asking.ts';
import { ask, checksOf, file } from './github.ts';
import { GITHUB, hostOf } from './hosts.ts';
import { tokenOf } from './state.ts';
import type { Check } from './types.ts';
import { cameIn, takesVersion } from './version.ts';

const FILE = 'release.yml';
const MAY = '“Actions: read and write”';
const flow = (repo: string) => `/repos/${repo}/actions/workflows/${FILE}`;
async function get<T>(repo: string, url: string): Promise<T> {
  return (await (await ask(await tokenOf(repo), 'GET', url, undefined, '“Contents: read” and “Actions: read”')).json()) as T;
}
const orNone = <T>(p: Promise<T>) => p.catch((e: unknown) => {
  if (e instanceof Refused && e.status === 404) return undefined;
  throw e;
});

const known = new Map<string, boolean>();
// can says if the repository has such a workflow
export async function can(repo: string): Promise<boolean> {
  if (hostOf(repo) !== GITHUB) return false;
  if (!known.has(repo)) {
    try {
      known.set(repo, takesVersion(atob((await file(await tokenOf(repo), repo, `.github/workflows/${FILE}`)).replace(/\s/g, ''))));
    } catch (e) {
      if (!about(e)) return false; // no network: asked again the next time
      known.set(repo, false);
    }
  }
  return known.get(repo)!;
}

export interface Run { id: number; is: 'running' | 'done' | 'failed'; part: number; step: string; url: string }
interface RawRun { id: number; status: string; conclusion: string | null; html_url: string }
const last = async (repo: string) => (await get<{ workflow_runs: RawRun[] }>(repo, `${flow(repo)}/runs?per_page=1`)).workflow_runs[0];
export async function runOf(repo: string, id: number): Promise<Run> {
  const [r, { jobs }] = await Promise.all([get<RawRun>(repo, `/repos/${repo}/actions/runs/${id}`), get<{ jobs: { steps?: { name: string; status: string; conclusion: string | null }[] }[] }>(repo, `/repos/${repo}/actions/runs/${id}/jobs`)]);
  const steps = jobs.flatMap((j) => j.steps ?? []);
  const is = r.status !== 'completed' ? 'running' : r.conclusion === 'success' ? 'done' : 'failed';
  const step = steps.find((s) => (is === 'failed' ? s.conclusion === 'failure' : s.status !== 'completed'));
  return { id, is, step: step?.name ?? '', url: r.html_url, part: steps.length ? steps.filter((s) => s.status === 'completed').length / steps.length : 0 };
}
export async function running(repo: string): Promise<number | undefined> {
  const r = await last(repo);
  return r && r.status !== 'completed' ? r.id : undefined;
}

export interface Plan { may: boolean; branch: string; sha: string; tag: string; came: string[]; count: number; checks: Check[] }
export async function plan(repo: string): Promise<Plan> {
  const [r, rel] = await Promise.all([get<{ default_branch: string; permissions?: { push?: boolean } }>(repo, `/repos/${repo}`), orNone(get<{ tag_name: string }>(repo, `/repos/${repo}/releases/latest`))]);
  const { sha } = await head(repo, r.default_branch);
  const tag = rel?.tag_name ?? '';
  const [checks, since] = await Promise.all([
    checksOf(await tokenOf(repo), repo, sha),
    tag ? get<{ ahead_by: number; commits: { commit: { message: string } }[] }>(repo, `/repos/${repo}/compare/${encodeURIComponent(tag)}...${sha}`) : undefined,
  ]);
  return { may: r.permissions?.push !== false, branch: r.default_branch, sha, tag, checks, came: cameIn((since?.commits ?? []).map((c) => c.commit.message)), count: since?.ahead_by ?? -1 };
}
const head = (repo: string, branch: string) => get<{ sha: string }>(repo, `/repos/${repo}/commits/${encodeURIComponent(branch)}`);

// start presses it, for the commit that was shown and no other, and gives the
// run it began. Without an answer it looks for that run: never pressed twice
export async function start(repo: string, p: Plan, version: string): Promise<number> {
  const [now, before] = await Promise.all([head(repo, p.branch), last(repo)]);
  if (now.sha !== p.sha) throw new Refused(409, `${p.branch} moved since you opened this. Look at it again.`);
  if (before && before.status !== 'completed') throw new Refused(409, 'Another release is on its way.');
  let lost: Offline | undefined;
  try {
    await ask(await tokenOf(repo), 'POST', `${flow(repo)}/dispatches`, { ref: p.branch, inputs: { version } }, MAY);
  } catch (e) {
    if (!(e instanceof Offline)) throw e;
    lost = e;
  }
  for (let i = 0; i < 10; i++) {
    await new Promise((done) => setTimeout(done, 1500));
    const r = await last(repo).catch(() => undefined);
    if (r && r.id > (before?.id ?? 0)) return r.id;
  }
  throw new Offline(`${lost ? lost.message : 'GitHub took it, but does not show it yet.'} It may have started all the same: look at the Actions page before you try again.`);
}
