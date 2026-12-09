// A tab keeps the page code it loaded: after an upgrade of git-board, the
// server serves new code and the tab runs the old (a fix that "does not
// work"). The server's restart drops the live stream, so on each
// reconnection (live.ts) the page reads its own HTML again, and says so
// when the entry script it names is another one.
import { ref } from 'vue';

export const newBuild = ref(false);

// entryOf is the entry script an index.html names, "" for none.
export function entryOf(html: string): string {
  return /<script[^>]*\btype="module"[^>]*\bsrc="([^"]+)"/.exec(html)?.[1] ?? '';
}

// isNewBuild says whether html names another entry script than mine; an
// HTML with none (an error page) says nothing.
export function isNewBuild(mine: string, html: string): boolean {
  const theirs = entryOf(html);
  return !!mine && !!theirs && theirs !== mine;
}

export async function lookForNewBuild(): Promise<void> {
  const mine = document.querySelector('script[type="module"][src]')?.getAttribute('src') ?? '';
  if (!mine || newBuild.value) return;
  try {
    const r = await fetch(location.pathname, { cache: 'no-store' });
    if (r.ok && isNewBuild(mine, await r.text())) newBuild.value = true;
  } catch {
    // the server is away: the next reconnection looks again
  }
}
