// A thread's review comments (the cycle's, M6: a line comment is a comment
// with review metadata): grouped under their first comment, and what each
// did, as a comment's header says it. Pure: node runs review.test.ts.
import type { CycleActBody, CycleEvidence, CycleReview, CycleThread, SecurityWork } from './api/cycletypes.ts';
import { byWhom, short } from './cycleact.ts';
import type { IssueEvent } from './api/types.ts';

export type ReviewThread = { root: IssueEvent; replies: IssueEvent[]; resolved: boolean };

// onBranch: a review event of this branch, or of none the server found
// (its commit on no branch of the issue any more); every one without a branch.
const onBranch = (e: IssueEvent, branch?: string) => !branch || !e.review?.branch || e.review.branch === branch;

// threadsOf groups the line comments, in the order their first comment
// was written; a reply whose first comment isn't here stands alone.
export function threadsOf(events: IssueEvent[], branch?: string): ReviewThread[] {
  events = events.filter((e) => onBranch(e, branch));
  const roots = new Set(events.filter((e) => e.review?.path && !e.review.reply_to).map((e) => e.id));
  const threads = new Map<string, ReviewThread>();
  for (const e of events) {
    const r = e.review;
    if (!r?.path) continue;
    const parent = r.reply_to && roots.has(r.reply_to) ? threads.get(r.reply_to) : undefined;
    if (parent) parent.replies.push(e);
    else threads.set(e.id, { root: e, replies: [], resolved: !!r.resolved });
  }
  return [...threads.values()];
}

// editable: a plain comment. A review comment is the pull request's: the
// sync sends it once and never its edits.
export const editable = (e: IssueEvent) => !e.review;

const verbs = { APPROVE: 'approved', REQUEST_CHANGES: 'requested changes', COMMENT: 'reviewed' } as const;

// verbOf: what a comment did, as its header says it.
export function verbOf(e: IssueEvent): string {
  if (e.kind === 'created') return 'opened';
  const r = e.review;
  if (r?.state) return verbs[r.state];
  if (r?.reply_to) return 'replied';
  if (r?.path) return 'commented on a line';
  return r?.pr ? `commented on pull request #${r.pr.split('#')[1]}` : 'commented';
}

// Say does one of the review's actions, and tells if it was written.
export type Say = (action: 'review' | 'resolve', body: CycleActBody) => Promise<boolean>;

// A thread in a view of the changes: the line it is under ("new:12"), or
// "" for one above the diff, and why.
export interface Placed {
  thread: ReviewThread;
  path: string;
  line: string;
  where: string;
}

// placed puts the threads in a view: the whole branch, where a line is
// followed to the head, or one commit, whose own comments alone show.
export function placed(threads: ReviewThread[], now: CycleThread[], commit?: string): Placed[] {
  return threads.flatMap((thread): Placed[] => {
    const r = thread.root.review!;
    const at = now.find((t) => t.id === thread.root.id);
    const path = r.path!;
    if (commit) return r.commit === commit ? [{ thread, path, line: `${r.side ?? 'new'}:${r.line}`, where: '' }] : [];
    if (at?.head_line) return [{ thread, path, line: `${r.side ?? 'new'}:${at.head_line}`, where: at.head_line === r.line ? '' : `now line ${at.head_line}` }];
    const wrote = r.commit ? `written at ${r.commit.slice(0, 7)}` : '';
    return [{ thread, path, line: '', where: at?.changed ? `the line changed since, ${wrote}` : wrote }];
  });
}

// openThreads are those nobody resolved, in the order they were opened.
export const openThreads = (now: CycleThread[] | undefined): CycleThread[] => (now ?? []).filter((t) => !t.resolved);

// A range of the changes to look at: the whole branch (neither), what
// came since a review, or one commit.
export interface Range {
  key: string; // "", "since:<sha>" or "commit:<sha>"
  label: string;
  none?: boolean; // nothing new there
}

// ranges are the picker's: the last review of each person and agent
// first, the latest on top, then the branch's commits. head is the
// branch's.
export function ranges(reviews: CycleReview[], commits: NonNullable<CycleEvidence['commits']>, head?: string, looks: NonNullable<SecurityWork['looks']> = []): { since: Range[]; commits: Range[] } {
  const seen = new Set<string>();
  // a security look reads the changes too: each one's last
  const last = looks.filter((l, i) => !looks.some((m, j) => j > i && byWhom(m.by, m.agent) === byWhom(l.by, l.agent)));
  const read = [
    ...reviews.map((r) => ({ ...r, what: 'review' })),
    ...last.map((l) => {
      const after = commits.findIndex((c) => c.sha === l.commit);
      return { ...l, after, on_branch: after >= 0, what: 'security look' };
    }),
  ].sort((a, b) => Date.parse(a.at) - Date.parse(b.at) || 0);
  const since = read
    .filter((r) => r.commit)
    .reverse()
    .map((r) => {
      const none = r.commit === head;
      const n = none ? 'nothing new' : r.on_branch ? `${r.after} commit${r.after === 1 ? '' : 's'}` : 'the branch was written again';
      return { key: `since:${r.commit}`, label: `Since the ${r.what} by ${byWhom(r.by, r.agent)}, ${short(r.commit!)}: ${n}`, ...(none && { none }) };
    })
    // two who read the same commit are one range: the latest names it
    .filter((r) => !seen.has(r.key) && seen.add(r.key));
  return { since, commits: commits.map((c) => ({ key: `commit:${c.sha}`, label: `${short(c.sha)} ${c.subject}` })) };
}
