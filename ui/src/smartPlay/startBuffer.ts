// Copyright (C) 2017-2026 Smart code 203358507

// A smart-play start: the player tells the engine's session which file it
// opened, and holds the start until a short buffer builds when the session
// said the source only just keeps up (the engine's decision).
//
// mpv on its defaults starts playing with under a second buffered. A swarm
// still ramping then runs dry at once: on House of the Dragon 4K the source
// chosen at 1.08x its bitrate stalled 2.1 s, 0.7 s into playback, while its
// download climbed from 2.2 to 17.5 MB/s. Replaying 25 measured plays, a 4 s
// buffer removed every such stall. In an app the player holds (set up at the
// handoff, player/target.ts); in a browser the first frame is paused here.

import { useCallback, useEffect, useRef, useState } from 'react';
import { playCommand, usePlayback } from 'stremio/engine';
import { endHold, releaseHold, START_HOLD_SECONDS, takeHoldPending } from 'stremio/player/target';

const START_BUFFER_MS = START_HOLD_SECONDS * 1000;
// A hold never lasts longer than this (ms).
const HOLD_CAP_MS = 20000;

type Video = {
    state: {
        stream: { url?: string, infoHash?: string, fileIdx?: number } | null,
        time: number | null,
        buffered: number | null,
        buffering: boolean | null,
        loaded: boolean | null,
    },
    setPaused: (paused: boolean) => void,
};

type Shell = { active: boolean, send: (method: string, ...args: (string | number | object)[]) => void };

// holding: the start is held; cancel(): the user took over (play or pause).
const useStartBuffer = (video: Video, shell: Shell) => {
    // In an app: the player holds the file the handoff set up, taken when
    // the player gets that stream (the same player can get several).
    const [playerHold, setPlayerHold] = useState(false);
    const stream = video.state.stream;
    useEffect(() => {
        if (takeHoldPending(stream)) setPlayerHold(true);
    }, [stream]);
    // In a browser: the first frame is paused here.
    const [pausedHold, setPausedHold] = useState(false);
    const videoRef = useRef(video);
    videoRef.current = video;
    const shellRef = useRef(shell);
    shellRef.current = shell;

    const release = useCallback(() => {
        setPausedHold((current) => {
            if (current) {
                videoRef.current.setPaused(false);
            }
            return false;
        });
        setPlayerHold((current) => {
            if (current) {
                releaseHold(shellRef.current);
            }
            return current;
        });
    }, []);

    const cancel = useCallback(() => {
        setPausedHold(false);
        setPlayerHold((current) => {
            if (current) {
                releaseHold(shellRef.current);
            }
            return false;
        });
    }, []);

    // The engine's play session handed this file over (exactly this
    // torrent file): tell it the file opened, and in a browser hold the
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
        if (session.result.hold && !shellRef.current.active) {
            videoRef.current.setPaused(true);
            setPausedHold(true);
        }
    }, [url, playback]);

    // A paused hold ends with the buffer built.
    const { time, buffered, buffering, loaded } = video.state;
    useEffect(() => {
        if (pausedHold && time !== null && buffered !== null && buffered - time >= START_BUFFER_MS) {
            release();
        }
    }, [pausedHold, time, buffered, release]);

    // A player hold ends once the file plays: mpv's defaults come back.
    const playing = loaded === true && buffering === false && time !== null;
    useEffect(() => {
        if (playerHold && playing) {
            setPlayerHold(false);
            endHold(shellRef.current);
        }
    }, [playerHold, playing]);
    useEffect(() => () => {
        if (playerHold) {
            endHold(shellRef.current);
        }
    }, [playerHold]);

    const holding = pausedHold || playerHold;
    useEffect(() => {
        if (!holding) {
            return;
        }
        const timer = setTimeout(release, HOLD_CAP_MS);
        return () => clearTimeout(timer);
    }, [holding, release]);

    return { holding, cancel };
};

export { START_BUFFER_MS, HOLD_CAP_MS };
export default useStartBuffer;
