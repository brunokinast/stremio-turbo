// Copyright (C) 2017-2025 Smart code 203358507

import React from 'react';
import { flushSync } from 'react-dom';
import { Routes as RRoutes, Route as RRoute, useLocation, useNavigate, useNavigationType } from 'react-router';
import type { Location } from 'react-router';
import { useProfile } from 'stremio/common';
import { supportsViewTransitions } from 'stremio/common/Platform/device';
import { parkingSnapshot, useParkable, useParkedMove } from 'stremio/cast';
import routerPaths from './routerPaths';
import Route from './Route';
import { moveParkedView, nextViews, viewCount } from './views';
import type { View } from './views';

type RouterPath = typeof routerPaths[number];
type CachedView = View<RouterPath>;

const PARKED = viewCount(routerPaths);
const getNextViews = (currentViews: (CachedView | null)[], location: Location, park = false) => nextViews(routerPaths, currentViews, location, park);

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

    const move = useParkedMove();
    React.useEffect(() => {
        if (move) setViews((currentViews) => moveParkedView(routerPaths, currentViews, move.path, move.seq));
    }, [move]);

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
