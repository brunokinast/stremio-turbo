// Copyright (C) 2017-2026 Smart code 203358507

// "Download season": a button beside the season picker with the
// season's live status, opening a chooser of every quality the season's
// episodes offer. The chooser fills in as answers arrive: each episode's
// sources from the add-ons (qualities, sizes, step-downs), then live seeders,
// then, once a row's ⬇ is clicked, each episode's race. It opens as a
// popover by the button, and as a centered dialog when that doesn't fit.

import React, { useCallback, useEffect, useMemo, useState } from 'react';
import { useTranslation } from 'react-i18next';
import classNames from 'classnames';
import Icon from '@stremio/stremio-icons/react';
import Button from 'stremio/components/Button';
import ModalDialog from 'stremio/components/ModalDialog';
import { endSeason, videoKey, newId, putSeason, startJob, useVideoDownloads, useJobs, useSeasonView } from 'stremio/engine';
import type { DownloadJob, VideoDownload, SeasonRequest, SeasonRow } from 'stremio/engine';
import { WEAK_SEEDERS } from '../tiers';
import { useDownloads } from './downloads';
import { isMoving } from './downloadText';
import useEngineErrorToast from '../engineError';
import { getQuality } from '../settings/qualityMemory';
import styles from './SeasonDownload.less';
import { gb, stepDowns } from '../format';

// Free space kept spare after a download.
const SPARE = 10e9;
// The chooser's session stays alive while it's open.
const KEEPALIVE = 60000;

type Show = { id: string, type: string, name: string, poster: string | null };

type Props = {
    show: Show,
    season: number,
    // The season's episodes.
    videos: Video[],
};

// The engine's chooser for the season while the dialog is open: every
// aired episode's sources from the add-ons and their live seeders, planned
// into a row per quality.
const useSeasonChooser = (open: boolean, show: Show, season: number, videos: Video[]) => {
    const key = `${show.id}:${season}:${videos.map(({ id }) => id).join(',')}`;
    // eslint-disable-next-line react-hooks/exhaustive-deps
    const id = useMemo(() => open ? newId('s') : null, [open, key]);
    const request = useMemo((): SeasonRequest => ({
        show: { metaId: show.id, type: show.type, name: show.name, poster: show.poster ?? undefined },
        season,
        videos: videos.map((video) => ({ id: video.id, season: video.season ?? season, episode: video.episode ?? 0, title: video.title || undefined, unaired: video.upcoming })),
        // key stands for show, season and videos.
        // eslint-disable-next-line react-hooks/exhaustive-deps
    }), [key]);
    useEffect(() => {
        if (id === null) {
            return;
        }
        const send = () => putSeason(id, request).catch(() => undefined);
        send();
        const keepalive = setInterval(send, KEEPALIVE);
        return () => {
            clearInterval(keepalive);
            endSeason(id).catch(() => undefined);
        };
    }, [id, request]);
    return { id, view: useSeasonView(id) };
};

