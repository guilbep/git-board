<!-- The issue's forges, in the bar (ADR 0023, section 5):
     GitHub's or GitLab's icon each; nothing waiting, the bare
     icon; changes to send, a count with an up arrow; changes that came in
     with the last sync, one with a down arrow; a sync running, a
     forge the last sync could not reach, a value changed on both sides, a
     small badge each. Each opens the forges: their links, their state in words,
     the waiting changes, and this issue's own run (POST /api/sync with
     issue): Send now when changes wait, Refresh for the forges' side. An
     issue on no forge yet, with a forge that takes issues: one icon to
     put it there. Both sends say what they send and who can read it, and
     ask (SendDialog.vue). Waiting changes also go out at the next Sync. -->
<template>
  <span v-if="forges?.length || unplaced || keptOff?.length" class="gb-hforges">
    <GbPopover v-for="f in states" :key="f.forge.url" :label="f.state.label" title="On the forges" button-class="gb-icon-btn gb-forge-btn" align="right">
      <template #button>
        <GbIcon :name="f.state.kind === 'other' ? 'external' : f.state.kind" />
        <!-- the number beside the logo: which issue there, said once -->
        <span v-if="f.forge.number" class="gb-fnum" aria-hidden="true">#{{ f.forge.number }}</span>
        <span v-if="f.state.badge === 'count' && f.state.n" class="gb-fcount" aria-hidden="true"><GbIcon name="arrow-up" small />{{ f.state.n }}</span>
        <span v-if="f.state.badge === 'count' && f.state.incoming" class="gb-fcount is-in" data-testid="forge-came-in" aria-hidden="true"><GbIcon name="arrow-down" small />{{ f.state.incoming }}</span>
        <span v-if="f.state.badge === 'syncing'" class="gb-fbadge is-syncing" aria-hidden="true"><GbIcon name="sync" small /></span>
        <span v-else-if="f.state.badge === 'unreachable'" class="gb-fbadge is-unreachable" data-testid="forge-left" aria-hidden="true"><GbIcon name="cloud-off" small /></span>
        <span v-else-if="f.state.badge === 'conflict'" class="gb-fbadge is-conflict" data-testid="forge-conflict" aria-hidden="true"><GbIcon name="warn" small /></span>
      </template>
      <ul class="gb-pop-list">
        <li v-for="g in states" :key="g.forge.url" class="gb-pop-forge">
          <a :href="safeHref(g.forge.url)" target="_blank" rel="noopener noreferrer">{{ g.forge.name }}{{ g.forge.number ? ` #${g.forge.number}` : '' }}<GbIcon name="external" small /><span class="gb-sr">(opens in a new tab)</span></a>
          <span class="gb-pop-muted">{{ g.state.label.slice(g.state.label.indexOf(': ') + 2) }}</span>
        </li>
      </ul>
      <template v-if="waiting.length">
        <button type="button" class="gb-linkbtn" :aria-expanded="showWaiting" @click="showWaiting = !showWaiting">
          {{ showWaiting ? 'Hide' : 'See' }} the {{ waiting.length }} waiting change{{ waiting.length === 1 ? '' : 's' }}
        </button>
        <WaitingChanges v-if="showWaiting" :changes="waiting" :forges="forges ?? []" @reveal="(id) => emit('reveal', id)" />
      </template>
      <div class="gb-pop-run">
        <button v-if="waiting.length" type="button" class="gb-btn gb-btn-primary gb-btn-sm" :disabled="!!busy" @click="go('push')">
          <GbIcon name="sync" small /> {{ busy === 'push' ? (looking ? lookingWords : 'Sending…') : 'Send now' }}
        </button>
        <button type="button" class="gb-btn gb-btn-sm" :disabled="!!busy" @click="go('pull')">
          <GbIcon name="sync" small /> {{ busy === 'pull' ? 'Refreshing…' : 'Refresh' }}
        </button>
        <button v-if="looking && mine" type="button" class="gb-btn gb-btn-sm" @click="stop">Stop</button>
      </div>
      <p v-if="result" class="gb-pop-result" :class="{ 'is-err': result.err }" role="status">{{ result.text }}</p>
      <LoginFix v-if="badLogin" :login="badLogin" class="gb-btn gb-btn-sm" @done="loadSync">Log in again</LoginFix>
      <p v-if="waiting.length" class="gb-pop-note">Waiting changes go out at the next <router-link to="/settings/sync">Sync</router-link>.</p>
      <p v-else class="gb-pop-note">Nothing waits to go out. What changed on the forges comes in at the next <router-link to="/settings/sync">Sync</router-link>.</p>
    </GbPopover>
    <!-- why it is not there, or not all of it: nobody has to guess -->
    <GbPopover v-if="keptOff?.length" :label="`Kept off ${keptOff.join(' and ')}`" title="Kept off" button-class="gb-icon-btn gb-forge-btn" align="right">
      <template #button><GbIcon name="lock" /></template>
      <ul class="gb-pop-list"><li v-for="k in keptOff" :key="k" class="gb-pop-forge">{{ k }}</li></ul>
      <p class="gb-pop-note">Something of this issue came from a project that is not public. More people can read this place, so it did not go there, or not all of it. <router-link to="/settings/sync">Settings › Sync</router-link> can allow it.</p>
    </GbPopover>
    <GbPopover v-if="!forges?.length && !keptOff?.length && unplaced" label="Not on the forges yet" title="On the forges" button-class="gb-icon-btn gb-forge-btn" align="right">
      <template #button><GbIcon name="upload" /></template>
      <div class="gb-pop-run">
        <button type="button" class="gb-btn gb-btn-primary gb-btn-sm" :disabled="!!busy" @click="go('push')">
          <GbIcon name="upload" small /> {{ busy ? (looking ? lookingWords : 'Putting it there…') : 'Put it on the forges' }}
        </button>
        <button v-if="looking && mine" type="button" class="gb-btn gb-btn-sm" @click="stop">Stop</button>
      </div>
      <p v-if="result" class="gb-pop-result" :class="{ 'is-err': result.err }" role="status">{{ result.text }}</p>
      <LoginFix v-if="badLogin" :login="badLogin" class="gb-btn gb-btn-sm" @done="loadSync">Log in again</LoginFix>
      <p class="gb-pop-note">Not on the forges yet. The next <router-link to="/settings/sync">Sync</router-link> puts it there too.</p>
    </GbPopover>
    <SendDialog :asks="asks" />
  </span>
