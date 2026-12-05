// Copyright (C) 2017-2026 Smart code 203358507

// Resume, Continue Watching and the next episode hand a start to the streams
// list: it autoplays the show's remembered quality.

import { getQuality } from '../settings/qualityMemory';
import { offersQuality } from '../tiers';
import { setState } from './session';

// Asks the streams list of a video to autoplay its remembered quality.
const requestAutoplay = (metaId: string, videoId: string): boolean => {
    if (getQuality(metaId) === null) {
        return false;
    }
    setState({ autoplay: { metaId, videoId } });
    return true;
};

const hasRememberedQuality = (metaId: string) => getQuality(metaId) !== null;

const offersRememberedQuality = (metaId: string, videoId: string, streams: MetaDetails['streams']) => {
    const quality = getQuality(metaId);
    return quality !== null && offersQuality(streams, videoId, quality);
};

export { requestAutoplay, hasRememberedQuality, offersRememberedQuality };
