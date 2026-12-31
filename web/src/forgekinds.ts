// The kinds of forge that have a connector (forge/kinds.go), as a person reads
// them. Pure, no "@/" imports: node runs tests on its users.
const names: Record<string, string> = { github: 'GitHub', gitlab: 'GitLab', forgejo: 'Forgejo' };

export const kindName = (kind: string): string => names[kind] ?? kind;

// kindIcon is its icon (GbIcon)
export const kindIcon = (kind: string): 'github' | 'gitlab' | 'branch' => (kind === 'github' || kind === 'gitlab' ? kind : 'branch');

// kindOf is the kind that a host's name says, '' when it says none
export function kindOf(host: string): string {
  const h = host.toLowerCase();
  const first = h.split('.')[0] ?? '';
  if (h === 'github.com') return 'github';
  if (first.includes('gitlab')) return 'gitlab';
  if (h === 'codeberg.org' || first.includes('forgejo') || first.includes('gitea')) return 'forgejo';
  return '';
}

// tokenPage is where a person makes a token with what a copy needs, '' when
// the kind is not known
export function tokenPage(host: string, kind: string): string {
  if (kind === 'github') return `https://${host}/settings/tokens/new?description=git-board&scopes=repo,workflow`;
  if (kind === 'gitlab') return `https://${host}/-/user_settings/personal_access_tokens?name=git-board&scopes=api,write_repository`;
  return kind === 'forgejo' ? `https://${host}/user/settings/applications` : '';
}
export function tokenRights(kind: string): string {
  if (kind === 'github') return 'the scopes repo and workflow';
  if (kind === 'forgejo') return 'to read and write repositories and the user';
  return kind === 'gitlab' ? 'the scopes api and write_repository' : 'to make and write repositories';
}
