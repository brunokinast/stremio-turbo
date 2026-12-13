// Copyright (C) 2017-2026 Smart code 203358507

// Add-on subtitles on a second screen (Smart View / Miracast, HDMI). stremio-video draws add-on
// subtitles in HTML, in the WebView, which stays on the phone: the TV only showed the subtitles mpv
// decodes itself (embedded ones). While a screen has the video, the selected add-on subtitle goes
// to the app (bridge screen-subtitles) through the engine's converter (any encoding to UTF-8 SRT,
// the delay applied), and the app's player draws it on the TV.

import { useEffect } from 'react';
import { usePlatform } from 'stremio/common';

// subtitlesSrc: the selected add-on subtitle's URL (null: none); subtitlesDelay in ms.
const useScreenSubtitles = (screen: string | null, baseUrl: string | null, subtitlesSrc: string | null, subtitlesDelay: number) => {
    const { shell } = usePlatform();
    useEffect(() => {
        if (screen === null || baseUrl === null || subtitlesSrc === null) {
            return;
        }
        const url = new URL('subtitles.srt', baseUrl);
        url.searchParams.set('from', subtitlesSrc);
        if (subtitlesDelay !== 0) {
            url.searchParams.set('offset', String(subtitlesDelay));
        }
        shell.send('screen-subtitles', { url: url.toString() });
        return () => shell.send('screen-subtitles', { url: null });
    }, [shell, screen, baseUrl, subtitlesSrc, subtitlesDelay]);
};

export default useScreenSubtitles;
