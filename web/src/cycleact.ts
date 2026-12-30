// The issue page's cycle panel (components/CyclePanel.vue): the steps'
// cells, the one step's controls from the actions the server offers the
// viewer (api.md route 50), the criteria to check at Verify, the PR's
// line. v1's IssueStep and its Cycle* panels, lean. Pure: node runs
// cycleact.test.ts.
import { kindName, kindOf as forgeOf } from './forgekinds.ts';
import type { Cycle, CycleAgent, GateCheck, GatePR, Publishing } from './api/cycletypes.ts';
import { proofChecks } from './checksrun.ts';
import { SECURITY, kindOf, listOf } from './cycle.ts';

export interface Cell {
  id: string;
  name: string;
  n: number; // its place, from 1
  state: 'done' | 'current' | 'ahead' | 'skipped';
}

// cells are the project's steps: those before the issue's done (or
// skipped, low risk's Plan), its own current, the rest ahead. Between two
// sign-offs of validation statuses, the statuses' order counts, not the
// list's. ponytail: verify and a key no status names keep their place in
// the list.
export function cells(c: Cycle): Cell[] {
  const list = listOf(c.stages);
  const at = list.findIndex((s) => s.id === c.at);
  const v = (i: number) => (list[i]?.kind === 'signoff' && list[i]?.id !== 'verify' ? c.stages.validation.indexOf(list[i]?.status ?? '') : -1);
  const before = (i: number) => (v(i) >= 0 && v(at) >= 0 ? v(i) < v(at) : i < at);
  return list.map((s, i) => {
    let state: Cell['state'] = before(i) || c.done ? 'done' : i === at ? 'current' : 'ahead';
    if (state !== 'current' && c.skipped?.includes(kindOf(s))) state = 'skipped';
    return { id: s.id, name: s.name, n: i + 1, state };
  });
}

// Control is what the step shows the viewer: one press, or a form.
export type Control =
  | { kind: 'press'; action: string; label: string }
  | { kind: 'risk' } // Low, Normal, Structural
  | { kind: 'verdict' } // Approve, or Request changes with a comment
  | { kind: 'return' } // Send the plan back with a comment, beside Approve the plan
  | { kind: 'review' } // Approve, Request changes or Comment, with a line explaining it
  | { kind: 'verify' }; // the criteria's checks, a run, the sign-off

// controls are the step's, from the actions the viewer may take now.
export function controls(c: Cycle): Control[] {
  const s = c.stages;
  const out: Control[] = [];
  for (const a of c.actions ?? []) {
    switch (a) {
      case 'set-risk':
        out.push({ kind: 'risk' });
        break;
      case 'spec-verdict':
        out.push({ kind: 'verdict' });
        break;
      case 'review':
        out.push({ kind: 'review' });
        break;
      case 'verify':
        out.push({ kind: 'verify' });
        break;
      case 'check':
      case 'signoff':
        break; // Verify's own
      case 'no-criteria':
        out.push({ kind: 'press', action: a, label: 'Accept without criteria' });
        break;
      case 'move-ready':
        out.push({ kind: 'press', action: a, label: `Move to ${s.ready}` });
        break;
      case 'start':
        out.push({ kind: 'press', action: a, label: `Start: move to ${s.in_progress[0] ?? 'in progress'}` });
        break;
      case 'approve-plan':
        out.push({ kind: 'press', action: a, label: 'Approve the plan' }, { kind: 'return' });
        break;
      case 'ready-for-review':
        out.push({ kind: 'press', action: a, label: 'Mark ready for review' });
        break;
      case 'to-validation':
        out.push({ kind: 'press', action: a, label: `Move to ${s.validation[0] ?? 'validation'}` });
        break;
    }
  }
  return out;
}

// agentName is an agent as a page names it: "reviewer agent (model)".
export const agentName = (a: CycleAgent): string => `${a.role} agent${a.model ? ` (${a.model})` : ''}`;

// byWhom is who did an action: a person, or an agent for one.
export const byWhom = (by: string, agent?: CycleAgent): string => (agent ? `the ${agentName(agent)}, for ${by}` : by);

