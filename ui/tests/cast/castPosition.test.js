// The TV's position while casting: UPnP H:MM:SS to ms, and only while it's
// playing or paused (a loading TV reports 0:00:00).

const { upnpTimeToMs, castPositionMs } = require('../../src/cast/castPosition');

describe('castPosition', () => {
    it('reads UPnP times', () => {
        expect(upnpTimeToMs('00:02:05')).toBe(125000);
        expect(upnpTimeToMs('1:02:03.5')).toBe(3723500);
        expect(upnpTimeToMs('NOT_IMPLEMENTED')).toBeNull();
        expect(upnpTimeToMs('')).toBeNull();
        expect(upnpTimeToMs(undefined)).toBeNull();
    });

    it('trusts the position only while playing or paused', () => {
        expect(castPositionMs({ state: 'PLAYING', relTime: '00:10:00' })).toBe(600000);
        expect(castPositionMs({ state: 'PAUSED_PLAYBACK', relTime: '00:00:30' })).toBe(30000);
        expect(castPositionMs({ state: 'TRANSITIONING', relTime: '00:00:00' })).toBeNull();
        expect(castPositionMs({ state: 'STOPPED', relTime: '00:00:00' })).toBeNull();
        expect(castPositionMs({ relTime: '00:10:00' })).toBeNull();
    });
});
