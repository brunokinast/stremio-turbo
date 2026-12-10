// The Downloads screen's grouping: by show (client-named and parsed records
// merge by name), unknown files last, never a race's temporary tests.

jest.mock('stremio/smartPlay', () => {
    const release = jest.requireActual('../../src/smartPlay/parseRelease');
    return { parseRelease: release.default, resolutionRank: release.resolutionRank };
});
jest.mock('stremio/smartPlay/downloads', () => ({
    isComplete: (d) => d.state === 'complete',
}));

const { groupDownloads } = require('../../src/routes/Downloads/groups');

const record = (infoHash, fileIdx, extra = {}) => ({ infoHash, fileIdx, kind: 'kept', state: 'complete', phase: 'complete', size: 1e9, bytesCompleted: 1e9, bytesOnDisk: 1e9, rate: 0, origins: [], ...extra });

describe('groupDownloads', () => {
    it('groups by show, merging client-named and parsed records of the same name', () => {
        const groups = groupDownloads([
            record('a', 1, { meta: { metaId: 'tt1', name: 'House of the Dragon', season: 2, episode: 1 } }),
            record('b', 0, { path: 'House.of.the.Dragon.S02E02.2160p.mkv' }),
            record('c', 0, { path: 'random-file.bin' }),
        ], 'all', 'size');
        expect(groups.map((g) => [g.unknown ? '(unknown)' : g.name, g.items.length])).toEqual([['House of the Dragon', 2], ['(unknown)', 1]]);
        expect(groups[0].items.map((item) => item.episodeLabel)).toEqual(['S2 E1', 'S2 E2']);
    });

    // A race's test isn't a download (finding 55): a download choosing its
    // source shows as one of the episodes above the files instead.
    it('never lists a temporary test', () => {
        const groups = groupDownloads([
            record('a', 0, { kind: 'temporary', state: 'idle', phase: 'testing', path: 'Show.S01E01.1080p.mkv' }),
            record('b', 0, { kind: 'temporary', state: 'downloading', phase: 'testing', path: 'Show.S01E02.1080p.mkv' }),
        ], 'all', 'size');
        expect(groups.flatMap((g) => g.items.map((item) => item.record.infoHash))).toEqual([]);
    });
});