// agentOf is the agent a comment's metadata names (cycle.Agent).
export function agentOf(meta: Record<string, string> | undefined): CycleAgent | undefined {
  const role = meta?.['agent:role'];
  const model = meta?.['agent:model'];
  return role ? { role, ...(model ? { model } : {}) } : undefined;
}

export interface Criterion {
  index: number;
  text: string;
  by?: string; // who checked it, when
  how?: string; // its (how: …) marker: how a person tests it
  provedBy?: string; // its (proved by: …) marker: the check or suite that proves it
  proven?: boolean; // that check or suite passed, signed, where the sign-off reads (the server's)
  verdict?: string; // its verdict there, or why there is none
}

// criteria are the description's, each with its check at Verify and
// its markers, as the server read them.
export function criteria(c: Cycle): Criterion[] {
  const ev = c.evidence;
  return (ev.criteria ?? []).map((text, index) => {
    const ch = ev.checks?.findLast((x) => x.index === index);
    const m = ev.criteria_marks?.[index] ?? {};
    return {
      index, text, ...(ch ? { by: byWhom(ch.by, ch.agent) } : {}), ...(m.how ? { how: m.how } : {}), ...(m.proved_by ? { provedBy: m.proved_by } : {}),
      ...(m.proven ? { proven: true } : {}), ...(m.verdict ? { verdict: m.verdict } : {}),
    };
  });
}

// ranAtHead: a run was pasted at the evidence's head (or there is no
// branch): the sign-off needs no reason.
export function ranAtHead(c: Cycle): boolean {
  const ev = c.evidence;
  return (ev.runs ?? []).some((r) => !ev.head || r.commit === ev.head || (!!ev.pr?.merge_commit && r.commit === ev.pr.merge_commit));
}

// verifyLeft is what Verify still waits for before a sign-off needs no
// reason, in the order to do it: the checks at the merged commit (or,
// where no check is declared there, a recorded run), then the criteria
// nobody checked and no proven test proves. Empty: the sign-off is free.
export function verifyLeft(c: Cycle): string[] {
  const left: string[] = [];
  const proof = proofChecks(c);
  if (proof.length ? proof.some((k) => !k.proven) : !ranAtHead(c)) left.push(proof.length ? 'run the checks' : 'record a run');
  const n = criteria(c).filter((k) => !k.by && !k.proven).length;
  if (n) left.push(`look at ${n} ${n === 1 ? 'criterion' : 'criteria'}`);
  return left;
}

// prLine is a PR as its chip says it: "#7 open, draft", "#7 merged".
export function prLine(pr: GatePR): string {
  const state = { OPEN: 'open', MERGED: 'merged', CLOSED: 'closed' }[pr.state] ?? pr.state.toLowerCase();
  return `#${pr.number} ${state}${pr.draft ? ', draft' : ''}`;
}

// short is a commit as git shows it.
export const short = (sha?: string) => (sha ?? '').slice(0, 7);

// kindAt is the kind (1 to 8) of the list's step with this id: which
// record the panel shows for it, 0 for none.
export function kindAt(c: Cycle, id: string): number {
  const s = listOf(c.stages).find((x) => x.id === id);
  return s ? kindOf(s) : 0;
}

// reason says in a few words why a step was passed: skipped, or its
// evidence already there. '' when there is nothing to say.
export function reason(c: Cycle, cell: Cell): string {
  const k = kindAt(c, cell.id);
  if (cell.state === 'skipped') return k === 3 ? 'Skipped: low risk' : k === 4 ? 'Skipped: no tests for this kind' : k === SECURITY ? 'Skipped: not asked for at this risk' : 'Skipped';
  const n = c.evidence.tests?.length ?? 0;
  if (k === 4 && n) return `${n} test file${n === 1 ? '' : 's'} on the branch`;
  return '';
}

// stepHref is a step's address: the issue's page, opened on that step.
export const stepHref = (id: string, step: string): string => `#/issues/${encodeURIComponent(id)}?step=${encodeURIComponent(step)}`;

