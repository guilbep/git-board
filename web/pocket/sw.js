// Pocket's files, kept on the phone at the first visit: the page opens with
// no network. FILES and VERSION come from the build (vite.pocket.config.ts).
// A new version is fetched whole beside the old one, and shows at the next
// opening. GitHub's answers are not its business: the page keeps those.
const CACHE = 'git-board-pocket-VERSION';
const FILES = [];

self.addEventListener('install', (e) => e.waitUntil(caches.open(CACHE).then((c) => c.addAll(FILES.map((f) => new Request(f, { cache: 'reload' })))).then(() => self.skipWaiting())));
self.addEventListener('activate', (e) =>
  e.waitUntil(caches.keys().then((ks) => Promise.all(ks.filter((k) => k.startsWith('git-board-pocket-') && k !== CACHE).map((k) => caches.delete(k)))).then(() => self.clients.claim())),
);
// a notification (src/pocket/server/push.ts). A phone wants one shown for each
// message, whatever came
self.addEventListener('push', (e) => {
  let n = {};
  try {
    n = e.data.json();
  } catch {}
  e.waitUntil(self.registration.showNotification(n.title || 'Something waits for you', { body: n.body || '', tag: n.tag || 'pocket', renotify: true, icon: './icons/icon-192x192.png', data: String(n.url || '#/') }));
});
self.addEventListener('notificationclick', (e) => {
  e.notification.close();
  const to = new URL(e.notification.data.startsWith('#/') ? e.notification.data : '#/', self.registration.scope).href; // this page, nowhere else
  e.waitUntil(self.clients.matchAll({ type: 'window', includeUncontrolled: true }).then(async (open) => {
    const c = open[0];
    if (!c) return self.clients.openWindow(to);
    c.postMessage({ go: to });
    return c.focus();
  }));
});
// GitHub's pictures of people: kept once seen, last month's when there is no network
async function face(request) {
  const c = await caches.open('pocket-faces');
  const had = await c.match(request);
  if (had) return had;
  try {
    const r = await fetch(request);
    if (r.ok) {
      await c.put(request, r.clone());
      const all = await c.keys();
      if (all.length > 300) await Promise.all(all.slice(0, 100).map((k) => c.delete(k)));
    }
    return r;
  } catch (e) {
    const old = await c.match(request, { ignoreSearch: true });
    if (old) return old;
    throw e;
  }
}
self.addEventListener('fetch', (e) => {
  const url = new URL(e.request.url);
  if (url.origin === 'https://avatars.githubusercontent.com') return e.respondWith(face(e.request));
  if (e.request.method !== 'GET' || url.origin !== self.location.origin) return;
  const key = e.request.mode === 'navigate' ? './' : e.request;
  e.respondWith(caches.open(CACHE).then((c) => c.match(key, { ignoreSearch: true })).then((hit) => hit || fetch(e.request)));
});
