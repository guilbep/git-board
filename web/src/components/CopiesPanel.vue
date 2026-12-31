<!-- Copies (Settings › Sync): other places that hold the whole project. A sync
     fills them, and goes on through them when origin does not answer. The
     same as git board copy. -->
<template>
  <section ref="panel" class="cp" aria-labelledby="cp-title">
    <h3 id="cp-title" class="h5">Copies</h3>
    <p class="gb-note">Another place that holds the whole project: issues and code. Each sync fills it. When origin does not answer, you and your team go on through it.</p>
    <p v-if="error" class="gb-alert gb-alert-danger" role="alert"><b>Not done.</b> {{ error }}</p>
    <p v-if="note" class="gb-alert" role="status">{{ note }}</p>

    <ul v-if="copies.length" class="gb-plain-list cp-list">
      <li v-for="c in copies" :key="c.address" class="cp-row">
        <span class="cp-what">
          <code class="cp-address">{{ c.address }}</code>
          <span class="cp-state">{{ c.team ? 'For the team' : c.soon && !c.pull ? 'For this clone, and the team once .git-board.toml is on the base branch' : 'For this clone' }} · {{ stateOf(c) }}</span>
          <a v-if="c.pull" class="cp-pull" :href="c.pull" target="_blank" rel="noopener noreferrer">For the team once this pull request is merged</a>
          <span v-if="c.problem" class="cp-behind">Behind: {{ c.problem }}</span>
        </span>
        <span class="cp-acts">
          <button v-if="!c.waits && c.sent_at" type="button" class="gb-btn" :disabled="!!busy" title="For when origin is lost: origin becomes this address" @click="asking = c">Make it the main place</button>
          <button v-if="shareable(c)" type="button" class="gb-btn" :disabled="!!busy || running" title="Opens a pull request that adds it to .git-board.toml" @click="run(c.address, () => shareCopy(c.address))">{{ busy === c.address ? 'Working…' : 'Offer it to the team' }}</button>
          <button type="button" class="gb-btn" :disabled="!!busy" title="What it holds stays there" @click="run(c.address, () => removeCopy(c.address))">Stop using it</button>
        </span>
      </li>
    </ul>

    <div v-if="filling" class="cp-fill">
      <SyncProgress :run="filling" />
      <button type="button" class="gb-btn" @click="stopSync().catch(() => {})">Stop</button>
    </div>
    <div class="cp-make">
      <button type="button" class="gb-btn" :class="{ 'gb-btn-primary': !copies.length }" :disabled="!!busy || running" @click="making = true">Make a copy on another forge</button>
      <button v-if="copies.some((c) => !c.waits)" type="button" class="gb-btn" :disabled="!!busy || running" @click="fill">Fill now</button>
    </div>
    <CopyDialog v-model="making" @made="made" />

    <details class="cp-by">
      <summary>By its address: a disk, or a server of your own</summary>
    <form class="cp-add" @submit.prevent="add">
      <label class="cp-field">Address of an empty repository
        <input v-model.trim="address" class="gb-input" type="text" placeholder="git@gitlab.com:lab-a/maps.git" autocomplete="off" autocapitalize="off" spellcheck="false" required />
      </label>
      <label class="cp-team"><input v-model="team" type="checkbox" /> For the whole team</label>
      <button type="submit" class="gb-btn" :disabled="!!busy || !address">{{ busy === 'add' ? 'Adding…' : 'Add a copy' }}</button>
    </form>
    <p class="gb-hint">Another forge, your own server, or a folder on a disk. The code does not go where more people can read it than at origin.</p>
    </details>

    <GbDialog v-model="open">
      <section class="gb-dialog" role="dialog" aria-modal="true" aria-labelledby="cp-use">
        <header class="gb-dialog-head">
          <h2 id="cp-use" class="h5">Make this copy the main place?</h2>
          <button type="button" class="gb-icon-btn" aria-label="Cancel" @click="asking = null"><GbIcon name="close" /></button>
        </header>
        <div class="gb-dialog-body">
          <p>Origin becomes <code class="cp-address">{{ asking?.address }}</code> in this clone. Everyone on the team does the same in theirs.</p>
          <p>Nothing is deleted. The old place becomes a copy, and is filled again when it answers.</p>
          <p class="gb-hint">Not needed for a short outage: a sync goes on through the copies by itself.</p>
        </div>
        <footer class="gb-dialog-foot">
          <span class="gb-grow" />
          <button type="button" class="gb-btn" @click="asking = null">Cancel</button>
          <button type="button" class="gb-btn gb-btn-primary" @click="use">Make it the main place</button>
        </footer>
      </section>
    </GbDialog>
  </section>
</template>