// notOpen says why a step ahead is not open yet: the step the issue is at,
// and what that one waits for (the panel's own sentence). '' for a step
// reached.
export const notOpen = (c: Cycle, cell: Cell, waits: string): string => (cell.state === 'ahead' ? `Not open yet: the issue is at ${c.name}. ${waits}` : '');

// RISKS are the classes, each with what it changes in the cycle
// (domain/cycle's rules): what it skips, who approves the plan, who
// reviews. A project whose steps have no Plan skips and approves nothing.
export const RISKS = ['low', 'normal', 'structural'] as const;
export function riskLine(c: Cycle, risk: (typeof RISKS)[number]): string {
  const has = (k: number) => listOf(c.stages).some((s) => kindOf(s) === k);
  const who = c.stages.roles?.plan ? `The ${c.stages.roles.plan} role` : 'Anyone';
  const plan = { low: 'Skips the Plan step: nobody approves a plan.', normal: `Skips nothing. ${who} approves the plan here.`, structural: 'Skips nothing. The plan is approved on its pull request, or here when the project has one person.' }[risk];
  const review = risk === 'structural' ? 'Needs an independent review: another person, or another agent.' : 'One review.';
  return [has(3) ? plan : 'This project has no Plan step.', ...(has(6) ? [review] : [])].join(' ');
}

// planPull is the pull request that holds the plan, with plans-in-pr: the
// plan branch's, or the issue branch's when the plan was read there. null
// for a plan on the base, or with no pull request yet.
export function planPull(c: Cycle): GatePR | null {
  const ev = c.evidence;
  const p = ev.plan;
  if (!c.stages.plans_in_pr || !p) return null;
  const on = (b?: string) => !!b && (p.ref === b || p.ref === `origin/${b}`);
  return (on(ev.plan_branch) ? ev.plan_pr : on(ev.branch) ? ev.pr : null) ?? null;
}

