// The boxes of a text as a person wrote it: - [ ] and - [x].
export interface Mark { at: number; on: boolean } // at: where its x or its space stands

export function marksIn(body: string): Mark[] {
  const out: Mark[] = [];
  let at = 0;
  let fence = '';
  // a comment shows nothing: blanked, so that the places stay
  const seen = body.replace(/<!--[\s\S]*?-->/g, (c) => c.replace(/[^\n]/g, ' '));
  for (const line of seen.split('\n')) {
    const f = /^[\s>]*(?:(?:[-*+]|\d+[.)])\s+)?(`{3,}|~{3,})/.exec(line)?.[1];
    if (fence) {
      if (f?.startsWith(fence)) fence = '';
    } else if (f) fence = f;
    else {
      const m = /^([\s>]*(?:[-*+]|\d+[.)])\s+\[)([ xX])\]\s+\S/.exec(line);
      if (m) out.push({ at: at + m[1]!.length, on: m[2] !== ' ' });
    }
    at += line.length + 1;
  }
  return out;
}
export const mark = (body: string, at: number, on: boolean) => body.slice(0, at) + (on ? 'x' : ' ') + body.slice(at + 1);
