// Copyright (C) 2017-2026 Smart code 203358507

// Two fingers on the picture: spreading fills the screen (Fill), pinching
// fits it back (Fit), as YouTube does. Pointer events, so it works wherever
// touch does; one decision per gesture.

import { useCallback, useRef } from 'react';
import type React from 'react';

const SPREAD = 1.15;
const PINCH = 0.87;

const usePinch = (onPinch: (fill: boolean) => void) => {
    const pointers = useRef(new Map<number, { x: number, y: number }>());
    const start = useRef<number | null>(null);
    const done = useRef(false);

    const distance = () => {
        // Array.from: the build compiles spread without iterator support.
        const [a, b] = Array.from(pointers.current.values());
        return a && b ? Math.hypot(a.x - b.x, a.y - b.y) : null;
    };

    const onPointerDown = useCallback((event: React.PointerEvent) => {
        if (event.pointerType !== 'touch') return;
        pointers.current.set(event.pointerId, { x: event.clientX, y: event.clientY });
        if (pointers.current.size === 1) done.current = false; // a new gesture
        if (pointers.current.size === 2) {
            start.current = distance();
            done.current = false;
        }
    }, []);

    const onPointerMove = useCallback((event: React.PointerEvent) => {
        if (!pointers.current.has(event.pointerId)) return;
        pointers.current.set(event.pointerId, { x: event.clientX, y: event.clientY });
        const now = distance();
        if (start.current === null || now === null || done.current || start.current <= 0) return;
        const ratio = now / start.current;
        if (ratio >= SPREAD || ratio <= PINCH) {
            done.current = true;
            onPinch(ratio >= SPREAD);
        }
    }, [onPinch]);

    const onPointerEnd = useCallback((event: React.PointerEvent) => {
        pointers.current.delete(event.pointerId);
        if (pointers.current.size < 2) start.current = null;
    }, []);

    // True while two fingers are down: the taps of a pinch aren't taps.
    const pinching = useCallback(() => pointers.current.size >= 2 || done.current, []);

    return { onPointerDown, onPointerMove, onPointerUp: onPointerEnd, onPointerCancel: onPointerEnd, pinching };
};

export default usePinch;
