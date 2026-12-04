// Copyright (C) 2017-2026 Smart code 203358507

// Taps on the picture by touch (taps.ts): a tap toggles the controls instead of
// pausing, double taps seek. Mouse clicks keep the desktop behaviour (the
// caller's own handler). Also tells whether the last pointer was a finger, so
// the emulated mouse events of a tap don't count as mouse movement.

import { useCallback, useEffect, useRef, useState } from 'react';
import type React from 'react';
import { classifyTap, DOUBLE_TAP } from './taps';
import type { Side, TapState } from './taps';

type Options = {
    onToggleControls: () => void,
    onSeek: (side: Side) => void,
    pinching: () => boolean,
};

type Ripple = { side: Side, count: number, key: number } | null;

const RIPPLE_MS = 700;

const useTouchTaps = ({ onToggleControls, onSeek, pinching }: Options) => {
    const touch = useRef(false);
    const state = useRef<TapState>(null);
    const pending = useRef<ReturnType<typeof setTimeout> | null>(null);
    const [ripple, setRipple] = useState<Ripple>(null);
    const rippleTimer = useRef<ReturnType<typeof setTimeout> | null>(null);
    const handlers = useRef({ onToggleControls, onSeek });
    handlers.current = { onToggleControls, onSeek };

    const onPointerDown = useCallback((event: React.PointerEvent | PointerEvent) => {
        touch.current = event.pointerType === 'touch';
    }, []);

    // Called from the picture's click: true when the tap was handled here.
    const onTap = useCallback((event: React.MouseEvent): boolean => {
        if (!touch.current) return false;
        if (pinching()) return true;
        const side: Side = event.clientX < window.innerWidth / 2 ? -1 : 1;
        const { action, state: next } = classifyTap(state.current, Date.now(), side);
        state.current = next;
        if (pending.current !== null) {
            clearTimeout(pending.current);
            pending.current = null;
        }
        if (action.kind === 'seek') {
            handlers.current.onSeek(side);
            setRipple((current) => ({ side, count: current !== null && current.side === side ? current.count + 1 : 1, key: Date.now() }));
            if (rippleTimer.current !== null) clearTimeout(rippleTimer.current);
            rippleTimer.current = setTimeout(() => setRipple(null), RIPPLE_MS);
        } else {
            pending.current = setTimeout(() => {
                pending.current = null;
                handlers.current.onToggleControls();
            }, DOUBLE_TAP);
        }
        return true;
    }, [pinching]);

    useEffect(() => () => {
        if (pending.current !== null) clearTimeout(pending.current);
        if (rippleTimer.current !== null) clearTimeout(rippleTimer.current);
    }, []);

    const isTouch = useCallback(() => touch.current, []);

    return { onPointerDown, onTap, isTouch, ripple };
};

export type { Ripple };
export default useTouchTaps;
