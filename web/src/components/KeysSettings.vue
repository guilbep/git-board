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
        <p v-if="keys.hosted">This board is on a server, and the server signs for nobody. Add the public key of your computer below, and sign with git-board there.</p>
        <template v-else-if="keys.yours">
          <p data-testid="your-key"><code>{{ keys.yours.fingerprint }}</code>, {{ yoursSays }}</p>
          <button v-if="!listed(keys.yours)" type="button" class="epfl-btn epfl-btn-primary epfl-btn-sm ks-fit" :disabled="busy" @click="write(() => addKey('', ''))">Add your key</button>
        </template>
        <p v-else>There is none: {{ keys.key_error }}. Git signs your commits with the same key: set it in git’s <code>user.signingkey</code>.</p>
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
              <span class="gb-hint ks-uses">{{ uses(k) }}<template v-if="k.before">, until {{ k.before }}</template><template v-if="!k.on_base">. Not on {{ keys.base }} yet</template></span>
              <code>{{ k.fingerprint }}</code>
              <div v-if="asking === k.key" class="ks-ask" role="group" :aria-label="`What happens to the key of ${k.name}`">
                <p>End it when {{ k.agent ? 'the agent stops' : `${k.name} leaves` }}: what it signed before stays good. Remove it when someone else may have it: nothing that it signed counts then.</p>
                <button type="button" class="epfl-btn epfl-btn-primary epfl-btn-sm" :disabled="busy" @click="done(() => patchKeys({ key: k.key, until: tomorrow() }))">End it after today</button>
                <button type="button" class="epfl-btn epfl-btn-secondary epfl-btn-sm" :disabled="busy" @click="done(() => removeKey(k.key))">Remove it</button>
                <button type="button" class="epfl-btn epfl-btn-secondary epfl-btn-sm" :disabled="busy" @click="asking = ''">Keep it</button>
              </div>
            </div>
            <button v-if="asking !== k.key" type="button" class="epfl-btn epfl-btn-secondary epfl-btn-sm" :disabled="busy" :aria-label="`End or remove the key of ${k.name}`" @click="asking = k.key">End or remove</button>
          </li>
        </ul>
        <p v-else>Nobody yet, so no change shows who signed it.</p>
        <button v-if="!adding" type="button" class="epfl-btn epfl-btn-secondary epfl-btn-sm ks-fit" @click="adding = true">Add someone’s key</button>
        <form v-else class="ks-form" aria-label="Add a key" @submit.prevent="add">
          <label>Login <input v-model.trim="name" class="epfl-input" placeholder="alice, or coder@alice for her agent" spellcheck="false" autocomplete="off" required /></label>
          <label>Public key <textarea v-model.trim="key" class="epfl-input gb-mono" rows="2" placeholder="The line of their .pub file: ssh-ed25519 AAAA…" spellcheck="false" required /></label>
          <div class="ks-actions">
            <button type="submit" class="epfl-btn epfl-btn-primary epfl-btn-sm" :disabled="busy || !name || !key">Add the key</button>
            <button type="button" class="epfl-btn epfl-btn-secondary epfl-btn-sm" :disabled="busy" @click="adding = false">Cancel</button>
          </div>
        </form>
      </section>

      <section class="ks-part" aria-labelledby="ks-asks">
        <h3 id="ks-asks" class="h5">What this project asks</h3>
        <label class="set-check"><input type="checkbox" :checked="keys.required_here" :disabled="busy" @change="write(() => patchKeys({ required: !keys!.required_here }))" /> Count signed decisions only</label>
        <p class="gb-hint">An approval, a sign-off or a risk then counts only with the signature of its author. A comment needs none. People without a key can write, and not decide.</p>
      </section>
    </template>
  </div>
</template>

<script setup lang="ts">
import { computed, ref } from 'vue';
import { addKey, getKeys, message, patchKeys, removeKey, type Keys, type SignKey } from '@/api';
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
