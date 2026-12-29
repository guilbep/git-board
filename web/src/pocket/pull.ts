// A pull request on a page: read again while it is open, reviewed and merged.
// What a person says is about the commit they see: newer ones wait in next
// until they are shown.
import { computed, ref, shallowRef, watch } from 'vue';
import { Offline } from './asking.ts';
import { draft } from './draft.ts';
import { merge, online, pullOf, readPull, review, updated, waysOf } from './state.ts';
import type { Check, Issue, Note, Pull, Say, Way } from './types.ts';

export const WAYS: Record<Way, string> = { merge: 'Merge commit', squash: 'One commit', rebase: 'Rebase' };
const ORDER: Check['is'][] = ['failed', 'running', 'passed', 'skipped'];
const say = (e: unknown) => (e instanceof Error ? e.message : String(e));

export function usePull(issue: Issue) {
  const pull = shallowRef<Pull>();
  const next = shallowRef<Pull>();
  const tried = ref(false); // the first reading ended: before it, the page may show an old copy
  const why = ref('');
  const wrong = ref('');
  const busy = ref(false);
  const looked = draft(`read ${issue.key}`); // the commit whose changes were read here

  async function read(now = false): Promise<void> {
    if (!issue.pull) return;
    const began = performance.now();
    why.value = '';
    pull.value ??= await pullOf(issue.key);
    try {
      const got = await readPull(issue);
      // the copy of last time, for a moment as the page opens: nobody read it yet
      const opening = !tried.value && performance.now() - began < 2000;
      if (now || opening || !pull.value || got.sha === pull.value.sha) {
        pull.value = got;
        next.value = undefined;
      } else next.value = got;
    } catch (e) {
      why.value = say(e);
    }
    tried.value = true;
  }
  const show = () => {
    pull.value = next.value;
    next.value = undefined;
  };
  // each reading of all, too: the checks end while the page is open
  watch([online, updated], () => void read(), { immediate: true });

  const listed = computed(() => [...(pull.value?.checks ?? [])].sort((a, b) => ORDER.indexOf(a.is) - ORDER.indexOf(b.is) || a.name.localeCompare(b.name)));
  const count = (is: Check['is']) => listed.value.filter((c) => c.is === is).length;
  const sum = computed(() => ORDER.filter(count).map((is) => `${count(is)} ${is}`).join(', '));
  const can = computed(() => online.value && !busy.value && tried.value && !next.value && !!pull.value); // to say something now

  async function send(how: Say, body: string, notes: Note[]): Promise<boolean> {
    wrong.value = '';
    busy.value = true;
    let ok = true;
    try {
      await review(issue, pull.value!.sha, how, body, notes);
    } catch (e) {
      ok = false;
      wrong.value = `${say(e)}${e instanceof Offline ? ' Look at the reviews before you try again.' : ''}`;
    }
    await read(true); // it was sent, or the message says that the changes moved
    busy.value = false;
    return ok;
  }

  // The merge. Its question says how the checks and the reviews stand
  const ways = shallowRef<Way[]>();
  const asking = ref(false);
  const chosen = draft(`way ${issue.repo}`); // as the last time in this repository
  const way = computed(() => ways.value?.find((w) => w === chosen.value) ?? ways.value?.[0] ?? 'merge');
  const joined = ref(false);
  const ready = computed(() => can.value && pull.value!.is === 'open' && !pull.value!.conflicts && !pull.value!.blocked);
  const stands = computed(() => {
    const p = pull.value;
    if (!p) return { say: '', no: false };
    const last = new Map(p.reviews.filter((r) => r.is !== 'comment').map((r) => [r.author, r.is]));
    const who = (is: string) => [...last].filter(([, x]) => x === is).map(([a]) => a).join(', ');
    const [no, ok] = [who('changes'), who('approved')];
    return {
      say: `${p.noChecks ? 'Its checks can’t be read here.' : p.checks.length ? `Checks: ${sum.value}.` : 'No check ran on it.'} ${no ? `${no} asked for changes.` : ok ? `Approved by ${ok}.` : 'Nobody approved it.'}`,
      no: !!no || !!p.noChecks || count('failed') + count('running') > 0,
    };
  });
  const moved = computed(() => !!looked.value && !!pull.value && looked.value !== pull.value.sha); // newer than what was read
  watch(() => pull.value?.sha, () => (asking.value = false)); // a question is about one commit

  async function ask(): Promise<boolean> {
    wrong.value = '';
    busy.value = true;
    try {
      ways.value = await waysOf(issue.repo);
      if (!ways.value.length) wrong.value = 'You may not merge in this repository.';
    } catch (e) {
      wrong.value = say(e);
    }
    busy.value = false;
    return !wrong.value;
  }
  const question = async () => void (asking.value = await ask());
  // slid to the end: done, unless there is something to know or to choose first
  async function slid(): Promise<void> {
    if (!(await ask())) return;
    if (stands.value.no || moved.value || (ways.value!.length > 1 && !chosen.value)) asking.value = true;
    else await join();
  }
  async function join(): Promise<void> {
    wrong.value = '';
    busy.value = true;
    if (ways.value && ways.value.length > 1) chosen.value = way.value;
    try {
      await merge(issue, pull.value!, way.value);
      joined.value = true;
    } catch (e) {
      wrong.value = `${say(e)}${e instanceof Offline ? ' It may be merged all the same: read it again before you try once more.' : ''}`;
    }
    asking.value = false;
    await read(true);
    busy.value = false;
  }
  return { pull, next, why, wrong, busy, looked, show, listed, sum, count, can, send, ways, way, chosen, asking, joined, ready, stands, moved, question, slid, join };
}