<script setup lang="ts">
import { computed, onBeforeUnmount, ref } from 'vue';
import { message } from '@/api';
import { addCopy, getCopies, removeCopy, shareCopy, useCopy, type CopiesStatus, type CopyPlace } from '@/api/copies';
import CopyDialog from '@/components/CopyDialog.vue';
import GbDialog from '@/components/GbDialog.vue';
import GbIcon from '@/components/GbIcon.vue';
import SyncProgress from '@/components/SyncProgress.vue';
import { startSync, stopSync } from '@/api/sync';
import { onLive } from '@/live';
import { loadSync, syncStatus } from '@/sync';
import { whenSeen } from '@/whenseen';

const emit = defineEmits<{ changed: [] }>();
const copies = ref<CopyPlace[]>([]);
const note = ref('');
const error = ref('');
const busy = ref('');
const address = ref('');
const team = ref(false);
const asking = ref<CopyPlace | null>(null);
const open = computed({ get: () => !!asking.value, set: (on) => { if (!on) asking.value = null; } });

// a folder is this computer's alone
const shareable = (c: CopyPlace) => (!c.team || !!c.waits) && !c.pull && !/^([/\\]|[A-Za-z]:)/.test(c.address);
function stateOf(c: CopyPlace): string {
  if (c.waits) return 'not used yet, .git-board.toml has to be on the base branch';
  if (!c.sent_at) return 'the next sync fills it';
  return `up to date on ${new Date(c.sent_at).toLocaleString(undefined, { dateStyle: 'medium', timeStyle: 'short' })}`;
}
// look reads the list again behind the person: what an act of theirs said
// stays, and an act that began since has the newer list.
let acts = 0;
async function look() {
  const before = acts;
  try {
    const st = await getCopies();
    if (before === acts) copies.value = st.copies;
  } catch (e) {
    if (before === acts && !error.value) error.value = message(e);
  }
}
async function run(what: string, act: () => Promise<CopiesStatus>): Promise<boolean> {
  acts++;
  busy.value = what;
  error.value = '';
  try {
    const st = await act();
    copies.value = st.copies;
    note.value = st.note ?? '';
    return true;
  } catch (e) {
    error.value = message(e);
    return false;
  } finally {
    busy.value = '';
  }
}
const making = ref(false);
const running = computed(() => syncStatus.value?.run?.state === 'running');
const filling = computed(() => (running.value && syncStatus.value?.run?.scope === 'copies' ? syncStatus.value.run : null));
async function made(st: CopiesStatus) {
  acts++;
  copies.value = st.copies;
  await fill();
  note.value = st.note ?? ''; // how the team gets it
}
// fill sends the copies what they lack, and nothing to anything else
async function fill() {
  error.value = note.value = '';
  try {
    await startSync({ scope: 'copies' });
    await loadSync();
  } catch (e) {
    error.value = message(e);
  }
}
async function add() {
  if (await run('add', () => addCopy(address.value, team.value))) address.value = '';
}
async function use() {
  const c = asking.value!;
  asking.value = null;
  if (await run(c.address, () => useCopy(c.address))) emit('changed');
}
const panel = ref<Element | null>(null);
const read = ref(false);
whenSeen(panel, () => {
  read.value = true;
  void look();
});
const off = onLive((e) => {
  if (e.kind === 'sync' && read.value) void look();
}, { own: true });
onBeforeUnmount(off);
</script>

<style scoped>
.cp { margin-top: 1.5rem; }
.cp-list { display: grid; gap: .5rem; margin: .75rem 0; }
.cp-row { display: flex; flex-wrap: wrap; gap: .5rem 1rem; align-items: center; justify-content: space-between; padding: .625rem 0; border-top: 1px solid var(--line); }
.cp-what { display: grid; gap: .125rem; min-width: 0; flex: 1 1 18rem; }
.cp-address { overflow-wrap: anywhere; }
.cp-state { font-size: .875rem; color: var(--dim); }
.cp-pull { display: inline-flex; align-items: center; min-height: 44px; font-size: .875rem; }
.cp-behind { font-size: .875rem; color: var(--warm); }
.cp-acts { display: flex; flex-wrap: wrap; gap: .5rem; }
.cp-acts .gb-btn, .cp-add .gb-btn, .cp-add .gb-input { min-height: 44px; }
.cp-add { display: flex; flex-wrap: wrap; align-items: end; gap: .5rem .75rem; margin-top: .75rem; }
.cp-field { display: grid; gap: .25rem; flex: 1 1 18rem; font-size: .875rem; }
.cp-team { display: inline-flex; align-items: center; gap: .375rem; min-height: 44px; font-size: .875rem; }
.cp-make, .cp-fill { display: flex; flex-wrap: wrap; align-items: center; gap: .5rem .75rem; margin-top: .75rem; }
.cp-fill > :first-child { flex: 1 1 16rem; }
.cp-make .gb-btn, .cp-fill .gb-btn { min-height: 44px; }
.cp-by { margin-top: .75rem; }
.cp-by > summary { display: flex; align-items: center; min-height: 44px; cursor: pointer; color: var(--dim); }
</style>
