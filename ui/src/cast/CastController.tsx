// Copyright (C) 2017-2026 Smart code 203358507

// The player while its video plays elsewhere (docs/roadmap/casting-cleanup/
// part-2.md): on a TV the engine casts to, or on the app's own second screen
// (Smart View, HDMI). Which screen and how, the position, play/pause,
// ±seconds, seek, subtitles and Stop. The same screen says when a TV is still
// connecting (Cancel; the address to type for the TV's browser) and why it
// failed (another way, or play here). castView / screenView build it.

import React, { useEffect, useRef, useState } from 'react';
import { useTranslation } from 'react-i18next';
import classNames from 'classnames';
import Icon from '@stremio/stremio-icons/react';
import { formatTime } from './castHelp';
import styles from './CastController.less';

type View = {
    state: 'connecting' | 'playing' | 'paused' | 'buffering' | 'failed',
    heading: string,
    // how it plays, or why it failed
    line: string,
    // a second line: the converted copy, the SDR notice
    note?: string | null,
    // what to type in the TV's browser while connecting
    address?: string | null,
    // seconds
    position: number,
    duration: number,
    stopLabel: string,
    // the TV's own volume, 0-100 (null: the TV doesn't take it from the app)
    volume?: number | null,
    muted?: boolean,
};

type Props = {
    className?: string,
    view: View,
    title: string,
    artwork: string | null,
    background: string | null,
    seconds: number,
    // a command's failure, shown under the buttons
    error?: string | null,
    onBack: () => void,
    onOpenSheet: () => void,
    onSubtitles: () => void,
    onPlayPause: () => void,
    // to this position, in seconds
    onSeek: (seconds: number) => void,
    // Stop, Cancel or "Back to this phone": the player takes the video back
    onStop: () => void,
    // a failed cast: play here instead
    onPlayHere?: () => void,
    // what the TV shows of the subtitle picked here, when not that one
    subtitlesNote?: string | null,
    // the TV's volume and mute (DLNA TVs)
    onVolume?: (volume: number) => void,
    onMute?: (muted: boolean) => void,
    // a failed cast: copy what the attempt did, to paste in a message
    onCopyReport?: () => void,
};

const VOLUME_STEP = 3;

const stopEvent = (event: React.SyntheticEvent) => event.stopPropagation();
// The player closes its menus on mousedown, except the one a button toggles.
const keepSheet = (event: React.MouseEvent) => {
    (event.nativeEvent as MouseEvent & { castDevicesMenuClosePrevented?: boolean }).castDevicesMenuClosePrevented = true;
};
const keepSubtitles = (event: React.MouseEvent) => {
    (event.nativeEvent as MouseEvent & { subtitlesMenuClosePrevented?: boolean }).subtitlesMenuClosePrevented = true;
};

