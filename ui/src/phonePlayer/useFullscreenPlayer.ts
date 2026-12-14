// Copyright (C) 2017-2026 Smart code 203358507

// The phone player is fullscreen (capability fullscreenPlayer) while it shows
// the picture: it enters fullscreen when the picture shows and leaves it when
// the player closes, however it closes (the back arrow, the back key, an
// error), so the rest of the UI never stays fullscreen or turned to landscape.
// While the video plays on a TV or a second screen the player is a remote
// (the cast controller): not fullscreen, so the phone keeps its own rotation.

import { useEffect, useRef } from 'react';
import { usePlatform, useFullscreen } from 'stremio/common';

const useFullscreenPlayer = (showsPicture = true): boolean => {
    const { shell } = usePlatform();
    const [, requestFullscreen, exitFullscreen] = useFullscreen();
    const enabled = shell.capabilities.fullscreenPlayer;
    const actions = useRef({ requestFullscreen, exitFullscreen });
    actions.current = { requestFullscreen, exitFullscreen };

    useEffect(() => {
        if (!enabled || !showsPicture) return;
        actions.current.requestFullscreen();
        return () => actions.current.exitFullscreen();
    }, [enabled, showsPicture]);

    return enabled;
};

export default useFullscreenPlayer;
