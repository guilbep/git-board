// A theme of five colours: the person's own file, or Omarchy's (home/looks.go).
// The others are made of these, each text readable on what it stands on.
// Pure, so that node's tests can read it.
export interface Five {
  name: string;
  ground: string;
  ink: string;
  main: string;
  needs: string;
  rail?: string | undefined;
}
export interface Made {
  dark: boolean;
  vars: Record<string, string>;
}

type RGB = [number, number, number];
const read = (hex: string) => [1, 3, 5].map((i) => parseInt(hex.slice(i, i + 2), 16)) as RGB;
const write = (c: RGB) => '#' + c.map((v) => Math.round(v).toString(16).padStart(2, '0')).join('');
export const mix = (a: string, b: string, t: number) => {
  const [x, y] = [read(a), read(b)];
  return write(x.map((v, i) => v + (y[i]! - v) * t) as RGB);
};
const light = (hex: string) => {
  const [r, g, b] = read(hex).map((v) => (v / 255 <= 0.04045 ? v / 255 / 12.92 : ((v / 255 + 0.055) / 1.055) ** 2.4)) as RGB;
  return 0.2126 * r + 0.7152 * g + 0.0722 * b;
};
export const contrast = (a: string, b: string) => {
  const [x, y] = [light(a), light(b)];
  return (Math.max(x, y) + 0.05) / (Math.min(x, y) + 0.05);
};
// black or white, the one that reads better on c
const over = (c: string) => (contrast('#000000', c) > contrast('#ffffff', c) ? '#000000' : '#ffffff');
// c as it is where it reads on all of these grounds, else nearer to black or white
function on(c: string, least: number, ...grounds: string[]): string {
  const end = over(grounds[0]!);
  for (let t = 0; t < 1; t += 0.04) {
    const m = mix(c, end, t);
    if (grounds.every((g) => contrast(m, g) >= least)) return m;
  }
  return end;
}

export function made(t: Five): Made {
  const bg = t.ground.toLowerCase();
  const dark = over(bg) === '#ffffff';
  const panel = mix(bg, over(bg), 0.05);
  const ink = on(t.ink, 7, bg, panel);
  const tint = (c: string) => mix(bg, c, dark ? 0.2 : 0.13);
  const [coolBg, warmBg] = [tint(t.main), tint(t.needs)];
  const cool = on(t.main, 4.6, bg, panel, coolBg);
  const warm = on(t.needs, 4.6, bg, panel, warmBg);
  const rail = t.rail?.toLowerCase() || (dark ? mix(bg, '#000000', 0.35) : mix(t.main, '#000000', 0.62));
  const railOn = mix(rail, over(rail), 0.16);
  return {
    dark,
    vars: {
      '--bg': bg,
      '--panel': panel,
      '--line': mix(bg, ink, 0.17),
      '--edge': on(mix(bg, ink, 0.45), 3.1, bg, panel),
      '--ink': on(ink, 7, bg, panel, coolBg, warmBg),
      '--dim': on(mix(ink, bg, 0.3), 4.6, bg, panel, coolBg),
      '--cool': cool,
      '--on-cool': over(cool),
      '--cool-bg': coolBg,
      '--warm': warm,
      '--on-warm': over(warm),
      '--warm-bg': warmBg,
      '--code-key': on(dark ? '#9cc7ff' : '#1d4f91', 4.6, bg, panel),
      '--code-text': on(dark ? '#a1e4ae' : '#1f6b3a', 4.6, bg, panel),
      '--code-value': on(dark ? '#e5bfff' : '#7a3aa0', 4.6, bg, panel),
      '--rail': rail,
      '--rail-ink': on(mix(over(rail), rail, 0.08), 7, rail, railOn),
      '--rail-dim': on(mix(over(rail), rail, 0.3), 4.6, rail, railOn),
      '--rail-on': railOn,
    },
  };
}
