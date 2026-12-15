// Copyright (C) 2017-2026 Smart code 203358507

// Streams-list side of smart play (the Now slot), a client of the engine's
// play session (engine/internal/play): the page posts core's streams, the
// start point and the likely quality; the engine ranks the sources by live
// seeders, marks the copies on disk, races the likely quality in the
// background (so Play is usually instant) and hands the chosen source back.
// This hook renders the session, says its events out loud, and opens the
// player on a handoff.

import { useCallback, useEffect, useMemo, useRef } from 'react';
import { useNavigate } from 'react-router';
import { useTranslation } from 'react-i18next';
import { toPath } from 'stremio-router';
import { useCore } from 'stremio/core';
import { endPlay, playCommand, putPlay, useEngineUrl, usePlaySession } from 'stremio/engine';
import type { PlayEvent, PlayRequest, PlaySession, RaceView, RankedSource as EngineSource } from 'stremio/engine';
import { usePlatform } from 'stremio/common/Platform';
import { holdNextStart } from 'stremio/player/target';
import useToast from 'stremio/common/Toast/useToast';
import type { StreamGroup } from 'stremio/routes/Details/Streams/useStreamsByAddon';
import type { RankedSource, RankedTier } from './tiers';
import { getLastQuality, getQuality, qualityLabel, setQuality } from './settings/qualityMemory';
import { getSmartPlayState, setState, useSmartPlayState } from './autoplay/session';
import useEngineErrorToast from './engineError';
import { gb, parseRuntime, times } from './format';

type Options = {
    groups: StreamGroup[],
    // Addons still loading streams.
    streamsLoading: boolean,
    metaId: string | null,
    videoId: string | null,
    libraryItem: LibraryItem | null,
    // The show's runtime text from its metadata (e.g. "60 min"), for bitrates.
    runtime: string | null,
    // The show and episode, for the records this page's downloads keep.
    episode?: { type: string, name?: string, poster?: string, season?: number, episode?: number, title?: string } | null,
    enabled: boolean,
};

// What the loader shows while a race the user waits on runs.
type Picking = {
    tierKey: string,
    label: string,
    race: RaceView,
};

// A session stays alive while its page is open.
const KEEPALIVE = 60000;
const NO_TIERS: RankedTier[] = [];

// A page's session is its episode's: a page that comes back (within the
// engine's idle time) finds its race and tests where it left them.
const pageSessionId = (metaId: string | null, videoId: string | null) => {
    const id = `p-${metaId ?? ''}-${videoId ?? ''}`.replace(/[^A-Za-z0-9_-]/g, '_');
    if (id.length <= 64) {
        return id;
    }
    // FNV-1a over the whole id keeps long ids apart.
    let hash = 0x811c9dc5;
    for (let i = 0; i < id.length; i++) {
        hash = Math.imul(hash ^ id.charCodeAt(i), 0x01000193) >>> 0;
    }
    return `${id.slice(0, 55)}_${hash.toString(36)}`;
};

// The part of core's streams the engine reads.
const groupsFor = (groups: StreamGroup[]): PlayRequest['groups'] => groups.map(({ addon, streams }) => ({
    addon: { manifest: { name: addon.manifest.name } },
    streams: streams.map((s) => {
        const stream = s as Stream & { announce?: string[], progress?: number };
        return {
            name: stream.name ?? undefined,
            description: stream.description ?? undefined,
            infoHash: stream.infoHash ?? undefined,
            fileIdx: typeof stream.fileIdx === 'number' ? stream.fileIdx : undefined,
            announce: stream.announce,
            behaviorHints: typeof stream.behaviorHints?.videoSize === 'number' ? { videoSize: stream.behaviorHints.videoSize } : undefined,
            deepLinks: typeof stream.deepLinks?.player === 'string' ? { player: stream.deepLinks.player } : undefined,
            progress: typeof stream.progress === 'number' ? stream.progress : undefined,
        };
    }),
}));

