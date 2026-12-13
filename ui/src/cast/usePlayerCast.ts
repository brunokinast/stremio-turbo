// Copyright (C) 2017-2026 Smart code 203358507

// The player's side of casting. The engine owns the cast (state "cast"); this
// starts it on the TV the sheet picked, keeps the local player paused and at
// the TV's position while the TV plays (so core's progress follows the TV),
// sends subtitle changes, takes the video back on Stop, and hands the cast
// to CastKeeper when the player closes with the TV still playing.

import { useCallback, useEffect, useMemo, useRef, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { useToast } from 'stremio/common';
import type { CastSession } from 'stremio/engine';
import { castErrorKey, CastError } from './castHelp';
import { followCast, keepCast, setPlayerOpen, takeFollow, type PlayerSelected } from './castKeep';
import { castLoad, castPause, castPlay, castSeek, castStop, castSubtitles, isLive, useCastSession, type CastSubtitles } from './useCast';

const SYNC_MS = 10000;
// Load errors the TV never saw: the session doesn't say them, a toast does.
const BEFORE_TV = ['device_gone', 'bad_source', 'no_lan', 'failed'];

type Track = { id: string, url?: string | null, fallbackUrl?: string | null };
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
    poster: string | null,
    selected: PlayerSelected | null,
    video: Video,
    // the TV reached the end of this video
    onTVEnded?: (deviceId: string) => void,
};

// The selected subtitle as a TV takes it: an http(s) URL (add-on tracks are
// shifted by their delay; embedded ones the TV reads from the file).
const useCastSubtitles = (video: Video): CastSubtitles => {
    const extraTrack = video.state.extraSubtitlesTracks.find(({ id }) => id === video.state.selectedExtraSubtitlesTrackId);
    const track = extraTrack ?? video.state.subtitlesTracks.find(({ id }) => id === video.state.selectedSubtitlesTrackId);
    const trackUrl = track?.fallbackUrl ?? track?.url;
    const subtitlesSrc = trackUrl && /^https?:\/\//i.test(trackUrl) ? trackUrl : null;
    const subtitlesDelay = extraTrack ? Math.round(video.state.extraSubtitlesDelay ?? 0) : 0;
    return useMemo(() => ({ subtitlesSrc, subtitlesDelay }), [subtitlesSrc, subtitlesDelay]);
};

const usePlayerCast = ({ baseUrl, source, title, poster, selected, video, onTVEnded }: Options) => {
    const { t } = useTranslation();
    const toast = useToast();
    const subtitles = useCastSubtitles(video);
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
                const code = e instanceof CastError ? e.code : 'failed';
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

    // The cast ended: back here, at the TV's position, with the reason.
    const now = useRef({ live, mine, video, toast, t, onTVEnded });
    now.current = { live, mine, video, toast, t, onTVEnded };
    const wasLive = useRef<CastSession | null>(null);
    const over = live === null;
    useEffect(() => {
        const { live, mine, video, toast, t, onTVEnded } = now.current;
        const was = wasLive.current;
        wasLive.current = live;
        if (!was || live) return;
        synced.current = 0;
        if (lastPosition.current > 0) video.setTime(lastPosition.current * 1000);
        const status = mine?.id === was.id ? mine.status : 'stopped';
        if (resumeHere.current) {
            resumeHere.current = false;
            video.setPaused(false);
        } else if (status === 'ended') {
            if (onTVEnded) onTVEnded(was.deviceId);
            else toast.show({ type: 'info', title: t('CAST_ENDED'), timeout: 5000 });
        } else if (status === 'stopped') {
            toast.show({ type: 'info', title: t('CAST_STOPPED'), timeout: 5000 });
        }
        lastPosition.current = 0;
    }, [over]);

    // A subtitle change goes to the TV.
    const sentSubtitles = useRef(subtitles);
    useEffect(() => {
        if (live && baseUrl && sentSubtitles.current !== subtitles) {
            castSubtitles(baseUrl, live.deviceId, subtitles).catch(() => undefined);
        }
        sentSubtitles.current = subtitles;
    }, [subtitles, baseUrl, live]);

    // Next episode while casting: it goes to the same TV.
    useEffect(() => {
        if (!source) return;
        const follow = takeFollow(source);
        if (follow !== null) playOn(follow, 0);
    }, [source, playOn]);
    const followNext = useCallback(() => {
        if (live && source) followCast(live.deviceId, source);
    }, [live, source]);

    // Closing the player with the TV playing: CastKeeper keeps it going.
    const latest = useRef({ live, source, title, poster, selected, href: '' });
    useEffect(() => {
        // the player renders once more as it closes, with the next route's address
        const href = window.location.hash.startsWith('#/player/') ? window.location.href : latest.current.href;
        latest.current = { live, source, title, poster, selected, href };
    });
    useEffect(() => {
        setPlayerOpen(true);
        return () => {
            const l = latest.current;
            if (l.live && l.source && l.selected && l.href) {
                keepCast({ source: l.source, href: l.href, selected: l.selected, title: l.title, poster: l.poster });
            }
            setPlayerOpen(false);
        };
    }, []);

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

    return { session: shown, casting: live !== null, error, playPause, seekTo, playOn, stop, stopAny, playHere, play, pause, followNext, subtitles };
};

export default usePlayerCast;
