<!-- Settings › People: everyone who wrote on the board, each with the
     accounts they have on forges (GET /api/people/all). A sync makes a
     person for each forge account it meets, so one human with a GitHub
     and a GitLab account can be two persons. Here you say they are one
     (POST /api/people/{id}/same), or give a person the account they have
     on another forge by its login (POST /api/people/{id}/accounts): the
     pictures and the names follow (docs/spec/data-model.md, One human). -->
<template>
  <div class="set-panel pp">
    <h2 class="h4">People</h2>
    <p class="pp-lead">
      Everyone who wrote on this board, with their accounts on forges. A sync makes a person for each account it meets. When someone has two, on GitHub and on GitLab say, tell it here: every list then shows them as one, with one name and one picture.
    </p>
    <p v-if="error" class="epfl-alert epfl-alert-danger" role="alert">{{ error }}</p>
    <p v-if="!me?.me" class="epfl-alert epfl-alert-info" role="note">Choose who you write as first: a change here is written in your name. <router-link to="/settings/you">You</router-link></p>

    <div v-if="groups.length" class="gb-table-wrap">
      <table class="gb-table pp-table">
        <thead><tr><th>Person</th><th>Accounts</th><th><span class="pp-hidden">Change</span></th></tr></thead>
        <tbody>
          <template v-for="g in groups" :key="g.first.id">
            <tr v-for="(p, i) in [g.first, ...g.others]" :key="p.id" :data-person="p.name">
              <td>
                <div class="pp-who" :class="{ 'pp-other': i > 0 }">
                  <GbAvatar v-if="i === 0" :name="p.name" :src="p.avatar_url" small />
                  <span>
                    <b>{{ p.name }}</b><span v-if="p.you" class="pp-note"> (you)</span>
                    <span v-if="i > 0" class="pp-note"> · shown as {{ g.first.name }}</span>
                    <span v-else-if="g.others.length" class="pp-note"> · {{ g.others.length + 1 }} persons, one human</span>
                  </span>
                </div>
              </td>
              <td>
                <ul v-if="p.accounts.length" class="pp-accounts">
                  <li v-for="a in p.accounts" :key="`${a.server}/${a.id}`">
                    <code>{{ a.server }}</code> {{ a.login }}
                    <button type="button" class="gb-linkbtn" :disabled="busy || !me?.me" :aria-label="`Remove ${a.login} on ${a.server} from ${p.name}`" @click="remove(p, a)">Remove</button>
                  </li>
                </ul>
                <span v-else class="pp-note">none</span>
              </td>
              <td class="pp-acts">
                <button type="button" class="epfl-btn epfl-btn-secondary epfl-btn-sm" :disabled="busy || !me?.me" @click="open('account', p)">Add an account</button>
                <button v-if="items.length > 1" type="button" class="epfl-btn epfl-btn-secondary epfl-btn-sm" :disabled="busy || !me?.me" @click="open('same', p)">Same person as…</button>
              </td>
            </tr>
          </template>
        </tbody>
      </table>
    </div>
    <p v-else-if="loaded && !error" class="pp-note">No one yet: the first sync, or the first person you make in <router-link to="/settings/you">You</router-link>, shows here.</p>

    <GbDialog v-model="formOpen">
      <section v-if="form" class="pp-dialog" role="dialog" aria-modal="true" aria-labelledby="pp-title">
        <form @submit.prevent="submit">
          <header class="pp-head">
            <h2 id="pp-title" class="h5">{{ form.mode === 'account' ? `Add an account to ${form.person.name}` : `${form.person.name} is the same person as…` }}</h2>
            <button type="button" class="gb-icon-btn" aria-label="Cancel" @click="form = null"><GbIcon name="close" /></button>
          </header>
          <div v-if="form.mode === 'account'" class="pp-fields">
            <div>
              <label class="pp-label" for="pp-server">The forge</label>
              <select id="pp-server" v-model="draft.server" class="epfl-input">
                <option v-for="s in servers" :key="s" :value="s">{{ s }}</option>
              </select>
            </div>
            <div>
              <label class="pp-label" for="pp-login">Their login there</label>
              <input id="pp-login" v-model.trim="draft.login" class="epfl-input" type="text" autocomplete="off" spellcheck="false" data-1p-ignore data-lpignore="true" data-form-type="other" placeholder="like ada" required />
              <p class="pp-note">git-board asks {{ draft.server }} once who this login is, and keeps the account's id: a renamed login is then followed. If another person has this account already, the two then show as one.</p>
            </div>
          </div>
          <div v-else class="pp-fields">
            <div>
              <label class="pp-label" for="pp-other">The other person</label>
              <select id="pp-other" v-model="draft.other" class="epfl-input" required>
                <option v-for="o in others" :key="o.id" :value="o.id">{{ o.name }}{{ o.login && o.login !== o.name ? ` (${o.login})` : '' }}{{ accountsOf(o) }}</option>
              </select>
            </div>
            <div v-if="names.length > 1">
              <label class="pp-label" for="pp-name">The name they show under</label>
              <select id="pp-name" v-model="draft.name" class="epfl-input">
                <option v-for="n in names" :key="n" :value="n">{{ n }}</option>
              </select>
            </div>
            <p class="pp-note">Each takes the accounts of the other. Every list then shows the two as one, and what each wrote stays theirs. To part them again, remove the shared accounts from one.</p>
          </div>
          <p v-if="formError" class="epfl-alert epfl-alert-danger" role="alert">{{ formError }}</p>
          <footer class="pp-foot">
            <span class="gb-grow" />
            <button type="button" class="epfl-btn epfl-btn-secondary" :disabled="busy" @click="form = null">Cancel</button>
            <button type="submit" class="epfl-btn epfl-btn-primary" :disabled="busy || (form.mode === 'account' ? !draft.login : !draft.other)">
              {{ busy ? 'Writing…' : form.mode === 'account' ? 'Add the account' : 'They are the same person' }}
            </button>
          </footer>
        </form>
      </section>
    </GbDialog>
  </div>
