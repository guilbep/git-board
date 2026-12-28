<!-- Settings › Roles: the project's teams ([teams]) and its people by role
     ([roles]), a login or a team each; the tab's draft saves whole, the
     file's other lines untouched. -->
<template>
  <div class="set-panel">
    <h2 class="h4">Roles</h2>
    <p class="rs-lead">Who holds each role for the whole project; one person, or a team: any one of its people then decides. An issue can still name its own.</p>

    <div class="set-cols">
      <div class="set-forms">
        <p v-if="modelError" class="gb-alert gb-alert-danger" role="alert">{{ modelError }}</p>
        <p v-else-if="!draft.value.value" class="rs-muted">Loading…</p>

        <template v-else>
          <ConfigRows :rows="rows" add-label="Add a role" @update="rows = $event" @add="rows = [...rows, { role: '', login: '' }]">
            <template #row="{ row }">
              <div class="rs-row">
                <input v-model="row.role" class="rs-input" placeholder="e.g. lead-dev" aria-label="Role" spellcheck="false" />
                <span class="rs-arrow">→</span>
                <input v-model="row.login" class="rs-input" placeholder="a login or a team" aria-label="Who holds the role" list="rs-who" spellcheck="false" />
              </div>
            </template>
          </ConfigRows>
          <datalist id="rs-who"><option v-for="t in teamRows.filter((t) => t.name.trim())" :key="t.name" :value="t.name.trim()">a team</option><option v-for="w in logins" :key="w" :value="w" /></datalist>
          <p class="gb-hint">
            The name is a field's: lower-case letters, digits and <code>-</code>. One login or one team each; a role declared here is a
            <code>person</code> field, so <code>lead-dev:@me</code> finds the issues that take you as lead dev while the project names you.
          </p>

          <h3 class="h5">Teams</h3>
          <ConfigRows :rows="teamRows" add-label="Add a team" @update="teamRows = $event" @add="teamRows = [...teamRows, { name: '', who: '' }]">
            <template #row="{ row }">
              <div class="rs-row">
                <input v-model="row.name" class="rs-input" placeholder="e.g. maps" aria-label="Team" spellcheck="false" />
                <span class="rs-arrow">→</span>
                <input v-model="row.who" class="rs-input rs-wide" placeholder="logins: alice, bob" aria-label="Who is in the team" spellcheck="false" />
              </div>
            </template>
          </ConfigRows>
          <p class="gb-hint">A team is written in this repository, so it works offline and has a history. Its people are logins, and never another team.</p>

          <ConfigSaveBar
            section="roles"
            :dirty="dirty"
            :saving="draft.saving.value"
            :saved="draft.saved.value"
            :valid="valid"
            :error="draft.saveError.value"
            :conflict="draft.conflict.value"
            :state="state"
            @save="save"
            @discard="reset"
            @reload="draft.load()"
            @overwrite="save(true)"
          />
        </template>


      </div>

      <ConfigRefPanel :sections="['roles']" title="what a role does" />
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed, onMounted, ref, watch } from 'vue';
import { SectionDraft, configModel, configModelError } from '@/configmodel';
import { people } from '@/me';
import ConfigRefPanel from '@/components/configforms/ConfigRefPanel.vue';
import ConfigRows from '@/components/configforms/ConfigRows.vue';
import ConfigSaveBar from '@/components/configforms/ConfigSaveBar.vue';

type RoleRow = { role: string; login: string };
type TeamRow = { name: string; who: string };
type Draft = { roles: Record<string, string>; teams: Record<string, string[]> };

const modelError = configModelError;
const logins = computed(() => [...new Set(people.value.map((p) => p.login).filter(Boolean))].sort());

const draft = new SectionDraft<Draft>(
  'roles',
  (m) => ({ roles: m.roles, teams: m.teams }),
  (a, b) => JSON.stringify(a) !== JSON.stringify(b),
  (value) => value,
);

// the rows, and back: the draft is the two tables, the rows are their pairs
const rows = ref<RoleRow[]>([]);
const teamRows = ref<TeamRow[]>([]);
const rowsOf = (v: Draft) => ({
  roles: Object.entries(v.roles).map(([role, login]) => ({ role, login })),
  teams: Object.entries(v.teams).map(([name, who]) => ({ name, who: who.join(', ') })),
});
watch(
  () => draft.value.value,
  (v) => {
    if (!v) return;
    const of = rowsOf(v);
    rows.value = of.roles;
    teamRows.value = of.teams;
  },
  { immediate: true },
);

const name = /^[a-z0-9-]*$/;
const valid = computed(() => rows.value.every((r) => name.test(r.role.trim())) && teamRows.value.every((t) => name.test(t.name.trim())));
const count = (n: number, what: string) => `${n} ${what}${n === 1 ? '' : 's'}`;
const state = computed(() => {
  const t = teamRows.value.filter((x) => x.name).length;
  return count(rows.value.filter((r) => r.role).length, 'role') + (t ? `, ${count(t, 'team')}` : '');
});

function reset() {
  if (configModel.value) draft.reset(configModel.value);
}

// the rows as the tables: a row without its name, or with nobody, is none
function typed(): Draft {
  const out: Draft = { roles: {}, teams: {} };
  for (const r of rows.value) if (r.role.trim() && r.login.trim()) out.roles[r.role.trim()] = r.login.trim();
  for (const t of teamRows.value) {
    const who = [...new Set(t.who.split(/[\s,]+/).map((w) => w.replace(/^@/, '')).filter(Boolean))];
    if (t.name.trim() && who.length) out.teams[t.name.trim()] = who;
  }
  return out;
}
// the rows are the draft until saved: dirty as soon as they differ
const dirty = computed(() => draft.dirty.value || (!!draft.value.value && JSON.stringify(typed()) !== JSON.stringify(draft.value.value)));
// a row half filled is typed too
draft.typing = () => JSON.stringify({ roles: rows.value, teams: teamRows.value }) !== JSON.stringify(rowsOf(draft.value.value ?? { roles: {}, teams: {} }));

async function save(overwrite = false) {
  draft.value.value = typed();
  await draft.save(overwrite);
}

onMounted(() => void draft.open());
</script>

<style scoped>
.set-panel { display: grid; gap: .75rem; container-type: inline-size; }
/* the forms left, the reference right, like the old editor; one column when narrow */
.set-cols { display: grid; grid-template-columns: minmax(0, 1fr) minmax(0, 1fr); gap: .75rem; align-items: start; }
.set-forms { display: grid; gap: .75rem; min-width: 0; }
@container (max-width: 52rem) { .set-cols { grid-template-columns: minmax(0, 1fr); } }
h2, p { margin: 0; }
.rs-lead { max-width: 42rem; color: var(--dim); }
.rs-muted { color: var(--dim); }
.rs-row { display: flex; align-items: center; gap: .5rem; }
.rs-input { flex: 1; min-width: 0; max-width: 14rem; padding: .375rem .625rem; border: 1px solid var(--line); background: var(--bg); color: var(--ink); font: inherit; }
.rs-wide { flex: 2; max-width: 28rem; }
.rs-input:focus { outline: 2px solid var(--ink); outline-offset: 2px; border-color: var(--ink); }
.rs-arrow { color: var(--dim); }
@container (max-width: 66rem) {
 .set-cols { grid-template-columns: minmax(0, 1fr); } }
</style>
