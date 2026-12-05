// Copyright (C) 2017-2026 Smart code 203358507

// The Next slot's setting: while an episode plays, the engine downloads the
// next one in the background (engine/internal/play/watch.go) when this is on.

import { useCallback, useState } from 'react';

const SETTING_KEY = 'smartPlay.downloadAhead';

const isAheadEnabled = (): boolean => {
    try {
        return localStorage.getItem(SETTING_KEY) !== 'off';
    } catch (_e) {
        return true;
    }
};

const useAheadToggle = () => {
    const [checked, setChecked] = useState(isAheadEnabled);
    const onClick = useCallback(() => {
        setChecked((current) => {
            try {
                localStorage.setItem(SETTING_KEY, current ? 'off' : 'on');
            } catch (_e) {
                // Storage unavailable: the default (on) stays.
            }
            return !current;
        });
    }, []);
    return { checked, onClick };
};

export { isAheadEnabled, useAheadToggle };
