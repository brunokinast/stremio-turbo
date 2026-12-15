// Copyright (C) 2017-2026 Smart code 203358507

// The player target: what smart play asks of whatever plays the video,
// beside stremio-video's own load (upstream, not forked).
// - A held start: the next file waits until START_HOLD_SECONDS are buffered
//   before it plays (finding 21). In an app the player does it (mpv's
//   cache-pause-initial and cache-pause-wait, set before the load); in a
//   browser the UI pauses the first frame (startBuffer.ts).
// - A swap: another file at the same position, in place (the app's
//   `loadfile replace`; measured gap 0.26-0.37 s). A browser can't, so the
//   engine is told it can't (PlayerFacts.canSwap).

type Shell = {
    active: boolean,
    send: (method: string, ...args: (string | number | object)[]) => void,
};

const START_HOLD_SECONDS = 4;
// mpv's default cache-pause-wait (a stall mid-file resumes at 1 s).
const DEFAULT_WAIT = 1;

// A stream's identity for the hold: its URL, or its torrent file.
type StreamRef = { url?: string | null, infoHash?: string | null, fileIdx?: number | null } | null | undefined;
const streamKey = (stream: StreamRef): string | null =>
    stream?.url ?? (stream?.infoHash ? `${stream.infoHash.toLowerCase()}:${stream.fileIdx ?? ''}` : null);

// The stream whose load was asked to hold (read by the player when it gets
// that stream: a parked player reused for another video takes it too).
let holdPending: string | null = null;

// Sets up the load of url: held or not. Called at the handoff, before the
// player route opens (stremio-video loads as soon as it has the stream).
const holdNextStart = (shell: Shell, hold: boolean, stream: StreamRef) => {
    holdPending = hold && shell.active ? streamKey(stream) : null;
    if (!shell.active) {
        return;
    }
    shell.send('mpv-set-prop', ['cache-pause-wait', hold ? START_HOLD_SECONDS : DEFAULT_WAIT]);
    shell.send('mpv-set-prop', ['cache-pause-initial', hold]);
};

// Whether a held start was set up for the stream now loading.
const takeHoldPending = (stream: StreamRef) => {
    const key = streamKey(stream);
    const pending = key !== null && holdPending === key;
    if (pending) holdPending = null;
    return pending;
};

// Lets a held start play now (the cap passed, or the user took over).
const releaseHold = (shell: Shell) => {
    if (shell.active) {
        shell.send('mpv-set-prop', ['cache-pause-wait', 0]);
    }
};

// Back to mpv's defaults once the held file plays.
const endHold = (shell: Shell) => {
    if (shell.active) {
        shell.send('mpv-set-prop', ['cache-pause-initial', false]);
        shell.send('mpv-set-prop', ['cache-pause-wait', DEFAULT_WAIT]);
    }
};

// Plays another file in place at a position (seconds).
const replaceFile = (shell: Shell, url: string, seconds: number) => {
    if (shell.active) {
        shell.send('mpv-command', ['loadfile', url, 'replace', '-1', `start=+${Math.max(0, Math.floor(seconds))}`]);
    }
};

const canReplace = (shell: Shell) => shell.active;

// No picture here while a TV plays the video: the local player stays loaded,
// paused at the TV's position (core's progress follows it), but decodes and
// shows nothing (battery; on Android its picture showed through every other
// screen while the player was parked, trip-8).
const showLocalPicture = (shell: Shell, show: boolean) => {
    if (shell.active) {
        shell.send('mpv-set-prop', ['vid', show ? 'auto' : 'no']);
    }
};

export { START_HOLD_SECONDS, holdNextStart, takeHoldPending, releaseHold, endHold, replaceFile, canReplace, showLocalPicture };
