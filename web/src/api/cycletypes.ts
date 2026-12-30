// The cycle's shapes (experimental), as v1's server answered them, and
// GET /api/issues/{id}/cycle and GET /api/cycle now (api.md, 49): the
// thread's rendering (flow.ts, cycle.ts, review.ts) reads them when
// given, and works without.
import type { Issue, Person } from './types.ts';

export interface GatePR {
  number: number;
  url: string;
  state: 'OPEN' | 'MERGED' | 'CLOSED';
  draft: boolean;
  title: string;
  body?: string; // the description, Markdown
  base: string;
  head: string; // its head commit
  merge_commit?: string; // when merged
  author: string;
  decision: string; // APPROVED, REVIEW_REQUIRED, CHANGES_REQUESTED, '' (no review rule)
  mergeable: string;
  merge_state: string;
  checks: GateCheck[];
  reviews: GateReview[];
  requested: string[];
  can_merge: boolean;
  checking: boolean; // GitHub is still computing mergeability
  waits: string[];
}

export interface CycleWaits {
  role?: string; // risk, plan, review, assignee, author, signoff
  login?: string; // '' with anyone
  what: string;
  anyone: boolean;
}

export interface CycleEvidence {
  status?: string; // the status field's value
  closed?: boolean;
  kind?: string; // [branches]' kind, for step 4's rule
  criteria?: string[];
  criteria_problems?: string[]; // where the description reads differently from how it looks
  // each criterion's markers, when one has any: (how: …), (proved by: <check or suite>), and at Verify that one's verdict
  criteria_marks?: { how?: string; proved_by?: string; proven?: boolean; verdict?: string }[];
  no_criteria?: boolean; // accepted as it is (intent:criteria=none)
  risk?: string;
  author?: string;
  assignees?: string[];
  people?: Record<string, string>; // the login holding each gate: risk, plan, review, signoff:<status>
  branch?: string;
  head?: string;
  base?: string;
  plan_branch?: string;
  plan_head?: string;
  plan?: CyclePlan;
  plan_approval?: { by: string; agent?: CycleAgent; commit?: string; at: string; solo?: boolean }; // solo: a structural plan approved in a project of one person
  plan_return?: { by: string; agent?: CycleAgent; commit?: string; at: string; body: string }; // the plan's last send-back, plan:commit its head then
  plan_pr?: GatePR | null;
  signed?: boolean; // the project counts signed decisions only
  uncounted?: { id: string; by: string; what: string; why: string; at: string }[]; // the decisions that do not count
  tests?: { path: string; commit?: string }[];
  pr?: GatePR | null;
  signoffs?: CycleSignoff[];
  runs?: { by: string; agent?: CycleAgent; commit?: string; at: string }[];
  checks?: { index: number; by: string; agent?: CycleAgent; commit?: string; at: string }[];
  security?: SecurityWork; // the security step's, when the project lists it
  commits?: { sha: string; subject: string; agent?: CycleAgent; added: number; removed: number }[]; // the evidence branch's, newest first
  lanes?: CycleLane[]; // the issue's branches, branched out (domain/cycle, PickLane)
}

export interface Cycle {
  step: number; // the kind's, 1 to 7
  at: string; // the id of the list's entry reached, '' before the first opens
  of: number;
  name: string;
  stage: string;
  done: boolean;
  gate: string;
  risk?: string;
  skipped?: number[];
  note?: string; // evidence that disagrees with the status
  waits: CycleWaits;
  mine: boolean; // the viewer's turn, or anyone's
  actions?: string[]; // set-risk, approve-plan, review, verify, check, signoff, move-ready, start, ready-for-review, to-validation
  evidence: CycleEvidence;
  stages: CycleStages;
  pr_checked_at?: string;
  ai?: boolean; // an AI address is set: step 2 can ask it for the class
  id?: string; // the issue's whole id (v2)
  version?: string; // the issue's version: an action's If-Match (v2)
  body_version?: number; // the description's version: spec-verdict's on (v2)
  environments?: IssueEnv[]; // [release]'s, and whether each runs the issue's merged work (v2)
  branches?: IssueBranches; // the issue's, as GET …/branches answers them
  no_checks?: 'none' | 'not-on-base'; // why nothing can be proven at Code and Review
  security_left?: string; // what the security step still waits for
  reviews?: CycleReview[]; // each reviewer's last verdict, the latest last
  threads?: CycleThread[]; // the review's line comments
  pushed?: boolean; // origin has the evidence branch: Open a pull request needs it
  behind?: number; // the base's commits the evidence branch lacks: Update the branch merges them in
  ahead?: number; // the evidence branch's commits here that origin lacks: Push the branch sends them
  publish?: Publishing[]; // what can be published of the findings that wait for a person, only in this clone or held back by a sync: each, and all of them
  findings_place?: FindingsPlace; // where the project's machines share their findings
  kept_here?: { path: string; why: string[]; says: string; place?: string; not_sent?: string }; // where the action just done kept what it recorded, when not in the board
  import?: { new: number; known: number; left_out: number; says: string[] }; // what the import just done did: its counts, and the lines that say so
}

