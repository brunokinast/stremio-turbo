// Copyright (C) 2017-2026 Smart code 203358507

// Points the engine store at the streaming server core has selected, read
// without suspending (useStreamingServer suspends on its first read, which
// above the routes re-suspended the tree in a loop), and keeps the engine's
// list of add-ons in step with the profile's (the engine asks them for
// streams in background modes). Mounted once in App.

import { useEffect } from 'react';
import { useCore } from 'stremio/core';
import { getSnapshot, setBaseUrl, subscribe } from './store';
import { putAddons } from './client';
import type { Addon } from './generated';

type CoreAddon = { transportUrl: string, manifest: { name: string, types?: string[], idPrefixes?: string[] | null, resources?: (string | { name: string, types?: string[], idPrefixes?: string[] | null })[] } };

// The add-ons that serve streams, in the engine's shape.
const streamAddons = (addons: CoreAddon[]): Addon[] => addons
    .map(({ transportUrl, manifest }) => ({
        transportUrl,
        manifest: {
            name: manifest.name,
            types: manifest.types,
            idPrefixes: manifest.idPrefixes ?? undefined,
            resources: (manifest.resources ?? []).map((r) => typeof r === 'string' ? { name: r } : { name: r.name, types: r.types, idPrefixes: r.idPrefixes ?? undefined }),
        },
    }))
    .filter(({ manifest }) => manifest.resources.some((r) => r.name === 'stream'));

const EngineConnector = () => {
    const core = useCore();
    useEffect(() => {
        let active = true;
        const read = () => {
            core.transport.getState('streaming_server').then((state) => {
                const selected = (state as { selected?: { transportUrl?: string } | null }).selected;
                if (active) {
                    setBaseUrl(typeof selected?.transportUrl === 'string' ? selected.transportUrl : null);
                }
            }).catch(() => undefined);
        };
        const onState = (models: string[]) => {
            if (models.includes('streaming_server')) {
                read();
            }
        };
        read();
        core.on('state', onState);
        return () => {
            active = false;
            core.off('state', onState);
        };
    }, [core]);

    useEffect(() => {
        let active = true;
        let sent: string | null = null;
        let addons: Addon[] | null = null;
        const send = () => {
            const { baseUrl } = getSnapshot();
            const key = baseUrl === null || addons === null ? null : `${baseUrl} ${JSON.stringify(addons)}`;
            if (key !== null && key !== sent) {
                sent = key;
                putAddons(addons!, baseUrl).catch(() => {
                    sent = null;
                });
            }
        };
        const read = () => {
            core.transport.getState('ctx').then((ctx) => {
                const list = (ctx as { profile?: { addons?: CoreAddon[] } }).profile?.addons;
                if (active && Array.isArray(list)) {
                    addons = streamAddons(list);
                    send();
                }
            }).catch(() => undefined);
        };
        const onState = (models: string[]) => {
            if (models.includes('ctx')) {
                read();
            }
        };
        read();
        core.on('state', onState);
        // A new engine (or one restarted: a new bootId) gets the list again.
        let bootId = getSnapshot().bootId;
        const unsubscribe = subscribe(() => {
            const snapshot = getSnapshot();
            if (snapshot.bootId !== bootId) {
                bootId = snapshot.bootId;
                sent = null;
            }
            send();
        });
        return () => {
            active = false;
            core.off('state', onState);
            unsubscribe();
        };
    }, [core]);
    return null;
};

export default EngineConnector;
