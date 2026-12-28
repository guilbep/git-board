<!-- A comment, or an issue's description: who and when, its earlier versions,
     editing in place (refused if someone changed it meanwhile), and per
     forge whether it's there yet. -->
<template>
  <article class="gb-comment" :class="{ 'gb-comment-mine': mine }" :aria-labelledby="`c-${uid}`">
    <header :id="`c-${uid}`" class="gb-comment-head">
      <GbAvatar :name="event.author.name" :src="event.author.avatar_url" small :dark="mine" />
      <b>{{ event.author.name }}</b>
      <span v-if="role" class="gb-role">{{ role }}</span>
      <span v-if="agent" class="gb-time" data-testid="by-agent">by the {{ agentName(agent) }}</span>
      <span v-if="v" class="gb-time">wrote the description, <b class="gb-ver">v{{ v }}</b> · {{ on(event.at, true) }}</span>
      <span v-else class="gb-time">{{ verb }} {{ on(event.at, true) }}<template v-if="anchor"> · on <button type="button" class="gb-anchor" @click="emit('anchor')">{{ anchor }}</button></template></span>
      <span v-if="step" class="gb-time">· step {{ step }}</span>
      <SealMark :event="event" />
      <span v-if="review?.state" class="gb-mono gb-time">at {{ review.commit?.slice(0, 7) }}</span>
      <details v-if="event.edited && event.history" class="gb-hist">
        <summary>edited<GbIcon name="down" small /></summary>
        <div class="gb-hist-pop">
          <ol>
            <li v-for="(v, i) in versions" :key="i">
              <a href="#" :aria-current="i === shown" @click.prevent="shown = i">
                {{ when(v.at, true) }}{{ i === 0 ? ' · latest' : i === versions.length - 1 ? ' · original' : '' }}
              </a>
            </li>
          </ol>
          <p v-if="shown > 0" class="gb-hist-old"><b>{{ versions[shown]!.author.name }}, {{ when(versions[shown]!.at, true) }}</b><br />{{ versions[shown]!.body }}</p>
        </div>
      </details>
      <span class="gb-grow" />
      <!-- where it is: a review comment stays local (on the pull request
           only), the rest per forge -->
      <template v-if="forges?.length">
        <span v-if="review" class="gb-fstate gb-fstate-local">stays local</span>
        <template v-else>
          <span v-for="f in forges" :key="f.url" class="gb-fstate" :class="{ 'gb-fstate-local': event.pending?.includes(f.name) || event.edit_pending?.includes(f.name) }">
            <template v-if="event.pending?.includes(f.name)"><GbIcon name="clock" small /> not on {{ f.name }} yet, next sync</template>
            <template v-else-if="event.edit_pending?.includes(f.name)"><GbIcon name="clock" small /> latest edit not on {{ f.name }} yet, next sync</template>
            <template v-else><a :href="safeHref(f.url)" target="_blank" rel="noopener noreferrer">on {{ f.name }}{{ f.number ? ` #${f.number}` : '' }}</a><GbIcon name="check" small /></template>
          </span>
        </template>
      </template>
      <slot name="head" />
      <button v-if="!editing && v && (mine || sets)" type="button" class="gb-btn gb-btn-sm" :aria-label="`Edit ${mine ? 'your' : event.author.name + '’s'} description: publishes v${v + 1}`" @click="startEdit">Edit · publishes v{{ v + 1 }}</button>
      <button v-else-if="!editing && !v && editable(event) && (mine || sets)" type="button" class="gb-icon-btn" :aria-label="`Edit ${mine ? 'your' : event.author.name + '’s'} ${event.kind === 'created' ? 'description' : 'comment'}`" @click="startEdit">
        <GbIcon name="edit" />
      </button>
    </header>

    <div v-if="editing">
      <MarkdownEditor v-model="draft" v-model:uploading="uploading" :forges="forges" label="Edit the text" :disabled="busy" @submit="saveEdit" />
      <p v-if="hint" class="gb-hint" data-testid="criteria-hint">{{ hint }}</p>
      <div v-if="changed" class="gb-alert gb-alert-warning gb-alert-row" role="alert">
        <GbIcon name="warn" small />
        <span><b>Someone changed this text meanwhile.</b> Saving yours replaces it; theirs stays in the edit history.</span>
      </div>
      <p v-else-if="error" class="gb-save-error" role="alert"><GbIcon name="error" small /> <b>{{ removing ? 'Not deleted.' : 'Not saved.' }}</b> {{ error }}</p>
      <!-- asked first, here: the text goes, and a leaked secret stays in history -->
      <div v-if="removing" class="gb-composer-foot">
        <span class="gb-hint"><b>Delete this comment?</b> {{ forges?.length ? 'A copy on a forge stays there. ' : '' }}Its text stays in the board’s history.</span>
        <button type="button" class="gb-btn gb-btn-sm" :disabled="busy" @click="removing = false">Keep it</button>
        <button type="button" class="gb-btn gb-btn-primary gb-btn-sm" :disabled="busy" @click="removeIt">Delete</button>
      </div>
      <div v-else class="gb-composer-foot">
        <button v-if="remove && event.kind === 'comment'" type="button" class="gb-btn gb-btn-sm" :disabled="busy" @click="removing = true">Delete</button>
        <span class="gb-hint">{{ busy ? 'Saving…' : 'Saved in git-board, on the forges at the next sync.' }}</span>
        <button type="button" class="gb-btn gb-btn-sm" :disabled="busy" @click="editing = false">Cancel</button>
        <button v-if="changed" type="button" class="gb-btn gb-btn-sm" :disabled="busy || uploading" @click="saveEdit(true)">Save mine anyway</button>
        <button v-else type="button" class="gb-btn gb-btn-primary gb-btn-sm" :disabled="busy || uploading || draft === event.body" @click="saveEdit()">Save</button>
      </div>
    </div>
    <template v-else>
      <div v-if="review?.path" class="gb-comment-anchor">
        <button type="button" class="gb-comment-line gb-mono" :aria-label="`Show ${review.path} at line ${review.line} in the diff`" @click="emit('line', review.path, review.line ?? 0, review.side ?? 'new')">{{ review.path }}:{{ review.line }}</button>
        <span v-if="review.outdated" class="gb-tag">outdated</span>
        <span v-if="review.resolved" class="gb-tag">resolved</span>
        <pre v-if="review.text" class="gb-mono gb-comment-quote">{{ review.text }}</pre>
      </div>
      <p v-if="!event.html && !review" class="gb-comment-body gb-hint">No description.</p>
      <slot v-else-if="event.html"><MarkdownBody class="gb-comment-body" :html="event.html" :forges="forges" @ref="(n, e) => emit('ref', n, e)" /></slot>
    </template>

  </article>
