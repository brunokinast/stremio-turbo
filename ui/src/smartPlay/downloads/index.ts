// Copyright (C) 2017-2026 Smart code 203358507

// Smart play's downloads, as the rest of the UI uses them: the engine's records
// (downloads.ts), each episode's download (useVideoDownload, from the engine's
// episodes), the season's download button, the toasts for download jobs, and
// watching a record.

import useVideoDownload from './useVideoDownload';
import SeasonDownload from './SeasonDownload';
import ManualDownloadToasts from './ManualDownloadToasts';
import type { VideoDownloadControl } from './useVideoDownload';

export * from './downloads';
export { downloadShort, downloadLong, isMoving as isEpisodeMoving } from './downloadText';
export { canWatch, watchPath, useWatchDownload } from './watchDownload';
export type { VideoDownloadControl };
export { useVideoDownload, SeasonDownload, ManualDownloadToasts };
