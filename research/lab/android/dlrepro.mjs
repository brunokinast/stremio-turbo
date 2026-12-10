// Download-flow repro (finding 55): replays the S6E6 incident in the Android app over CDP and
// counts what went wrong, from the engine's state and log.
// usage: node dlrepro.mjs <detail hash route> [quality label = first row] [revisits = 3] [watch secs = 90]
//   e.g. MSYS_NO_PATHCONV=1 CDP_PORT=9333 node dlrepro.mjs "#/detail/series/tt2442560/tt2442560%3A6%3A4" "4k HDR"
// Needs: the app open on the phone (debug build), `adb forward tcp:9333 localabstract:webview_devtools_remote_<pid>`
// and `adb forward tcp:11470 tcp:11470`. Steps: open the episode, press the quality row's ⬇, leave and
// return <revisits> times (3 s on the page, 2 s on the board), press ⬇ again if it's offered, then watch
// the engine for <watch secs>. Leaves downloads in place: delete them after (the summary names them).
// Prints a JSON summary: failed episodes without a reason, blind picks, duplicate kept copies,
// unkept rows of torrents that have kept files (slivers), test add/purge cycles, log lines per minute.
import { execFileSync } from 'node:child_process';
import { appPage, cdp, evaluate as evaluateIn } from '../../../scripts/cdp.mjs';

const [route, qualityArg, revisitsArg, watchArg] = process.argv.slice(2);
if (!route) {
    console.error('usage: node dlrepro.mjs <route> [quality] [revisits] [watch secs]');
    process.exit(2);
}
const quality = qualityArg && qualityArg !== '*' ? qualityArg : null;
const revisits = Number(revisitsArg || 3);
const watch = Number(watchArg || 90);
const engine = 'http://127.0.0.1:11470';
const t0 = Date.now();
const note = (name, extra = {}) => console.error(JSON.stringify({ t: (Date.now() - t0) / 1000, name, ...extra }));
const sleep = (ms) => new Promise((r) => setTimeout(r, ms));

const engineLog = () => execFileSync('adb', ['shell', 'run-as br.com.kinast.stremioturbo cat files/engine/rivulet.log'],
    { encoding: 'utf8', maxBuffer: 64 << 20 }).split('\n');
const state = async () => (await (await fetch(`${engine}/state`)).json()).state;

const page = await appPage(undefined, ['http://127.0.0.1:11470/web/']);
const c = await cdp(page.webSocketDebuggerUrl);
const evaluate = (expr) => evaluateIn(c, expr, { strict: true });

// The quality row's ⬇: its title starts "Download this episode in <quality>".
const pressDownload = () => evaluate(`(() => {
    const buttons = [...document.querySelectorAll('[title^="Download this episode in "]')];
    const b = ${JSON.stringify(quality)} === null ? buttons[0] : buttons.find((x) => x.title.startsWith('Download this episode in ' + ${JSON.stringify(quality)} + ':'));
    if (!b) return null;
    b.click();
    return b.title.slice('Download this episode in '.length, b.title.indexOf(':'));
})()`);
const rowStatus = () => evaluate(`[...document.querySelectorAll('[class*="download-status"]')].map((e) => e.textContent).join(' | ')`);

const logBefore = engineLog().length;
const before = await state();
const keptBefore = new Set(Object.values(before.downloads ?? {}).filter((d) => d.kind === 'kept').map((d) => `${d.infoHash}:${d.fileIdx}`));

await evaluate(`location.hash = '#/'`);
await sleep(2000);
await evaluate(`location.hash = ${JSON.stringify(route)}`);
let pressed = null;
for (let i = 0; i < 60 && pressed === null; i++) {
    await sleep(500);
    pressed = await pressDownload();
}
note('pressed', { quality: pressed });
if (pressed === null) {
    console.error('no download button found');
    process.exit(1);
}
for (let i = 0; i < revisits; i++) {
    await sleep(3000);
    note('page', { status: await rowStatus() });
    await evaluate(`location.hash = '#/'`);
    await sleep(2000);
    await evaluate(`location.hash = ${JSON.stringify(route)}`);
    note('returned', { visit: i + 1 });
}
await sleep(4000);
const statusOnReturn = await rowStatus();
const again = await pressDownload();
note('second press', { offered: again !== null, status: statusOnReturn });

const end = Date.now() + watch * 1000;
while (Date.now() < end) {
    await sleep(5000);
    const s = await state();
    const jobs = Object.values(s.jobs ?? {});
    note('watch', { racing: jobs.filter((j) => j.state === 'racing').length, done: jobs.filter((j) => j.state === 'done').length });
}
await evaluate(`location.hash = '#/'`);
c.close();

const s = await state();
const lines = engineLog().slice(logBefore);
const minutes = (Date.now() - t0) / 60000;
const downloads = Object.values(s.downloads ?? {});
const kept = downloads.filter((d) => d.kind === 'kept');
const byVideo = new Map();
kept.forEach((d) => d.meta?.videoId && byVideo.set(d.meta.videoId, [...(byVideo.get(d.meta.videoId) ?? []), d]));
const keptTorrents = new Set(kept.map((d) => d.infoHash));
const jobs = Object.values(s.jobs ?? {});
const summary = {
    pressed,
    secondPressOffered: again !== null,
    statusOnReturn,
    jobs: jobs.map((j) => ({ id: j.id, kind: j.kind, error: j.error ?? null, episodes: j.episodes.map((e) => `${e.videoId} ${e.state} ${e.winner?.infoHash?.slice(0, 8) ?? '-'}`) })),
    failedWithoutReason: jobs.filter((j) => !j.error && j.episodes.some((e) => e.state === 'failed')).length,
    blindPicks: lines.filter((l) => l.includes('download kept') && l.includes('measured=false')).length,
    keepErrors: lines.filter((l) => l.includes("couldn't keep")).map((l) => l.slice(0, 300)),
    refusals: lines.filter((l) => l.includes('refused')).map((l) => l.slice(0, 300)),
    duplicateCopies: [...byVideo.values()].filter((list) => list.length > 1).length,
    slivers: downloads.filter((d) => d.kind === 'unkept' && keptTorrents.has(d.infoHash)).length,
    testsDropped: lines.filter((l) => l.includes('test dropped')).length,
    logLinesPerMinute: Math.round(lines.length / minutes),
    announcerWarnings: lines.filter((l) => l.includes('announce dispatcher')).length,
    newKept: kept.filter((d) => !keptBefore.has(`${d.infoHash}:${d.fileIdx}`)).map((d) => ({ key: `${d.infoHash}:${d.fileIdx}`, video: d.meta?.videoId, name: d.name })),
};
console.log(JSON.stringify(summary, null, 2));