</template>

<script setup lang="ts">
import { safeHref } from '@/links';
import { computed, ref, watch } from 'vue';
import { ApiError, message, type BadLogin, type Forge, type IssueEvent } from '@/api';
import { stopSync } from '@/api/sync';
import { useAsks } from '@/asks';
import { forgeState, oneRunWords } from '@/forgestate';
import { waitingChanges } from '@/history';
import { blockingLogin } from '@/logins';
import { lookingWords } from '@/sending';
import { loadSync, syncStatus } from '@/sync';
import GbIcon from '@/components/GbIcon.vue';
import GbPopover from '@/components/GbPopover.vue';
import LoginFix from '@/components/LoginFix.vue';
import SendDialog from '@/components/SendDialog.vue';
import WaitingChanges from '@/components/WaitingChanges.vue';

const props = defineProps<{ id: string; forges?: Forge[] | null | undefined; events: IssueEvent[]; keptOff?: string[] | undefined }>();
const emit = defineEmits<{ changed: []; reveal: [id: string] }>();

// texts and changes not on a forge yet, as the side column counts them
const waitingFor = (forge: string) => props.events.filter((e) => e.pending?.includes(forge) || e.edit_pending?.includes(forge)).length;
const running = computed(() => syncStatus.value?.run?.state === 'running');
const states = computed(() => (props.forges ?? []).map((forge) => ({ forge, state: forgeState(forge, waitingFor(forge.name), { running: running.value, left: forge.left, conflict: forge.conflict, incoming: forge.came_in }) })));
const waiting = computed(() => waitingChanges(props.events));
const showWaiting = ref(false);
// a forge whose sync is on and that takes issues: GET /api/sync, which
// the header reads already
const unplaced = computed(() => !!syncStatus.value?.forges.some((f) => f.sync && f.way !== 'pull'));

// this issue's run: the button that started it, the run's id once the
// server answered, and how it ended, in words
const busy = ref<'push' | 'pull' | ''>('');
const mine = ref('');
const sent = ref(0); // the changes that waited when it started
const result = ref<{ text: string; err: boolean } | null>(null);
const badLogin = ref<BadLogin | null>(null);
// a send before its question: the server looks at what it sends
const looking = ref(false);
const asks = useAsks(
  (run, how) => {
    busy.value = how === 'receive' ? 'pull' : 'push';
    looking.value = how === 'again';
    result.value = null;
    mine.value = run.id;
    void loadSync();
  },
  () => (result.value = { text: 'Nothing was sent.', err: false }),
);

async function go(way: 'push' | 'pull') {
  busy.value = way;
  result.value = null;
  badLogin.value = null;
  sent.value = waiting.value.length;
  mine.value = '';
  looking.value = way === 'push';
  try {
    // an issue on no forge has nothing to receive
    mine.value = (await asks.start({ scope: 'forges', way, issue: props.id }, { receive: !!props.forges?.length })).id;
    // a short run can end before this answer: its end is in the status
    await loadSync();
  } catch (e) {
    busy.value = '';
    result.value = { text: `Not synced: ${message(e)}`, err: true };
    if (e instanceof ApiError && e.code === 'login') {
      await loadSync();
      badLogin.value = blockingLogin(syncStatus.value?.logins);
    }
  }
}

async function stop() {
  try {
    await stopSync();
  } catch (e) {
    result.value = { text: message(e), err: true };
  }
}

// the run's end: the header reads GET /api/sync again on each sync event
watch(
  () => syncStatus.value?.run,
  (run) => {
    if (!busy.value || !run || run.id !== mine.value || run.issue !== props.id) return;
    looking.value = !!run.checking;
    if (run.state === 'running') return;
    busy.value = '';
    looking.value = false;
    if (asks.ended(run)) return;
    result.value = { text: oneRunWords(run, sent.value), err: run.state === 'failed' || run.steps.some((s) => s.what === 'left' || s.what === 'held' || s.what === 'kept') || !!run.unsent?.length };
    emit('changed'); // the issue again: its count, its forges
  },
);
</script>

<style scoped>
.gb-fnum { margin-left: .25rem; font-size: .8125rem; font-weight: 700; }
/* these stay until a sync: beside the number, not over it */
.gb-fcount, .gb-fbadge.is-unreachable, .gb-fbadge.is-conflict { position: static; margin-left: .25rem; }
/* a phone's bar has no room for both: the button's name and the panel say the number */
@media (max-width: 47.99rem) {
  .gb-fnum:has(+ .gb-fcount), .gb-fnum:has(+ .gb-fbadge.is-unreachable), .gb-fnum:has(+ .gb-fbadge.is-conflict) { display: none; }
}
.gb-pop-run { display: flex; flex-wrap: wrap; gap: .5rem; margin-top: .5rem; }
.gb-pop-result { margin: .5rem 0 0; font-size: .875rem; }
.gb-pop-result.is-err { color: var(--ink); }
.gb-fcount:not(.is-in) { background: var(--warm); color: var(--on-warm); }
</style>
