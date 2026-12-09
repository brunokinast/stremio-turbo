// Copyright (C) 2017-2026 Smart code 203358507

// The cast sheet's Turbo rows, below the TVs core found (docs/roadmap/casting.md):
// screens that only take mirroring (Wi-Fi Direct), the fixed buttons, and
// "Can't find your TV?" with a manual address, the network check and the
// hotspot steps.

import React, { useCallback, useEffect, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { usePlatform } from 'stremio/common';
import TextInput from 'stremio/components/TextInput';
import Option from 'stremio/routes/Player/OptionsMenu/Option';
import useNearbyScreens from './useNearbyScreens';
import { retryCast } from './castPosition';
import { castErrorKey, checkNetwork, networkVerdict, openBrowserPage, probeFindings, probeHost, startMediaServer, type MediaItem, type Verdict } from './castHelp';
import styles from './CastSheetExtras.less';

type Props = {
    baseUrl: string | null,
    onMirrorScreen: () => void,
    // a typed-in TV joined the list: search again so it shows
    onDevicesChanged: () => void,
    // cast to a device (the TV's browser, once its page is open)
    onCastToDevice: (deviceId: string) => void,
    // what's playing, for the TV's media app (null: nothing to list)
    mediaItem: MediaItem | null,
    // the TV playing now, for "Try another way" (null: not casting, or a
    // method without a format ladder: only DLNA has one)
    castingDevice: string | null,
};

const Help = ({ baseUrl, onDevicesChanged }: { baseUrl: string, onDevicesChanged: () => void }) => {
    const { t } = useTranslation();
    const [verdict, setVerdict] = useState<Verdict | null>(null);
    const [host, setHost] = useState('');
    const [result, setResult] = useState<string | null>(null);
    const [busy, setBusy] = useState(false);

    useEffect(() => {
        let active = true;
        checkNetwork(baseUrl).then((n) => active && setVerdict(networkVerdict(n))).catch(() => active && setVerdict(null));
        return () => {
            active = false;
        };
    }, [baseUrl]);

    const probe = useCallback(() => {
        if (!host.trim() || busy) return;
        setBusy(true);
        setResult(null);
        probeHost(baseUrl, host)
            .then((p) => {
                const found = probeFindings(p);
                if (p.dlna) {
                    onDevicesChanged();
                    setResult(t('CAST_HELP_FOUND_DLNA', { name: p.dlna.name }));
                } else if (found.length > 0) {
                    setResult(t('CAST_HELP_FOUND_OTHER', { services: found.map((s) => t(`CAST_SERVICE_${s.toUpperCase()}`)).join(', ') }));
                } else {
                    setResult(t('CAST_HELP_FOUND_NOTHING', { host: p.host }));
                }
            })
            .catch((e: unknown) => setResult(t(castErrorKey(e))))
            .finally(() => setBusy(false));
    }, [baseUrl, host, busy, onDevicesChanged, t]);

    return (
        <div className={styles['help']}>
            {verdict ? <div className={styles['verdict']}>{t(`CAST_HELP_${verdict.toUpperCase()}`)}</div> : null}
            <div className={styles['label']}>{t('CAST_HELP_ADDRESS')}</div>
            <div className={styles['row']}>
                <TextInput
                    className={styles['input']}
                    inputMode={'decimal'}
                    placeholder={'192.168.0.20'}
                    value={host}
                    onChange={(e) => setHost(e.target.value)}
                    onSubmit={probe}
                />
                <button className={styles['button']} disabled={busy} onClick={probe}>{busy ? '…' : t('CAST_HELP_CHECK')}</button>
            </div>
            {result ? <div className={styles['result']}>{result}</div> : null}
            <div className={styles['label']}>{t('CAST_HELP_HOTSPOT_TITLE')}</div>
            <div className={styles['steps']}>{t('CAST_HELP_HOTSPOT_STEPS')}</div>
        </div>
    );
};

const CastSheetExtras = ({ baseUrl, onMirrorScreen, onDevicesChanged, onCastToDevice, mediaItem, castingDevice }: Props) => {
    const { t } = useTranslation();
    const { shell } = usePlatform();
    const nearby = useNearbyScreens();
    const [help, setHelp] = useState(false);
    const toggleHelp = useCallback(() => setHelp((h) => !h), []);
    const [page, setPage] = useState<string | null>(null);
    const openPage = useCallback(() => {
        if (!baseUrl) return;
        openBrowserPage(baseUrl)
            .then(({ url, deviceId }) => {
                setPage(url);
                onDevicesChanged();
                onCastToDevice(deviceId); // the page plays it as soon as the TV opens it
            })
            .catch((e: unknown) => setPage(t(castErrorKey(e))));
    }, [baseUrl, onDevicesChanged, onCastToDevice, t]);
    const [retry, setRetry] = useState<string | null>(null);
    const tryAnotherWay = useCallback(() => {
        if (!baseUrl || !castingDevice) return;
        retryCast(baseUrl, castingDevice)
            .then(({ format }) => setRetry(t(`CAST_FORMAT_${(format ?? 'original').toUpperCase().replace(/-/g, '_')}`)))
            .catch((e: unknown) => setRetry(t(castErrorKey(e))));
    }, [baseUrl, castingDevice, t]);
    const [mediaApp, setMediaApp] = useState<string | null>(null);
    const openMediaApp = useCallback(() => {
        if (!baseUrl || !mediaItem) return;
        startMediaServer(baseUrl, mediaItem)
            .then(({ name }) => setMediaApp(t('CAST_MEDIA_APP_HOWTO', { name })))
            .catch((e: unknown) => setMediaApp(t(castErrorKey(e))));
    }, [baseUrl, mediaItem, t]);

    return (
        <>
            {
                nearby.screens.length > 0 ?
                    <div data-nearby={true}>
                        {nearby.screens.map((screen) => (
                            <Option key={screen.address} icon={'cast'} label={t('CAST_NEARBY_SCREEN', { name: screen.name })} onClick={onMirrorScreen} />
                        ))}
                    </div>
                    : null
            }
            {nearby.denied ? <div className={styles['note']}>{t('CAST_NEARBY_DENIED')}</div> : null}
            <div className={styles['divider']} />
            {baseUrl && castingDevice ? <Option icon={'reset'} label={t('CAST_TRY_ANOTHER_WAY')} onClick={tryAnotherWay} /> : null}
            {retry ? <div className={styles['page']}><div className={styles['note']}>{retry}</div></div> : null}
            {shell.capabilities.mirrorScreen ? <Option icon={'cast'} label={t('CAST_MIRROR_SCREEN')} onClick={onMirrorScreen} /> : null}
            {baseUrl && mediaItem ? <Option icon={'link'} label={t('CAST_BROWSER')} onClick={openPage} /> : null}
            {
                page && !page.startsWith('http') ? <div className={styles['page']}><div className={styles['note']}>{page}</div></div> : null
            }
            {
                page?.startsWith('http') ?
                    <div className={styles['page']}>
                        <div className={styles['address']}>{page.replace(/^http:\/\//, '').replace(/\/$/, '')}</div>
                        <div className={styles['note']}>{t('CAST_BROWSER_HOWTO')}</div>
                    </div>
                    :
                    null
            }
            {baseUrl && mediaItem ? <Option icon={'link'} label={t('CAST_MEDIA_APP')} onClick={openMediaApp} /> : null}
            {mediaApp ? <div className={styles['page']}><div className={styles['note']}>{mediaApp}</div></div> : null}
            {baseUrl && mediaItem ? <Option icon={'link'} label={t('CAST_HELP')} onClick={toggleHelp} /> : null}
            {help && baseUrl && mediaItem ? <Help baseUrl={baseUrl} onDevicesChanged={onDevicesChanged} /> : null}
        </>
    );
};

export default CastSheetExtras;
