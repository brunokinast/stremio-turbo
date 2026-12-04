// Decision vectors: the inputs and outputs of smart play's pure decisions,
// kept as JSON in engine/internal/play/testdata/ so the engine's port
// (cleanup plan Part 3) replays the same tables. UPDATE_VECTORS=1 rewrites
// the files from today's TS; otherwise the TS must still match them.
// Names are synthetic. Infinity is written as the string "Infinity".

const fs = require('fs');
const path = require('path');
const { need, healthRatio, isHealthy } = require('../../src/smartPlay/health');
const { decide } = require('../../src/smartPlay/pickDecision');
const { qualitySteps } = require('../../src/smartPlay/candidates');
const { groupByQuality, rankTiers, resolutionOf, fallbackTier } = require('../../src/smartPlay/groupByQuality');
const { default: parseRelease, parseQuality, resolutionRank } = require('../../src/smartPlay/parseRelease');
const { chooseWinner } = require('../../src/smartPlay/seasonPlan');
const { shouldHold } = require('../../src/smartPlay/startBuffer');
const { setAvoidDolbyVision5 } = require('../../src/smartPlay/dolbyVision');

const DIR = path.join(__dirname, '..', '..', '..', 'engine', 'internal', 'play', 'testdata');
const GB = 1e9;

const encode = (value) => JSON.parse(JSON.stringify(value, (_key, v) => v === Infinity ? 'Infinity' : v));

const check = (name, cases) => {
    const file = path.join(DIR, `${name}.json`);
    const data = encode(cases);
    if (process.env.UPDATE_VECTORS === '1') {
        fs.mkdirSync(DIR, { recursive: true });
        fs.writeFileSync(file, `${JSON.stringify(data, null, 2)}\n`);
    }
    expect(data).toEqual(JSON.parse(fs.readFileSync(file, 'utf8')));
};

const source = (infoHash, extra = {}) => ({ infoHash, fileIdx: 0, size: 10 * GB, seeders: 10, listedSeeders: null, onDisk: null, trackers: [], stream: { name: 'T\n4k', description: '' }, addonName: 'T', ...extra });
const tier = (key, sources) => ({ key, label: key.toUpperCase(), sources, best: sources.reduce((b, s) => Math.max(b, s.seeders ?? -1), -1) === -1 ? null : sources.reduce((b, s) => Math.max(b, s.seeders ?? -1), -1), weak: false, progress: null, disk: null });
const stepOut = (steps) => steps.map((s) => ({ key: s.key, label: s.label, match: s.match, sources: s.sources.map((x) => x.infoHash) }));

