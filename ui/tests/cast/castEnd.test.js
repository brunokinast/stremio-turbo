// Copyright (C) 2017-2026 Smart code 203358507

// What the player does when its cast ends: shown, back here; parked, never
// moving the user (docs/roadmap/review-2026-12, part 4).

const { castEndAction } = require('../../src/cast/castEnd');

const end = (over) => ({ status: 'ended', error: null, name: 'Living room', parked: false, resumeHere: false, bingeWatching: true, nextPlayer: true, ...over });

describe('castEndAction', () => {
    it('shown: the end runs the player\'s own end, following on the TV with binge watching', () => {
        expect(castEndAction(end())).toEqual({ kind: 'ended', follow: true });
        expect(castEndAction(end({ bingeWatching: false }))).toEqual({ kind: 'ended', follow: false });
    });
    it('parked: the next episode plays on the TV, or the player closes; never Back or a page', () => {
        expect(castEndAction(end({ parked: true }))).toEqual({ kind: 'next-on-tv' });
        expect(castEndAction(end({ parked: true, nextPlayer: false }))).toEqual({ kind: 'close', toast: { key: 'CAST_ENDED_PARKED', params: { name: 'Living room' } } });
        expect(castEndAction(end({ parked: true, bingeWatching: false })).kind).toBe('close');
    });
    it('the TV\'s remote stop: shown, stays here; parked, closes and says where', () => {
        expect(castEndAction(end({ status: 'stopped_on_tv' }))).toEqual({ kind: 'stay', toast: { key: 'CAST_STOPPED' } });
        expect(castEndAction(end({ status: 'stopped_on_tv', parked: true }))).toEqual({ kind: 'close', toast: { key: 'CAST_STOPPED_PARKED', params: { name: 'Living room' } } });
    });
    it('a failure: shown, the controller says it; parked, a toast with the reason', () => {
        expect(castEndAction(end({ status: 'failed', error: 'tv_unreachable' }))).toEqual({ kind: 'stay', toast: null });
        expect(castEndAction(end({ status: 'failed', error: 'tv_unreachable', parked: true }))).toEqual({ kind: 'close', toast: { key: 'CAST_ERROR_TV_UNREACHABLE', error: true } });
        expect(castEndAction(end({ status: 'taken', parked: true })).toast.key).toBe('CAST_TAKEN_PARKED');
    });
    it('Stop pressed here: shown, plays on here; parked (the mini bar), just closes', () => {
        expect(castEndAction(end({ status: 'stopped', resumeHere: true }))).toEqual({ kind: 'resume' });
        expect(castEndAction(end({ status: 'stopped', resumeHere: true, parked: true }))).toEqual({ kind: 'close', toast: null });
    });
});
