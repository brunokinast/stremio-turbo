// Copyright (C) 2017-2026 Smart code 203358507

// The cast on every screen but the player: what plays, on which TV or second
// screen and where, with play/pause and stop. Tapping it opens the parked
// player again (parking.ts). One bar for every cast: a TV the engine casts
// to and the app's own second screen (Smart View, HDMI).

import React, { useCallback } from 'react';
import { useLocation, useNavigate } from 'react-router';
import { useTranslation } from 'react-i18next';
import classNames from 'classnames';
import Icon from '@stremio/stremio-icons/react';
import { useParking } from './parking';
import { formatTime } from './castHelp';
import styles from './CastMiniBar.less';

const CastMiniBar = () => {
    const { t } = useTranslation();
    const navigate = useNavigate();
    const location = useLocation();
    const { parked } = useParking();
    const playerShown = parked !== null && `#${location.pathname}${location.search}` === parked.href;

    const open = useCallback(() => {
        if (parked) navigate(parked.href.slice(1));
    }, [parked, navigate]);
    const playPause = useCallback((e: React.MouseEvent) => {
        e.stopPropagation();
        parked?.onPlayPause();
    }, [parked]);
    const stop = useCallback((e: React.MouseEvent) => {
        e.stopPropagation();
        parked?.onStop();
    }, [parked]);

    if (parked === null || playerShown) return null;
    const { view } = parked;
    const paused = view.state === 'paused';
    return (
        <div className={styles['cast-mini-bar']} onClick={open}>
            <button className={styles['open']} aria-label={t('CAST_MINI_OPEN', { title: parked.title })} onClick={(e) => { e.stopPropagation(); open(); }}>
                {parked.poster ? <img className={styles['poster']} src={parked.poster} alt={''} /> : <div className={styles['poster']} />}
                <div className={styles['text']}>
                    <div className={styles['title']}>{parked.title}</div>
                    <div className={styles['where']}>
                        <span className={styles['name']}>{view.heading}</span>
                        {view.position > 0 ? <span className={styles['time']}>&nbsp;· {formatTime(view.position)}</span> : null}
                    </div>
                </div>
            </button>
            <button className={styles['button']} aria-label={paused ? t('CAST_PLAY') : t('CAST_PAUSE')} onClick={playPause}>
                <Icon className={styles['icon']} name={paused ? 'play' : 'pause'} />
            </button>
            <button className={classNames(styles['button'], styles['stop'])} aria-label={view.stopLabel} onClick={stop}>
                <span className={styles['square']} />
            </button>
            {view.duration > 0 ? <div className={styles['progress']} style={{ width: `${Math.min(100, view.position / view.duration * 100)}%` }} /> : null}
        </div>
    );
};

export default CastMiniBar;
