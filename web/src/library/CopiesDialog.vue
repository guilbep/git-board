<!-- Copies of many repositories on another forge: where, which ones, and one
     press. The same as git board home copy. -->
<template>
  <dialog ref="box" class="gb gb-dialog lib-dialog" aria-labelledby="lib-copies" @close="$emit('close')">
    <h2 id="lib-copies">Copies on another forge</h2>
    <div class="lib-have"><p>{{ have.length ? `${have.length} of ${plural(all.length, 'repository', 'repositories')} ${have.length === 1 ? 'has' : 'have'} a copy.` : 'When a forge is down or gone, a copy has the issues, the code and the tags.' }}</p>
      <button v-if="have.length" type="button" class="gb-btn" data-size="small" :disabled="busy" @click="fill">Bring up to date</button></div>
    <p v-if="!hosts && !error" class="gb-dim" role="status">Asking the forges who you are.</p>
    <form v-if="hosts" @submit.prevent="make">
      <div class="gb-field">
        <span id="lib-copy-to">Where</span>
        <div class="lib-chips" role="group" aria-labelledby="lib-copy-to">
          <button v-for="h in hosts" :key="h.host" type="button" class="gb-chip" :aria-pressed="at === h.host" @click="pick(h.host)">{{ h.host }} <small>{{ h.login || (h.problem ? 'no answer' : 'log in') }}</small></button>
          <button type="button" class="gb-chip" @click="logs = { host: '', kind: '' }"><LineIcon name="plus" :size="16" />Another</button>
        </div>
      </div>
      <p v-if="chosen?.problem" class="gb-note" data-needs>{{ chosen.problem }}</p>
      <button v-if="chosen && !chosen.login" type="button" class="gb-btn" data-tone="main" @click="logs = chosen">Log in to {{ chosen.host }}</button>
      <template v-else-if="chosen">
        <div v-if="can.length" class="gb-field">
          <span id="lib-copy-of">Which ones</span>
          <div class="lib-picks" role="group" aria-labelledby="lib-copy-of">
            <label v-for="r in can" :key="r.path"><input v-model="picked" type="checkbox" :value="r.path" /> <span>{{ r.path }}</span> <small v-if="r.fork || r.archived" class="gb-dim">{{ r.fork ? 'fork' : 'archived' }}</small></label>
          </div>
        </div>
        <p v-else class="gb-dim">Every repository that can have a copy on {{ at }} has one.</p>
        <p v-if="can.length" class="gb-dim">Each is private, in the account {{ chosen.login }}, with its workflows off.</p>
      </template>
    </form>
    <p v-if="error" class="gb-note" data-needs role="alert">{{ error }}</p>
    <footer>
      <button type="button" class="gb-btn" @click="box?.close()">Cancel</button>
      <button v-if="chosen?.login && can.length" type="button" class="gb-btn" data-tone="main" :disabled="busy || !picked.length" @click="make">Make {{ plural(picked.length, 'copy', 'copies') }}</button>
    </footer>
    <LoginDialog v-if="logs" :of="logs" @close="logs = null" @done="loggedIn" />
  </dialog>
</template>

<script setup lang="ts">
import { computed, onMounted, ref } from 'vue';
import { getCopyHosts, makeCopies, type HomeLogin, type HomeRepository } from '@/api/home';
import LineIcon from '@/design/LineIcon.vue';
import { useAct } from './act';
import { copyable, lacking } from './copies';
import LoginDialog from './LoginDialog.vue';
import { plural } from './words';

const props = defineProps<{ repos: HomeRepository[] }>();
const emit = defineEmits<{ close: []; done: [] }>();
const box = ref<HTMLDialogElement | null>(null);
const hosts = ref<HomeLogin[] | null>(null);
const at = ref('');
const picked = ref<string[]>([]);
const logs = ref<Pick<HomeLogin, 'host' | 'kind' | 'device'> | null>(null);
const { busy, error, act } = useAct();
const all = computed(() => copyable(props.repos));
const have = computed(() => all.value.filter((r) => r.copied));
const chosen = computed(() => hosts.value?.find((h) => h.host === at.value));
const can = computed(() => lacking(props.repos, at.value).can);

function pick(host: string) {
  at.value = host;
  picked.value = lacking(props.repos, host).first;
}
const read = async (host = '') => {
  const items = (await getCopyHosts()).items;
  hosts.value = items;
  // the one logged in to that most of them can go to
  const best = items.filter((h) => h.login).sort((a, b) => lacking(props.repos, b.host).first.length - lacking(props.repos, a.host).first.length)[0];
  pick(host || (best ?? items[0])?.host || '');
};
async function loggedIn(_login: string, host: string) {
  await act(() => read(host));
  if (!chosen.value) hosts.value?.push({ host, kind: '', login: _login });
}
const ask = (repositories: string[], host = '', kind = '') =>
  act(async () => {
    await makeCopies(repositories, host, kind);
    emit('done');
    box.value?.close();
  });
const make = () => ask(picked.value, at.value, chosen.value?.kind);
const fill = () => ask(have.value.map((r) => r.path));
onMounted(() => {
  box.value?.showModal();
  void act(() => read());
});
</script>
