// Copyright (C) 2017-2026 Smart code 203358507

// An episode's download, as every surface shows it: the engine's one reading
// of it (state.episodes: choosing with its race, downloading, waiting,
// paused, stuck, failed with a reason, on disk), and the streams page's
// commands. A download is the page race's other outcome (the engine's
// play/download.go): ⬇ on a quality row races that quality's sources and
// keeps the fastest; ⬇ on a source keeps that source.

import { useCallback } from 'react';
import { dismissJob, newId, playCommand, useVideoState } from 'stremio/engine';
import type { VideoDownload } from 'stremio/engine';
import useEngineErrorToast from '../engineError';
import type { RankedSource } from '../tiers';

type VideoDownloadControl = {
    // The episode's download, null when it has none.
    download: VideoDownload | null,
    // ⬇ on a quality row: its race keeps the fastest.
    start: (tierKey: string) => void,
    // ⬇ on a source: keeps that source.
    startSource: (source: RankedSource, tierKey: string) => void,
    // While choosing: keep the race's leader now; stop.
    leader: () => void,
    cancel: () => void,
    // A failed download: forget it.
    dismiss: () => void,
};

const useVideoDownload = (page: string | null, metaId: string | null, videoId: string | null): VideoDownloadControl => {
    const download = useVideoState(metaId, videoId);
    const showError = useEngineErrorToast();
    const job = download?.job ?? null;

    const start = useCallback((tierKey: string) => {
        if (page !== null) {
            playCommand(page, { action: 'download', tier: tierKey, job: newId('d') }).catch(showError);
        }
    }, [page, showError]);
    const startSource = useCallback((source: RankedSource, tierKey: string) => {
        if (page !== null && source.fileIdx !== null) {
            playCommand(page, { action: 'download', tier: tierKey, file: { infoHash: source.infoHash, fileIdx: source.fileIdx }, job: newId('d') }).catch(showError);
        }
    }, [page, showError]);
    const leader = useCallback(() => {
        if (page !== null) {
            playCommand(page, { action: 'leader' }).catch(showError);
        }
    }, [page, showError]);
    // A download chosen by the page's race stops through the page; another
    // (a season's, the next episode's) through its job.
    const cancel = useCallback(() => {
        if (download?.race !== undefined && page !== null) {
            playCommand(page, { action: 'cancel' }).catch(showError);
        } else if (job !== null) {
            dismissJob(job).catch(showError);
        }
    }, [download?.race, page, job, showError]);
    // The failure beside a copy, else the failed download itself.
    const failedJob = download?.failure?.job ?? job;
    const dismiss = useCallback(() => {
        if (failedJob !== null) {
            dismissJob(failedJob).catch(showError);
        }
    }, [failedJob, showError]);

    return { download, start, startSource, leader, cancel, dismiss };
};

export type { VideoDownloadControl };
export default useVideoDownload;
