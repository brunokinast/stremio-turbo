// Copyright (C) 2017-2026 Smart code 203358507

import React, { useCallback, useEffect, useRef, useState } from 'react';
import { useTranslation } from 'react-i18next';
import classNames from 'classnames';
import Icon from '@stremio/stremio-icons/react';
import Button from 'stremio/components/Button';
import ProgressBar from 'stremio/components/ProgressBar';
import StreamCard from 'stremio/routes/Details/Streams/Stream';
import { LISTED_SEEDERS, WEAK_SEEDERS } from './groupByQuality';
import type { RankedSource, RankedTier } from './groupByQuality';
import type { Candidate } from './picker';
import type { Picking } from './useSmartPlay';
import type { EpisodeDownloadState } from './useEpisodeDownload';
import styles from './QualityRows.less';
import { gb, times, UNKNOWN } from './format';
import { MARGIN } from './health';

// A race row's speed bar is full at this many times the speed playback needs.
const RACE_BAR_FULL = 3;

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
    // Manual downloads: the episode's record or race, and the
    // actions; absent where downloads aren't offered.
    episodeDownload?: EpisodeDownloadState | null,
};

const QualityRows = ({ tiers, settled, remembered, picking, videoId, videoReleased, canMarkWatched, playerType, onPlay, onPlayLeader, onCancel, episodeDownload = null }: Props) => {
    const { t } = useTranslation();
    const [expanded, setExpanded] = useState<string | null>(null);
    // A race started from elsewhere (Resume, at the page's top on a phone) brings its panel into view.
    const racingRef = useRef<HTMLDivElement>(null);
    const isRacing = picking !== null;
    useEffect(() => {
        if (isRacing) racingRef.current?.scrollIntoView({ behavior: 'smooth', block: 'nearest' });
    }, [isRacing]);

    // A quality row's download control, in a column of its own on every row
    // (so the play buttons stay aligned): ⬇ races this tier and keeps the
    // fastest. A tier on disk, or an episode already downloading or being
    // chosen, leaves it empty (downloads are managed on the Downloads screen).
    const renderDownload = (tier: RankedTier) => {
        if (episodeDownload === null) {
            return null;
        }
        const { record, racing } = episodeDownload;
        if (tier.disk !== null || record !== null || racing !== null) {
            return <div className={styles['download-cell']} />;
        }
        return (
            <Button className={styles['download']} title={t('SMART_PLAY_MANUAL_DOWNLOAD_HINT', { quality: tier.label })} onClick={() => episodeDownload.download(tier.key)}>
                <Icon className={styles['icon']} name={'download'} />
            </Button>
        );
    };

    // What the row says in place of its live count while this episode is
    // being chosen or downloaded from it.
    const downloadStatus = (tier: RankedTier) => {
        if (episodeDownload === null || tier.disk !== null) {
            return null;
        }
        const { record, racing } = episodeDownload;
        if (record !== null && tier.sources.some((source) => source.infoHash === record.infoHash && source.fileIdx === record.fileIdx)) {
            const percent = Math.floor(100 * record.bytesCompleted / Math.max(1, record.size));
            return (
                <span className={styles['download-status']} title={t('SMART_PLAY_MANUAL_RECORD_HINT')}>
                    <Icon className={styles['download-status-icon']} name={'download'} />
                    {record.state === 'paused' ? t('SMART_PLAY_DOWNLOAD_PAUSED') : t('SMART_PLAY_DOWNLOAD_PERCENT', { percent })}
                </span>
            );
        }
        if (racing !== null && racing.tierKey === tier.key) {
            return <span className={classNames(styles['download-status'], styles['checking'])}>{t('SMART_PLAY_MANUAL_CHOOSING')}</span>;
        }
        return null;
    };

    // A source card's ⬇: keeps exactly that source (no race).
    const renderSourceDownload = (tier: RankedTier, source: RankedSource) => {
        if (episodeDownload === null || source.onDisk !== null || source.fileIdx === null || episodeDownload.record !== null || episodeDownload.racing !== null) {
            return null;
        }
        return (
            <Button className={styles['source-download']} title={t('SMART_PLAY_MANUAL_SOURCE_HINT')} onClick={() => episodeDownload.downloadSource(source, tier.key)}>
                <Icon className={styles['icon']} name={'download'} />
            </Button>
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

    const timesX = (ratio: number | null) => ratio === null ? UNKNOWN : `${times(ratio)}×`;

    // One candidate of the step being tested: how many times the speed it
    // needs it downloads (or what it's waiting for), short for the row and in
    // full for its tooltip.
    const candidateStatus = (candidate: Candidate) => {
        if (candidate.need === 0) {
            return { short: t('SMART_PLAY_DOWNLOAD_ON_DISK'), full: t('SMART_PLAY_DOWNLOAD_ON_DISK') };
        }
        if (candidate.ratio === null) {
            return { short: t('SMART_PLAY_DOWNLOADS_CONNECTING'), full: t('SMART_PLAY_DOWNLOADS_CONNECTING') };
        }
        const full = candidate.live ? t('SMART_PLAY_CANDIDATE_HEALTH', { ratio: timesX(candidate.ratio) }) : t('SMART_PLAY_CANDIDATE_REMEMBERED', { ratio: timesX(candidate.ratio) });
        // A remembered rate says so: it isn't this play's measurement.
        return { short: candidate.live ? timesX(candidate.ratio) : full, full };
    };

    // The candidate's speed against what playback needs, as a bar: full at
    // RACE_BAR_FULL times, with a tick at the health margin.
    const renderRaceBar = (candidate: Candidate) => {
        const ratio = candidate.need === 0 ? RACE_BAR_FULL : candidate.ratio;
        const fill = ratio === null ? 0 : Math.min(1, ratio / RACE_BAR_FULL);
        const healthy = ratio !== null && ratio >= MARGIN;
        return (
            <span className={styles['race-bar']}>
                <span className={classNames(styles['race-fill'], { [styles['healthy']]: healthy, [styles['remembered']]: !candidate.live })} style={{ width: `${(fill * 100).toFixed(1)}%` }} />
                <span className={styles['race-tick']} style={{ left: `${(MARGIN / RACE_BAR_FULL * 100).toFixed(1)}%` }} title={t('SMART_PLAY_RACE_MARGIN', { ratio: `${times(MARGIN)}×` })} />
            </span>
        );
    };

    if (picking !== null) {
        const progress = picking.progress;
        const steps = progress?.steps ?? [];
        const passed = steps.filter(({ result }) => result === 'too-slow');
        const current = steps.filter(({ result }) => result !== 'too-slow');
        return (
            <div ref={racingRef} className={styles['racing']} role={'status'}>
                <div className={styles['racing-label']}>{t('SMART_PLAY_FINDING', { quality: picking.label })}</div>
                <div className={styles['racing-line']} />
                <div className={styles['steps']}>
                    {
                        passed.length > 0 ?
                            <div className={styles['passed']}>
                                {passed.map(({ step, best }) => `${step.label} · ${t('SMART_PLAY_STEP_TOO_SLOW', { ratio: timesX(best) })}`).join('  →  ')}
                            </div>
                            :
                            null
                    }
                    {
                        current.map(({ step, result, best }, index) => (
                            <div key={step.key + index} className={classNames(styles['step'], styles[result])}>
                                <div className={styles['step-head']}>
                                    <span className={styles['step-label']}>{step.label}</span>
                                    <span className={styles['step-result']}>
                                        {
                                            result === 'testing' ? t('SMART_PLAY_STEP_TESTING') : t('SMART_PLAY_STEP_HEALTHY', { ratio: timesX(best) })
                                        }
                                    </span>
                                </div>
                                {
                                    result === 'testing' && progress !== null ?
                                        <div className={styles['racers']}>
                                            {
                                                progress.candidates.map((candidate) => {
                                                    const status = candidateStatus(candidate);
                                                    return (
                                                        <div key={`${candidate.source.infoHash}:${candidate.source.fileIdx}`} className={classNames(styles['racer'], { [styles['leader']]: progress.leader === candidate })} title={status.full}>
                                                            <span className={styles['racer-size']}>{candidate.source.size !== null ? `${gb(candidate.source.size)} GB` : UNKNOWN}</span>
                                                            <span className={styles['racer-seeders']}>{candidate.need === 0 ? null : renderSeeders(candidate.source.seeders)}</span>
                                                            {renderRaceBar(candidate)}
                                                            <span className={classNames(styles['racer-status'], { [styles['pending']]: candidate.ratio === null && candidate.need !== 0 })}>{status.short}</span>
                                                        </div>
                                                    );
                                                })
                                            }
                                        </div>
                                        :
                                        null
                                }
                            </div>
                        ))
                    }
                </div>
                <div className={styles['racing-buttons']}>
                    {
                        progress?.leader ?
                            <Button className={styles['racing-lead']} onClick={onPlayLeader}>{t('SMART_PLAY_PLAY_LEADER')}</Button>
                            :
                            null
                    }
                    <Button className={styles['racing-cancel']} onClick={onCancel}>{t('SMART_PLAY_CANCEL')}</Button>
                </div>
            </div>
        );
    }

    return (
        <div className={styles['quality-rows']}>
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
                                {tier.disk !== null && tier.disk.onDisk !== null ? renderOnDisk(tier.disk.onDisk) : downloadStatus(tier) ?? renderSeeders(tier.best)}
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
