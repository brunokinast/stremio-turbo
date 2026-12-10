// Copyright (C) 2017-2026 Smart code 203358507

// What a refused or failed engine command says to the user: the engine's
// typed code in our words, else its message. User actions show it (a toast);
// only keepalives and teardown stay silent.

import { useCallback } from 'react';
import { useTranslation } from 'react-i18next';
import useToast from 'stremio/common/Toast/useToast';
import { EngineError } from 'stremio/engine';

const CODES = ['already_choosing', 'already_downloading', 'on_disk', 'no_tier', 'no_session', 'unreachable', 'no_server'];

const useEngineErrorToast = () => {
    const { t } = useTranslation();
    const toast = useToast() as ReturnType<typeof useToast> & { show: (options: Record<string, unknown>) => void };
    return useCallback((error: unknown) => {
        const code = error instanceof EngineError ? error.code : '';
        const message = error instanceof Error ? error.message : String(error);
        const title = CODES.includes(code) ? t(`SMART_PLAY_ERROR_${code}`) : t('SMART_PLAY_ERROR_GENERIC', { message });
        toast.show({ type: code === 'already_choosing' || code === 'already_downloading' || code === 'on_disk' ? 'info' : 'error', title, timeout: 6000 });
    }, [t, toast]);
};

export default useEngineErrorToast;
