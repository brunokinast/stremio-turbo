// Copyright (C) 2017-2026 Smart code 203358507

// The engine's commands. The engine pushes each result through the state
// feed right after; a caller that reads the store at once awaits sync()
// first. Failures reject with an EngineError carrying the engine's code.

import { getSnapshot } from './store';
import type { Addon, JobRequest, PlayCommand, PlayerFacts, PlayRequest, SeasonRequest, Download, DownloadMeta, DownloadPatch, DownloadRequest } from './generated';

class EngineError extends Error {
    code: string;
    status: number;
    constructor(message: string, code: string, status: number) {
        super(message);
        this.code = code;
        this.status = status;
    }
}

const engineFetch = async <T>(path: string, init: RequestInit = {}, baseUrl = getSnapshot().baseUrl): Promise<T> => {
    if (baseUrl === null) {
        throw new EngineError('no streaming server', 'no_server', 0);
    }
    let response: Response;
    try {
        response = await fetch(new URL(path, baseUrl), init);
    } catch (e) {
        throw new EngineError(e instanceof Error ? e.message : 'unreachable', 'unreachable', 0);
    }
    const body = await response.json().catch(() => null);
    if (!response.ok) {
        throw new EngineError(typeof body?.error === 'string' ? body.error : `${path}: ${response.status}`, typeof body?.code === 'string' ? body.code : 'internal', response.status);
    }
    return body as T;
};

const json = (method: string, body: unknown): RequestInit => ({ method, headers: { 'Content-Type': 'application/json' }, body: JSON.stringify(body) });

// Records a file (kept by default: downloaded whole).
const addDownload = (infoHash: string, fileIdx: number, sources: string[], request: DownloadRequest = {}, baseUrl?: string | null): Promise<Download> => {
    return engineFetch<Download>('downloads', json('POST', { infoHash, fileIdx, sources, ...request }), baseUrl ?? undefined);
};

const patchDownload = async (infoHash: string, fileIdx: number, patch: DownloadPatch, baseUrl?: string | null): Promise<void> => {
    await engineFetch(`downloads/${infoHash}/${fileIdx}`, json('PATCH', patch), baseUrl ?? undefined);
};

const markWatched = (infoHash: string, fileIdx: number, baseUrl?: string | null) => patchDownload(infoHash, fileIdx, { watched: true }, baseUrl);
const setDownloadMeta = (infoHash: string, fileIdx: number, meta: DownloadMeta, baseUrl?: string | null) => patchDownload(infoHash, fileIdx, { meta }, baseUrl);
const setPaused = (infoHash: string, fileIdx: number, paused: boolean, baseUrl?: string | null) => patchDownload(infoHash, fileIdx, { paused }, baseUrl);

// Deletes a record and its data: one file, an unkept file (by its path), or
// a whole torrent's folder (fileIdx -1).
const removeDownload = async (infoHash: string, fileIdx: number, path?: string, baseUrl?: string | null): Promise<void> => {
    let target = fileIdx < 0 || path !== undefined ? `downloads/${infoHash}` : `downloads/${infoHash}/${fileIdx}`;
    if (path !== undefined) {
        target += `?path=${encodeURIComponent(path)}`;
    }
    await engineFetch(target, { method: 'DELETE' }, baseUrl ?? undefined);
};

// Smart play's sessions (the engine's play service): a page's input, a
// user's action, and the page leaving.
const putPlay = async (id: string, request: PlayRequest): Promise<void> => {
    await engineFetch(`play/${id}`, json('PUT', request));
};
const playCommand = async (id: string, command: PlayCommand): Promise<void> => {
    await engineFetch(`play/${id}`, json('POST', command));
};
const endPlay = async (id: string): Promise<void> => {
    await engineFetch(`play/${id}`, { method: 'DELETE' }).catch(() => undefined);
};

// A player's facts (its session is created on the first report).
const putPlayer = async (id: string, facts: PlayerFacts): Promise<void> => {
    await engineFetch(`play/${id}/player`, json('PUT', facts));
};

// The profile's add-ons, which the engine asks for streams in background modes.
const putAddons = async (addons: Addon[], baseUrl?: string | null): Promise<void> => {
    await engineFetch('addons', json('PUT', { addons }), baseUrl ?? undefined);
};

// A season's download chooser: opened (and kept alive) and closed.
const putSeason = async (id: string, req: SeasonRequest): Promise<void> => {
    await engineFetch(`seasons/${id}`, json('PUT', req));
};
const endSeason = async (id: string): Promise<void> => {
    await engineFetch(`seasons/${id}`, { method: 'DELETE' });
};

// A download job (published under `jobs` while it runs).
const startJob = async (id: string, req: JobRequest): Promise<void> => {
    await engineFetch(`jobs/${id}`, json('POST', req));
};

// Cancels a download that's choosing its source, or dismisses an ended one.
const dismissJob = async (id: string): Promise<void> => {
    await engineFetch(`jobs/${id}`, { method: 'DELETE' });
};

// A new client-chosen id for a session or job.
const newId = (prefix: string) => `${prefix}${Date.now().toString(36)}${Math.random().toString(36).slice(2, 8)}`;

export { putSeason, endSeason, startJob, dismissJob, newId };
export { EngineError, engineFetch, addDownload, patchDownload, markWatched, setDownloadMeta, setPaused, removeDownload, putPlay, playCommand, endPlay, putPlayer, putAddons };
