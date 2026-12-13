// Copyright (C) 2017-2026 Smart code 203358507

// What the player leaves behind when it closes while a TV plays (the owner's
// pick: the TV keeps playing). The player route records the cast here as it
// unmounts; CastKeeper keeps core's player model loaded from it, so watch
// progress keeps following the TV, and CastMiniBar shows it on every screen.

import { useSyncExternalStore } from 'react';

type PlayerSelected = {
    stream: object,
    streamRequest: object | null,
    metaRequest: object | null,
    subtitlesPath: object | null,
};

type KeptCast = {
    // the cast's source (the engine session's source)
    source: string,
    // the player route, to open it again
    href: string,
    // core's player model Load args (player.selected)
    selected: PlayerSelected,
    title: string,
    poster: string | null,
};

// follow: the TV the next video goes to, and the source it follows from
type Snapshot = { kept: KeptCast | null, playerOpen: boolean, follow: { deviceId: string, from: string } | null };

let snapshot: Snapshot = { kept: null, playerOpen: false, follow: null };
const listeners = new Set<() => void>();
const set = (next: Partial<Snapshot>) => {
    snapshot = { ...snapshot, ...next };
    listeners.forEach((l) => l());
};
const subscribe = (l: () => void) => {
    listeners.add(l);
    return () => {
        listeners.delete(l);
    };
};
const getSnapshot = () => snapshot;

const keepCast = (kept: KeptCast | null) => set({ kept });
const setPlayerOpen = (playerOpen: boolean) => set({ playerOpen });
// The next video goes to this TV (Next episode while casting); the player
// takes it once the new stream is loaded.
const followCast = (deviceId: string, from: string) => set({ follow: { deviceId, from } });
// The TV to play on, once the player has a stream other than the one it followed from.
const takeFollow = (source: string): string | null => {
    const follow = snapshot.follow;
    if (follow === null || follow.from === source) return null;
    set({ follow: null });
    return follow.deviceId;
};

const useCastKeep = () => useSyncExternalStore(subscribe, getSnapshot);

export { keepCast, setPlayerOpen, followCast, takeFollow, useCastKeep, getSnapshot as castKeepSnapshot };
export type { KeptCast, PlayerSelected };
