// What happened to an issue, in the order it did: its texts whole, and the
// changes between two of them in one line each.
import type { IssueEvent } from '../api/types.ts';
import { describeLabels } from '../history.ts';

export function changeOf(e: IssueEvent): string {
  switch (e.kind) {
    case 'labels':
      return describeLabels(e.added ?? [], e.removed ?? [])
        .map((c) => {
          const values = c.values.map((v) => v.replace(/-/g, ' ')).join(', ');
          if (c.verb === 'set') return `set ${c.field} to ${values}`;
          if (c.verb === 'cleared') return `cleared ${c.field}, which was ${values}`;
          return `${c.verb} ${c.field === 'label' && c.values.length > 1 ? 'labels' : c.field} ${c.values.join(', ')}`;
        })
        .join(', ');
    case 'status':
      return e.status === 'closed' ? 'closed it' : 'opened it again';
    case 'title':
      return `changed the title, which was “${e.was ?? ''}”`;
    default:
      return '';
  }
}

export type Part = { key: string; text: IssueEvent } | { key: string; changes: { id: string; who: string; at: string; says: string }[] };

export function partsOf(events: IssueEvent[]): Part[] {
  const out: Part[] = [];
  for (const e of events) {
    if (e.kind === 'created' || e.kind === 'comment') {
      out.push({ key: e.id, text: e });
      continue;
    }
    const says = changeOf(e);
    if (!says) continue;
    const change = { id: e.id, who: e.author.name, at: e.at, says };
    const last = out.at(-1);
    if (last && 'changes' in last) last.changes.push(change);
    else out.push({ key: `after ${last?.key ?? ''} ${e.id}`, changes: [change] });
  }
  return out;
}
