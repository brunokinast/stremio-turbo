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
