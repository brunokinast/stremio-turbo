// Copyright (C) 2017-2026 Smart code 203358507

// The app moved the video to a second screen (signal external-display: an HDMI cable,
// Smart View / Miracast) or back: say so, and tell the player to show "Playing on <TV>"
// where the picture was. The phone stays the remote (docs/roadmap/casting.md, method 1).

import { useEffect, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { usePlatform, useToast } from 'stremio/common';

type Screen = { name: string | null };

const useExternalDisplay = (): string | null => {
    const { shell } = usePlatform();
    const { t } = useTranslation();
    const toast = useToast();
    const [name, setName] = useState<string | null>(null);

    useEffect(() => {
        const onScreen = ({ name: next }: Screen) => {
            setName((previous) => {
                if (next && next !== previous) {
                    toast.show({ type: 'info', title: t('CAST_ON_SCREEN', { name: next }), timeout: 5000 });
                } else if (!next && previous) {
                    toast.show({ type: 'info', title: t('CAST_BACK_ON_PHONE', { name: previous }), timeout: 5000 });
                }
                return next || null;
            });
        };
        shell.on('external-display', onScreen);
        return () => shell.off('external-display', onScreen);
    }, [shell, t, toast]);

    return name;
};

export default useExternalDisplay;
