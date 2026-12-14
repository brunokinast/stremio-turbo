// Copyright (C) 2017-2026 Smart code 203358507

// The cast sheet (docs/roadmap/casting-cleanup/part-2.md): "This phone", then
// every TV the engine found. Tapping a TV opens it: its best way with a play
// button, then the other ways (its other methods, the TV's browser, its
// media app, mirroring). Nothing plays until a way is picked. "Can't find
// your TV?" opens by itself when no TV shows within 8 s.

import React, { useCallback, useEffect, useState } from 'react';
import type { MouseEvent } from 'react';
import { useTranslation } from 'react-i18next';
import classNames from 'classnames';
import Icon from '@stremio/stremio-icons/react';
import { usePlatform, useToast } from 'stremio/common';
import TextInput from 'stremio/components/TextInput';
import type { CastTV } from 'stremio/engine';
import useNearbyScreens from './useNearbyScreens';
import { mergeScreens } from './mergeScreens';
import { useScreen } from './screens';
import { castErrorKey, castReport, checkNetwork, networkVerdict, openBrowserPage, probeFindings, probeHost, startMediaServer, type Verdict } from './castHelp';
import { isLive, listedTVs, searchTVs, useCast, type CastLoad } from './useCast';
import styles from './CastSheet.less';

const SEARCH_EVERY_MS = 5000;
const HELP_AFTER_MS = 8000;

type Props = {
    className?: string,
    baseUrl: string | null,
    // what would play on a TV (null: this stream can't go to one)
    load: CastLoad | null,
    // play on a device (a method's device id)
    onPlayOn: (deviceId: string) => void,
    // back to this phone (stops the cast)
    onThisPhone: () => void,
    onMirrorScreen: () => void,
};

// Line icons stremio-icons doesn't have.
const PhoneIcon = () => (
    <svg className={styles['line-icon']} viewBox="0 0 24 24" aria-hidden="true"><rect x="6" y="2" width="12" height="20" rx="2.5" /><path d="M11 18h2" /></svg>
);
const FolderIcon = () => (
    <svg className={styles['line-icon']} viewBox="0 0 24 24" aria-hidden="true"><path d="M3 7a2 2 0 0 1 2-2h4l2 2h8a2 2 0 0 1 2 2v8a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2z" /></svg>
);
const MirrorIcon = () => (
    <svg className={styles['line-icon']} viewBox="0 0 24 24" aria-hidden="true"><rect x="2" y="5" width="13" height="10" rx="1.5" /><rect x="17" y="8" width="5" height="9" rx="1" /><path d="M6 19h5" /></svg>
);
const TVIcon = () => (
    <svg className={styles['line-icon']} viewBox="0 0 24 24" aria-hidden="true"><rect x="2.5" y="4" width="19" height="13" rx="2" /><path d="M8 21h8M12 17v4" /></svg>
);

// The way a method plays, as the sheet names it.
const wayKey = (kind: string) => `CAST_WAY_${kind.toUpperCase()}`;

const Way = ({ icon, label, detail, onClick }: { icon: React.ReactNode, label: string, detail: string, onClick: () => void }) => (
    <button className={styles['way']} onClick={onClick}>
        {icon}
        <span className={styles['text']}>
            <span className={styles['label']}>{label}</span>
            <span className={styles['detail']}>{detail}</span>
        </span>
    </button>
);

const Help = ({ baseUrl, children }: { baseUrl: string, children: React.ReactNode }) => {
    const { t } = useTranslation();
    const [verdict, setVerdict] = useState<Verdict | null>(null);
    const [host, setHost] = useState('');
    const [result, setResult] = useState<string | null>(null);
    const [busy, setBusy] = useState(false);
    const toast = useToast();
    const copyReport = useCallback(() => {
        castReport(baseUrl)
            .then((text) => navigator.clipboard.writeText(text))
            .then(() => toast.show({ type: 'success', title: t('CAST_REPORT_COPIED'), timeout: 4000 }))
            .catch((e: unknown) => toast.show({ type: 'error', title: t(castErrorKey(e)), timeout: 4000 }));
    }, [baseUrl, toast, t]);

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
                    searchTVs(baseUrl);
                    setResult(t('CAST_HELP_FOUND_DLNA', { name: p.dlna.name }));
                } else if (found.length > 0) {
                    setResult(t('CAST_HELP_FOUND_OTHER', { services: found.map((s) => t(`CAST_SERVICE_${s.toUpperCase()}`)).join(', ') }));
                } else {
                    setResult(t('CAST_HELP_FOUND_NOTHING', { host: p.host }));
                }
            })
            .catch((e: unknown) => setResult(t(castErrorKey(e))))
            .finally(() => setBusy(false));
    }, [baseUrl, host, busy, t]);

    return (
        <div className={styles['help']}>
            {verdict ? <div className={styles['note']}>{t(`CAST_HELP_${verdict.toUpperCase()}`)}</div> : null}
            <div className={styles['help-label']}>{t('CAST_HELP_ADDRESS')}</div>
            <div className={styles['address-row']}>
                <TextInput
                    className={styles['input']}
                    inputMode={'decimal'}
                    placeholder={'192.168.0.20'}
                    value={host}
                    onChange={(e) => setHost(e.target.value)}
                    onSubmit={probe}
                />
                <button className={styles['check']} disabled={busy} onClick={probe}>{busy ? '…' : t('CAST_HELP_CHECK')}</button>
            </div>
            {result ? <div className={styles['note']}>{result}</div> : null}
            <div className={styles['help-label']}>{t('CAST_HELP_OTHER_WAYS')}</div>
            {children}
            <div className={styles['help-label']}>{t('CAST_HELP_HOTSPOT_TITLE')}</div>
            <div className={styles['note']}>{t('CAST_HELP_HOTSPOT_STEPS')}</div>
            <button className={styles['check']} onClick={copyReport}>{t('CAST_COPY_REPORT')}</button>
        </div>
    );
};

