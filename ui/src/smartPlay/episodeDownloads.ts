// Copyright (C) 2017-2026 Smart code 203358507

// Episode list: which of a show's episodes have a file on disk, and how far
// each is, from the engine's records (each names its episode).

import { useCallback, useMemo } from 'react';
import { useDownloads } from './downloads';
import type { Download } from './downloads';

// videoId -> its file on disk.
const useEpisodeDownloads = (metaId: string | null, videoIds: string[]) => {
    const { downloads: records, remove: removeRecords } = useDownloads();
    const idsKey = videoIds.join(',');

    const downloads = useMemo(() => {
        const map = new Map<string, Download>();
        if (metaId === null || records === null) {
            return map;
        }
        const kept = records.filter((d) => d.kind === 'kept');
        videoIds.forEach((videoId) => {
            const entry = kept.find((d) => d.meta?.metaId === metaId && d.meta?.videoId === videoId);
            if (entry !== undefined) {
                map.set(videoId, entry);
            }
        });
        return map;
        // idsKey stands for videoIds.
        // eslint-disable-next-line react-hooks/exhaustive-deps
    }, [records, metaId, idsKey]);

    const remove = useCallback((videoId: string) => {
        const entry = downloads.get(videoId);
        if (entry !== undefined) {
            removeRecords([entry]);
        }
    }, [downloads, removeRecords]);

    return { downloads, remove };
};

export type { Download };
export default useEpisodeDownloads;
