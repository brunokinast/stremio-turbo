// Copyright (C) 2017-2026 Smart code 203358507

// Shared smart-play state: autoplay requests handed from Resume/next-episode
// to the streams list, and the video it's racing sources for (so Resume can
// show it).

import { useSyncExternalStore } from 'react';

type AutoplayRequest = {
    metaId: string,
    videoId: string,
};

type State = {
    autoplay: AutoplayRequest | null,
    racing: AutoplayRequest | null,
};

let state: State = { autoplay: null, racing: null };
const listeners = new Set<() => void>();

const getState = () => state;

const setState = (patch: Partial<State>) => {
    state = { ...state, ...patch };
    listeners.forEach((listener) => listener());
};

const subscribe = (listener: () => void) => {
    listeners.add(listener);
    return () => {
        listeners.delete(listener);
    };
};

const useSmartPlayState = () => useSyncExternalStore(subscribe, getState);

export type { AutoplayRequest };
export { getState as getSmartPlayState, setState, useSmartPlayState };
