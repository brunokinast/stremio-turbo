// Copyright (C) 2017-2026 Smart code 203358507

// The player while its video plays on a TV (docs/roadmap/casting-cleanup/
// part-2.md): which TV and how, the TV's own position, play/pause, ±seconds,
// seek, subtitles and Stop. The same screen says when the TV is still
// connecting (Cancel) and why it failed (another way, or play here).

import React, { useCallback, useState } from 'react';
import { useTranslation } from 'react-i18next';
import classNames from 'classnames';
import Icon from '@stremio/stremio-icons/react';
import type { CastSession } from 'stremio/engine';
import { castErrorKey, formatTime } from './castHelp';
import { castPause, castPlay, castSeek } from './useCast';
import styles from './CastController.less';

type Props = {
    className?: string,
    baseUrl: string,
    session: CastSession,
    title: string,
    artwork: string | null,
    background: string | null,
    seconds: number,
    onBack: () => void,
    onOpenSheet: () => void,
    onSubtitles: () => void,
    // Stop (or Cancel while connecting): the player takes the video back
    onStop: () => void,
    // a failed cast: play here instead
    onPlayHere: () => void,
};

const stopEvent = (event: React.SyntheticEvent) => event.stopPropagation();
// The player closes its menus on mousedown, except the one a button toggles.
const keepSheet = (event: React.MouseEvent) => {
    (event.nativeEvent as MouseEvent & { castDevicesMenuClosePrevented?: boolean }).castDevicesMenuClosePrevented = true;
};
const keepSubtitles = (event: React.MouseEvent) => {
    (event.nativeEvent as MouseEvent & { subtitlesMenuClosePrevented?: boolean }).subtitlesMenuClosePrevented = true;
};

