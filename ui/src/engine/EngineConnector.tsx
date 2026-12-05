// Copyright (C) 2017-2026 Smart code 203358507

// Points the engine store at the streaming server core has selected, read
// without suspending (useStreamingServer suspends on its first read, which
// above the routes re-suspended the tree in a loop). Mounted once in App.

import { useEffect } from 'react';
import { useCore } from 'stremio/core';
import { setBaseUrl } from './store';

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
    return null;
};

export default EngineConnector;
