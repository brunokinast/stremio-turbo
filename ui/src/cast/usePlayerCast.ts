// Copyright (C) 2017-2026 Smart code 203358507

// The player's side of casting. The engine owns the cast (state "cast"); this
// starts it on the TV the sheet picked, keeps the local player paused and at
// the TV's position while the TV plays (so core's progress follows the TV),
// sends subtitle changes and takes the video back on Stop. Leaving the player
// while the TV plays parks it (parking.ts): it keeps all of this going.

import { useCallback, useEffect, useMemo, useRef, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { languages, usePlatform, useToast } from 'stremio/common';
import { showLocalPicture } from 'stremio/player/target';
import type { CastSession } from 'stremio/engine';
import { EngineError } from 'stremio/engine/client';
import { castErrorKey, castReport } from './castHelp';
import { castEndAction } from './castEnd';
import { clearFollow, followCast, takeFollow } from './parking';
import { castLoad, castMute, castPause, castPlay, castSeek, castStop, castSubtitles, castVolume, isLive, useCastSession, type CastSubtitles } from './useCast';

const SYNC_MS = 10000;
// Load errors the TV never saw: the session doesn't say them, a toast does.
const BEFORE_TV = ['device_gone', 'bad_source', 'no_lan', 'failed'];

type Track = { id: string, lang?: string, label?: string, origin?: string, url?: string | null, fallbackUrl?: string | null };
type Video = {
    state: {
        paused: boolean | null,
        time: number | null,
        subtitlesTracks: Track[],
        selectedSubtitlesTrackId: string | null,
        extraSubtitlesTracks: Track[],
        selectedExtraSubtitlesTrackId: string | null,
        extraSubtitlesDelay: number | null,
    },
    setPaused: (paused: boolean) => void,
    setTime: (ms: number) => void,
};

type Options = {
    baseUrl: string | null,
    // what the TV plays (null: this stream can't go to a TV)
    source: string | null,
    title: string,
    video: Video,
    // the player is parked: hidden while the user is elsewhere (parking.ts)
    parked: boolean,
    bingeWatching: boolean,
    // the next video can open straight in the player
    nextPlayer: boolean,
    // shown: the TV reached the end (follow: the next video goes to the same TV)
    onTVEnded?: (deviceId: string, follow: boolean) => void,
    // parked: the TV reached the end, the next video plays there
    onNextOnTV?: (deviceId: string) => void,
};

// The selected subtitle as a TV takes it: an http(s) URL (add-on tracks are
// shifted by their delay). A file's own track has no URL: the TV shows the
// file's text subtitles itself but not picture ones (PGS; Samsung AU7700,
// measured), so an add-on track in the same language goes with it, named
// (fallback). none: nothing to send for the track picked here.
type CastSubs = { subtitles: CastSubtitles, fallback: string | null, none: boolean };

const trackUrl = (track: Track | undefined) => {
    const url = track?.fallbackUrl ?? track?.url;
    return url && /^https?:\/\//i.test(url) ? url : null;
};

const useCastSubtitles = (video: Video): CastSubs => {
    const { selectedExtraSubtitlesTrackId, selectedSubtitlesTrackId, extraSubtitlesTracks, subtitlesTracks, extraSubtitlesDelay } = video.state;
    const extraTrack = extraSubtitlesTracks.find(({ id }) => id === selectedExtraSubtitlesTrackId);
    const fileTrack = extraTrack ? undefined : subtitlesTracks.find(({ id }) => id === selectedSubtitlesTrackId);
    const fileLang = fileTrack?.lang ? languages.toCode(fileTrack.lang) : null;
    const stand = fileTrack && !trackUrl(fileTrack) && fileLang ?
        extraSubtitlesTracks.find((track) => track.lang && languages.toCode(track.lang) === fileLang && trackUrl(track) !== null)
        : undefined;
    const track = extraTrack ?? (fileTrack && trackUrl(fileTrack) ? fileTrack : stand);
    const subtitlesSrc = trackUrl(track);
    const subtitlesDelay = extraTrack ? Math.round(extraSubtitlesDelay ?? 0) : 0;
    const fallback = stand ? [stand.lang ? languages.label(stand.lang) : null, stand.origin ?? stand.label].filter(Boolean).join(', ') : null;
    const none = fileTrack !== undefined && subtitlesSrc === null;
    const subtitles = useMemo(() => ({ subtitlesSrc, subtitlesDelay }), [subtitlesSrc, subtitlesDelay]);
    return { subtitles, fallback, none };
};

const usePlayerCast = ({ baseUrl, source, title, video, parked, bingeWatching, nextPlayer, onTVEnded, onNextOnTV }: Options) => {
    const { t } = useTranslation();
    const toast = useToast();
    const { subtitles, fallback: subtitlesFallback, none: noSubtitles } = useCastSubtitles(video);
    const current = useCastSession();
    const mine = current !== null && source !== null && current.source === source ? current : null;
    const live = isLive(mine) ? mine : null;
    // A failure shows only for a cast this player asked for, until dismissed.
    const asked = useRef(false);
    const [dismissed, setDismissed] = useState<number | null>(null);
    const shown: CastSession | null = live ?? (mine !== null && asked.current && dismissed !== mine.id && (mine.status === 'failed' || mine.status === 'taken') ? mine : null);
    const resumeHere = useRef(false);

    const playOn = useCallback(async (deviceId: string, timeMs?: number) => {
        if (!baseUrl || !source) return;
        asked.current = true;
        setDismissed(null);
        video.setPaused(true);
        // never two TVs at once: the other one stops first
        if (isLive(current) && current.deviceId !== deviceId) {
            await castStop(baseUrl, current.deviceId).catch(() => undefined);
        }
        castLoad(baseUrl, deviceId, { source, title, timeMs: timeMs ?? video.state.time ?? 0, ...subtitles })
            .catch((e: unknown) => {
                const code = e instanceof EngineError ? e.code : 'failed';
                if (BEFORE_TV.includes(code)) toast.show({ type: 'error', title: t(castErrorKey(e)), timeout: 6000 });
            });
    }, [baseUrl, source, title, subtitles, current, video, toast, t]);

    // Stop: the TV stops and this player goes on from where the TV was.
    const stop = useCallback(() => {
        if (!baseUrl || !shown) return;
        resumeHere.current = true;
        if (isLive(shown)) castStop(baseUrl, shown.deviceId).catch(() => undefined);
    }, [baseUrl, shown]);
    // "This phone": whatever plays on a TV stops, this cast or another one.
    const stopAny = useCallback(() => {
        if (shown) stop();
        else if (baseUrl && isLive(current)) castStop(baseUrl, current.deviceId).catch(() => undefined);
    }, [shown, stop, baseUrl, current]);
    const playHere = useCallback(() => {
        if (shown) setDismissed(shown.id);
        video.setPaused(false);
    }, [shown, video]);

    // While a TV plays it, this player decodes and shows no picture (it stays
    // loaded and paused, so core's progress follows the TV).
    // A parked player never shows its picture (it would show through other
    // screens): it closes, or the next video follows on the TV.
    const { shell } = usePlatform();
    const onTV = live !== null;
    const parkedNow = useRef(parked);
    parkedNow.current = parked;
    useEffect(() => {
        if (!onTV) return;
        showLocalPicture(shell, false);
        return () => {
            if (!parkedNow.current) showLocalPicture(shell, true);
        };
    }, [onTV, shell]);

    // The local player waits at the TV's position (core's progress follows it).
    const lastPosition = useRef(0);
    const synced = useRef(0);
    useEffect(() => {
        if (!live || live.position <= 0) return;
        lastPosition.current = live.position;
        if (Date.now() - synced.current < SYNC_MS) return;
        synced.current = Date.now();
        video.setTime(live.position * 1000);
    }, [live, video]);

    // The cast ended: what happens depends on how, and on where the player
    // is (castEnd.ts): shown, back here at the TV's position; parked, the
    // next video on the TV or the player closes, saying why.
    const now = useRef({ live, mine, current, video, toast, t, onTVEnded, onNextOnTV, parked, bingeWatching, nextPlayer });
    now.current = { live, mine, current, video, toast, t, onTVEnded, onNextOnTV, parked, bingeWatching, nextPlayer };
    const wasLive = useRef<CastSession | null>(null);
    const over = live === null;
    useEffect(() => {
        const { live, mine, current, video, toast, t, onTVEnded, onNextOnTV, parked, bingeWatching, nextPlayer } = now.current;
        const was = wasLive.current;
        wasLive.current = live;
        if (!was || live) return;
        synced.current = 0;
        if (isLive(current) && current.id === was.id) {
            // The TV still plays: this player moved to another video, which follows it there.
            lastPosition.current = 0;
            return;
        }
        clearFollow(); // a video opened now stays here (the end may follow again)
        const ended = mine?.id === was.id ? mine : null;
        const action = castEndAction({
            status: ended?.status ?? 'stopped', error: ended?.error || null, name: was.name,
            parked, resumeHere: resumeHere.current, bingeWatching, nextPlayer,
        });
        resumeHere.current = false;
        const at = ended?.status === 'stopped_on_tv' && ended.position > 0 ? ended.position : lastPosition.current;
        lastPosition.current = 0;
        if (action.kind === 'resume' || action.kind === 'stay' || action.kind === 'ended') {
            if (at > 0) video.setTime(at * 1000);
        }
        switch (action.kind) {
            case 'resume':
                video.setPaused(false);
                break;
            case 'ended':
                if (onTVEnded) onTVEnded(was.deviceId, action.follow);
                else toast.show({ type: 'info', title: t('CAST_ENDED'), timeout: 5000 });
                break;
            case 'next-on-tv':
                onNextOnTV?.(was.deviceId);
                break;
            case 'stay':
            case 'close':
                if (action.toast) {
                    toast.show({ type: action.toast.error ? 'error' : 'info', title: t(action.toast.key, action.toast.params), timeout: 6000 });
                }
                break;
        }
    }, [over]);

    // A subtitle change goes to the TV.
    const sentSubtitles = useRef(subtitles);
    useEffect(() => {
        if (live && baseUrl && sentSubtitles.current !== subtitles) {
            castSubtitles(baseUrl, live.deviceId, subtitles).catch(() => undefined);
        }
        sentSubtitles.current = subtitles;
    }, [subtitles, baseUrl, live]);

    // While a TV plays, the next video (Next episode, another one opened in
    // this player) goes to the same TV, from where the player resumes it.
    // (loaded: this source's own time, once the previous video's is gone)
    const timeOf = useRef<{ source: string | null, cleared: boolean }>({ source: null, cleared: false });
    if (timeOf.current.source !== source) timeOf.current = { source, cleared: false };
    if (video.state.time === null) timeOf.current.cleared = true;
    const loaded = timeOf.current.cleared && video.state.time !== null;
    const liveDevice = live?.deviceId ?? null;
    useEffect(() => {
        if (liveDevice && source) followCast(liveDevice, source);
    }, [liveDevice, source]);
    useEffect(() => {
        if (!source || !loaded) return;
        const follow = takeFollow(source);
        if (follow !== null) playOn(follow);
    }, [source, loaded, playOn]);
    const followNext = useCallback(() => {
        if (live && source) followCast(live.deviceId, source);
    }, [live, source]);

    // The controller's commands to the TV; a failed one says why.
    const [error, setError] = useState<string | null>(null);
    const run = useCallback((p: Promise<unknown>) => {
        setError(null);
        p.catch((e: unknown) => setError(t(castErrorKey(e))));
    }, [t]);
    const playPause = useCallback(() => {
        if (baseUrl && live) run(live.status === 'paused' ? castPlay(baseUrl, live.deviceId) : castPause(baseUrl, live.deviceId));
    }, [baseUrl, live, run]);
    const seekTo = useCallback((seconds: number) => {
        if (baseUrl && live) run(castSeek(baseUrl, live.deviceId, seconds));
    }, [baseUrl, live, run]);

    // Play and pause from the player's keys and media buttons go to the TV.
    const play = useCallback(() => {
        if (baseUrl && live) castPlay(baseUrl, live.deviceId).catch(() => undefined);
    }, [baseUrl, live]);
    const pause = useCallback(() => {
        if (baseUrl && live) castPause(baseUrl, live.deviceId).catch(() => undefined);
    }, [baseUrl, live]);

    // The TV's volume (DLNA TVs; the session says it when the TV takes it).
    const setVolume = useCallback((volume: number) => {
        if (baseUrl && live) run(castVolume(baseUrl, live.deviceId, volume));
    }, [baseUrl, live, run]);
    const setMuted = useCallback((muted: boolean) => {
        if (baseUrl && live) run(castMute(baseUrl, live.deviceId, muted));
    }, [baseUrl, live, run]);

    // A failed cast: what the attempt did, on the clipboard.
    const copyReport = useCallback(() => {
        if (!baseUrl) return;
        castReport(baseUrl)
            .then((text) => navigator.clipboard.writeText(text))
            .then(() => toast.show({ type: 'success', title: t('CAST_REPORT_COPIED'), timeout: 4000 }))
            .catch((e: unknown) => toast.show({ type: 'error', title: t(castErrorKey(e)), timeout: 4000 }));
    }, [baseUrl, toast, t]);

    // What the TV shows of the subtitle picked here, when it isn't that one.
    const subtitlesNote = subtitlesFallback ? t('CAST_SUBS_FALLBACK', { label: subtitlesFallback }) : noSubtitles ? t('CAST_SUBS_NONE') : null;

    return {
        session: shown, casting: live !== null, error, playPause, seekTo, playOn, stop, stopAny, playHere, play, pause, followNext, subtitles,
        subtitlesNote, setVolume, setMuted, copyReport,
    };
};

export default usePlayerCast;