// planParts splits the plan's rendered text: its first heading, as plain
// text, is the title, and the rest is the text below. No heading at the
// top is no title.
export function planParts(html = ''): { title: string; html: string } {
  const m = /^\s*<h1[^>]*>([\s\S]*?)<\/h1>\s*/.exec(html);
  if (!m) return { title: '', html };
  const plain: Record<string, string> = { '&lt;': '<', '&gt;': '>', '&quot;': '"', '&#34;': '"', '&#39;': "'", '&amp;': '&' };
  return { title: m[1]!.replace(/<[^>]+>/g, '').replace(/&(?:lt|gt|quot|#34|#39|amp);/g, (e) => plain[e]!).trim(), html: html.slice(m[0].length) };
}

// held says the view holds something for the step of this kind: else its
// record reads "Nothing yet".
export function held(c: Cycle, k: number): boolean {
  const ev = c.evidence;
  return [
    false,
    !!(ev.criteria?.length || ev.no_criteria || ev.criteria_problems?.length),
    !!(c.risk ?? ev.risk),
    !!(ev.plan || ev.plan_approval),
    !!ev.tests?.length,
    !!(ev.commits?.length || ev.pr || proofChecks(c).length),
    !!(ev.pr || ev.head), // the branch's changes read there
    !!(ev.signoffs?.length || ev.runs?.length),
    !!(c.security_left || ev.security),
  ][k] ?? false;
}

// noteStep is the id of the step the note is about, to show its record.
// '' when no step of the list matches. ponytail: read from the note's
// words (domain/cycle writes them), the first that names a step. A new
// note wording needs its word here.
export function noteStep(c: Cycle): string {
  const n = c.note ?? '';
  const k = /\bplan\b/.test(n) ? 3 : /risk|structural/.test(n) ? 2 : /checks not proven/.test(n) ? 5 : /GitHub #/.test(n) ? 6 : 0;
  return k ? (listOf(c.stages).find((s) => kindOf(s) === k)?.id ?? '') : '';
}

// publishable is what Publish… of a finding shows, '' for all of them;
// undefined for one that no person is asked about: published, or with no
// forge a sync sends to.
export const publishable = (c: Pick<Cycle, 'publish'>, finding: string): Publishing | undefined => c.publish?.find((p) => (p.finding ?? '') === finding);

// plainHead is a security entry's text with the bold marks of its first
// line gone, which git-board writes itself. The rest is the text exactly as
// it is published: rendered, it would hide a comment in it, or a link's target.
export const plainHead = (text: string): string => text.replace(/^\*\*(Security finding[^\n]*?)\*\*/, '$1');

// whereItIs says who sees a finding that is not in the board, as git board
// cycle does (app.CycleView.WhereItIs).
export function whereItIs(c: Cycle, f: { shared?: boolean }): string {
  if (!c.findings_place) return 'Only in this clone. Your team does not see it.';
  return f.shared ? `In the private place ${c.findings_place.name}. Who can read it sees this.` : 'Only in this clone until the private place answers.';
}

// onlyHere counts the security findings that are only in this clone, and the
// notes there about others, as git board state says it.
export function onlyHere(findings: number, notes = 0): string {
  const of = (n: number, one: string, many: string) => (n === 1 ? `1 ${one}` : `${n.toLocaleString()} ${many}`);
  const parts = [...(findings ? [of(findings, 'security finding', 'security findings')] : []), ...(notes ? [of(notes, 'note about a security finding', 'notes about security findings')] : [])];
  return `${parts.join(' and ')} ${findings + notes === 1 ? 'is' : 'are'} only in this clone`;
}

// testRule is step 4's rule for the issue's kind, in one sentence.
export function testRule(c: Cycle): string {
  const kind = c.evidence.kind;
  const rule = c.stages.kinds?.[kind ?? ''] ?? 'per-criterion';
  const who = kind ? `A ${kind}` : 'This issue';
  if (rule === 'failing-test') return `${who} needs a test that fails before the fix.`;
  if (rule === 'none') return `${who} needs no tests: step 4 is skipped.`;
  return `${who} needs the suites it touches to pass, and each criterion names its test.`;
}

// riskBy is who set the risk class to its value, and when: the last
// labels event adding it. null when the events don't say.
export function riskBy(events: { kind: string; author: { name: string; login?: string }; at: string; added?: string[] }[] | undefined, risk: string | undefined): { by: string; at: string } | null {
  if (!risk) return null;
  const e = (events ?? []).findLast((x) => x.kind === 'labels' && x.added?.includes(`risk:${risk}`));
  return e ? { by: e.author.login || e.author.name, at: e.at } : null;
}

// returnMoved says whether the branch moved since the plan was sent back:
// the commit the return recorded against the plan's head now (the
// evidence branch's, else the plan branch's). null when either is unknown.
// ponytail: the branch's head, not the plan file alone: a commit beside
// the plan reads as a change.
export function returnMoved(c: Cycle): boolean | null {
  const ev = c.evidence;
  const then = ev.plan_return?.commit;
  const now = ev.head || ev.plan_head;
  return then && now ? then !== now : null;
}

// needsUpdate says the base moved past the evidence branch: GitHub finds
// the pull request in conflict or behind, or here the base has commits
// the branch lacks. Update the branch merges the base in. Never once
// merged.
export function needsUpdate(c: Cycle): boolean {
  const pr = c.evidence.pr;
  if (!c.evidence.branch || pr?.state === 'MERGED' || pr?.state === 'CLOSED') return false;
  return pr?.mergeable === 'CONFLICTING' || pr?.merge_state === 'BEHIND' || (c.behind ?? 0) > 0;
}

// planToDeliver says Mark the plan delivered is offered: at Code or
// Review, the plan read from the issue's own branch, approved and not
// delivered, its pull request not merged. The commit goes in that pull
// request. Approved as the server reads it (domain/cycle ApprovedPlan):
// a draft marked delivered would pass the plan's gate.
export function planToDeliver(c: Cycle): boolean {
  const ev = c.evidence;
  const p = ev.plan;
  if ((c.step !== 5 && c.step !== 6) || c.done || !p || !ev.branch || p.status === 'delivered' || ev.pr?.state === 'MERGED') return false;
  const approved = p.status === 'accepted' || p.status === 'in-progress' || !!ev.plan_approval || ev.plan_pr?.decision === 'APPROVED' || ev.plan_pr?.state === 'MERGED';
  if (!approved) return false;
  return p.ref === ev.branch || p.ref === `origin/${ev.branch}`;
}

// forgeName is the forge a pull request's URL is on, as a sentence names it.
export function forgeName(url: string): string {
  const host = /^https?:\/\/([^/]+)/.exec(url)?.[1] ?? '';
  return kindName(forgeOf(host)) || (host.includes('gitlab') ? 'GitLab' : 'the forge');
}

// failed are the pull request's checks that failed: each said in words
// above Merge, with its run.
export const failed = (pr: GatePR | null | undefined): GateCheck[] => (pr?.state === 'OPEN' ? pr.checks.filter((k) => k.state === 'failure') : []);

export interface LastReview {
  by: string;
  agent?: CycleAgent;
  at: string;
  state: 'APPROVE' | 'REQUEST_CHANGES' | 'COMMENT';
  commit?: string;
  body: string;
  after: number | null; // the branch's commits since, null when the commit is not on it
}

// lastReview is the last verdict on the whole change (a comment with
// review:state), with the commits the branch has after the one it was
// made at. null when no review was submitted.
export function lastReview(c: Cycle, events: { kind: string; author: { name: string; login?: string }; at: string; body?: string; meta?: Record<string, string>; review?: { state?: string; commit?: string; path?: string } }[] | undefined): LastReview | null {
  const e = (events ?? []).findLast((x) => x.kind === 'comment' && !!x.review?.state && !x.review.path);
  if (!e?.review?.state) return null;
  const commit = e.review.commit;
  const i = commit ? (c.evidence.commits ?? []).findIndex((k) => k.sha === commit) : -1;
  const after = commit && commit === c.evidence.head ? 0 : i >= 0 ? i : null;
  const agent = agentOf(e.meta);
  return { by: e.author.login || e.author.name, ...(agent ? { agent } : {}), at: e.at, state: e.review.state as LastReview['state'], ...(commit ? { commit } : {}), body: e.body ?? '', after };
}

// verdictWords is a review's state as a sentence says it.
export const verdictWords = (s: string): string => ({ APPROVE: 'Approved', REQUEST_CHANGES: 'Changes requested', COMMENT: 'Commented' })[s] ?? s;

// criteriaHow says where the cycle reads the criteria: a task list, or a
// list under one of the headings of the cycle's configuration.
export function criteriaHow(c: Cycle): string {
  const h = c.stages.criteria ?? [];
  return `Write the criteria in the description: a task list (- [ ] one item a line)${h.length ? `, or a list under one of these headings: ${h.join(', ')}` : ''}.`;
}

// criteriaHint is criteriaHow beside the description's editor, for an
// issue the cycle finds no criteria in. '' otherwise.
export const criteriaHint = (c: Cycle | null): string => (c && !c.evidence.criteria?.length && !c.evidence.no_criteria ? criteriaHow(c) : '');

// reviewLine is the last review in one sentence: who, when (as the page
// writes the time), at which commit, and the commits after it.
export function reviewLine(r: LastReview, when: string): string {
  const at = r.commit ? ` at ${short(r.commit)}` : '';
  const after = r.after ? ` ${r.after} commit${r.after === 1 ? '' : 's'} came after.` : '';
  return `${verdictWords(r.state)} by ${byWhom(r.by, r.agent)} on ${when}${at}.${after}`;
}

// independence says whether the last review is by another pair of eyes
// than the code's, from what the commits and the review say of their
// agents. '' where nothing names an agent: two people, or one, whom the
// page does not tell apart by a commit's name.
export function independence(c: Cycle, r: LastReview): string {
  const commits = c.evidence.commits ?? [];
  const writers = [...new Set(commits.flatMap((k) => (k.agent ? [agentName(k.agent)] : [])))];
  if (!r.agent) return commits.length && commits.every((k) => k.agent) ? `Independent: ${writers.join(' and ')} wrote the code, a person reviewed it.` : '';
  if (writers.includes(agentName(r.agent))) return 'Not independent: the same agent wrote code on this branch.';
  if (writers.length) return `Independent: ${writers.join(' and ')} wrote the code.`;
  return 'The commits do not name the agent that wrote the code, so the page cannot tell if the review is independent.';
}
