// Copyright (C) 2017-2026 Smart code 203358507

// Casting's UI (docs/roadmap/casting-cleanup): the engine owns the cast and
// publishes it (state "cast"); this presents it. The app's own second screen
// comes from the bridge (screens.ts); a player whose video plays elsewhere
// stays parked when left (parking.ts).

export { default as CastSheet } from './CastSheet';
export { default as CastController } from './CastController';
export { default as CastMiniBar } from './CastMiniBar';
export { default as usePlayerCast } from './usePlayerCast';
export { followCast, moveParked, setParked, parkingSnapshot, useParkable, useParkedMove } from './parking';
export { castEndAction } from './castEnd';
export { ScreensBridge, useScreen } from './screens';
export { castView, screenView } from './castView';
export { useCast, useCastSession, isLive } from './useCast';
