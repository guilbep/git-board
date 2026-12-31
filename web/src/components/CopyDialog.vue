<!-- A copy on another forge in one press (Settings › Sync, Copies): choose
     the forge, log in there when you are not, and its repository is made and
     filled. The same as git board copy add <forge>. -->
<template>
  <GbDialog v-model="open">
    <section class="gb-dialog" role="dialog" aria-modal="true" aria-labelledby="cd-title">
      <header class="gb-dialog-head">
        <h2 id="cd-title" class="h5">Where do you want a copy?</h2>
        <button type="button" class="gb-icon-btn" aria-label="Close" @click="open = false"><GbIcon name="close" /></button>
      </header>
      <div class="gb-dialog-body cd">
        <p v-if="error" class="gb-alert gb-alert-danger" role="alert">{{ error }}</p>
        <p v-if="!choices && !error" class="gb-hint" role="status">Asking the forges who you are…</p>
        <template v-if="choices">
          <fieldset class="cd-hosts">
            <legend class="gb-sr">The forge</legend>
            <label v-for="h in choices.hosts" :key="h.host" class="cd-host" :class="{ on: at === h.host }">
              <input v-model="at" type="radio" name="cd-host" :value="h.host" @change="forget" />
              <GbIcon :name="kindIcon(h.kind)" />
              <span><b>{{ h.host }}</b><span class="cd-who">{{ h.login ? `as ${h.login}` : h.problem || 'not logged in' }}</span></span>
            </label>
            <label class="cd-host" :class="{ on: at === '' }">
              <input v-model="at" type="radio" name="cd-host" value="" @change="forget" />
              <GbIcon name="plus" />
              <span><b>Another forge</b><span class="cd-who">your school’s or your own</span></span>
            </label>
          </fieldset>

          <div v-if="at === ''" class="cd-row">
            <label class="cd-field">Its host<input v-model.trim="other" class="gb-input" type="text" autocomplete="off" autocapitalize="off" spellcheck="false" placeholder="gitlab.example.org" /></label>
            <label class="cd-field">Kind<select v-model="otherKind" class="gb-input"><option value="">As its name says</option><option value="gitlab">GitLab</option><option value="forgejo">Forgejo</option><option value="github">GitHub</option></select></label>
          </div>

          <form v-if="!login && host" class="cd-login" @submit.prevent="byToken">
            <DeviceCode v-if="dev" :dev="dev" :copied="copied" @copy="copyCode" />
            <button v-if="device && dev?.state !== 'waiting'" type="button" class="gb-btn" :disabled="!!busy" @click="inBrowser">Log in on GitHub</button>
            <label class="cd-field">{{ device ? 'Or a token' : 'Token' }}<input v-model.trim="token" class="gb-input" type="password" autocomplete="off" data-1p-ignore data-lpignore="true" data-form-type="other" /></label>
            <button type="submit" class="gb-btn" :disabled="!!busy || !token">{{ busy === 'login' ? 'Logging in…' : 'Log in' }}</button>
            <p class="gb-hint"><a v-if="page" :href="page" target="_blank" rel="noopener noreferrer">Make a token on {{ host }}</a><template v-if="page">. </template>It needs {{ rights }}. git keeps it, not git-board.</p>
          </form>

          <template v-if="login">
          <label class="cd-field">Name there<input v-model.trim="name" class="gb-input" type="text" autocomplete="off" autocapitalize="off" spellcheck="false" /></label>
          <label v-if="choices.open" class="cd-check"><input v-model="open_" type="checkbox" /> Anyone can read it, as they can this project</label>
          <label class="cd-check"><input v-model="team" type="checkbox" /> Offer it to the team</label>
          <p v-if="team" class="gb-hint">This opens a pull request that adds its address to .git-board.toml. Give your team access to the copy on {{ host }}.</p>
          <p class="gb-hint">{{ choices.open && open_ ? 'It is public.' : 'It is private.' }} It gets the issues, the code and the tags. Its workflows are turned off.</p>
          </template>
        </template>
      </div>
      <footer class="gb-dialog-foot">
        <span class="gb-grow" />
        <button type="button" class="gb-btn" @click="open = false">Cancel</button>
        <button type="button" class="gb-btn gb-btn-primary" :disabled="!!busy || !login || !name" @click="make">{{ busy === 'make' ? 'Making it…' : 'Make the copy' }}</button>
      </footer>
    </section>
  </GbDialog>
