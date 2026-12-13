// Copyright (C) 2017-2026 Smart code 203358507

// The app moved the video to a second screen (signal external-display: an HDMI cable,
// Smart View / Miracast) or back. The player shows the cast controller while a screen has the
// video; "Back to this phone" gives it back (release-external-display) and the screen stays
// connected. A screen that goes away by itself says so.

import { useCallback, useEffect, useRef, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { usePlatform, useToast } from 'stremio/common';

type Signal = { name: string | null, hdr?: boolean };
type Screen = { name: string, hdr: boolean };

const useExternalDisplay = () => {
    const { shell } = usePlatform();
    const { t } = useTranslation();
    const toast = useToast();
    const [screen, setScreen] = useState<Screen | null>(null);
    const releasing = useRef(false);

    useEffect(() => {
        const onScreen = ({ name, hdr }: Signal) => {
            setScreen((previous) => {
                if (!name && previous && !releasing.current) {
                    toast.show({ type: 'info', title: t('CAST_BACK_ON_PHONE', { name: previous.name }), timeout: 5000 });
                }
                if (!name) releasing.current = false;
                return name ? { name, hdr: hdr === true } : null;
            });
        };
        shell.on('external-display', onScreen);
        return () => shell.off('external-display', onScreen);
    }, [shell, t, toast]);

    const release = useCallback(() => {
        releasing.current = true;
        shell.send('release-external-display');
    }, [shell]);

    return { screen, release };
};

export default useExternalDisplay;
export type { Screen };
