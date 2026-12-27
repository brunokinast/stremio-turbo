// Runs the bridge conformance page (apps/contract/conformance) inside a host app and reports the
// verdict: node scripts/contract.mjs windows|linux|android [--timeout=120] [--vo=null]
//   windows  the built apps/windows app (mise run build first), in --development mode: it loads the
//            page and starts no engine. Refuses while the installed Stremio Turbo is running.
//   linux    the same with the built apps/linux app (mise run build:linux first), or the one
//            --exe names; it needs a Wayland session.
//   android  the debug app on the connected device or emulator (adb), via adb reverse.
// Exits 0 when every check passed.
import { createServer } from 'node:http';
import { createReadStream, readFileSync, statSync } from 'node:fs';
import { execFileSync, spawn } from 'node:child_process';
import path from 'node:path';

const ROOT = path.resolve(import.meta.dirname, '..');
const PAGE = path.join(ROOT, 'apps', 'contract', 'conformance');
const target = process.argv[2];
const opt = Object.fromEntries(process.argv.slice(3).map((a) => a.replace(/^--/, '').split('=')));
const timeout = Number(opt.timeout || 120) * 1000;
if (!['windows', 'linux', 'android'].includes(target)) {
    console.error('usage: node scripts/contract.mjs windows|linux|android [--timeout=120] [--vo=null] [--exe=path]');
    process.exit(2);
}

const TYPES = { '.html': 'text/html', '.js': 'text/javascript', '.mkv': 'video/x-matroska' };
let resolveVerdict;
const verdict = new Promise((r) => { resolveVerdict = r; });

const server = createServer((req, res) => {
    const url = new URL(req.url, 'http://127.0.0.1');
    if (req.method === 'POST') {
        let body = '';
        req.on('data', (c) => { body += c; });
        req.on('end', () => {
            res.end();
            if (url.pathname === '/log') console.log(`  ${body}`);
            if (url.pathname === '/result') resolveVerdict(JSON.parse(body));
            if (url.pathname === '/display') setDisplay(url.searchParams.get('on') === '1');
        });
        return;
    }
    if (url.pathname === '/bridge.schema.json') {
        res.writeHead(200, { 'Content-Type': 'application/json' }).end(readFileSync(path.join(ROOT, 'apps', 'contract', 'bridge.schema.json')));
        return;
    }
    const rel = url.pathname === '/' ? 'index.html' : decodeURIComponent(url.pathname.slice(1));
    const file = path.join(PAGE, rel);
    if (!file.startsWith(PAGE + path.sep)) { res.writeHead(403).end(); return; }
    let size;
    try { size = statSync(file).size; } catch { res.writeHead(404).end(); return; }
    const type = TYPES[path.extname(file)] || 'application/octet-stream';
    // mpv reads the clip with range requests.
    const range = /bytes=(\d*)-(\d*)/.exec(req.headers.range || '');
    if (range) {
        const start = range[1] ? Number(range[1]) : 0;
        const end = range[2] ? Math.min(Number(range[2]), size - 1) : size - 1;
        res.writeHead(206, { 'Content-Type': type, 'Content-Range': `bytes ${start}-${end}/${size}`, 'Content-Length': end - start + 1, 'Accept-Ranges': 'bytes' });
        createReadStream(file, { start, end }).pipe(res);
    } else {
        res.writeHead(200, { 'Content-Type': type, 'Content-Length': size, 'Accept-Ranges': 'bytes', 'Cache-Control': 'no-store' });
        createReadStream(file).pipe(res);
    }
});
await new Promise((r) => server.listen(0, '127.0.0.1', r));
const port = server.address().port;
const query = opt.vo ? `?vo=${encodeURIComponent(opt.vo)}` : '';
const pageUrl = `http://127.0.0.1:${port}/${query}`;
console.log(`conformance page: ${pageUrl}`);

