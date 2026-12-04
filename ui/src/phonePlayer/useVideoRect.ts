// Copyright (C) 2017-2026 Smart code 203358507

// The picture's rectangle on screen (videoRect.ts) from the shell's
// video-params, the viewport and its safe-area insets. With fullscreenPlayer
// the margins go to the app (mpv's video-margin-ratio-*), so the video and the
// add-on subtitles share one rectangle.

import { useEffect, useRef, useState } from 'react';
import { usePlatform } from 'stremio/common';
import { isCameraAreaUsed } from './cameraArea';
import videoRect from './videoRect';
import type { Insets, Margins, Rect, Size, VideoScale } from './videoRect';

type PropChange = { name: string, data: any };

// env(safe-area-inset-*) as pixels: a hidden probe padded by them.
const readInsets = (): Insets => {
    const probe = document.createElement('div');
    probe.style.cssText = 'position:fixed;visibility:hidden;pointer-events:none;' +
        'padding:env(safe-area-inset-top) env(safe-area-inset-right) env(safe-area-inset-bottom) env(safe-area-inset-left)';
    document.body.appendChild(probe);
    const style = getComputedStyle(probe);
    const insets = {
        top: parseFloat(style.paddingTop) || 0,
        right: parseFloat(style.paddingRight) || 0,
        bottom: parseFloat(style.paddingBottom) || 0,
        left: parseFloat(style.paddingLeft) || 0,
    };
    probe.remove();
    return insets;
};

const viewSize = (): Size => ({ width: window.innerWidth, height: window.innerHeight });

const useVideoRect = (scale: VideoScale | null): Rect | null => {
    const { shell } = usePlatform();
    const [picture, setPicture] = useState<Size | null>(null);
    const [view, setView] = useState<{ size: Size, insets: Insets }>(() => ({ size: viewSize(), insets: readInsets() }));
    const [useCameraArea] = useState(isCameraAreaUsed);

    useEffect(() => {
        if (!shell.active) return;
        const onPropChange = ({ name, data }: PropChange) => {
            if (name !== 'video-params') return;
            const width = data?.dw ?? data?.w;
            const height = data?.dh ?? data?.h;
            setPicture(typeof width === 'number' && typeof height === 'number' && width > 0 && height > 0 ? { width, height } : null);
        };
        shell.on('mpv-prop-change', onPropChange);
        return () => shell.off('mpv-prop-change', onPropChange);
    }, [shell]);

    useEffect(() => {
        const onResize = () => setView({ size: viewSize(), insets: readInsets() });
        window.addEventListener('resize', onResize);
        return () => window.removeEventListener('resize', onResize);
    }, []);

    const { rect, margins } = videoRect(picture, view.size, view.insets, useCameraArea, scale ?? 'contain');

    // The app lays the video out inside the same margins (only on change).
    const sent = useRef<Margins | null>(null);
    useEffect(() => {
        if (!shell.capabilities.fullscreenPlayer) return;
        const last = sent.current;
        if (last && last.left === margins.left && last.right === margins.right && last.top === margins.top && last.bottom === margins.bottom) return;
        sent.current = margins;
        shell.send('mpv-set-prop', ['video-margin-ratio-left', margins.left]);
        shell.send('mpv-set-prop', ['video-margin-ratio-right', margins.right]);
        shell.send('mpv-set-prop', ['video-margin-ratio-top', margins.top]);
        shell.send('mpv-set-prop', ['video-margin-ratio-bottom', margins.bottom]);
    }, [shell, margins.left, margins.right, margins.top, margins.bottom]);

    return rect;
};

export default useVideoRect;
