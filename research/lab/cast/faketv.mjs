// A stand-in TV on this PC's LAN address for the casting tests (castrepro.mjs), with no
// dependencies (Node 24):
// - a DLNA renderer like a Samsung's: SSDP answers, a description with AVTransport and
//   ConnectionManager (a Tizen-like Sink list), and the SOAP actions the engine sends. On Play it
//   fetches the media URL the way a TV does (a ranged GET) and counts the bytes, so "the TV played"
//   means bytes arrived, not that a POST returned;
// - a media-app client: finds the "Stremio Turbo" media server by SSDP, reads its description,
//   Browses it (refusing a chunked reply, as Samsung does) and fetches the first item.
//
// startTV({ name }) -> { events, state, close }; browseMediaServer() -> { items, chunked, bytes }.

import dgram from 'node:dgram';
import http from 'node:http';
import os from 'node:os';

const SSDP = { addr: '239.255.255.250', port: 1900 };
const RENDERER = 'urn:schemas-upnp-org:device:MediaRenderer:1';
const AVT = 'urn:schemas-upnp-org:service:AVTransport:1';
const CM = 'urn:schemas-upnp-org:service:ConnectionManager:1';
// What a 2021 Tizen TV says it plays (trimmed): no Dolby Vision, MKV and MP4 with HEVC.
const SINK = ['http-get:*:video/x-matroska:*', 'http-get:*:video/mp4:*', 'http-get:*:video/mpeg:*',
    'http-get:*:video/vnd.dlna.mpeg-tts:*', 'http-get:*:video/x-msvideo:*', 'http-get:*:audio/mpeg:*', 'http-get:*:text/srt:*'].join(',');

// The PC's private IPv4 on its LAN (the one the engine's gateway picks).
export function lanAddress() {
    for (const list of Object.values(os.networkInterfaces())) {
        for (const a of list ?? []) {
            if (a.family === 'IPv4' && !a.internal && /^(10\.|192\.168\.|172\.(1[6-9]|2\d|3[01])\.)/.test(a.address)) return a.address;
        }
    }
    throw new Error('no LAN address');
}

const soapReply = (action, body = '') => `<?xml version="1.0" encoding="utf-8"?>
<s:Envelope xmlns:s="http://schemas.xmlsoap.org/soap/envelope/" s:encodingStyle="http://schemas.xmlsoap.org/soap/encoding/"><s:Body>
<u:${action}Response xmlns:u="${AVT}">${body}</u:${action}Response></s:Body></s:Envelope>`;

const tag = (xml, name) => xml.match(new RegExp(`<(?:\\w+:)?${name}[^>]*>([\\s\\S]*?)</(?:\\w+:)?${name}>`))?.[1] ?? '';
const unescape = (s) => s.replace(/&lt;/g, '<').replace(/&gt;/g, '>').replace(/&quot;/g, '"').replace(/&apos;/g, "'").replace(/&amp;/g, '&');
const hms = (s) => [s / 3600, (s % 3600) / 60, s % 60].map((n) => String(Math.floor(n)).padStart(2, '0')).join(':');