export interface IssueEnv {
  name: string;
  version?: string;
  in: boolean;
}

// The body of an action (POST /api/issues/{id}/cycle/{action}, api.md 50):
// each action reads the fields it names.
export interface CycleActBody {
  risk?: string;
  verdict?: 'approve' | 'request-changes';
  on?: string;
  body?: string;
  output?: string;
  commit?: string;
  index?: number;
  why?: string;
  state?: 'APPROVE' | 'REQUEST_CHANGES' | 'COMMENT' | 'fixed' | 'accepted' | 'open';
  path?: string;
  line?: number;
  side?: 'old' | 'new';
  reply_to?: string;
  comment?: string;
  resolved?: boolean;
  severity?: 'high' | 'medium' | 'low';
  branch?: string;
  number?: number;
  title?: string;
  sha?: string;
  check?: string; // rerun-check: the failed check's name
  shown?: string; // publish-findings: the Publishing's
  scan?: string; // import-findings: the scanner's SARIF file, its text
  all?: boolean; // import-findings: what the issue did not change too
}

export interface CycleStages {
  before?: string[];
  ready: string;
  in_progress: string[];
  in_review: string[];
  validation: string[];
  closing: string;
  plans?: string;
  plans_in_pr?: boolean; // the draft PR opened at step 3 holds the plan
  criteria: string[]; // the headings the criteria are read under
  kinds: Record<string, string>; // step 4's rule by kind: failing-test, per-criterion, none
  guessed: boolean;
  roles?: Record<string, string>; // the role holding each gate: risk, plan, review, signoff:<status>
  steps?: StageStep[]; // the rail's cells, in order ([cycle] steps); the default seven when absent
}

export interface StageStep { id: string; kind: string; name: string; status?: string }

export interface FileStat {
  path: string;
  from?: string; // renamed from
  added: number;
  deleted: number;
  binary?: boolean;
  generated?: boolean; // linguist-generated
  blob: string; // the file at to: what "viewed" remembers
}


// an issue an issue field names, or one naming it (GET /api/issues/{id}/linked)
export interface IssueRef {
  value: string;
  id?: string;
  number?: string;
  title?: string;
  status?: string;
}
export type IssueRefs = Record<'out' | 'in', Record<string, IssueRef[]>>;

export interface GateCheck {
  name: string;
  state: 'success' | 'failure' | 'pending' | 'expected'; // expected: required, never reported
  required: boolean;
  url?: string;
}

export interface CycleLane {
  branch: string;
  head: string;
  step: number;
  done: boolean;
  closed: boolean;
  tests: number;
  pr?: { number: number; url: string; state: string; draft: boolean } | null;
  at: string;
}

export interface GateReview {
  login: string;
  state: string; // APPROVED, CHANGES_REQUESTED, DISMISSED
  commit: string;
}

// the agent that did an action for a person, as it says itself
export interface CycleAgent {
  role: string;
  model?: string;
}

// a line comment of the review, where its line is now (app.CycleThread)
export interface CycleThread {
  id: string;
  path: string;
  side: 'old' | 'new';
  line: number;
  commit?: string;
  by: string;
  agent?: CycleAgent;
  at: string;
  body: string;
  replies: number;
  resolved?: boolean;
  head_line?: number; // at the branch's head; none when it is not known
  changed?: boolean; // a commit since changed the line
}

