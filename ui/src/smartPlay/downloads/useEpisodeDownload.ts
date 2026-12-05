// Copyright (C) 2017-2026 Smart code 203358507

// The streams page's download buttons, a client of the engine's download
// jobs (engine/internal/play/jobs.go): a quality row's ⬇ races that tier's
// top sources and keeps the fastest; a source's ⬇ keeps that source. Both
// use the page's own session (its ranked sources). The episode's state for
// the buttons: its record (kept, not complete) or a job running for it.

import { useCallback, useMemo } from 'react';
import { newId, startJob, useJobs } from 'stremio/engine';
import type { DownloadJob } from 'stremio/engine';
import { useDownloads } from './downloads';
import type { Download } from './downloads';
import type { RankedSource } from '../tiers';

type Options = {
    // The page's smart play session.
    page: string | null,
    metaId: string | null,
    videoId: string | null,
};

type EpisodeDownloadState = {
    // The episode's kept record still downloading (or paused), if any.
    record: Download | null,
    // A job running for this episode, if any.
    racing: DownloadJob | null,
    download: (tierKey: string) => void,
    downloadSource: (source: RankedSource, tierKey: string) => void,
};

const useEpisodeDownload = ({ page, metaId, videoId }: Options): EpisodeDownloadState => {
    const { downloads } = useDownloads();
    const jobs = useJobs();
    const record = useMemo(() => (downloads ?? []).find((d) => d.kind === 'kept' && d.state !== 'complete' && d.meta?.metaId === metaId && d.meta?.videoId === videoId) ?? null, [downloads, metaId, videoId]);
    const racing = useMemo(() => Object.values(jobs ?? {}).find((job) => job.state === 'racing' && job.metaId === metaId && job.episodes.some((ep) => ep.videoId === videoId)) ?? null, [jobs, metaId, videoId]);

    const download = useCallback((tierKey: string) => {
        if (page !== null) {
            startJob(newId('j'), { kind: 'episode', page, tier: tierKey }).catch(() => undefined);
        }
    }, [page]);

    const downloadSource = useCallback((source: RankedSource, tierKey: string) => {
        if (page !== null && source.fileIdx !== null) {
            startJob(newId('j'), { kind: 'keep', page, tier: tierKey, file: { infoHash: source.infoHash, fileIdx: source.fileIdx } }).catch(() => undefined);
        }
    }, [page]);

    return { record, racing, download, downloadSource };
};

export type { EpisodeDownloadState };
export default useEpisodeDownload;
