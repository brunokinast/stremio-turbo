// Copyright (C) 2017-2026 Smart code 203358507

// Whether smart play is starting a video: Resume asked for it and the streams
// list hasn't picked it up yet, or its sources are racing. Details' Resume
// button shows it instead of looking idle.

import { useSmartPlayState } from './session';

const useStarting = (metaId: string | null, videoId: string | null): boolean => {
    const { autoplay, racing } = useSmartPlayState();
    const is = (request: { metaId: string, videoId: string } | null) => request !== null && request.metaId === metaId && request.videoId === videoId;
    return metaId !== null && videoId !== null && (is(autoplay) || is(racing));
};

export default useStarting;
