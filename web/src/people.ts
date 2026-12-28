// The conversation's people, at the end of the tab row (README 16f): the
// author, then each commenter by their latest comment, newest first; the
// viewer marked. Pure: PeopleButton draws them.
import type { IssueEvent, Person } from './api/types.ts';

export interface PersonRow {
  person: Person;
  role: 'opened it' | 'commented';
  you: boolean;
}

export function peopleOf(author: Person, events: IssueEvent[], meId: string): PersonRow[] {
  const rows: PersonRow[] = [{ person: author, role: 'opened it', you: !!meId && author.id === meId }];
  const comments = events.filter((e) => e.kind === 'comment').sort((a, b) => Date.parse(b.at) - Date.parse(a.at));
  for (const c of comments) {
    if (rows.some((r) => r.person.id === c.author.id)) continue;
    rows.push({ person: c.author, role: 'commented', you: !!meId && c.author.id === meId });
  }
  return rows;
}

export const peopleLabel = (n: number) => `${n} in this conversation`;

// personByLogin is the person a person field's login names (assignee:alice,
// @alice), among the people GET /api/people lists: case doesn't matter, a
// leading @ neither. Unknown: undefined, and the page shows the login.
export function personByLogin(identities: Person[] | null | undefined, login: string): Person | undefined {
  const l = login.replace(/^@/, '').toLowerCase();
  return identities?.find((p) => p.login?.toLowerCase() === l);
}

// avatarSrc is where the page loads a person's picture from. GitHub's and
// Gravatar's are public, and load as they are, and so are a Forgejo's. Another forge's (GitLab's
// uploads) often needs its session, which the page hasn't: the server
// fetches it with the forge's token (/api/media).
export function avatarSrc(src: string | undefined, mediaURL: (url: string) => string): string | undefined {
  if (!src) return undefined;
  return /^https:\/\/((avatars\.githubusercontent\.com|gravatar\.com)\/|[^/]+\/avatars\/[0-9a-f]{32,64}(\?|$))/.test(src) ? src : mediaURL(src);
}

// the groups of Settings › People: each person that shows as themselves,
// then those shown as them
export function peopleGroups<T extends { id: string; shown_as?: string }>(items: T[]): { first: T; others: T[] }[] {
  return items
    .filter((p) => !p.shown_as)
    .map((first) => ({ first, others: items.filter((p) => p.shown_as === first.id) }));
}
