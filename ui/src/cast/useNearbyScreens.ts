// Copyright (C) 2017-2026 Smart code 203358507

// Screens that only take mirroring, found by the app over Wi-Fi Direct
// (docs/roadmap/casting.md, method 5): searched while the cast sheet is open.

import { useEffect, useState } from 'react';
import { usePlatform } from 'stremio/common';

type NearbyScreen = { name: string, address: string };
type Nearby = { screens: NearbyScreen[], searching: boolean, denied: boolean };

const useNearbyScreens = (): Nearby => {
    const { shell } = usePlatform();
    const supported = shell.active && shell.capabilities.nearbyScreens;
    const [nearby, setNearby] = useState<Nearby>({ screens: [], searching: supported, denied: false });

    useEffect(() => {
        if (!supported) return;
        const onScreens = (arg: Partial<Nearby>) => {
            setNearby({ screens: Array.isArray(arg.screens) ? arg.screens : [], searching: !!arg.searching, denied: !!arg.denied });
        };
        shell.on('nearby-screens', onScreens);
        shell.send('find-nearby-screens');
        return () => shell.off('nearby-screens', onScreens);
    }, [shell, supported]);

    return nearby;
};

export default useNearbyScreens;
export type { NearbyScreen };
