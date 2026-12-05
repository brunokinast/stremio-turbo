// Copyright (C) 2017-2026 Smart code 203358507

// Starting a video from outside the streams list (Resume, Continue Watching,
// the next episode): the request, and whether it is starting. Light on
// purpose: components import it without the streams list's UI.

import useStarting from './useStarting';

export { requestAutoplay, hasRememberedQuality, offersRememberedQuality } from './requests';
export { useStarting };
