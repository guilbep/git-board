// The filter that is on, on every page, and those that a person kept.
import { computed, reactive, ref } from 'vue';
import { one, write } from './db.ts';
import { draft } from './draft.ts';
import { count, matches, none, same, type Filter } from './filter.ts';
import { repos } from './state.ts';
import type { Issue } from './types.ts';

export const filter = reactive(none());
export const sheetOpen = ref(false);
export const group = draft('group'); // Now, a repository after the other
export const ownerOf = (repo: string) => repos.value.get(repo)?.owner;
export const fits = (i: Issue) => matches(i, filter, ownerOf);
export const isOn = computed(() => count(filter) > 0);

export const saved = ref<Filter[]>([]);
void one<Filter[]>('kv', 'filters').then((s) => (saved.value = s ?? []), () => {});
export const isSaved = computed(() => saved.value.some((s) => same(s, filter)));
const plain = (f: Filter): Filter => ({ ...f, labels: [...f.labels], people: [...f.people] });
// keep adds the filter to Now, or takes it off
export async function keep(): Promise<void> {
  saved.value = isSaved.value ? saved.value.filter((s) => !same(s, filter)) : [...saved.value, plain(filter)];
  await write([{ store: 'kv', key: 'filters', value: saved.value.map(plain) }]);
}
export const set = (f: Filter) => void Object.assign(filter, plain(f));
export const clear = () => set({ ...none(), owner: filter.owner });
export function turn(what: 'labels' | 'people', name: string): void {
  filter[what] = filter[what].includes(name) ? filter[what].filter((x) => x !== name) : [...filter[what], name];
}
