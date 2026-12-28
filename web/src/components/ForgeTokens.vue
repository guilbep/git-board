<!-- Settings › Sync › Tokens: the forges' tokens, as git board forge
     status reads them (GET /api/forges/auth): for each forge, for each of
     its accounts (the posting login, yours), whether a token is found and
     where — an environment variable, git's credential helper, or gh's login. Check
     asks each forge whose each token is. Add a token (POST
     /api/forges/auth) stores it in git's credential helper (forge login,
     ADR 0010): never the file, never shown again, the body alone. -->
<template>
  <section id="tokens" class="ft">
    <div class="ft-head">
      <div>
        <h3 class="h5">Tokens</h3>
        <p class="ft-lead">
          Each forge syncs with a token: taken from <code>GITHUB_TOKEN</code> / <code>GITLAB_TOKEN</code>, else git's credential helper, else (GitHub) <code>gh</code>'s login, as the list below shows. When GitHub refuses a token, the next source is used, and the list says so. A token is never shown.
          <button type="button" class="gb-linkbtn" @click="guideOpen = true">How forges work</button>
        </p>
      </div>
      <div class="ft-actions">
        <button type="button" class="gb-btn gb-btn-sm" :disabled="checking || busy" @click="check">
          {{ checking ? 'Checking…' : 'Check' }}
        </button>
        <button type="button" class="gb-btn gb-btn-primary gb-btn-sm" :disabled="busy" @click="adding = true">+ Add a token</button>
      </div>
    </div>
    <p v-if="error" class="gb-alert gb-alert-danger" role="alert">{{ error }}</p>

    <DeviceCode :dev="dev" :copied="copied" @copy="copyCode" />

    <div v-if="items.length" class="gb-table-wrap">
      <table class="gb-table">
        <thead><tr><th>Forge</th><th>Account</th><th>Token</th></tr></thead>
        <tbody>
          <template v-for="f in items" :key="f.name">
            <tr v-for="(t, i) in f.tokens" :key="`${f.name} ${t.role}`">
              <td v-if="i === 0" :rowspan="f.tokens.length">
                <b>{{ f.name }}</b> <span class="ft-kind">{{ kindName(f.kind) }}</span>
                <div class="ft-note">{{ f.host }} · {{ f.project }}</div>
              </td>
              <td>{{ who(t) }}</td>
              <td>
                {{ line(t) }}
                <!-- a good login shows nothing loud (ea8f70e): its two logins are quiet links -->
                <button v-if="i === 0 && f.device" type="button" :class="good(t) ? 'gb-linkbtn ft-login' : 'gb-btn gb-btn-primary gb-btn-sm ft-login'" :disabled="busy || dev?.state === 'waiting'" @click="loginInBrowser(f.name)">
                  {{ good(t) ? 'Log in again' : 'Log in with GitHub' }}
                </button>
                <!-- the helper holds a token GitHub refuses, gh's login works:
                     gh becomes the helper, so the stale entry stops mattering -->
                <template v-if="t.source?.startsWith(ghOverHelper)">
                  <button type="button" class="gb-btn gb-btn-sm ft-login" :disabled="busy" data-testid="use-gh" @click="useGh(f.name)">Let git use gh's login</button>
                  <div class="ft-note">It runs <code>gh auth setup-git</code>, which changes <code>~/.gitconfig</code> for {{ f.host }}: git then asks gh for the token.</div>
                </template>
                <!-- the same login, its token also able to write packages: docker is logged in to ghcr.io with it -->
                <button v-if="i === 0 && f.device" type="button" :class="good(t) ? 'gb-linkbtn ft-login' : 'gb-btn gb-btn-sm ft-login'" :disabled="busy || dev?.state === 'waiting'" title="For a release that pushes images to ghcr.io. It asks GitHub for the right to write packages, and replaces the login Docker has for ghcr.io." @click="loginInBrowser(f.name, true)">
                  {{ good(t) ? 'Log Docker in to ghcr.io' : 'Log in, and log Docker in to ghcr.io' }}
                </button>
              </td>
            </tr>
          </template>
        </tbody>
      </table>
    </div>
    <p v-else-if="!error" class="ft-note">No forge: none in <code>.git-board.toml</code>, and none found in the git remotes.</p>

    <GbDialog v-model="adding">
      <section class="ft-dialog" role="dialog" aria-modal="true" aria-labelledby="ft-title">
        <form @submit.prevent="store">
          <header class="ft-head">
            <h2 id="ft-title" class="h5">Add a token</h2>
            <button type="button" class="gb-icon-btn" aria-label="Cancel" @click="adding = false"><GbIcon name="close" /></button>
          </header>
          <div class="ft-fields">
            <div>
              <label class="ft-label" for="ft-forge">The forge</label>
              <select id="ft-forge" v-model="draft.forge" class="gb-input">
                <option v-for="f in items" :key="f.name" :value="f.name">{{ f.name }} — {{ f.host }}/{{ f.project }}</option>
              </select>
            </div>
            <div>
              <label class="ft-label" for="ft-login">The account it is for <span class="ft-note">optional</span></label>
              <input id="ft-login" v-model="draft.login" class="gb-input" type="text" autocomplete="off" data-1p-ignore data-lpignore="true" data-form-type="other" placeholder="yours on the host" />
              <p class="ft-note">Empty: your own account on the host, else the forge's posting account.</p>
            </div>
            <div>
              <label class="ft-label" for="ft-token">The token</label>
              <input id="ft-token" v-model="draft.token" class="gb-input" type="password" autocomplete="off" data-1p-ignore data-lpignore="true" data-form-type="other" required />
              <p class="ft-note">It goes to git's credential helper (the same store <code>git credential approve</code> fills), never to <code>.git-board.toml</code>, and is never shown again. Every repository of yours on this machine reads it.</p>
            </div>
            <p v-if="error" class="gb-alert gb-alert-danger" role="alert">{{ error }}</p>
          </div>
          <footer class="ft-foot">
            <span class="gb-grow" />
            <button type="button" class="gb-btn" :disabled="busy" @click="adding = false">Cancel</button>
            <button type="submit" class="gb-btn gb-btn-primary" :disabled="busy || !draft.token || !draft.forge">{{ busy ? 'Storing…' : 'Store the token' }}</button>
          </footer>
        </form>
      </section>
    </GbDialog>

    <ForgesGuide v-model="guideOpen" />
  </section>
