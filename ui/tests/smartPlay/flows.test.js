// Flow tests: today's picker and download race against a fake engine (the
// real downloads.ts and serverApi.ts, over a fake fetch). Each scenario
// records the choice and every call that changes the engine (temporary and
// kept adds, deletes, with the second they happen), kept as JSON
// (vectorFile.js): the parity oracle for the engine's play service (cleanup
// plan Part 3). The hooks around them (useSmartPlay, useNextSlot,
// useNowWatch) need a renderer the tests don't have; they reach the engine
// only through these functions.

const { checkVectors } = require('./vectorFile');

jest.mock('stremio/core', () => ({ useCore: () => null }));

const store = new Map();
global.localStorage = {
    getItem: (key) => store.has(key) ? store.get(key) : null,
    setItem: (key, value) => store.set(key, String(value)),
    removeItem: (key) => store.delete(key),
};

const { pick } = require('../../src/smartPlay/picker');
const { RateMeter } = require('../../src/smartPlay/supply');
const { qualitySteps } = require('../../src/smartPlay/candidates');
const { planEpisode } = require('../../src/smartPlay/seasonPlan');
const { startDownload, keepSource, retryElsewhere, takeEnded } = require('../../src/smartPlay/manualDownload');
const { setBaseUrl, resetEngineStore } = require('../../src/engine/store');

const GB = 1e9;
const MB = 1e6;
const BASE = 'http://engine/';

// The fake engine: records by infoHash:fileIdx; each torrent downloads at
// its speed (bytes/s) from when its first record is added.
class FakeEngine {
    constructor(speeds = {}, records = []) {
        this.speeds = speeds;
        this.records = new Map(records.map((r) => [`${r.infoHash}:${r.fileIdx}`, r]));
        this.since = new Map();
        this.t0 = Date.now();
        this.log = [];
        this.addonStreams = {};
        this.rev = 0;
        FakeEngine.boots = (FakeEngine.boots ?? 0) + 1;
        this.bootId = `fake-${FakeEngine.boots}`;
    }

    at() {
        return Math.round((Date.now() - this.t0) / 100) / 10;
    }

    json(body, status = 200) {
        return Promise.resolve({ ok: status < 400, status, json: () => Promise.resolve(body) });
    }

    fetch(input, init = {}) {
        const url = new URL(String(input));
        const method = init.method ?? 'GET';
        if (url.host === 'addon') {
            const videoId = decodeURIComponent(url.pathname.split('/').pop().replace(/\.json$/, ''));
            return this.json({ streams: this.addonStreams[videoId] ?? [] });
        }
        const parts = url.pathname.split('/').filter(Boolean);
        if (parts[0] === 'state' && method === 'GET') {
            this.rev += 1;
            return this.json({ bootId: this.bootId, rev: this.rev, state: { downloads: Object.fromEntries(this.records), disk: null, incoming: null } });
        }
        if (parts[0] === 'downloads' && parts.length === 1 && method === 'GET') {
            return this.json(Array.from(this.records.values()));
        }
        if (parts[0] === 'downloads' && parts.length === 1 && method === 'POST') {
            const body = JSON.parse(init.body);
            const key = `${body.infoHash}:${body.fileIdx}`;
            const existing = this.records.get(key);
            this.log.push({ t: this.at(), op: existing === undefined ? 'add' : 'renew', infoHash: body.infoHash, fileIdx: body.fileIdx, kind: body.kind ?? 'kept', origin: body.origin ?? null, startFraction: body.startFraction ?? null, order: body.order ?? null, videoId: body.meta?.videoId ?? null });
            if (!this.since.has(body.infoHash)) {
                this.since.set(body.infoHash, Date.now());
            }
            const kind = existing?.kind === 'kept' || body.kind !== 'temporary' ? 'kept' : 'temporary';
            const record = { infoHash: body.infoHash, fileIdx: body.fileIdx, kind, origins: [body.origin ?? 'manual'], state: 'downloading', bytesCompleted: 0, size: 10 * GB, meta: body.meta };
            this.records.set(key, record);
            return this.json(record);
        }
        if (parts[0] === 'downloads' && method === 'DELETE') {
            this.log.push({ t: this.at(), op: 'delete', infoHash: parts[1], fileIdx: parts[2] !== undefined ? Number(parts[2]) : -1 });
            this.records.delete(`${parts[1]}:${parts[2]}`);
            return this.json({});
        }
        if (parts[0] === 'downloads' && method === 'PATCH') {
            this.log.push({ t: this.at(), op: 'patch', infoHash: parts[1], fileIdx: Number(parts[2]), patch: JSON.parse(init.body) });
            return this.json({});
        }
        if (parts[1] === 'stats.json') {
            const since = this.since.get(parts[0]);
            const speed = this.speeds[parts[0]] ?? 0;
            return this.json(since === undefined ? null : { downloaded: Math.round(speed * (Date.now() - since) / 1000) });
        }
        return this.json({ error: 'not found' }, 404);
    }
}

