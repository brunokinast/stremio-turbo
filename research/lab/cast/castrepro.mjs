// Casting from the real UI, end to end, on this PC (docs/roadmap/casting-cleanup/plan.md, Part 0).
// Drives the Windows app's web UI through DevTools the way a user does (opens a video, taps the
// cast button, picks a row or a method) against a stand-in TV (faketv.mjs) and a headless Edge as
// the TV's browser, and prints what each path did and how long it took. The engine API alone was
// all earlier tests drove; what broke on a real TV was the UI and core in between.
//
// Needs: the app on DevTools port 9222 (WEBVIEW2_ADDITIONAL_BROWSER_ARGUMENTS=--remote-debugging-port=9222)
// with the engine to test (mise run dev, or the installed app), and a video file.
// Usage: node research/lab/cast/castrepro.mjs <video file> [dlna,leave,browser,mediaserver]

import { spawn } from 'node:child_process';
import fs from 'node:fs';
import http from 'node:http';
import path from 'node:path';
import { appPage, cdp, evaluate } from '../../../scripts/cdp.mjs';
import { browseMediaServer, lanAddress, startTV } from './faketv.mjs';

const [file, which = 'dlna,browser,mediaserver'] = process.argv.slice(2);
// A file is served from this PC; an http URL (an engine torrent URL: /<infoHash>/<fileIdx>) is cast as is.
const isUrl = /^https?:\/\//.test(file ?? '');
if (!file || (!isUrl && !fs.existsSync(file))) {
    console.error('usage: node castrepro.mjs <video file | engine URL> [dlna,leave,browser,mediaserver]');
    process.exit(2);
}
const paths = which.split(',');
const sleep = (ms) => new Promise((r) => setTimeout(r, ms));
const until = async (check, ms, step = 250) => {
    const end = Date.now() + ms;
    while (Date.now() < end) {
        const v = await check();
        if (v) return v;
        await sleep(step);
    }
    return null;
};

// The video, on the LAN address (a TV fetches from there), with Range support.
function serveFile(f) {
    const size = fs.statSync(f).size;
    const type = f.endsWith('.mp4') ? 'video/mp4' : 'video/x-matroska';
    const server = http.createServer((req, res) => {
        const m = /bytes=(\d+)-(\d*)/.exec(req.headers.range ?? '');
        const start = m ? Number(m[1]) : 0;
        const end = m && m[2] ? Math.min(Number(m[2]), size - 1) : size - 1;
        res.writeHead(m ? 206 : 200, { 'Content-Type': type, 'Accept-Ranges': 'bytes', 'Content-Length': end - start + 1, ...(m ? { 'Content-Range': `bytes ${start}-${end}/${size}` } : {}) });
        if (req.method === 'HEAD') return res.end();
        fs.createReadStream(f, { start, end }).pipe(res);
    });
    return new Promise((r) => server.listen(0, lanAddress(), () => r({ url: `http://${lanAddress()}:${server.address().port}/${encodeURIComponent(path.basename(f))}`, close: () => server.close() })));
}

