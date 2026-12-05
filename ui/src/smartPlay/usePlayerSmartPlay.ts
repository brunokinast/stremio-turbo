// Copyright (C) 2017-2026 Smart code 203358507

// Smart play in the player, a client of the engine's player session
// (engine/internal/play/watch.go): the player reports what it plays and
// where it is; the engine names the played record, marks it watched, fills
// the Next slot and decides a mid-episode switch. This hook reports the
// facts, says the session's events out loud, and carries out a switch:
// the player target loads the new file at the same position
// (player/target.ts) and the audio and subtitle tracks are chosen again by
// language.

import { useEffect, useMemo, useRef } from 'react';
import { endPlay, putPlayer, useEngineUrl, usePlaySession } from 'stremio/engine';
import type { PlayerFacts } from 'stremio/engine';
import { getEpisodeLabel } from 'stremio/routes/Details/format';
import { useNotify } from './notify';
import { isAheadEnabled } from './settings/next';
import { startQuality } from './settings/qualityMemory';
import { trackFor } from './tracks';
import debugTrace from './debugTrace';
import { canReplace, replaceFile } from 'stremio/player/target';

// How often the facts are reported while nothing changes.
const REPORT_EVERY = 2000;
// How long track re-selection waits for the new file's track list.
const TRACKS_WAIT = 15000;

type Track = { id: string, lang?: string | null, label?: string | null };

type Episode = { id: string, season?: number | null, episode?: number | null, title?: string | null };

type Options = {
    // Core's player model (Player.js `player`).
    player: {
        metaItem: { type: string, content?: unknown } | null,
        selected: { stream?: { infoHash?: unknown, fileIdx?: unknown }, streamRequest?: { path?: { id?: string } } } | null,
        nextVideo?: Episode | null,
    },
    // The player's video (time and duration in milliseconds).
    video: {
        state: {
            time: number | null,
            duration: number | null,
            paused: boolean | null,
            buffering: boolean | null,
            buffered: number | null,
            audioTracks: Track[],
            selectedAudioTrackId: string | null,
            subtitlesTracks: Track[],
            selectedSubtitlesTrackId: string | null,
        },
        setAudioTrack: (id: string) => void,
        setSubtitlesTrack: (id: string | null) => void,
    },
    shell: { active: boolean, send: (method: string, ...args: (string | number | object)[]) => void, capabilities: { softwareDolbyVision5: boolean } },
};

type Meta = { id: string, type: string, name?: string, poster?: string | null, videos?: Episode[] };

const newSessionId = () => `w${Date.now().toString(36)}${Math.random().toString(36).slice(2, 8)}`;

const episodeOf = (video: Episode | null | undefined): PlayerFacts['episode'] => video === null || video === undefined ? undefined : {
    id: video.id,
    season: video.season ?? undefined,
    episode: video.episode ?? undefined,
    title: video.title || undefined,
};

const langOf = (tracks: Track[], id: string | null) => id === null ? null : tracks.find((track) => track.id === id)?.lang ?? null;

