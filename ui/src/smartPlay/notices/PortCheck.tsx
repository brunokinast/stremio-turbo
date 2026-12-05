// Copyright (C) 2017-2026 Smart code 203358507

// Warns once per session when the engine finds its listening port
// unreachable (torrents loaded for a while and no peer ever connected in: no
// router forward), which on small swarms costs most of the speed, since their
// seeds can often only connect in.

import { useEffect, useRef } from 'react';
import { useTranslation } from 'react-i18next';
import useToast from 'stremio/common/Toast/useToast';
import { useIncoming } from 'stremio/engine';

let warned = false;

const PortCheck = () => {
    const { t } = useTranslation();
    const toast = useToast();
    const incoming = useIncoming();
    const ref = useRef({ toast, t });
    ref.current = { toast, t };
    const unreachable = incoming?.unreachable === true;
    const port = incoming?.listenPort ?? 0;

    useEffect(() => {
        if (unreachable && !warned) {
            warned = true;
            ref.current.toast.show({ type: 'alert', title: ref.current.t('SMART_PLAY_PORT_UNREACHABLE', { port }), timeout: 15000 });
        }
    }, [unreachable, port]);

    return null;
};

export default PortCheck;
