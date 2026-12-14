// Copyright (C) 2017-2026 Smart code 203358507

// Smart play: pick a quality, play its healthiest source (fork feature). The
// rest of the UI imports from here or from a folder's index (autoplay,
// downloads, offline, notices, settings), never a file inside (eslint enforces it).

import QualityRows from './QualityRows';
import useSmartPlay from './useSmartPlay';
import useStartBuffer, { START_BUFFER_MS } from './startBuffer';
import usePlayerSmartPlay from './usePlayerSmartPlay';
import parseRelease, { parseQuality, resolutionRank } from './parseRelease';
import type { Quality } from './parseRelease';

const START_BUFFER_SECONDS = START_BUFFER_MS / 1000;

export * from './format';
export { useVideoDownload, SeasonDownload, downloadShort } from './downloads';
export type { VideoDownloadControl } from './downloads';
export { useOnline } from './offline';
export { requestAutoplay, hasRememberedQuality, offersRememberedQuality, useStarting } from './autoplay';
export { SmartPlayServices } from './notices';
export { useAheadToggle } from './settings';
export type { Quality };
export { usePlayerSmartPlay, QualityRows, useSmartPlay, useStartBuffer, START_BUFFER_SECONDS, parseRelease, parseQuality, resolutionRank };
export { default as useEngineErrorToast } from './engineError';
