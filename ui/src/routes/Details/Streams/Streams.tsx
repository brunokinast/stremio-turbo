// Copyright (C) 2017-2026 Smart code 203358507

import React, { useCallback, useEffect, useMemo, useRef, useState } from 'react';
import classNames from 'classnames';
import { useTranslation } from 'react-i18next';
import { useGoBack } from 'stremio-router';
import Icon from '@stremio/stremio-icons/react';
import Button from 'stremio/components/Button';
import MultiselectMenu from 'stremio/components/MultiselectMenu';
import SegmentedControl from 'stremio/components/SegmentedControl';
import { useProfile } from 'stremio/common';
import useMediaQuery from 'stremio/common/useMediaQuery';
import { getEpisodeLabel } from '../format';
import Panel from '../Panel';
import useEpisodeNavigation from '../useEpisodeNavigation';
import Placeholder from '../Placeholder';
import Message from '../Message';
import EpisodePicker from '../EpisodePicker';
import Stream from './Stream';
import useStreamsByAddon from './useStreamsByAddon';
import { QualityRows, useSmartPlay, useEpisode, useOnline } from 'stremio/smartPlay';
import styles from './Streams.less';

type Props = {
    streams: MetaDetails['streams'],
    video: Video | null,
    type: string,
    // the title's name (the show's, the movie's): what its downloads are named
    name?: string,
    // its poster, on the records too (Downloads shows it)
    poster?: string,
    canMarkWatched: boolean,
    title?: string,
    metaId?: string | null,
    videoId?: string | null,
    libraryItem?: LibraryItem | null,
    // The show's runtime text, for smart play's bitrates.
    runtime?: string | null,
    onBack?: () => void,
    onEpisodeSearch?: (season: number, episode: number) => void,
};

const ALL_ADDONS_KEY = 'ALL';

