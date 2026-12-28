<!-- Settings › Keys (GET, POST, PATCH and DELETE /api/keys): the key that
     signs what you write here, who else can sign, and whether the project
     counts signed decisions only. The signers file counts from the base
     branch: a new key is a change to the repository, that a developer
     brings there. -->
<template>
  <div class="set-panel ks">
    <h2 class="h4">Keys</h2>
    <p class="ks-lead">A signature proves who wrote a change. Your comments, approvals and sign-offs are signed with the SSH key that signs your commits. Without a key all works, and nothing asks for one.</p>
    <p v-if="error" class="epfl-alert epfl-alert-danger" role="alert">{{ error }}</p>
    <p v-if="!keys && !error" class="gb-hint">Loading…</p>

    <template v-if="keys">
      <p v-if="keys.base_error" class="epfl-alert epfl-alert-warning" role="alert">{{ keys.base }} does not read: {{ keys.base_error }}</p>
      <p v-else-if="keys.not_on_base" class="gb-note" data-testid="keys-not-on-base">Not on {{ keys.base }} yet. The keys and the setting count from there: commit {{ keys.file }} and .git-board.toml, and have a developer accept them.</p>

      <section class="ks-part" aria-labelledby="ks-you">
        <h3 id="ks-you" class="h5">Your key</h3>
        <template v-if="!keys.hosted && keys.yours">
          <p data-testid="your-key"><code>{{ keys.yours.fingerprint }}</code>, {{ yoursSays }}</p>
          <button v-if="!listed(keys.yours)" type="button" class="epfl-btn epfl-btn-primary epfl-btn-sm ks-fit" :disabled="busy" @click="write(() => addKey('', ''))">Add your key</button>
        </template>
        <template v-else>
          <p v-if="passkey" data-testid="your-passkey">Your passkey signs your decisions on this page, and the server never has it. {{ passkey.on_base ? '' : `It is not on ${keys.base} yet, and it counts from there.` }}</p>
          <p v-else-if="keys.hosted">This board is on a server, and the server signs for nobody. With a passkey you sign here, with your finger, your face or the PIN of your device.</p>
          <p v-else>There is none: {{ keys.key_error }}. Git signs your commits with the same key: set it in git’s <code>user.signingkey</code>.{{ hasPasskeys() ? ' Or make a passkey, and sign your decisions on this page.' : '' }}</p>
          <template v-if="!passkey">
            <p v-if="!keys.name" class="gb-note">Choose who you write as first. <router-link to="/settings/you">You</router-link></p>
            <button v-else-if="hasPasskeys()" type="button" class="epfl-btn epfl-btn-primary epfl-btn-sm ks-fit" :disabled="busy" @click="make">{{ made ? 'Make another passkey' : 'Make a passkey' }}</button>
            <p v-else-if="keys.hosted" class="gb-note">This page can’t make one: it has to be on https. Decide in git-board on your computer.</p>
            <div v-if="made" class="ks-form" data-testid="passkey-line">
              <label>Send this line to a developer of the project, who lists it in Settings, Keys <textarea class="epfl-input gb-mono" rows="3" readonly :value="made" @focus="($event.target as HTMLTextAreaElement).select()" /></label>
              <div class="ks-actions">
                <button type="button" class="epfl-btn epfl-btn-secondary epfl-btn-sm" @click="copy">{{ copied ? 'Copied' : 'Copy the line' }}</button>
              </div>
              <p class="gb-hint">It is public. Hand it over in a way that shows it comes from you: who lists it says that it is yours.</p>
            </div>
          </template>
        </template>
        <p v-if="keys.silent" class="gb-note" role="status">The last change was not signed: {{ keys.silent }}</p>

        <div v-if="keys.yours" class="gb-opts" role="radiogroup" aria-label="What this computer signs">
          <label v-for="o in modes" :key="o.value" class="gb-opt" :class="{ on: keys.signs === o.value }">
            <input type="radio" name="signs" :value="o.value" :checked="keys.signs === o.value" :disabled="busy" @change="write(() => patchKeys({ signs: o.value }))" />
            <span><b>{{ o.label }}</b><br /><span class="gb-hint">{{ o.hint }}</span></span>
          </label>
        </div>
      </section>

      <section class="ks-part" aria-labelledby="ks-who">
        <h3 id="ks-who" class="h5">Who can sign</h3>
        <ul v-if="keys.keys.length" class="ks-list">
          <li v-for="k in keys.keys" :key="k.name + k.key" :data-key="k.name">
            <GbIcon name="key" small />
            <div class="ks-what">
              <b>{{ k.agent ? `The agent ${k.agent} of ${k.of}` : k.name }}</b><span v-if="k.yours" class="gb-hint"> (you)</span>
              <span class="gb-hint ks-uses">{{ k.host ? `Passkey at ${k.host}. ` : '' }}{{ uses(k) }}<template v-if="k.before">, until {{ k.before }}</template><template v-if="!k.on_base">. Not on {{ keys.base }} yet</template></span>
              <code>{{ k.fingerprint }}</code>
              <div v-if="asking === k.key" class="ks-ask" role="group" :aria-label="`What happens to the key of ${k.name}`">
                <p>End it when {{ k.agent ? 'the agent stops' : `${k.name} leaves` }}: what it signed before stays good. Remove it when someone else may have it: nothing that it signed counts then.</p>
                <button type="button" class="epfl-btn epfl-btn-primary epfl-btn-sm" :disabled="busy" @click="done(() => patchKeys({ key: k.key, until: tomorrow() }))">End it after today</button>
                <button type="button" class="epfl-btn epfl-btn-secondary epfl-btn-sm" :disabled="busy" @click="done(() => removeKey(k.key))">Remove it</button>
                <button type="button" class="epfl-btn epfl-btn-secondary epfl-btn-sm" :disabled="busy" @click="asking = ''">Keep it</button>
              </div>
            </div>
            <button v-if="!keys.hosted && asking !== k.key" type="button" class="epfl-btn epfl-btn-secondary epfl-btn-sm" :disabled="busy" :aria-label="`End or remove the key of ${k.name}`" @click="asking = k.key">End or remove</button>
          </li>
        </ul>
        <p v-else>Nobody yet, so no change shows who signed it.</p>
        <p v-if="keys.hosted" class="gb-hint">A developer changes this list in git-board on their computer.</p>
        <button v-else-if="!adding" type="button" class="epfl-btn epfl-btn-secondary epfl-btn-sm ks-fit" @click="adding = true">Add someone’s key</button>
        <form v-else class="ks-form" aria-label="Add a key" @submit.prevent="add">
          <label>Login <input v-model.trim="name" class="epfl-input" placeholder="alice, or coder@alice for her agent" spellcheck="false" autocomplete="off" required /></label>
          <label>Public key, or the line of a passkey that they sent <textarea :value="key" @input="typed(($event.target as HTMLTextAreaElement).value)" class="epfl-input gb-mono" rows="2" placeholder="The line of their .pub file: ssh-ed25519 AAAA…" spellcheck="false" required /></label>
          <div class="ks-actions">
            <button type="submit" class="epfl-btn epfl-btn-primary epfl-btn-sm" :disabled="busy || !name || !key">Add the key</button>
            <button type="button" class="epfl-btn epfl-btn-secondary epfl-btn-sm" :disabled="busy" @click="adding = false">Cancel</button>
          </div>
        </form>
      </section>

      <section class="ks-part" aria-labelledby="ks-asks">
        <h3 id="ks-asks" class="h5">What this project asks</h3>
        <label class="set-check"><input type="checkbox" :checked="keys.required_here" :disabled="busy || keys.hosted" @change="write(() => patchKeys({ required: !keys!.required_here }))" /> Count signed decisions only</label>
        <p class="gb-hint">An approval, a sign-off or a risk then counts only with the signature of its author. A comment needs none. People without a key can write, and not decide.</p>
      </section>
    </template>
  </div>