export async function startTV({ name = 'Fake Samsung TV', uuid = 'faketv-0000-0000-0000-000000000001' } = {}) {
    const ip = lanAddress();
    const started = Date.now();
    const events = []; // { t (ms since start), what, ... }
    const note = (what, extra = {}) => events.push({ t: Date.now() - started, what, ...extra });
    const state = { uri: null, metadata: null, transport: 'NO_MEDIA_PRESENT', playingSince: 0, offset: 0, bytes: 0, fetchStatus: null };
    const position = () => state.transport === 'PLAYING' ? state.offset + (Date.now() - state.playingSince) / 1000 : state.offset;

    // The TV fetches what it was told to play, as a TV does: a ranged GET of the first MB.
    const fetchMedia = async () => {
        const uri = state.uri;
        try {
            const r = await fetch(uri, { headers: { Range: 'bytes=0-1048575', 'User-Agent': 'SEC_HHP_[TV] Fake/1.0 DLNADOC/1.50' } });
            state.fetchStatus = r.status;
            const b = new Uint8Array(await r.arrayBuffer());
            state.bytes += b.length;
            note('fetched', { status: r.status, bytes: b.length, type: r.headers.get('content-type') });
        } catch (e) {
            state.fetchStatus = String(e.message);
            note('fetch failed', { error: e.message });
        }
    };

    const actions = {
        SetAVTransportURI: (b) => {
            state.uri = unescape(tag(b, 'CurrentURI'));
            state.metadata = unescape(tag(b, 'CurrentURIMetaData'));
            state.transport = 'STOPPED';
            state.offset = 0;
            note('SetAVTransportURI', { uri: state.uri, subtitles: /text\/srt|CaptionInfo/.test(state.metadata) });
            return '';
        },
        Play: () => {
            state.transport = 'PLAYING';
            state.playingSince = Date.now();
            note('Play');
            fetchMedia();
            return '';
        },
        Pause: () => { state.offset = position(); state.transport = 'PAUSED_PLAYBACK'; note('Pause'); return ''; },
        Stop: () => { state.transport = 'STOPPED'; state.offset = 0; note('Stop'); return ''; },
        Seek: (b) => {
            const [h, m, s] = tag(b, 'Target').split(':').map(Number);
            state.offset = h * 3600 + m * 60 + s;
            state.playingSince = Date.now();
            note('Seek', { to: state.offset });
            return '';
        },
        GetTransportInfo: () => `<CurrentTransportState>${state.transport}</CurrentTransportState><CurrentTransportStatus>OK</CurrentTransportStatus><CurrentSpeed>1</CurrentSpeed>`,
        GetPositionInfo: () => `<Track>1</Track><TrackDuration>00:10:00</TrackDuration><TrackURI>${(state.uri ?? '').replace(/&/g, '&amp;')}</TrackURI><RelTime>${hms(position())}</RelTime><AbsTime>${hms(position())}</AbsTime><RelCount>2147483647</RelCount><AbsCount>2147483647</AbsCount>`,
        GetMediaInfo: () => `<NrTracks>1</NrTracks><MediaDuration>00:10:00</MediaDuration><CurrentURI>${(state.uri ?? '').replace(/&/g, '&amp;')}</CurrentURI>`,
        GetProtocolInfo: () => `<Source></Source><Sink>${SINK}</Sink>`,
    };

    const desc = (port) => `<?xml version="1.0"?>
<root xmlns="urn:schemas-upnp-org:device-1-0"><specVersion><major>1</major><minor>0</minor></specVersion>
<device><deviceType>${RENDERER}</deviceType><friendlyName>${name}</friendlyName><manufacturer>Samsung Electronics</manufacturer>
<modelName>UN55AU7700</modelName><UDN>uuid:${uuid}</UDN>
<serviceList>
<service><serviceType>${AVT}</serviceType><serviceId>urn:upnp-org:serviceId:AVTransport</serviceId><SCPDURL>/avt.xml</SCPDURL><controlURL>/avt/ctl</controlURL><eventSubURL>/avt/evt</eventSubURL></service>
<service><serviceType>${CM}</serviceType><serviceId>urn:upnp-org:serviceId:ConnectionManager</serviceId><SCPDURL>/cm.xml</SCPDURL><controlURL>/cm/ctl</controlURL><eventSubURL>/cm/evt</eventSubURL></service>
</serviceList></device></root>`;

    const server = http.createServer((req, res) => {
        let body = '';
        req.on('data', (c) => { body += c; });
        req.on('end', () => {
            if (req.url === '/desc.xml') {
                res.writeHead(200, { 'Content-Type': 'text/xml' });
                return res.end(desc(server.address().port));
            }
            if (req.method === 'POST' && (req.url === '/avt/ctl' || req.url === '/cm/ctl')) {
                const action = (req.headers.soapaction ?? '').replace(/"/g, '').split('#')[1];
                const handler = actions[action];
                if (!handler) {
                    res.writeHead(500);
                    return res.end();
                }
                res.writeHead(200, { 'Content-Type': 'text/xml; charset="utf-8"' });
                return res.end(soapReply(action, handler(body)));
            }
            res.writeHead(404);
            res.end();
        });
    });
    await new Promise((r) => server.listen(0, ip, r));
    const location = `http://${ip}:${server.address().port}/desc.xml`;

    // SSDP: answer M-SEARCH for renderers, unicast to the asker.
    const sock = dgram.createSocket({ type: 'udp4', reuseAddr: true });
    sock.on('message', (msg, from) => {
        const text = msg.toString();
        if (!text.startsWith('M-SEARCH')) return;
        const st = text.match(/^ST:\s*(.+)$/im)?.[1].trim();
        if (![RENDERER, 'ssdp:all', 'upnp:rootdevice', AVT].includes(st)) return;
        note('M-SEARCH', { from: from.address, st });
        const reply = `HTTP/1.1 200 OK\r\nCACHE-CONTROL: max-age=1800\r\nEXT:\r\nLOCATION: ${location}\r\nSERVER: Linux/4.1 UPnP/1.0 Samsung/1.0\r\nST: ${st}\r\nUSN: uuid:${uuid}::${st}\r\n\r\n`;
        sock.send(reply, from.port, from.address);
    });
    await new Promise((r) => sock.bind(SSDP.port, r));
    sock.addMembership(SSDP.addr, ip);

    return {
        name, location, events, state, position,
        close: () => { server.close(); sock.close(); },
    };
}

// The TV's media app: find "Stremio Turbo" by SSDP, Browse its root, fetch the first item.
export async function browseMediaServer({ name = 'Stremio Turbo', wait = 4000 } = {}) {
    const ip = lanAddress();
    // A TV hears servers both ways: answers to its M-SEARCH, and their NOTIFY announcements.
    const locations = new Map(); // location -> how it was heard
    const hear = (via) => (msg) => {
        const loc = msg.toString().match(/^LOCATION:\s*(.+)$/im)?.[1].trim();
        if (loc && !locations.has(loc)) locations.set(loc, via);
    };
    const sock = dgram.createSocket({ type: 'udp4', reuseAddr: true });
    sock.on('message', hear('search'));
    await new Promise((r) => sock.bind(0, ip, r));
    const notify = dgram.createSocket({ type: 'udp4', reuseAddr: true });
    notify.on('message', (msg) => /^NOTIFY[\s\S]*NTS:\s*ssdp:alive/im.test(msg.toString()) && hear('notify')(msg));
    await new Promise((r) => notify.bind(SSDP.port, r));
    notify.addMembership(SSDP.addr, ip);
    const search = 'M-SEARCH * HTTP/1.1\r\nHOST: 239.255.255.250:1900\r\nMAN: "ssdp:discover"\r\nMX: 2\r\nST: urn:schemas-upnp-org:device:MediaServer:1\r\n\r\n';
    // Search three times, then keep listening for announcements until something is heard.
    const end = Date.now() + wait;
    for (let i = 0; Date.now() < end && (i < 3 || locations.size === 0); i++) {
        if (i < 3) sock.send(search, SSDP.port, SSDP.addr);
        await new Promise((r) => setTimeout(r, 1000));
    }
    sock.close();
    notify.close();
    for (const [loc, via] of locations) {
        const d = await fetch(loc).then((r) => r.text()).catch(() => '');
        if (!d.includes(`<friendlyName>${name}</friendlyName>`)) continue;
        const cds = d.split('<service>').find((s) => s.includes('ContentDirectory'));
        const ctl = new URL(tag(cds ?? '', 'controlURL'), loc).toString();
        const browse = `<?xml version="1.0"?><s:Envelope xmlns:s="http://schemas.xmlsoap.org/soap/envelope/"><s:Body><u:Browse xmlns:u="urn:schemas-upnp-org:service:ContentDirectory:1"><ObjectID>0</ObjectID><BrowseFlag>BrowseDirectChildren</BrowseFlag><Filter>*</Filter><StartingIndex>0</StartingIndex><RequestedCount>0</RequestedCount><SortCriteria></SortCriteria></u:Browse></s:Body></s:Envelope>`;
        const r = await fetch(ctl, { method: 'POST', body: browse, headers: { 'Content-Type': 'text/xml; charset="utf-8"', SOAPACTION: '"urn:schemas-upnp-org:service:ContentDirectory:1#Browse"' } });
        const chunked = r.headers.get('transfer-encoding') === 'chunked' || !r.headers.get('content-length');
        const didl = unescape(tag(await r.text(), 'Result'));
        const items = [...didl.matchAll(/<item[\s\S]*?<\/item>/g)].map(([x]) => ({ title: tag(x, 'dc:title'), res: unescape(tag(x, 'res')), size: x.match(/size="(\d+)"/)?.[1] ?? null, duration: x.match(/duration="([^"]+)"/)?.[1] ?? null }));
        let bytes = 0;
        if (items[0]?.res) {
            const m = await fetch(items[0].res, { headers: { Range: 'bytes=0-262143' } }).catch(() => null);
            bytes = m ? (await m.arrayBuffer()).byteLength : 0;
        }
        return { location: loc, heardBy: via, found: true, chunked, items, bytes };
    }
    return { found: false, locations: [...locations.keys()] };
}
