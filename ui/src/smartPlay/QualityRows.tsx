// Copyright (C) 2017-2026 Smart code 203358507

import React, { useCallback, useState } from 'react';
import { useTranslation } from 'react-i18next';
import classNames from 'classnames';
import Icon from '@stremio/stremio-icons/react';
import Button from 'stremio/components/Button';
import ProgressBar from 'stremio/components/ProgressBar';
import StreamCard from 'stremio/routes/Details/Streams/Stream';
import { LISTED_SEEDERS, WEAK_SEEDERS } from './tiers';
import type { RankedSource, RankedTier } from './tiers';
import type { Picking } from './useSmartPlay';
import type { VideoDownloadControl } from './downloads/useVideoDownload';
import { downloadLong, downloadShort, failureLong } from './downloads/downloadText';
import RacePanel from './RacePanel';
import styles from './QualityRows.less';
import { gb } from './format';

type Props = {
    tiers: RankedTier[],
    // Every live count has come in; until then figures may still grow.
    settled: boolean,
    remembered: string | null,
    // The pick the user waits on (the loader), or null.
    picking: Picking | null,
    videoId?: string | null,
    videoReleased?: string | null,
    canMarkWatched: boolean,
    playerType: Settings['playerType'],
    onPlay: (tierKey: string) => void,
    onPlayLeader: () => void,
    onCancel: () => void,
    // The episode's download and its commands; absent where downloads
    // aren't offered.
    episode?: VideoDownloadControl | null,
};

