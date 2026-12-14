// Copyright (C) 2017-2026 Smart code 203358507

import React, { memo, useCallback, useMemo, useRef, useState } from 'react';
import { useTranslation } from 'react-i18next';
import SegmentedControl from 'stremio/components/SegmentedControl';
import Toggle from 'stremio/components/Toggle';
import useMediaQuery from 'stremio/common/useMediaQuery';
import screenSizes from 'stremio/common/screen-sizes.less';
import EpisodePicker from '../EpisodePicker';
import Message from '../Message';
import Panel from '../Panel';
import Placeholder from '../Placeholder';
import { DATE_FORMAT, getMinutesLeft, parseDate } from '../format';
import Search from './Search';
import SeasonsBar from './SeasonsBar';
import VideoRow from './Video';
import useScrollMemory from './useScrollMemory';
import useSeasons from 'stremio/common/useSeasons';
import type { ScrollMemory } from './useScrollMemory';
import styles from './Videos.less';
import { SeasonDownload, useEngineErrorToast, useOnline } from 'stremio/smartPlay';
import { videoKey, removeDownload, useVideoDownloads } from 'stremio/engine';

export type { ScrollMemory };

type Props = {
    hidden: boolean,
    hideSpoilers: boolean,
    openEpisode: (href: string) => void,
    metaItem: MetaItemMetaDetails | null,
    error: boolean,
    libraryItem: LibraryItem | null,
    season: number | null,
    onSeasonSelect: (season: number) => void,
    onToggleNotifications: () => void,
    onMarkVideoWatched: (video: Pick<Video, 'id' | 'released'>, watched: boolean) => void,
    onMarkSeasonWatched: (season: number, watched: boolean) => void,
    onEpisodeSearch: (season: number, episode: number) => void,
    scrollMemoryRef: React.MutableRefObject<ScrollMemory | null>,
};

const NO_VIDEOS: Video[] = [];

