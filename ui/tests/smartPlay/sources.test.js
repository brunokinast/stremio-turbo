// Release names as the Downloads screen shows them (parseRelease). The
// grouping, ranking and fallback quality are the engine's
// (engine/internal/play, group.json vectors).

const { default: parseRelease, parseQuality, resolutionRank } = require('../../src/smartPlay/parseRelease');

describe('parseRelease', () => {
    it('reads show, season and episode from a path', () => {
        expect(parseRelease('Peaky Blinders (2013 - 2022)/season 6/Peaky.Blinders.s06e02.BDRip.1080p.mkv.part')).toMatchObject({ show: 'Peaky Blinders', season: 6, episode: 2 });
        expect(parseRelease('House.of.the.Dragon.S02E07.DV.HDR.2160p.WEB.H265-SuccessfulCrab[TGx].mkv')).toMatchObject({ show: 'House of the Dragon', season: 2, episode: 7 });
        expect(parseRelease('Some.Movie.2021.2160p.mkv')).toMatchObject({ show: 'Some Movie', season: null, episode: null });
    });

    it('reads the quality, marking only true re-encodes', () => {
        expect(parseQuality('Show.S01E01.2160p.DV.HDR.Remux.x265.mkv')).toEqual({ resolution: '2160p', hdr: 'DV', source: 'Remux', encode: null });
        expect(parseQuality('Show.S01E01.1080p.BluRay.x264.mkv')).toEqual({ resolution: '1080p', hdr: null, source: 'BluRay', encode: 'x264' });
        expect(parseQuality('Show.S01E01.HDR10+.2160p.WEB-DL.mkv')).toMatchObject({ hdr: 'HDR10+', source: 'WEB-DL' });
        expect(resolutionRank('2160p')).toBeGreaterThan(resolutionRank('1080p'));
        expect(resolutionRank(null)).toBe(0);
    });
});
