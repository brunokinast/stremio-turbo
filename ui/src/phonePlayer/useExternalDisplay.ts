// Copyright (C) 2017-2026 Smart code 203358507

// The app moved the video to a second screen (signal external-display: an HDMI cable,
// Smart View): the player shows the cast controller and the phone is the remote for the TV's
// video; "Back to this phone" gives it back (release-external-display) and the screen stays
// connected. Where the video is comes from the app-wide store (stremio/cast screens.ts).

import { useCallback, useEffect, useRef } from 'react';
import { useTranslation } from 'react-i18next';
import { usePlatform, useToast } from 'stremio/common';
import { useScreen } from 'stremio/cast';
import type { Screen } from 'stremio/cast/screens';

// parked: the player is hidden (parking.ts); a screen that goes then closes it.
const useExternalDisplay = (parked = false) => {
    const { shell } = usePlatform();
    const { t } = useTranslation();
    const toast = useToast();
    const screen = useScreen();
    const releasing = useRef(false);
    const previous = useRef<Screen | null>(screen);
    const parkedNow = useRef(parked);
    parkedNow.current = parked;

    // The TV went away by itself (not "Back to this phone"): say so.
    useEffect(() => {
        const was = previous.current;
        previous.current = screen;
        if (screen !== null || was === null) return;
        if (!releasing.current) toast.show({ type: 'info', title: t(parkedNow.current ? 'CAST_SCREEN_GONE_PARKED' : 'CAST_BACK_ON_PHONE', { name: was.name }), timeout: 5000 });
        releasing.current = false;
    }, [screen, toast, t]);

    const release = useCallback(() => {
        releasing.current = true;
        shell.send('release-external-display');
    }, [shell]);

    return { screen, release };
};

export default useExternalDisplay;
export type { Screen };
