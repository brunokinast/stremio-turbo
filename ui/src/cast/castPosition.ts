// Copyright (C) 2017-2026 Smart code 203358507

// Where the TV is while casting. DLNA reports H:MM:SS; the local player and
// core's library count milliseconds.

type CastStatus = { state?: string, relTime?: string, trackDuration?: string, format?: string };

// "01:02:03" or "1:02:03.500" → ms; null when it isn't a UPnP time.
const upnpTimeToMs = (t: string | undefined | null): number | null => {
    const m = /^(\d+):([0-5]\d):([0-5]\d(?:\.\d+)?)$/.exec(t ?? '');
    if (!m) return null;
    return Math.round(((Number(m[1]) * 60 + Number(m[2])) * 60 + Number(m[3])) * 1000);
};

// The TV's position, or null when it isn't playing or paused (loading,
// stopped, no media): those report 0:00:00 and must not move the player.
const castPositionMs = (status: CastStatus): number | null => {
    if (status.state !== 'PLAYING' && status.state !== 'PAUSED_PLAYBACK') return null;
    return upnpTimeToMs(status.relTime);
};

const fetchCastStatus = async (baseUrl: string, device: string): Promise<CastStatus> => {
    const response = await fetch(new URL(`casting/${encodeURIComponent(device)}/player/status`, baseUrl));
    if (!response.ok) throw new Error(`cast status: ${response.status}`);
    return response.json();
};

// Asks the engine for the next format down for the TV ("Try another way").
const retryCast = async (baseUrl: string, device: string): Promise<{ format?: string }> => {
    const response = await fetch(new URL(`cast/retry?device=${encodeURIComponent(device)}`, baseUrl), { method: 'POST' });
    const body = await response.json();
    if (!response.ok) throw new Error(body?.error ?? `cast/retry: ${response.status}`);
    return body;
};

export { upnpTimeToMs, castPositionMs, fetchCastStatus, retryCast };
export type { CastStatus };
