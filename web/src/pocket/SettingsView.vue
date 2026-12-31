<!-- The tokens, what this phone holds, and the way out. -->
<template>
  <h1 class="gb-h1">{{ logins.length ? 'Settings' : 'All your issues, offline too' }}</h1>
  <ul v-if="!logins.length" class="pk-why">
    <li><PkIcon name="list" :size="24" />Every organisation in one list</li>
    <li><PkIcon name="cut" :size="24" />Read and write with no network</li>
    <li><PkIcon name="person" :size="24" />From GitHub or GitLab to this phone: no other server sees your issues</li>
  </ul>

  <section v-if="logins.length">
    <h2 class="gb-h2 pk-part"><PkIcon name="key" />Your logins</h2>
    <ul>
      <li v-for="l in logins" :key="l.login" class="gb-line pk-login">
        <div>{{ l.login }}<span class="gb-dim">{{ [...repos.values()].filter((r) => r.login === l.login).length }} repositories<template v-if="owners(l)"> of {{ owners(l) }}</template></span></div>
        <p v-if="chooses(l)" class="gb-dim">GitHub asks for one account at a time. For another organisation, press it again: Pocket shows them all together.</p>
        <div class="pk-acts">
          <a v-if="chooses(l)" class="gb-btn" :href="CHOOSE">Choose repositories</a>
          <button v-if="logins.length > 1" type="button" class="gb-btn" :aria-label="`Log out ${l.login}`" @click="leaving = leaving === l.login ? '' : l.login">Log out</button>
        </div>
        <div v-if="leaving === l.login" class="gb-note" data-needs>
          <template v-if="waitsFor(l)"><strong>{{ waitsFor(l) }} not sent</strong> They need this login. <a href="#/waiting">Send them or save a copy</a> first.</template>
          <template v-else><strong>Its issues stay where they are.</strong> This removes their copy on this phone. <span class="pk-acts"><button type="button" class="gb-btn" data-tone="needs" @click="logOut(l)">Log out</button></span></template>
        </div>
      </li>
    </ul>
  </section>

  <button v-if="logins.length" type="button" class="gb-btn pk-big" :aria-expanded="adds" @click="adds = !adds"><PkIcon :name="adds ? 'x' : 'plus'" />{{ adds ? 'Not now' : 'Add a login' }}</button>
  <template v-if="adds || !logins.length">
    <form class="pk-form" @submit.prevent="add">
      <div class="gb-field">
        <label for="pk-host">Where your issues are</label>
        <select id="pk-host" v-model="at"><option v-for="h in hosts" :key="h" :value="h">{{ forgeAt(h).say }}</option><option value="">Another GitLab</option></select>
      </div>
      <template v-if="!at">
        <div class="gb-field" :data-wrong="wrong ? '' : undefined">
          <label for="pk-address">Its address</label>
          <input id="pk-address" v-model="address" type="text" inputmode="url" placeholder="gitlab.example.org" autocomplete="off" autocapitalize="off" spellcheck="false" />
          <small v-if="wrong" role="alert">{{ wrong }}</small>
        </div>
        <div class="pk-acts"><button type="submit" class="gb-btn" data-tone="main" :disabled="!address.trim()">Add it</button></div>
      </template>
      <template v-if="canLogIn(at)">
        <div class="pk-acts">
          <button type="button" class="gb-btn" data-tone="main" :disabled="adding || !online" @click="logIn">Log in at {{ forgeAt(at).say }}</button>
          <button v-if="!paste" type="button" class="gb-btn" @click="paste = true">Use a token instead</button>
        </div>
      </template>
      <p v-if="refusedLogin" class="gb-note" data-needs role="alert">{{ refusedLogin }}</p>
      <template v-if="at && (paste || !canLogIn(at))">
        <div class="gb-field" :data-wrong="wrong ? '' : undefined">
          <label for="pk-token">{{ logins.length ? 'Add a token' : `Your ${forgeAt(at).say} token` }}</label>
          <input id="pk-token" v-model="token" type="password" autocomplete="off" autocapitalize="off" spellcheck="false" />
          <small v-if="wrong" role="alert">{{ wrong }}</small>
        </div>
        <div class="pk-acts">
          <button type="submit" class="gb-btn" data-tone="main" :disabled="!token.trim() || adding">{{ logins.length ? 'Add it' : 'Start' }}</button>
          <a class="gb-btn" :href="tokenPage(at)" target="_blank" rel="noopener">Make a token on {{ forgeAt(at).say }}</a>
          <button v-if="unused(at)" type="button" class="gb-btn" @click="keepHosts(added.filter((h) => h !== at))">Remove this address</button>
        </div>
      </template>
    </form>
    <details v-if="at" class="gb-note pk-allow">
      <summary>{{ canLogIn(at) && !paste ? 'What you allow' : 'What the token needs' }}<PkIcon name="next" :size="20" /></summary>
      <template v-if="at === 'github.com' && canLogIn(at) && !paste">Your issues and pull requests, to read and to write, and their checks to read. To merge a pull request it needs to write your code too. GitHub asks you which repositories. The login passes through this page’s own small server, which does not keep it.</template>
      <template v-else-if="at === 'github.com'">A fine-grained token, with “Issues: read and write”. For pull requests, “Pull requests: read and write”, “Actions: read” and “Commit statuses: read” too. To merge, “Contents: read and write” too: such a token can change your code. It is for one organisation, so make one for each.</template>
      <template v-else-if="canLogIn(at) && !paste">You allow this page the whole “api” of {{ forgeAt(at).say }}: it has no right for issues alone, so this login can change your code too. “Remove all from this phone” ends it.</template>
      <template v-else>It needs the scope “api”: GitLab has none for issues alone, so this token can change your code too. Give it a near end date.</template>
      It stays in this browser<template v-if="shared">, where the other pages of {{ host }} could read it: this is a trial</template>.
    </details>
  </template>

  <section v-if="notices !== 'none'">
    <h2 class="gb-h2 pk-part"><PkIcon name="bell" />Notifications</h2>
    <p v-if="notices === 'home'">On an iPhone they work from the home screen alone. Press Share, then Add to Home Screen, and open Pocket from there.</p>
    <p v-else-if="notices === 'blocked'">This phone does not let Pocket send any. Allow them for Pocket in the phone’s settings.</p>
    <template v-else>
      <p>{{ notices === 'on' ? 'They are on for GitHub.' : 'They are off.' }} They tell you when someone on GitHub asks for your review, gives you an issue, mentions you or answers you, and when your checks fail.</p>
      <p v-if="notices === 'off'" class="gb-dim">The server of this page then keeps your GitHub name, the numbers of the repositories that you chose, and this phone’s address for messages. It keeps no login and no issue.</p>
      <div class="pk-acts"><button type="button" class="gb-btn" :disabled="turning || !online" @click="turn">{{ notices === 'on' ? 'Turn them off' : 'Turn them on' }}</button></div>
      <p v-if="notTurned" class="gb-note" data-needs role="alert">{{ notTurned }}</p>
    </template>
  </section>

  <section>
    <h2 class="gb-h2 pk-part"><PkIcon name="look" />Theme</h2>
    <LookPicker />
  </section>

  <section v-if="logins.length">
    <h2 class="gb-h2 pk-part"><PkIcon name="agent" />Your agent</h2>
    <div class="gb-field">
      <label for="pk-agent">Its name in a comment</label>
      <input id="pk-agent" v-model="named" type="text" placeholder="claude" autocomplete="off" autocapitalize="off" spellcheck="false" />
      <small>When checks fail, Repair writes a comment to @{{ agent }}. It works where an agent answers its name.</small>
    </div>
  </section>

  <section v-if="logins.length">
    <h2 class="gb-h2 pk-part"><PkIcon name="phone" />On this phone</h2>
    <p>{{ issues.size }} issues of {{ repos.size }} repositories<template v-if="updated">, read {{ when(updated, true) }}</template>. {{ kept ? 'The browser keeps them for good.' : 'The browser may clear them to make room. Add this page to your home screen: it keeps them better there.' }}</p>
    <div class="pk-acts">
      <button type="button" class="gb-btn" @click="asking = !asking">Remove all from this phone</button>
    </div>
    <div v-if="asking" class="gb-note" data-needs>
      <template v-if="waiting.length"><strong>{{ waiting.length }} not sent</strong> They are only here. <a href="#/waiting">Send them or save a copy</a> first.</template>
      <template v-else><strong>Your issues stay where they are.</strong> This removes the copy, and logs you out here. <button type="button" class="gb-btn" data-tone="needs" @click="removeAll">Remove all</button></template>
    </div>
  </section>
  <p class="gb-dim">Version {{ version }}</p>
