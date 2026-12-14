// Copyright (C) 2017-2026 Smart code 203358507

// The app's own second screen (Smart View, HDMI) as app state: the bridge's
// external-display signal, heard once for the whole app (ScreensBridge,
// mounted by App), so a screen opened later (the player again, the mini bar)
// knows where the video is. Per-screen subscriptions missed it (the black
// phone with subtitles over it, owner's report 2026-12-13).

import { useEffect, useSyncExternalStore } from 'react';
import { usePlatform } from 'stremio/common';

type Screen = { name: string, hdr: boolean };
type Signal = { name: string | null, hdr?: boolean };

let current: Screen | null = null;
const listeners = new Set<() => void>();
const subscribe = (l: () => void) => {
    listeners.add(l);
    return () => {
        listeners.delete(l);
    };
};
const getScreen = () => current;

const setScreen = (signal: Signal) => {
    const next = signal.name ? { name: signal.name, hdr: signal.hdr === true } : null;
    if (next?.name === current?.name && next?.hdr === current?.hdr) return;
    current = next;
    listeners.forEach((l) => l());
};

// The second screen the video plays on (null: this phone).
const useScreen = (): Screen | null => useSyncExternalStore(subscribe, getScreen);

// Hears the app's external-display signal for the whole app.
const ScreensBridge = () => {
    const { shell } = usePlatform();
    useEffect(() => {
        shell.on('external-display', setScreen);
        return () => shell.off('external-display', setScreen);
    }, [shell]);
    return null;
};

export { ScreensBridge, useScreen, setScreen, getScreen };
export type { Screen };
