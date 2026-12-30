<!-- A login to a forge: in the browser where it can be, else a token, which
     goes to git's credential helper and is never shown again. -->
<template>
  <dialog ref="box" class="gb gb-dialog lib-dialog" aria-labelledby="lib-login" @close="$emit('close')">
    <h2 id="lib-login">{{ of.host ? `Log in to ${of.host}` : 'Log in to a forge' }}</h2>
    <div v-if="code" class="lib-step" role="status">
      <template v-if="code.state === 'waiting'">
        <p>Type this code on GitHub:</p>
        <p class="lib-goes"><strong class="gb-mono lib-code">{{ code.user_code }}</strong><button type="button" class="gb-btn" @click="copy">{{ copied ? 'Copied' : 'Copy' }}</button></p>
        <p><a :href="code.verification_uri" target="_blank" rel="noopener noreferrer">{{ code.verification_uri }}</a></p>
        <p class="gb-dim">This page goes on by itself once you have done it.</p>
      </template>
      <p v-else class="gb-note" data-needs>{{ code.error }}</p>
    </div>
    <form v-else-if="paste" @submit.prevent="keep">
      <template v-if="!of.host">
        <div class="gb-field"><label for="lib-login-host">Host</label><input id="lib-login-host" v-model="host" class="gb-mono" type="text" autocomplete="off" autocapitalize="off" spellcheck="false" placeholder="gitlab.example.org" required /></div>
        <div class="gb-field">
          <label for="lib-login-kind">Kind</label>
          <select id="lib-login-kind" v-model="kind"><option value="">As its name says</option><option value="github">GitHub</option><option value="gitlab">GitLab</option><option value="forgejo">Forgejo</option></select>
        </div>
      </template>
      <div class="gb-field"><label for="lib-login-token">Token</label><input id="lib-login-token" v-model="token" type="password" autocomplete="off" required /><small>From your account’s settings there. git keeps it, not git-board.</small></div>
      <p v-if="error" class="gb-note" data-needs role="alert">{{ error }}</p>
      <footer>
        <button type="button" class="gb-btn" @click="box?.close()">Cancel</button>
        <button type="submit" class="gb-btn" data-tone="main" :disabled="busy">Log in</button>
      </footer>
    </form>
    <p v-if="!paste && error" class="gb-note" data-needs role="alert">{{ error }}</p>
    <footer v-if="!paste">
      <button type="button" class="gb-btn" @click="box?.close()">Cancel</button>
      <button type="button" class="gb-btn" @click="byToken">Use a token</button>
      <button v-if="!code || code.state === 'failed'" type="button" class="gb-btn" data-tone="main" :disabled="busy" @click="inBrowser">Log in on GitHub</button>
    </footer>
  </dialog>
</template>

<script setup lang="ts">
import { onBeforeUnmount, onMounted, ref } from 'vue';
import { getLogin, keepToken, startLogin, type HomeLogin } from '@/api/home';
import type { DeviceLogin } from '@/api/sync';
import { useAct } from './act';

const props = defineProps<{ of: Pick<HomeLogin, 'host' | 'kind' | 'device'> }>();
const emit = defineEmits<{ close: []; done: [login: string, host: string] }>();
const box = ref<HTMLDialogElement | null>(null);
const paste = ref(!props.of.device);
const host = ref(props.of.host);
const kind = ref(props.of.kind);
const token = ref('');
const code = ref<DeviceLogin | null>(null);
const copied = ref(false);
const { busy, error, act } = useAct();
let poll = 0;

function finish(login: string, at: string) {
  emit('done', login, at);
  box.value?.close();
}
const keep = () =>
  act(async () => {
    const l = await keepToken(host.value, kind.value, token.value);
    finish(l.login ?? '', l.host);
  });
const inBrowser = () =>
  act(async () => {
    copied.value = false;
    code.value = await startLogin(host.value, kind.value);
    window.open(code.value.verification_uri, '_blank', 'noopener,noreferrer');
    clearInterval(poll);
    poll = window.setInterval(async () => {
      const d = await getLogin().catch(() => null);
      if (!d || d.user_code !== code.value?.user_code || d.state === 'waiting') return;
      clearInterval(poll);
      code.value = d;
      if (d.state === 'done') finish(d.login ?? '', host.value);
    }, 1000);
  });
function byToken() {
  clearInterval(poll);
  code.value = null;
  paste.value = true;
}
async function copy() {
  try {
    await navigator.clipboard.writeText(code.value?.user_code ?? '');
    copied.value = true;
  } catch {
    // no clipboard: the code is there to read
  }
}
onMounted(() => box.value?.showModal());
onBeforeUnmount(() => clearInterval(poll));
</script>
