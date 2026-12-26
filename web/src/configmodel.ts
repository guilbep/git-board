// The project file's sections as the settings' forms hold them. One load
// for the page (GET /api/config, parsed here: configparse.ts), one save per
// tab (PATCH /api/config, sectionpatch.ts): a tab drafts its own section
// and sends its keys alone, from the version it read — the server writes
// those lines, comments kept, or answers 412 stale when the file moved
// since: the tab offers to reload, or to overwrite. A tab that is dirty
// says so in its row; leaving with a draft asks.
import { computed, ref, shallowRef, watch } from 'vue';
import { changesHeard, getConfig, isStale, message, patchConfig, putConfig, type ConfigFile } from '@/api';
import { board } from '@/me';
import { loadSync, syncStatus } from '@/sync';
import { modelOf, type ConfigModel } from '@/configparse';
import { sectionPatch } from '@/sectionpatch';
import { reorderTables } from '@/tomlorder';

// the file as last read or written; the model is it parsed, with the
// forges GET /api/sync finds and the features GET /api/board says are on,
// as their stores have them (the board page needs neither: it doesn't
// wait for them)
const file = shallowRef<ConfigFile | null>(null);
export const configModel = computed<ConfigModel | null>(() =>
  file.value ? modelOf({ text: file.value.text, version: file.value.version, exists: file.value.exists, forges: syncStatus.value?.forges ?? [], on: board.value?.experimental ?? [] }) : null,
);
const readError = ref('');
export const configModelError = computed(() => readError.value || configModel.value?.error || (file.value?.problems ?? []).map((p) => `${p.table}: ${p.message}`).join('; '));
let pending: { read: Promise<void>; at: number } | null = null;

// loadConfigModel reads the file; a save refreshes. The same promise for
// everyone calling while the first is in the air, unless a change was
// heard since it left: that read may have the file as it was before, so
// the file is read again, and the older answer is dropped.
export function loadConfigModel(): Promise<void> {
  const at = changesHeard();
  if (pending?.at === at) return pending.read;
  const mine = { at, read: Promise.resolve() };
  pending = mine;
  mine.read = getConfig().then(
    (f) => {
      if (pending !== mine) return pending?.read;
      takeFile(f);
    },
    (e) => {
      if (pending !== mine) return pending?.read;
      readError.value = message(e);
      pending = null;
    },
  );
  return mine.read;
}

// takeFile keeps the file a read or a write answered: a read still in the
// air is older than it
export function takeFile(f: ConfigFile) {
  pending = null;
  readError.value = '';
  file.value = f;
}

// inputValue reads a native input's or select's value out of its event:
// on a plain element @input and @change hand the event, not the value
export function inputValue(e: Event): string {
  const t = e.target;
  return t instanceof HTMLInputElement || t instanceof HTMLSelectElement ? t.value : '';
}

// plainClone takes a (possibly reactive) piece of the model back to plain
// JSON data: structuredClone refuses Vue's proxies, and the model is a
// deep reactive ref — a shallow spread leaves every nested object a proxy
export function plainClone<T>(v: T): T {
  return JSON.parse(JSON.stringify(v)) as T;
}

// the sections' dirty marks, for the tab row's dot: a tab registers its
// draft's dirtiness here under its own name
export const dirtySections = ref<Record<string, boolean>>({});
export function setDirty(section: string, dirty: boolean) {
  if (dirtySections.value[section] === dirty) return;
  dirtySections.value = { ...dirtySections.value, [section]: dirty };
}

// inField says that a person is in one of the forms' fields: some write
// their draft only when they are left
const inField = (): boolean => !!document.activeElement?.matches('.set-wrap :is(input:not([type=checkbox], [type=radio]), textarea, select)');

