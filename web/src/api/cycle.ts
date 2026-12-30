// The development cycle (experimental; docs/rewrite/api.md, routes 49 and
// 50): an issue's step and its evidence, its actions, and the Work page's
// rows. Off, each answers 404 experimental.
import { enc, get, send } from './http.ts';
import type { Cycle, CycleActBody, CycleSetup, CycleStages, IssueBranches, WorkGroups } from './cycletypes.ts';
export type { CycleSetup, IssueBranch, IssueBranches } from './cycletypes.ts';
import type { Changes, FileDiff } from '../diff.ts';

type Read = Cycle & { evidence: Cycle['evidence'] & { stages?: CycleStages } };
// the server keeps the stages in the evidence; the page reads them beside
const withStages = (c: Read): Cycle => ({ ...c, stages: c.stages ?? c.evidence.stages! });

// keep: an issue opened reads what its card's hover read ahead
export async function getCycle(id: string, keep?: number): Promise<Cycle> {
  return withStages(await get<Read>(`/api/issues/${enc(id)}/cycle`, { keep }));
}

// a plan as a person edits it: its Markdown below the front matter, and the
// branch's commit it was read at
export interface PlanText { path: string; branch: string; commit: string; text: string }
export function getPlan(id: string): Promise<PlanText> {
  return get(`/api/issues/${enc(id)}/cycle/plan`);
}

// what a check's run printed, as its result names it (proof.Result's log)
export interface CheckLog { text: string; cut?: boolean }
export function getCheckLog(log: string): Promise<CheckLog> {
  return get(`/api/tests/log/${enc(log)}`);
}

// cycleAct does one of a step's actions from the version read (If-Match:
// a 412 stale writes nothing), and answers the cycle after it.
export async function cycleAct(id: string, action: string, version: string | undefined, body: CycleActBody = {}): Promise<Cycle> {
  return withStages(await send<Read>('POST', `/api/issues/${enc(id)}/cycle/${enc(action)}`, { body, ifMatch: version, publish: action === 'publish-findings' }));
}

// first: the rows that the page shows at first, each group's last one saying
// how many follow
export async function getWork(who: 'me' | 'team', first = false): Promise<WorkGroups> {
  const g = await get<WorkGroups>('/api/cycle', { query: { who: who === 'team' ? 'team' : undefined, first: first || undefined } });
  return { needs: g.needs ?? [], waiting: g.waiting ?? [], ...(g.problem && { problem: g.problem }) };
}

// The Review's changes: the files the issue's branch changed since it
// left its base, one of its commits alone, or what came since the commit a
// review read; then one file's diff, on a
// click. The server answers 304 to a second read of the same range.
export const getBranchChanges = (id: string, commit?: string, since?: string): Promise<Changes> =>
  get<Changes>(`/api/issues/${enc(id)}/cycle/changes`, { query: { commit, since } });

export const getFileDiff = (id: string, path: string, commit?: string, since?: string): Promise<FileDiff> =>
  get<FileDiff>(`/api/issues/${enc(id)}/cycle/changes/file`, { query: { path, commit, since } });

// The set-up of Settings › Cycle: what the project's own files suggest,
// and whose signed results count. Each write answers the set-up after it.
export const getCycleSetup = (): Promise<CycleSetup> => get<CycleSetup>('/api/cycle/setup');
export const saveCycleSetup = (body: { checks: string[]; tests: string[]; name: string }): Promise<CycleSetup> => send<CycleSetup>('POST', '/api/cycle/setup', { body });
// the private place of the security findings, '' for none; priv: a person's word that it is private
export const saveFindings = (findings: string, priv: boolean): Promise<CycleSetup> => send<CycleSetup>('POST', '/api/cycle/setup', { body: { findings, findings_private: priv } });
// key: a .pub file's line, '' for this machine's own
export const addCycleSigner = (name: string, key: string): Promise<CycleSetup> => send<CycleSetup>('POST', '/api/cycle/signers', { body: { name, key } });
export const removeCycleSigner = (key: string): Promise<CycleSetup> => send<CycleSetup>('DELETE', '/api/cycle/signers', { query: { key } });

// An issue's branches, and the next one: made from the base and pushed, on
// localhost only.
export const getIssueBranches = (id: string): Promise<IssueBranches> => get<IssueBranches>(`/api/issues/${enc(id)}/branches`);
export const createIssueBranch = (id: string, name: string): Promise<IssueBranches> => send<IssueBranches>('POST', `/api/issues/${enc(id)}/branches`, { body: { name } });
