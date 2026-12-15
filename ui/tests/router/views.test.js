// Copyright (C) 2017-2026 Smart code 203358507

// The router's views and its parked player slot (src/router/views.ts).

const { nextViews, moveParkedView, viewCount } = require('../../src/router/views');
const { PLAYER_PATH } = require('../../src/router/getBackFallback');

const routes = [
    { path: '/', view: 0 },
    { path: '/search', view: 1 },
    { path: '/detail/:type/:id/:videoId?', view: 2 },
    { path: PLAYER_PATH, view: 3 },
];
const PARKED = viewCount(routes);
const at = (pathname, key = pathname) => ({ pathname, search: '', hash: '', state: null, key });

describe('router views', () => {
    const player = nextViews(routes, nextViews(routes, [], at('/')), at('/player/s1'));
    it('leaving the player while it plays elsewhere parks it, same key', () => {
        const views = nextViews(routes, player, at('/search'), true);
        expect(views[PARKED].key).toBe(player[3].key);
        expect(views[3]).toBeNull();
        expect(views[1].location.pathname).toBe('/search');
    });
    it('without a cast, leaving drops it', () => {
        expect(nextViews(routes, player, at('/search'), false)[PARKED]).toBeNull();
    });
    it('opening the player again unparks it into its view, same key', () => {
        const parked = nextViews(routes, player, at('/search'), true);
        const back = nextViews(routes, parked, at('/player/s1'), true);
        expect(back[PARKED]).toBeNull();
        expect(back[3].key).toBe(player[3].key);
    });
    it('the parked player moves to the next video, still parked', () => {
        const parked = nextViews(routes, player, at('/search'), true);
        const moved = moveParkedView(routes, parked, '/player/s2', 1);
        expect(moved[PARKED].key).toBe(player[3].key);
        expect(moved[PARKED].location.pathname).toBe('/player/s2');
        expect(moved[1]).toBe(parked[1]);
        expect(moveParkedView(routes, parked, '/search', 2)).toBe(parked); // only a player address
        expect(moveParkedView(routes, player, '/player/s2', 3)).toBe(player); // nothing parked
    });
});
