// Copyright (C) 2017-2026 Smart code 203358507

// Applies the engine's JSON Patch operations (RFC 6902 add, remove, replace)
// without mutating: only the objects along each path are copied, so every
// untouched part keeps its identity and selectors over it don't re-render.

import type { PatchOp } from './generated';

type Json = unknown;

const unescape = (key: string) => key.replace(/~1/g, '/').replace(/~0/g, '~');

const setIn = (node: Json, keys: string[], op: string, value: Json): Json => {
    if (keys.length === 0) {
        return value;
    }
    const [key, ...rest] = keys;
    if (Array.isArray(node)) {
        const copy = node.slice();
        const index = key === '-' ? copy.length : Number(key);
        if (rest.length === 0) {
            if (op === 'remove') {
                copy.splice(index, 1);
            } else if (op === 'add') {
                copy.splice(index, 0, value);
            } else {
                copy[index] = value;
            }
            return copy;
        }
        copy[index] = setIn(copy[index], rest, op, value);
        return copy;
    }
    const copy: Record<string, Json> = { ...(node !== null && typeof node === 'object' ? node as Record<string, Json> : {}) };
    if (rest.length === 0 && op === 'remove') {
        delete copy[key];
        return copy;
    }
    copy[key] = setIn(copy[key], rest, op, value);
    return copy;
};

const applyPatch = <T>(doc: T, ops: PatchOp[]): T =>
    ops.reduce<Json>((node, { op, path, value }) => setIn(node, path === '' ? [] : path.slice(1).split('/').map(unescape), op, value), doc) as T;

export default applyPatch;