</template>

<script setup lang="ts">
import { onMounted, ref, watch } from 'vue';
import { when } from '@/when';
import PkIcon from './PkIcon.vue';
import { agent, named } from './agent.ts';
import { forgeAt, hostOfLogin, tokenPage } from './forges.ts';
import { added, hostIn, hosts, keepHosts } from './hosts.ts';
import LookPicker from './LookPicker.vue';
import { look, notices, turnOff, turnOn } from './notices.ts';
import { CHOOSE, begin, canLogIn, chooses } from './oauth.ts';
import { go } from './route.ts';
import type { Login } from './types.ts';
import { addLogin, forget, issues, kept, leave, logins, online, problem, refusedLogin, repos, updated, waiting, waitsFor } from './state.ts';

const host = location.host;
const shared = location.pathname !== '/'; // an address of its own shares it with nobody
const version = __VERSION__;
const unused = (h: string) => added.includes(h) && !logins.value.some((l) => hostOfLogin(l) === h);
const at = ref(added.find(unused) ?? hosts[0]!); // one just added: its token is next
const address = ref('');
const adds = ref(!!refusedLogin.value || added.some(unused) || problem.value.includes('Log in again')); // the form, folded once there is a login
watch(refusedLogin, (why) => why && (adds.value = true));
const token = ref('');
const wrong = ref('');
const adding = ref(false);
const asking = ref(false);
const paste = ref(false);
const leaving = ref('');
const owners = (l: Login) => [...new Set([...repos.value.values()].filter((r) => r.login === l.login).map((r) => r.owner))].sort().join(', ');

