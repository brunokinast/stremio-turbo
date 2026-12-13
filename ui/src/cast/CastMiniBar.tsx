// Copyright (C) 2017-2026 Smart code 203358507

// The cast on every screen but the player: what plays, on which TV and where,
// with pause and stop. Tapping it opens the player (the controller).

import React, { useCallback } from 'react';
import { useTranslation } from 'react-i18next';
import classNames from 'classnames';
import Icon from '@stremio/stremio-icons/react';
import { useEngineUrl } from 'stremio/engine';
import { useCastKeep } from './castKeep';
import { castPause, castPlay, castStop, isLive, useCastSession } from './useCast';
import { formatTime } from './castHelp';
import styles from './CastMiniBar.less';

const CastMiniBar = () => {
    const { t } = useTranslation();
    const baseUrl = useEngineUrl();
    const { kept, playerOpen } = useCastKeep();
    const session = useCastSession();
    const live = kept !== null && isLive(session) && session.source === kept.source ? session : null;

    const open = useCallback(() => {
        if (kept) window.location.href = kept.href;
    }, [kept]);
    const playPause = useCallback((e: React.MouseEvent) => {
        e.stopPropagation();
        if (!baseUrl || !live) return;
        (live.status === 'paused' ? castPlay : castPause)(baseUrl, live.deviceId).catch(() => undefined);
    }, [baseUrl, live]);
    const stop = useCallback((e: React.MouseEvent) => {
        e.stopPropagation();
        if (baseUrl && live) castStop(baseUrl, live.deviceId).catch(() => undefined);
    }, [baseUrl, live]);

    if (playerOpen || kept === null || live === null) return null;
    const time = formatTime(live.position);
    return (
        <div className={styles['cast-mini-bar']} role={'button'} tabIndex={0} onClick={open} onKeyDown={(e) => e.key === 'Enter' && open()}>
            {kept.poster ? <img className={styles['poster']} src={kept.poster} alt={''} /> : <div className={styles['poster']} />}
            <div className={styles['text']}>
                <div className={styles['title']}>{kept.title}</div>
                <div className={styles['where']}>
                    <span className={styles['name']}>{t(live.status === 'paused' ? 'CAST_PAUSED_ON' : 'CAST_PLAYING_ON', { name: live.name })}</span>
                    <span className={styles['time']}>&nbsp;· {time}</span>
                </div>
            </div>
            <button className={styles['button']} aria-label={live.status === 'paused' ? 'Play' : 'Pause'} onClick={playPause}>
                <Icon className={styles['icon']} name={live.status === 'paused' ? 'play' : 'pause'} />
            </button>
            <button className={classNames(styles['button'], styles['stop'])} aria-label={t('CAST_STOP')} onClick={stop}>
                <span className={styles['square']} />
            </button>
            {live.duration > 0 ? <div className={styles['progress']} style={{ width: `${Math.min(100, live.position / live.duration * 100)}%` }} /> : null}
        </div>
    );
};

export default CastMiniBar;