const CastSheet = React.forwardRef<HTMLDivElement, Props>(({ className, baseUrl, load, onPlayOn, onThisPhone, onMirrorScreen }, ref) => {
    const { t } = useTranslation();
    const { shell } = usePlatform();
    const cast = useCast();
    const found = useNearbyScreens();
    const screen = useScreen();
    // One row per TV: a screen the phone found, or mirrors to, that is a listed TV joins it.
    const { tvs, nearby } = mergeScreens(listedTVs(cast), found.screens, screen);
    const session = cast?.session ?? null;
    const live = isLive(session) ? session : null;
    const [open, setOpen] = useState<string | null>(null);
    const [help, setHelp] = useState(false);
    // what a way that needs the TV's side says to do there (an address, a media app)
    const [howto, setHowto] = useState<{ tv: string | null, text: string, address?: string } | null>(null);

    // Search while the sheet is open; the list comes through the state.
    useEffect(() => {
        if (!baseUrl) return;
        searchTVs(baseUrl);
        const timer = setInterval(() => searchTVs(baseUrl), SEARCH_EVERY_MS);
        return () => clearInterval(timer);
    }, [baseUrl]);
    // No TV after a while: the help opens by itself.
    const none = tvs.length === 0;
    useEffect(() => {
        if (!none) return;
        const timer = setTimeout(() => setHelp(true), HELP_AFTER_MS);
        return () => clearTimeout(timer);
    }, [none]);
    // The TV playing now opens on its own.
    const liveTV = live ? tvs.find((d) => d.methods?.some((m) => m.deviceId === live.deviceId))?.id ?? null : null;
    useEffect(() => {
        if (liveTV) setOpen((o) => o ?? liveTV);
    }, [liveTV]);

    const onMouseDown = useCallback((event: MouseEvent) => {
        // @ts-expect-error: the player closes its menus on mousedown outside them
        event.nativeEvent.castDevicesMenuClosePrevented = true;
    }, []);

    const browser = useCallback((tv: string | null) => {
        if (!baseUrl) return;
        openBrowserPage(baseUrl)
            .then(({ url, deviceId }) => {
                setHowto({ tv, text: t('CAST_BROWSER_HOWTO'), address: url.replace(/^http:\/\//, '').replace(/\/$/, '') });
                onPlayOn(deviceId); // the page plays it as soon as the TV opens it
            })
            .catch((e: unknown) => setHowto({ tv, text: t(castErrorKey(e)) }));
    }, [baseUrl, onPlayOn, t]);
    const mediaApp = useCallback((tv: string | null) => {
        if (!baseUrl || !load) return;
        startMediaServer(baseUrl, { source: load.source, title: load.title, subtitlesSrc: load.subtitlesSrc, subtitlesDelay: load.subtitlesDelay })
            .then(({ name }) => setHowto({ tv, text: t('CAST_MEDIA_APP_HOWTO', { name }) }))
            .catch((e: unknown) => setHowto({ tv, text: t(castErrorKey(e)) }));
    }, [baseUrl, load, t]);

    // The ways that work on any TV (they need the TV's side: no address).
    const anyTVWays = (tv: CastTV | null) => (
        <>
            {
                load && !tv?.methods?.some((m) => m.kind === 'lg') ?
                    <Way icon={<Icon className={styles['icon']} name={'open-in-browser'} />} label={t('CAST_WAY_BROWSER')} detail={t('CAST_WAY_BROWSER_DETAIL')} onClick={() => browser(tv?.id ?? null)} />
                    : null
            }
            {load ? <Way icon={<FolderIcon />} label={t('CAST_WAY_MEDIA_APP')} detail={t('CAST_WAY_MEDIA_APP_DETAIL')} onClick={() => mediaApp(tv?.id ?? null)} /> : null}
            {shell.capabilities.mirrorScreen ? <Way icon={<MirrorIcon />} label={t('CAST_WAY_MIRROR')} detail={t('CAST_WAY_MIRROR_DETAIL')} onClick={onMirrorScreen} /> : null}
            {
                howto && howto.tv === (tv?.id ?? null) ?
                    <div className={styles['howto']}>
                        {howto.address ? <div className={styles['address']}>{howto.address}</div> : null}
                        <div className={styles['note']}>{howto.text}</div>
                    </div>
                    : null
            }
        </>
    );

    return (
        <div ref={ref} className={classNames(className, styles['cast-sheet'])} onMouseDown={onMouseDown}>
            <div className={styles['header']}>
                <div className={styles['title']}>{t('CAST_SHEET_TITLE')}</div>
                {cast?.searching ? <div className={styles['searching']}>{t('CAST_SEARCHING')}</div> : null}
            </div>
            <button className={styles['device']} onClick={onThisPhone}>
                <PhoneIcon />
                <span className={styles['text']}>
                    <span className={styles['label']}>{t('CAST_THIS_DEVICE')}</span>
                    <span className={styles['detail']}>{live ? t('CAST_BACK_HERE') : t('CAST_PLAYING_HERE')}</span>
                </span>
                {live ? null : <Icon className={classNames(styles['icon'], styles['selected'])} name={'checkmark'} />}
            </button>
            {load === null ? <div className={styles['note']}>{t('CAST_NO_STREAM')}</div> : null}
            {
                load !== null ? tvs.map((tv) => {
                    const methods = tv.methods ?? [];
                    const best = methods[0];
                    const playing = (live !== null && methods.some((m) => m.deviceId === live.deviceId)) || tv.mirroring;
                    const opened = open === tv.id;
                    return (
                        <div key={tv.id} className={classNames(styles['tv'], { [styles['open']]: opened, [styles['playing']]: playing })}>
                            <button className={styles['device']} aria-expanded={opened} onClick={() => setOpen(opened ? null : tv.id)}>
                                <TVIcon />
                                <span className={styles['text']}>
                                    <span className={styles['label']}>{tv.name}</span>
                                    <span className={styles['detail']}>{playing ? t('CAST_PLAYING_ON_IT', { way: t(tv.mirroring ? 'CAST_WAY_MIRROR' : wayKey(live?.kind ?? 'dlna')) }) : t('CAST_TV_ON_NETWORK')}</span>
                                </span>
                                {playing ? <Icon className={classNames(styles['icon'], styles['selected'])} name={'checkmark'} /> : null}
                                <Icon className={classNames(styles['icon'], styles['chevron'])} name={'chevron-down'} />
                            </button>
                            {
                                opened ?
                                    <div className={styles['ways']}>
                                        <div className={styles['best']}>
                                            <span className={styles['text']}>
                                                <span className={styles['label']}>{t(wayKey(best.kind))}</span>
                                                <span className={styles['detail']}>{t('CAST_BEST_WAY')}</span>
                                            </span>
                                            <button className={styles['play']} aria-label={t('CAST_PLAY_ON', { name: tv.name })} title={t('CAST_PLAY_ON', { name: tv.name })} onClick={() => onPlayOn(best.deviceId)}>
                                                <Icon className={styles['play-icon']} name={'play'} />
                                            </button>
                                        </div>
                                        <div className={styles['ways-title']}>{t('CAST_OTHER_WAYS')}</div>
                                        {methods.slice(1).map((m) => (
                                            <Way key={m.deviceId} icon={<Icon className={styles['icon']} name={m.kind === 'lg' ? 'open-in-browser' : 'cast'} />} label={t(wayKey(m.kind))} detail={t(`${wayKey(m.kind)}_DETAIL`)} onClick={() => onPlayOn(m.deviceId)} />
                                        ))}
                                        {anyTVWays(tv)}
                                    </div>
                                    : null
                            }
                        </div>
                    );
                }) : null
            }
            {
                nearby.map((screen) => (
                    <button key={screen.address} className={styles['device']} onClick={onMirrorScreen}>
                        <MirrorIcon />
                        <span className={styles['text']}>
                            <span className={styles['label']}>{screen.name}</span>
                            <span className={styles['detail']}>{t('CAST_MIRROR_ONLY')}</span>
                        </span>
                    </button>
                ))
            }
            {found.denied ? <div className={styles['note']}>{t('CAST_NEARBY_DENIED')}</div> : null}
            {none && load !== null && !help ? <div className={styles['note']}>{t('CAST_SEARCHING')}</div> : null}
            <button className={styles['help-toggle']} aria-expanded={help} onClick={() => setHelp((h) => !h)}>
                {t('CAST_HELP')}
                <Icon className={classNames(styles['icon'], styles['chevron'])} name={'chevron-down'} />
            </button>
            {help && baseUrl ? <Help baseUrl={baseUrl}>{anyTVWays(null)}</Help> : null}
        </div>
    );
});

CastSheet.displayName = 'CastSheet';

export default CastSheet;
