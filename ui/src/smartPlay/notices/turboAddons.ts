// Copyright (C) 2017-2026 Smart code 203358507

// Turbo's required add-ons: the ones its features need, installed on their
// own when missing (with a notice; roadmap android.md step 14):
//  - Turbo Downloads, the engine's add-on that keeps downloaded shows
//    available offline;
//  - Cinemeta, the catalogs and episode lists;
//  - a torrent stream add-on, without which Turbo is plain Stremio (no quality
//    groups, smart play or downloads). Any one counts (Torrentio, Comet,
//    MediaFusion...): a stream add-on that isn't one of Stremio's own;
//    Torrentio is installed when there's none.

const CINEMETA = 'https://v3-cinemeta.strem.io/manifest.json';
const TORRENTIO = 'https://torrentio.strem.fun/manifest.json';

// Stream add-ons that come with Stremio or Turbo and serve no torrents.
const NOT_TORRENT = new Set(['org.stremio.watchhub', 'org.stremio.pubdomainmovies', 'org.stremio.local', 'turbo.downloads', 'com.linvo.stremiochannels']);

type Resource = string | { name: string };
type InstalledAddon = { transportUrl: string, manifest?: { id?: string, resources?: Resource[] } };

const turboAddon = (serverUrl: string) => `${serverUrl.replace(/\/+$/, '')}/turbo-addon/manifest.json`;

// The add-ons Turbo needs, by transport URL, for a streaming server at serverUrl.
const requiredAddons = (serverUrl: string): string[] => [turboAddon(serverUrl), CINEMETA, TORRENTIO];

const servesStreams = (addon: InstalledAddon) =>
    (addon.manifest?.resources ?? []).some((r) => (typeof r === 'string' ? r : r.name) === 'stream');

// The required add-ons not installed: Turbo Downloads and Cinemeta by URL,
// Torrentio only when no torrent stream add-on is installed.
const missingAddons = (installed: InstalledAddon[], serverUrl: string): string[] => {
    const have = new Set(installed.map((a) => a.transportUrl));
    const torrents = installed.some((a) => servesStreams(a) && !NOT_TORRENT.has(a.manifest?.id ?? ''));
    return [turboAddon(serverUrl), CINEMETA, ...(torrents ? [] : [TORRENTIO])].filter((url) => !have.has(url));
};

// Where the add-on list is kept, as it was before Turbo first changed it.
const BACKUP_KEY = 'turbo.addonsBackup';

// Keeps the add-on list once, before the first install (never overwritten).
const backUpAddons = (storage: Pick<Storage, 'getItem' | 'setItem'>, addons: { transportUrl: string }[], now: Date) => {
    if (storage.getItem(BACKUP_KEY) !== null) {
        return;
    }
    storage.setItem(BACKUP_KEY, JSON.stringify({ savedAt: now.toISOString(), addons }));
};

export { requiredAddons, missingAddons, backUpAddons, BACKUP_KEY, CINEMETA, TORRENTIO };