// In the page: click the element whose own text is `text` (a button or row), or the cast button.
const clickText = (text) => `(() => {
    const all = [...document.querySelectorAll('body *')].filter((e) => e.offsetParent !== null && e.textContent.trim() === ${JSON.stringify(text)});
    const el = all.find((e) => ![...e.children].some((c) => c.textContent.trim() === ${JSON.stringify(text)})) ?? all[0];
    if (!el) return false;
    const target = el.closest('button, [class*="option"], [class*="button"]') ?? el;
    target.dispatchEvent(new MouseEvent('mousedown', { bubbles: true }));
    target.click();
    return true;
})()`;
const openCastSheet = `(() => {
    const visible = (e) => e.offsetParent !== null;
    if ([...document.querySelectorAll('[class*="cast-sheet"]')].some(visible)) return 'open';
    // The controller's cast button while casting, else the control bar's (stremio-icons' "cast"; the icons carry no name in the DOM).
    const icon = [...document.querySelectorAll('[class*="cast-controller"] [class*="casting"] svg path, [class*="control-bar-button"] svg path')].find((p) => p.getAttribute('d')?.startsWith('M91.54 104'));
    const button = icon?.closest('button, [class*="control-bar-button"]');
    if (!button) return 'no cast button';
    button.dispatchEvent(new MouseEvent('mousedown', { bubbles: true }));
    button.click();
    return 'clicked';
})()`;
const sheetText = `[...document.querySelectorAll('[class*="cast-sheet"]')].map((e) => e.innerText).join('\\n')`;
const controllerText = `[...document.querySelectorAll('[class*="cast-controller"]')].map((e) => e.innerText).join('\\n')`;
const miniBarText = `[...document.querySelectorAll('[class*="cast-mini-bar"]')].map((e) => e.innerText).join('\\n')`;
// The engine's cast state (the UI's one source).
const casting = `fetch('http://127.0.0.1:11470/state').then((r) => r.json()).then((s) => JSON.stringify(s.state.cast))`;
const session = async (c) => JSON.parse(await evaluate(c, casting) ?? 'null')?.session ?? null;
const clickSelector = (sel) => `(() => { const b = document.querySelector(${JSON.stringify(sel)}); if (!b) return false; b.dispatchEvent(new MouseEvent('mousedown', { bubbles: true })); b.click(); return true; })()`;
// Open a TV's row in the sheet (a tap opens it; nothing plays yet).
const openTV = async (c, name) => {
    // the TV playing now is open already; a tap would close it
    if (/or play it another way/i.test(await evaluate(c, sheetText) ?? '')) return true;
    await evaluate(c, clickText(name));
    return until(async () => /or play it another way/i.test(await evaluate(c, sheetText) ?? ''), 5000);
};

async function openPlayer(c, url) {
    // CASTREPRO_META=<type>/<id>[/<videoId>]: the player gets that title's details from Cinemeta
    // (its name, poster and backdrop on the controller: the README's shots).
    const meta = process.env.CASTREPRO_META?.split('/');
    const tail = meta ? ['https://v3-cinemeta.strem.io/manifest.json', 'https://v3-cinemeta.strem.io/manifest.json', meta[0], meta[1], meta[2] ?? meta[1]]
        .map((p) => '/' + encodeURIComponent(p)).join('') : '';
    await evaluate(c, `window.core.encodeStream({ url: ${JSON.stringify(url)}, name: 'castrepro', description: 'castrepro' }).then((e) => { location.hash = '#/player/' + encodeURIComponent(e) + ${JSON.stringify(tail)}; return true; })`, { strict: true });
    // The control bar shows once the player is up.
    return until(() => evaluate(c, `!!document.querySelector('[class*="control-bar-button"]')`), 30000);
}

// Stop from the controller, as a person would; the engine directly if it isn't up.
async function stopCasting(c) {
    if (!(await evaluate(c, clickText('Stop')))) {
        const s = await session(c);
        if (s) await evaluate(c, `fetch('http://127.0.0.1:11470/casting/${encodeURIComponent(s.deviceId)}/player/stop', { method: 'POST' }).then(() => true)`);
    }
    await until(async () => !['connecting', 'playing', 'paused', 'buffering'].includes((await session(c))?.status), 10000);
}

// CASTREPRO_SHOTS=<folder>: the screen as a phone shows it, upright and turned (S25 sizes), to
// check a layout fits both ways.
async function shots(c, dir, name) {
    fs.mkdirSync(dir, { recursive: true });
    for (const [label, width, height] of [['portrait', 384, 832], ['landscape', 832, 384]]) {
        await c.send('Emulation.setDeviceMetricsOverride', { width, height, deviceScaleFactor: 2, mobile: true, screenOrientation: { type: label === 'portrait' ? 'portraitPrimary' : 'landscapePrimary', angle: label === 'portrait' ? 0 : 90 } });
        await sleep(700);
        const { data } = await c.send('Page.captureScreenshot', { format: 'png', fromSurface: true });
        fs.writeFileSync(path.join(dir, `${name}-${label}.png`), Buffer.from(data, 'base64'));
    }
    await c.send('Emulation.clearDeviceMetricsOverride');
}

const results = [];
const record = (path, ok, detail) => {
    results.push({ path, ok, ...detail });
    console.log(`${ok ? 'OK  ' : 'FAIL'} ${path}: ${JSON.stringify(detail)}`);
};

