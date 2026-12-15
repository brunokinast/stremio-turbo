// Copyright (C) 2017-2026 Smart code 203358507

// What the player does when its cast ends, by how it ended and where the
// player is: shown, or parked (hidden while the user is on another screen,
// parking.ts). A parked player never moves the user, shows its picture or
// plays here: it follows the next episode on the TV, or closes and says
// why (docs/roadmap/review-2026-12, part 4).

import type { CastStatus } from 'stremio/engine';
import { castErrorKey } from './castHelp';

type CastEndInput = {
    // how the session ended ('stopped' too when it's gone from the state)
    status: CastStatus,
    // the session's reason when it failed (CAST_ERROR_* code)
    error: string | null,
    // the TV's name, for the parked toasts
    name: string,
    parked: boolean,
    // Stop or "Play on this phone" was pressed here
    resumeHere: boolean,
    bingeWatching: boolean,
    // the next video can open straight in the player (its stream is known)
    nextPlayer: boolean,
};

type Toast = { key: string, params?: Record<string, string>, error?: boolean };

type CastEndAction =
    // the video goes on here, playing
    | { kind: 'resume' }
    // shown: the player's own end (core's ended, Next or back); the next video follows on the TV with binge watching
    | { kind: 'ended', follow: boolean }
    // parked: the next video plays on the TV, the player stays parked with it
    | { kind: 'next-on-tv' }
    // shown: stays here, paused at the TV's position
    | { kind: 'stay', toast: Toast | null }
    // parked: the player closes (core unloads it)
    | { kind: 'close', toast: Toast | null };

const castEndAction = (end: CastEndInput): CastEndAction => {
    const { status, parked, name } = end;
    if (end.resumeHere) {
        // Stop from the mini bar closes the hidden player: nothing plays here.
        return parked ? { kind: 'close', toast: null } : { kind: 'resume' };
    }
    if (status === 'ended') {
        if (!parked) return { kind: 'ended', follow: end.bingeWatching };
        return end.bingeWatching && end.nextPlayer ? { kind: 'next-on-tv' } : { kind: 'close', toast: { key: 'CAST_ENDED_PARKED', params: { name } } };
    }
    if (status === 'failed' || status === 'taken') {
        // Shown, the controller says why; parked, the toast does.
        if (!parked) return { kind: 'stay', toast: null };
        return {
            kind: 'close',
            toast: status === 'taken' ?
                { key: 'CAST_TAKEN_PARKED', params: { name } }
                :
                { key: castErrorKey(end.error ?? 'failed'), error: true },
        };
    }
    // stopped (by another of our screens), stopped_on_tv (the TV's remote)
    return parked ?
        { kind: 'close', toast: { key: 'CAST_STOPPED_PARKED', params: { name } } }
        :
        { kind: 'stay', toast: { key: 'CAST_STOPPED' } };
};

export { castEndAction };
export type { CastEndInput, CastEndAction };
