// An episode's download in words: one wording per engine state, the same on
// every surface (the episode list, the season, the streams page's banner).

const { episodeShort, episodeLong } = require('../../src/smartPlay/downloads/episodeText');

const t = (key, values) => values === undefined ? key : `${key} ${JSON.stringify(values)}`;
const episode = (state, extra = {}) => ({ metaId: 'tt1', videoId: 'tt1:1:1', season: 1, episode: 1, state, origin: 'manual', progress: 0, bytesCompleted: 4e9, size: 10e9, copies: 1, ...extra });

describe('episodeShort', () => {
    it('words each state', () => {
        expect(episodeShort(t, episode('choosing'))).toBe('SMART_PLAY_SHORT_CHOOSING');
        expect(episodeShort(t, episode('downloading', { rate: 2e6, eta: 3000 }))).toBe('SMART_PLAY_DOWNLOAD_PROGRESS {"percent":40,"rate":"2.0","minutes":50}');
        expect(episodeShort(t, episode('downloading'))).toBe('SMART_PLAY_DOWNLOAD_PERCENT {"percent":40}');
        expect(episodeShort(t, episode('paused'))).toBe('SMART_PLAY_DOWNLOAD_PAUSED');
        expect(episodeShort(t, episode('failed'))).toBe('SMART_PLAY_SHORT_FAILED');
        expect(episodeShort(t, episode('done'))).toBe('SMART_PLAY_DOWNLOAD_ON_DISK');
    });
});

describe('episodeLong', () => {
    it('says why a download failed, and why one paused', () => {
        expect(episodeLong(t, episode('failed', { quality: '4k HDR', reason: 'no_space' }))).toBe('SMART_PLAY_EPISODE_FAILED {"quality":"4k HDR","reason":"SMART_PLAY_REASON_no_space"}');
        expect(episodeLong(t, episode('paused', { reason: 'disk' }))).toBe('SMART_PLAY_EPISODE_PAUSED_DISK');
    });
});
