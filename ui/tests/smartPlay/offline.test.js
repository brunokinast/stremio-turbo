// Step 5's offline pieces: Turbo's required add-ons, the saved-picture
// fallback and the Downloads screen's Watch link.

jest.mock('stremio/core', () => ({ useCore: () => ({}) }));
jest.mock('react-router', () => ({ useNavigate: () => () => undefined }));

const { requiredAddons, missingAddons, backUpAddons, BACKUP_KEY } = require('../../src/smartPlay/notices/turboAddons');
const { setImageServer, savedImageUrl } = require('../../src/smartPlay/offline/savedImages');
const { canWatch, watchPath } = require('../../src/smartPlay/downloads/watchDownload');

const SERVER = 'http://127.0.0.1:11470/';
const TURBO = 'http://127.0.0.1:11470/turbo-addon/manifest.json';

describe('required add-ons', () => {
    const CINEMETA = 'https://v3-cinemeta.strem.io/manifest.json';
    const TORRENTIO = 'https://torrentio.strem.fun/manifest.json';
    const addon = (transportUrl, id, resources) => ({ transportUrl, manifest: { id, resources } });
    const cinemeta = addon(CINEMETA, 'com.linvo.cinemeta', ['catalog', 'meta']);
    const watchhub = addon('https://watchhub.strem.io/manifest.json', 'org.stremio.watchhub', ['stream']);
    const turbo = addon(TURBO, 'turbo.downloads', ['catalog', 'meta', 'stream']);

    it('lists Turbo Downloads, Cinemeta and Torrentio', () => {
        expect(requiredAddons(SERVER)).toEqual([TURBO, CINEMETA, TORRENTIO]);
    });

    it('finds each missing until installed; Stremio\'s own stream add-ons are not torrent add-ons', () => {
        expect(missingAddons([], SERVER)).toEqual([TURBO, CINEMETA, TORRENTIO]);
        expect(missingAddons([cinemeta, watchhub], SERVER)).toEqual([TURBO, TORRENTIO]);
        expect(missingAddons([cinemeta, watchhub, turbo], SERVER)).toEqual([TORRENTIO]);
    });

    it('takes any other stream add-on as the torrent add-on', () => {
        const comet = addon('https://comet.example/manifest.json', 'comet.elfhosted.com', [{ name: 'stream', types: ['movie', 'series'] }]);
        expect(missingAddons([cinemeta, turbo, comet], SERVER)).toEqual([]);
        expect(missingAddons([cinemeta, turbo, addon(TORRENTIO + '?x', 'com.stremio.torrentio.addon', ['stream'])], SERVER)).toEqual([]);
    });

    it('backs the add-on list up once, before the first change', () => {
        const store = new Map();
        const storage = { getItem: (k) => store.get(k) ?? null, setItem: (k, v) => store.set(k, v) };
        backUpAddons(storage, [{ transportUrl: 'a' }], new Date('2026-12-04T00:00:00Z'));
        backUpAddons(storage, [{ transportUrl: 'a' }, { transportUrl: TURBO }], new Date('2026-12-05T00:00:00Z'));
        expect(JSON.parse(store.get(BACKUP_KEY))).toEqual({ savedAt: '2026-12-04T00:00:00.000Z', addons: [{ transportUrl: 'a' }] });
    });
});

describe('saved pictures', () => {
    it('points web pictures at the saved copy once the server is known', () => {
        setImageServer(null);
        expect(savedImageUrl('https://images.metahub.space/poster/small/tt1/img')).toBe(null);
        setImageServer(SERVER);
        expect(savedImageUrl('https://images.metahub.space/poster/small/tt1/img'))
            .toBe('http://127.0.0.1:11470/turbo-addon/image?url=https%3A%2F%2Fimages.metahub.space%2Fposter%2Fsmall%2Ftt1%2Fimg');
        expect(savedImageUrl('http://127.0.0.1:11470/turbo-addon/image?url=x')).toBe(null);
        expect(savedImageUrl('/images/local.png')).toBe(null);
        expect(savedImageUrl(undefined)).toBe(null);
    });
});

describe('watch a download', () => {
    const episode = {
        infoHash: 'ab', fileIdx: 3, kind: 'kept', state: 'complete', phase: 'complete', size: 10, bytesCompleted: 10, playable: true,
        meta: { metaId: 'tt1', videoId: 'tt1:6:4', type: 'series' },
    };

    it('needs some data, and a whole file offline', () => {
        expect(canWatch(episode, false)).toBe(true);
        const partial = { ...episode, state: 'downloading', phase: 'fetching', bytesCompleted: 4 };
        expect(canWatch(partial, true)).toBe(true);
        expect(canWatch(partial, false)).toBe(false);
        expect(canWatch({ ...partial, bytesCompleted: 0 }, true)).toBe(false);
        expect(canWatch({ ...episode, playable: false }, true)).toBe(false); // an extra (the engine says)
    });

    it('opens the player with the show, its info from Cinemeta online and the saved copy offline', () => {
        const enc = encodeURIComponent;
        expect(watchPath('S', SERVER, episode, true))
            .toBe(`/player/S/${enc(TURBO)}/${enc('https://v3-cinemeta.strem.io/manifest.json')}/series/tt1/${enc('tt1:6:4')}`);
        expect(watchPath('S', SERVER, episode, false)).toBe(`/player/S/${enc(TURBO)}/${enc(TURBO)}/series/tt1/${enc('tt1:6:4')}`);
        expect(watchPath('S', SERVER, { ...episode, meta: { metaId: 'tt9' } }, true)).toMatch(/\/movie\/tt9\/tt9$/);
        expect(watchPath('a/b', SERVER, { ...episode, meta: undefined }, true)).toBe('/player/a%2Fb');
    });
});
