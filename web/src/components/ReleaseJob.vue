<!-- The release job running, or the last one (surface/http/releases.go
     Job): its steps as the canvas's plan list, each as the server
     last reported it, and why it stopped, in the States board's forms. -->
<template>
  <section class="gb-job" aria-labelledby="job-h">
    <div class="gb-side-head">
      <h2 id="job-h" class="gb-section-title">{{ jobTitle(job) }}</h2>
      <span class="gb-note">{{ job.state === 'running' ? 'It goes on if you leave this page.' : when(job.ended_at ?? job.started_at, true) }}</span>
    </div>
    <ol v-if="job.steps.length" class="gb-plan" aria-live="polite">
      <li v-for="(s, i) in job.steps" :key="i" :class="stateClass[stepState(job, i)]">
        <span class="gb-plan-body">{{ stepLabel(s, names) }}<small v-if="s.detail">{{ errorParts(s.detail).reason }}</small></span>
      </li>
    </ol>
    <p v-else-if="job.state === 'running'" class="gb-note" role="status">Starting…</p>
    <template v-if="job.state === 'failed'">
      <!-- the page's own words and actions, when it knows more (a taken cut) -->
      <slot>
        <!-- older, taken: someone else got there first, nothing is wrong (States w2, w3) -->
        <div v-if="job.code === 'older' || job.code === 'taken'" class="epfl-alert epfl-alert-info gb-alert-row" role="status">
          <GbIcon :name="job.code === 'taken' ? 'tag' : 'info'" />
          <span><b>{{ job.error }}</b></span>
        </div>
        <div v-else class="epfl-alert epfl-alert-danger gb-alert-row" role="alert">
          <GbIcon name="error" />
          <span class="gb-job-why">
            <b>{{ failure.reason }}</b>
            <span v-if="failure.hint">{{ failure.hint }}</span>
          </span>
        </div>
        <!-- a tool's whole output (a build's log), folded, its lines kept -->
        <details v-if="failure.log" class="gb-job-log">
          <summary>The full output</summary>
          <pre>{{ failure.log }}</pre>
        </details>
      </slot>
      <p v-if="codeNote[job.code ?? '']" class="gb-note">{{ codeNote[job.code ?? ''] }}</p>
    </template>
  </section>
</template>

<script setup lang="ts">
import type { ReleaseJob } from '@/api';
import GbIcon from '@/components/GbIcon.vue';
import { computed } from 'vue';
import { errorParts, jobTitle, stepLabel, stepState } from '@/releases';
import { when } from '@/when';

// names: each config repo's target name (enack8s), for the steps that
// name the repo
const props = defineProps<{ job: ReleaseJob; names?: Record<string, string> }>();
const failure = computed(() => errorParts(props.job.error ?? ''));

const stateClass = { done: 'gb-plan-done', now: 'gb-plan-now', todo: '', failed: 'gb-plan-failed' };

// the States board's sentences, by the failed job's code
const codeNote: Record<string, string> = {
  older: 'An environment only moves forward. Going back is a rollback, and you have to ask for it.',
  taken: 'Nothing was written: the tag is pushed first, and origin refused the second one.',
  'not-adopted': "The overlays don't say which commit they run yet. Until they're adopted, git-board won't deploy there: it couldn't tell newer from older.",
};
</script>

<style scoped>
.gb-job { display: flex; flex-direction: column; gap: .75rem; margin-bottom: 1.5rem; }
.gb-job-why { display: grid; gap: .25rem; overflow-wrap: anywhere; }
.gb-job-log summary { cursor: pointer; font-size: .875rem; color: var(--fg-muted); }
.gb-job-log pre { margin: .5rem 0 0; padding: .75rem; max-height: 24rem; overflow: auto; border: 1px solid var(--border); font-size: .75rem; white-space: pre-wrap; overflow-wrap: anywhere; }
</style>
