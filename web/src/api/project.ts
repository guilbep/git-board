// The GitHub Project bridge (docs/rewrite/api.md, routes 52 and 53): its
// last check or run, kept by the server, and where each field lives; a
// conflict resolved, the file fitted. The Project is checked and run by
// the whole sync (POST /api/sync, scope all), which Stop stops.
import { get, send } from './http.ts';

export interface ProjectConflict {
  issue: string;
  number: number;
  url: string;
  title: string;
  field: string;
  base: string;
  has_base: boolean;
  local: string; // git-board's value, "" when unset
  project: string; // the Project's
}

export interface ProjectChange {
  issue: string;
  number: number;
  url: string;
  title: string;
  added: string[];
  removed: string[];
  writes: string[];
  warnings: string[];
}

// a change the check proposes to .git-board.toml (docs/guide/cli.md, project):
// ticked, git-board derived it; else a question, with the answers it takes
export interface FitProposal {
  id: string; // field:name, as an answer names it
  field: string;
  name: string; // the Project's name
  ticked: boolean;
  choices: string[] | null; // map=<value>, add-kind, unmapped
  clears: number; // the warnings it clears
  says: string;
  note?: string;
}

export interface ProjectRun {
  project: string;
  title: string;
  checked_at: string;
  side: 'labels' | 'project' | 'both';
  applied: boolean;
  write: boolean;
  truncated: boolean;
  items: number;
  skipped: number;
  columns: Record<string, string>; // the Project's fields, by name, with their type
  counts: { matched: number; label_changes: number; project_writes: number; conflicts: number; warnings: number; unmatched: number };
  conflicts: ProjectConflict[];
  unmatched: { number: number; url: string; title: string; reason: string; not_an_issue: boolean }[];
  changes: ProjectChange[];
  fit: FitProposal[]; // what the file lacks for the Project
  first: boolean; // no issue has a sync base yet: the first check
  unmapped_by_choice: string[];
}

// where a field lives on a forge: its target, its Project column, and
// whether the last run found that column (absent before any)
export interface FieldPlace {
  field: string;
  forge: string;
  kind: string;
  to: string;
  default: string;
  column?: string;
  on_project?: boolean;
}

export interface ProjectStatus {
  project: string; // owner/number, "" when none is configured
  write: boolean;
  fields: string[]; // the fields the Project holds as columns
  stated: boolean; // [github-project] fields names them; else they are the default
  last: ProjectRun | null;
  places: FieldPlace[];
  problem?: string;
  unchecked?: string; // configure: why GitHub was not asked
  kept?: string;
}

export function getProject(): Promise<ProjectStatus> {
  return get('/api/github-project');
}

// the Projects of an owner to choose from; '' for the repository's own
export interface ProjectChoices {
  owner: string;
  projects: { number: number; title: string }[];
  problem?: string; // why they can't be listed
}
export const projectChoices = (owner = ''): Promise<ProjectChoices> => get('/api/github-project/choices', { query: { owner: owner || undefined }, background: true });

// route 58: the Project named, as project configure does; the fields it
// holds are written with it
export function configureProject(owner: string, number: number): Promise<ProjectStatus> {
  return send('PUT', '/api/github-project', { body: { owner, number } });
}

// what a fit wrote, or would: the file's diff, and the questions left
export interface Fitted {
  diff: string;
  changes: number;
  clears: number;
  open: FitProposal[];
  written: boolean;
}

// the last check's proposals written to .git-board.toml: those take
// names, the questions settled by answers (by proposal id); dryRun
// answers the diff alone. Written, the check it fitted from is dropped
// (last is null): the next Check reads the new file.
export function fitProject(take: string[], answers: Record<string, string>, dryRun = false): Promise<ProjectStatus & { fitted: Fitted }> {
  return send('POST', '/api/github-project/fit', { reads: dryRun, body: { take, answers }, query: { dry_run: dryRun ? 1 : undefined } });
}

// issue: owner/repo#n, its number alone when one repository has it
export function resolveProject(issue: string, field: string, keep: 'git-board' | 'project'): Promise<ProjectStatus> {
  return send('POST', '/api/github-project/resolve', { body: { issue, field, keep } });
}