const CastController = ({ className, view, title, artwork, background, seconds, error, onBack, onOpenSheet, onSubtitles, onPlayPause, onSeek, onStop, onPlayHere, subtitlesNote, onVolume, onMute, onCopyReport }: Props) => {
    const { t } = useTranslation();
    const [drag, setDrag] = useState<number | null>(null);
    const commitSeek = () => {
        if (drag !== null) onSeek(drag);
        setDrag(null);
    };
    // Taps faster than the TV answers add up: each step goes from the last
    // one asked, until the TV reports a new value (review L6).
    const asked = useRef<{ position: number | null, volume: number | null }>({ position: null, volume: null });
    useEffect(() => {
        asked.current.position = null;
    }, [view.position]);
    useEffect(() => {
        asked.current.volume = null;
    }, [view.volume]);
    const seekBy = (delta: number) => {
        const to = Math.max(0, (asked.current.position ?? view.position) + delta);
        asked.current.position = to;
        onSeek(to);
    };
    const volumeBy = (delta: number) => {
        const to = Math.max(0, Math.min(100, (asked.current.volume ?? view.volume ?? 0) + delta));
        asked.current.volume = to;
        onVolume?.(to);
    };
    const failed = view.state === 'failed';
    const connecting = view.state === 'connecting';
    const position = drag ?? view.position;
    const max = Math.max(1, view.duration);

    return (
        <div className={classNames(className, styles['cast-controller'])} onClick={stopEvent} onDoubleClick={stopEvent} onPointerDown={stopEvent} onTouchEnd={stopEvent}>
            {background ? <div className={styles['backdrop']} style={{ backgroundImage: `url("${background}")` }} /> : null}
            <div className={styles['top']}>
                <button className={styles['icon-button']} aria-label={t('CAST_BACK')} onClick={onBack}>
                    <Icon className={styles['icon']} name={'chevron-back'} />
                </button>
                <div className={styles['title']}>{title}</div>
                <button className={classNames(styles['icon-button'], styles['casting'])} aria-label={t('CAST_SHEET_TITLE')} onMouseDown={keepSheet} onClick={onOpenSheet}>
                    <Icon className={styles['icon']} name={'cast'} />
                </button>
            </div>
            <div className={styles['body']}>
                {artwork ? <img className={styles['artwork']} src={artwork} alt={''} /> : null}
                <div className={styles['panel']}>
                    <div className={classNames(styles['status'], { [styles['failed']]: failed })}>{view.heading}</div>
                    {connecting && view.address ? <div className={styles['address']}>{view.address}</div> : null}
                    <div className={styles['line']}>{connecting ? <span className={styles['spinner']} /> : null}{view.line}</div>
                    {view.note ? <div className={styles['format']}>{view.note}</div> : null}
                    {
                        !connecting && !failed ?
                            <>
                                <div className={styles['progress']}>
                                    <span className={styles['time']}>{formatTime(position)}</span>
                                    <input
                                        className={styles['bar']}
                                        type={'range'}
                                        min={0}
                                        max={max}
                                        step={1}
                                        value={view.duration > 0 ? Math.min(position, max) : 0}
                                        disabled={view.duration <= 0}
                                        style={{ '--fill': `${view.duration > 0 ? position / view.duration * 100 : 0}%` } as React.CSSProperties}
                                        onChange={(e) => setDrag(Number(e.target.value))}
                                        onPointerUp={commitSeek}
                                        onKeyUp={commitSeek}
                                    />
                                    <span className={styles['time']}>{view.duration > 0 ? formatTime(view.duration) : '--:--'}</span>
                                </div>
                                <div className={styles['buttons']}>
                                    <button className={styles['seek']} aria-label={t('CAST_SKIP_BACK', { seconds })} onClick={() => seekBy(-seconds)}>
                                        <Icon className={styles['icon']} name={'skip-back'} />
                                        <span className={styles['seconds']}>{seconds}</span>
                                    </button>
                                    <button className={styles['play']} aria-label={view.state === 'paused' ? t('CAST_PLAY') : t('CAST_PAUSE')} onClick={onPlayPause}>
                                        <Icon className={styles['icon']} name={view.state === 'paused' ? 'play' : 'pause'} />
                                    </button>
                                    <button className={styles['seek']} aria-label={t('CAST_SKIP_FORWARD', { seconds })} onClick={() => seekBy(seconds)}>
                                        <Icon className={styles['icon']} name={'skip-forward'} />
                                        <span className={styles['seconds']}>{seconds}</span>
                                    </button>
                                </div>
                            </>
                            : null
                    }
                    {!connecting && !failed && subtitlesNote ? <div className={styles['format']}>{subtitlesNote}</div> : null}
                    {
                        !connecting && !failed && typeof view.volume === 'number' && onVolume && onMute ?
                            <div className={styles['volume']}>
                                <button className={styles['volume-button']} aria-label={t('CAST_VOLUME_DOWN')} onClick={() => volumeBy(-VOLUME_STEP)}>
                                    <Icon className={styles['icon']} name={'volume-low'} />
                                </button>
                                <button className={styles['volume-level']} aria-label={view.muted ? t('CAST_UNMUTE') : t('CAST_MUTE')} title={t('CAST_VOLUME')} onClick={() => onMute(!view.muted)}>
                                    <Icon className={styles['icon']} name={view.muted ? 'volume-mute' : 'volume-medium'} />
                                    <span>{view.muted ? '—' : view.volume}</span>
                                </button>
                                <button className={styles['volume-button']} aria-label={t('CAST_VOLUME_UP')} onClick={() => volumeBy(VOLUME_STEP)}>
                                    <Icon className={styles['icon']} name={'volume-high'} />
                                </button>
                            </div>
                            : null
                    }
                    {error ? <div className={styles['error']}>{error}</div> : null}
                    <div className={styles['actions']}>
                        {
                            connecting ?
                                <button className={styles['action']} onClick={onStop}>{t('CAST_CANCEL')}</button>
                                : failed ?
                                    <>
                                        <button className={classNames(styles['action'], styles['primary'])} onMouseDown={keepSheet} onClick={onOpenSheet}>{t('CAST_NOT_RIGHT')}</button>
                                        {onPlayHere ? <button className={styles['action']} onClick={onPlayHere}>{t('CAST_BACK_HERE_SHORT')}</button> : null}
                                        {onCopyReport ? <button className={styles['action']} onClick={onCopyReport}>{t('CAST_COPY_REPORT')}</button> : null}
                                    </>
                                    :
                                    <>
                                        <button className={styles['action']} onMouseDown={keepSubtitles} onClick={onSubtitles}>
                                            <Icon className={styles['icon']} name={'subtitles'} />{t('SUBTITLES')}
                                        </button>
                                        <button className={styles['action']} onClick={onStop}>
                                            <span className={styles['square']} />{view.stopLabel}
                                        </button>
                                    </>
                        }
                    </div>
                    {!connecting && !failed ? <button className={styles['another']} onMouseDown={keepSheet} onClick={onOpenSheet}>{t('CAST_NOT_RIGHT')}</button> : null}
                </div>
            </div>
        </div>
    );
};

export default CastController;
export type { View as CastView };
