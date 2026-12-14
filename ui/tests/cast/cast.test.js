// Copyright (C) 2017-2026 Smart code 203358507

// The cast module's own rules: which TVs the sheet lists, which casts are
// live, where the next video goes, and the controller's clock.

const { isLive, listedTVs } = require('../../src/cast/useCast');
const { followCast, takeFollow, setParked, parkingSnapshot } = require('../../src/cast/parking');
const { mergeScreens, sameMac } = require('../../src/cast/mergeScreens');
const { formatTime } = require('../../src/cast/castHelp');

const tv = (id, host, kinds) => ({ id, name: id, model: '', host, methods: kinds.map((kind, i) => ({ kind, deviceId: `${id}-${i}` })) });

describe('listedTVs', () => {
    it('lists TVs with an address and a way to play; the TV\'s browser is a way, not a TV', () => {
        const cast = { searching: false, session: null, devices: [tv('Samsung', '192.168.0.20', ['dlna']), tv('browser', '', ['browser']), tv('Empty', '192.168.0.30', [])] };
        expect(listedTVs(cast).map((d) => d.id)).toEqual(['Samsung']);
        expect(listedTVs(null)).toEqual([]);
    });
});

describe('isLive', () => {
    it('is live until the cast ends, fails or is taken', () => {
        for (const status of ['connecting', 'playing', 'paused', 'buffering']) expect(isLive({ status })).toBe(true);
        for (const status of ['stopped', 'ended', 'taken', 'failed']) expect(isLive({ status })).toBe(false);
        expect(isLive(null)).toBe(false);
    });
});

describe('followCast', () => {
    it('hands the TV to the next video only, never back to the one it left', () => {
        followCast('tv-1', 'http/episode-1');
        expect(takeFollow('http/episode-1')).toBeNull();
        expect(takeFollow('http/episode-2')).toBe('tv-1');
        expect(takeFollow('http/episode-2')).toBeNull();
    });
});

describe('setParked', () => {
    it('holds what the player parks until it lets go', () => {
        const parked = { href: '#/player/x', title: 'T', poster: null, view: {}, onPlayPause: () => {}, onStop: () => {} };
        setParked(parked);
        expect(parkingSnapshot().parked).toBe(parked);
        setParked(null);
        expect(parkingSnapshot().parked).toBeNull();
    });
});

describe('mergeScreens', () => {
    const samsung = { ...tv('Samsung AU7700 55 TV', '192.168.0.100', ['dlna']), mirrorMac: 'b2:99:d7:34:48:de' };
    it('joins a nearby screen to the TV by its Wi-Fi Direct address, with or without the local bit', () => {
        expect(sameMac('b2:99:d7:34:48:de', 'B2:99:D7:34:48:DE')).toBe(true);
        expect(sameMac('b0:99:d7:34:48:de', 'b2:99:d7:34:48:de')).toBe(true);
        expect(sameMac('b0:99:d7:34:48:df', 'b2:99:d7:34:48:de')).toBe(false);
        const { tvs, nearby } = mergeScreens([samsung], [{ name: 'Some other name', address: 'b2:99:d7:34:48:de' }, { name: 'Bedroom', address: '02:00:00:00:00:01' }], null);
        expect(tvs[0].mirror).toBe(true);
        expect(nearby.map((n) => n.name)).toEqual(['Bedroom']);
    });
    it('falls back to the name, and marks the TV the phone mirrors to', () => {
        const plain = tv('Samsung AU7700 55 TV', '192.168.0.100', ['dlna']);
        const { tvs, nearby } = mergeScreens([plain], [{ name: '[TV] Samsung AU7700 55 TV', address: 'aa:bb:cc:dd:ee:ff' }], { name: 'Samsung AU7700 55 TV' });
        expect(tvs[0].mirror).toBe(true);
        expect(tvs[0].mirroring).toBe(true);
        expect(nearby).toEqual([]);
    });
});

describe('formatTime', () => {
    it('shows m:ss, and h:mm:ss past an hour', () => {
        expect(formatTime(0)).toBe('0:00');
        expect(formatTime(65.9)).toBe('1:05');
        expect(formatTime(3723)).toBe('1:02:03');
    });
});

describe('the controller\'s view', () => {
    const { castView, screenView } = require('../../src/cast/castView');
    const t = (key, o) => (o ? `${key}:${JSON.stringify(o)}` : key);
    const session = (over) => ({ id: 1, deviceId: 'd', name: 'Samsung', kind: 'dlna', title: 'X', source: 's', status: 'playing', position: 30, duration: 600, format: 'original', startedAt: '', updatedAt: '', ...over });

    it('names the TV and the way it plays', () => {
        const v = castView(session(), t);
        expect(v.state).toBe('playing');
        expect(v.heading).toBe('CAST_PLAYING_ON:{"name":"Samsung"}');
        expect(v.line).toBe('CAST_WAY_DLNA');
        expect(v.note).toBeNull();
    });
    it('says what to type while the TV\'s browser waits', () => {
        const v = castView(session({ status: 'connecting', kind: 'browser', address: 'http://192.168.0.5:11471/' }), t);
        expect(v.address).toBe('192.168.0.5:11471');
        expect(v.line).toBe('CAST_BROWSER_HOWTO');
    });
    it('gives a failure\'s reason, and a taken TV its own', () => {
        expect(castView(session({ status: 'failed', error: 'tv_no_start' }), t).line).toBe('CAST_ERROR_TV_NO_START');
        expect(castView(session({ status: 'taken' }), t).state).toBe('failed');
    });
    it('names a converted copy, and why when the engine chose it', () => {
        expect(castView(session({ format: 'ts-h264' }), t).note).toBe('CAST_FORMAT_TS_H264');
        expect(castView(session({ format: 'ts-remux', formatReason: 'audio' }), t).note).toBe('CAST_REASON_AUDIO');
        expect(castView(session({ notice: 'hlg_sdr' }), t).note).toBe('CAST_NOTICE_HLG_SDR');
    });
    it('gives the TV\'s volume when it takes it from the app', () => {
        expect(castView(session({ volume: 30, muted: false }), t).volume).toBe(30);
        expect(castView(session({ volume: null }), t).volume).toBeNull();
    });
    it('on a second screen, follows the local player and warns about SDR', () => {
        const v = screenView({ name: 'Smart View', hdr: false }, false, 61000, 120000, t);
        expect(v).toMatchObject({ state: 'playing', position: 61, duration: 120, note: 'CAST_SCREEN_SDR', stopLabel: 'CAST_BACK_HERE_SHORT' });
        expect(screenView({ name: 'HDMI', hdr: true }, true, 0, 0, t)).toMatchObject({ state: 'paused', note: null });
    });
});
