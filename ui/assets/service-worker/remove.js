// Copyright (C) 2017-2026 Smart code 203358507

// Served as service-worker.js by builds without offline caching (the one
// installed with the app: scripts/Build.psm1). An earlier build's worker keeps
// serving that build's files after an update, and the new page that would
// unregister it never loads; its update check fetches this file instead,
// which takes over, drops the caches, unregisters itself and reloads the pages,
// so they load the installed build.
self.addEventListener('install', () => self.skipWaiting());
self.addEventListener('activate', (event) => {
    event.waitUntil((async () => {
        const keys = await caches.keys();
        await Promise.all(keys.map((key) => caches.delete(key)));
        await self.registration.unregister();
        const pages = await self.clients.matchAll({ type: 'window' });
        pages.forEach((page) => page.navigate(page.url));
    })());
});
