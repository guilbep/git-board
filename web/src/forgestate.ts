// A forge's icon in the bar (docs/design/issue-head/README.md, 16e and 18;
// docs/prd/issue-head.md, forge badges; docs/spec/sync.md, What came in): GitHub's or
// GitLab's shape; nothing waiting, the bare icon; changes to send, a count
// with an up arrow; changes that came in with the last sync, a count with a
// down arrow; a run going, out of reach, changed on
// both sides: a small badge each, said in words in its name and tooltip.
// Pure: ForgeIcons counts the waiting changes from the events. Its Send
// now, Put it on the forges and Refresh run this issue alone (POST
// /api/sync with issue): the first two ask before they send (asks.ts), and
// oneRunWords says how that run ended.
import { forPage } from './api/error.ts';
import type { Forge, SyncRun } from './api/types.ts';

export type ForgeBadge = 'count' | 'syncing' | 'unreachable' | 'conflict' | null;
export interface ForgeState {
  kind: 'github' | 'gitlab' | 'other';
  badge: ForgeBadge;
  n: number; // changes waiting to be sent
  incoming: number; // changes that came in with the last whole sync
  label: string;
}

export function forgeKind(f: Forge): ForgeState['kind'] {
  const s = `${f.name} ${f.url}`.toLowerCase();
  if (s.includes('github')) return 'github';
  if (s.includes('gitlab')) return 'gitlab';
  return 'other';
}

const plural = (n: number, one: string, many = `${one}s`) => `${n} ${n === 1 ? one : many}`;

// The order when two apply: out of reach, then changed on both sides, then
// a run going, then the counts (to send, came in: a pill each). kind: the
// forge's, when known; else the link's name and URL say.
export function forgeState(f: Forge, waiting: number, o: { kind?: string | undefined; running?: boolean | undefined; left?: string | undefined; conflict?: boolean | undefined; incoming?: number | undefined } = {}): ForgeState {
  const name = `${f.name}${f.number ? ` #${f.number}` : ''}`;
  const kind = o.kind === 'github' || o.kind === 'gitlab' ? o.kind : forgeKind(f);
  const incoming = o.incoming ?? 0;
  const base = { kind, n: waiting, incoming };
  if (o.left) return { ...base, badge: 'unreachable', label: `${name}: out of reach (${o.left})` };
  if (o.conflict) return { ...base, badge: 'conflict', label: `${name}: changed here and there since the last sync` };
  if (o.running) return { ...base, badge: 'syncing', label: `${name}: syncing now` };
  const said = [
    waiting > 0 && `${plural(waiting, 'change')} wait${waiting === 1 ? 's' : ''} to be sent`,
    incoming > 0 && `${plural(incoming, 'change')} came in with the last sync`,
  ].filter(Boolean);
  if (said.length) return { ...base, badge: 'count', label: `${name}: ${said.join(', ')}` };
  return { ...base, badge: null, label: `${name}: in sync` };
}

// keptBack says what a run that ended done did not do, and why: a forge left
// out, something kept private, creations held for consent (consent: how to
// give it, from there).
export function keptBack(steps: SyncRun['steps'], consent: string): string[] {
  const said: string[] = [];
  for (const st of steps) {
    if (st.what === 'left') said.push(`${st.forge || 'A forge'} was left out: ${st.line ?? ''}.`);
    if (st.what === 'kept') said.push(`Kept off ${st.forge || 'a forge'}: something of it came from a project that is not public. publish-private under [forges] sends it.`);
    if (st.what === 'held') said.push(`Not put on ${st.forge || 'a forge'}: a first sync there, or many issues at once, needs consent. ${consent}`);
  }
  return said;
}

// oneRunWords says how one issue's run ended, in the forge popover: sent
// (waiting: the changes that waited when it started), put on the forges,
// refreshed, or why not. A run that ends done can still have left a forge
// out, held a creation for consent, or had a field refused: those say it.
export function oneRunWords(run: Pick<SyncRun, 'state' | 'way' | 'error' | 'report' | 'steps' | 'tallies' | 'checking' | 'unsent'>, waiting: number): string {
  if (run.state === 'failed') return `Not synced: ${run.error || 'the run failed'}.`;
  if (run.state === 'stopped') return run.checking ? 'Stopped. Nothing was sent.' : 'Stopped. What was sent stays sent.';
  const r = run.report;
  const said: string[] = [];
  if (run.way === 'pull') said.push(r?.updated || r?.created ? 'Refreshed: the forges’ changes came in.' : 'Refreshed: nothing new on the forges.');
  else if (r?.posted) said.push(`Put on ${plural(r.posted, 'forge')}.`);
  else if (r?.pushed) said.push(waiting ? `Sent: ${plural(waiting, 'change')}.` : 'Sent.');
  said.push(...keptBack(run.steps, 'A Sync in Settings asks for it.'));
  const refused = run.tallies.find((t) => t.what.startsWith('warning: '));
  if (refused) said.push(`Refused: ${refused.examples[0]?.line ?? refused.what.slice('warning: '.length)}.`);
  for (const line of run.unsent ?? []) said.push(`${forPage(line)}.`);
  if (!said.length) said.push('Nothing to send: the forges have it all.');
  return said.join(' ');
}
