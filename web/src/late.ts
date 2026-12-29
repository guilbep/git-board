// A part of a page that its first paint does not show, such as an issue's
// panel. Its code comes once there is something to open it from, and takes
// nothing from what comes before. Until it is here its ref is null. One that
// does not come is asked for again.
import { onBeforeUnmount, onMounted, shallowRef, watch, type ShallowRef } from 'vue';

const TRIES = 5;
const AGAIN = 2000; // ms
const LATEST = 2000; // ms after the page is there, whatever shows

export interface Late<T> {
  part: Readonly<ShallowRef<T | null>>;
  here: Promise<void>; // it is, or it did not come at the first try
}

// what came, by the name given: each page has its own header and its own ?, and
// the next one has the part from its first render
const came = new Map<string, unknown>();

export function late<T>(load: () => Promise<{ default: T }>, shows: () => boolean, name = ''): Late<T> {
  const part = shallowRef<T | null>((came.get(name) as T | undefined) ?? null);
  let done = () => {};
  const here = new Promise<void>((r) => (done = r));
  let timer = 0;
  let asked = false;
  let gone = false;
  const get = (left: number) =>
    void load()
      .then(
        (m) => {
          part.value = m.default;
          if (name) came.set(name, m.default);
        },
        () => {
          if (left > 1 && !gone) timer = window.setTimeout(() => get(left - 1), AGAIN);
        },
      )
      .finally(done);
  const start = () => {
    if (asked || gone || part.value) return done();
    asked = true;
    clearTimeout(timer);
    get(TRIES);
  };
  onMounted(() => {
    timer = window.setTimeout(start, LATEST);
    // on a computer, as soon as there is nothing else to do: a person may press
    // Ctrl K at once. A phone's first load has better use for its network
    if (window.matchMedia('(min-width: 48rem)').matches && 'requestIdleCallback' in window) requestIdleCallback(start);
    // the frame after the one that shows it
    watch(shows, (now) => now && requestAnimationFrame(() => setTimeout(start)), { immediate: true, flush: 'post' });
  });
  onBeforeUnmount(() => {
    gone = true;
    clearTimeout(timer);
    done();
  });
  return { part, here };
}
