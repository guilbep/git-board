// The phone's copy, in IndexedDB. Everything but the logins and what waits to
// be sent is a copy of GitHub: lost, it is read again.
const STORES = ['kv', 'repos', 'issues', 'talks', 'waiting'] as const;
export type Store = (typeof STORES)[number];

let opened: Promise<IDBDatabase> | undefined;
function open(): Promise<IDBDatabase> {
  opened ??= new Promise((ok, no) => {
    const r = indexedDB.open('git-board-pocket', 1);
    r.onupgradeneeded = () => STORES.forEach((s) => r.result.createObjectStore(s));
    r.onsuccess = () => ok(r.result);
    r.onerror = () => no(r.error);
  });
  opened.catch(() => (opened = undefined));
  return opened;
}

export type Change = { store: Store; key: string; value?: unknown }; // no value: deleted

// write does every change, or none: resolved once it is on the disk
export async function write(changes: Change[]): Promise<void> {
  if (!changes.length) return;
  const db = await open();
  await new Promise<void>((ok, no) => {
    const t = db.transaction([...new Set(changes.map((c) => c.store))], 'readwrite');
    for (const c of changes) {
      if (c.value === undefined) t.objectStore(c.store).delete(c.key);
      else t.objectStore(c.store).put(c.value, c.key);
    }
    t.oncomplete = () => ok();
    t.onerror = t.onabort = () => no(t.error);
  });
}

async function ask<T>(store: Store, f: (s: IDBObjectStore) => IDBRequest<T>): Promise<T> {
  const db = await open();
  return new Promise((ok, no) => {
    const r = f(db.transaction(store).objectStore(store));
    r.onsuccess = () => ok(r.result);
    r.onerror = () => no(r.error);
  });
}
export const all = <T>(store: Store) => ask<T[]>(store, (s) => s.getAll());
export const one = <T>(store: Store, key: string) => ask<T | undefined>(store, (s) => s.get(key));

export async function clear(): Promise<void> {
  const db = await open();
  await new Promise<void>((ok, no) => {
    const t = db.transaction([...STORES], 'readwrite');
    STORES.forEach((s) => t.objectStore(s).clear());
    t.oncomplete = () => ok();
    t.onerror = t.onabort = () => no(t.error);
  });
}
