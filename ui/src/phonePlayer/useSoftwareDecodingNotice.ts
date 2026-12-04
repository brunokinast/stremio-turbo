// Copyright (C) 2017-2026 Smart code 203358507

// The app plays a video with software decoding (signal player-software-decoding):
// say so, since it costs battery and heat. The app only sends the reason.

import { useEffect } from 'react';
import { useTranslation } from 'react-i18next';
import { usePlatform, useToast } from 'stremio/common';

type Notice = { reason: 'dolby-vision-5' | 'no-hardware-decoder' | 'decoder-refused', detail?: string };

const MESSAGES: Record<Notice['reason'], string> = {
    'dolby-vision-5': 'PHONE_PLAYER_SOFTWARE_DV5',
    'no-hardware-decoder': 'PHONE_PLAYER_SOFTWARE_NO_DECODER',
    'decoder-refused': 'PHONE_PLAYER_SOFTWARE_REFUSED',
};

const useSoftwareDecodingNotice = () => {
    const { shell } = usePlatform();
    const { t } = useTranslation();
    const toast = useToast();

    useEffect(() => {
        const onNotice = ({ reason, detail }: Notice) => {
            toast.show({
                type: 'info',
                title: t('PHONE_PLAYER_SOFTWARE_DECODING'),
                message: t(MESSAGES[reason] ?? MESSAGES['no-hardware-decoder'], { detail: detail ?? '?' }),
                timeout: 8000,
            });
        };
        shell.on('player-software-decoding', onNotice);
        return () => shell.off('player-software-decoding', onNotice);
    }, [shell, t, toast]);
};

export default useSoftwareDecodingNotice;
