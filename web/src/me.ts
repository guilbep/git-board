// Who writes from git-board, shared by the header, the composer and the
// new-issue dialog; and the board this page shows (GET /api/board): where
// it is kept, the experimental features on.
import { computed, ref } from 'vue';
import { getBoard, getMe, getPeople, type BoardInfo, type BoardState, type MeResponse, type Person } from '@/api';
import { tell } from '@/design/looks';
import { featureOn } from '@/experimental';

export const me = ref<MeResponse | null>(null);
export const board = ref<BoardInfo | null>(null);
// the board's people (GET /api/people): whom a person field names
export const people = ref<Person[]>([]);
// what the person may do on a server where they log in at the forge; all, on
// their own computer. The server checks each request: here it is what to show
export const sees = computed(() => me.value?.login?.code ?? true); // the code
export const sets = computed(() => me.value?.login?.fields ?? true); // the fields
export const pushes = computed(() => me.value?.login?.push ?? true);
export const writes = computed(() => me.value?.login?.write ?? true); // issues and comments
// one of the boards of a Library: it has a page in front, and its releases are to read
export const ofLibrary = computed(() => !!me.value?.login?.library);
// meLoaded: /api/me answered, or failed
export const meLoaded = ref(false);
// the board's state (GET /api/state), the header's: kept across pages,
// each of which mounts its own header, and reloaded on the events that
// change it
export const boardState = ref<BoardState | null>(null);
// the work-in-progress features on (experimental.ts): off, their tabs and
// controls stay hidden; a failed /api/board has none
export const cycleOn = computed(() => featureOn(board.value?.experimental, 'cycle'));

export async function loadMe(): Promise<void> {
  const [m, b, p] = await Promise.allSettled([getMe(), getBoard(), getPeople()]);
  me.value = m.status === 'fulfilled' ? m.value : null;
  if (me.value?.looks) tell(me.value.looks);
  if (b.status === 'fulfilled') board.value = b.value;
  if (p.status === 'fulfilled') people.value = p.value;
  meLoaded.value = true;
}

export { initials } from '@/initials';

export { on, when } from '@/when';
