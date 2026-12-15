// Copyright (C) 2017-2026 Smart code 203358507

// The engine, as the UI sees it: one store fed by the engine's state feed,
// the views over it, and the commands.

export { default as EngineConnector } from './EngineConnector';
export { sync, setBaseUrl } from './store';
export type { EngineSnapshot, EngineStatus } from './store';
export * from './hooks';
export * from './client';
export type * from './generated';
export { WeakSeeders } from './generated';
