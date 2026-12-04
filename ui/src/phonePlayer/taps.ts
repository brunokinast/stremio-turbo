// Copyright (C) 2017-2026 Smart code 203358507

// Touch taps on the picture, classified (pure, for tests): a single tap shows
// or hides the controls once it's clear no second tap follows; two quick taps
// on one half seek 10 s back or forward; more taps on the same half keep
// adding 10 s, as YouTube does.

const DOUBLE_TAP = 300; // ms between the taps of a double tap
const STREAK = 700; // ms within which another tap on the same half adds a seek

type Side = -1 | 1;
type TapState = { at: number, side: Side, streak: boolean } | null;
type TapAction = { kind: 'wait' } | { kind: 'seek', side: Side };

const classifyTap = (state: TapState, at: number, side: Side): { action: TapAction, state: TapState } => {
    if (state !== null && state.side === side && at - state.at <= (state.streak ? STREAK : DOUBLE_TAP)) {
        return { action: { kind: 'seek', side }, state: { at, side, streak: true } };
    }
    return { action: { kind: 'wait' }, state: { at, side, streak: false } };
};

export type { Side, TapState, TapAction };
export { classifyTap, DOUBLE_TAP };
