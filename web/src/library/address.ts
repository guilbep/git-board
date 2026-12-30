// The addresses of the page. Pure, so that node's tests can read them.
export const searchHref = (filter = '') => `#/issues/${encodeURIComponent(filter)}`;
// the words that keep a search to one repository, or to a folder of them
export const within = (path: string) => `repo:${/\s/.test(path) ? `"${path}"` : path}`;

export type View = 'library' | 'today' | 'worktrees' | 'organizations' | 'settings' | 'issues' | 'issue';
// viewOf reads an address, #/issues/<filter> or #/issue/<name>: name is that
// text, '' where the view has none
export function viewOf(hash: string): { view: View; name: string; query: string } {
  const [path = '', query = ''] = hash.replace(/^#\/?/, '').split('?');
  const [, kind, rest = ''] = /^(issues?)(?:\/(.*))?$/.exec(path) ?? [];
  if (kind) {
    let name = rest;
    try {
      name = decodeURIComponent(rest);
    } catch {
      // written by hand: taken as it is
    }
    return { view: kind === 'issue' && name ? 'issue' : 'issues', name: name.trim(), query: '' };
  }
  return { view: path === 'today' || path === 'worktrees' || path === 'organizations' || path === 'settings' ? path : 'library', name: '', query: path.startsWith('code=') ? '' : query };
}
