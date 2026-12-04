// Copyright (C) 2017-2026 Smart code 203358507

// Where the picture goes, worked out once for both the app (which lays the
// video out inside mpv's video-margin-ratio-*) and the UI (which places the
// add-on subtitles inside the picture). Fit keeps the picture inside the safe
// area unless the camera area is used; Fill and Stretch use the whole screen. The rectangle is
// the picture's on-screen part (where the add-on subtitles go).

type Size = { width: number, height: number };
type Insets = { top: number, right: number, bottom: number, left: number };
type Rect = { left: number, top: number, width: number, height: number };
type Margins = { left: number, right: number, top: number, bottom: number };
type VideoScale = 'contain' | 'cover' | 'fill';

const NO_MARGINS: Margins = { left: 0, right: 0, top: 0, bottom: 0 };

const videoRect = (picture: Size | null, view: Size, insets: Insets, useCameraArea: boolean, scale: VideoScale): { rect: Rect | null, margins: Margins } => {
    if (view.width <= 0 || view.height <= 0) return { rect: null, margins: NO_MARGINS };
    // Symmetric, so the picture stays centred: the larger inset on both sides.
    const clear = scale === 'contain' && !useCameraArea;
    const mx = clear ? Math.max(insets.left, insets.right, 0) : 0;
    const my = clear ? Math.max(insets.top, insets.bottom, 0) : 0;
    const area = { left: mx, top: my, width: view.width - 2 * mx, height: view.height - 2 * my };
    if (area.width <= 0 || area.height <= 0) return { rect: null, margins: NO_MARGINS };
    const margins = { left: mx / view.width, right: mx / view.width, top: my / view.height, bottom: my / view.height };
    if (picture === null || picture.width <= 0 || picture.height <= 0) return { rect: null, margins };
    if (scale === 'fill') return { rect: area, margins };
    const fit = scale === 'cover' ? Math.max : Math.min;
    const s = fit(area.width / picture.width, area.height / picture.height);
    const width = picture.width * s;
    const height = picture.height * s;
    return { rect: onScreen({ left: area.left + (area.width - width) / 2, top: area.top + (area.height - height) / 2, width, height }, view), margins };
};

// The part of the picture on screen: Fill crops it past the edges, and the subtitles placed in
// this rectangle must stay visible.
const onScreen = (rect: Rect, view: Size): Rect => {
    const left = Math.max(0, rect.left);
    const top = Math.max(0, rect.top);
    return { left, top, width: Math.min(view.width, rect.left + rect.width) - left, height: Math.min(view.height, rect.top + rect.height) - top };
};

export type { Size, Insets, Rect, Margins, VideoScale };
export default videoRect;
