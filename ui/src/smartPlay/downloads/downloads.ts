// Copyright (C) 2017-2026 Smart code 203358507

// The streaming server's record of every file on disk (our Rivulet fork,
// /downloads): kept files (downloaded whole, deleted only on request; a
// played file becomes kept), temporary ones (a race's tests, leased), and
// unkept files (data on disk with no record, listed by path). The records
// come from the engine store (stremio/engine), which every view shares; the
// types are generated from the engine's. What each episode's download is
// (choosing, downloading, failed, on disk…) is the engine's `episodes`
// (useVideoDownload).

import { useCallback } from 'react';
import { useDisk, useDownloadList, useEngine, useEngineUrl, useVideoDownloads } from 'stremio/engine';
import * as client from 'stremio/engine/client';
import { isMoving } from './downloadText';
import type { DiskInfo, Download, DownloadKind, DownloadMeta, DownloadRequest, DownloadState } from 'stremio/engine';

type Removable = Pick<Download, 'infoHash' | 'fileIdx'> & { path?: string };

// The server's records and disk space, with the commands the Downloads
// screen offers (they reject with the engine's error).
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
            await client.addDownload(record.infoHash, record.fileIdx, [`dht:${record.infoHash}`], { kind: 'kept', origin: 'resume', meta: record.meta });
        } else {
            await client.setPaused(record.infoHash, record.fileIdx, false);
        }
    }, []);

    return { downloads, disk, loaded, remove, pause, resume, baseUrl };
};

// All of the file is on disk (an unkept file can be whole too).
const isComplete = (d: Download) => d.phase === 'complete';

// How many downloads are moving now (the nav tab's badge): episodes
// choosing, downloading or waiting their turn, and kept files of no episode
// downloading. A race's tests aren't downloads.
const useActiveDownloads = (): number => {
    const episodes = useVideoDownloads();
    const downloads = useDownloadList();
    const moving = Object.values(episodes ?? {}).filter(isMoving).length;
    const loose = (downloads ?? []).filter((d) => d.kind === 'kept' && !d.meta?.videoId && (d.state === 'downloading' || d.state === 'queued')).length;
    return moving + loose;
};

export type { Download, DownloadKind, DownloadMeta, DownloadRequest, DownloadState, DiskInfo };
export { isComplete, useDownloads, useActiveDownloads };
