// Drives a host app through the bridge (apps/contract/bridge.schema.json) the way the UI does,
// checks every required behaviour, and posts the verdict to the runner (scripts/contract.mjs).
// It speaks the same envelope as ui/src/common/Platform/shell/useShell.ts and ShellVideo.
(() => {
    const ipc = globalThis.chrome && globalThis.chrome.webview;
    const params = new URLSearchParams(location.search);
    const media = new URL('media/test.mkv', location.href).href;
    const events = [];
    const listeners = new Set();
    let init = null;

    const log = (line) => {
        document.getElementById('log').textContent += line + '\n';
        fetch('log', { method: 'POST', body: line }).catch(() => {});
    };
    const send = (method, ...args) => ipc.postMessage(JSON.stringify({ id: 0, type: 6, args: [method, ...args] }));

    if (ipc) {
        ipc.addEventListener('message', (message) => {
            let event;
            try { event = JSON.parse(message.data); } catch (e) { return log('bad message: ' + message.data); }
            if (event.type === 3) init = event;
            if (event.type === 1 && Array.isArray(event.args)) {
                const [name, arg] = event.args;
                const entry = { t: performance.now(), name, arg };
                events.push(entry);
                listeners.forEach((l) => l(entry));
            }
        });
    }

    // Resolves with the first event (from `since` on) that matches, or rejects after `ms`.
    const waitFor = (what, match, ms, since = 0) => new Promise((resolve, reject) => {
        const hit = events.find((e) => e.t >= since && match(e));
        if (hit) return resolve(hit);
        const timer = setTimeout(() => { listeners.delete(l); reject(new Error(`timeout waiting for ${what}`)); }, ms);
        const l = (e) => { if (e.t >= since && match(e)) { clearTimeout(timer); listeners.delete(l); resolve(e); } };
        listeners.add(l);
    });
    const prop = (name, test = () => true) => (e) => e.name === 'mpv-prop-change' && e.arg && e.arg.name === name && test(e.arg.data);
    const sleep = (ms) => new Promise((r) => setTimeout(r, ms));
    const latest = (name) => {
        for (let i = events.length - 1; i >= 0; i--) if (prop(name)(events[i])) return events[i].arg.data;
        return undefined;
    };

    const checks = [];
    const check = async (name, body) => {
        const start = performance.now();
        try {
            const detail = await body();
            checks.push({ name, ok: true, ms: Math.round(performance.now() - start), detail: detail ?? null });
            log(`ok   ${name}`);
        } catch (e) {
            checks.push({ name, ok: false, ms: Math.round(performance.now() - start), detail: String(e.message || e) });
            log(`FAIL ${name}: ${e.message || e}`);
        }
    };
    const expect = (cond, msg) => { if (!cond) throw new Error(msg); };

    const OBSERVED = ['aid', 'cache-buffering-state', 'demuxer-cache-time', 'duration', 'eof-reached', 'ffmpeg-version',
        'metadata', 'mpv-version', 'path', 'pause', 'paused-for-cache', 'seeking', 'sid', 'speed', 'sub-bold', 'sub-delay',
        'sub-pos', 'sub-scale', 'time-pos', 'track-list', 'vid', 'video-params', 'volume'];

    const run = async () => {
        await check('transport: chrome.webview exists', () => expect(ipc, 'globalThis.chrome.webview is missing'));
        if (!ipc) return;

        await check('INIT answers with shellVersion and streamingServerUrl', async () => {
            ipc.postMessage(JSON.stringify({ id: 0, type: 3 }));
            for (let i = 0; i < 50 && !init; i++) await sleep(100);
            expect(init, 'no INIT answer in 5 s');
            const rows = init.data.transport.properties.filter((r) => r.length >= 4 && r[1]);
            const props = Object.fromEntries(rows.map(([, name, , value]) => [name, value]));
            expect(typeof props.shellVersion === 'string' && props.shellVersion, 'shellVersion missing');
            expect('streamingServerUrl' in props, 'streamingServerUrl missing');
            const schema = await fetch('bridge.schema.json').then((r) => r.json());
            expect(props.bridgeVersion === String(schema.version), `bridgeVersion ${props.bridgeVersion}, the schema is ${schema.version}`);
            return props;
        });

        await check('app-ready is accepted', () => send('app-ready'));

        // Muted, and without a GPU when the runner asks (CI): vo/ao null.
        if (params.get('vo')) send('mpv-set-prop', ['vo', params.get('vo')]);
        send('mpv-set-prop', ['volume', 0]);
        send('mpv-set-prop', ['mute', 'yes']);
        OBSERVED.forEach((name) => send('mpv-observe-prop', name));

        let loadAt = 0;
        await check('loadfile plays the clip: path, duration ~10 s, 640x360', async () => {
            loadAt = performance.now();
            send('mpv-command', ['loadfile', media]);
            send('mpv-set-prop', ['pause', false]);
            await waitFor('path', prop('path', (d) => typeof d === 'string' && d.includes('test.mkv')), 15000, loadAt);
            const duration = await waitFor('duration', prop('duration', (d) => d > 0), 15000, loadAt);
            expect(Math.abs(duration.arg.data - 10) < 0.5, `duration ${duration.arg.data}`);
            const vp = await waitFor('video-params', prop('video-params', (d) => d && d.w), 15000, loadAt);
            expect(vp.arg.data.w === 640 && vp.arg.data.h === 360, `video-params ${JSON.stringify(vp.arg.data)}`);
        });

        await check('track-list: 1 video, 2 audio (eng, por), 1 subtitle', async () => {
            const tl = await waitFor('track-list', prop('track-list', (d) => Array.isArray(d) && d.length >= 4), 10000, loadAt);
            const by = (type) => tl.arg.data.filter((t) => t.type === type);
            expect(by('video').length === 1, 'video tracks');
            expect(by('audio').map((t) => t.lang).join(',') === 'eng,por', `audio ${JSON.stringify(by('audio'))}`);
            expect(by('sub').length === 1, 'subtitle tracks');
        });

        await check('time-pos advances while playing', async () => {
            const a = await waitFor('time-pos', prop('time-pos', (d) => d > 0.2), 10000, loadAt);
            const b = await waitFor('time-pos later', prop('time-pos', (d) => d > a.arg.data + 0.5), 5000, a.t);
            return { from: a.arg.data, to: b.arg.data };
        });

        await check('pause stops time-pos; unpause resumes it', async () => {
            const at = performance.now();
            send('mpv-set-prop', ['pause', true]);
            await waitFor('pause true', prop('pause', (d) => d === true), 3000, at);
            await sleep(400);
            const t1 = latest('time-pos');
            await sleep(1000);
            expect(latest('time-pos') === t1, `time-pos moved while paused (${t1} -> ${latest('time-pos')})`);
            const at2 = performance.now();
            send('mpv-set-prop', ['pause', false]);
            await waitFor('pause false', prop('pause', (d) => d === false), 3000, at2);
        });

        // The UI observes again on every player open: one message per change still (review M1).
        await check('observing a property again still sends each change once', async () => {
            send('mpv-observe-prop', 'speed');
            send('mpv-observe-prop', 'speed');
            await sleep(500);
            const at = performance.now();
            send('mpv-set-prop', ['speed', 1.25]);
            await waitFor('speed 1.25', prop('speed', (d) => d === 1.25), 3000, at);
            await sleep(500);
            const n = events.filter((e) => e.t >= at && prop('speed', (d) => d === 1.25)(e)).length;
            send('mpv-set-prop', ['speed', 1]);
            expect(n === 1, `${n} messages for one change`);
        });

        await check('time-pos set seeks to ~2 s', async () => {
            const at = performance.now();
            send('mpv-set-prop', ['time-pos', 2]);
            const hit = await waitFor('time-pos ~2', prop('time-pos', (d) => d >= 1.8 && d < 3.5), 5000, at);
            return hit.arg.data;
        });

        await check('aid switches to track 2', async () => {
            const at = performance.now();
            send('mpv-set-prop', ['aid', '2']); // the UI sends track ids as strings
            await waitFor('aid 2', prop('aid', (d) => Number(d) === 2), 5000, at);
        });

        // Turning subtitles off sends no change (mpv's 'no' isn't an integer; the UI clears its own
        // sid), so 'off' is proven by the change that switching back on produces.
        await check('sid switches off (no) and back on (1)', async () => {
            const initial = latest('sid');
            if (Number(initial) !== 1) {
                const at = performance.now();
                send('mpv-set-prop', ['sid', '1']);
                await waitFor('sid 1', prop('sid', (d) => Number(d) === 1), 5000, at);
            }
            send('mpv-set-prop', ['sid', 'no']);
            await sleep(500);
            const at = performance.now();
            send('mpv-set-prop', ['sid', '1']);
            await waitFor('sid 1 after no', prop('sid', (d) => Number(d) === 1), 5000, at);
            return { initial };
        });

        await check('speed and volume round-trip', async () => {
            const at = performance.now();
            send('mpv-set-prop', ['speed', 1.5]);
            send('mpv-set-prop', ['volume', 5]);
            await waitFor('speed 1.5', prop('speed', (d) => Math.abs(d - 1.5) < 0.01), 3000, at);
            await waitFor('volume 5', prop('volume', (d) => Math.abs(d - 5) < 0.01), 3000, at);
            send('mpv-set-prop', ['volume', 0]);
        });

        await check('the end of the file ends playback: mpv-event-ended eof', async () => {
            const at = performance.now();
            send('mpv-set-prop', ['speed', 4]);
            send('mpv-set-prop', ['time-pos', 7]);
            const ended = await waitFor('mpv-event-ended', (e) => e.name === 'mpv-event-ended', 10000, at)
                .catch((e) => { throw new Error(`${e.message} (time-pos ${latest('time-pos')}, pause ${latest('pause')}, eof-reached ${latest('eof-reached')}, speed ${latest('speed')})`); });
            expect(ended.arg && ended.arg.reason === 'eof', `reason ${JSON.stringify(ended.arg)}`);
        });

        await check('loadfile with start=+4 starts at ~4 s', async () => {
            const at = performance.now();
            send('mpv-command', ['loadfile', media, 'replace', '-1', 'start=+4']);
            send('mpv-set-prop', ['speed', 1]);
            send('mpv-set-prop', ['pause', false]);
            const hit = await waitFor('time-pos >= 4', prop('time-pos', (d) => d >= 3.8), 10000, at);
            expect(hit.arg.data < 6.5, `started at ${hit.arg.data}`);
        });

        // Smart play's swap: another file in place, at the same position.
        await check('loadfile replace while playing continues at the position given', async () => {
            const at = performance.now();
            send('mpv-command', ['loadfile', media, 'replace', '-1', 'start=+7']);
            const hit = await waitFor('time-pos >= 7', prop('time-pos', (d) => d >= 6.8), 5000, at);
            expect(hit.arg.data < 9, `continued at ${hit.arg.data}`);
        });

        // Smart play's start hold (player/target.ts): set before the load, the
        // file plays once cache-pause-wait seconds are buffered (at once here:
        // the clip is local); then the defaults come back.
        await check('a held start (cache-pause-initial, cache-pause-wait) plays, and the defaults come back', async () => {
            const at = performance.now();
            send('mpv-set-prop', ['cache-pause-wait', 4]);
            send('mpv-set-prop', ['cache-pause-initial', true]);
            send('mpv-command', ['loadfile', media, 'replace', '-1', 'start=+1']);
            send('mpv-set-prop', ['pause', false]);
            const a = await waitFor('time-pos from 1 s', prop('time-pos', (d) => d >= 1 && d < 3), 10000, at);
            await waitFor('time-pos advancing', prop('time-pos', (d) => d > a.arg.data + 0.5), 5000, a.t);
            send('mpv-set-prop', ['cache-pause-initial', false]);
            send('mpv-set-prop', ['cache-pause-wait', 1]);
            return { started: Math.round(performance.now() - at) };
        });

        // A second screen (HDMI, mirroring): an app that declares externalDisplay moves the video
        // there and back without stopping it. The runner turns a simulated display on and off
        // (Android's overlay display); apps without the capability skip it.
        const capability = (name) => {
            const props = init && init.data && init.data.transport && init.data.transport.properties;
            return (props || []).some((p) => Array.isArray(p) && p[1] === name && p[3] === 'true');
        };
        if (capability('externalDisplay')) {
            await check('a second screen takes the video and gives it back, playing on', async () => {
                const display = (on) => fetch(`display?on=${on ? 1 : 0}`, { method: 'POST' });
                try {
                    const at = performance.now();
                    send('mpv-command', ['loadfile', media, 'replace', '-1', 'start=+1']);
                    send('mpv-set-prop', ['pause', false]);
                    await waitFor('playing', prop('time-pos', (d) => d >= 1.5), 10000, at);
                    const on = performance.now();
                    await display(true);
                    const shown = await waitFor('external-display with a name', (e) => e.name === 'external-display' && e.arg && e.arg.name, 15000, on);
                    const t1 = latest('time-pos');
                    await waitFor('time-pos advancing on the second screen', prop('time-pos', (d) => d > t1 + 1), 5000, shown.t);
                    const off = performance.now();
                    await display(false);
                    const back = await waitFor('external-display back (name null)', (e) => e.name === 'external-display' && e.arg && e.arg.name === null, 15000, off);
                    const t2 = latest('time-pos');
                    await waitFor('time-pos advancing back on the app', prop('time-pos', (d) => d > t2 + 1), 5000, back.t);
                    expect(latest('vid') !== 'no' && latest('vid') !== false, `vid ${latest('vid')}`);
                    return { screen: shown.arg.name, size: `${shown.arg.width}x${shown.arg.height}` };
                } finally {
                    await display(false);
                }
            });
        }

        // Screens that only take mirroring: an app that declares nearbyScreens answers a search
        // with nearby-screens signals (the runner grants the permission; an emulator finds none).
        if (capability('nearbyScreens')) {
            await check('find-nearby-screens answers with nearby-screens', async () => {
                const at = performance.now();
                send('find-nearby-screens');
                const first = await waitFor('nearby-screens', (e) => e.name === 'nearby-screens' && e.arg && Array.isArray(e.arg.screens), 5000, at);
                expect(first.arg.denied !== true, 'the permission was refused');
                return { searching: first.arg.searching, screens: first.arg.screens.length };
            });
        }

        await check('stop ends playback: mpv-event-ended stop', async () => {
            const at = performance.now();
            send('mpv-command', ['stop']);
            const ended = await waitFor('mpv-event-ended', (e) => e.name === 'mpv-event-ended', 5000, at);
            expect(ended.arg && ended.arg.reason === 'stop', `reason ${JSON.stringify(ended.arg)}`);
        });

        await check('win-set-visibility fullscreen on and off', async () => {
            const at = performance.now();
            send('win-set-visibility', { fullscreen: true });
            await waitFor('isFullscreen true', (e) => e.name === 'win-visibility-changed' && e.arg && e.arg.isFullscreen === true, 5000, at);
            const at2 = performance.now();
            send('win-set-visibility', { fullscreen: false });
            await waitFor('isFullscreen false', (e) => e.name === 'win-visibility-changed' && e.arg && e.arg.isFullscreen === false, 5000, at2);
        });
    };

    run().finally(() => {
        const verdict = {
            ok: checks.length > 0 && checks.every((c) => c.ok),
            app: (checks.find((c) => c.name.startsWith('INIT')) || {}).detail || null,
            checks,
            userAgent: navigator.userAgent,
        };
        log(verdict.ok ? 'PASSED' : 'FAILED');
        fetch('result', { method: 'POST', body: JSON.stringify(verdict) }).catch(() => {});
    });
})();
