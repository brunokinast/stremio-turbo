// Player matrix on an Android phone (research/findings/47): runs apps/android/playerlab once per
// backend x clip, samples the compositor every 5 s, and writes one JSON per run to
// research/data/android-player/ (local only).
// usage: node playerlab.mjs <clip,...> <backend,...> [seconds=120] [rest=60] [start=0]
//   clips are file names in the lab's files/clips/ (copied there with run-as), e.g. dv8.mkv;
//   clip@N plays audio track N (mpv's numbering), e.g. formats.mkv@2
//   backends: mpv-embed, mpv-next, mpv-next-sw, mpv-gl, mpv-sw, media3
// Needs adb on PATH and ADB_SERIAL (e.g. 192.168.0.169:5555) when several devices are attached;
// FFMPEG (default: ffmpeg on PATH) decodes the mid-run screen recording for the corruption check.
// LOOP=1 repeats the clip (mpv backends; battery runs longer than the clip).
// DEVICE (optional) prefixes result names, e.g. DEVICE=emulator writes emulator-dv8-mpv-embed.json.
import { execFileSync } from 'node:child_process';
import fs from 'node:fs';
import path from 'node:path';
import os from 'node:os';

const [clipsArg, backendsArg, secsArg, restArg, startArg] = process.argv.slice(2);
if (!clipsArg || !backendsArg) {
    console.error('usage: node playerlab.mjs <clip,...> <backend,...> [seconds] [rest] [start]');
    process.exit(2);
}
const secs = Number(secsArg || 120), rest = Number(restArg || 60), start = Number(startArg || 0);
const PKG = 'br.com.kinast.stremioturbo.lab';
const serial = process.env.ADB_SERIAL ? ['-s', process.env.ADB_SERIAL] : [];
const adb = (...a) => execFileSync('adb', [...serial, ...a], { encoding: 'utf8', maxBuffer: 64 << 20 });
const sleep = (ms) => new Promise((r) => setTimeout(r, ms));
const out = path.join(import.meta.dirname, '..', '..', 'data', 'android-player');
fs.mkdirSync(out, { recursive: true });

// The lab's video layer: its dataspace (BT2020_PQ / BT2020_HLG = HDR reaches the panel).
const compositor = () => {
    const sf = adb('shell', 'dumpsys', 'SurfaceFlinger');
    const spaces = [...sf.matchAll(/dataspace=([A-Z0-9_]+)/g)].map((m) => m[1]);
    return {
        hdrLayers: spaces.filter((d) => /BT2020_(PQ|HLG|ITU_PQ|ITU_HLG)/.test(d)).length,
        dataspaces: [...new Set(spaces)],
    };
};

// 5 s of the screen, mid-run: frames whose picture is mostly bright green (a misread decoder buffer).
const corruption = (label) => {
    adb('shell', 'screenrecord', '--time-limit', '5', '--size', '640x296', '--bit-rate', '2000000', '/data/local/tmp/lab.mp4');
    const local = path.join(os.tmpdir(), `${label}.mp4`);
    adb('pull', '/data/local/tmp/lab.mp4', local);
    adb('shell', 'rm', '/data/local/tmp/lab.mp4');
    const raw = execFileSync(process.env.FFMPEG || 'ffmpeg', ['-v', 'error', '-i', local, '-vf', 'scale=64:30,format=rgb24', '-f', 'rawvideo', '-'], { maxBuffer: 64 << 20 });
    const n = 64 * 30 * 3;
    let green = 0, frames = 0;
    for (let i = 0; i + n <= raw.length; i += n, frames++) {
        let r = 0, g = 0, b = 0;
        for (let j = i; j < i + n; j += 3) { r += raw[j]; g += raw[j + 1]; b += raw[j + 2]; }
        if (g > r + 25 * (n / 3) && g > b + 25 * (n / 3)) green++;
    }
    fs.rmSync(local);
    return { greenFrames: green, frames };
};

for (const spec of clipsArg.split(',')) {
    const [clip, aid = '0'] = spec.split('@');
    for (const backend of backendsArg.split(',')) {
        const label = `${process.env.DEVICE ? `${process.env.DEVICE}-` : ''}${clip.replace(/\.\w+$/, '')}${aid !== '0' ? `-a${aid}` : ''}-${backend}`;
        console.log(`== ${label}`);
        adb('shell', 'am', 'force-stop', PKG);
        adb('logcat', '-c');
        const url = `/data/user/0/${PKG}/files/clips/${clip}`;
        adb('shell', 'am', 'start', '-n', `${PKG}/.LabActivity`, '--es', 'backend', backend, '--es', 'url', url,
            '--ed', 'start', String(start), '--ei', 'seconds', String(secs), '--ei', 'aid', aid,
            ...(process.env.LOOP ? ['--ez', 'loop', 'true'] : []));
        const samples = [];
        const t0 = Date.now();
        let screen = null;
        while (Date.now() - t0 < (secs + 3) * 1000) {
            await sleep(5000);
            try { samples.push({ t: (Date.now() - t0) / 1000, ...compositor() }); } catch { /* device busy */ }
            if (!screen && Date.now() - t0 > secs * 500) {
                try { screen = corruption(label); } catch (e) { screen = { error: String(e.message).slice(0, 200) }; }
            }
        }
        const events = adb('logcat', '-d', '-s', 'PlayerLab').split('\n')
            .map((l) => l.slice(l.indexOf('{'))).filter((l) => l.startsWith('{'))
            .map((l) => { try { return JSON.parse(l); } catch { return null; } }).filter(Boolean)
            .filter((e) => e.ev !== 'mpv-log' || e.level <= 20); // keep mpv errors and warnings only
        adb('shell', 'am', 'force-stop', PKG);
        const stats = events.filter((e) => e.ev === 'stats' || e.ev === 'done');
        const first = events.find((e) => e.ev === 'first-frame');
        const last = stats.at(-1) || {};
        const summary = {
            label, clip, backend, secs,
            firstFrameMs: first?.ms ?? null,
            out: first && { gamma: first['out-gamma'] ?? null, primaries: first['out-primaries'] ?? null },
            in: first && { gamma: first['in-gamma'], primaries: first['in-primaries'], dv: first['dv-profile'] ?? first.codecs ?? null },
            decoder: first?.hwdec ?? first?.decoder ?? null,
            played: last.pos != null ? +(last.pos - start).toFixed(1) : null,
            dropped: last.dropped ?? null, delayed: last.delayed ?? null,
            hdrSamples: `${samples.filter((s) => s.hdrLayers > 0).length}/${samples.length}`,
            screen,
            audio: { codec: last['audio-codec'] ?? null, decoder: last['audio-decoder'] ?? null, channels: last['audio-channels'] ?? null },
            subTexts: events.filter((e) => e.ev === 'sub-text').length,
            fallback: events.find((e) => e.ev === 'fallback') ?? null,
            batteryC: [stats[0]?.['battery-c'], last['battery-c']],
            drainMah: stats.length > 1 ? Math.round((stats[0]['charge-uah'] - last['charge-uah']) / 1000) : null,
            avgCurrentMa: stats.length ? Math.round(stats.reduce((a, s) => a + (s['current-ua'] || 0), 0) / stats.length / 1000) : null,
            errors: events.filter((e) => e.ev === 'error' || e.ev === 'mpv-log').map((e) => e.message || e.text).slice(0, 10),
        };
        fs.writeFileSync(path.join(out, `${label}.json`), JSON.stringify({ summary, samples, events }, null, 1));
        console.log(JSON.stringify(summary));
        if (rest) await sleep(rest * 1000);
    }
}