let engine;
beforeEach(() => {
    jest.useFakeTimers({ now: new Date('2026-12-04T12:00:00Z') });
    store.clear();
    engine = new FakeEngine();
    global.fetch = jest.fn((input, init) => engine.fetch(input, init));
    resetEngineStore();
    setBaseUrl(BASE);
});
afterEach(() => {
    resetEngineStore();
    jest.useRealTimers();
});

const source = (infoHash, extra = {}) => ({ infoHash, fileIdx: 0, size: 10 * GB, seeders: 20, listedSeeders: null, onDisk: null, trackers: ['udp://t'], stream: { name: 'T\n4k', description: '' }, addonName: 'T', ...extra });
const tier = (key, sources) => ({ key, label: key, sources, best: sources[0]?.seeders ?? null, weak: false, progress: null, disk: null });
const summary = (result) => result === null ? null : { source: result.source.infoHash, step: result.step.key, ratio: result.ratio === null ? null : Math.round(result.ratio * 100) / 100, weak: result.weak, passed: result.passed.map((p) => p.step.key), owned: result.owned };

// A 10 GB file over 3600 s needs ~2.78 MB/s; healthy at 1.25x that.
const runPick = async ({ speeds, tiers, startKey = '4k', records = [], startFraction = 0, runtime = 3600, cancelAt = null, keep = null, trusted = null, until = 90000 }) => {
    engine = new FakeEngine(speeds, records);
    const controller = new AbortController();
    const events = [];
    const done = pick({
        baseUrl: BASE,
        steps: qualitySteps(tiers, startKey),
        startFraction,
        runtime,
        records,
        meter: new RateMeter(),
        signal: controller.signal,
        onStepDown: (from, _best, to) => events.push({ t: engine.at(), stepDown: [from.key, to.key] }),
        keep: keep === null ? undefined : () => tiers.flatMap((t) => t.sources).find((s) => s.infoHash === keep),
        trusted: trusted === null ? undefined : (s) => trusted.includes(s.infoHash),
    }).then(summary, (error) => ({ error: error.name }));
    if (cancelAt !== null) {
        await jest.advanceTimersByTimeAsync(cancelAt);
        controller.abort();
    }
    await jest.advanceTimersByTimeAsync(until);
    return { result: await done, events, calls: engine.log };
};

