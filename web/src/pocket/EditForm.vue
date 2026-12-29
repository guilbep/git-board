<!-- An issue's title, labels and people. It sends what you changed, not the
     whole: what another person changed meanwhile stays. -->
<template>
  <form class="pk-form pk-box" aria-label="Change this issue" @submit.prevent="save">
    <div class="gb-field">
      <label for="pk-edit-title">Title</label>
      <input id="pk-edit-title" v-model="title" type="text" autocomplete="off" />
    </div>
    <fieldset v-for="g in groups" :key="g.name" class="pk-set">
      <legend>{{ g.name }}</legend>
      <div class="pk-chips"><button v-for="l in g.labels" :key="l.name" type="button" class="gb-chip" :aria-pressed="labels.has(l.name)" @click="flip(labels, l.name)">{{ l.say }}</button></div>
    </fieldset>
    <fieldset v-if="people.length" class="pk-set">
      <legend>For</legend>
      <div class="pk-chips"><button v-for="p in people" :key="p" type="button" class="gb-chip" :aria-pressed="given.has(p)" @click="flip(given, p)">{{ isMe(issue.repo, p) ? `${p} (you)` : p }}</button></div>
    </fieldset>
    <p v-if="asked && !choices" class="gb-dim">The labels and people of this repository are not on this phone. They come once you are online.</p>
    <div class="pk-acts">
      <button type="submit" class="gb-btn" data-tone="main" :disabled="!title.trim()">Save</button>
      <button type="button" class="gb-btn" @click="emit('done')">Cancel</button>
    </div>
  </form>
</template>

<script setup lang="ts">
import { computed, onMounted, reactive, ref } from 'vue';
import { choicesOf, isMe, put } from './state.ts';
import type { Choices, Issue } from './types.ts';

const props = defineProps<{ issue: Issue }>();
const emit = defineEmits<{ done: [] }>();
// as it was when you began: a reading meanwhile does not turn into your change
const was = { title: props.issue.title, labels: props.issue.labels.map((l) => l.name), people: [...props.issue.assignees] };
const title = ref(was.title);
const labels = reactive(new Set(was.labels));
const given = reactive(new Set(was.people));
const choices = ref<Choices>();
const asked = ref(false);
onMounted(async () => {
  choices.value = await choicesOf(props.issue.repo);
  asked.value = true;
});
const flip = (s: Set<string>, v: string) => void (s.delete(v) || s.add(v));

const every = computed(() => [...new Map([...props.issue.labels, ...(choices.value?.labels ?? [])].map((l) => [l.name, l])).values()]);
// git-board writes a field as a label, prio:p1: each field is a group
const groups = computed(() => {
  const by = new Map<string, { name: string; say: string }[]>();
  for (const l of every.value) {
    const [, field, value] = /^([\w-]+):(\S.*)$/.exec(l.name) ?? [];
    const g = field ?? 'Labels';
    by.set(g, [...(by.get(g) ?? []), { name: l.name, say: value ?? l.name }]);
  }
  return [...by].map(([name, list]) => ({ name, labels: list.sort((a, b) => a.say.localeCompare(b.say)) })).sort((a, b) => Number(a.name === 'Labels') - Number(b.name === 'Labels') || a.name.localeCompare(b.name));
});
const people = computed(() => [...new Set([...was.people, ...(choices.value?.people ?? [])])].sort((a, b) => Number(isMe(props.issue.repo, b)) - Number(isMe(props.issue.repo, a)) || a.localeCompare(b)));

async function save() {
  const to = title.value.trim();
  const l = { add: every.value.filter((x) => labels.has(x.name) && !was.labels.includes(x.name)).map((x) => ({ ...x })), drop: was.labels.filter((x) => !labels.has(x)) };
  const p = { add: [...given].filter((x) => !was.people.includes(x)), drop: was.people.filter((x) => !given.has(x)) };
  const changed = { title: to !== was.title && to ? { to, was: was.title } : undefined, labels: l.add.length + l.drop.length ? l : undefined, people: p.add.length + p.drop.length ? p : undefined };
  if (changed.title || changed.labels || changed.people) await put({ kind: 'edit', repo: props.issue.repo, number: props.issue.number, ...changed });
  emit('done');
}
</script>
