// Copyright (C) 2017-2026 Smart code 203358507

// Installs Turbo's required add-ons (turboAddons.ts: Turbo Downloads, Cinemeta
// and a torrent stream add-on) once the profile and the streaming server are
// known, and says so.

import { useEffect, useRef } from 'react';
import { useTranslation } from 'react-i18next';
import { useCore } from 'stremio/core';
import useProfile from 'stremio/common/useProfile';
import { useEngineUrl } from 'stremio/engine';
import useToast from 'stremio/common/Toast/useToast';
import { backUpAddons, missingAddons, CINEMETA, TORRENTIO } from './turboAddons';
import { setImageServer } from '../offline/savedImages';

// What each install's notice says (Turbo Downloads keeps the generic one).
const ADDED: Record<string, string> = {
    [CINEMETA]: 'SMART_PLAY_ADDON_ADDED_CATALOG',
    [TORRENTIO]: 'SMART_PLAY_ADDON_ADDED_STREAMS',
};

// Tried once per session each: a failed fetch (engine still starting) is
// retried at the next start.
const tried = new Set<string>();

const RequiredAddons = () => {
    const { t } = useTranslation();
    const core = useCore();
    const toast = useToast();
    const profile = useProfile();
    const serverUrl = useEngineUrl();
    const toastRef = useRef(toast);
    toastRef.current = toast;
    const addons = profile?.addons ?? null;

    useEffect(() => {
        setImageServer(serverUrl);
    }, [serverUrl]);

    useEffect(() => {
        if (addons === null || serverUrl === null) {
            return;
        }
        const missing = missingAddons(addons, serverUrl).filter((url) => !tried.has(url));
        missing.forEach((transportUrl) => {
            tried.add(transportUrl);
            fetch(transportUrl)
                .then((response) => response.ok ? response.json() : Promise.reject(new Error(`${response.status}`)))
                .then((manifest) => {
                    backUpAddons(localStorage, addons, new Date());
                    core.transport.dispatch({
                        action: 'Ctx',
                        args: { action: 'InstallAddon', args: { transportUrl, manifest, flags: { official: false, protected: false } } },
                    });
                    toastRef.current.show({ type: 'info', title: t(ADDED[transportUrl] ?? 'SMART_PLAY_ADDON_ADDED', { name: manifest.name }), timeout: 8000 });
                })
                .catch((error) => console.warn('required add-on not installed', transportUrl, error));
        });
    }, [addons, serverUrl]);

    return null;
};

export default RequiredAddons;
