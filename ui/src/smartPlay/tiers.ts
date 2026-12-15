// Copyright (C) 2017-2026 Smart code 203358507

// The quality rows as the UI renders them: the engine's ranking
// (engine/internal/play/tiers.go, published in the page's session) with
// each source carrying core's own stream (the stream cards need all of it).

import { WeakSeeders } from 'stremio/engine';
import type { RankedSource as EngineSource } from 'stremio/engine';

// A source is weak with fewer live seeders: the engine's rule, generated.
const WEAK_SEEDERS = WeakSeeders;

// The add-on's seeder figure in a stream description, e.g. Torrentio's "👤 8".
const LISTED_SEEDERS = /👤\s*(\d+)/u;

type RankedSource = Omit<EngineSource, 'stream'> & { stream: Stream };

type RankedTier = {
    key: string,
    label: string,
    sources: RankedSource[],
    best: number | null,
    weak: boolean,
    // Watch progress (0–1) of the source last played from this tier, from core.
    progress: number | null,
    // Its best source that is all on disk (the largest), or null.
    disk: RankedSource | null,
};

// Core builds each stream's player link for the video it was requested for;
// right after navigating to another episode the list can still hold the
// previous episode's streams.
const isForVideo = (stream: Stream, videoId: string) => typeof stream.deepLinks?.player === 'string' && stream.deepLinks.player.endsWith(`/${encodeURIComponent(videoId)}`);

// Whether any loaded stream carries the quality key (a label, lowercased).
const offersQuality = (streams: MetaDetails['streams'], videoId: string, key: string): boolean => streams.some((resource) => resource.content.type === 'Ready' &&
    resource.content.content.some((stream) => typeof stream.infoHash === 'string' && isForVideo(stream, videoId) && (stream.name ?? '').split('\n')[1]?.trim().toLowerCase() === key));

export type { RankedSource, RankedTier };
export { offersQuality, LISTED_SEEDERS, WEAK_SEEDERS };
