// Copyright (C) 2017-2026 Smart code 203358507

// What a refused or failed engine command says to the user: the engine's
// typed code in our words, else its message. User actions show it (a toast);
// only keepalives and teardown stay silent.

import { useCallback } from 'react';
import { useTranslation } from 'react-i18next';
import useToast from 'stremio/common/Toast/useToast';
import { EngineError } from 'stremio/engine';
import type { PlayErrorCode } from 'stremio/engine';

// Every code the engine sends (PlayErrorCode, generated from its types: a
// new one without its text here fails the build) and the client's own,
// with whether it's information rather than an error.
type Code = PlayErrorCode | 'unreachable' | 'no_server';
const INFO: Record<Code, boolean> = {
    already_choosing: true, already_downloading: true, on_disk: true, download_choosing: true,
    no_tier: false, no_session: false, no_episode: false, no_leader: false, conflict: false, unreachable: false, no_server: false,
};
const isCode = (code: string): code is Code => Object.prototype.hasOwnProperty.call(INFO, code);

const useEngineErrorToast = () => {
    const { t } = useTranslation();
    const toast = useToast() as ReturnType<typeof useToast> & { show: (options: Record<string, unknown>) => void };
    return useCallback((error: unknown) => {
        const code = error instanceof EngineError ? error.code : '';
        const message = error instanceof Error ? error.message : String(error);
        const title = isCode(code) ? t(`SMART_PLAY_ERROR_${code}`) : t('SMART_PLAY_ERROR_GENERIC', { message });
        toast.show({ type: isCode(code) && INFO[code] ? 'info' : 'error', title, timeout: 6000 });
    }, [t, toast]);
};

export default useEngineErrorToast;