const QualityRows = ({ tiers, settled, remembered, picking, videoId, videoReleased, canMarkWatched, playerType, onPlay, onPlayLeader, onCancel, episode = null }: Props) => {
    const { t } = useTranslation();
    const [expanded, setExpanded] = useState<string | null>(null);
    const download = episode?.download ?? null;
    // The tier the episode's download is from (its file among the tier's
    // sources, or its quality's label): that row offers no ⬇.
    const downloadTier = download === null ? null : tiers.find((tier) =>
        (download.file !== undefined && tier.sources.some((source) => source.infoHash === download.file?.infoHash && source.fileIdx === download.file?.fileIdx)) ||
        (download.quality !== undefined && tier.label === download.quality)) ?? null;
    const busy = download !== null && download.state === 'choosing';

    // A quality row's ⬇, in a column of its own on every row (so the play
    // buttons stay aligned): races this quality's sources and keeps the
    // fastest. None on a tier on disk, the download's own tier, or while
    // the episode chooses a source.
    const renderDownload = (tier: RankedTier) => {
        if (episode === null) {
            return null;
        }
        if (tier.disk !== null || busy || (downloadTier === tier && download?.state !== 'failed')) {
            return <div className={styles['download-cell']} />;
        }
        return (
            <Button className={styles['download']} title={t('SMART_PLAY_MANUAL_DOWNLOAD_HINT', { quality: tier.label })} onClick={() => episode.start(tier.key)}>
                <Icon className={styles['icon']} name={'download'} />
            </Button>
        );
    };

    // A source card's ⬇: keeps exactly that source (no race).
    const renderSourceDownload = (tier: RankedTier, source: RankedSource) => {
        const mine = download?.file !== undefined && download.file.infoHash === source.infoHash && download.file.fileIdx === source.fileIdx;
        if (episode === null || source.onDisk !== null || source.fileIdx === null || busy || mine) {
            return null;
        }
        return (
            <Button className={styles['source-download']} title={t('SMART_PLAY_MANUAL_SOURCE_HINT')} onClick={() => episode.startSource(source, tier.key)}>
                <Icon className={styles['icon']} name={'download'} />
            </Button>
        );
    };

    // The episode's download above the rows, whatever page it was started
    // from: what's happening, and what can be done about it.
    const renderBanner = () => {
        if (episode === null || download === null) {
            return null;
        }
        const retryTier = downloadTier ?? tiers.find((tier) => tier.label === download.quality) ?? null;
        const progress = download.state === 'downloading' || download.state === 'waiting' || download.state === 'stuck' || download.state === 'paused';
        return (
            <div className={classNames(styles['episode-download'], styles[download.state])} role={'status'}>
                <Icon className={styles['episode-download-icon']} name={'download'} />
                <div className={styles['episode-download-text']}>
                    <div className={styles['episode-download-title']}>{downloadLong(t, download)}</div>
                    {
                        progress ?
                            <div className={styles['episode-download-detail']}>
                                {downloadShort(t, download)}{download.size > 0 ? ` · ${gb(download.bytesCompleted)} / ${gb(download.size)} GB` : ''}
                            </div>
                            :
                            null
                    }
                    {download.blind ? <div className={styles['episode-download-note']}>{t('SMART_PLAY_EPISODE_BLIND')}</div> : null}
                    {download.copies > 1 ? <div className={styles['episode-download-note']}>{t('SMART_PLAY_EPISODE_COPIES', { count: download.copies })}</div> : null}
                    {
                        download.failure !== undefined ?
                            <div className={classNames(styles['episode-download-note'], styles['episode-download-failure'])}>
                                {failureLong(t, download.failure)}
                                <Button className={styles['episode-download-link']} onClick={episode.dismiss}>{t('SMART_PLAY_DISMISS')}</Button>
                            </div>
                            :
                            null
                    }
                    {progress ? <ProgressBar className={styles['episode-download-bar']} value={download.progress} /> : null}
                </div>
                <div className={styles['episode-download-actions']}>
                    {
                        download.state === 'failed' && retryTier !== null ?
                            <Button className={styles['episode-download-action']} onClick={() => episode.start(retryTier.key)}>{t('SMART_PLAY_RETRY')}</Button>
                            :
                            null
                    }
                    {
                        download.state === 'failed' ?
                            <Button className={styles['episode-download-action']} onClick={episode.dismiss}>{t('SMART_PLAY_DISMISS')}</Button>
                            :
                            download.state === 'choosing' ?
                                <Button className={styles['episode-download-action']} onClick={episode.cancel}>{t('SMART_PLAY_CANCEL')}</Button>
                                :
                                <Button className={styles['episode-download-action']} href={'#/downloads'}>{t('SMART_PLAY_EPISODE_MANAGE')}</Button>
                    }
                </div>
            </div>
        );
    };

    // Live count: a dot coloured by health (pulsing while counts are still
    // coming in) and the number; the tooltip spells it out.
    const renderSeeders = useCallback((seeders: number | null) => {
        const weak = seeders !== null && seeders < WEAK_SEEDERS;
        const title = [
            seeders !== null ? t('SMART_PLAY_SEEDERS', { count: seeders }) : t('SMART_PLAY_UNKNOWN'),
            weak ? t('SMART_PLAY_WEAK_HINT') : null,
            settled ? null : t('SMART_PLAY_CHECKING'),
        ].filter((part) => part !== null).join(' · ');
        return (
            <span className={styles['seeders']} title={title}>
                <span className={classNames(styles['dot'], { [styles['weak']]: weak, [styles['unknown']]: seeders === null, [styles['checking']]: !settled })} />
                {seeders !== null ? seeders : '–'}
            </span>
        );
    }, [settled, t]);

    // A file all on disk: it plays from there, so swarm figures don't matter
    // and it shows in place of them.
    const renderOnDisk = useCallback((size: number) => (
        <span className={styles['on-disk']} title={t('SMART_PLAY_ON_DISK_HINT', { size: gb(size) })}>
            <Icon className={styles['on-disk-icon']} name={'download'} />
            {t('SMART_PLAY_DOWNLOAD_ON_DISK')}
        </span>
    ), [t]);

    // A source card's description with the addon's (often stale) "👤 n"
    // replaced by our live count once known, or by "On disk".
    const renderDescription = useCallback((description: string, source: RankedSource) => {
        const live = source.onDisk !== null ? renderOnDisk(source.onDisk) : source.seeders !== null ? renderSeeders(source.seeders) : null;
        if (live === null) {
            return description;
        }
        const match = LISTED_SEEDERS.exec(description);
        if (match === null) {
            return source.onDisk !== null ? <React.Fragment><span className={styles['inline-seeders']}>{live}</span>{` ${description}`}</React.Fragment> : description;
        }
        return (
            <React.Fragment>
                {description.slice(0, match.index)}
                <span className={styles['inline-seeders']}>{live}</span>
                {description.slice(match.index + match[0].length)}
            </React.Fragment>
        );
    }, [renderSeeders, renderOnDisk]);

    if (picking !== null) {
        return <RacePanel race={picking.race} label={picking.label} outcome={'play'} renderSeeders={renderSeeders} onLeader={onPlayLeader} onCancel={onCancel} />;
    }
    // The episode's download choosing its source on this page's race.
    if (episode !== null && download !== null && download.state === 'choosing' && download.race !== undefined) {
        return <RacePanel race={download.race} label={download.race.label} outcome={'download'} renderSeeders={renderSeeders} onLeader={episode.leader} onCancel={episode.cancel} />;
    }

    return (
        <div className={styles['quality-rows']}>
            {renderBanner()}
            {
                tiers.map((tier) => (
                    <div key={tier.key} className={styles['tier']}>
                        <div className={styles['row']}>
                            <Button className={styles['play']} title={tier.label} onClick={() => onPlay(tier.key)}>
                                <div className={styles['label']}>{tier.label}</div>
                                {
                                    tier.key === remembered ?
                                        <div className={styles['flag']} title={t('SMART_PLAY_LAST_PLAYED_HINT')}>{t('SMART_PLAY_LAST_PLAYED')}</div>
                                        :
                                        null
                                }
                                {tier.disk !== null && tier.disk.onDisk !== null ? renderOnDisk(tier.disk.onDisk) : renderSeeders(tier.best)}
                                <div className={styles['play-icon']} aria-hidden={'true'}>
                                    <Icon className={styles['icon']} name={'play'} />
                                </div>
                            </Button>
                            {
                                tier.progress !== null ?
                                    <ProgressBar className={styles['progress']} value={tier.progress} />
                                    :
                                    null
                            }
                            {renderDownload(tier)}
                            <Button
                                className={styles['expand']}
                                title={t('SMART_PLAY_SOURCES')}
                                aria-expanded={expanded === tier.key}
                                onClick={() => setExpanded(expanded === tier.key ? null : tier.key)}
                            >
                                <Icon className={classNames(styles['icon'], { [styles['open']]: expanded === tier.key })} name={'caret-down'} />
                            </Button>
                        </div>
                        {
                            expanded === tier.key ?
                                <div className={styles['sources']}>
                                    {
                                        tier.sources.map((source) => (
                                            <div key={`${source.infoHash}:${source.fileIdx}`} className={styles['source']}>
                                                <StreamCard
                                                    stream={source.stream}
                                                    renderDescription={(description) => renderDescription(description, source)}
                                                    addonName={source.addonName}
                                                    videoId={videoId}
                                                    videoReleased={videoReleased}
                                                    canMarkWatched={canMarkWatched}
                                                    playerType={playerType}
                                                />
                                                {renderSourceDownload(tier, source)}
                                            </div>
                                        ))
                                    }
                                </div>
                                :
                                null
                        }
                    </div>
                ))
            }
        </div>
    );
};

export default QualityRows;