describe('flows', () => {
    it('picker', async () => {
        const scenarios = [
            { name: 'fast source wins after healthy long enough', speeds: { a: 10 * MB, b: 1 * MB, c: 0 }, tiers: [tier('4k', [source('a'), source('b'), source('c')])] },
            { name: 'all measured, best ratio', speeds: { a: 5 * MB, b: 8 * MB }, tiers: [tier('4k', [source('a'), source('b')])] },
            { name: 'on disk wins at once', speeds: { a: 10 * MB }, tiers: [tier('4k', [source('a'), source('d', { onDisk: 10 * GB })])] },
            { name: 'step down when the 4k step is slow', speeds: { a: 1 * MB, b: 2 * MB, p: 6 * MB }, tiers: [tier('4k', [source('a'), source('b')]), tier('1080p', [source('p', { size: 3 * GB })])] },
            { name: 'nothing healthy plays the healthiest, weak', speeds: { a: 1 * MB, p: 0.5 * MB }, tiers: [tier('4k', [source('a')]), tier('1080p', [source('p', { size: 3 * GB })])] },
            { name: 'kept record is measured, not added or deleted', speeds: { k: 1 * MB, t: 9 * MB }, tiers: [tier('4k', [source('k'), source('t')])], records: [{ infoHash: 'k', fileIdx: 0, kind: 'kept', origins: ['manual'], bytesCompleted: 0, state: 'downloading' }] },
            { name: 'bytes already on disk lower the need', speeds: { a: 2.5 * MB }, tiers: [tier('4k', [source('a')])], records: [{ infoHash: 'a', fileIdx: 0, kind: 'temporary', origins: ['picker'], bytesCompleted: 5 * GB, state: 'downloading' }] },
            { name: 'resume point keeps the per-second need', speeds: { a: 2 * MB }, tiers: [tier('4k', [source('a')])], startFraction: 0.5 },
            { name: 'trusted source wins at once', speeds: { a: 0, b: 10 * MB }, tiers: [tier('4k', [source('a'), source('b')])], trusted: ['a'] },
            { name: 'cancel keeps the leader played now', speeds: { a: 0, b: 2 * MB }, tiers: [tier('4k', [source('a'), source('b')])], cancelAt: 5000, keep: 'b' },
            { name: 'unknown runtime waits the step timeout', speeds: { a: 9 * MB }, tiers: [tier('4k', [source('a')])], runtime: null },
            { name: 'unmeasured step times out at 20 s', speeds: { a: 0, b: 0 }, tiers: [tier('4k', [source('a'), source('b')])], until: 60000 },
        ];
        const out = [];
        for (const s of scenarios) {
            out.push({ name: s.name, ...(await runPick(s)) });
        }
        checkVectors('flow-picker', out.map((o, i) => ({ ...o, speeds: scenarios[i].speeds, startFraction: scenarios[i].startFraction ?? 0, runtime: scenarios[i].runtime === undefined ? 3600 : scenarios[i].runtime })));
    });

    it('downloads', async () => {
        const show = { id: 'tt1', type: 'series', name: 'Show', poster: null };
        const waitJobs = async () => {
            await jest.advanceTimersByTimeAsync(90000);
            return takeEnded().map((job) => ({ kind: job.kind, quality: job.quality, bytes: job.bytes, episodes: job.episodes.map((ep) => ({ videoId: ep.planned.videoId, state: ep.state, winner: ep.winner?.infoHash ?? null })) }));
        };
        const offer = (episode, tiers, extra = {}) => ({ videoId: `tt1:1:${episode}`, season: 1, episode, title: null, unaired: false, downloading: false, tiers, ...extra });
        const out = [];

        // A season: a pack shared by every episode, plus single-episode files.
        engine = new FakeEngine({ pack: 6 * MB, e1: 9 * MB, e2: 1 * MB });
        const pack = (ep) => source('pack', { fileIdx: ep, size: 2 * GB, seeders: 50 });
        const season = [
            planEpisode(offer(1, [tier('1080p', [pack(1), source('e1', { size: 2 * GB, seeders: 10 })])]), '1080p'),
            planEpisode(offer(2, [tier('1080p', [pack(2), source('e2', { size: 2 * GB, seeders: 10 })])]), '1080p'),
            planEpisode(offer(3, [tier('1080p', [pack(3)])]), '1080p'),
        ];
        startDownload(BASE, show, 'season', '1080p', '1080p', season);
        out.push({ name: 'season race, pack tested once', jobs: await waitJobs(), calls: engine.log });

        // One episode where a source is already kept: never re-added as a test.
        engine = new FakeEngine({ k: 3 * MB, t: 1 * MB }, [{ infoHash: 'k', fileIdx: 0, kind: 'kept', origins: ['manual'], bytesCompleted: 0, state: 'downloading' }]);
        startDownload(BASE, show, 'episode', '4k', '4k', [planEpisode(offer(4, [tier('4k', [source('k'), source('t')])]), '4k')]);
        out.push({ name: 'episode race with a kept source', jobs: await waitJobs(), calls: engine.log });

        // Nothing measured: the best seeded source is kept.
        engine = new FakeEngine({});
        startDownload(BASE, show, 'episode', '4k', '4k', [planEpisode(offer(5, [tier('4k', [source('x', { seeders: 5 }), source('y', { seeders: 50 })])]), '4k')]);
        out.push({ name: 'nothing measured keeps the best seeded', jobs: await waitJobs(), calls: engine.log });

        // A source chosen from the list: kept with no race.
        engine = new FakeEngine({});
        const planned = planEpisode(offer(6, [tier('4k', [source('m')])]), '4k');
        keepSource(BASE, show, '4k', planned, planned.sources[0]);
        out.push({ name: 'keep a chosen source', jobs: await waitJobs(), calls: engine.log });

        // Try another source for a stalled kept file.
        engine = new FakeEngine({ s2: 8 * MB, s3: 2 * MB }, [{ infoHash: 'stalled', fileIdx: 0, kind: 'kept', origins: ['manual'], bytesCompleted: 1 * GB, size: 10 * GB, state: 'downloading', meta: { metaId: 'tt1', videoId: 'tt1:1:7', type: 'series', season: 1, episode: 7, name: 'Show' } }]);
        const stream = (name, infoHash, title) => ({ name, infoHash, fileIdx: 0, title, sources: ['udp://t'] });
        engine.addonStreams['tt1:1:7'] = [stream('T\n4k', 'stalled', '👤 90 💾 10 GB'), stream('T\n4k', 's2', '👤 30 💾 10 GB'), stream('T\n4k', 's3', '👤 60 💾 10 GB'), stream('T\n1080p', 's4', '👤 99 💾 3 GB')];
        const addons = [{ transportUrl: 'http://addon/manifest.json', manifest: { name: 'T', types: ['series'], resources: ['stream'], idPrefixes: ['tt'] } }];
        const retried = retryElsewhere(BASE, addons, engine.records.get('stalled:0'));
        const jobs = await waitJobs();
        out.push({ name: 'retry elsewhere', retried: await retried, jobs, calls: engine.log });

        checkVectors('flow-downloads', out);
    });
});