// CASTREPRO_TV_NAME: the stand-in TV's name (the README's shots say "Living room TV").
const tv = await startTV(process.env.CASTREPRO_TV_NAME ? { name: process.env.CASTREPRO_TV_NAME } : {});
const media = isUrl ? { url: file, close: () => {} } : await serveFile(file);
const page = await appPage(process.env.CDP_PORT || 9222, ['http://127.0.0.1:11470/web/', 'http://127.0.0.1:8080/']);
const c = await cdp(page.webSocketDebuggerUrl);
await c.send('Runtime.enable');
await c.send('Network.enable');
// The page's own errors and failed requests, so a failing path says why.
c.on((m) => {
    if (m.method === 'Network.requestWillBeSent' && /\/cast\/|\/casting/.test(m.params.request.url)) console.log('page request:', m.params.request.method, m.params.request.url.slice(0, 160));
    if (m.method === 'Network.loadingFailed') console.log('page request failed:', m.params.errorText, m.params.blockedReason ?? '', m.params.corsErrorStatus?.corsError ?? '');
    if (m.method === 'Network.responseReceived' && m.params.response.status >= 400) console.log('page request failed:', m.params.response.status, m.params.response.url.slice(0, 200));
    if (m.method === 'Runtime.exceptionThrown') console.log('page exception:', m.params.exceptionDetails.exception?.description?.split('\n')[0] ?? m.params.exceptionDetails.text);
    if (m.method === 'Runtime.consoleAPICalled' && m.params.type === 'error') console.log('page error:', m.params.args.map((a) => a.value ?? a.description).join(' ').slice(0, 300));
});
console.log(`TV "${tv.name}" at ${tv.location}; video at ${media.url}`);

