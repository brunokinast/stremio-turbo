// Copyright (C) 2017-2026 Smart code 203358507

// Smart play's downloads, as the rest of the UI uses them: the engine's records
// (downloads.ts), each episode's download (useEpisode, from the engine's
// episodes), the season's download button, the toasts for download jobs, and
// watching a record.

import useEpisode from './useEpisode';
import SeasonDownload from './SeasonDownload';
import ManualDownloadToasts from './ManualDownloadToasts';
import type { Episode } from './useEpisode';

export * from './downloads';
export { episodeShort, episodeLong, isMoving as isEpisodeMoving } from './episodeText';
export { canWatch, watchPath, useWatchDownload } from './watchDownload';
export type { Episode };
export { useEpisode, SeasonDownload, ManualDownloadToasts };
