// Copyright (C) 2017-2026 Smart code 203358507

// Watch on the Downloads screen: plays a downloaded file straight from its
// record, without the episode page (which needs the internet for its sources).

import { useCallback } from 'react';
import { useNavigate } from 'react-router';
import { useCore } from 'stremio/core';
import { isComplete } from './downloads';
import type { Download } from './downloads';

const CINEMETA = 'https://v3-cinemeta.strem.io/manifest.json';

// Pictures and text a torrent carries beside the video (posters, NFO, a
// sample's screenshots): kept with it, never played.
const NOT_VIDEO = /\.(jpe?g|png|gif|webp|bmp|nfo|txt|srt|ass|ssa|sub|idx|sfv|md5|url|exe|pdf)$/i;

// A file can be watched once it's whole, or (online) while it downloads: the
// rest streams in.
const canWatch = (record: Download, online: boolean) =>
    record.fileIdx >= 0 && record.bytesCompleted > 0 && (isComplete(record) || online) &&
    !NOT_VIDEO.test(record.path || record.name || '');

// The player route for a file whose stream is encoded: with the show's ids it
// keeps the library and progress; the show's info comes from Cinemeta online
// and from the saved copy (Turbo Downloads) offline.
const watchPath = (encodedStream: string, serverUrl: string, record: Download, online: boolean): string => {
    const stream = encodeURIComponent(encodedStream);
    const meta = record.meta;
    if (meta?.metaId === undefined) {
        return `/player/${stream}`;
    }
    const turbo = `${serverUrl.replace(/\/+$/, '')}/turbo-addon/manifest.json`;
    const videoId = meta.videoId ?? meta.metaId;
    const type = meta.type ?? (videoId.includes(':') ? 'series' : 'movie');
    return ['/player', stream, turbo, online ? CINEMETA : turbo, type, meta.metaId, videoId]
        .map((part, i) => i < 2 ? part : encodeURIComponent(part)).join('/');
};

const useWatchDownload = (serverUrl: string | null, online: boolean) => {
    const core = useCore();
    const navigate = useNavigate();
    return useCallback((record: Download) => {
        if (serverUrl === null) {
            return;
        }
        core.transport.encodeStream({ name: 'Downloaded', description: '', infoHash: record.infoHash, fileIdx: record.fileIdx })
            .then((encoded) => {
                if (typeof encoded === 'string') {
                    navigate(watchPath(encoded, serverUrl, record, online));
                }
            })
            .catch((error) => console.warn('watch download', error));
    }, [serverUrl, online]);
};

export { canWatch, watchPath, useWatchDownload };
