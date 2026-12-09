// Phone playback soak (research/findings/54): plays a torrent file in the Android app and samples,
// every 30 s, what decides whether long playback works on a phone: battery, temperature, thermal
// status, the app's CPU, frame pacing of the video layer (SurfaceFlinger timestats: frames, drops,
// present-to-present gaps), stalls and position (the app's mpv signals, heard through the WebView's
// bridge) and the engine's rates.
//
// usage: node soak.mjs <infoHash> <fileIdx> <minutes> <out.csv>
//   ADB_SERIAL picks the phone (wireless adb when it runs on battery). Needs the app open, its
//   WebView devtools forwarded to 9333 and the engine to 11470 (apps/android/CLAUDE.md). Mutes,
//   and leaves the player at the end so playback stops.
import fs from 'node:fs';
import { execFileSync } from 'node:child_process';
import { appPage, cdp, evaluate } from '../../../scripts/cdp.mjs';

const [infoHash, fileIdxArg, minutesArg, out] = process.argv.slice(2);
if (!infoHash || !out) {
    console.error('usage: node soak.mjs <infoHash> <fileIdx> <minutes> <out.csv>');
    process.exit(2);
}
const fileIdx = Number(fileIdxArg);
const minutes = Number(minutesArg || 30);
const PKG = 'br.com.kinast.stremioturbo';
const serial = process.env.ADB_SERIAL ? ['-s', process.env.ADB_SERIAL] : [];
const adb = (...args) => execFileSync('adb', [...serial, ...args], { encoding: 'utf8', env: { ...process.env, MSYS_NO_PATHCONV: '1' } });
const sh = (cmd) => adb('shell', cmd);
const t0 = Date.now();
const secs = () => Math.round((Date.now() - t0) / 1000);

const battery = () => {
    const d = sh('dumpsys battery');
    const n = (k) => Number((d.match(new RegExp(`\\n\\s*${k}: (-?\\d+)`)) || [])[1]);
    const ua = Number((d.match(/current now: (-?\d+)/) || [])[1]); // µA; negative while discharging
    return { level: n('level'), tempC: n('temperature') / 10, plugged: /powered: true/.test(d), currentmA: Math.round(ua / 1000), mAh: Math.round(Number((d.match(/Charge counter: (\d+)/) || [])[1]) / 1000) };
};
const thermal = () => Number((sh('dumpsys thermalservice').match(/Thermal Status: (\d)/) || [])[1]);
const cpu = (pid) => {
    const line = sh(`top -b -n 1 -p ${pid}`).split('\n').find((l) => l.trim().startsWith(pid));
    return line ? Number(line.trim().split(/\s+/)[8]) : NaN;
};
// The video layer's frame pacing since the last clear: frames, drops, and frames that came more
// than 1.5 frame periods after the previous one (a skipped or late frame).
const frames = () => {
    const dump = sh('dumpsys SurfaceFlinger --timestats -dump');
    const blocks = dump.split('layerName = ').filter((b) => b.includes(`SurfaceView[${PKG}`) && b.includes('(BLAST)'));
    let total = 0; let dropped = 0; let late = 0; let fps = 0;
    for (const b of blocks) {
        total += Number((b.match(/totalFrames = (\d+)/) || [])[1] || 0);
        dropped += Number((b.match(/droppedFrames = (\d+)/) || [])[1] || 0);
        fps = Number((b.match(/averageFPS = ([\d.]+)/) || [])[1] || fps);
        const hist = (b.split('present2present histogram is as below:')[1] || '').split('\n')[1] || '';
        const period = fps > 0 ? 1000 / fps : 41.7;
        for (const [, ms, n] of hist.matchAll(/(\d+)ms=(\d+)/g)) if (Number(ms) > 1.5 * period) late += Number(n);
    }
    return { total, dropped, late, fps };
};
const engineRates = async () => {
    const st = await fetch('http://127.0.0.1:11470/state').then((r) => r.json()).catch(() => null);
    const d = Object.values(st?.state?.downloads ?? {}).find((x) => x.infoHash === infoHash && x.fileIdx === fileIdx);
    return { rateMBs: d ? +(d.rate / 1e6).toFixed(1) : NaN, progress: d ? +(d.progress * 100).toFixed(1) : NaN };
};

