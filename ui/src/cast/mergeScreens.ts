// Copyright (C) 2017-2026 Smart code 203358507

// One row per TV: the engine's TVs, the screens the phone's Wi-Fi Direct scan
// found (they only take mirroring) and the app's second screen are often the
// same TV. A Samsung names its Wi-Fi Direct address in its DLNA description
// (mirrorMac; AU7700: b2:99:d7:34:48:de, the scan's address too); the same
// adapter's address may differ in the locally administered bit (0x02 of the
// first octet). Without an address, the names match once normalized.

import type { CastTV } from 'stremio/engine';

type NearbyScreen = { name: string, address: string };
type MergedTV = CastTV & {
    // a nearby screen is this TV: mirroring is one of its ways
    mirror: boolean,
    // the app's second screen is this TV (Smart View, mirroring now)
    mirroring: boolean,
};

const macBytes = (mac: string): number[] | null => {
    const parts = mac.trim().toLowerCase().split(/[:-]/);
    if (parts.length !== 6 || parts.some((p) => !/^[0-9a-f]{2}$/.test(p))) return null;
    return parts.map((p) => parseInt(p, 16));
};

// Same adapter: equal, or equal but for the locally administered bit.
const sameMac = (a: string | undefined, b: string | undefined): boolean => {
    const x = a ? macBytes(a) : null;
    const y = b ? macBytes(b) : null;
    if (!x || !y) return false;
    return (x[0] === y[0] || (x[0] ^ 0x02) === y[0]) && x.slice(1).every((v, i) => v === y[i + 1]);
};

// "[TV] Samsung AU7700 55 TV", "DIRECT-FASamsung AU7700 55 TV" → "samsungau770055tv".
const normalName = (name: string) => name
    .replace(/^direct-[0-9a-z]{2}/i, '')
    .replace(/\[tv\]/gi, '')
    .toLowerCase()
    .replace(/[^\p{L}\p{N}]/gu, '');

const sameName = (a: string, b: string) => {
    const x = normalName(a);
    return x !== '' && x === normalName(b);
};

const mergeScreens = (tvs: CastTV[], nearby: NearbyScreen[], screen: { name: string } | null) => {
    const matched = new Set<NearbyScreen>();
    const merged: MergedTV[] = tvs.map((tv) => {
        const peer = nearby.find((n) => sameMac(tv.mirrorMac, n.address)) ?? nearby.find((n) => sameName(tv.name, n.name));
        if (peer) matched.add(peer);
        return { ...tv, mirror: peer !== undefined, mirroring: screen !== null && sameName(tv.name, screen.name) };
    });
    return { tvs: merged, nearby: nearby.filter((n) => !matched.has(n)) };
};

export { mergeScreens, sameMac, normalName };
export type { MergedTV, NearbyScreen };