</template>

<script setup lang="ts">
import { kindName } from '@/forgekinds';
import GbDialog from '@/components/GbDialog.vue';
import { onMounted, ref, watch } from 'vue';
import { getForgeAuth, message, storeForgeToken, useGhLogin, type ForgeAuth, type ForgeToken } from '@/api';
import DeviceCode from '@/components/DeviceCode.vue';
import { useDeviceLogin } from '@/devicelogin';
import ForgesGuide from '@/components/ForgesGuide.vue';
import GbIcon from '@/components/GbIcon.vue';

// forges: the forges' names, undefined until the page has read them. One
// added or removed later is a reason to read the tokens again.
const props = defineProps<{ forges?: string | undefined }>();
const emit = defineEmits<{ changed: [] }>();

const items = ref<ForgeAuth[]>([]);
const error = ref('');
const checking = ref(false);
const busy = ref(false);
const adding = ref(false);
const guideOpen = ref(false);
const draft = ref({ forge: '', login: '', token: '' });

const who = (t: ForgeToken) =>
  t.role === 'you' ? `${t.login} (you)` : t.login ? `${t.login} (posting)` : 'any login (posting)';

// good: the forge said the token is the account's (Check, or the startup look)
const good = (t: ForgeToken) => t.found && !t.error && !!t.owner && (!t.login || t.owner.toLowerCase() === t.login.toLowerCase());

