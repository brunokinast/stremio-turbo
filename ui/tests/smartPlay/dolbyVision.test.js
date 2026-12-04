// Dolby Vision profile 5 guessed from release names, and tested last where the
// app plays it only in software.

const { likelyDolbyVision5, dolbyVision5Last, setAvoidDolbyVision5 } = require('../../src/smartPlay/dolbyVision');

const source = (name, description) => ({ stream: { name, description } });

describe('likelyDolbyVision5', () => {
    it('takes DV alone as profile 5', () => {
        expect(likelyDolbyVision5({ name: 'Torrentio\n4k DV', description: 'Show.S01E01.2160p.ATVP.WEB-DL.DDP5.1.DV.H.265-NTb.mkv' })).toBe(true);
    });
    it('takes DV with an HDR layer as profile 8', () => {
        expect(likelyDolbyVision5({ name: 'Torrentio\n4k DV', description: 'Show.S01E01.PROPER.MULTI.2160p.DV.HDR10P.WEBRip.x265.mkv' })).toBe(false);
        expect(likelyDolbyVision5({ name: 'Torrentio\n4k DV | HDR', description: 'Show S01E01 2160p DV HDR10 EAC3' })).toBe(false);
        expect(likelyDolbyVision5({ name: 'Torrentio\n4k DV | HDR10+', description: 'Show.S01E01.DV.HDR10+.mkv' })).toBe(false);
    });
    it('ignores releases without Dolby Vision', () => {
        expect(likelyDolbyVision5({ name: 'Torrentio\n4k HDR', description: 'Show.S01E01.2160p.HDR.mkv' })).toBe(false);
        expect(likelyDolbyVision5({ name: 'Torrentio\n1080p', description: 'Show.S01E01.DVDRip.mkv' })).toBe(false);
    });
});

describe('dolbyVision5Last', () => {
    const dv5 = source('4k DV', 'A.DV.mkv');
    const dv8 = source('4k DV', 'B.DV.HDR10.mkv');
    const hdr = source('4k HDR', 'C.HDR.mkv');
    afterEach(() => setAvoidDolbyVision5(false));

    it('keeps the order where profile 5 plays in hardware', () => {
        expect(dolbyVision5Last([dv5, dv8, hdr])).toEqual([dv5, dv8, hdr]);
    });
    it('moves likely profile 5 last where it plays only in software', () => {
        setAvoidDolbyVision5(true);
        expect(dolbyVision5Last([dv5, dv8, hdr])).toEqual([dv8, hdr, dv5]);
    });
    it('keeps profile 5 when there is nothing else', () => {
        setAvoidDolbyVision5(true);
        expect(dolbyVision5Last([dv5])).toEqual([dv5]);
    });
});
