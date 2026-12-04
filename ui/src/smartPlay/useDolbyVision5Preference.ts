// Copyright (C) 2017-2026 Smart code 203358507

// Smart play's entry points (useSmartPlay, usePlayerSmartPlay) keep the
// Dolby Vision 5 preference (dolbyVision.ts) in step with the app's capability.

import { usePlatform } from 'stremio/common/Platform';
import { setAvoidDolbyVision5 } from './dolbyVision';

const useDolbyVision5Preference = () => {
    const { shell } = usePlatform();
    setAvoidDolbyVision5(shell.capabilities.softwareDolbyVision5);
};

export default useDolbyVision5Preference;
