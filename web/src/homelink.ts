// The way back to home, for a board that home opened: home gives its own
// address in ?home=. It is taken out of the address, and kept for this tab.
const KEY = 'gb.home.back';

// homeOf is the address when it is one of a home: a page of this computer.
export function homeOf(text: string | null): string {
  try {
    const u = new URL(text ?? '');
    return u.protocol === 'http:' && ['localhost', '127.0.0.1', '[::1]'].includes(u.hostname) && u.pathname === '/home/' && !u.search && !u.username ? u.href : '';
  } catch {
    return '';
  }
}

// withHome is a board's address with the way back in it.
export function withHome(board: string, home: string): string {
  const u = new URL(board);
  u.searchParams.set('home', home);
  return u.href;
}

function take(): string {
  try {
    const u = new URL(location.href);
    const given = u.searchParams.get('home');
    if (given !== null) {
      u.searchParams.delete('home');
      history.replaceState(history.state, '', u);
      const home = homeOf(given);
      if (home) sessionStorage.setItem(KEY, home);
    }
    return homeOf(sessionStorage.getItem(KEY));
  } catch {
    return ''; // no storage, or no page: a test
  }
}

export const homeLink = take();