</template>

<script setup lang="ts">
import { computed, ref, watch } from 'vue';
import { message } from '@/api';
import { copyLogin, copyLoginDevice, getCopyChoices, makeCopy, type CopiesStatus, type CopyChoices } from '@/api/copies';
import DeviceCode from '@/components/DeviceCode.vue';
import GbDialog from '@/components/GbDialog.vue';
import GbIcon from '@/components/GbIcon.vue';
import { useDeviceLogin } from '@/devicelogin';
import { kindIcon, kindOf, tokenPage, tokenRights } from '@/forgekinds';

const open = defineModel<boolean>({ required: true });
const emit = defineEmits<{ made: [CopiesStatus] }>();
const choices = ref<CopyChoices | null>(null);
const at = ref('');
const other = ref('');
const otherKind = ref('');
const name = ref('');
const open_ = ref(false); // public, as the project is
const team = ref(false);
const token = ref('');
const busy = ref('');
const error = ref('');

const chosen = computed(() => choices.value?.hosts.find((h) => h.host === (at.value || other.value.toLowerCase())));
const host = computed(() => at.value || other.value.toLowerCase());
const kind = computed(() => chosen.value?.kind || otherKind.value || kindOf(host.value));
const login = computed(() => chosen.value?.login ?? '');
const device = computed(() => !!chosen.value?.device);
const page = computed(() => (host.value.includes('.') ? tokenPage(host.value, kind.value) : ''));
const rights = computed(() => tokenRights(kind.value));
const { dev, copied, start, copyCode } = useDeviceLogin(() => loggedIn(dev.value?.login ?? '', kind.value));

watch(open, async (on) => {
  if (!on) return;
  choices.value = null;
  forget();
  try {
    const c = await getCopyChoices();
    choices.value = c;
    name.value = c.name;
    at.value = (c.hosts.find((h) => h.login) ?? c.hosts[0])?.host ?? '';
  } catch (e) {
    error.value = message(e);
  }
});
function forget() {
  error.value = '';
  token.value = '';
  dev.value = null;
}
async function act(what: string, do_: () => Promise<void>) {
  busy.value = what;
  error.value = '';
  try {
    await do_();
  } catch (e) {
    error.value = message(e);
  } finally {
    busy.value = '';
  }
}
function loggedIn(who: string, as: string) {
  const list = choices.value?.hosts;
  if (!list) return;
  const h = list.find((x) => x.host === host.value);
  if (h) Object.assign(h, { login: who, problem: '' });
  else list.push({ host: host.value, kind: as, login: who });
  at.value = host.value;
  forget();
}
const byToken = () =>
  act('login', async () => {
    const l = await copyLogin(host.value, kind.value, token.value);
    loggedIn(l.login ?? '', l.kind);
  });
const inBrowser = () =>
  act('login', async () => {
    error.value = await start(() => copyLoginDevice(host.value, kind.value));
  });
const make = () =>
  act('make', async () => {
    const st = await makeCopy({ host: host.value, kind: kind.value, name: name.value, public: !!choices.value?.open && open_.value, team: team.value });
    open.value = false;
    emit('made', st);
  });
</script>

<style scoped>
.cd { display: grid; gap: .75rem; }
.cd p { margin: 0; }
.cd-hosts { display: grid; gap: .25rem; margin: 0; padding: 0; border: 0; }
.cd-host { display: flex; align-items: center; gap: .75rem; min-height: 52px; padding: .25rem .75rem; border-radius: 12px; cursor: pointer; }
.cd-host:hover { background: var(--panel); }
.cd-host.on { background: var(--cool-bg); }
.cd-host > span { display: grid; min-width: 0; }
.cd-who { font-size: .875rem; color: var(--dim); overflow-wrap: anywhere; }
.cd-host.on .cd-who { color: var(--ink); }
.cd-row, .cd-login { display: flex; flex-wrap: wrap; align-items: end; gap: .5rem .75rem; }
.cd-login > p, .cd-login > :deep(.ft-device) { flex-basis: 100%; }
.cd-field { display: grid; gap: .25rem; flex: 1 1 12rem; font-size: .875rem; }
.cd-check { display: inline-flex; align-items: center; gap: .5rem; min-height: 44px; }
.cd .gb-input, .cd .gb-btn { min-height: 44px; }
</style>
