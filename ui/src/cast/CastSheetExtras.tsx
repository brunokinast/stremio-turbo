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
import { checkNetwork, networkVerdict, openBrowserPage, probeFindings, probeHost, type Verdict } from './castHelp';
import styles from './CastSheetExtras.less';

type Props = {
    baseUrl: string | null,
    onMirrorScreen: () => void,
    // a typed-in TV joined the list: search again so it shows
    onDevicesChanged: () => void,
    // cast to a device (the TV's browser, once its page is open)
    onCastToDevice: (deviceId: string) => void,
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
            .catch((e: Error) => setResult(e.message))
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

const CastSheetExtras = ({ baseUrl, onMirrorScreen, onDevicesChanged, onCastToDevice }: Props) => {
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
            .catch((e: Error) => setPage(e.message));
    }, [baseUrl, onDevicesChanged, onCastToDevice]);

    return (
        <>
            {
                nearby.screens.map((screen) => (
                    <Option key={screen.address} icon={'cast'} label={t('CAST_NEARBY_SCREEN', { name: screen.name })} onClick={onMirrorScreen} />
                ))
            }
            {nearby.denied ? <div className={styles['note']}>{t('CAST_NEARBY_DENIED')}</div> : null}
            <div className={styles['divider']} />
            {shell.capabilities.mirrorScreen ? <Option icon={'cast'} label={t('CAST_MIRROR_SCREEN')} onClick={onMirrorScreen} /> : null}
            {baseUrl ? <Option icon={'link'} label={t('CAST_BROWSER')} onClick={openPage} /> : null}
            {
                page ?
                    <div className={styles['page']}>
                        <div className={styles['address']}>{page.replace(/^http:\/\//, '').replace(/\/$/, '')}</div>
                        <div className={styles['note']}>{t('CAST_BROWSER_HOWTO')}</div>
                    </div>
                    :
                    null
            }
            {baseUrl ? <Option icon={'link'} label={t('CAST_HELP')} onClick={toggleHelp} /> : null}
            {help && baseUrl ? <Help baseUrl={baseUrl} onDevicesChanged={onDevicesChanged} /> : null}
        </>
    );
};

export default CastSheetExtras;
