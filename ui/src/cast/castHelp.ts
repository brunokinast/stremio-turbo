// Copyright (C) 2017-2026 Smart code 203358507

// "Can't find your TV?" (docs/roadmap/casting.md, method 10): the engine's
// network check and a probe of a typed address, and what they mean.

type CastNetwork = { lanAddress: string | null, responders: number };
type CastProbe = { host: string, services: Record<string, boolean>, dlna: { name: string } | null };

// Why no TV shows up:
// - offline: this device has no local network (not on Wi-Fi);
// - blocked: nothing answers a search, not even the router; the Wi-Fi isolates
//   its devices (hotels, guest networks): type the TV's address, or use a hotspot;
// - quiet: other devices answer: the TV is off, asleep, or on another network.
type Verdict = 'offline' | 'blocked' | 'quiet';

const networkVerdict = (network: CastNetwork): Verdict => {
    if (!network.lanAddress) return 'offline';
    return network.responders === 0 ? 'blocked' : 'quiet';
};

// The probe's findings, best first: what the sheet can cast to, then what the
// TV runs that Turbo can't reach yet.
const probeFindings = (probe: CastProbe): string[] => {
    const found: string[] = [];
    if (probe.dlna) found.push('dlna');
    for (const service of ['googlecast', 'lg', 'samsung', 'roku', 'airplay']) {
        if (probe.services[service]) found.push(service);
    }
    return found;
};

// The engine's casting errors carry a code; the sheet shows each one's own text.
const CAST_ERROR_CODES = ['not_casting', 'ladder_end', 'no_lan', 'bad_host', 'device_gone', 'bad_source', 'not_castable', 'tv_refused', 'tv_unsupported', 'tv_unreachable', 'tv_no_start'];

class CastError extends Error {
    code: string;
    constructor(code: string, message: string) {
        super(message);
        this.code = code;
    }
}

// The i18n key for a failed cast request: the engine's code, or a generic one.
const castErrorKey = (e: unknown): string => {
    const code = e instanceof CastError ? e.code : typeof e === 'string' ? e : 'failed';
    return `CAST_ERROR_${(CAST_ERROR_CODES.includes(code) ? code : 'failed').toUpperCase()}`;
};

const castRequest = async <T>(baseUrl: string, path: string, init?: RequestInit): Promise<T> => {
    const response = await fetch(new URL(path, baseUrl), init);
    const body = await response.json().catch(() => null);
    if (!response.ok) throw new CastError(body?.code ?? 'failed', body?.error ?? `${path}: ${response.status}`);
    return body as T;
};

const getJson = <T>(baseUrl: string, path: string) => castRequest<T>(baseUrl, path);

// Opens the TV-browser page; its address is what to type on the TV.
const openBrowserPage = (baseUrl: string) => castRequest<{ url: string, deviceId: string }>(baseUrl, 'cast/browser', { method: 'POST' });

type MediaItem = { source: string, title: string, subtitlesSrc: string | null, subtitlesDelay: number };

// Lists the item on the engine's DLNA media server ("Stremio Turbo").
const startMediaServer = (baseUrl: string, item: MediaItem) => castRequest<{ name: string, items: string[] }>(baseUrl, 'cast/mediaserver', {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ ...item, time: 0 }),
});

// What the last cast attempt did, step by step (GET /cast/report): the owner
// pastes it when a TV misbehaves.
const castReport = async (baseUrl: string): Promise<string> => {
    const response = await fetch(new URL('cast/report', baseUrl));
    if (!response.ok) throw new CastError('failed', `cast/report: ${response.status}`);
    return response.text();
};

const checkNetwork = (baseUrl: string) => getJson<CastNetwork>(baseUrl, 'cast/network');
const probeHost = (baseUrl: string, host: string) => getJson<CastProbe>(baseUrl, `cast/probe?host=${encodeURIComponent(host.trim())}`);

// A TV's position as the controller shows it: m:ss, or h:mm:ss past an hour.
const formatTime = (seconds: number) => {
    const s = Math.max(0, Math.floor(seconds));
    const h = Math.floor(s / 3600);
    const m = Math.floor((s % 3600) / 60);
    const ss = String(s % 60).padStart(2, '0');
    return h > 0 ? `${h}:${String(m).padStart(2, '0')}:${ss}` : `${m}:${ss}`;
};

export { castReport, formatTime, networkVerdict, probeFindings, checkNetwork, probeHost, openBrowserPage, startMediaServer, castRequest, castErrorKey, CastError };
export type { MediaItem };
export type { CastNetwork, CastProbe, Verdict };