const SeasonDownload = ({ show, season, videos }: Props) => {
    const { t } = useTranslation();
    const [open, setOpen] = useState(false);
    const [expanded, setExpanded] = useState<string | null>(null);
    const { disk } = useDownloads();
    const episodes = useVideoDownloads();
    const showError = useEngineErrorToast();
    const jobs = useJobs();
    const { id: chooser, view } = useSeasonChooser(open, show, season, videos);
    const remembered = getQuality(show.id);
    const rows = view?.rows ?? [];
    const loading = view === null || view.loaded < view.total;
    const settled = view?.settled ?? false;

    // The season's episodes' downloads (the engine's reading of each).
    const seasonEpisodes = useMemo(() => videos
        .map((video) => episodes?.[videoKey(show.id, video.id)])
        .filter((e): e is VideoDownload => e !== undefined), [episodes, videos, show.id]);

    // This season's jobs, oldest first (ids start with their time).
    const seasonJobs = useMemo(() => Object.values(jobs ?? {})
        .filter((job) => job.kind === 'season' && job.metaId === show.id && job.season === season)
        .sort((a, b) => a.id.localeCompare(b.id)), [jobs, show.id, season]);
    const seasonJob = seasonJobs.find((job) => job.state === 'racing') ?? null;
    const lastJob = seasonJobs[seasonJobs.length - 1] ?? null;

    // The button's status: choosing, then progress over the season's
    // episodes.
    const aired = videos.filter((video) => !video.upcoming).length;
    const onDisk = seasonEpisodes.filter((e) => e.state === 'done').length;
    const moving = seasonEpisodes.filter(isMoving);
    const counted = seasonEpisodes.filter((e) => e.state !== 'failed' && e.size > 0);
    const percent = counted.length > 0 ?
        Math.floor(100 * counted.reduce((sum, e) => sum + e.bytesCompleted, 0) / Math.max(1, counted.reduce((sum, e) => sum + e.size, 0)))
        :
        0;
    const status = seasonJob !== null || seasonEpisodes.some((e) => e.state === 'choosing') ?
        t('SMART_PLAY_SEASON_CHOOSING')
        :
        aired > 0 && onDisk >= aired ?
            t('SMART_PLAY_SEASON_ON_DISK')
            :
            moving.length > 0 ?
                t('SMART_PLAY_SEASON_PROGRESS', { done: onDisk, total: aired, percent })
                :
                onDisk > 0 ?
                    t('SMART_PLAY_SEASON_PARTLY', { done: onDisk, total: aired })
                    :
                    t('SMART_PLAY_SEASON_DOWNLOAD');

    const close = useCallback(() => {
        setOpen(false);
        setExpanded(null);
    }, []);

    const download = useCallback((row: SeasonRow) => {
        if (chooser !== null && row.episodes.length > 0) {
            startJob(newId('j'), { kind: 'season', season: chooser, tier: row.key }).then(() => setExpanded(row.key), showError);
        }
    }, [chooser, showError]);

    const renderSeeders = (seeders: number | null) => (
        <span className={styles['seeders']}>
            <span className={classNames(styles['dot'], { [styles['weak']]: seeders !== null && seeders < WEAK_SEEDERS, [styles['unknown']]: seeders === null, [styles['checking']]: !settled })} />
            {seeders ?? '–'}
        </span>
    );

    const renderBreakdown = (row: SeasonRow, job: DownloadJob | null) => (
        <div className={styles['breakdown']}>
            {
                row.episodes.map((planned) => {
                    const ep = job?.videos.find((e) => e.videoId === planned.videoId) ?? null;
                    const shown = ep?.winner ?? planned.source;
                    const best = ep?.rate ?? 0;
                    return (
                        <div key={planned.videoId} className={classNames(styles['episode'], { [styles['stepped']]: planned.stepped })}>
                            <span className={styles['episode-number']}>{`E${planned.episode}`}</span>
                            <span className={styles['release']} title={shown?.release}>
                                {planned.stepped ? <span className={styles['episode-quality']}>{planned.label}</span> : null}
                                {shown?.release}
                            </span>
                            <span className={styles['episode-size']}>{shown?.size !== null && shown?.size !== undefined ? `${gb(shown.size)} GB` : '–'}</span>
                            <span className={styles['episode-state']}>
                                {
                                    ep === null ?
                                        renderSeeders(shown?.seeders ?? null)
                                        :
                                        ep.state === 'racing' ?
                                            <span className={styles['racing']}>{best > 0 ? t('SMART_PLAY_SEASON_RATE', { rate: (best / 1e6).toFixed(1) }) : t('SMART_PLAY_STEP_TESTING')}</span>
                                            :
                                            ep.state === 'queued' ?
                                                <span className={styles['queued']}>
                                                    <Icon className={styles['queued-icon']} name={'checkmark'} />
                                                    {t('SMART_PLAY_DOWNLOAD_QUEUED')}
                                                </span>
                                                :
                                                <span className={styles['failed']}>{t('SMART_PLAY_SEASON_NO_SOURCE')}</span>
                                }
                            </span>
                        </div>
                    );
                })
            }
        </div>
    );

    const renderRow = (row: SeasonRow) => {
        const job = lastJob !== null && lastJob.tier === row.key ? lastJob : null;
        const fits = disk === null || row.bytes + SPARE <= disk.free;
        const downs = stepDowns(row.episodes);
        const busy = seasonJob !== null;
        return (
            <div key={row.key} className={styles['row']}>
                <div className={styles['row-head']}>
                    <Button
                        className={styles['row-main']}
                        title={t('SMART_PLAY_SEASON_DETAILS')}
                        aria-expanded={expanded === row.key}
                        onClick={() => setExpanded(expanded === row.key ? null : row.key)}
                    >
                        <span className={styles['label']}>{row.label}</span>
                        {row.key === remembered ? <span className={styles['flag']}>{t('SMART_PLAY_LAST_PLAYED')}</span> : null}
                        <span className={styles['count']}>{t('SMART_PLAY_SEASON_EPISODES', { count: row.episodes.length })}</span>
                        <span className={classNames(styles['size'], { [styles['too-big']]: !fits })}>{`${gb(row.bytes)} GB`}</span>
                        {renderSeeders(row.weakest)}
                        <Icon className={classNames(styles['caret'], { [styles['open']]: expanded === row.key })} name={'caret-down'} />
                    </Button>
                    <Button
                        className={classNames(styles['download'], { [styles['disabled']]: !fits || busy || row.episodes.length === 0 })}
                        title={t('SMART_PLAY_SEASON_DOWNLOAD_HINT', { count: row.episodes.length, quality: row.label, size: gb(row.bytes) })}
                        disabled={!fits || busy || row.episodes.length === 0}
                        onClick={() => download(row)}
                    >
                        <Icon className={styles['icon']} name={'download'} />
                    </Button>
                </div>
                {
                    !fits && disk !== null ?
                        <div className={styles['no-space']}>{t('SMART_PLAY_SEASON_NO_SPACE', { size: gb(row.bytes), free: gb(disk.free), spare: gb(SPARE) })}</div>
                        :
                        null
                }
                {
                    downs.map((down) => (
                        <div key={down.label} className={styles['step-down']}>{t('SMART_PLAY_SEASON_STEPPED', { episodes: down.episodes, quality: down.label })}</div>
                    ))
                }
                {expanded === row.key ? renderBreakdown(row, job) : null}
            </div>
        );
    };

    const skipped = view?.skipped ?? { onDisk: 0, downloading: 0, unaired: 0 };
    const footer = [
        skipped.onDisk > 0 ? t('SMART_PLAY_SEASON_SKIP_ON_DISK', { count: skipped.onDisk }) : null,
        skipped.downloading > 0 ? t('SMART_PLAY_SEASON_SKIP_DOWNLOADING', { count: skipped.downloading }) : null,
        skipped.unaired > 0 ? t('SMART_PLAY_SEASON_SKIP_UNAIRED', { count: skipped.unaired }) : null,
        disk !== null ? t('SMART_PLAY_SEASON_FREE', { free: gb(disk.free) }) : null,
    ].filter((part) => part !== null).join(' · ');

    const content = (
        <React.Fragment>
            {
                loading ?
                    <div className={styles['loading']}>{t('SMART_PLAY_SEASON_LOADING', { loaded: view?.loaded ?? 0, total: view?.total ?? aired })}</div>
                    :
                    rows.length === 0 ?
                        <div className={styles['nothing']}>{t('SMART_PLAY_SEASON_NOTHING')}</div>
                        :
                        null
            }
            <div className={styles['rows']}>{rows.map(renderRow)}</div>
            {footer.length > 0 ? <div className={styles['footer']}>{footer}</div> : null}
        </React.Fragment>
    );

    return (
        <div className={styles['season-download']}>
            <Button
                className={classNames(styles['button'], { [styles['active']]: seasonJob !== null || moving.length > 0, [styles['done']]: aired > 0 && onDisk >= aired })}
                title={status === t('SMART_PLAY_SEASON_DOWNLOAD') ? t('SMART_PLAY_SEASON_HINT', { season }) : status}
                aria-expanded={open}
                onClick={() => (open ? close() : setOpen(true))}
            >
                <Icon className={styles['button-icon']} name={aired > 0 && onDisk >= aired ? 'checkmark' : 'download'} />
                <span className={classNames(styles['button-label'], { [styles['checking']]: seasonJob !== null })}>{status}</span>
            </Button>
            {
                open ?
                    <ModalDialog className={styles['dialog']} title={t('SMART_PLAY_SEASON_TITLE_SHOW', { name: show.name, season })} onCloseRequest={close}>
                        {content}
                    </ModalDialog>
                    :
                    null
            }
        </div>
    );
};

export default SeasonDownload;
