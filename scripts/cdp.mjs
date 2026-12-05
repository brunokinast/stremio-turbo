// The DevTools protocol client the repo's scripts share (scripts/readme-images.mjs,
// research/lab/player/appplay.mjs). No dependencies: Node 24's fetch and WebSocket.

// A connection to one target: send(method, params, sessionId) resolves with the result (a call
// with no answer in 30 s fails instead of hanging the run); on(listener) gets every event.
export async function cdp(wsUrl) {
    const ws = new WebSocket(wsUrl);
    await new Promise((r, j) => { ws.onopen = r; ws.onerror = j; });
    let nextId = 0;
    const pending = new Map();
    const listeners = new Set();
    ws.onmessage = (m) => {
        const msg = JSON.parse(m.data);
        if (msg.id && pending.has(msg.id)) {
            const { resolve, reject } = pending.get(msg.id);
            pending.delete(msg.id);
            msg.error ? reject(new Error(`${msg.error.message}`)) : resolve(msg.result);
        } else if (msg.method) {
            for (const l of listeners) l(msg);
        }
    };
    const send = (method, params = {}, sessionId) => new Promise((resolve, reject) => {
        const id = ++nextId;
        const timer = setTimeout(() => { pending.delete(id); reject(new Error(`DevTools ${method} got no answer in 30 s`)); }, 30000);
        pending.set(id, { resolve: (v) => { clearTimeout(timer); resolve(v); }, reject: (e) => { clearTimeout(timer); reject(e); } });
        ws.send(JSON.stringify({ id, method, params, ...(sessionId ? { sessionId } : {}) }));
    });
    return { send, on: (f) => listeners.add(f), close: () => ws.close() };
}

// The app's web UI page on a DevTools port (the app started with
// WEBVIEW2_ADDITIONAL_BROWSER_ARGUMENTS=--remote-debugging-port=<port>): the first page whose URL
// starts with one of prefixes.
export async function appPage(port = process.env.CDP_PORT || 9222, prefixes = ['http://127.0.0.1:11470/web/']) {
    const targets = await fetch(`http://127.0.0.1:${port}/json`).then((r) => r.json()).catch(() => null);
    const page = targets?.find((t) => t.type === 'page' && prefixes.some((p) => t.url.startsWith(p)));
    if (!page) {
        throw new Error(`no app page on DevTools port ${port}${targets ? ` (pages: ${targets.map((t) => t.url).join(', ')})` : ''}: start the app with WEBVIEW2_ADDITIONAL_BROWSER_ARGUMENTS=--remote-debugging-port=${port}`);
    }
    return page;
}

// Evaluates an expression in the page (promises awaited) and returns its value; strict throws on
// an exception in the page instead of returning undefined.
export async function evaluate(c, expression, { strict = false } = {}) {
    const r = await c.send('Runtime.evaluate', { expression, returnByValue: true, awaitPromise: true });
    if (strict && r.exceptionDetails) throw new Error(JSON.stringify(r.exceptionDetails));
    return r.result?.value;
}
