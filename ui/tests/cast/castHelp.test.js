// "Can't find your TV?": what the network check means, and what a probe found.

const { networkVerdict, probeFindings } = require('../../src/cast/castHelp');

describe('castHelp', () => {
    it('tells apart no Wi-Fi, a Wi-Fi that isolates devices, and a quiet one', () => {
        expect(networkVerdict({ lanAddress: null, responders: 0 })).toBe('offline');
        expect(networkVerdict({ lanAddress: '192.168.0.5', responders: 0 })).toBe('blocked');
        expect(networkVerdict({ lanAddress: '192.168.0.5', responders: 3 })).toBe('quiet');
    });

    it('lists what a TV answered, castable first', () => {
        expect(probeFindings({ host: 'x', services: { airplay: true, lg: true }, dlna: { name: 'LG' } })).toEqual(['dlna', 'lg', 'airplay']);
        expect(probeFindings({ host: 'x', services: {}, dlna: null })).toEqual([]);
    });
});

describe('castErrorKey', () => {
    const { castErrorKey, CastError } = require('../../src/cast/castHelp');
    it('shows the engine code as the sheet\'s own text, anything else as a generic failure', () => {
        expect(castErrorKey(new CastError('no other format left', 'ladder_end', 409))).toBe('CAST_ERROR_LADDER_END');
        expect(castErrorKey(new CastError('x', 'something_new', 500))).toBe('CAST_ERROR_FAILED');
        expect(castErrorKey(new TypeError('Failed to fetch'))).toBe('CAST_ERROR_FAILED');
    });
});

describe('castErrorKey for a session', () => {
    const { castErrorKey } = require('../../src/cast/castHelp');
    it('takes the session\'s error code as it is', () => {
        expect(castErrorKey('tv_no_start')).toBe('CAST_ERROR_TV_NO_START');
        expect(castErrorKey('tv_unreachable')).toBe('CAST_ERROR_TV_UNREACHABLE');
        expect(castErrorKey('brand_new')).toBe('CAST_ERROR_FAILED');
    });
});
