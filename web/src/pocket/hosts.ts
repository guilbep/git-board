// The forges this page may speak to: two of its own, and the GitLabs a person
// adds by hand. pocket/index.html allows any https address; this narrows it to
// these, before anything is asked (main.ts imports it first). A policy can be
// added to a page, never widened: a new address counts at the next loading.
export const GITHUB = 'github.com';
const OWN = [GITHUB, 'gitlab.com'];
const KEY = 'git-board-pocket-hosts';

// hostIn reads the host in what a person wrote: a name, or any address there.
// '' when there is none. It goes into the policy, so it is plain letters
export function hostIn(typed: string): string {
  const said = typed.trim();
  if (/^(?!https:)[a-z]+:\/\//i.test(said)) return ''; // a token goes over https alone
  try {
    const { host } = new URL(/^https:/i.test(said) ? said : `https://${said}`);
    return /^[a-z0-9-]+(\.[a-z0-9-]+)+(:\d+)?$/.test(host) ? host : '';
  } catch {
    return '';
  }
}
function read(): string[] {
  try {
    const kept: unknown = JSON.parse(localStorage.getItem(KEY) ?? '[]');
    return Array.isArray(kept) ? kept.filter((h): h is string => typeof h === 'string' && hostIn(h) === h && !OWN.includes(h)) : [];
  } catch {
    return [];
  }
}
export const added = read();
export const hosts = [...OWN, ...added];

export const policyOf = (all: string[]) => {
  const labs = all.filter((h) => h !== GITHUB).map((h) => ` https://${h}`).join('');
  return `connect-src 'self' https://api.github.com${labs}; img-src 'self' data: https://github.com https://*.githubusercontent.com${labs}`;
};
export function narrow(): void {
  const m = document.createElement('meta');
  m.httpEquiv = 'Content-Security-Policy';
  m.content = policyOf(hosts);
  document.head.append(m);
}

// keepHosts writes the addresses down and loads the page again with them
export function keepHosts(list: string[]): void {
  localStorage.setItem(KEY, JSON.stringify([...new Set(list)].filter((h) => !OWN.includes(h))));
  location.reload();
}
export const forgetHosts = () => localStorage.removeItem(KEY);

// A repository's name says which host: GitHub's is owner/name, any other
// begins with its host
export const hostOf = (repo: string): string => {
  const first = repo.split('/')[0]!;
  return first.includes('.') ? first : GITHUB; // no owner on GitHub has a dot
};