</template>

<script setup lang="ts">
import { sets } from '@/me';
import { safeHref } from '@/links';
import GbAvatar from '@/components/GbAvatar.vue';
import { computed, ref, useId } from 'vue';
import { ApiError, type Forge, type IssueEvent } from '@/api';
import type { StageStep } from '@/api/cycletypes';
import { on, when } from '@/me';
import GbIcon from '@/components/GbIcon.vue';
import SealMark from '@/components/SealMark.vue';
import MarkdownBody from '@/components/MarkdownBody.vue';
import MarkdownEditor from '@/components/MarkdownEditor.vue';
import { editable, verbOf } from '@/review';
import { agentName, agentOf } from '@/cycleact';
import { stepOf } from '@/flow';
import { version } from '@/sections';

const props = defineProps<{
  event: IssueEvent;
  forges?: Forge[] | null | undefined;
  mine: boolean;
  // saves an edit; base is the text it started from (409 "changed" if not current)
  save: (id: string, body: string, base: string) => Promise<unknown>;
  remove?: ((id: string) => Promise<unknown>) | undefined; // deletes a comment
  role?: string | undefined; // the author's project role: "po"
  anchor?: string | undefined; // a body thread root's anchor: "§3 › 3"
  list?: StageStep[] | undefined; // the project's steps, for the chip's number
  plain?: boolean; // the classic page: no description versions, no step chip
  hint?: string | undefined; // a line beside the editor: where the cycle reads the criteria
}>();
const emit = defineEmits<{ ref: [n: string, event: MouseEvent]; line: [path: string, line: number, side: 'old' | 'new']; anchor: [] }>();

const uid = useId();
const editing = ref(false);
const draft = ref('');
const base = ref('');
const busy = ref(false);
const uploading = ref(false); // a file uploads in the editor: sending waits for it (MarkdownEditor)
const error = ref('');
const changed = ref(false);
const shown = ref(0);
const removing = ref(false); // asked whether to delete it

// a line comment, a reply to one, or a review: on the pull request, not
// the issue
const review = computed(() => props.event.review);
// the agent that wrote it for the person, when it says so
const agent = computed(() => agentOf(props.event.meta));
// the step the comment was written in, as its segment's divider numbers
// it; an id the list lacks, as written
const step = computed(() => {
  if (props.plain) return undefined;
  const id = stepOf(props.event);
  const n = (props.list?.findIndex((s) => s.id === id) ?? -1) + 1;
  return n ? String(n).padStart(2, '0') : id || undefined;
});
const verb = computed(() => verbOf(props.event));
// the description's version, 0 for a comment
const v = computed(() => (props.event.kind === 'created' && !props.plain ? version(props.event) : 0));

// newest first, as the menu lists them
const versions = computed(() => [...(props.event.history ?? [])].reverse());

function startEdit() {
  draft.value = props.event.body ?? '';
  base.value = props.event.body ?? '';
  error.value = '';
  changed.value = false;
  removing.value = false;
  editing.value = true;
}

async function removeIt() {
  busy.value = true;
  error.value = '';
  try {
    await props.remove?.(props.event.id);
  } catch (e) {
    error.value = e instanceof Error ? e.message : String(e);
  } finally {
    busy.value = false;
  }
}

async function saveEdit(anyway = false) {
  if (uploading.value) return;
  busy.value = true;
  error.value = '';
  try {
    // "anyway": against what the comment holds now
    await props.save(props.event.id, draft.value, anyway ? '' : base.value);
    editing.value = false;
  } catch (e) {
    if (e instanceof ApiError && e.code === 'changed') changed.value = true;
    else error.value = e instanceof Error ? e.message : String(e);
  } finally {
    busy.value = false;
  }
}
</script>

<style scoped>
.gb-save-error { display: flex; gap: .375rem; align-items: center; margin: 0; padding: .5rem 1rem; background: var(--warm-bg); font-size: .875rem; color: var(--warm); font-weight: 600; }
.gb-ver { color: var(--ink); }
.gb-alert-row { margin: 0; border-radius: 0; }
.gb-comment-anchor { display: flex; flex-wrap: wrap; align-items: center; gap: .375rem; padding: .5rem 1rem 0; }
.gb-comment-line { padding: 0; border: 0; background: none; color: var(--cool); font-weight: 700; text-decoration: underline; cursor: pointer; }
.gb-comment-quote { flex-basis: 100%; margin: 0; padding: .25rem .5rem; background: var(--panel); white-space: pre-wrap; overflow-wrap: anywhere; }
</style>
