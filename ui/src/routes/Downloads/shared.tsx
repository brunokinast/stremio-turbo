// Copyright (C) 2017-2026 Smart code 203358507

// Pieces the Downloads screen's rows and headers share.

import React from 'react';
import type { Item } from './groups';
import styles from './Downloads.less';

// Controls inside a clickable row or header (checkbox, buttons) keep their
// click to themselves.
const Own = ({ children }: { children: React.ReactNode }) => (
    <div className={styles['own']} onClick={(event) => event.stopPropagation()}>{children}</div>
);

// One long press at a time: the timer and whether it fired live outside the
// render (rows re-render with every poll while a finger is down).
let pressTimer: number | null = null;
let longPressed = false;
let pressStart = { x: 0, y: 0 };
const cancelPress = () => {
    if (pressTimer !== null) {
        window.clearTimeout(pressTimer);
        pressTimer = null;
    }
};
const LONG_PRESS_MS = 450;

// A whole header or row as one control: click, Enter or Space; on a phone
// also a long press (which starts selecting). onPress null: a click does
// nothing. (Not the common Button: its Enter clicks the row even from a
// nested checkbox or button, and it blurs on mouse down.)
const pressable = (onPress: (() => void) | null, title?: string, onLongPress?: () => void) => ({
    role: 'button',
    tabIndex: 0,
    title,
    onClick: () => {
        if (longPressed) {
            longPressed = false;
            return;
        }
        onPress?.();
    },
    onKeyDown: (event: React.KeyboardEvent) => {
        if (onPress !== null && event.target === event.currentTarget && (event.key === 'Enter' || event.key === ' ')) {
            event.preventDefault();
            onPress();
        }
    },
    ...(onLongPress !== undefined ? {
        onPointerDown: (event: React.PointerEvent) => {
            // Not from the row's own buttons and checkbox.
            if (event.button !== 0 || (event.target as Element).closest(`.${styles['own']}, button, a`) !== null) {
                return;
            }
            cancelPress();
            longPressed = false;
            pressStart = { x: event.clientX, y: event.clientY };
            pressTimer = window.setTimeout(() => {
                pressTimer = null;
                longPressed = true;
                onLongPress();
            }, LONG_PRESS_MS);
        },
        onPointerMove: (event: React.PointerEvent) => {
            if (Math.hypot(event.clientX - pressStart.x, event.clientY - pressStart.y) > 10) {
                cancelPress();
            }
        },
        onPointerUp: cancelPress,
        onPointerCancel: cancelPress,
        onPointerLeave: cancelPress,
        // The WebView's own long-press menu and text selection.
        onContextMenu: (event: React.MouseEvent) => event.preventDefault(),
    } : {}),
});

const isMoving = (item: Item) => item.record.state === 'downloading' || item.record.state === 'queued';

export { Own, pressable, isMoving };
