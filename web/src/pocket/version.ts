// The versions a release can have: rules alone.
export function nexts(last: string): { say: string; version: string }[] {
  const m = /(\d+)\.(\d+)\.(\d+)/.exec(last);
  if (!m) return [{ say: 'The first', version: '0.1.0' }, { say: 'Ready for all', version: '1.0.0' }];
  const [a, b, c] = m.slice(1).map(Number) as [number, number, number];
  return [{ say: 'Fixes', version: `${a}.${b}.${c + 1}` }, { say: 'Something new', version: `${a}.${b + 1}.0` }, { say: 'It breaks something', version: `${a + 1}.0.0` }];
}
// what came in: the pull requests, or the commits where there are none
export function cameIn(messages: string[]): string[] {
  const pulls = messages.flatMap((m) => {
    const [first = '', , title = ''] = m.split(/\r?\n/);
    const n = /^Merge pull request #(\d+)/.exec(first)?.[1];
    if (n) return [`${title || first} #${n}`];
    const squashed = /^(.+) \(#(\d+)\)$/.exec(first);
    return squashed ? [`${squashed[1]} #${squashed[2]}`] : [];
  });
  return (pulls.length ? pulls : messages.map((m) => m.split(/\r?\n/)[0]!)).reverse(); // the latest first
}
// a workflow that a person starts with a version, as git-board's release.yml
export function takesVersion(yml: string): boolean {
  const at = /^([ \t]*)workflow_dispatch:[ \t]*(?:#.*)?$/m.exec(yml);
  if (!at) return false;
  const rest = yml.slice(at.index + at[0].length).split(/\r?\n/).slice(1);
  const end = rest.findIndex((l) => l.trim() && !l.trim().startsWith('#') && l.search(/\S/) <= at[1]!.length);
  return (end < 0 ? rest : rest.slice(0, end)).some((l) => /^\s+version:\s*(#.*)?$/.test(l));
}
