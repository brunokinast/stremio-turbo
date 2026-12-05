// The reference tables in apps/contract/bridge.md, rendered from bridge.schema.json (the only
// source): bridgeContract.test.js fails when they're out of date, and
// `node ui/tests/bridgeTables.js --write` (part of `mise run gen`) rewrites them.
const fs = require('fs');
const path = require('path');

const CONTRACT = path.join(__dirname, '..', '..', 'apps', 'contract');
const BEGIN = '<!-- tables: generated from bridge.schema.json by ui/tests/bridgeTables.js -->';
const END = '<!-- end of tables -->';

const cell = (v) => String(v ?? '').split('|').join(String.raw`\|`).replace(/\n/g, ' ');
const yes = (v) => (v ? 'yes' : '');
const table = (head, rows) => [
    `| ${head.join(' | ')} |`,
    `|${head.map(() => '---').join('|')}|`,
    ...rows.map((r) => `| ${r.map(cell).join(' | ')} |`),
].join('\n');

const render = (schema) => {
    const entries = (o) => Object.entries(o).sort(([a], [b]) => a.localeCompare(b));
    return [
        BEGIN,
        '',
        '### INIT properties (capabilities)',
        table(['Name', 'Type', 'Required', 'Meaning'], entries(schema.initProperties).map(([n, p]) => [`\`${n}\``, p.type, yes(p.required), p.description])),
        '',
        '### Methods (UI → app)',
        table(['Method', 'Args', 'Required', 'Capability', 'Meaning'], entries(schema.methods).map(([n, m]) => [`\`${n}\``, m.args, yes(m.required), m.capability ? `\`${m.capability}\`` : '', m.description])),
        '',
        '### Signals (app → UI)',
        table(['Signal', 'Arg', 'Required', 'Meaning'], entries(schema.signals).map(([n, s]) => [`\`${n}\``, s.arg, yes(s.required), s.description])),
        '',
        '### mpv properties',
        table(['Property', 'Type', 'Observed', 'Set', 'Required', 'Meaning'], entries(schema.mpv.properties).map(([n, p]) => [`\`${n}\``, p.type, yes(p.observe), yes(p.set), yes(p.required), p.description])),
        '',
        '### mpv commands',
        table(['Command', 'Args', 'Required'], entries(schema.mpv.commands).map(([n, c]) => [`\`${n}\``, c.args, yes(c.required)])),
        '',
        END,
    ].join('\n');
};

// bridge.md with its tables replaced (or appended under "## Reference" when missing).
const withTables = (md, schema) => {
    const tables = render(schema);
    const i = md.indexOf(BEGIN);
    const j = md.indexOf(END);
    if (i >= 0 && j > i) return md.slice(0, i) + tables + md.slice(j + END.length);
    return `${md.trimEnd()}\n\n## Reference\n${tables}\n`;
};

const read = () => ({
    md: fs.readFileSync(path.join(CONTRACT, 'bridge.md'), 'utf8'),
    schema: JSON.parse(fs.readFileSync(path.join(CONTRACT, 'bridge.schema.json'), 'utf8')),
});

if (require.main === module && process.argv.includes('--write')) {
    const { md, schema } = read();
    fs.writeFileSync(path.join(CONTRACT, 'bridge.md'), withTables(md, schema));
}

module.exports = { render, withTables, read };
