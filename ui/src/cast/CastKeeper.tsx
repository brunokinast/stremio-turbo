// Copyright (C) 2017-2026 Smart code 203358507

// Keeps a cast going after the player closes (the owner's pick: the TV keeps
// playing). Core's player model unloads with the player route, and with it
// watch progress; while the TV plays what the player left, this keeps the
// model loaded from the same stream and tells it the TV's time, so the
// library, Continue Watching and the resume point follow the TV. It lets go
// when the cast ends or the player opens again (which loads its own).

import { useCallback, useEffect, useRef } from 'react';
import { useCore } from 'stremio/core';
import { castKeepSnapshot, keepCast, useCastKeep } from './castKeep';
import { isLive, useCastSession } from './useCast';

const PROGRESS_EVERY_MS = 10000;

const CastKeeper = () => {
    const core = useCore();
    const { kept, playerOpen } = useCastKeep();
    const session = useCastSession();
    const live = kept !== null && isLive(session) && session.source === kept.source ? session : null;
    const keeping = !playerOpen && live !== null;
    const position = useRef({ time: 0, duration: 0, sent: 0 });

    const timeChanged = useCallback((time: number, duration: number) => core.transport.dispatch({
        action: 'Player',
        args: { action: 'TimeChanged', args: { time: Math.round(time * 1000), duration: Math.round(duration * 1000), device: 'cast' } },
    }, 'player'), [core]);

    useEffect(() => {
        if (!keeping || kept === null) return;
        core.transport.dispatch({ action: 'Load', args: { model: 'Player', args: kept.selected } }, 'player');
        return () => {
            // The player opened again: it has the model now.
            if (castKeepSnapshot().playerOpen) return;
            if (position.current.time > 0) timeChanged(position.current.time, position.current.duration);
            core.transport.dispatch({ action: 'Unload' }, 'player');
        };
    }, [keeping, kept, core, timeChanged]);

    useEffect(() => {
        if (!keeping || live === null || live.position <= 0) return;
        position.current.time = live.position;
        position.current.duration = live.duration;
        if (Date.now() - position.current.sent < PROGRESS_EVERY_MS) return;
        position.current.sent = Date.now();
        timeChanged(live.position, live.duration);
    }, [keeping, live, timeChanged]);

    // The cast ended away from the player: nothing to keep anymore.
    const over = live === null;
    useEffect(() => {
        if (kept !== null && !playerOpen && over) {
            position.current = { time: 0, duration: 0, sent: 0 };
            keepCast(null);
        }
    }, [kept, playerOpen, over]);

    return null;
};

export default CastKeeper;