const Streams = ({ streams, video, type, canMarkWatched, title, name, poster, metaId = null, videoId = null, libraryItem = null, runtime = null, onBack, onEpisodeSearch }: Props) => {
    const { t } = useTranslation();
    const profile = useProfile();
    const isTouch = useMediaQuery('(hover: none) and (pointer: coarse)');
    const goBack = useGoBack();
    const { openVideos, fromVideos, direct } = useEpisodeNavigation();
    const { groups, loadingCount, total } = useStreamsByAddon(streams);
    // The show and episode, named on the records its downloads keep.
    const episode = useMemo(() => ({ type, name: title ?? name, poster, season: video?.season, episode: video?.episode, title: video?.title || undefined }), [type, title, name, poster, video]);
    const smartPlay = useSmartPlay({
        groups,
        streamsLoading: loadingCount > 0,
        metaId,
        videoId,
        libraryItem,
        runtime,
        episode,
        enabled: profile.settings.playerType === null,
    });
    const hasQualities = smartPlay.tiers.length > 0;
    // Manual downloads: the quality rows' ⬇.
    // The episode's download (the engine's reading of it) and its commands.
    const episodeDownload = useEpisode(smartPlay.session, metaId, videoId);
    // A movie downloads as an episode does (its video id is its own id); an
    // episode needs its season and number, which its record is named by.
    const downloadable = metaId !== null && videoId !== null &&
        (type === 'movie' || (video !== null && typeof video.season === 'number' && typeof video.episode === 'number'));
    const [allStreamsOpen, setAllStreamsOpen] = useState(false);
    const [selectedAddon, setSelectedAddon] = useState(ALL_ADDONS_KEY);
    const effectiveSelectedAddon = groups.some(({ addon }) => addon.transportUrl === selectedAddon) ? selectedAddon : ALL_ADDONS_KEY;

    const online = useOnline();
    const showInstallAddons = online && (!profile || profile.auth === null || (profile.auth?.user?.isNewUser === true && !video?.upcoming));

    const onVideos = useCallback(() => {
        if (video && typeof video.deepLinks.metaDetailsVideos === 'string') {
            openVideos(video);
        } else {
            goBack();
        }
    }, [video, openVideos, goBack]);

    const options = useMemo(() => {
        return [
            { value: ALL_ADDONS_KEY, label: t('ALL_ADDONS'), count: total },
            ...groups.map(({ addon, streams }) => ({
                value: addon.transportUrl,
                label: addon.manifest.name,
                count: streams.length,
            })),
        ];
    }, [groups, total, t]);

    const visibleGroups = useMemo(() => {
        return effectiveSelectedAddon === ALL_ADDONS_KEY ?
            groups
            :
            groups.filter(({ addon }) => addon.transportUrl === effectiveSelectedAddon);
    }, [groups, effectiveSelectedAddon]);

    const groupsRef = useRef<HTMLDivElement>(null);
    const hasLastUsed = visibleGroups.some(({ streams }) => streams.some((stream) => stream.lastUsed === true));
    useEffect(() => {
        if (hasLastUsed) {
            groupsRef.current?.querySelector('[data-last-used]')?.scrollIntoView({ block: 'center' });
        }
    }, [hasLastUsed]);

    const loadingLabel = `${loadingCount} ${t('MOBILE_ADDONS_LOADING')}`;
    // Which episode this is, always in full: the show, "S6 E6" and its title
    // ("Continue" when the page opened at the library's resume point, as
    // Continue Watching and Resume do, rather than from the episode list).
    const resuming = video !== null && (direct || !fromVideos) && libraryItem !== null && libraryItem.state.video_id === video.id;
    const heading = video !== null || typeof title === 'string' ?
        [resuming ? t('SMART_PLAY_CONTINUE') : null, title, video !== null ? getEpisodeLabel(video) : null, video?.title]
            .filter((part, index, parts) => typeof part === 'string' && part.length > 0 && parts.indexOf(part) === index).join(' · ')
        :
        null;

    const installAddons = showInstallAddons ?
        <Button className={styles['install-button']} title={t('ADDON_CATALOGUE_MORE')} href={'#/addons'}>
            <Icon className={styles['install-icon']} name={'addons'} />
            <div className={styles['install-label']}>{t('ADDON_CATALOGUE_MORE')}</div>
        </Button>
        :
        null;

    const episodePicker = type === 'series' && typeof onEpisodeSearch === 'function' ?
        <EpisodePicker seriesId={video?.id ?? ''} onSubmit={onEpisodeSearch} />
        :
        null;

    const header = (
        <React.Fragment>
            {
                heading !== null ?
                    <div className={styles['title-row']}>
                        <Button className={styles['back-button']} aria-label={t('BACK')} onClick={onBack ?? onVideos}>
                            <Icon className={styles['back-icon']} name={'chevron-back'} />
                        </Button>
                        <div className={styles['title']} title={heading}>{heading}</div>
                        {
                            loadingCount > 0 ?
                                <div className={styles['loading-text']}>{loadingLabel}</div>
                                :
                                null
                        }
                    </div>
                    :
                    null
            }
            {
                groups.length > 1 ?
                    isTouch ?
                        <SegmentedControl
                            className={styles['addons']}
                            options={options}
                            value={effectiveSelectedAddon}
                            ariaLabel={t('STREAMS')}
                            size={'large'}
                            onSelect={setSelectedAddon}
                        />
                        :
                        <MultiselectMenu
                            className={styles['addons']}
                            options={options}
                            value={effectiveSelectedAddon}
                            portal={true}
                            onSelect={setSelectedAddon}
                        />
                    :
                    null
            }
            <div className={classNames(styles['loading-line'], { [styles['active']]: loadingCount > 0 })} role={'status'} aria-label={loadingCount > 0 ? loadingLabel : undefined} aria-hidden={loadingCount === 0} />
        </React.Fragment>
    );

    return (
        <Panel className={styles['streams']} ariaLabel={t('STREAMS')} header={header} resetKey={effectiveSelectedAddon}>
            {
                streams.length === 0 ?
                    <div className={styles['message']}>
                        {episodePicker}
                        <Message label={t('ERR_NO_ADDONS_FOR_STREAMS')} />
                    </div>
                    :
                    total === 0 && loadingCount === 0 ?
                        <div className={styles['message']}>
                            {episodePicker}
                            {
                                video?.upcoming ?
                                    <div className={styles['upcoming']}>{t('UPCOMING')}...</div>
                                    :
                                    null
                            }
                            <Message label={online ? t('NO_STREAM') : t('SMART_PLAY_OFFLINE_NOT_DOWNLOADED')}>
                                {installAddons}
                            </Message>
                        </div>
                        :
                        total === 0 ?
                            <Placeholder variant={'streams'} />
                            :
                            <div ref={groupsRef} className={styles['groups']}>
                                {
                                    hasQualities ?
                                        <React.Fragment>
                                            <QualityRows
                                                tiers={smartPlay.tiers}
                                                settled={smartPlay.settled}
                                                remembered={smartPlay.remembered}
                                                picking={smartPlay.picking}
                                                videoId={video?.id}
                                                videoReleased={video?.released}
                                                canMarkWatched={canMarkWatched}
                                                playerType={profile.settings.playerType}
                                                onPlay={smartPlay.play}
                                                onPlayLeader={smartPlay.playLeader}
                                                onCancel={smartPlay.cancel}
                                                episode={downloadable ? episodeDownload : null}
                                            />
                                            <Button
                                                className={styles['all-streams']}
                                                aria-expanded={allStreamsOpen}
                                                onClick={() => setAllStreamsOpen(!allStreamsOpen)}
                                            >
                                                <Icon className={classNames(styles['all-streams-icon'], { [styles['open']]: allStreamsOpen })} name={'caret-right'} />
                                                {t('SMART_PLAY_ALL_STREAMS', { count: total })}
                                            </Button>
                                        </React.Fragment>
                                        :
                                        null
                                }
                                {
                                    (hasQualities && !allStreamsOpen ? [] : visibleGroups).map(({ addon, streams }) => (
                                        <section key={addon.transportUrl} className={styles['group']} aria-label={addon.manifest.name}>
                                            {
                                                effectiveSelectedAddon === ALL_ADDONS_KEY ?
                                                    <p className={styles['group-label']}>{addon.manifest.name}</p>
                                                    :
                                                    null
                                            }
                                            {
                                                streams.map((stream, index) => (
                                                    <Stream
                                                        key={index}
                                                        stream={stream}
                                                        playerType={profile.settings.playerType}
                                                        addonName={addon.manifest.name}
                                                        videoId={video?.id}
                                                        videoReleased={video?.released}
                                                        canMarkWatched={canMarkWatched}
                                                    />
                                                ))
                                            }
                                        </section>
                                    ))
                                }
                                {installAddons}
                            </div>
            }
        </Panel>
    );
};

export default Streams;
