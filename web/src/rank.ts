// A card's rank (GB-69): a number field named rank, a plain label
// (rank:1536). A card dropped between two cards takes the midpoint of its
// neighbours: one label change, the same order on every clone. Pure, no
// "@/" imports: node runs rank.test.ts on it.
import type { Issue } from './api/types.ts';
import { fieldValues } from './fields.ts';

export const RANK = 'rank';
const STEP = 1024;

// rankOf is a card's rank: its first rank label, as the server sorts by.
export function rankOf(issue: Issue): number | undefined {
  const v = fieldValues(issue.labels, RANK)[0];
  const n = v === undefined || v === '' ? NaN : Number(v);
  return Number.isFinite(n) ? n : undefined;
}

// rankBetween is a rank between two neighbours: the midpoint, a step
// before the first at the top, a step after the last at the bottom, 0 in an
// empty lane.
export function rankBetween(above?: number, below?: number): number {
  if (above === undefined) return below === undefined ? 0 : below - STEP;
  if (below === undefined) return above + STEP;
  return (above + below) / 2;
}

// ranksFor is what a drop at `at` (an index in the lane as shown, the
// dragged card still in it when it comes from there) writes: the dragged
// card's rank, and a rank for every card above it that has none, so that
// each card stays where the user sees it. One write a card.
export function ranksFor(lane: Issue[], dragged: Issue, at: number): { issue: Issue; rank: number }[] {
  const rest = lane.filter((i) => i.id !== dragged.id);
  const pos = lane.slice(0, at).filter((i) => i.id !== dragged.id).length;
  const order = [...rest.slice(0, pos), dragged, ...rest.slice(pos)];
  const writes: { issue: Issue; rank: number }[] = [];
  let prev: number | undefined;
  for (const [i, issue] of order.slice(0, pos + 1).entries()) {
    const own = issue === dragged ? undefined : rankOf(issue);
    if (own !== undefined) {
      prev = own;
      continue;
    }
    // the next card below that keeps its rank
    const next = order.slice(i + 1).find((x) => x !== dragged && rankOf(x) !== undefined);
    prev = rankBetween(prev, next && rankOf(next));
    writes.push({ issue, rank: prev });
  }
  return writes;
}

// rankLabels is one card's label change: every rank label out, the new in.
export function rankLabels(issue: Issue, rank: number): { add: string[]; remove: string[] } {
  const label = `${RANK}:${rank}`;
  return { add: [label], remove: issue.labels.filter((l) => l.startsWith(`${RANK}:`) && l !== label) };
}