// SectionDraft is one tab's state: the model's value cloned, saved whole
// through bodyOf, with the names the draft dropped for the sections that
// take a remove list (fields, views — the file's other tables stay).
export class SectionDraft<T> {
  value = ref<T>();
  removed = ref<string[]>([]);
  base = ref(''); // the file's hash when the draft was (re)loaded
  conflict = ref(false);
  saving = ref(false);
  saved = ref(false);
  saveError = ref('');
  private loaded = ref<T>(); // the file's value when the draft was (re)loaded: what dirty compares with
  // what a tab holds typed beside the draft (rows half filled, a TOML box)
  typing: () => boolean = () => false;

  constructor(
    readonly section: string,
    readonly from: (m: ConfigModel) => T,
    readonly dirtyOf: (a: T, b: T) => boolean,
    readonly bodyOf: (value: T, removed: string[]) => unknown,
  ) {
    // the tab row's dot (constructed in setup: the watcher dies with the
    // component)
    watch(
      () => this.dirty.value,
      (d) => setDirty(section, d),
      { immediate: true },
    );
    // the file changed elsewhere (an agent, a command, another tab's
    // save): a draft nobody touched takes it. Anything typed stays, and
    // its save then says that the file changed.
    watch(
      configModel,
      (m) => {
        if (!m || m.hash === this.base.value || this.saving.value || this.value.value === undefined) return;
        if (!this.dirty.value && !this.typing() && !inField()) this.reset(m);
      },
      { flush: 'sync' },
    );
  }

  reset(m: ConfigModel) {
    // plainClone, not structuredClone: the model is a deep reactive ref,
    // and a from() that copies a nested object or array shallowly — as the
    // views draft does — hands structuredClone a proxy, which it refuses
    // (DataCloneError). The drafts are pure JSON API data.
    this.value.value = plainClone(this.from(m));
    this.loaded.value = plainClone(this.from(m));
    this.removed.value = [];
    this.base.value = m.hash;
    this.conflict.value = false;
    this.saveError.value = '';
    this.saved.value = false;
  }

  // open is a tab's first look: the file as the page has it, which its
  // events keep fresh, else as the read on its way brings it. A tab that
  // shows late (the Cycle's, once the board says it is on) reads nothing
  // again.
  async open(): Promise<void> {
    if (pending || !configModel.value) return this.load();
    if (!syncStatus.value) await loadSync();
    if (configModel.value) this.reset(configModel.value);
  }

  // the file read again, and the forges (a field's places are theirs): a draft made
  // before they came would differ from the model they make
  load(): Promise<void> {
    return Promise.all([loadConfigModel(), syncStatus.value ? null : loadSync()]).then(() => {
      if (configModel.value) this.reset(configModel.value);
    });
  }

  // drop marks a name for removal (a field's card, a view's): the save
  // sends it in the remove list, the file's table goes
  drop(name: string) {
    if (!this.removed.value.includes(name)) this.removed.value = [...this.removed.value, name];
  }

  dirty = computed(() => {
    if (this.loaded.value === undefined || this.value.value === undefined) return false;
    return this.dirtyOf(this.loaded.value as T, this.value.value as T) || this.removed.value.length > 0;
  });

  // save writes the section from the version it read; overwrite, after a
  // 412, writes it over whatever the file is now
  async save(overwrite = false): Promise<boolean> {
    const m = configModel.value;
    if (this.value.value === undefined || !this.base.value || !m) return false;
    this.saving.value = true;
    this.saveError.value = '';
    this.conflict.value = false;
    try {
      const body = this.bodyOf(this.value.value, this.removed.value) as { order?: string[] };
      const set = sectionPatch(this.section, body, m);
      let f = await patchConfig(set, overwrite ? '' : this.base.value);
      // a new order of the tables is the text's: put whole, from the
      // version the patch answered (tomlorder.ts)
      if (body.order) {
        const text = reorderTables(f.text, this.section, body.order);
        if (text !== f.text) f = await putConfig(text, f.version);
      }
      takeFile(f);
      this.reset(configModel.value!);
      this.saved.value = true;
      return true;
    } catch (e) {
      this.conflict.value = isStale(e);
      this.saveError.value = this.conflict.value ? '' : message(e);
      return false;
    } finally {
      this.saving.value = false;
    }
  }
}
