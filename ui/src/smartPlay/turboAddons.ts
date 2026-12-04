// Copyright (C) 2017-2026 Smart code 203358507

// Turbo's required add-ons: the ones its features need, installed on their
// own when missing (with a notice). Today only Turbo Downloads, the engine's
// add-on that keeps downloaded shows available offline.

// The add-ons Turbo needs, by transport URL, for a streaming server at serverUrl.
const requiredAddons = (serverUrl: string): string[] => {
    const base = serverUrl.replace(/\/+$/, '');
    return [`${base}/turbo-addon/manifest.json`];
};

// The required add-ons not in the installed list.
const missingAddons = (installed: string[], serverUrl: string): string[] => {
    const have = new Set(installed);
    return requiredAddons(serverUrl).filter((url) => !have.has(url));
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

export { requiredAddons, missingAddons, backUpAddons, BACKUP_KEY };
