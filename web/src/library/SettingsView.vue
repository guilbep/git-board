<!-- What home keeps for this computer, in one place: the folder, the programs,
     the logins, the notifications and the look. A choice saves at once. -->
<template>
  <section class="lib-set" aria-labelledby="set-here">
    <h2 id="set-here" class="gb-h2"><LineIcon name="files" />This computer</h2>
    <div v-if="folder" class="lib-set-row">
      <div><strong>Folder of your repositories</strong><span class="gb-mono">{{ tilde(folder.folder, folder.own) }}</span></div>
      <button type="button" class="gb-btn" :disabled="busy" @click="$emit('folder')">Change the folder</button>
    </div>
    <template v-if="programs && !programs.why">
      <div v-for="x in lists" :key="x.what" class="gb-field">
        <label :for="`set-${x.what}`">{{ x.name }}</label>
        <select v-if="x.of.length" :id="`set-${x.what}`" :value="programs[x.what]" @change="choose(x.what, $event)">
          <option v-for="p in x.of" :key="p.id" :value="p.id">{{ p.name }}</option>
        </select>
        <small v-else>None that git-board knows is installed.</small>
      </div>
    </template>
    <p v-else-if="programs" class="gb-dim">{{ sentence(programs.why ?? '') }}.</p>
    <label class="gb-check"><input v-model="auto" type="checkbox" /><span>Refresh your organizations every 15 minutes<small>While you look at home, and by the app.</small></span></label>
    <label v-if="now?.at_login.can" class="gb-check"><input type="checkbox" :checked="now.at_login.on" :disabled="saving" @change="flip('at_login', $event)" /><span>Start with the computer<small>Without a window.</small></span></label>
    <p v-if="wrong" class="gb-note" data-needs role="alert">{{ wrong }}</p>
  </section>

  <section class="lib-set" aria-labelledby="set-forges">
    <h2 id="set-forges" class="gb-h2"><LineIcon name="forge" />Forges</h2>
    <p v-if="!logins && !unread" class="gb-dim" role="status">Asking who you are there</p>
    <p v-if="unread" class="gb-note" data-needs role="alert">{{ unread }}</p>
    <div v-for="l in logins" :key="l.host" class="lib-set-row">
      <div>
        <strong>{{ l.host }}</strong>
        <span v-if="l.login">{{ l.login }} <small class="gb-dim">{{ l.source }}</small></span>
        <span v-else-if="l.problem" class="lib-wrong"><LineIcon name="warn" :size="16" />{{ l.problem }}</span>
        <span v-else class="gb-dim">No login on this computer</span>
      </div>
      <button type="button" class="gb-btn" :aria-label="`${l.login ? 'Change the login' : 'Log in'}: ${l.host}`" @click="ask(l)">{{ l.login ? 'Change' : 'Log in' }}</button>
    </div>
    <button type="button" class="gb-btn" @click="ask({ host: '', kind: '' })"><LineIcon name="plus" />Another forge</button>
  </section>

  <section v-if="now?.notifications.can" class="lib-set" aria-labelledby="set-news">
    <h2 id="set-news" class="gb-h2"><LineIcon name="inbox" />Notifications</h2>
    <div class="lib-set-row">
      <label class="gb-check"><input type="checkbox" :checked="now.notifications.on" :disabled="saving" @change="flip('notifications', $event)" /><span>Tell me what is new for me<small>While home runs, also with this page closed.</small></span></label>
      <button type="button" class="gb-btn" :disabled="trying" @click="tryOne">Show one now</button>
    </div>
    <p v-if="silent" class="gb-note" data-needs role="alert">{{ silent }}</p>
  </section>

  <section class="lib-set" aria-labelledby="set-look">
    <h2 id="set-look" class="gb-h2"><LineIcon name="look" />Look</h2>
    <LooksPicker named />
  </section>
  <LoginDialog v-if="asking" :key="nth" :of="asking" @close="asking = null" @done="loggedIn" />
</template>

<script setup lang="ts">
import { computed, onMounted, ref, shallowRef } from 'vue';
import { changeSettings, choosePrograms, getLogins, getSettings, showNotification, type HomeFolder, type HomeLogin, type HomePrograms, type HomeSettings } from '@/api/home';
import LineIcon from '@/design/LineIcon.vue';
import LoginDialog from './LoginDialog.vue';
import LooksPicker from './LooksPicker.vue';
import { tilde } from './place';
import { sentence } from './words';

defineProps<{ folder: HomeFolder | null; busy: boolean }>();
const emit = defineEmits<{ folder: []; said: [text: string] }>();
const auto = defineModel<boolean>('auto', { required: true });
const programs = defineModel<HomePrograms | null>('programs', { required: true });
const now = shallowRef<HomeSettings | null>(null);
const logins = shallowRef<HomeLogin[] | null>(null);
const asking = shallowRef<Pick<HomeLogin, 'host' | 'kind' | 'device'> | null>(null);
// a new dialog each time: one that closes says so a moment later, and must not close the next
let nth = 0;
function ask(of: NonNullable<typeof asking.value>) {
  nth++;
  asking.value = { ...of };
}
const [wrong, unread, silent] = [ref(''), ref(''), ref('')];
const saving = ref(false);
const trying = ref(false);
const reason = (e: unknown) => (e instanceof Error ? e.message : String(e));

const lists = computed(() => [
  { what: 'editor' as const, name: 'Editor', of: programs.value?.editors ?? [] },
  { what: 'terminal' as const, name: 'Terminal', of: programs.value?.terminals ?? [] },
]);
async function choose(what: 'editor' | 'terminal', e: Event) {
  const box = e.target as HTMLSelectElement;
  wrong.value = '';
  try {
    programs.value = await choosePrograms(what === 'editor' ? box.value : '', what === 'terminal' ? box.value : '');
    emit('said', 'Saved');
  } catch (e) {
    box.value = programs.value?.[what] ?? '';
    wrong.value = reason(e);
  }
}
async function flip(what: keyof HomeSettings, e: Event) {
  const box = e.target as HTMLInputElement;
  const why = what === 'at_login' ? wrong : silent;
  why.value = '';
  saving.value = true;
  try {
    now.value = await changeSettings({ [what]: box.checked });
    emit('said', 'Saved');
  } catch (e) {
    box.checked = !box.checked;
    why.value = reason(e);
  }
  saving.value = false;
}
async function tryOne() {
  silent.value = '';
  trying.value = true;
  try {
    await showNotification();
    emit('said', 'It was sent. If you saw none, allow it in the settings of your computer');
  } catch (e) {
    silent.value = reason(e);
  }
  trying.value = false;
}
async function readLogins() {
  try {
    logins.value = (await getLogins()).items;
    unread.value = '';
  } catch (e) {
    unread.value = reason(e);
  }
}
function loggedIn(login: string, host: string) {
  emit('said', `You are ${login} on ${host}`);
  const kind = asking.value?.kind ?? '';
  const others = logins.value ?? [];
  const at = others.findIndex((l) => l.host === host);
  const l = { ...(others[at] ?? { host, kind }), login, problem: '', source: '' };
  logins.value = at < 0 ? [...others, l] : others.with(at, l);
  if (at >= 0) void readLogins(); // a variable of the shell can stay before it
}
onMounted(() => {
  getSettings().then((s) => (now.value = s), (e: unknown) => (wrong.value = reason(e)));
  void readLogins();
});
</script>