const usePlayerSmartPlay = ({ player, video, shell }: Options) => {
    const notify = useNotify();
    const baseUrl = useEngineUrl();
    const meta = player.metaItem !== null && player.metaItem.type === 'Ready' ? player.metaItem.content as Meta : null;
    const videoId = player.selected?.streamRequest?.path?.id ?? null;
    const stream = player.selected?.stream;
    const infoHash = typeof stream?.infoHash === 'string' ? stream.infoHash.toLowerCase() : null;
    const fileIdx = typeof stream?.fileIdx === 'number' ? stream.fileIdx : null;
    // One session per episode played.
    // eslint-disable-next-line react-hooks/exhaustive-deps
    const id = useMemo(() => newSessionId(), [videoId]);
    const session = usePlaySession(id);

    // The facts, reported every REPORT_EVERY and whenever the file, the
    // paused state or a stall changes.
    const { time, duration, paused, buffering, buffered } = video.state;
    const ahead = time !== null && buffered !== null ? Math.max(0, buffered - time) : null;
    const canSwap = canReplace(shell);
    const facts = useMemo((): PlayerFacts | null => meta === null || videoId === null ? null : {
        metaId: meta.id,
        videoId,
        type: meta.type,
        name: meta.name,
        poster: meta.poster ?? undefined,
        episode: episodeOf(meta.videos?.find((v) => v.id === videoId)),
        next: episodeOf(player.nextVideo),
        infoHash: infoHash ?? undefined,
        fileIdx: fileIdx ?? undefined,
        time: time ?? undefined,
        duration: duration ?? undefined,
        paused: paused !== false,
        buffering: buffering === true,
        buffered: ahead ?? undefined,
        ahead: isAheadEnabled(),
        canSwap,
        quality: startQuality(meta.id),
        avoidDV5: shell.capabilities.softwareDolbyVision5,
    }, [meta, videoId, player.nextVideo, infoHash, fileIdx, time, duration, paused, buffering, ahead, canSwap, shell.capabilities.softwareDolbyVision5]);
    const latest = useRef(facts);
    latest.current = facts;
    const sentAt = useRef(0);
    const report = () => {
        if (latest.current !== null && baseUrl !== null) {
            sentAt.current = Date.now();
            putPlayer(id, latest.current).catch(() => undefined);
        }
    };
    const reportRef = useRef(report);
    reportRef.current = report;
    const ready = facts !== null;
    useEffect(() => {
        reportRef.current();
    }, [id, baseUrl, infoHash, fileIdx, paused, buffering, ready]);
    useEffect(() => {
        if (Date.now() - sentAt.current >= REPORT_EVERY) {
            reportRef.current();
        }
    }, [time]);
    // The player closing (or another episode) ends the session.
    useEffect(() => () => {
        void endPlay(id);
    }, [id]);

    // The session's events, said out loud once each.
    const said = useRef(0);
    const events = session?.events;
    useEffect(() => {
        (events ?? []).filter((e) => e.seq > said.current).forEach((e) => {
            said.current = e.seq;
            const episode = e.episode !== undefined ? getEpisodeLabel(e.episode as Video) ?? e.episode.title ?? e.episode.id : '';
            const gb = (e.size ?? 0) / 1e9;
            switch (e.kind) {
                case 'ahead-queued': notify.next({ kind: 'queued', episode, quality: e.quality ?? '', gb, ratio: e.ratio ?? null, lower: e.lower === true }); break;
                case 'ahead-on-disk': notify.next({ kind: 'on-disk', episode, quality: e.quality ?? '', gb }); break;
                case 'ahead-weak': notify.next({ kind: 'weak', episode, quality: e.quality ?? '', gb, ratio: e.ratio ?? null }); break;
                case 'ahead-replaced': notify.next({ kind: 'replaced', episode, quality: e.quality ?? '', gb, ratio: e.ratio ?? null, oldGb: (e.oldSize ?? 0) / 1e9, oldRatio: e.oldRatio ?? null }); break;
                case 'ahead-none': notify.next({ kind: 'none', episode }); break;
                case 'ahead-failed': notify.next({ kind: 'failed', episode, reason: e.reason ?? '' }); break;
                case 'switched': notify.now({ quality: e.quality ?? '', gb, ratio: e.ratio ?? null, oldRatio: e.oldRatio ?? null }); break;
                default: break;
            }
        });
    }, [events, notify]);

    // A switch: the new file at the current position, then the tracks again.
    const pendingTracks = useRef<{ audio: string | null, subtitles: string | null, hadSubtitles: boolean, oldAudio: Track[], until: number } | null>(null);
    const swapped = useRef(0);
    const swap = session?.swap;
    const videoRef = useRef(video);
    videoRef.current = video;
    useEffect(() => {
        if (swap === undefined || swap.seq <= swapped.current || baseUrl === null || !canReplace(shell)) {
            return;
        }
        swapped.current = swap.seq;
        const { state } = videoRef.current;
        pendingTracks.current = {
            audio: langOf(state.audioTracks, state.selectedAudioTrackId),
            subtitles: langOf(state.subtitlesTracks, state.selectedSubtitlesTrackId),
            hadSubtitles: state.selectedSubtitlesTrackId !== null,
            oldAudio: state.audioTracks,
            until: Date.now() + TRACKS_WAIT,
        };
        replaceFile(shell, new URL(`${swap.infoHash}/${swap.fileIdx}`, baseUrl).toString(), (state.time ?? 0) / 1000);
    }, [swap, baseUrl, shell]);

    const { audioTracks, subtitlesTracks } = video.state;
    useEffect(() => {
        const pending = pendingTracks.current;
        if (pending === null) {
            return;
        }
        if (Date.now() > pending.until) {
            debugTrace('tracks', { timedOut: true, wanted: { audio: pending.audio, subtitles: pending.subtitles } });
            pendingTracks.current = null;
            return;
        }
        if (audioTracks.length === 0 || audioTracks === pending.oldAudio) {
            return;
        }
        pendingTracks.current = null;
        const audio = trackFor(audioTracks, pending.audio);
        if (audio !== undefined) {
            videoRef.current.setAudioTrack(audio.id);
        }
        const subtitles = trackFor(subtitlesTracks, pending.subtitles);
        videoRef.current.setSubtitlesTrack(pending.hadSubtitles && subtitles !== undefined ? subtitles.id : null);
        debugTrace('tracks', {
            wanted: { audio: pending.audio, subtitles: pending.hadSubtitles ? pending.subtitles : null },
            chosen: { audio: audio?.lang ?? null, subtitles: pending.hadSubtitles ? subtitles?.lang ?? null : null },
            offered: { audio: audioTracks.map((track) => track.lang), subtitles: subtitlesTracks.map((track) => track.lang) },
        });
    }, [audioTracks, subtitlesTracks]);
};

export default usePlayerSmartPlay;
