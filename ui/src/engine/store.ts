// Copyright (C) 2017-2026 Smart code 203358507

// The one client of the engine's state: the document (generated.ts's
// EngineState) kept current from GET /state/stream, or from GET /state every
// POLL_MS when the stream can't be used, on the same code path. Every view
// reads it through the hooks in ./hooks; commands go through ./client and the
// engine pushes their result.

import applyPatch from './patch';
import type { EngineState, StatePatch, StateSnapshot } from './generated';

// connecting: no answer yet since the URL was set; live: current; stale: the
// engine stopped answering (the last document is kept); unsupported: the
// selected server has no state feed (not our engine).
type EngineStatus = 'connecting' | 'live' | 'stale' | 'unsupported';

type EngineSnapshot = {
    baseUrl: string | null,
    status: EngineStatus,
    bootId: string | null,
    rev: number,
    state: EngineState | null,
};

const POLL_MS = 5000;
// Stream failures in a row (without a single event between) before polling
// takes over; the stream is retried every STREAM_RETRY_MS meanwhile.
const STREAM_FAILURES = 3;
const STREAM_RETRY_MS = 30000;
// A poll this old without an answer makes the document stale.
const STALE_MS = 12000;

const initial: EngineSnapshot = { baseUrl: null, status: 'connecting', bootId: null, rev: 0, state: null };

let snapshot = initial;
const listeners = new Set<() => void>();
let source: EventSource | null = null;
let failures = 0;
let pollTimer: ReturnType<typeof setTimeout> | null = null;
let retryTimer: ReturnType<typeof setTimeout> | null = null;
let lastAnswer = 0;

const set = (next: Partial<EngineSnapshot>) => {
    snapshot = { ...snapshot, ...next };
    listeners.forEach((listener) => listener());
};

const subscribe = (listener: () => void) => {
    listeners.add(listener);
    return () => {
        listeners.delete(listener);
    };
};

const getSnapshot = () => snapshot;

const takeSnapshot = (s: StateSnapshot) => {
    lastAnswer = Date.now();
    set({ status: 'live', bootId: s.bootId, rev: s.rev, state: s.state });
};

// A patch applies only on top of the revision before it; anything else
// (another boot, a gap) is answered by fetching the whole document.
const takePatch = (p: StatePatch) => {
    lastAnswer = Date.now();
    if (snapshot.state === null || p.bootId !== snapshot.bootId || p.rev !== snapshot.rev + 1) {
        if (p.bootId !== snapshot.bootId || p.rev > snapshot.rev) {
            void sync();
        }
        return;
    }
    set({ status: 'live', rev: p.rev, state: applyPatch(snapshot.state, p.ops ?? []) });
};

// Fetches the whole document now (after a command whose result the caller
// reads at once, and for the poll). Resolves with the state, or null. One
// fetch at a time: callers during one share it (a burst of out-of-order
// patches asks once).
let inflight: Promise<EngineState | null> | null = null;
const sync = (): Promise<EngineState | null> => {
    if (inflight === null) {
        inflight = fetchState().finally(() => {
            inflight = null;
        });
    }
    return inflight;
};

const fetchState = async (): Promise<EngineState | null> => {
    const baseUrl = snapshot.baseUrl;
    if (baseUrl === null) {
        return null;
    }
    try {
        const response = await fetch(new URL('state', baseUrl));
        if (baseUrl !== snapshot.baseUrl) {
            return null;
        }
        if (response.status === 404) {
            set({ status: 'unsupported', state: null });
            return null;
        }
        if (!response.ok) {
            throw new Error(`state: ${response.status}`);
        }
        const s = await response.json() as StateSnapshot;
        if (baseUrl !== snapshot.baseUrl) {
            return null;
        }
        if (s.bootId !== snapshot.bootId || s.rev > snapshot.rev || snapshot.state === null) {
            takeSnapshot(s);
        } else {
            // The same revision: nothing changed, nothing re-renders.
            lastAnswer = Date.now();
            if (snapshot.status !== 'live') set({ status: 'live' });
        }
        return snapshot.state;
    } catch (_e) {
        if (baseUrl === snapshot.baseUrl && snapshot.status === 'live' && Date.now() - lastAnswer > STALE_MS) {
            set({ status: 'stale' });
        }
        return snapshot.state;
    }
};

const stopPoll = () => {
    if (pollTimer !== null) {
        clearTimeout(pollTimer);
        pollTimer = null;
    }
};

const poll = () => {
    stopPoll();
    sync().finally(() => {
        if (source === null && snapshot.baseUrl !== null && snapshot.status !== 'unsupported') {
            pollTimer = setTimeout(poll, POLL_MS);
        }
    });
};

const closeStream = () => {
    source?.close();
    source = null;
    if (retryTimer !== null) {
        clearTimeout(retryTimer);
        retryTimer = null;
    }
};

const openStream = (baseUrl: string) => {
    closeStream();
    if (typeof EventSource === 'undefined') {
        poll();
        return;
    }
    const es = new EventSource(new URL('state/stream', baseUrl).toString());
    source = es;
    es.addEventListener('snapshot', (event) => {
        failures = 0;
        stopPoll();
        takeSnapshot(JSON.parse((event as MessageEvent).data) as StateSnapshot);
    });
    es.addEventListener('patch', (event) => {
        failures = 0;
        takePatch(JSON.parse((event as MessageEvent).data) as StatePatch);
    });
    es.onerror = () => {
        failures += 1;
        if (snapshot.status === 'live') {
            set({ status: 'stale' });
        }
        // EventSource reconnects by itself (retry: 1000, with Last-Event-ID);
        // after a few failures in a row, poll instead and retry later. An
        // answer that isn't a stream (a 404 from another server, a 5xx)
        // closes it for good: poll at once (it tells unsupported apart).
        const closed = es.readyState === 2; // EventSource.CLOSED
        if ((closed || failures >= STREAM_FAILURES) && source === es) {
            closeStream();
            poll();
            retryTimer = setTimeout(() => {
                if (snapshot.baseUrl === baseUrl) {
                    failures = 0;
                    stopPoll();
                    openStream(baseUrl);
                }
            }, STREAM_RETRY_MS);
        }
    };
};

// Points the store at the selected server (null: none). EngineConnector calls
// it from core's streaming-server state.
const setBaseUrl = (baseUrl: string | null) => {
    if (baseUrl === snapshot.baseUrl) {
        return;
    }
    closeStream();
    stopPoll();
    failures = 0;
    set({ ...initial, baseUrl });
    if (baseUrl !== null) {
        openStream(baseUrl);
    }
};

// Tests: back to nothing.
const resetEngineStore = () => {
    closeStream();
    stopPoll();
    snapshot = initial;
};

export type { EngineSnapshot, EngineStatus };
export { subscribe, getSnapshot, setBaseUrl, sync, resetEngineStore };