const turning = ref(false);
const notTurned = ref('');
onMounted(look);
async function turn() {
  turning.value = true;
  notTurned.value = '';
  await (notices.value === 'on' ? turnOff() : turnOn()).catch((e: unknown) => (notTurned.value = e instanceof Error ? e.message : String(e)));
  turning.value = false;
}
async function removeAll() {
  await turnOff().catch(() => {});
  await forget();
}
async function logOut(l: Login) {
  await turnOff(l).catch(() => {});
  await leave(l);
  await look();
}

async function logIn() {
  adding.value = true; // until the page leaves
  refusedLogin.value = '';
  await begin(at.value).catch((e: unknown) => {
    refusedLogin.value = e instanceof Error ? e.message : String(e);
    adding.value = false;
  });
}
addEventListener('pageshow', (e) => e.persisted && (adding.value = false)); // back, without having logged in

watch([at, address], () => (wrong.value = ''));

function addHost() {
  const host = hostIn(address.value);
  if (!host) return void (wrong.value = 'Write it as in your browser, such as gitlab.example.org.');
  if (hosts.includes(host)) return void (at.value = host);
  try {
    keepHosts([...added, host]);
  } catch {
    wrong.value = 'This browser keeps no data for this page. A private window does that.';
  }
}
async function add() {
  wrong.value = '';
  if (!at.value) return addHost();
  adding.value = true;
  try {
    const first = !logins.value.length;
    await addLogin(at.value, token.value);
    token.value = '';
    adds.value = false;
    if (first) go('#/');
  } catch (e) {
    wrong.value = e instanceof Error ? e.message : String(e);
  }
  adding.value = false;
}
</script>
