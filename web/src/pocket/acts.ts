// What one swipe or one press does with an issue, and how it is taken back.
import { ref, shallowRef } from 'vue';
import type { PkIconName } from './PkIcon.vue';
import { agent } from './agent.ts';
import { LANES, laneOf, laters, toLane, type Kind } from './now.ts';
import { go, hrefOf } from './route.ts';
import { UNDO, choicesOf, facts, issues, kindHere, know, later, off, put, sending, take, waiting, waits, type Fresh } from './state.ts';
import type { Issue, Label, Tick, Waiting } from './types.ts';

export interface Toast { icon: PkIconName; word: string; undo: () => Promise<unknown>; other?: string } // other: the issue whose day one may still choose
export const toast = shallowRef<Toast>();
let ends = 0;
function told(t: Toast, since = Date.now()): void {
  clearTimeout(ends);
  toast.value = t;
  // gone before what it takes back is sent
  ends = window.setTimeout(() => (toast.value = undefined), since + UNDO - 500 - Date.now());
}
export async function undo(): Promise<void> {
  const t = toast.value;
  toast.value = undefined;
  await t?.undo();
}
// each stays on the phone while it can be taken back (state.ts, put)
async function change(icon: PkIconName, word: string, list: Fresh<Waiting>[], more?: () => unknown): Promise<void> {
  const since = Date.now(); // a slow disk must not leave Undo there once it is sent
  const ids: string[] = [];
  for (const w of list) ids.push(await put(w, true));
  if (ids.length) told({ icon, word, undo: () => Promise.all([...ids.map(take), more?.()]) }, since);
}

export async function away(i: Issue, day = laters().find((l) => l.word === 'Tomorrow')!): Promise<void> {
  const was = later.value.get(i.key);
  await off(i.key, { until: day.until, updated: i.updated });
  told({ icon: 'clock', word: day.word, undo: () => off(i.key, was), other: i.key });
}
// several at once, taken back at once
export async function awayAll(list: Issue[], day: { word: string; until: string }): Promise<void> {
  const was = list.map((i) => [i.key, later.value.get(i.key)] as const);
  for (const i of list) await off(i.key, { until: day.until, updated: i.updated });
  told({ icon: 'clock', word: `${list.length}: ${day.word}`, undo: async () => {
    for (const [key, l] of was) await off(key, l);
  } });
}
export const closeAll = (list: Issue[]) => change('check', `${list.length} closed`, list.map((i) => ({ kind: 'state', repo: i.repo, number: i.number, open: false })));
export const labelAll = (list: Issue[], l: Label, on: boolean) =>
  change('tag', on ? l.name : `No ${l.name}`, list.filter((i) => i.labels.some((x) => x.name === l.name) !== on).map((i) => ({ kind: 'edit', repo: i.repo, number: i.number, labels: { add: on ? [{ ...l }] : [], drop: on ? [] : [l.name] } })));
// the rows that are chosen: none while it is undefined
export const picked = ref<Set<string>>();
addEventListener('hashchange', () => (picked.value = undefined));
export const back = (i: Issue) => off(i.key);
export const close = (i: Issue) => change('check', 'Closed', [{ kind: 'state', repo: i.repo, number: i.number, open: false }]);
export const open = (i: Issue) => change('undo', 'Open again', [{ kind: 'state', repo: i.repo, number: i.number, open: true }]);
export const answer = (i: Issue, body: string) => change('chat', 'Answered', [{ kind: 'comment', repo: i.repo, number: i.number, body }]);
export async function repair(i: Issue): Promise<void> {
  await change('agent', `Asked @${agent.value}`, [{ kind: 'comment', repo: i.repo, number: i.number, body: `@${agent.value} please repair the checks that failed: ${facts.value.get(i.key)?.bad?.join(', ')}.` }], () => know(i.key, { told: undefined }));
  await know(i.key, { told: facts.value.get(i.key)?.sha }); // asked once for a commit
}

// pressed twice before it was sent: nothing to send
export async function tick(i: Issue, t: Tick): Promise<void> {
  const had = waiting.value.findLast((w) => w.kind === 'edit' && w.repo === i.repo && w.number === i.number && w.id !== sending.value && w.ticks?.some((x) => x.say === t.say && x.n === t.n && x.on !== t.on));
  if (!had) return change('check', t.on ? 'Ticked' : 'Unticked', [{ kind: 'edit', repo: i.repo, number: i.number, ticks: [t] }]);
  toast.value = undefined;
  await take(had.id);
}
// the labels that a repository has, on its issues here and in its list
export async function labelsOf(repo: string) {
  const has = [...issues.value.values()].filter((x) => x.repo === repo).flatMap((x) => x.labels);
  return [...new Map([...((await choicesOf(repo))?.labels ?? []), ...has].map((l) => [l.name, l])).values()];
}
export async function toStep(i: Issue, lane: number): Promise<void> {
  const l = toLane(i, lane, await labelsOf(i.repo));
  const at = { repo: i.repo, number: i.number };
  await change(LANE_ICONS[lane]!, LANES[lane]!, [
    ...(l.add.length || l.drop.length ? [{ kind: 'edit' as const, ...at, labels: l }] : []),
    ...(i.open === (lane === 3) ? [{ kind: 'state' as const, ...at, open: lane !== 3 }] : []),
  ]);
}
export const LANE_ICONS: PkIconName[] = ['list', 'play', 'eye', 'check'];

// the word and the icon of each kind, the same everywhere
export const KINDS: Record<Kind, { word: string; icon: PkIconName }> = {
  read: { word: 'Read', icon: 'eye' }, merge: { word: 'Merge', icon: 'branch' }, repair: { word: 'Repair', icon: 'agent' },
  answer: { word: 'Answer', icon: 'chat' }, do: { word: 'Do', icon: 'play' }, going: { word: 'Under way', icon: 'clock' },
};
export interface Swipe { icon: PkIconName; word: string; warm?: boolean; go: () => unknown }
export const at = (i: Issue, what: string) => `${hrefOf(i)}/${what}`;
// a review and a merge open their page: neither happens by a swipe on a list
export function swipes(i: Issue): { left?: Swipe | undefined; right?: Swipe | undefined } {
  const kind = kindHere(i);
  if (!kind) return {};
  if (kind === 'later') return { left: { icon: 'undo', word: 'Back', go: () => back(i) } };
  const s = KINDS[kind];
  const to: Partial<Record<Kind, () => unknown>> = { read: () => go(at(i, 'read')), merge: () => go(hrefOf(i)), repair: () => repair(i), answer: () => go(at(i, 'answer')) };
  return {
    left: { icon: 'clock', word: 'Later', go: () => away(i) },
    right: to[kind] ? { ...s, warm: true, go: to[kind] } : kind === 'do' && !i.pull ? { icon: 'check', word: 'Close', go: () => close(i) } : undefined,
  };
}
export function steps(i: Issue): { left?: Swipe | undefined; right?: Swipe | undefined } {
  if (i.pull) return {}; // it moves by its review and its merge
  const lane = laneOf(i);
  const to = (n: number): Swipe | undefined => (LANES[n] ? { icon: LANE_ICONS[n]!, word: LANES[n], go: () => toStep(i, n) } : undefined);
  return { left: to(lane - 1), right: to(lane + 1) };
}

// the next that waits, after this one
export function toNext(key: string): void {
  const n = waits.value.find((x) => x.i.key !== key);
  go(n ? (n.kind === 'read' ? at(n.i, 'read') : hrefOf(n.i)) : '#/');
}
export const sheet = ref<string>(); // the issue whose quick actions are open
