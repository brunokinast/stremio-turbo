// Copyright (C) 2017-2026 Smart code 203358507

// The streaming server's record of every file on disk (our Rivulet fork,
// /downloads): kept files (downloaded whole, deleted only on request; a
// played file becomes kept), temporary ones (measurements, leased), and
// unkept files (data on disk with no record, listed by path). The records
// come from the engine store (stremio/engine), which every view shares; the
// types are generated from the engine's.

import { useCallback } from 'react';
import { currentDownloads, sync, useDisk, useDownloadList, useEngine, useEngineUrl } from 'stremio/engine';
import * as client from 'stremio/engine/client';
import type { DiskInfo, Download, DownloadKind, DownloadMeta, DownloadRequest, DownloadState } from 'stremio/engine';

// The server's records, fetched now, or null when it doesn't support them.
// (For the smart-play modules that read right after a command; views use
// the store.)
const listDownloads = async (): Promise<Download[] | null> => {
    await sync();
    return currentDownloads();
};

const addDownload = (baseUrl: string, infoHash: string, fileIdx: number, sources: string[], request: DownloadRequest = {}): Promise<Download> =>
    client.addDownload(infoHash, fileIdx, sources, request, baseUrl);
const markWatched = (baseUrl: string, infoHash: string, fileIdx: number): void => {
    void client.markWatched(infoHash, fileIdx, baseUrl);
};
const setDownloadMeta = (baseUrl: string, infoHash: string, fileIdx: number, meta: DownloadMeta): Promise<void> =>
    client.setDownloadMeta(infoHash, fileIdx, meta, baseUrl);
const setPaused = (baseUrl: string, infoHash: string, fileIdx: number, paused: boolean): Promise<void> =>
    client.setPaused(infoHash, fileIdx, paused, baseUrl);
const removeDownload = (baseUrl: string, infoHash: string, fileIdx: number, path?: string): Promise<void> =>
    client.removeDownload(infoHash, fileIdx, path, baseUrl);

type Removable = Pick<Download, 'infoHash' | 'fileIdx'> & { path?: string };

// The server's records and disk space, with the commands the Downloads
// screen offers.
const useDownloads = () => {
    const baseUrl = useEngineUrl();
    const downloads = useDownloadList();
    const disk = useDisk();
    const loaded = useEngine((s) => s.status !== 'connecting');

    const remove = useCallback(async (records: Removable[]) => {
        await Promise.all(records.map(({ infoHash, fileIdx, path }) => client.removeDownload(infoHash, fileIdx, path)));
    }, []);

    const pause = useCallback(async (record: Pick<Download, 'infoHash' | 'fileIdx'>, paused: boolean) => {
        await client.setPaused(record.infoHash, record.fileIdx, paused);
    }, []);

    // Resumes a stopped file: a paused one is unpaused; an unkept one is
    // recorded as kept, so it finishes in the background.
    const resume = useCallback(async (record: Download) => {
        if (record.kind === 'unkept') {
            await client.addDownload(record.infoHash, record.fileIdx, [`dht:${record.infoHash}`], { kind: 'kept', origin: 'resume', meta: record.meta }).catch(() => undefined);
        } else {
            await client.setPaused(record.infoHash, record.fileIdx, false);
        }
    }, []);

    return { downloads, disk, loaded, remove, pause, resume, baseUrl };
};

// All of the file is on disk (an unkept file can be whole too).
const isComplete = (d: Download) => d.phase === 'complete';

// Origins smart play gives a record by itself. A record with any other
// origin (the user's own download, "manual" or "resume") is never replaced or
// deleted by smart play.
const AUTOMATIC_ORIGINS = ['picker', 'play', 'next'];
const isAutomatic = (d: Pick<Download, 'origins'>) => (d.origins ?? []).every((origin) => AUTOMATIC_ORIGINS.includes(origin));

// A kept record of this file exists (a download the picker must not delete).
const hasKept = (records: Download[] | null, file: { infoHash: string, fileIdx: number | null }) =>
    (records ?? []).some((d) => d.kind === 'kept' && d.infoHash === file.infoHash && d.fileIdx === file.fileIdx);

// How many files are downloading now (the nav tab's badge).
const useActiveDownloads = (): number => {
    const downloads = useDownloadList();
    return (downloads ?? []).filter((d) => d.state === 'downloading' || d.state === 'queued').length;
};

export type { Download, DownloadKind, DownloadMeta, DownloadRequest, DownloadState, DiskInfo };
export { listDownloads, addDownload, markWatched, setDownloadMeta, setPaused, removeDownload, isComplete, isAutomatic, hasKept, useDownloads, useActiveDownloads };
