// The service worker (GB-66): the page and the last board without a
// network, read only. It asks nothing of its own: it keeps what the page
// asks. No clients.claim(), so a page opened before it ran stays as it is:
// offline works from the second open. Writes, the event stream and every
// other request it leaves alone.
const CACHE = 'git-board-v1';
// the reads the page needs to draw the board (src/api): exact paths
const KEPT = ['/api/board', '/api/config', '/api/fields', '/api/me', '/api/people', '/api/state'];

self.addEventListener('install', () => self.skipWaiting());

// put keeps a good answer under key. A 304 or an error never replaces one.
// A server that people log in to says no-store: nothing of its board is kept.
const put = (key, res) => {
  if (res.ok && !(res.headers.get('Cache-Control') || '').includes('no-store')) {
    const copy = res.clone();
    caches.open(CACHE).then((c) => c.put(key, copy));
  }
  return res;
};

// network first: the server's answer, else the kept one
const fresh = (req, key) => fetch(req).then((res) => put(key, res), () => caches.match(key).then((hit) => hit || Response.error()));

self.addEventListener('fetch', (e) => {
  const req = e.request;
  const url = new URL(req.url);
  if (req.method !== 'GET' || url.origin !== self.location.origin) return;
  // the page: hash routes, so one page and one key. Another page opened
  // (an export, a file) is not the app's: left alone.
  if (req.mode === 'navigate') return url.pathname === '/' ? e.respondWith(fresh(req, '/')) : undefined;
  // named by their content: never stale.
  // ponytail: an old build's files stay kept. Delete the ones the page no longer names if the cache grows.
  if (url.pathname.startsWith('/assets/')) return e.respondWith(caches.match(req).then((hit) => hit || fetch(req).then((res) => put(req, res))));
  if (KEPT.includes(url.pathname) || url.pathname === '/theme.js' || url.pathname.startsWith('/icons/')) e.respondWith(fresh(req, req));
});
