// Copyright (C) 2017-2026 Smart code 203358507

// Smart play's downloads, as the rest of the UI uses them: the engine's records
// (downloads.ts), each episode's file, the streams page's and season's
// download buttons, the toasts for download jobs, and watching a record.

import useEpisodeDownloads from './episodeDownloads';
import useEpisodeDownload from './useEpisodeDownload';
import SeasonDownload from './SeasonDownload';
import ManualDownloadToasts from './ManualDownloadToasts';
import type { Download as EpisodeDownload } from './episodeDownloads';
import type { EpisodeDownloadState } from './useEpisodeDownload';

export * from './downloads';
export { canWatch, watchPath, useWatchDownload } from './watchDownload';
export type { EpisodeDownload, EpisodeDownloadState };
export { useEpisodeDownloads, useEpisodeDownload, SeasonDownload, ManualDownloadToasts };
