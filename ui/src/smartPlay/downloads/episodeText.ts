// Copyright (C) 2017-2026 Smart code 203358507

// An episode's download in a few words (the episode list's chip, the
// season's breakdown, the streams page's banner): one wording for each state
// everywhere.

import type { TFunction } from 'i18next';
import type { EpisodeDownload } from 'stremio/engine';

const percentOf = (e: EpisodeDownload) => Math.floor(100 * e.bytesCompleted / Math.max(1, e.size));

// "42% · 3.1 MB/s · 12 min left", "Paused", "On disk"…
const episodeShort = (t: TFunction, e: EpisodeDownload): string => {
    switch (e.state) {
        case 'choosing':
            return t('SMART_PLAY_SHORT_CHOOSING');
        case 'downloading':
            return e.rate !== undefined && e.rate > 0 && e.eta !== undefined ?
                t('SMART_PLAY_DOWNLOAD_PROGRESS', { percent: percentOf(e), rate: (e.rate / 1e6).toFixed(1), minutes: Math.max(1, Math.round(e.eta / 60)) })
                :
                t('SMART_PLAY_DOWNLOAD_PERCENT', { percent: percentOf(e) });
        case 'waiting':
            return `${t('SMART_PLAY_DOWNLOAD_PERCENT', { percent: percentOf(e) })} · ${t('SMART_PLAY_SHORT_WAITING')}`;
        case 'paused':
            return t('SMART_PLAY_DOWNLOAD_PAUSED');
        case 'stuck':
            return `${t('SMART_PLAY_DOWNLOAD_PERCENT', { percent: percentOf(e) })} · ${t('SMART_PLAY_SHORT_STUCK')}`;
        case 'failed':
            return t('SMART_PLAY_SHORT_FAILED');
        case 'done':
            return t('SMART_PLAY_DOWNLOAD_ON_DISK');
    }
    return '';
};

// The banner's sentence: what's happening, in full.
const episodeLong = (t: TFunction, e: EpisodeDownload): string => {
    const quality = e.quality ?? '';
    switch (e.state) {
        case 'choosing':
            return t('SMART_PLAY_EPISODE_CHOOSING_OTHER');
        case 'downloading':
            return quality !== '' ? t('SMART_PLAY_EPISODE_DOWNLOADING', { quality }) : t('SMART_PLAY_EPISODE_DOWNLOADING_ANY');
        case 'waiting':
            return t('SMART_PLAY_EPISODE_WAITING');
        case 'paused':
            return e.reason === 'disk' ? t('SMART_PLAY_EPISODE_PAUSED_DISK') : t('SMART_PLAY_EPISODE_PAUSED');
        case 'stuck':
            return t('SMART_PLAY_EPISODE_STUCK');
        case 'failed':
            return t('SMART_PLAY_EPISODE_FAILED', { quality, reason: t(`SMART_PLAY_REASON_${e.reason ?? 'keep_failed'}`) });
        case 'done':
            return quality !== '' ? t('SMART_PLAY_EPISODE_DONE', { quality }) : t('SMART_PLAY_DOWNLOAD_ON_DISK');
    }
    return '';
};

// A failed download beside a copy, in full.
const failureLong = (t: TFunction, f: NonNullable<EpisodeDownload['failure']>): string =>
    t('SMART_PLAY_EPISODE_FAILED', { quality: f.quality ?? '', reason: t(`SMART_PLAY_REASON_${f.reason}`) });

// Moving: choosing or fetching (the nav badge, the season's progress).
const isMoving = (e: EpisodeDownload) => e.state === 'choosing' || e.state === 'downloading' || e.state === 'waiting';

export { episodeShort, episodeLong, failureLong, isMoving, percentOf };