// the security step's evidence (domain/cycle SecurityWork)
export interface SecurityWork {
  looks?: { by: string; agent?: CycleAgent; commit?: string; at: string; body: string; only_here?: boolean }[];
  findings?: SecurityFinding[];
}
export interface SecurityFinding {
  id: string;
  severity: 'high' | 'medium' | 'low';
  state: 'open' | 'fixed' | 'accepted';
  text: string;
  path?: string;
  line?: number;
  commit?: string;
  by: string;
  agent?: CycleAgent;
  at: string;
  head_line?: number;
  changed?: boolean;
  settled_by?: string;
  settled_agent?: CycleAgent;
  settled_at?: string;
  why?: string;
  only_here?: boolean; // kept in this clone, not in the board
  shared?: boolean; // and the project's private place has it too
  answer_here?: boolean; // in the board, and what became of it is kept in this clone alone
  tool?: string; // the scanner's that found it, for one of a scan
  found?: string; // the sentence that says who found it and who imported it
  still?: string; // a scan reported it after an agent marked it fixed: the sentence that says so. A high one waits for a person
  waits?: string; // in the board, and a sync holds it back until a person publishes it: the sentence that says so
}
// the private place of the findings, as this clone last met it (app.FindingsPlace)
export interface FindingsPlace {
  name: string;
  read_at?: string; // when it was last read whole
  word?: boolean; // a person's word alone says that it is private
  problem?: string; // why it could not be read or written the last time
}
// what one yes publishes of the findings that wait for a person (app.Publishing): the words are the server's, the terminal's too
export interface Publishing {
  finding?: string; // its id; none for all of the issue's
  question: string;
  open?: boolean; // one is not fixed yet: the first warning says so
  warnings: string[];
  entries: { by: string; at: string; text: string; also?: string[] }[];
  shown: string; // names what was shown: the yes is for it alone
}

// an issue's branches (app.IssueBranches), with the cycle on or off
export interface IssueBranch {
  name: string;
  state: string; // a word: in progress, in review, merged…
  turn?: 'author' | 'reviewer' | 'machines' | 'anyone'; // whose move, none when it is over
  here: boolean;
  pushed: boolean;
  ahead: number;
  behind: number;
  last_commit: { sha: string; subject: string; author: string; date: string };
  pr?: GatePR;
}
export interface IssueBranches {
  next: { suggested: string; base: string; start: string; command: string };
  branches: IssueBranch[];
  note?: string; // made, and not pushed: why
}

// the cycle's set-up (app.CycleSetup)
export interface ProposedSuite { run: string[]; dir?: string; files?: string[] }
export interface CycleSigner { name: string; type: string; key: string; namespaces?: string; yours?: boolean }
export interface CycleSetup {
  base: string;
  checks: string[]; // the names the file has
  tests: string[];
  proposed: { source: string; checks: Record<string, ProposedSuite>; tests: Record<string, ProposedSuite>; skipped: { name: string; run: string; why: string }[] | null };
  signers_file: string;
  signers: CycleSigner[];
  you?: CycleSigner; // this machine's key, when it is no signer yet
  key_error?: string; // why it has none
  findings?: { findings: string; private: boolean; asked: boolean; counts?: FindingsPlace }; // the private place of the security findings: this checkout's file, and what the base branch says (counts)
  not_on_base: string[];
}

// a reviewer's last verdict on the whole change (app.CycleReview)
export interface CycleReview {
  state: 'APPROVE' | 'REQUEST_CHANGES' | 'COMMENT';
  by: string;
  agent?: CycleAgent;
  at: string;
  commit?: string;
  body: string;
  after: number; // the branch's commits since
  on_branch: boolean; // the branch still has the commit reviewed
}

export interface CycleSignoff {
  status: string;
  by: string;
  agent?: CycleAgent;
  commit?: string;
  why?: string;
  at: string;
}

export interface CyclePlan {
  path: string;
  ref: string;
  status?: string; // the front matter's: draft, accepted, in-progress, delivered
  issue?: string; // the front matter's issue: line, what found the file
  html?: string; // the file rendered, below its front matter
  by?: string; // who first committed it on the plan branch
  agent?: CycleAgent; // the agent that commit names
}

// A row of the Work page (GET /api/cycle): an open issue's step, slimmed.
export interface WorkRow {
  issue: Issue;
  step: number;
  of: number;
  name: string;
  risk?: string;
  done: boolean;
  waits: CycleWaits;
  mine: boolean;
  actions?: string[];
  since: string; // when the gate started waiting
  involved: boolean;
  question?: { id: string; body: string; by: Person; at: string };
  branch?: string;
  problem?: string; // what of the issue does not read: its step is not known
  more?: number; // how many like it follow, left out of a first answer
}

// Needs you, and Waiting on others, oldest wait first.
export interface WorkGroups {
  needs: WorkRow[];
  waiting: WorkRow[];
  problem?: string; // why no issue's security findings can be read
}
