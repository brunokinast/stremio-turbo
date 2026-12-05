// Copyright (C) 2017-2026 Smart code 203358507

// Hold a smart-play start on its first frame until a short buffer builds,
// when the chosen source only just keeps up.
//
// The shell runs mpv on its defaults, which start playing with under a second
// buffered. A swarm still ramping then runs dry at once: on House of the
// Dragon 4K the source chosen at 1.08x its bitrate stalled 2.1 s, 0.7 s into
// playback, while its download climbed from 2.2 to 17.5 MB/s. Replaying 25
// measured plays, a 4 s buffer removed every such stall. The shell doesn't
// let the web UI set mpv's cache options, so the hold is a pause the web UI
// lifts.

import { useCallback, useEffect, useRef, useState } from 'react';
import { playCommand, usePlayback } from 'stremio/engine';

// Buffer ahead of the position (ms) a held start waits for.
const START_BUFFER_MS = 4000;
// Sources at least this many times their bitrate start at once.
const FAST_RATIO = 2;
// A hold never lasts longer than this (ms).
const HOLD_CAP_MS = 20000;

const shouldHold = (rate: number, needed: number) => rate < FAST_RATIO * needed;

type Video = {
    state: {
        stream: { url?: string } | null,
        time: number | null,
        buffered: number | null,
    },
    setPaused: (paused: boolean) => void,
};

// holding: the start is held; cancel(): the user took over (play or pause).
const useStartBuffer = (video: Video) => {
    const [holding, setHolding] = useState(false);
    const videoRef = useRef(video);
    videoRef.current = video;

    const release = useCallback(() => {
        setHolding((current) => {
            if (current) {
                videoRef.current.setPaused(false);
            }
            return false;
        });
    }, []);

    const cancel = useCallback(() => setHolding(false), []);

    // The engine's play session handed this file over (exactly this
    // torrent file): the player tells it the file opened, and holds the
    // start when the session says so.
    const url = video.state.stream?.url;
    const playback = usePlayback();
    const handled = useRef<string | null>(null);
    useEffect(() => {
        if (typeof url !== 'string' || playback === null) {
            return;
        }
        let path: string;
        try {
            path = new URL(url).pathname;
        } catch (_e) {
            return;
        }
        const session = Object.values(playback).find(({ state, result }) => state === 'handoff' && result !== undefined && result.source.fileIdx !== null && path.endsWith(`/${result.source.infoHash}/${result.source.fileIdx}`));
        if (session === undefined || session.result === undefined || handled.current === session.id) {
            return;
        }
        handled.current = session.id;
        const { infoHash, fileIdx } = session.result.source;
        playCommand(session.id, { action: 'opened', infoHash, fileIdx: fileIdx ?? 0 }).catch(() => undefined);
        if (session.result.hold) {
            videoRef.current.setPaused(true);
            setHolding(true);
        }
    }, [url, playback]);

    const { time, buffered } = video.state;
    useEffect(() => {
        if (holding && time !== null && buffered !== null && buffered - time >= START_BUFFER_MS) {
            release();
        }
    }, [holding, time, buffered, release]);

    useEffect(() => {
        if (!holding) {
            return;
        }
        const timer = setTimeout(release, HOLD_CAP_MS);
        return () => clearTimeout(timer);
    }, [holding, release]);

    return { holding, cancel };
};

export { shouldHold, START_BUFFER_MS, FAST_RATIO, HOLD_CAP_MS };
export default useStartBuffer;
