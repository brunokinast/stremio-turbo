// Copyright (C) 2017-2026 Smart code 203358507

// The cast outlives the player screen (docs/roadmap/casting-cleanup/part-6.md):
// while the video plays on a TV or a second screen, the player asks to be
// parked here; the router then keeps it mounted and hidden when another
// screen opens (router/Routes.tsx), so the TV keeps playing (Smart View's
// picture, core's progress, subtitles, Next) the same way for every cast.
// The mini bar shows it on every other screen and opens it again.

import { useSyncExternalStore } from 'react';
import type { CastView } from './CastController';

type Parked = {
    // the player's address: the mini bar opens it, the router keeps it
    href: string,
    title: string,
    poster: string | null,
    // what the controller shows (castView / screenView)
    view: CastView,
    onPlayPause: () => void,
    onStop: () => void,
};

// follow: the TV the next video goes to, and the source it follows from
// move: the address the parked player moves to (the next episode on the TV), counted
type Snapshot = { parked: Parked | null, follow: { deviceId: string, from: string } | null, move: { path: string, seq: number } | null };

let snapshot: Snapshot = { parked: null, follow: null, move: null };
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

const sameView = (a: CastView, b: CastView) => {
    const keys = new Set([...Object.keys(a), ...Object.keys(b)]) as Set<keyof CastView>;
    return [...keys].every((k) => a[k] === b[k]);
};
const sameParked = (a: Parked | null, b: Parked | null) => a === b || (a !== null && b !== null &&
    a.href === b.href && a.title === b.title && a.poster === b.poster && sameView(a.view, b.view));

// The player: park me while this plays elsewhere (null: not casting). The
// player calls it on every render; only a change reaches the listeners.
const setParked = (parked: Parked | null) => {
    if (sameParked(parked, snapshot.parked)) {
        // the same view: its actions are the player's latest without a re-render
        if (parked !== null && snapshot.parked !== null) Object.assign(snapshot.parked, { onPlayPause: parked.onPlayPause, onStop: parked.onStop });
        return;
    }
    set({ parked });
};
// The parked player moves to the next video (its router path), staying
// parked: the next episode plays on the TV without moving the user.
const moveParked = (path: string) => set({ move: { path, seq: (snapshot.move?.seq ?? 0) + 1 } });
// The next video goes to this TV (Next episode, another video while a TV
// plays); the player takes it once the new stream is loaded.
const followCast = (deviceId: string, from: string) => set({ follow: { deviceId, from } });
const clearFollow = () => {
    if (snapshot.follow !== null) set({ follow: null });
};
// The TV to play on, once the player has a stream other than the one it followed from.
const takeFollow = (source: string): string | null => {
    const follow = snapshot.follow;
    if (follow === null || follow.from === source) return null;
    set({ follow: null });
    return follow.deviceId;
};

const useParking = () => useSyncExternalStore(subscribe, getSnapshot);
const useParkedMove = () => useSyncExternalStore(subscribe, () => snapshot.move);
// Whether the player asks to be parked (the router reads only this).
const useParkable = () => useSyncExternalStore(subscribe, () => snapshot.parked !== null);

export { setParked, moveParked, followCast, clearFollow, takeFollow, useParking, useParkable, useParkedMove, getSnapshot as parkingSnapshot };
export type { Parked };
