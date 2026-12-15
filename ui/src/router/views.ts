// Copyright (C) 2017-2026 Smart code 203358507

// Which views the router keeps, as plain functions of its routes (tested in
// tests/router/views.test.js). Turbo: the slot after the views holds the
// player parked while its video plays on a TV or a second screen (stremio/cast
// parking.ts): leaving the player keeps it mounted and hidden, so the cast
// goes on, and opening the player again shows the same one (same key).

import { matchPath, parsePath } from 'react-router';
import type { Location } from 'react-router';
import { PLAYER_PATH } from './getBackFallback';

type RouteDef = { path: string, view: number };
type View<R extends RouteDef> = { key: string, location: Location, route: R };

const viewCount = (routes: RouteDef[]) => Math.max(...routes.map((route) => route.view)) + 1;

const routeFor = <R extends RouteDef>(routes: R[], location: Pick<Location, 'pathname'>) =>
    routes.find((route) => matchPath({ path: route.path, end: true }, location.pathname));

const isPlayer = <R extends RouteDef>(view: View<R> | null) => view !== null && view.route.path === PLAYER_PATH;

const nextViews = <R extends RouteDef>(routes: R[], currentViews: (View<R> | null)[], location: Location, park = false) => {
    const route = routeFor(routes, location);
    if (!route) {
        return currentViews;
    }
    const count = viewCount(routes);
    const parkedSlot = count;
    const leaving = currentViews.slice(0, count).find(isPlayer) ?? currentViews[parkedSlot] ?? null;
    const parked = park && route.path !== PLAYER_PATH ? leaving : null;

    return Array.from({ length: count + 1 }, (_, index): View<R> | null => {
        if (index === parkedSlot) {
            return parked;
        }
        if (index < route.view) {
            return currentViews[index] || null;
        }
        if (index === route.view) {
            return { key: `${route.view}:${route.path}`, location, route };
        }
        return null;
    });
};

// The parked player moves to path (the next episode on the TV), staying
// parked: same key, so the same player takes the new address.
const moveParkedView = <R extends RouteDef>(routes: R[], currentViews: (View<R> | null)[], path: string, seq: number) => {
    const parkedSlot = viewCount(routes);
    const parked = currentViews[parkedSlot] ?? null;
    const { pathname = '/', search = '', hash = '' } = parsePath(path);
    const location: Location = { pathname, search, hash, state: null, key: `parked-${seq}` };
    if (parked === null || routeFor(routes, location)?.path !== PLAYER_PATH) return currentViews;
    return [...currentViews.slice(0, parkedSlot), { ...parked, location }];
};

export { viewCount, nextViews, moveParkedView };
export type { View };
