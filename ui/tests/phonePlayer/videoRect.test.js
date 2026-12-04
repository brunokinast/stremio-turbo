// Where the picture goes on the S25 in landscape (2340×1080 pixels, a 103 px
// camera cutout on one short edge), in CSS pixels at its 2.8125 density:
// 832×384, a 36.6 px inset on one side.

const { default: videoRect } = require('../../src/phonePlayer/videoRect');

const view = { width: 832, height: 384 };
const camera = { top: 0, right: 0, bottom: 0, left: 36.6 };
const round = ({ rect, margins }) => ({
    rect: rect && Object.fromEntries(Object.entries(rect).map(([k, v]) => [k, Math.round(v)])),
    margins: Object.fromEntries(Object.entries(margins).map(([k, v]) => [k, Math.round(v * 1000) / 1000])),
});

describe('videoRect', () => {
    it('never moves 16:9 for the camera', () => {
        const free = round(videoRect({ width: 3840, height: 2160 }, view, camera, true, 'contain'));
        const clear = round(videoRect({ width: 3840, height: 2160 }, view, camera, false, 'contain'));
        expect(free.rect).toEqual({ left: 75, top: 0, width: 683, height: 384 });
        expect(clear.rect).toEqual(free.rect);
    });

    it('keeps a scope film clear of the camera, centred, unless the camera area is used', () => {
        const picture = { width: 3840, height: 1606 };
        expect(round(videoRect(picture, view, camera, true, 'contain')).rect).toEqual({ left: 0, top: 18, width: 832, height: 348 });
        expect(round(videoRect(picture, view, camera, false, 'contain'))).toEqual({
            rect: { left: 37, top: 33, width: 759, height: 317 },
            margins: { left: 0.044, right: 0.044, top: 0, bottom: 0 },
        });
    });

    it('fills and stretches over the whole screen, camera or not; a cropped picture keeps its on-screen part', () => {
        const picture = { width: 3840, height: 1606 };
        expect(round(videoRect(picture, view, camera, false, 'cover'))).toEqual({
            rect: { left: 0, top: 0, width: 832, height: 384 },
            margins: { left: 0, right: 0, top: 0, bottom: 0 },
        });
        expect(round(videoRect(picture, view, camera, false, 'fill')).rect).toEqual({ left: 0, top: 0, width: 832, height: 384 });
        // 16:9 cropped to fill overflows top and bottom: the subtitles stay above the screen's bottom.
        expect(round(videoRect({ width: 3840, height: 2160 }, view, camera, false, 'cover')).rect).toEqual({ left: 0, top: 0, width: 832, height: 384 });
    });

    it('has margins but no rectangle before the picture is known', () => {
        expect(round(videoRect(null, view, camera, false, 'contain'))).toEqual({ rect: null, margins: { left: 0.044, right: 0.044, top: 0, bottom: 0 } });
        expect(videoRect(null, { width: 0, height: 0 }, camera, false, 'contain').rect).toBeNull();
    });
});