const Videos = ({
    hidden,
    hideSpoilers,
    openEpisode,
    metaItem,
    error,
    libraryItem,
    season,
    onSeasonSelect,
    onToggleNotifications,
    onMarkVideoWatched,
    onMarkSeasonWatched,
    onEpisodeSearch,
    scrollMemoryRef,
}: Props) => {
    const { t, i18n } = useTranslation();
    const isMobile = useMediaQuery(`(max-width: ${screenSizes.xxsmall})`);
    const isTouch = useMediaQuery('(hover: none) and (pointer: coarse)');
    const [search, setSearch] = useState('');
    const listRef = useRef<HTMLDivElement>(null);

    const { seasons, selectedSeason, videos, options } = useSeasons(metaItem?.videos ?? NO_VIDEOS, season, libraryItem);

    const datedVideos = useMemo(() => {
        const formatter = new Intl.DateTimeFormat(i18n.language, DATE_FORMAT);
        return videos.map((video) => {
            const released = parseDate(video.released);
            return { video, releasedLabel: released && formatter.format(released) };
        });
    }, [videos, i18n.language]);

    const filteredVideos = useMemo(() => {
        const query = search.toLowerCase();
        return query.length === 0 ?
            datedVideos
            :
            datedVideos.filter(({ video, releasedLabel }) => {
                return video.title?.toLowerCase().includes(query) ||
                    releasedLabel?.toLowerCase().includes(query);
            });
    }, [datedVideos, search]);

    const seasonWatched = useMemo(() => videos.every((video) => video.watched), [videos]);
    // Offline, only downloaded episodes can play: the others are dimmed.
    const online = useOnline();
    // Each episode's download (the engine's reading of it).
    const episodes = useVideoDownloads();
    const downloadOf = useCallback((videoId: string) => metaItem === null ? null : episodes?.[videoKey(metaItem.id, videoId)] ?? null, [episodes, metaItem]);
    const showError = useEngineErrorToast();
    const removeEpisodeDownload = useCallback((videoId: string) => {
        const file = downloadOf(videoId)?.file;
        if (file !== undefined) {
            removeDownload(file.infoHash, file.fileIdx).catch(showError);
        }
    }, [downloadOf, showError]);

    const ready = metaItem !== null && !error && videos.length > 0;
    const onSelectVideo = useScrollMemory(listRef, scrollMemoryRef, `${metaItem?.id}:${selectedSeason}`, ready && !hidden);

    const handleSeasonSelect = useCallback((value: string) => {
        onSeasonSelect(Number(value));
    }, [onSeasonSelect]);

    const showNotifications = metaItem !== null && metaItem.inLibrary && libraryItem !== null && metaItem.videos.length > 0;

    if (metaItem === null && !error) {
        return (
            <Panel ariaLabel={t('VIDEOS')} header={<Placeholder variant={'control'} />} hidden={hidden}>
                <Placeholder variant={'videos'} />
            </Panel>
        );
    }

    if (!ready) {
        return (
            <Panel ariaLabel={t('VIDEOS')} hidden={hidden}>
                <EpisodePicker seriesId={metaItem?.id ?? ''} onSubmit={onEpisodeSearch} />
                <Message label={t('ERR_NO_VIDEOS_FOR_META')} />
            </Panel>
        );
    }

    return (
        <Panel
            ariaLabel={t('VIDEOS')}
            header={
                seasons.length > 1 && !hidden ?
                    isTouch ?
                        <SegmentedControl
                            options={options}
                            value={selectedSeason !== null ? String(selectedSeason) : null}
                            ariaLabel={t('SEASON')}
                            size={isMobile ? 'large' : 'medium'}
                            onSelect={handleSeasonSelect}
                        />
                        :
                        <SeasonsBar
                            options={options}
                            value={selectedSeason !== null ? String(selectedSeason) : null}
                            onSelect={handleSeasonSelect}
                        />
                    :
                    options.length === 1 ?
                        <div className={styles['season']}>{options[0].label}</div>
                        :
                        null
            }
            resetKey={`${metaItem.id}:${selectedSeason}`}
            hidden={hidden}
        >
            <Search className={styles['search']} value={search} placeholder={t('SEARCH_VIDEOS')} onChange={setSearch} />
            {
                selectedSeason !== null && selectedSeason > 0 ?
                    <SeasonDownload
                        show={{ id: metaItem.id, type: metaItem.type, name: metaItem.name, poster: metaItem.poster ?? null }}
                        season={selectedSeason}
                        videos={videos}
                    />
                    :
                    null
            }
            {
                showNotifications ?
                    <Toggle className={styles['notifications']} checked={!libraryItem.state.noNotif} onClick={onToggleNotifications}>
                        {t('DETAIL_RECEIVE_NOTIF_SERIES')}
                    </Toggle>
                    :
                    null
            }
            <div ref={listRef} className={styles['list']}>
                {
                    filteredVideos.map(({ video, releasedLabel }) => (
                        <VideoRow
                            key={video.id}
                            video={video}
                            releasedLabel={releasedLabel}
                            hideSpoilers={hideSpoilers}
                            openEpisode={openEpisode}
                            selected={video.id === libraryItem?.state.video_id}
                            seasonWatched={seasonWatched}
                            minutesLeft={getMinutesLeft(libraryItem, video.id)}
                            onSelect={onSelectVideo}
                            onMarkVideoWatched={onMarkVideoWatched}
                            onMarkSeasonWatched={onMarkSeasonWatched}
                            download={downloadOf(video.id)}
                            unavailable={!online && (downloadOf(video.id)?.bytesCompleted ?? 0) === 0}
                            onRemoveDownload={removeEpisodeDownload}
                        />
                    ))
                }
            </div>
            {
                filteredVideos.length === 0 ?
                    <Message label={t('SEARCH_NO_RESULTS')} />
                    :
                    null
            }
        </Panel>
    );
};

export default memo(Videos, (previous, next) => previous.hidden && next.hidden);
