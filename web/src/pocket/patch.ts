// A patch as rows: each with its line number in the new file (a line taken
// out: in the old one).
export interface Line { is: 'add' | 'cut' | 'same' | 'jump'; n: string; text: string }

const made = new Map<string, Line[]>(); // asked at each render
export function lines(patch: string): Line[] {
  const had = made.get(patch);
  if (had) return had;
  let was = 0;
  let now = 0;
  const out = patch ? patch.split('\n').map((l): Line => {
    const jump = /^@@ -(\d+)(?:,\d+)? \+(\d+)(?:,\d+)? @@(.*)$/.exec(l);
    if (jump) {
      was = Number(jump[1]);
      now = Number(jump[2]);
      return { is: 'jump', n: '', text: jump[3]?.trim() || '…' };
    }
    const c = l[0];
    if (c === '+') return { is: 'add', n: String(now++), text: l.slice(1) };
    if (c === '-') return { is: 'cut', n: String(was++), text: l.slice(1) };
    if (c === '\\') return { is: 'jump', n: '', text: l.slice(2) };
    was++;
    return { is: 'same', n: String(now++), text: l.slice(1) };
  }) : [];
  if (made.size > 50) made.clear();
  made.set(patch, out);
  return out;
}
