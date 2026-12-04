// Copyright (C) 2017-2026 Smart code 203358507

// The phone player is always fullscreen (capability fullscreenPlayer): the
// player enters fullscreen when it opens and leaves it when it closes, however
// it closes (the back arrow, the back key, an error), so the rest of the UI
// never stays fullscreen or turned to landscape.

import { useEffect, useRef } from 'react';
import { usePlatform, useFullscreen } from 'stremio/common';

const useFullscreenPlayer = (): boolean => {
    const { shell } = usePlatform();
    const [, requestFullscreen, exitFullscreen] = useFullscreen();
    const enabled = shell.capabilities.fullscreenPlayer;
    const actions = useRef({ requestFullscreen, exitFullscreen });
    actions.current = { requestFullscreen, exitFullscreen };

    useEffect(() => {
        if (!enabled) return;
        actions.current.requestFullscreen();
        return () => actions.current.exitFullscreen();
    }, [enabled]);

    return enabled;
};

export default useFullscreenPlayer;
