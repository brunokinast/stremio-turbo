// Copyright (C) 2017-2026 Smart code 203358507

// What the controller shows (CastController's view), for a TV the engine
// casts to and for the app's own second screen.

import type { CastSession } from 'stremio/engine/generated';
import { castErrorKey } from './castHelp';
import type { CastView } from './CastController';

type T = (key: string, options?: Record<string, unknown>) => string;

const castView = (session: CastSession, t: T): CastView => {
    const st = session.status;
    const failed = st === 'failed' || st === 'taken';
    const state: CastView['state'] = st === 'failed' || st === 'taken' ? 'failed' : st === 'ended' || st === 'stopped' || st === 'stopped_on_tv' ? 'paused' : st;
    const name = session.name;
    const heading = state === 'connecting' ? t('CAST_CONNECTING_TO', { name })
        : failed ? t('CAST_FAILED_ON', { name })
            : state === 'paused' ? t('CAST_PAUSED_ON', { name })
                : t('CAST_PLAYING_ON', { name });
    const way = t(`CAST_WAY_${session.kind.toUpperCase()}`);
    const line = state === 'connecting' ? (session.address ? t('CAST_BROWSER_HOWTO') : t('CAST_CONNECTING_WAIT'))
        : session.status === 'taken' ? t('CAST_TAKEN', { name })
            : failed ? t(castErrorKey(session.error ?? 'failed'))
                : state === 'buffering' ? `${way} · ${t('CAST_BUFFERING')}`
                    : way;
    // What the TV gets, and why when it isn't the original (named: an
    // automatic choice), and what it won't show (HLG's HDR).
    const format = !failed && session.format && session.format !== 'original' ?
        t(session.formatReason ? `CAST_REASON_${session.formatReason.toUpperCase()}` : `CAST_FORMAT_${session.format.toUpperCase().replace(/-/g, '_')}`)
        : null;
    const notice = !failed && session.notice ? t(`CAST_NOTICE_${session.notice.toUpperCase()}`) : null;
    const note = [format, notice].filter(Boolean).join(' ') || null;
    return {
        state, heading, line, note,
        address: session.address ? session.address.replace(/^https?:\/\//, '').replace(/\/$/, '') : null,
        position: session.position, duration: session.duration,
        stopLabel: t('CAST_STOP'),
        volume: session.volume ?? null,
        muted: session.muted ?? false,
    };
};

type Screen = { name: string, hdr: boolean };

// The app's own player on a second screen: the local player's state, and
// whether the TV gets HDR (Smart View sends SDR).
const screenView = (screen: Screen, paused: boolean | null, timeMs: number | null, durationMs: number | null, t: T): CastView => ({
    state: paused === false ? 'playing' : 'paused',
    heading: t('CAST_MIRRORING_TO', { name: screen.name }),
    line: t('CAST_SCREEN_LINE'),
    note: screen.hdr ? null : t('CAST_SCREEN_SDR'),
    position: (timeMs ?? 0) / 1000,
    duration: (durationMs ?? 0) / 1000,
    stopLabel: t('CAST_BACK_HERE_SHORT'),
});

export { castView, screenView };
export type { Screen };
