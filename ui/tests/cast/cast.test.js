// Copyright (C) 2017-2026 Smart code 203358507

// The cast module's own rules: which TVs the sheet lists, which casts are
// live, where the next video goes, and the controller's clock.

const { isLive, listedTVs } = require('../../src/cast/useCast');
const { followCast, takeFollow, keepCast, castKeepSnapshot } = require('../../src/cast/castKeep');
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

describe('keepCast', () => {
    it('keeps what the player left until it\'s cleared', () => {
        const kept = { source: 's', href: '#/player/x', selected: { stream: {}, streamRequest: null, metaRequest: null, subtitlesPath: null }, title: 'T', poster: null };
        keepCast(kept);
        expect(castKeepSnapshot().kept).toBe(kept);
        keepCast(null);
        expect(castKeepSnapshot().kept).toBeNull();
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
    it('names a converted copy', () => {
        expect(castView(session({ format: 'ts-h264' }), t).note).toBe('CAST_FORMAT_TS_H264');
    });
    it('on a second screen, follows the local player and warns about SDR', () => {
        const v = screenView({ name: 'Smart View', hdr: false }, false, 61000, 120000, t);
        expect(v).toMatchObject({ state: 'playing', position: 61, duration: 120, note: 'CAST_SCREEN_SDR', stopLabel: 'CAST_BACK_HERE_SHORT' });
        expect(screenView({ name: 'HDMI', hdr: true }, true, 0, 0, t)).toMatchObject({ state: 'paused', note: null });
    });
});
