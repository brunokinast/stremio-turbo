// Shared by the vector and flow tests: a table kept as JSON in
// engine/internal/play/testdata/, so the engine's port replays it.
// UPDATE_VECTORS=1 rewrites the file from today's TS; otherwise the TS must
// still match it. Infinity is written as the string "Infinity".

const fs = require('fs');
const path = require('path');

const DIR = path.join(__dirname, '..', '..', '..', 'engine', 'internal', 'play', 'testdata');

const encode = (value) => JSON.parse(JSON.stringify(value, (_key, v) => v === Infinity ? 'Infinity' : v));

const checkVectors = (name, value) => {
    const file = path.join(DIR, `${name}.json`);
    const data = encode(value);
    if (process.env.UPDATE_VECTORS === '1') {
        fs.mkdirSync(DIR, { recursive: true });
        fs.writeFileSync(file, `${JSON.stringify(data, null, 2)}\n`);
    }
    expect(data).toEqual(JSON.parse(fs.readFileSync(file, 'utf8')));
};

module.exports = { checkVectors };
