// Lists what the UI uses of the bridge to its host app (apps/contract/bridge.schema.json):
// the methods it sends, the signals it listens to, and the mpv properties and commands
// ShellVideo (and the phone player) use. tests/bridgeContract.test.js compares this with the schema.
const fs = require('fs');
const path = require('path');

const UI = path.join(__dirname, '..');
const SHELL_VIDEO = path.join(UI, 'node_modules', '@stremio', 'stremio-video', 'src', 'ShellVideo', 'ShellVideo.js');
// stremio-video's subtitles layer sends mpv commands through the shell too (sub-add, sub-remove).
const HTML_SUBTITLES = path.join(UI, 'node_modules', '@stremio', 'stremio-video', 'src', 'withHTMLSubtitles', 'withHTMLSubtitles.js');
const NAME = "'([a-z][a-z0-9-]*)'";

const files = (dir) => fs.readdirSync(dir, { withFileTypes: true }).flatMap((e) => {
    const p = path.join(dir, e.name);
    if (e.isDirectory()) return files(p);
    return /\.(js|jsx|ts|tsx)$/.test(e.name) ? [p] : [];
});

// Every name literal in an expression; literals compared against (value === 'default' ? ...)
// aren't method names.
const quoted = (expr) => [...expr.replace(/[=!]==?\s*'[^']*'/g, '').matchAll(new RegExp(NAME, 'g'))].map((m) => m[1]);
const all = (text, re) => [...text.matchAll(re)].map((m) => m[1]);

const scan = () => {
    const methods = new Set();
    const signals = new Set();
    const mpvObserved = new Set();
    const mpvSet = new Set();
    const mpvCommands = new Set();
    const add = (set, names) => names.forEach((n) => set.add(n));

    for (const file of [...files(path.join(UI, 'src')), SHELL_VIDEO, HTML_SUBTITLES]) {
        const text = fs.readFileSync(file, 'utf8');
        const isShellVideo = file === SHELL_VIDEO;

        // shell.send(<expr>, ...), shellRef.current.send(...), ShellVideo's ipc.send(...): every
        // literal in the first argument (a ternary sends one of two methods).
        for (const m of text.matchAll(/\b(?:shell|ipc|shellRef\.current)\??\.send\(\s*([^,)]+)/g)) add(methods, quoted(m[1]));
        add(signals, all(text, new RegExp(`\\b(?:shell|ipc|shellRef\\.current)\\??\\.on\\(\\s*${NAME}`, 'g')));

        // Bare send('...') / on('...') in files that take them from the shell (useShell itself,
        // ShellOpenHandler).
        if (!isShellVideo && /shell/i.test(text)) {
            add(methods, all(text, new RegExp(`(?:^|[^.\\w])send\\(\\s*${NAME}`, 'gm')));
            add(signals, all(text, new RegExp(`(?:^|[^.\\w])on\\(\\s*${NAME}`, 'gm')));
        }

        // The phone player sets a few mpv properties itself (phonePlayer/, with fullscreenPlayer).
        if (!isShellVideo) add(mpvSet, all(text, new RegExp(`\\.send\\(\\s*'mpv-set-prop',\\s*\\[\\s*${NAME}`, 'g')));

        if (file === HTML_SUBTITLES) {
            add(mpvCommands, all(text, new RegExp(`shellTransport\\.send\\('mpv-command',\\s*\\[\\s*${NAME}`, 'g')));
            add(mpvSet, all(text, new RegExp(`shellTransport\\.send\\('mpv-set-prop',\\s*\\[\\s*${NAME}`, 'g')));
        }

        if (isShellVideo) {
            add(mpvObserved, all(text, new RegExp(`ipc\\.send\\('mpv-observe-prop',\\s*${NAME}`, 'g')));
            add(mpvSet, all(text, new RegExp(`ipc\\.send\\('mpv-set-prop',\\s*\\[\\s*${NAME}`, 'g')));
            add(mpvCommands, all(text, new RegExp(`ipc\\.send\\('mpv-command',\\s*\\[\\s*${NAME}`, 'g')));
            // The subtitle styles are set through the stremio-to-mpv name map
            // (ipc.send('mpv-set-prop', [stremioToMPVProps[propName], ...])); its other values are
            // ShellVideo's own state names, not mpv properties.
            const map = text.match(/stremioToMPVProps\s*=\s*\{([\s\S]*?)\}/);
            if (map) add(mpvSet, all(map[1], /:\s*'(sub-[a-z0-9-]*)'/g));
        }
    }
    const sorted = (s) => [...s].sort();
    return {
        methods: sorted(methods),
        signals: sorted(signals),
        mpv: { observed: sorted(mpvObserved), set: sorted(mpvSet), commands: sorted(mpvCommands) },
    };
};

module.exports = { scan };

if (require.main === module) console.log(JSON.stringify(scan(), null, 2));