// the token, said as forge status says it: found and where, and, checked,
// whose the forge says it is. Never the token.
function line(t: ForgeToken): string {
  if (!t.found) return 'none found: add one above';
  if (t.error) return `found (${t.source}), but the forge refused it: ${t.error}. Log in again, or add a token.`;
  if (t.owner && t.login && t.owner.toLowerCase() !== t.login.toLowerCase()) return `found (${t.source}), but it is ${t.owner}'s`;
  if (t.owner) return `found (${t.source}), it is ${t.owner}'s`;
  // found is not good: only Check asks the forge
  return `found (${t.source}), not checked: Check asks the forge if it takes it`;
}

async function load(check = false) {
  if (check) checking.value = true;
  try {
    items.value = (await getForgeAuth(check)).items;
    error.value = '';
  } catch (e) {
    error.value = message(e);
  } finally {
    checking.value = false;
  }
}
const check = () => load(true);

// a fresh dialog each time it opens, on the first forge
watch(adding, (o) => {
  if (!o) return;
  draft.value = { forge: items.value[0]?.name ?? '', login: '', token: '' };
  error.value = '';
});

async function store() {
  busy.value = true;
  error.value = '';
  try {
    await storeForgeToken({ forge: draft.value.forge, login: draft.value.login.trim(), token: draft.value.token });
    draft.value.token = ''; // not kept in the page
    adding.value = false;
    await load();
    emit('changed');
  } catch (e) {
    error.value = message(e);
  } finally {
    busy.value = false;
  }
}

// the row's source when git's credential helper holds a refused token
// (forge/github FromGhOverA)
const ghOverHelper = "git's credential helper holds a refused token, gh's login is used";
async function useGh(forge: string) {
  busy.value = true;
  error.value = '';
  try {
    await useGhLogin(forge);
    await load(true); // the row reads as the helper's token, checked
    emit('changed');
  } catch (e) {
    error.value = message(e);
  } finally {
    busy.value = false;
  }
}

// a login in the browser: the code shown, GitHub's answer polled
const { dev, copied, start: startLogin, copyCode } = useDeviceLogin(async () => {
  await load();
  emit('changed');
});
async function loginInBrowser(forge: string, packages = false) {
  error.value = '';
  error.value = await startLogin(forge, packages);
}

onMounted(() => void load());
watch(() => props.forges, (now, was) => {
  if (now !== undefined && was !== undefined) void load();
});
</script>

<style scoped>
.ft { display: flex; flex-direction: column; gap: 1rem; }
.ft h3, .ft p { margin: 0; }
.ft-head { display: flex; flex-wrap: wrap; align-items: flex-start; justify-content: space-between; gap: 1rem; }
.ft-lead { max-width: 44rem; color: var(--dim); }
.ft-actions { display: flex; flex-wrap: wrap; align-items: center; gap: .5rem; }
.ft-kind, .ft-note { font-size: .8125rem; color: var(--dim); }
.ft-dialog { display: grid; grid-template-columns: minmax(0, 1fr); width: min(36rem, calc(100vw - 2rem)); background: var(--bg); }
.ft-dialog form { display: flex; flex-direction: column; gap: 1.25rem; padding: 1.5rem 2rem; overflow: auto; }
.ft-fields { display: flex; flex-direction: column; gap: 1rem; min-width: 0; }
.ft-label { display: block; margin-bottom: .375rem; font-weight: 700; }
.ft-foot { display: flex; flex-wrap: wrap; align-items: center; gap: .75rem; margin-top: auto; padding-top: .5rem; }
.gb-grow { flex: 1; }
.ft-login { margin-left: .5rem; }
.gb-linkbtn { cursor: pointer; font: inherit; display: inline-flex; align-items: center; gap: .375rem; min-height: 2rem; padding: 0 .625rem; border: 1px solid var(--line); border-radius: var(--radius); background: var(--bg); color: var(--ink); font-size: .875rem; font-weight: 600; line-height: 1.2; text-align: start; text-decoration: none; }
@media (max-width: 47.99rem) {
  .ft-dialog form { padding: 1.25rem 1rem; }
}
.gb-linkbtn:hover { border-color: var(--cool); }
.gb-linkbtn:disabled { background: var(--panel); color: var(--dim); }
</style>
