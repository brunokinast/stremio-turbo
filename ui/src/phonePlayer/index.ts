// Copyright (C) 2017-2026 Smart code 203358507

// The player on a phone: always fullscreen and landscape, touch controls, the
// camera area, and the safe area (plan 22 step 4, docs/roadmap/android.md).

import CenterControls from './CenterControls';
import ExternalDisplayCard from './ExternalDisplayCard';
import { useCameraAreaToggle } from './cameraArea';
import useExternalDisplay from './useExternalDisplay';
import useFullscreenPlayer from './useFullscreenPlayer';
import useScreenSubtitles from './useScreenSubtitles';
import usePinch from './usePinch';
import useSoftwareDecodingNotice from './useSoftwareDecodingNotice';
import useTouchTaps from './useTouchTaps';
import useVideoRect from './useVideoRect';

export { CenterControls, ExternalDisplayCard, useCameraAreaToggle, useExternalDisplay, useFullscreenPlayer, useScreenSubtitles, usePinch, useSoftwareDecodingNotice, useTouchTaps, useVideoRect };
