// Copyright (C) 2017-2026 Smart code 203358507

// While a TV plays, the local player waits paused. This keeps it at the TV's
// position: every 2 s it reads the TV, and every 30 s (and when the cast
// ends) it moves the paused player there, so core's resume point follows the
// TV and stopping resumes where the TV was. When the TV plays a converted
// copy (the format ladder), onFormat says which, once per change. Returns
// whether this TV has a format ladder (DLNA: its status says the format).

import { useEffect, useRef, useState } from 'react';
import { castPositionMs, fetchCastStatus } from './castPosition';

const POLL_MS = 2000;
const SYNC_MS = 30000;

const useCastPosition = (baseUrl: string | null, device: string | null, setTime: (ms: number) => void, onFormat?: (format: string) => void) => {
    const last = useRef<number | null>(null);
    const setTimeRef = useRef(setTime);
    setTimeRef.current = setTime;
    const onFormatRef = useRef(onFormat);
    onFormatRef.current = onFormat;
    const [ladder, setLadder] = useState(false);

    useEffect(() => {
        setLadder(false);
        if (!baseUrl || !device) return;
        last.current = null;
        let synced = 0;
        let active = true;
        let format = 'original';
        const sync = () => {
            if (last.current !== null) setTimeRef.current(last.current);
        };
        const poll = async () => {
            try {
                const status = await fetchCastStatus(baseUrl, device);
                if (!active) return;
                setLadder(status.format !== undefined);
                if (status.format && status.format !== format) {
                    format = status.format;
                    if (format !== 'original') onFormatRef.current?.(format);
                }
                const ms = castPositionMs(status);
                if (ms === null) return;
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
    return ladder;
};

export default useCastPosition;