</template>

<script setup lang="ts">
import { computed, onMounted, ref } from 'vue';
import { addAccount, getEveryone, message, removeAccount, samePerson, type Account, type Everyone, type ListedPerson } from '@/api';
import GbAvatar from '@/components/GbAvatar.vue';
import GbDialog from '@/components/GbDialog.vue';
import GbIcon from '@/components/GbIcon.vue';
import { loadMe, me } from '@/me';
import { peopleGroups } from '@/people';

const items = ref<ListedPerson[]>([]);
const servers = ref<string[]>([]);
const loaded = ref(false);
const error = ref('');
const formError = ref('');
const busy = ref(false);
const form = ref<{ mode: 'account' | 'same'; person: ListedPerson } | null>(null);
const draft = ref({ server: '', login: '', other: '', name: '' });

const formOpen = computed({ get: () => !!form.value, set: (v) => { if (!v) form.value = null; } });
const groups = computed(() => peopleGroups(items.value));
// whom a person can be joined to: anyone not shown as the same already
const others = computed(() => {
  const p = form.value?.person;
  if (!p) return [];
  const first = (x: ListedPerson) => x.shown_as ?? x.id;
  return items.value.filter((o) => o.id !== p.id && first(o) !== first(p));
});
const names = computed(() => {
  const o = items.value.find((x) => x.id === draft.value.other);
  return [...new Set([form.value?.person.name, o?.name].filter((n): n is string => !!n))];
});
const accountsOf = (p: ListedPerson) => (p.accounts.length ? ` — ${p.accounts.map((a) => a.server).join(', ')}` : '');

function take(res: Everyone) {
  items.value = res.items;
  servers.value = res.servers;
  loaded.value = true;
}

function open(mode: 'account' | 'same', person: ListedPerson) {
  form.value = { mode, person };
  formError.value = '';
  // the forge they aren't on yet first
  const free = servers.value.find((s) => !person.accounts.some((a) => a.server === s));
  draft.value = { server: free ?? servers.value[0] ?? 'github.com', login: '', other: '', name: person.name };
}

async function write(act: () => Promise<Everyone>, onError: (m: string) => void) {
  busy.value = true;
  try {
    take(await act());
    form.value = null;
    error.value = '';
    void loadMe(); // names and pictures changed for every page
  } catch (e) {
    onError(message(e));
  } finally {
    busy.value = false;
  }
}

function submit() {
  const f = form.value;
  if (!f) return;
  const d = draft.value;
  void write(
    () => (f.mode === 'account' ? addAccount(f.person.id, d.server, d.login) : samePerson(f.person.id, d.other, d.name)),
    (m) => (formError.value = m),
  );
}

function remove(p: ListedPerson, a: Account) {
  void write(
    () => removeAccount(p.id, a.server, a.id),
    (m) => (error.value = m),
  );
}

onMounted(async () => {
  try {
    take(await getEveryone());
  } catch (e) {
    error.value = message(e);
    loaded.value = true;
  }
});
</script>

<style scoped>
.pp-lead { max-width: 46rem; color: var(--fg-muted); }
.pp-hidden { position: absolute; width: 1px; height: 1px; overflow: hidden; clip: rect(0 0 0 0); white-space: nowrap; }
.pp-note { color: var(--fg-muted); font-size: 0.875rem; }
.pp-who { display: flex; align-items: center; gap: 0.5rem; }
.pp-other { padding-left: 2rem; }
.pp-accounts { list-style: none; margin: 0; padding: 0; display: grid; gap: 0.25rem; }
.pp-acts { white-space: nowrap; text-align: right; }
.pp-acts .epfl-btn + .epfl-btn { margin-left: 0.5rem; }
.pp-dialog { width: min(34rem, calc(100vw - 2rem)); background: var(--bg); padding: 1.5rem 2rem; }
.pp-head { display: flex; align-items: center; justify-content: space-between; gap: 1rem; margin-bottom: 1rem; }
.pp-head h2 { margin: 0; }
.pp-fields { display: grid; gap: 1rem; margin-bottom: 1rem; }
.pp-label { display: block; font-weight: 600; margin-bottom: 0.25rem; }
.pp-foot { display: flex; gap: 0.5rem; }
</style>