</template>

<script setup lang="ts">
import { computed, ref } from 'vue';
import { addKey, getKeys, message, patchKeys, removeKey, type Keys, type SignKey } from '@/api';
import { hasPasskeys, keyLine, makePasskey } from '@/passkey';
import GbIcon from '@/components/GbIcon.vue';

const keys = ref<Keys | null>(null);
const error = ref('');
const busy = ref(false);
const adding = ref(false);
const asking = ref('');
const name = ref('');
const key = ref('');

const modes = [
  { value: 'all', label: 'Each change', hint: 'As signed commits. A security key asks for a touch for decisions only.' },
  { value: 'decisions', label: 'Decisions only', hint: 'Approvals, sign-offs, the risk.' },
  { value: 'none', label: 'Nothing', hint: '' },
];

const listed = (k: SignKey) => k.for.includes('changes');
const yoursSays = computed(() => {
  const k = keys.value!.yours!;
  if (!listed(k)) return 'and this project does not list it yet.';
  return k.on_base ? `listed as ${k.name}.` : `listed as ${k.name}, and not on ${keys.value!.base} yet.`;
});
const words = { changes: 'changes', checks: 'check results', releases: 'releases' };
const uses = (k: SignKey) => (k.for.length ? `Signs ${k.for.map((f) => words[f]).join(' and ')}` : 'Signs nothing here');
// the first day that it does not count: what it signed today stays good
const tomorrow = () => new Date(Date.now() + 864e5).toISOString().slice(0, 10);