describe('decision vectors', () => {
    it('health', () => {
        const inputs = [
            { size: null, completed: 0, runtime: 3000, startFraction: 0 },
            { size: 10 * GB, completed: 10 * GB, runtime: 3000, startFraction: 0 },
            { size: 10 * GB, completed: 0, runtime: null, startFraction: 0 },
            { size: 10 * GB, completed: 0, runtime: 3000, startFraction: 0 },
            { size: 10 * GB, completed: 2 * GB, runtime: 3000, startFraction: 0 },
            { size: 10 * GB, completed: 2 * GB, runtime: 3000, startFraction: 0.5 },
            { size: 10 * GB, completed: 12 * GB, runtime: 3000, startFraction: 0 },
            { size: 60 * GB, completed: 0, runtime: 7200, startFraction: 0.9 },
        ];
        const needs = inputs.map((input) => ({ input, need: need(input) }));
        const pairs = [[null, 1e6], [1e6, null], [1e6, 0], [0, 1e6], [1.25e6, 1e6], [1.24e6, 1e6], [5e6, 2e6], [1e6, 1e6]];
        const ratios = pairs.map(([rate, needed]) => ({ rate, needed, ratio: healthRatio(rate, needed), healthy: isHealthy(rate, needed) }));
        check('health', { need: needs, ratio: ratios });
    });

    it('decide', () => {
        const c = (id, { need = 1e6, rate = null, live = false } = {}) => {
            const ratio = need === 0 ? Infinity : rate === null || need === null ? null : rate / need;
            return { id, need, rate, ratio, live };
        };
        const cases = [
            { name: 'on disk wins at once', candidates: [c('a', { rate: 5e6, live: true }), c('d', { need: 0 })], timeUp: false, healthyLongEnough: false },
            { name: 'keeps measuring while some not live', candidates: [c('a', { rate: 5e6, live: true }), c('b')], timeUp: false, healthyLongEnough: false },
            { name: 'healthy long enough plays early', candidates: [c('a', { rate: 5e6, live: true }), c('b')], timeUp: false, healthyLongEnough: true },
            { name: 'healthy long enough but none healthy', candidates: [c('a', { rate: 1e6, live: true }), c('b')], timeUp: false, healthyLongEnough: true },
            { name: 'all live, best ratio', candidates: [c('a', { rate: 2e6, live: true }), c('b', { rate: 3e6, live: true })], timeUp: false, healthyLongEnough: false },
            { name: 'all live, none healthy', candidates: [c('a', { rate: 1e6, live: true }), c('b', { rate: 1.2e6, live: true })], timeUp: false, healthyLongEnough: false },
            { name: 'time up, memory rate ignored', candidates: [c('a', { rate: 9e6, live: false }), c('b', { rate: 2e6, live: true })], timeUp: true, healthyLongEnough: false },
            { name: 'time up, nothing measured', candidates: [c('a'), c('b')], timeUp: true, healthyLongEnough: false },
            { name: 'unknown need', candidates: [c('a', { need: null, rate: 5e6, live: true })], timeUp: true, healthyLongEnough: false },
            { name: 'empty', candidates: [], timeUp: true, healthyLongEnough: false },
        ];
        check('decide', cases.map(({ name, candidates, timeUp, healthyLongEnough }) => {
            const out = decide(candidates.map((x) => ({ ...x, source: { infoHash: x.id } })), timeUp, healthyLongEnough);
            return { name, candidates, timeUp, healthyLongEnough, result: out === null || out === 'none' ? out : out.id };
        }));
    });

    it('quality steps', () => {
        const dv = (id, seeders) => source(id, { seeders, stream: { name: 'T\n4k DV', description: 'Show.S01E01.2160p.DV.mkv' } });
        const cases = [
            { name: 'exact then same then lower', startKey: '4k hdr', avoidDv5: false, tiers: [tier('4k hdr', [source('a', { seeders: 5 })]), tier('4k', [source('b', { seeders: 50 }), source('c', { seeders: 3 })]), tier('1080p', [source('d'), source('e', { seeders: 30 })]), tier('720p', [source('f')])] },
            { name: 'start key not offered', startKey: '4k dv', avoidDv5: false, tiers: [tier('4k hdr', [source('a', { seeders: 5 })]), tier('4k', [source('b', { seeders: 50 })]), tier('1080p', [source('d')])] },
            { name: 'no resolution key', startKey: 'web-dl', avoidDv5: false, tiers: [tier('8k', [source('z')]), tier('web-dl', [source('w')]), tier('4k', [source('b')]), tier('1080p', [source('d')])] },
            { name: 'top three by seeders, unknown by listed', startKey: '1080p', avoidDv5: false, tiers: [tier('1080p', [source('a', { seeders: null, listedSeeders: 9 }), source('b', { seeders: null, listedSeeders: 90 }), source('c', { seeders: null }), source('d', { seeders: null, listedSeeders: 40 })])] },
            { name: 'on disk always tested', startKey: '1080p', avoidDv5: false, tiers: [tier('1080p', [source('a', { seeders: 90 }), source('b', { seeders: 80 }), source('c', { seeders: 70 }), source('d', { seeders: 1, onDisk: 5 * GB }), source('e', { seeders: 0, onDisk: 4 * GB })])] },
            { name: 'dv5 last when avoided', startKey: '4k dv', avoidDv5: true, tiers: [tier('4k dv', [dv('a', 90), source('b', { seeders: 10, stream: { name: 'T\n4k DV', description: 'Show.S01E01.2160p.DV.HDR10.mkv' } })])] },
            { name: 'dv5 kept when avoided but all dv5', startKey: '4k dv', avoidDv5: true, tiers: [tier('4k dv', [dv('a', 9), dv('b', 90)])] },
            { name: 'empty tiers skipped', startKey: '4k', avoidDv5: false, tiers: [tier('4k', []), tier('1080p', [source('d')])] },
        ];
        check('steps', cases.map((x) => {
            setAvoidDolbyVision5(x.avoidDv5);
            const steps = stepOut(qualitySteps(x.tiers, x.startKey));
            setAvoidDolbyVision5(false);
            return { name: x.name, startKey: x.startKey, avoidDv5: x.avoidDv5, tiers: x.tiers, steps };
        }));
    });

    it('group, rank, resolution, fallback', () => {
        const stream = (name, infoHash, extra = {}) => ({ name, infoHash, deepLinks: { player: '/player/x/series/tt1/tt1%3A1%3A1' }, ...extra });
        const groups = [
            { addon: { manifest: { name: 'A' } }, streams: [
                stream('A\n4k HDR', 'AA', { fileIdx: 1, description: '👤 12 💾 14.2 GB', announce: ['udp://t'] }),
                stream('A\n4k HDR', 'aa', { fileIdx: 1, description: 'dup' }),
                stream('A\n1080p', 'bb', { behaviorHints: { videoSize: 3000000000 }, description: '💾 9 GB' }),
                stream('A', 'cc'),
                stream('A\n720p', undefined),
                stream('A\n720p', 'dd', { deepLinks: { player: '/player/x/series/tt1/tt1%3A1%3A2' } }),
            ] },
            { addon: { manifest: { name: 'B' } }, streams: [stream('B\n4k hdr', 'ee', { description: '👤 3 💾 800 MB' })] },
        ];
        const grouped = groupByQuality(groups, 'tt1:1:1');
        const live = new Map([['aa', { seeders: 4, trackers: 1 }], ['ee', { seeders: 40, trackers: 0, dht: true }], ['bb', { seeders: 99, trackers: 0 }]]);
        const ranked = rankTiers(grouped, live).map((t) => ({ key: t.key, label: t.label, best: t.best, weak: t.weak, sources: t.sources.map((s) => ({ infoHash: s.infoHash, fileIdx: s.fileIdx, addonName: s.addonName, listedSeeders: s.listedSeeders, size: s.size, seeders: s.seeders, trackers: s.trackers })) }));
        const keys = ['8k', '4k dv | hdr', '4k', '2160p', '1080p', '720p hdr', 'web-dl', '', '480p'];
        const fb = (tiers, lastKey) => fallbackTier(tiers, lastKey)?.key ?? null;
        const ft = [tier('8k', [source('z')]), tier('4k dv', [source('a', { seeders: 3 })]), tier('4k hdr', [source('b', { seeders: 30 })]), tier('1080p', [source('c')])];
        check('group', {
            groups, videoId: 'tt1:1:1', live: Array.from(live.entries()), ranked,
            resolutionOf: keys.map((key) => ({ key, resolution: resolutionOf(key) })),
            fallback: [
                { tiers: ft.map((t) => [t.key, t.best]), lastKey: '4k remux', result: fb(ft, '4k remux') },
                { tiers: ft.map((t) => [t.key, t.best]), lastKey: null, result: fb(ft, null) },
                { tiers: ft.map((t) => [t.key, t.best]), lastKey: '720p', result: fb(ft, '720p') },
                { tiers: [['8k', null]], lastKey: null, result: fb([tier('8k', [source('z', { seeders: null })])], null) },
            ],
        });
    });

    it('parse release', () => {
        const names = [
            'Show.Name.S01E02.2160p.WEB-DL.DV.HDR10.x265-GRP.mkv',
            'Show Name S02E10 1080p BluRay x264-GRP',
            'Show.Name.2019.S01E01.4K.UHD.BluRay.Remux.HDR10+.mkv',
            'Show_Name_s3e7_720p_WEBRip_x265',
            'Show Name - 1x05 - Title [480p].avi',
            'Movie.Title.2021.DoVi.2160p.WEB.H265',
            'Season 1/Show.Name.S01E03.1080i.HDTV.mkv',
            'random file.mkv',
        ];
        check('release', names.map((name) => ({ name, release: parseRelease(name), quality: parseQuality(name), rank: resolutionRank(parseQuality(name).resolution) })));
    });

    it('winner and hold', () => {
        const sources = [source('a', { size: 10 * GB }), source('b', { size: 2 * GB }), source('c', { size: null })];
        const cases = [
            { name: 'fastest per byte', rates: [['a', 10e6], ['b', 3e6], ['c', null]] },
            { name: 'null size counts as 1', rates: [['a', 10e6], ['c', 1]] },
            { name: 'none measured takes first', rates: [['a', null], ['b', 0]] },
            { name: 'no rates', rates: [] },
        ];
        const winners = cases.map((x) => ({ ...x, sizes: sources.map((s) => [s.infoHash, s.size]), winner: chooseWinner({ sources }, new Map(x.rates))?.infoHash ?? null }));
        winners.push({ name: 'no sources', rates: [], sizes: [], winner: chooseWinner({ sources: [] }, new Map())?.infoHash ?? null });
        const holds = [[1e6, 1e6], [2e6, 1e6], [1.99e6, 1e6], [0, 0], [5e6, 0]].map(([rate, needed]) => ({ rate, needed, hold: shouldHold(rate, needed) }));
        check('winner', { winner: winners, hold: holds });
    });
});
