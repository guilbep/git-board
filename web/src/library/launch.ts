// What Ctrl K finds: repositories, worktrees, issues, the places of the page
// and what it does. Pure, so that node's tests can read it.
import type { HomeRepository } from '../api/home.ts';
import type { IconName } from '../design/icons.ts';

export interface Thing {
  id: string; // of its own among them all
  name: string;
  also: string; // where it is, and other words that find it
  says: string; // what a press on it does
  icon: IconName;
  repo?: HomeRepository | undefined; // its face, in place of the icon
  asked?: true; // only for who writes a word
  go: () => void;
  show?: () => void; // Shift Enter: shows it here, where go opens it elsewhere
}

// how well the words fit: 0 the best, null not at all
function rank(t: Thing, words: string[]): number | null {
  const name = t.name.toLowerCase();
  const also = t.also.toLowerCase();
  let sum = 0;
  for (const w of words) {
    if (name === w) continue;
    if (name.startsWith(w)) sum += 1;
    else if (name.split(/[^\p{L}\p{N}]+/u).some((p) => p.startsWith(w))) sum += 2;
    else if (name.includes(w)) sum += 3;
    else if (also.includes(w)) sum += 6;
    else return null;
  }
  return sum;
}

// fits are the best of them, the first given first where two fit alike
export function fits(all: Thing[], typed: string, most = 9): Thing[] {
  const words = typed.toLowerCase().split(/\s+/).filter(Boolean);
  if (!words.length) return all.filter((t) => !t.asked).slice(0, most);
  return all
    .map((t) => ({ t, n: rank(t, words) }))
    .filter((x): x is { t: Thing; n: number } => x.n !== null)
    .sort((a, b) => a.n - b.n)
    .slice(0, most)
    .map((x) => x.t);
}