const CastController = ({ className, baseUrl, session, title, artwork, background, seconds, onBack, onOpenSheet, onSubtitles, onStop, onPlayHere }: Props) => {
    const { t } = useTranslation();
    const [drag, setDrag] = useState<number | null>(null);
    const [error, setError] = useState<string | null>(null);
    const device = session.deviceId;
    const run = useCallback((p: Promise<unknown>) => {
        setError(null);
        p.catch((e: unknown) => setError(t(castErrorKey(e))));
    }, [t]);
    const playPause = () => run(session.status === 'paused' ? castPlay(baseUrl, device) : castPause(baseUrl, device));
    const seekBy = (side: -1 | 1) => run(castSeek(baseUrl, device, session.position + side * seconds));
    const commitSeek = () => {
        if (drag !== null) run(castSeek(baseUrl, device, drag));
        setDrag(null);
    };

    const failed = session.status === 'failed' || session.status === 'taken';
    const connecting = session.status === 'connecting';
    const position = drag ?? session.position;
    const status = connecting ? t('CAST_CONNECTING_TO', { name: session.name })
        : failed ? t('CAST_FAILED_ON', { name: session.name })
            : session.status === 'paused' ? t('CAST_PAUSED_ON', { name: session.name })
                : t('CAST_PLAYING_ON', { name: session.name });
    const way = t(`CAST_WAY_${session.kind.toUpperCase()}`);
    const format = session.format && session.format !== 'original' ? t(`CAST_FORMAT_${session.format.toUpperCase().replace(/-/g, '_')}`) : null;

    return (
        <div className={classNames(className, styles['cast-controller'])} onClick={stopEvent} onDoubleClick={stopEvent} onPointerDown={stopEvent} onTouchEnd={stopEvent}>
            {background ? <div className={styles['backdrop']} style={{ backgroundImage: `url("${background}")` }} /> : null}
            <div className={styles['top']}>
                <button className={styles['icon-button']} aria-label={'Back'} onClick={onBack}>
                    <Icon className={styles['icon']} name={'chevron-back'} />
                </button>
                <div className={styles['title']}>{title}</div>
                <button className={classNames(styles['icon-button'], styles['casting'])} aria-label={t('CAST_SHEET_TITLE')} onMouseDown={keepSheet} onClick={onOpenSheet}>
                    <Icon className={styles['icon']} name={'cast'} />
                </button>
            </div>
            <div className={styles['body']}>
                {artwork ? <img className={styles['artwork']} src={artwork} alt={''} /> : null}
                <div className={classNames(styles['status'], { [styles['failed']]: failed })}>{status}</div>
                {
                    connecting && session.address ?
                        <>
                            <div className={styles['address']}>{session.address.replace(/^http:\/\//, '').replace(/\/$/, '')}</div>
                            <div className={styles['line']}><span className={styles['spinner']} />{t('CAST_BROWSER_HOWTO')}</div>
                        </>
                        : connecting ?
                            <div className={styles['line']}><span className={styles['spinner']} />{t('CAST_CONNECTING_WAIT')}</div>
                            : failed ?
                                <div className={styles['line']}>{session.status === 'taken' ? t('CAST_TAKEN', { name: session.name }) : t(castErrorKey(session.error ?? 'failed'))}</div>
                                :
                                <div className={styles['line']}>{way}{session.status === 'buffering' ? ` · ${t('CAST_BUFFERING')}` : ''}</div>
                }
                {format && !failed ? <div className={styles['format']}>{format}</div> : null}
                {
                    !connecting && !failed ?
                        <>
                            <div className={styles['progress']}>
                                <span className={styles['time']}>{formatTime(position)}</span>
                                <input
                                    className={styles['bar']}
                                    type={'range'}
                                    min={0}
                                    max={Math.max(1, session.duration)}
                                    step={1}
                                    value={Math.min(position, Math.max(1, session.duration))}
                                    disabled={session.duration <= 0}
                                    style={{ '--fill': `${session.duration > 0 ? position / session.duration * 100 : 0}%` } as React.CSSProperties}
                                    onChange={(e) => setDrag(Number(e.target.value))}
                                    onPointerUp={commitSeek}
                                    onKeyUp={commitSeek}
                                />
                                <span className={styles['time']}>{session.duration > 0 ? formatTime(session.duration) : '--:--'}</span>
                            </div>
                            <div className={styles['buttons']}>
                                <button className={styles['seek']} aria-label={`-${seconds} s`} onClick={() => seekBy(-1)}>
                                    <Icon className={styles['icon']} name={'skip-back'} />
                                    <span className={styles['seconds']}>{seconds}</span>
                                </button>
                                <button className={styles['play']} onClick={playPause}>
                                    <Icon className={styles['icon']} name={session.status === 'paused' ? 'play' : 'pause'} />
                                </button>
                                <button className={styles['seek']} aria-label={`+${seconds} s`} onClick={() => seekBy(1)}>
                                    <Icon className={styles['icon']} name={'skip-forward'} />
                                    <span className={styles['seconds']}>{seconds}</span>
                                </button>
                            </div>
                        </>
                        : null
                }
                {error ? <div className={styles['error']}>{error}</div> : null}
                <div className={styles['actions']}>
                    {
                        connecting ?
                            <button className={styles['action']} onClick={onStop}>{t('CAST_CANCEL')}</button>
                            : failed ?
                                <>
                                    <button className={classNames(styles['action'], styles['primary'])} onClick={onOpenSheet}>{t('CAST_NOT_RIGHT')}</button>
                                    <button className={styles['action']} onClick={onPlayHere}>{t('CAST_BACK_HERE_SHORT')}</button>
                                </>
                                :
                                <>
                                    <button className={styles['action']} onMouseDown={keepSubtitles} onClick={onSubtitles}>
                                        <Icon className={styles['icon']} name={'subtitles'} />{t('SUBTITLES')}
                                    </button>
                                    <button className={styles['action']} onClick={onStop}>
                                        <span className={styles['square']} />{t('CAST_STOP')}
                                    </button>
                                </>
                    }
                </div>
                {!connecting && !failed ? <button className={styles['another']} onClick={onOpenSheet}>{t('CAST_NOT_RIGHT')}</button> : null}
            </div>
        </div>
    );
};

export default CastController;