const c = await cdp((await appPage(9333)).webSocketDebuggerUrl);
// The page reports the player's first frame through a binding, so the run reacts to it instead of
// waiting a guessed time.
await c.send('Runtime.enable');
await c.send('Runtime.addBinding', { name: 'soakSignal' });
const playing = new Promise((resolve) => c.on((msg) => {
    if (msg.method === 'Runtime.bindingCalled' && msg.params.name === 'soakSignal' && msg.params.payload === 'playing') resolve();
}));
// Listens to the app's mpv signals: position, stalls (paused-for-cache). A file has started once
// mpv announces its duration; its first position after that is the first frame.
await evaluate(c, `(() => {
    const s = window.__soak = { pos: null, stalls: 0, stalledMs: 0, since: null, started: false, firstPosAt: null, t0: Date.now() };
    window.chrome.webview.addEventListener('message', (e) => {
        let m; try { m = JSON.parse(e.data); } catch (_) { return; }
        if (!m.args || m.args[0] !== 'mpv-prop-change' || !m.args[1]) return;
        const { name, data } = m.args[1];
        if (name === 'duration' && typeof data === 'number') s.started = true;
        if (name === 'time-pos' && typeof data === 'number') {
            s.pos = data;
            if (s.started && s.firstPosAt === null) { s.firstPosAt = Date.now(); window.soakSignal('playing'); }
        }
        if (name === 'paused-for-cache') {
            if (data === true && s.since === null) { s.stalls++; s.since = Date.now(); }
            if (data === false && s.since !== null) { s.stalledMs += Date.now() - s.since; s.since = null; }
        }
    });
    return true;
})()`, { strict: true });
// Opens the player on the file (the UI's player route, as a stream with infoHash and fileIdx).
await evaluate(c, `(async () => {
    window.__soak.t0 = Date.now();
    const j = JSON.stringify({ infoHash: '${infoHash}', fileIdx: ${fileIdx}, name: 'Soak', title: 'soak' });
    const b = new Uint8Array(await new Response(new Blob([j]).stream().pipeThrough(new CompressionStream('deflate'))).arrayBuffer());
    let s = ''; b.forEach((x) => { s += String.fromCharCode(x); });
    location.hash = '#/player/' + encodeURIComponent(btoa(s));
})()`, { strict: true });
const pid = sh(`pidof ${PKG}`).trim();

// Muted from the first frame (mpv's mute, set through the bridge as the UI's player sets props);
// frame counting starts there too.
await playing;
await evaluate(c, `window.chrome.webview.postMessage(JSON.stringify({ id: 0, type: 6, args: ['mpv-set-prop', ['mute', true]] }))`);
sh('dumpsys SurfaceFlinger --timestats -enable -clear');

const rows = [];
const header = 't_s,mah,level,temp_c,current_ma,plugged,thermal,cpu_pct,frames,dropped,late,fps,pos_s,stalls,stalled_s,rate_mbs,progress_pct';
fs.writeFileSync(out, `${header}\n`);
const sample = async () => {
    const b = battery(); const f = frames(); const r = await engineRates();
    const s = await evaluate(c, 'window.__soak') ?? {};
    const row = [secs(), b.mAh, b.level, b.tempC, b.currentmA, b.plugged, thermal(), cpu(pid), f.total, f.dropped, f.late, f.fps,
        s.pos?.toFixed(1), s.stalls, ((s.stalledMs + (s.since ? Date.now() - s.since : 0)) / 1000).toFixed(1), r.rateMBs, r.progress];
    rows.push(row);
    fs.appendFileSync(out, `${row.join(',')}\n`);
    console.error(row.join(','));
};
// One sample every 30 s until the run's time is up.
const timer = setInterval(() => { sample().catch((e) => console.error('sample failed', e)); }, 30e3);
await new Promise((resolve) => setTimeout(resolve, minutes * 60e3));
clearInterval(timer);
await sample();

const s = await evaluate(c, 'window.__soak') ?? {};
await evaluate(c, "location.hash = '#/'");
c.close?.();
const first = rows[0]; const last = rows[rows.length - 1];
console.log(JSON.stringify({
    minutes, firstFrameS: s.firstPosAt ? (s.firstPosAt - s.t0) / 1000 : null,
    mAhUsed: first && last ? first[1] - last[1] : null, levelDrop: first && last ? first[2] - last[2] : null, maxTempC: Math.max(...rows.map((x) => x[3])),
    maxThermal: Math.max(...rows.map((x) => x[6])), frames: last?.[8], dropped: last?.[9], late: last?.[10],
    stalls: s.stalls, stalledS: s.stalledMs / 1000,
}));
process.exit(0);