let stop = () => {};
// The conformance page's second-screen check: Android's simulated (overlay) display; Windows has
// no capability for it, so the page never asks.
let setDisplay = () => {};
if (target === 'windows') {
    const exe = path.join(ROOT, 'apps', 'windows', 'target', 'x86_64-pc-windows-msvc', 'release', 'stremio-turbo.exe');
    try { statSync(exe); } catch { console.error(`${exe} is missing: run mise run build (or cargo build --release) first`); process.exit(2); }
    const running = execFileSync('tasklist', ['/FI', 'IMAGENAME eq stremio-turbo.exe', '/NH'], { encoding: 'utf8' });
    if (running.includes('stremio-turbo.exe')) {
        console.error('Stremio Turbo is running: close it first (the app allows one instance).');
        process.exit(2);
    }
    // libmpv-2.dll sits in apps/windows (its build.rs extracts it there), not next to the exe.
    const env = { ...process.env, PATH: `${path.join(ROOT, 'apps', 'windows')};${process.env.PATH}` };
    const app = spawn(exe, ['--development', `--webui-url=${pageUrl}`], { stdio: 'ignore', env });
    stop = () => { try { execFileSync('taskkill', ['/PID', String(app.pid), '/T', '/F'], { stdio: 'ignore' }); } catch { /* already gone */ } };
} else if (target === 'linux') {
    const exe = path.resolve(opt.exe || path.join(ROOT, 'out', 'linux', 'stage', 'stremio-turbo'));
    try { statSync(exe); } catch { console.error(`${exe} is missing: run mise run build:linux first`); process.exit(2); }
    let running = true;
    try { execFileSync('pgrep', ['-x', 'stremio-turbo']); } catch { running = false; }
    if (running) {
        console.error('Stremio Turbo is running: close it first (the app allows one instance).');
        process.exit(2);
    }
    const app = spawn(exe, ['--development', `--webui-url=${pageUrl}`], { stdio: ['ignore', 'ignore', 'inherit'] });
    app.on('exit', (code, signal) => {
        console.log(`the app exited (${signal || code})`);
        resolveVerdict(null);
    });
    stop = () => app.kill();
} else {
    const pkg = 'br.com.kinast.stremioturbo';
    const adb = (...args) => execFileSync('adb', args, { encoding: 'utf8' });
    adb('reverse', `tcp:${port}`, `tcp:${port}`);
    adb('shell', 'am', 'force-stop', pkg);
    // find-nearby-screens asks for this; a dialog would stall the run (API 33+; older: location).
    for (const perm of ['android.permission.NEARBY_WIFI_DEVICES', 'android.permission.ACCESS_FINE_LOCATION']) {
        try { adb('shell', 'pm', 'grant', pkg, perm); } catch { /* not requested on this API level */ }
    }
    adb('shell', 'am', 'start', '-n', `${pkg}/.MainActivity`, '--es', 'webui-url', pageUrl);
    setDisplay = (on) => {
        try { on ? adb('shell', 'settings', 'put', 'global', 'overlay_display_devices', '1280x720/213') : adb('shell', 'settings', 'delete', 'global', 'overlay_display_devices'); } catch (e) { console.error(`overlay display: ${e.message}`); }
    };
    stop = () => {
        setDisplay(false);
        try { adb('shell', 'am', 'force-stop', pkg); adb('reverse', '--remove', `tcp:${port}`); } catch { /* device gone */ }
    };
}

const timer = new Promise((r) => setTimeout(() => r(null), timeout));
const result = await Promise.race([verdict, timer]);
stop();
server.close();
if (!result) {
    console.error(`no verdict (waited up to ${timeout / 1000} s: did the page load? is the bridge there?)`);
    process.exit(1);
}
const failed = result.checks.filter((c) => !c.ok);
console.log(`${target}: ${result.checks.length - failed.length}/${result.checks.length} checks passed` + (result.app ? ` (app ${result.app.shellVersion})` : ''));
failed.forEach((c) => console.log(`  FAIL ${c.name}: ${c.detail}`));
process.exit(result.ok ? 0 : 1);
