// Copyright (C) 2017-2026 Smart code 203358507

// "Use the area around the camera": off (the default), the picture stays inside
// the safe area, clear of the camera; on, it may use the whole screen. Only
// pictures wider than the safe area (about 2:1 on an S25) are affected.

import { useCallback, useState } from 'react';

const SETTING_KEY = 'phonePlayer.cameraArea';

const isCameraAreaUsed = (): boolean => {
    try {
        return localStorage.getItem(SETTING_KEY) === 'on';
    } catch (_e) {
        return false;
    }
};

const useCameraAreaToggle = () => {
    const [checked, setChecked] = useState(isCameraAreaUsed);
    const onClick = useCallback(() => {
        setChecked((current) => {
            try {
                localStorage.setItem(SETTING_KEY, current ? 'off' : 'on');
            } catch (_e) {
                // Storage unavailable: the default (off) stays.
            }
            return !current;
        });
    }, []);
    return { checked, onClick };
};

export { isCameraAreaUsed, useCameraAreaToggle };
