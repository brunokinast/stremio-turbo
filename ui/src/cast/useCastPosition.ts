// Copyright (C) 2017-2026 Smart code 203358507

// While a TV plays, the local player waits paused. This keeps it at the TV's
// position: every 2 s it reads the TV, and every 30 s (and when the cast
// ends) it moves the paused player there, so core's resume point follows the
// TV and stopping resumes where the TV was.

import { useEffect, useRef } from 'react';
import { castPositionMs, fetchCastStatus } from './castPosition';

const POLL_MS = 2000;
const SYNC_MS = 30000;

const useCastPosition = (baseUrl: string | null, device: string | null, setTime: (ms: number) => void) => {
    const last = useRef<number | null>(null);
    const setTimeRef = useRef(setTime);
    setTimeRef.current = setTime;

    useEffect(() => {
        if (!baseUrl || !device) return;
        last.current = null;
        let synced = 0;
        let active = true;
        const sync = () => {
            if (last.current !== null) setTimeRef.current(last.current);
        };
        const poll = async () => {
            try {
                const ms = castPositionMs(await fetchCastStatus(baseUrl, device));
                if (!active || ms === null) return;
                last.current = ms;
                if (Date.now() - synced >= SYNC_MS) {
                    synced = Date.now();
                    sync();
                }
            } catch {
                // the TV went quiet for a moment: keep the last position
            }
        };
        const timer = setInterval(poll, POLL_MS);
        poll();
        return () => {
            active = false;
            clearInterval(timer);
            sync();
        };
    }, [baseUrl, device]);
};

export default useCastPosition;