try {
    if (!(await openPlayer(c, media.url))) throw new Error('the player did not open');

    if (paths.includes('dlna')) {
        const t0 = Date.now();
        await evaluate(c, openCastSheet);
        const listed = await until(async () => (await evaluate(c, sheetText))?.includes(tv.name), 30000, 500);
        const sheet = await evaluate(c, sheetText);
        if (!listed) {
            record('dlna', false, { step: 'listed', sheet, core: await evaluate(c, casting), tvSaw: tv.events.filter((e) => e.what === 'M-SEARCH').length });
        } else {
            const listedAfter = Date.now() - t0;
            const opened = await openTV(c, tv.name);
            if (process.env.CASTREPRO_SHOTS) await shots(c, process.env.CASTREPRO_SHOTS, 'sheet');
            const t1 = Date.now();
            await evaluate(c, clickSelector(`[aria-label="Play on ${tv.name}"]`));
            const played = await until(() => tv.events.find((e) => e.what === 'fetched'), 30000);
            const controller = await until(async () => {
                const text = await evaluate(c, controllerText);
                return text?.includes(`Playing on ${tv.name}`) ? text : null;
            }, 15000, 500);
            if (process.env.CASTREPRO_SHOTS && controller) await shots(c, process.env.CASTREPRO_SHOTS, 'controller');
            const s = await session(c);
            record('dlna', !!played && played.status < 300 && !!controller, {
                listedAfterMs: listedAfter, openedTV: !!opened, bytesAfterMs: played ? Date.now() - t1 : null, fetch: played ?? tv.state.fetchStatus,
                tvEvents: tv.events.filter((e) => e.what !== 'M-SEARCH').map((e) => e.what), session: s && { status: s.status, kind: s.kind, title: s.title, position: s.position },
                controller: controller?.replace(/\n+/g, ' | ').slice(0, 160) ?? await evaluate(c, controllerText),
            });

            // Leaving the player: the TV keeps playing, a mini bar shows it, core's player model stays loaded.
            if (paths.includes('leave') && controller) {
                const href = await evaluate(c, 'location.href');
                await evaluate(c, `location.hash = '#/'; true`);
                const bar = await until(async () => (await evaluate(c, miniBarText)) || null, 10000);
                const kept = await evaluate(c, `window.core.getState('player').then((p) => !!p.selected)`);
                // the player stays mounted, hidden (parked): the same one opens again
                await evaluate(c, `(() => { const p = document.querySelector('[class*="player-container"]'); if (p) p.dataset.castrepro = 'parked'; return !!p; })()`);
                const parked = await evaluate(c, `(() => { const p = document.querySelector('[class*="player-container"]'); return p ? getComputedStyle(p.closest('.route-container')).display : 'unmounted'; })()`);
                const live = await session(c);
                await evaluate(c, clickSelector('[class*="cast-mini-bar"]'));
                const back = await until(async () => (await evaluate(c, controllerText))?.includes(tv.name), 15000, 500);
                const same = await evaluate(c, `document.querySelector('[class*="player-container"]')?.dataset.castrepro === 'parked'`);
                if (!back) console.log('after the bar tap:', await evaluate(c, 'location.hash.slice(0, 30)'), await evaluate(c, miniBarText));
                record('leave', !!bar && kept === true && parked === 'none' && same === true && ['playing', 'paused', 'buffering'].includes(live?.status) && !!back, {
                    bar: bar?.replace(/\n+/g, ' | '), playerModelKept: kept, parkedPlayer: parked, samePlayerBack: same, sessionAfterLeaving: live?.status, backInPlayer: !!back, href: href.slice(0, 60),
                });
            }
            await stopCasting(c);
        }
    }

    if (paths.includes('browser')) {
        await evaluate(c, openCastSheet);
        await until(async () => (await evaluate(c, sheetText))?.includes(tv.name), 30000, 500);
        await openTV(c, tv.name);
        const clicked = await evaluate(c, clickText("In the TV's browser"));
        // the controller's Connecting screen says what to type on the TV
        const address = await until(async () => (await evaluate(c, controllerText))?.match(/\d+\.\d+\.\d+\.\d+:\d+\S*/)?.[0], 10000);
        if (!clicked || !address) {
            record('browser', false, { step: 'address', sheet: await evaluate(c, sheetText), controller: await evaluate(c, controllerText) });
        } else {
            const edgePath = 'C:/Program Files (x86)/Microsoft/Edge/Application/msedge.exe';
            const profile = fs.mkdtempSync(path.join(process.env.TEMP ?? '.', 'castrepro-edge-'));
            const edge = spawn(edgePath, ['--headless=new', '--remote-debugging-port=9334', `--user-data-dir=${profile}`, '--mute-audio', '--autoplay-policy=no-user-gesture-required', `http://${address}`], { stdio: 'ignore' });
            const t1 = Date.now();
            try {
                const tvPage = await until(async () => (await fetch('http://127.0.0.1:9334/json').then((r) => r.json()).catch(() => [])).find((t) => t.type === 'page' && t.url.startsWith('http')), 15000);
                const e = tvPage && await cdp(tvPage.webSocketDebuggerUrl);
                const playing = e && await until(async () => {
                    const v = await evaluate(e, `(() => { const v = document.querySelector('video'); return v ? { t: v.currentTime, err: v.error?.code ?? null, text: document.body.innerText.slice(0, 120) } : { text: document.body.innerText.slice(0, 120) }; })()`);
                    return v?.t > 1 ? v : null;
                }, 45000, 1000);
                const last = e && await evaluate(e, `document.body.innerText.slice(0, 160)`);
                const s = await session(c);
                record('browser', !!playing, { address, playingAfterMs: playing ? Date.now() - t1 : null, page: playing ?? last, session: s && { status: s.status, kind: s.kind, position: s.position } });
                e?.close();
            } finally {
                edge.kill();
            }
            await stopCasting(c);
        }
    }

    if (paths.includes('mediaserver')) {
        await evaluate(c, openCastSheet);
        await until(async () => (await evaluate(c, sheetText))?.includes(tv.name), 30000, 500);
        await openTV(c, tv.name);
        const clicked = await evaluate(c, clickText("From the TV's media app"));
        await sleep(1500);
        const listing = clicked ? await browseMediaServer({ wait: 35000 }) : { found: false, step: 'button' };
        record('mediaserver', listing.found && listing.items?.length > 0 && !listing.chunked && listing.bytes > 0, listing);
    }
} finally {
    c.close();
    tv.close();
    media.close();
}
console.log(JSON.stringify(results, null, 1));
process.exit(results.every((r) => r.ok) ? 0 : 1);
