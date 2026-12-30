<!-- The issue's head, v2 (ADR 0023, section 5):
     the title alone, on one line where it can; the fields line, the
     status and its next step first, "by #N" for what blocks it, the top
     fields (a person's as faces, an empty one to fill), "+N more" or
     "More fields", the one way to the others. (The branch line, the
     spec's verdict are the cycle's, M6.) The issues that name this one in a
     field: Sub-issues, Blocks. The identity (number,
     forges, bell) is the bar's. A value opens its own editor, dense
     (FieldEditor); "+N more" lists every field (FieldPanel). -->
<template>
  <div class="gb-head">
    <slot v-if="renaming" name="rename" />
    <component :is="page ? 'h1' : 'h2'" v-else :id="titleId" class="gb-head-title">{{ thread.shown_title }}</component>

    <fieldset class="gb-hline" aria-label="Fields" :disabled="!sets">
      <StatusStepper :id="thread.id" :current="status" :closed="thread.status === 'closed'" :fields="fields" :busy="saving" :flag="statusFlag" :set-status="setStatus" @changed="emit('changed')" />
      <template v-for="b in line.blockedBy" :key="b">
        <button v-if="blocker(b)?.id" type="button" class="gb-hby" :title="blocker(b)?.title" @click="openBlocker(b)">by {{ b }}</button>
        <span v-else class="gb-hby">by {{ b }}</span>
      </template>
      <GbPopover v-for="f in slots" :key="f.name" :label="f.values.length ? `${displayName(f.name)}: ${said(f.name, f.values)}. Change it` : `${displayName(f.name)}: nobody yet. Choose someone`" :title="displayName(f.name)" button-class="gb-hv">
        <template #button>
          <span v-if="!f.values.length" class="gb-hassign" aria-hidden="true"><GbIcon name="user" small /></span>
          <span v-else-if="typeOf(f.name, fields) === 'person'" class="gb-hfaces">
            <GbAvatar v-for="v in f.values.slice(0, 4)" :key="v" :name="nameOf(v)" :src="avatarOf(v)" small :dark="v === myLogin" :title="`${nameOf(v)}${v === myLogin ? ' (you)' : ''}`" />
            <span v-if="f.values.length > 4" class="gb-hfaces-more">+{{ f.values.length - 4 }}</span>
          </span>
          <template v-else>
            <ValueMark v-if="f.values.length === 1" :field="f.name" :value="f.values[0]!" />
            <span>{{ said(f.name, f.values) }}</span>
          </template>
          <span v-if="held(f.name)" class="gb-flag is-held">held</span>
        </template>
        <template #default="{ close }">
          <FieldPanel :id="thread.id" :names="[f.name]" :fields="fields" :labels="thread.labels" :refs="refs.out" :refs-known="refsKnown" @changed="emit('changed')" @done="close()" @open="(id) => (close(), emit('open', id))" />
        </template>
      </GbPopover>
      <GbPopover v-if="allFields.length && (sets || line.more.length)" :label="line.more.length ? `${line.more.length} more field${line.more.length === 1 ? '' : 's'} set: ${line.more.map(displayName).join(', ')}. Every field` : 'Every field, to read or set'" title="Fields" button-class="gb-hv is-quiet">
        <template #button>{{ line.more.length ? `+${line.more.length} more` : 'More fields' }}</template>
        <template #default="{ close }">
          <FieldPanel :id="thread.id" :names="allFields" :fields="fields" :labels="thread.labels" :refs="refs.out" :refs-known="refsKnown" @changed="emit('changed')" @done="close()" @open="(id) => (close(), emit('open', id))" />
        </template>
      </GbPopover>
      <GbPopover v-if="shownLabels.length || (listed && sets)" :label="shownLabels.length ? `Labels: ${shownLabels.join(', ')}${outside ? ', some outside the project’s list' : ''}` : 'Add a label'" title="Labels" :button-class="shownLabels.length ? 'gb-hv' : 'gb-hv is-quiet'">
        <template #button>
          <template v-if="shownLabels.length"><GbIcon :name="outside ? 'warn' : 'tag'" small :class="{ 'gb-hv-warn': outside }" /> {{ shownLabels[0] }}<template v-if="shownLabels.length > 1"> +{{ shownLabels.length - 1 }}</template></template>
          <template v-else>Label…</template>
        </template>
        <LabelPicker :labels="thread.labels" :busy="saving" @labels="(a, r) => emit('labels', a, r)" />
      </GbPopover>
    </fieldset>

    <div v-if="incoming.length" class="gb-hlinked">
      <details v-for="[field, list] in incoming" :key="field" :open="list.length <= 5">
        <summary>{{ inverseName(field) }} <span class="gb-pop-muted"><template v-if="list.some((r) => r.status === 'closed')">{{ list.filter((r) => r.status === 'closed').length }} of {{ list.length }} closed</template><template v-else>{{ list.length }}</template></span></summary>
        <ul :aria-label="inverseName(field)">
          <li v-for="r in list" :key="r.id"><button type="button" @click="emit('open', r.id!)"><GbIcon :name="r.status === 'closed' ? 'closed' : 'open'" small /><span class="gb-sr">{{ r.status === 'closed' ? 'Closed:' : 'Open:' }}</span> {{ r.title }}</button></li>
        </ul>
      </details>
    </div>
  </div>
</template>

<script setup lang="ts">
import GbAvatar from '@/components/GbAvatar.vue';
import { personByLogin } from '@/people';
import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue';
import { getLinked, type Thread } from '@/api';
import type { IssueRefs } from '@/api/cycletypes';
import { onLive } from '@/live';
import { displayName, fieldValues, formatValue, typeOf, type Fields } from '@/fields';
import { fieldLine, labelLine } from '@/headfields';
import { labelList, loadLabelList } from '@/labellist';
import { me, people, sets } from '@/me';
import FieldPanel from '@/components/FieldPanel.vue';
import LabelPicker from '@/components/LabelPicker.vue';
import GbIcon from '@/components/GbIcon.vue';
import GbPopover from '@/components/GbPopover.vue';
import StatusStepper from '@/components/StatusStepper.vue';
import ValueMark from '@/components/ValueMark.vue';

const props = defineProps<{
  thread: Thread;
  fields: Fields;
  names: string[]; // the board's fields, and the issue's own namespaces
  saving: boolean;
  titleId: string;
  page?: boolean; // the issue is the page, not a panel beside the board
  renaming: boolean;
  setStatus: (s: 'open' | 'closed') => Promise<boolean>;
}>();
const emit = defineEmits<{ changed: []; labels: [add: string[], remove: string[]]; open: [id: string] }>();

const status = computed(() => fieldValues(props.thread.labels, 'status')[0] ?? '');
const line = computed(() => fieldLine(props.names, props.thread.labels));
// the labels: [labels] list's picked, then those outside it, warned
const labelsNow = computed(() => labelLine(props.thread.labels, labelList.value?.list ?? []));
const shownLabels = computed(() => [...labelsNow.value.picked, ...labelsNow.value.outside]);
const outside = computed(() => labelsNow.value.outside.length > 0);
const listed = computed(() => !!labelList.value?.defined && labelList.value.list.length > 0);
onMounted(() => void loadLabelList());
// the top fields in their order: those set, and an unset person field as
// an empty face to fill, in its place
const slots = computed(() =>
  line.value.order.flatMap((name) => {
    const set = line.value.top.find((t) => t.name === name);
    if (set) return [set];
    return typeOf(name, props.fields) === 'person' ? [{ name, values: [] as string[] }] : [];
  }),
);
// every field but the status, the stepper's: what +N more lists
const allFields = computed(() => props.names.filter((n) => n !== 'status'));
const said = (name: string, values: string[]) => values.map((v) => (typeOf(name, props.fields) === 'person' ? nameOf(v) : formatValue(name, v, props.fields))).join(', ');
// a person field holds logins: their names, as the identities say them
const nameOf = (login: string) => personByLogin(people.value, login)?.name ?? login;
const avatarOf = (login: string) => personByLogin(people.value, login)?.avatar_url;
const myLogin = computed(() => me.value?.me?.login ?? '');

// a conflict with the GitHub Project the last check held on this field
// a field held by a GitHub Project conflict: the bridge's (M6)
const held = (_name: string) => false;
const statusFlag = computed(() => (held('status') ? 'held' : line.value.blockedBy.length ? 'blocked' : ''));

// the issues its issue fields name, and those naming it: read once for the
// head, and again when its labels change, for the blocker to open, each
// issue field's editor (out) and Linked issues (in). known: the last read
// is of these labels, so a value it has no issue for names none here; one
// failed or on its way leaves the last read, and known false.
// Nothing is asked of a board that has no issue field.
const none: IssueRefs = { out: {}, in: {} };
const read = ref<{ key: string; id: string; refs: IssueRefs }>();
const refsKey = computed(() => `${props.thread.id} ${props.thread.labels.join(' ')}`);
const refs = computed(() => (read.value?.id === props.thread.id ? read.value.refs : none));
const refsKnown = computed(() => read.value?.key === refsKey.value);
const links = computed(() => props.names.some((n) => typeOf(n, props.fields) === 'issue'));
async function readRefs() {
  if (!links.value) return;
  const [key, id] = [refsKey.value, props.thread.id];
  const got = await getLinked(id).catch(() => null); // failed: the last read stays
  if (got && key === refsKey.value) read.value = { key, id, refs: got }; // else a newer one is on its way
}
watch([refsKey, links], readRefs, { immediate: true });
// another issue changed: it may name this one now
let soon = 0;
const stopLive = onLive((e) => {
  if (!links.value || (e.kind !== 'issue' && e.kind !== 'resync') || e.id === props.thread.id) return;
  clearTimeout(soon);
  soon = window.setTimeout(readRefs, 300);
}, { own: true });
onBeforeUnmount(() => {
  clearTimeout(soon);
  stopLive();
});
const incoming = computed(() => Object.entries(refs.value.in).sort(([a], [b]) => a.localeCompare(b)));
// what this issue is to those that name it (domain/issues/linked.go)
const inverses: Record<string, string> = { parent: 'Sub-issues', 'blocked-by': 'Blocks', blocks: 'Blocked by', 'depends-on': 'Needed by', 'duplicate-of': 'Duplicates' };
const inverseName = (field: string) => inverses[field] ?? `Named in ${displayName(field)}`;
// what blocks it, to open: the issue named in blocked-by
const blocker = (v: string) => refs.value.out['blocked-by']?.find((r) => r.value === v);
function openBlocker(v: string) {
  const id = blocker(v)?.id;
  if (id) emit('open', id);
}
</script>
