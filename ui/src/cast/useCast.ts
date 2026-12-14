// Copyright (C) 2017-2026 Smart code 203358507

// Casting as the engine publishes it (state "cast": the TVs, the cast in
// progress) and the commands that change it. Commands go to the engine's
// /casting/{id}/player, the route core used; the state stream brings the
// outcome back.

import { useEngine } from 'stremio/engine/hooks';
import type { CastSession, CastState, CastTV } from 'stremio/engine/generated';
import { castRequest } from './castHelp';

const LIVE = ['connecting', 'playing', 'paused', 'buffering'];
const isLive = (session: CastSession | null): session is CastSession => session !== null && LIVE.includes(session.status);

const useCast = (): CastState | null => useEngine((s) => s.state?.cast ?? null);
const useCastSession = (): CastSession | null => useEngine((s) => s.state?.cast?.session ?? null);

// The TVs to list: the TV's browser has no address, it's a way under each TV.
const listedTVs = (cast: CastState | null): CastTV[] =>
    (cast?.devices ?? []).filter((tv) => tv.host !== '' && (tv.methods?.length ?? 0) > 0);

type CastSubtitles = { subtitlesSrc: string | null, subtitlesDelay: number };
type CastLoad = CastSubtitles & { source: string, title: string, timeMs: number };

const post = <T>(baseUrl: string, path: string, body?: object) => castRequest<T>(baseUrl, path, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify(body ?? {}),
});
const player = (deviceId: string, command: string) => `casting/${encodeURIComponent(deviceId)}/player/${command}`;

const castLoad = (baseUrl: string, deviceId: string, load: CastLoad) =>
    post(baseUrl, player(deviceId, 'load'), {
        source: load.source, title: load.title, time: Math.max(0, Math.round(load.timeMs)),
        subtitlesSrc: load.subtitlesSrc, subtitlesDelay: load.subtitlesDelay,
    });
const castPlay = (baseUrl: string, deviceId: string) => post(baseUrl, player(deviceId, 'play'));
const castPause = (baseUrl: string, deviceId: string) => post(baseUrl, player(deviceId, 'pause'));
const castStop = (baseUrl: string, deviceId: string) => post(baseUrl, player(deviceId, 'stop'));
// Seek takes seconds (a load's time is ms, as core sends it).
const castSeek = (baseUrl: string, deviceId: string, seconds: number) => post(baseUrl, player(deviceId, 'seek'), { time: Math.max(0, seconds) });
const castSubtitles = (baseUrl: string, deviceId: string, subtitles: CastSubtitles) => post(baseUrl, player(deviceId, 'subtitles'), subtitles);
// The TV's own volume (0-100) and mute (DLNA TVs: session.volume isn't null).
const castVolume = (baseUrl: string, deviceId: string, volume: number) => post(baseUrl, `${player(deviceId, 'volume')}?volume=${Math.max(0, Math.min(100, Math.round(volume)))}`);
const castMute = (baseUrl: string, deviceId: string, muted: boolean) => post(baseUrl, `${player(deviceId, 'mute')}?muted=${muted}`);
// A search round now; the TVs come through the state.
const searchTVs = (baseUrl: string) => fetch(new URL('cast/search', baseUrl), { method: 'POST' }).catch(() => undefined);

export { useCast, useCastSession, isLive, listedTVs, castLoad, castPlay, castPause, castStop, castSeek, castSubtitles, castVolume, castMute, searchTVs };
export type { CastLoad, CastSubtitles };
