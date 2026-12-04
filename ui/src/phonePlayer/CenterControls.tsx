// Copyright (C) 2017-2026 Smart code 203358507

// The touch player's centre: big play/pause with seek back and forward beside
// it, shown with the other controls on touch screens (CSS: coarse pointers
// only), plus the "-10 s" / "+10 s" ripple of double taps.

import React from 'react';
import classNames from 'classnames';
import Icon from '@stremio/stremio-icons/react';
import type { Ripple } from './useTouchTaps';
import styles from './CenterControls.less';

type Props = {
    className?: string,
    paused: boolean | null,
    hidden: boolean,
    seconds: number,
    ripple: Ripple,
    onPlayPause: () => void,
    onSeek: (side: -1 | 1) => void,
};

// A press on a button isn't a tap on the picture. Only the buttons take touches: the row
// between them lets taps and pinches through to the player.
const stop = (event: React.SyntheticEvent) => event.stopPropagation();

const CenterControls = ({ className, paused, hidden, seconds, ripple, onPlayPause, onSeek }: Props) => (
    <div className={classNames(className, styles['center-controls'])}>
        <div className={classNames(styles['buttons'], { [styles['hidden']]: hidden })}>
            <button className={styles['seek']} onMouseDown={stop} onPointerDown={stop} onClick={() => onSeek(-1)} aria-label={`-${seconds} s`}>
                <Icon className={styles['icon']} name={'skip-back'} />
                <span className={styles['seconds']}>{seconds}</span>
            </button>
            <button className={styles['play']} onMouseDown={stop} onPointerDown={stop} onClick={onPlayPause} disabled={paused === null}>
                <Icon className={styles['icon']} name={paused === false ? 'pause' : 'play'} />
            </button>
            <button className={styles['seek']} onMouseDown={stop} onPointerDown={stop} onClick={() => onSeek(1)} aria-label={`+${seconds} s`}>
                <Icon className={styles['icon']} name={'skip-forward'} />
                <span className={styles['seconds']}>{seconds}</span>
            </button>
        </div>
        {
            ripple !== null ?
                <div key={ripple.key} className={classNames(styles['ripple'], ripple.side < 0 ? styles['left'] : styles['right'])}>
                    {ripple.side < 0 ? '−' : '+'}{ripple.count * seconds} s
                </div>
                :
                null
        }
    </div>
);

export default CenterControls;
