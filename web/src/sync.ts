// The sync's state (GET /api/sync): the forges, the git remotes and the
// run, shared by the header and Settings › Sync. A run's steps come as
// progress events (live.ts): onStep keeps the last count (current), adds
// the steps a person reads whole, and takes the tallies as they stand: a
// check of 1,000 issues is a few tallies, never 5,000 rows.
import { ref } from 'vue';
import { getSync, quietFetch, readDue, type RemoteResult, type SyncForge, type SyncStatus } from '@/api';
import { kindName } from '@/forgekinds';
import { ago } from '@/work';
import { pushes } from '@/me';
import type { LiveEvent } from '@/live';

export const syncStatus = ref<SyncStatus | null>(null);

export async function loadSync(): Promise<void> {
  try {
    const was = syncStatus.value?.run;
    const run = (syncStatus.value = await getSync()).run;
    // a whole sync ended since the last look, here or elsewhere: what
    // waited on origin is stale until the next fetch
    if (was && run && run.state !== 'running' && (run.id !== was.id || was.state === 'running') && run.scope === 'all' && !run.dry_run && !run.checking) waiting.value = null;
  } catch {
    syncStatus.value = null;
  }
}

// what waits on origin (GB-42): the fetch on open's answer, then each
// Fetch a person presses. Null when unknown, or once a pull, a push or a
// sync made it stale
export const waiting = ref<RemoteResult | null>(null);

// noteRemote keeps what a remote's action says of origin: a fetch's
// counts, a pull or a push makes them stale
export function noteRemote(r: RemoteResult): void {
  if (r.remote === 'origin') waiting.value = r.action === 'fetch' ? r : null;
}

// fetchOnOpen asks origin what waits, once a page load, in the
// background: an offline server, a remote that doesn't answer, a board
// kept elsewhere than git all leave it unknown, said nowhere
let fetched = false;
export async function fetchOnOpen(): Promise<void> {
  if (fetched || !pushes.value || !syncStatus.value?.remotes.includes('origin') || syncStatus.value.run?.state === 'running') return;
  fetched = true;
  try {
    noteRemote(await quietFetch('origin'));
  } catch {
    // silent: the Sync page's Fetch says why
  }
}

export function onStep(e: LiveEvent): void {
  const run = syncStatus.value?.run;
  if (e.kind !== 'progress' || run?.state !== 'running' || (e.id && e.id !== run.id)) return;
  if (e.tallies) run.tallies = e.tallies;
  if (!e.step) return;
  if (e.step.what === 'progress') run.current = e.step;
  else run.steps.push(e.step);
}

// the forges a read takes issues in from: not a backup, which is only written to
const readable = (f: SyncForge) => f.sync && f.way !== 'push';

// ageOf says how old the board is: the forge that was read longest ago, and
// each one on a line. Null with none to read.
export function ageOf(forges: SyncForge[], now: Date): { words: string; each: string } | null {
  const of = forges.filter(readable);
  if (!of.length) return null;
  const said = (f: SyncForge) => {
    if (!f.read_at) return 'never read here';
    const t = ago(f.read_at, now);
    return t === 'just now' ? `read ${t}` : `read ${t} ago`;
  };
  const oldest = of.reduce((a, b) => ((a.read_at ?? '') <= (b.read_at ?? '') ? a : b));
  return { words: `${kindName(oldest.kind)} ${said(oldest)}`, each: of.map((f) => `${kindName(f.kind)} · ${f.project}: ${said(f)}`).join('\n') };
}

// The forges are read by themselves while the page is seen: once it shows,
// then every 15 minutes. The server says if it is due, and does it.
const EACH = 15 * 60_000;
let triedAt = 0;
export async function readByItself(now = Date.now()): Promise<void> {
  const st = syncStatus.value;
  if (!st?.alone || !pushes.value || document.hidden || st.run?.state === 'running' || now - triedAt < EACH) return;
  if (!st.forges.some((f) => readable(f) && f.read_at && now - Date.parse(f.read_at) > EACH)) return;
  triedAt = now;
  try {
    await readDue();
  } catch {
    // silent: the age says it
  }
}
