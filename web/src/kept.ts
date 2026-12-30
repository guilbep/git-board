// Where the board is kept and what that datastore can do (GET
// /api/datastore), read once and shared by the pages that disable what it
// can't do (datastore.ts needsGit) and Settings' menu line. Settings ›
// Datastore writes its answers here.
import { ref } from 'vue';
import { getDatastore, message, type Datastore } from '@/api';

export const datastore = ref<Datastore | null>(null);
export const datastoreError = ref(''); // why it is not known

let asked: Promise<void> | null = null;

// loadDatastore asks once; a failed answer leaves it unknown, as on git, and
// the next one asks again
export function loadDatastore(): Promise<void> {
  asked ??= getDatastore().then(
    (d) => {
      datastore.value = d;
      datastoreError.value = '';
    },
    (e: unknown) => {
      datastoreError.value = message(e);
      asked = null;
    },
  );
  return asked;
}
