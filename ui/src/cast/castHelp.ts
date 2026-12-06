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

const getJson = async <T>(baseUrl: string, path: string): Promise<T> => {
    const response = await fetch(new URL(path, baseUrl));
    const body = await response.json();
    if (!response.ok) throw new Error(body?.error ?? `${path}: ${response.status}`);
    return body as T;
};

// Opens the TV-browser page; its address is what to type on the TV.
const openBrowserPage = async (baseUrl: string): Promise<{ url: string, deviceId: string }> => {
    const response = await fetch(new URL('cast/browser', baseUrl), { method: 'POST' });
    const body = await response.json();
    if (!response.ok) throw new Error(body?.error ?? `cast/browser: ${response.status}`);
    return body;
};

type MediaItem = { source: string, title: string, subtitlesSrc: string | null, subtitlesDelay: number };

// Lists the item on the engine's DLNA media server ("Stremio Turbo").
const startMediaServer = async (baseUrl: string, item: MediaItem): Promise<{ name: string, items: string[] }> => {
    const response = await fetch(new URL('cast/mediaserver', baseUrl), {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ ...item, time: 0 }),
    });
    const body = await response.json();
    if (!response.ok) throw new Error(body?.error ?? `cast/mediaserver: ${response.status}`);
    return body;
};

const checkNetwork = (baseUrl: string) => getJson<CastNetwork>(baseUrl, 'cast/network');
const probeHost = (baseUrl: string, host: string) => getJson<CastProbe>(baseUrl, `cast/probe?host=${encodeURIComponent(host.trim())}`);

export { networkVerdict, probeFindings, checkNetwork, probeHost, openBrowserPage, startMediaServer };
export type { MediaItem };
export type { CastNetwork, CastProbe, Verdict };
