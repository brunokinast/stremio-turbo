// Copyright (C) 2017-2026 Smart code 203358507

// Disk notices, from the engine's disk info: once per app start when space is
// low (the engine's rule), when a download was paused because writing to the
// disk failed, and once per file when a played file is too big to keep (it
// streams, not saved: the engine's choice, so the user is told). The toasts open the Downloads screen, where data is
// deleted and paused downloads resumed.

import { useEffect, useRef } from 'react';
import { useTranslation } from 'react-i18next';
import useToast from 'stremio/common/Toast/useToast';
import { useDisk } from 'stremio/engine';
import { gb } from '../format';

// The old "data found" notice's memory (that data is now listed as stopped
// files): removed once.
const OLD_SEEN_KEY = 'smartPlay.leftoversSeen';

let lowShown = false;
const tooBigShown = new Set<string>();

// Mounted in App beside the routes: useNavigate there re-rendered the whole
// tree in a loop (measured), so the toast sets the hash (the app uses a hash
// router).
const open = () => {
    window.location.hash = '#/downloads';
};

const DiskCheck = () => {
    const { t } = useTranslation();
    const toast = useToast() as ReturnType<typeof useToast> & { show: (options: Record<string, unknown>) => void };
    const disk = useDisk();
    const ref = useRef({ toast, t });
    ref.current = { toast, t };
    const writeError = disk?.writeError ?? null;

    useEffect(() => {
        try {
            localStorage.removeItem(OLD_SEEN_KEY);
        } catch (_e) {
            // Storage unavailable: nothing to clean.
        }
    }, []);

    useEffect(() => {
        if (disk !== null && disk.low && !lowShown) {
            lowShown = true;
            ref.current.toast.show({ type: 'alert', title: ref.current.t('SMART_PLAY_DOWNLOADS_LOW_TOAST', { free: gb(disk.free) }), timeout: 20000, onSelect: open });
        }
    }, [disk]);

    useEffect(() => {
        if (writeError !== null) {
            ref.current.toast.show({ type: 'alert', title: ref.current.t('SMART_PLAY_DOWNLOADS_WRITE_TOAST'), timeout: 20000, onSelect: open });
        }
    }, [writeError]);

    useEffect(() => {
        (disk?.tooBig ?? []).forEach((file) => {
            const key = `${file.infoHash}:${file.fileIdx}`;
            if (!tooBigShown.has(key)) {
                tooBigShown.add(key);
                ref.current.toast.show({ type: 'info', title: ref.current.t('SMART_PLAY_DOWNLOADS_TOO_BIG_TOAST', { needed: gb(file.needed), spare: gb(disk?.spare ?? 0), free: gb(disk?.free ?? 0) }), timeout: 12000, onSelect: open });
            }
        });
    }, [disk]);

    return null;
};

export default DiskCheck;
