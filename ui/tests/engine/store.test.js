// Copyright (C) 2017-2026 Smart code 203358507

// The engine store: patches apply on top of their revision only; anything
// else (a gap, another boot) fetches the whole document.

const { default: applyPatch } = require('../../src/engine/patch');

describe('applyPatch', () => {
    it('copies only the changed path', () => {
        const doc = { downloads: { a: { rate: 1 }, b: { rate: 2 } }, disk: { free: 1 } };
        const next = applyPatch(doc, [
            { op: 'replace', path: '/downloads/a/rate', value: 5 },
            { op: 'add', path: '/downloads/c~1d', value: { rate: 0 } },
            { op: 'remove', path: '/disk/free' },
        ]);
        expect(next).toEqual({ downloads: { a: { rate: 5 }, b: { rate: 2 }, 'c/d': { rate: 0 } }, disk: {} });
        expect(next.downloads.b).toBe(doc.downloads.b);
        expect(doc.downloads.a.rate).toBe(1);
    });
});

describe('store', () => {
    class FakeEventSource {
        constructor(url) {
            this.url = url;
            this.listeners = {};
            FakeEventSource.last = this;
        }
        addEventListener(name, fn) {
            this.listeners[name] = fn;
        }
        emit(name, data) {
            this.listeners[name]({ data: JSON.stringify(data) });
        }
        close() {
            this.closed = true;
        }
    }

    let store;
    let served;
    beforeEach(() => {
        jest.resetModules();
        global.EventSource = FakeEventSource;
        served = { bootId: 'b', rev: 9, state: { downloads: {}, disk: { free: 9 }, incoming: null } };
        global.fetch = jest.fn(() => Promise.resolve({ ok: true, status: 200, json: () => Promise.resolve(served) }));
        store = require('../../src/engine/store');
    });
    afterEach(() => {
        store.resetEngineStore();
        delete global.EventSource;
    });

    it('takes the snapshot, then patches in order; a gap refetches', async () => {
        store.setBaseUrl('http://engine/');
        expect(FakeEventSource.last.url).toBe('http://engine/state/stream');
        expect(store.getSnapshot().status).toBe('connecting');
        FakeEventSource.last.emit('snapshot', { bootId: 'b', rev: 1, state: { downloads: {}, disk: { free: 1 }, incoming: null } });
        expect(store.getSnapshot()).toMatchObject({ status: 'live', rev: 1, state: { disk: { free: 1 } } });

        FakeEventSource.last.emit('patch', { bootId: 'b', rev: 2, ops: [{ op: 'replace', path: '/disk/free', value: 2 }] });
        expect(store.getSnapshot()).toMatchObject({ rev: 2, state: { disk: { free: 2 } } });
        expect(global.fetch).not.toHaveBeenCalled();

        FakeEventSource.last.emit('patch', { bootId: 'b', rev: 5, ops: [{ op: 'replace', path: '/disk/free', value: 5 }] });
        expect(store.getSnapshot().rev).toBe(2);
        await new Promise((resolve) => setTimeout(resolve, 0));
        expect(global.fetch).toHaveBeenCalledTimes(1);
        expect(store.getSnapshot()).toMatchObject({ rev: 9, state: { disk: { free: 9 } } });
    });

    it('falls back to polling after repeated stream errors', async () => {
        global.fetch = jest.fn(() => Promise.resolve({ ok: false, status: 404, json: () => Promise.resolve({}) }));
        store.setBaseUrl('http://other/');
        const es = FakeEventSource.last;
        es.onerror();
        es.onerror();
        expect(es.closed).toBeFalsy(); // it reconnects by itself
        es.onerror();
        expect(es.closed).toBe(true);
        await new Promise((resolve) => setTimeout(resolve, 0));
        expect(store.getSnapshot().status).toBe('unsupported');
    });

    // A real EventSource fails once and stops on an answer that isn't a
    // stream (a 404 from a server that isn't Turbo): no third error comes.
    it('polls at once when the stream closes for good, and marks a 404 unsupported', async () => {
        global.fetch = jest.fn(() => Promise.resolve({ ok: false, status: 404, json: () => Promise.resolve({}) }));
        store.setBaseUrl('http://plain/');
        const es = FakeEventSource.last;
        es.readyState = 2;
        es.onerror();
        expect(es.closed).toBe(true);
        await new Promise((resolve) => setTimeout(resolve, 0));
        expect(store.getSnapshot().status).toBe('unsupported');
    });

    it('a poll of the same revision changes nothing', async () => {
        const doc = { bootId: 'same', rev: 3, state: { disk: { free: 1 } } };
        global.fetch = jest.fn(() => Promise.resolve({ ok: true, status: 200, json: () => Promise.resolve(doc) }));
        store.setBaseUrl('http://same/');
        await store.sync();
        const first = store.getSnapshot();
        await store.sync();
        expect(store.getSnapshot()).toBe(first);
    });
});
