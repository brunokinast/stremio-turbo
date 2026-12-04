// Touch taps on the picture: one tap waits (it toggles the controls unless a
// second follows), two quick taps on one half seek, further taps keep adding.

const { classifyTap } = require('../../src/phonePlayer/taps');

const run = (taps) => {
    let state = null;
    return taps.map(([at, side]) => {
        const r = classifyTap(state, at, side);
        state = r.state;
        return r.action.kind === 'seek' ? r.action.side : 'wait';
    });
};

describe('classifyTap', () => {
    it('waits on a single tap', () => {
        expect(run([[0, 1]])).toEqual(['wait']);
    });
    it('seeks on a double tap, on the tapped half', () => {
        expect(run([[0, 1], [200, 1]])).toEqual(['wait', 1]);
        expect(run([[0, -1], [200, -1]])).toEqual(['wait', -1]);
    });
    it('keeps adding while the taps continue', () => {
        expect(run([[0, 1], [200, 1], [700, 1], [1300, 1]])).toEqual(['wait', 1, 1, 1]);
    });
    it('does not seek on slow taps or taps on different halves', () => {
        expect(run([[0, 1], [400, 1]])).toEqual(['wait', 'wait']);
        expect(run([[0, 1], [200, -1]])).toEqual(['wait', 'wait']);
        expect(run([[0, 1], [200, 1], [1000, 1]])).toEqual(['wait', 1, 'wait']);
    });
});
