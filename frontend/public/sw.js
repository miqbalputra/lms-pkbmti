const CACHE_NAME = 'pkbmti-lms-v7';
const APP_SHELL = [
  '/',
  '/index.html',
  '/manifest.json?v=5',
  '/pkbmti-lms-icon.svg',
  '/pkbmti-lms-book-192.png',
  '/pkbmti-lms-book-512.png',
  '/pkbmti-lms-book-maskable.png',
];

self.addEventListener('install', (e) => {
  e.waitUntil(caches.open(CACHE_NAME).then((c) => c.addAll(APP_SHELL)));
  self.skipWaiting();
});

self.addEventListener('activate', (e) => {
  e.waitUntil(
    caches.keys().then((ks) =>
      Promise.all(ks.filter((k) => k.startsWith('pkbmti-lms-') && k !== CACHE_NAME).map((k) => caches.delete(k)))
    )
  );
  self.clients.claim();
});

self.addEventListener('fetch', (e) => {
  const { request } = e;
  if (request.method !== 'GET') return;

  const url = new URL(request.url);
  // Do not retain mutable third-party scripts or old external font responses.
  if (url.origin !== self.location.origin) return;

  if (url.pathname.startsWith('/api/')) {
    e.respondWith(fetch(request));
    return;
  }

  // Every app route needs fresh HTML to pick up new asset hashes after a release.
  const isShell = url.pathname === '/' || url.pathname === '/index.html';
  if (request.mode === 'navigate' || isShell) {
    const network = fetch(request, { cache: 'no-cache' });
    if (isShell) {
      e.waitUntil(network.then(async (response) => {
        if (!response.ok) return;
        const shell = response.clone();
        const cache = await caches.open(CACHE_NAME);
        await cache.put('/', shell);
      }).catch(() => {}));
    }
    e.respondWith(
      network.catch(async () => {
        const cache = await caches.open(CACHE_NAME);
        return (await cache.match('/')) || Response.error();
      })
    );
    return;
  }

  // Static assets (icons, fonts, etc): stale-while-revalidate
  e.respondWith(
    caches.match(request).then((cached) => {
      const fetched = fetch(request)
        .then((r) => {
          if (r.ok) {
            const clone = r.clone();
            caches.open(CACHE_NAME).then((c) => c.put(request, clone));
          }
          return r;
        })
        .catch(() => cached);
      return cached || fetched;
    })
  );
});
