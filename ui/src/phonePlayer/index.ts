// Copyright (C) 2017-2026 Smart code 203358507

// The player on a phone: always fullscreen and landscape, touch controls, the
// camera area, and the safe area (plan 22 step 4, docs/roadmap/android.md).

import CenterControls from './CenterControls';
import { useCameraAreaToggle } from './cameraArea';
import useFullscreenPlayer from './useFullscreenPlayer';
import usePinch from './usePinch';
import useSoftwareDecodingNotice from './useSoftwareDecodingNotice';
import useTouchTaps from './useTouchTaps';
import useVideoRect from './useVideoRect';

export { CenterControls, useCameraAreaToggle, useFullscreenPlayer, usePinch, useSoftwareDecodingNotice, useTouchTaps, useVideoRect };
