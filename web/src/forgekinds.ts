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