const useSmartPlay = ({ groups, streamsLoading, metaId, videoId, libraryItem, runtime, episode = null, enabled }: Options) => {
    const core = useCore();
    const navigate = useNavigate();
    const { shell } = usePlatform();
    const baseUrl = useEngineUrl();
    const { autoplay } = useSmartPlayState();
    const { t } = useTranslation();
    const toast = useToast();
    const id = useMemo(() => pageSessionId(metaId, videoId), [metaId, videoId]);
    const session: PlaySession | null = usePlaySession(id);
    // The engine's ranking, each source carrying core's own stream (the
    // stream cards need all of it; the engine reads a part).
    const engineTiers = session?.tiers ?? null;
    const tiers = useMemo((): RankedTier[] => {
        if (engineTiers === null) {
            return NO_TIERS;
        }
        const byFile = new Map<string, Stream>();
        groups.forEach(({ streams }) => streams.forEach((stream) => {
            if (typeof stream.infoHash === 'string') {
                byFile.set(`${stream.infoHash.toLowerCase()}:${typeof stream.fileIdx === 'number' ? stream.fileIdx : null}`, stream);
            }
        }));
        const withStream = (source: EngineSource): RankedSource => ({ ...source, stream: byFile.get(`${source.infoHash}:${source.fileIdx}`) ?? source.stream as Stream });
        return engineTiers.map((tier) => ({ ...tier, sources: tier.sources.map(withStream), disk: tier.disk !== null ? withStream(tier.disk) : null }));
    }, [engineTiers, groups]);
    const settled = session?.settled ?? false;

    const remembered = metaId !== null ? getQuality(metaId) : null;
    const likelyKey = remembered ?? getLastQuality();

    // Where the player will start, as a fraction of the file (resume point).
    const startFraction = libraryItem !== null && libraryItem.state.video_id === videoId && libraryItem.state.duration > 0 ?
        Math.min(1, libraryItem.state.timeOffset / libraryItem.state.duration)
        :
        0;

    // The episode's runtime in seconds: the show's last played video's
    // duration, else its metadata's runtime.
    const runtimeSeconds = libraryItem !== null && libraryItem.state.duration > 0 ? libraryItem.state.duration / 1000 : parseRuntime(runtime);

    // The page's input, posted whenever it changes.
    const request = useMemo((): PlayRequest | null => metaId === null || videoId === null || !enabled ? null : {
        metaId,
        videoId,
        groups: groupsFor(groups),
        streamsDone: !streamsLoading,
        startFraction,
        runtime: runtimeSeconds ?? undefined,
        quality: likelyKey ?? undefined,
        avoidDV5: shell.capabilities.softwareDolbyVision5,
        meta: { metaId, videoId, type: episode?.type, name: episode?.name, poster: episode?.poster, season: episode?.season, episode: episode?.episode, title: episode?.title },
        background: true,
    }, [metaId, videoId, episode, enabled, groups, streamsLoading, startFraction, runtimeSeconds, likelyKey, shell.capabilities.softwareDolbyVision5]);
    useEffect(() => {
        if (request !== null && baseUrl !== null) {
            putPlay(id, request).catch(() => undefined);
        }
    }, [id, request, baseUrl]);
    useEffect(() => {
        if (request === null || baseUrl === null) {
            return;
        }
        const timer = setInterval(() => putPlay(id, request).catch(() => undefined), KEEPALIVE);
        return () => clearInterval(timer);
    }, [id, request, baseUrl]);
    // Leaving the page ends the session (a handed-off one waits for the player).
    useEffect(() => () => {
        void endPlay(id);
    }, [id]);

    // The session's events, said out loud once each (a page that comes back
    // doesn't say again what was said before it left).
    const said = useRef<number | null>(null);
    const events = session?.events;
    useEffect(() => {
        if (events === undefined) {
            return;
        }
        if (said.current === null) {
            said.current = Math.max(0, ...events.map((e) => e.seq));
            return;
        }
        events.filter((e) => e.seq > (said.current ?? 0)).forEach((e: PlayEvent) => {
            said.current = e.seq;
            if (e.kind === 'step-down') {
                toast.show({ type: 'info', title: e.best === undefined ? t('SMART_PLAY_STEP_DOWN_NONE', { from: e.from, to: e.to }) : t('SMART_PLAY_STEP_DOWN', { from: e.from, best: times(e.best), to: e.to }), timeout: 6000 });
            } else if (e.kind === 'on-disk') {
                toast.show({ type: 'info', title: t('SMART_PLAY_DOWNLOADED_COPY', { size: gb(e.size ?? null) }), timeout: 6000 });
            } else if (e.kind === 'weak') {
                toast.show({ type: 'info', title: t('SMART_PLAY_NONE_HEALTHY', { size: gb(e.size ?? null) }), message: t('SMART_PLAY_NONE_HEALTHY_WHY', { ratio: times(e.ratio ?? null) }), timeout: 8000 });
            }
        });
    }, [events, toast, t]);

    // A quality chosen for the user is said out loud: once every addon has
    // answered, if the remembered (or last) quality isn't offered for this
    // episode, a toast names the quality used instead. Once per episode.
    const likely = session?.likely ?? null;
    const fallbackKey = !streamsLoading && likelyKey !== null && likely !== null && likely !== likelyKey ? likely : null;
    const warned = useRef<string | null>(null);
    useEffect(() => {
        const fallback = tiers.find((tier) => tier.key === fallbackKey);
        if (fallbackKey === null || fallback === undefined || likelyKey === null || warned.current === videoId) {
            return;
        }
        warned.current = videoId;
        toast.show({
            type: 'info',
            title: t('SMART_PLAY_QUALITY_CHANGED', { quality: qualityLabel(likelyKey), fallback: fallback.label }),
            timeout: 8000,
        });
        // tiers changes identity on every count update; fallbackKey captures it.
        // eslint-disable-next-line react-hooks/exhaustive-deps
    }, [fallbackKey, videoId]);

    // The handoff: the chosen source opens in the player.
    const result = session?.state === 'handoff' ? session.result ?? null : null;
    // A handoff already there when the page came back isn't this page's (the
    // engine resets it as the page's input arrives).
    const opened = useRef<unknown>(undefined);
    useEffect(() => {
        if (opened.current === undefined && session !== null) {
            opened.current = result;
            return;
        }
        if (result === null || opened.current === result || metaId === null) {
            return;
        }
        opened.current = result;
        const player = result.source.stream.deepLinks?.player;
        if (typeof player !== 'string') {
            return;
        }
        if (result.remember) {
            setQuality(metaId, result.step, result.label);
        }
        // The player holds the start when the engine says so (set up before
        // the player loads).
        holdNextStart(shell, result.hold === true, result.source.stream);
        const original = tiers.flatMap((tier) => tier.sources).find((source) => source.infoHash === result.source.infoHash && source.fileIdx === result.source.fileIdx);
        core.transport.analytics({ event: 'StreamClicked', args: { stream: original?.stream ?? result.source.stream } });
        navigate(toPath(player));
    }, [result, session, metaId, tiers, core.transport, navigate, shell]);

    // User actions say why they didn't work (a download choosing its source,
    // a lost session…).
    const showError = useEngineErrorToast();
    const play = useCallback((tierKey: string, rememberQuality = true) => {
        playCommand(id, { action: 'play', tier: tierKey, remember: rememberQuality }).catch(showError);
    }, [id, showError]);

    const playLeader = useCallback(() => {
        playCommand(id, { action: 'leader' }).catch(showError);
    }, [id, showError]);

    const cancel = useCallback(() => {
        playCommand(id, { action: 'cancel' }).catch(showError);
    }, [id, showError]);

    const race = session?.state === 'picking' ? session.race ?? null : null;
    const picking: Picking | null = race !== null ? { tierKey: race.tier, label: race.label, race } : null;

    // Resume / next episode asked to autoplay this video: once the remembered
    // quality has a live count (or nothing more is coming), play it. If the
    // episode doesn't offer it, the closest quality plays; the quality-change
    // toast above says so, and the remembered one stays.
    useEffect(() => {
        if (autoplay === null || autoplay.metaId !== metaId || autoplay.videoId !== videoId || session === null) {
            return;
        }
        const tier = remembered !== null ? tiers.find((tier) => tier.key === remembered) : undefined;
        if (tier !== undefined && (tier.best !== null || tier.disk !== null || (settled && !streamsLoading))) {
            setState({ autoplay: null });
            play(tier.key, true);
        } else if (tier === undefined && !streamsLoading) {
            const fallback = likely !== null ? tiers.find((tier) => tier.key === likely) : undefined;
            if (fallback !== undefined && (fallback.best !== null || settled)) {
                setState({ autoplay: null });
                play(fallback.key, false);
            } else if (fallback === undefined || settled) {
                setState({ autoplay: null });
            }
        }
    }, [autoplay, metaId, videoId, session, remembered, tiers, likely, settled, streamsLoading, play]);

    // Tells Resume (Details' primary action) that this video's sources are racing.
    const racing = picking !== null && metaId !== null && videoId !== null;
    useEffect(() => {
        if (!racing || metaId === null || videoId === null) return;
        const mine = { metaId, videoId };
        setState({ racing: mine });
        return () => {
            if (getSmartPlayState().racing === mine) setState({ racing: null });
        };
    }, [racing, metaId, videoId]);

    return { session: id, tiers, settled, picking, remembered, play, playLeader, cancel };
};

export type { Picking };
export default useSmartPlay;
