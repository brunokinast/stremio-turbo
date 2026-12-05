// The UI uses exactly the bridge apps/contract/bridge.schema.json describes: nothing the apps
// don't know about, and nothing in the schema the UI no longer uses. A failure here means the
// schema (and every app: apps/windows, apps/android) must change together with the UI.
const path = require('path');
const { scan } = require('./bridgeScan');
const bridgeTables = require('./bridgeTables');

const schema = require(path.join(__dirname, '..', '..', 'apps', 'contract', 'bridge.schema.json'));
const used = scan();
const props = Object.entries(schema.mpv.properties);
const names = (entries, pick) => entries.filter(([, v]) => pick(v)).map(([k]) => k).sort();

describe('bridge contract', () => {
    test('methods the UI sends', () => {
        expect(used.methods).toEqual(Object.keys(schema.methods).sort());
    });
    test('signals the UI listens to', () => {
        expect(used.signals).toEqual(Object.keys(schema.signals).sort());
    });
    test('mpv properties the UI observes', () => {
        expect(used.mpv.observed).toEqual(names(props, (p) => p.observe));
    });
    test('mpv properties the UI sets', () => {
        expect(used.mpv.set).toEqual(names(props, (p) => p.set));
    });
    test('mpv commands the UI sends', () => {
        expect(used.mpv.commands).toEqual(Object.keys(schema.mpv.commands).sort());
    });
    test('every optional method names a capability or says why', () => {
        for (const [name, m] of Object.entries(schema.methods)) {
            if (!m.required) expect([name, Boolean(m.capability || m.description || name.startsWith('discord-'))]).toEqual([name, true]);
        }
    });
    test("bridge.md's tables match the schema (node ui/tests/bridgeTables.js --write)", () => {
        const { md, schema } = bridgeTables.read();
        expect(md).toEqual(bridgeTables.withTables(md, schema));
    });
});
