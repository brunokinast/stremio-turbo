// Copyright (C) 2017-2026 Smart code 203358507

// Views of the engine store. Each returns a part of the document that keeps
// its identity until that part changes (patches copy only what they touch),
// so a view re-renders only for its own data.

import { useMemo, useSyncExternalStore } from 'react';
import { getSnapshot, subscribe } from './store';
import type { EngineSnapshot } from './store';
import type { Download, EngineState, EpisodeDownload, PlaySession, SeasonView } from './generated';

const useEngine = <T>(select: (snapshot: EngineSnapshot) => T): T =>
    useSyncExternalStore(subscribe, () => select(getSnapshot()));

const useEngineStatus = () => useEngine((s) => s.status);
const useEngineUrl = () => useEngine((s) => s.baseUrl);
const useDisk = () => useEngine((s) => s.state?.disk ?? null);
const useIncoming = () => useEngine((s) => s.state?.incoming ?? null);

const sortByAdded = (map: EngineState['downloads']): Download[] | null =>
    map === null ? null : Object.values(map).sort((a, b) => Date.parse(a.addedAt) - Date.parse(b.addedAt));

// Every record and unkept file, oldest first; null until the engine answered
// or when it keeps no records.
const useDownloadList = (): Download[] | null => {
    const map = useEngine((s) => s.state?.downloads ?? null);
    return useMemo(() => sortByAdded(map), [map]);
};

// Every episode's download (the engine's one reading of it), by
// episodeKey; null until the engine answered.
const useEpisodes = () => useEngine((s) => s.state?.episodes ?? null);
const episodeKey = (metaId: string, videoId: string) => `${metaId}|${videoId}`;
// One episode's download, null when it has none.
const useEpisodeState = (metaId: string | null, videoId: string | null): EpisodeDownload | null =>
    useEngine((s) => metaId === null || videoId === null ? null : s.state?.episodes?.[episodeKey(metaId, videoId)] ?? null);

// Smart play's sessions; one by id (null until the engine publishes it).
const usePlayback = () => useEngine((s) => s.state?.playback ?? null);
const useSeasonView = (id: string | null): SeasonView | null => useEngine((s) => id === null ? null : s.state?.seasons?.[id] ?? null);
const useJobs = () => useEngine((s) => s.state?.jobs ?? null);
const usePlaySession = (id: string | null): PlaySession | null => useEngine((s) => id === null ? null : s.state?.playback?.[id] ?? null);

// Outside React: the list as the store has it now.
const currentDownloads = (): Download[] | null => sortByAdded(getSnapshot().state?.downloads ?? null);

export { useEngine, useEngineStatus, useEngineUrl, useDisk, useIncoming, useDownloadList, useEpisodes, useEpisodeState, episodeKey, usePlayback, usePlaySession, useSeasonView, useJobs, currentDownloads };
