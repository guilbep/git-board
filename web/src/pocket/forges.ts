// The forges Pocket speaks to. A repository's name says which: GitHub's is
// owner/name, any other begins with its host.
import * as gh from './github.ts';
import { gitlab } from './gitlab.ts';
import { GITHUB, hostOf } from './hosts.ts';
import type { About, Choices, Comment, Edit, Issue, Login, Note, Pull, Say, Way } from './types.ts';

export interface Forge {
  say: string; // its name, for a person
  refuses: boolean; // a review can ask for changes
  ownReviews: boolean; // a person can approve what they opened
  web(repo: string, n: number, pull: boolean): string;
  whoAmI(token: string): Promise<string>;
  repos(token: string): Promise<{ full: string; owner: string; name: string; about: About }[]>;
  folder(token: string, repo: string, path: string): Promise<string[]>; // the names in it
  file(token: string, repo: string, path: string): Promise<string>; // in base64
  issues(token: string, repo: string, since: string): AsyncGenerator<Issue[]>;
  issue(token: string, repo: string, n: number): Promise<Issue>;
  comments(token: string, repo: string, n: number): Promise<Comment[]>;
  addComment(token: string, repo: string, n: number, body: string): Promise<void>;
  addIssue(token: string, repo: string, title: string, body: string): Promise<Issue>;
  setOpen(token: string, repo: string, n: number, open: boolean): Promise<Issue>;
  choices(token: string, repo: string): Promise<Choices>;
  edit(token: string, repo: string, n: number, e: Edit): Promise<Issue>;
  commentThere(token: string, repo: string, n: number, login: string, body: string, since: string): Promise<boolean>;
  issueThere(token: string, repo: string, login: string, title: string, body: string, since: string): Promise<number | undefined>;
  pull(token: string, repo: string, n: number): Promise<Pull>;
  review(token: string, repo: string, n: number, sha: string, say: Say, body: string, notes: Note[]): Promise<void>;
  ways(token: string, repo: string): Promise<Way[]>; // none: this person may not merge there
  merge(token: string, repo: string, n: number, read: Pull, way: Way): Promise<void>; // the commit and the branch that were read, or nothing
  asked(token: string, login: string): Promise<string[]>;
}

const forges = new Map<string, Forge>([
  [GITHUB, { ...gh, say: 'GitHub', refuses: true, ownReviews: false, web: (repo, n, pull) => `https://github.com/${repo}/${pull ? 'pull' : 'issues'}/${n}` }],
]);
// any other host is a GitLab: never GitHub, which would be sent its token
export function forgeAt(host: string): Forge {
  if (!forges.has(host)) forges.set(host, gitlab(host));
  return forges.get(host)!;
}
export const forgeOf = (repo: string): Forge => forgeAt(hostOf(repo));
export const hostOfLogin = (l: Login) => l.host ?? GITHUB;
export const tokenPage = (host: string) =>
  host === GITHUB
    ? 'https://github.com/settings/personal-access-tokens/new?name=git-board+Pocket&description=Issues+on+my+phone&issues=write&pull_requests=write&statuses=read&actions=read'
    : `https://${host}/-/user_settings/personal_access_tokens?name=git-board+Pocket&scopes=api`;
