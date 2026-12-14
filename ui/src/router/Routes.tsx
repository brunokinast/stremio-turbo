// Copyright (C) 2017-2025 Smart code 203358507

import React from 'react';
import { flushSync } from 'react-dom';
import { Routes as RRoutes, Route as RRoute, useLocation, useNavigate, useNavigationType, matchPath } from 'react-router';
import type { Location } from 'react-router';
import { useProfile } from 'stremio/common';
import { supportsViewTransitions } from 'stremio/common/Platform/device';
import { parkingSnapshot, useParkable } from 'stremio/cast';
import routerPaths from './routerPaths';
import Route from './Route';
import { PLAYER_PATH } from './getBackFallback';

type RouterPath = typeof routerPaths[number];
type CachedView = {
    key: string,
    location: Location,
    route: RouterPath,
};

const VIEW_COUNT = Math.max(...routerPaths.map((route) => route.view)) + 1;

const getRouteForLocation = (location: Location) => {
    return routerPaths.find((route) => matchPath({ path: route.path, end: true }, location.pathname));
};

// Turbo: the slot after the views holds the player parked while its video
// plays on a TV or a second screen (stremio/cast parking.ts): leaving the
// player keeps it mounted and hidden, so the cast goes on, and opening the
// player again shows the same one (same key).
const PARKED = VIEW_COUNT;
const isPlayer = (view: CachedView | null) => view !== null && view.route.path === PLAYER_PATH;

const getNextViews = (currentViews: (CachedView | null)[], location: Location, park = false) => {
    const route = getRouteForLocation(location);
    if (!route) {
        return currentViews;
    }
    const leaving = currentViews.slice(0, VIEW_COUNT).find(isPlayer) ?? currentViews[PARKED] ?? null;
    const parked = park && route.path !== PLAYER_PATH ? leaving : null;

    return Array.from({ length: VIEW_COUNT + 1 }, (_, index) => {
        if (index === PARKED) {
            return parked;
        }
        if (index < route.view) {
            return currentViews[index] || null;
        }

        if (index === route.view) {
            return {
                key: `${route.view}:${route.path}`,
                location,
                route,
            };
        }

        return null;
    });
};

const Routes = () => {
    const location = useLocation();
    const navigate = useNavigate();
    const navigationType = useNavigationType();
    const profile = useProfile();
    const previousAuthRef = React.useRef(profile.auth);
    const [views, setViews] = React.useState<(CachedView | null)[]>(() => getNextViews([], location));

    /**
     * Replaced onRouteChange with following useEffect:
     */
    React.useEffect(() => {
        // Handle redirect if user logs out
        if (previousAuthRef.current !== null && profile.auth === null) {
            previousAuthRef.current = profile.auth;
            navigate('/intro', { replace: true });
        }

        // Handle redirect if user is logged in on intro screen
        if (profile.auth !== null && location.pathname === '/intro') {
            navigate('/', { replace: true });
        }
        previousAuthRef.current = profile.auth;
    }, [location.pathname, profile.auth]);

    React.useLayoutEffect(() => {
        const park = parkingSnapshot().parked !== null;
        const updateViews = () => setViews((currentViews) => getNextViews(currentViews, location, park));

        if (
            navigationType === 'PUSH' &&
            supportsViewTransitions &&
            typeof document.startViewTransition === 'function' &&
            !window.matchMedia('(prefers-reduced-motion: reduce)').matches
        ) {
            document.startViewTransition(() => flushSync(updateViews));
        } else {
            updateViews();
        }
    }, [location, navigationType]);

    // The cast ended away from the player: the parked player closes (core unloads it).
    const parkable = useParkable();
    React.useEffect(() => {
        if (!parkable) setViews((currentViews) => currentViews[PARKED] ? [...currentViews.slice(0, PARKED), null] : currentViews);
    }, [parkable]);

    const parkedView = views[PARKED] ?? null;
    const shownViews = views.slice(0, PARKED).filter((view): view is CachedView => view !== null);
    // The parked player first: only the last view shows (styles.css).
    const visibleViews = parkedView ? [parkedView, ...shownViews] : shownViews;

    return (
        <div className={'routes-container'}>
            {
                visibleViews.map((view, index) => (
                    <RRoutes key={view.key} location={view.location}>
                        <RRoute
                            path={view.route.path}
                            element={<Route component={view.route.element} focused={view !== parkedView && index === visibleViews.length - 1} />}
                        />
                    </RRoutes>
                ))
            }
        </div>
    );
};

export default Routes;