async function write(f: () => Promise<Keys>): Promise<boolean> {
  busy.value = true;
  error.value = '';
  try {
    keys.value = await f();
    if (passkey.value) localStorage.removeItem(lineKey);
    return true;
  } catch (e) {
    error.value = message(e);
    return false;
  } finally {
    busy.value = false;
  }
}
async function done(f: () => Promise<Keys>) {
  if (await write(f)) asking.value = '';
}
// the passkey of this address that the project lists for you
const passkey = computed(() => keys.value?.keys.find((k) => k.yours && k.host === location.hostname));
// the line of the passkey just made, kept until the project lists it
const lineKey = 'gb-passkey-line';
const made = ref(localStorage.getItem(lineKey) ?? '');
const copied = ref(false);
async function make() {
  const as = keys.value!.name!;
  error.value = '';
  let line: string;
  try {
    line = await makePasskey(as);
  } catch {
    error.value = 'No passkey was made. Try again, and confirm with your finger, your face or your PIN.';
    return;
  }
  if (!keys.value!.hosted) {
    await write(() => addKey(as, line));
    return;
  }
  copied.value = false;
  made.value = `${as} namespaces="git-board-change" ${line}`;
  localStorage.setItem(lineKey, made.value);
}
async function copy() {
  await navigator.clipboard.writeText(made.value);
  copied.value = true;
}
function typed(text: string) {
  const l = keyLine(text);
  if (!l.login) {
    key.value = text;
    return;
  }
  name.value = l.login;
  key.value = l.key;
}
async function add() {
  if (await write(() => addKey(name.value, key.value))) {
    adding.value = false;
    name.value = key.value = '';
  }
}
void write(getKeys);
</script>

<style scoped>
.ks, .ks-part { display: grid; gap: .75rem; min-width: 0; }
.ks { gap: 1.5rem; max-width: 46rem; }
.ks p, .ks h2, .ks h3 { margin: 0; }
.ks code { overflow-wrap: anywhere; }
.ks-fit { justify-self: start; }
.ks-list { list-style: none; margin: 0; padding: 0; display: grid; gap: 2px; }
.ks-list li { display: flex; align-items: flex-start; gap: .75rem; padding: .5rem 0; }
.ks-list li > .gb-icon { flex: none; margin-top: .25rem; }
.ks-what { flex: 1; min-width: 0; }
.ks-what > code { display: block; font-size: .8125rem; }
.ks-what > .ks-uses { display: block; }
.ks-ask { margin-top: .5rem; display: flex; flex-wrap: wrap; gap: .5rem; }
.ks-ask p { flex-basis: 100%; }
.ks-form, .ks-form label { display: grid; gap: .25rem; }
.ks-form { gap: .75rem; max-width: 32rem; }
.ks-actions { display: flex; flex-wrap: wrap; gap: .5rem; }
</style>
