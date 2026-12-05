// Copyright (C) 2017-2026 Smart code 203358507

// Numbers as smart play shows them. Unknown is always "–".

const UNKNOWN = '–';

// Gigabytes with one decimal (the unit is in the sentence around it).
const gb = (bytes: number | null | undefined) => bytes === null || bytes === undefined ? UNKNOWN : (bytes / 1e9).toFixed(1);

// A size with its unit: GB from 1 GB, MB below.
const size = (bytes: number) => bytes >= 1e9 ? `${(bytes / 1e9).toFixed(1)} GB` : `${Math.max(0, Math.round(bytes / 1e6))} MB`;

// A health ratio (rate ÷ needed rate), without the "×".
const times = (ratio: number | null) => ratio === null ? UNKNOWN : ratio === Infinity ? '∞' : ratio.toFixed(1);

// Episode numbers in runs, e.g. [3, 4, 5, 8] -> "E3–E5, E8".
const episodeRuns = (episodes: number[]): string => {
    const sorted = [...episodes].sort((a, b) => a - b);
    const runs: string[] = [];
    for (let i = 0; i < sorted.length;) {
        let j = i;
        while (j + 1 < sorted.length && sorted[j + 1] === sorted[j] + 1) {
            j++;
        }
        runs.push(i === j ? `E${sorted[i]}` : `E${sorted[i]}–E${sorted[j]}`);
        i = j + 1;
    }
    return runs.join(', ');
};

// Episodes taken below a row's quality, grouped by the quality taken.
const stepDowns = (episodes: { label: string, stepped: boolean, episode: number }[]) => {
    const byLabel = new Map<string, number[]>();
    episodes.filter((ep) => ep.stepped).forEach((ep) => {
        byLabel.set(ep.label, [...(byLabel.get(ep.label) ?? []), ep.episode]);
    });
    return Array.from(byLabel, ([label, numbers]) => ({ label, episodes: episodeRuns(numbers) }));
};

// A show's runtime in seconds from Cinemeta-style text ("60 min", "1h 2min",
// "45"), or null.
const parseRuntime = (runtime: string | null | undefined): number | null => {
    if (typeof runtime !== 'string') {
        return null;
    }
    const hours = /(\d+)\s*h/i.exec(runtime);
    const minutes = /(\d+)\s*m/i.exec(runtime);
    if (hours === null && minutes === null) {
        const plain = /^\s*(\d+)\s*$/.exec(runtime);
        return plain !== null ? Number(plain[1]) * 60 : null;
    }
    const seconds = (hours !== null ? Number(hours[1]) * 3600 : 0) + (minutes !== null ? Number(minutes[1]) * 60 : 0);
    return seconds > 0 ? seconds : null;
};

export { gb, size, times, episodeRuns, stepDowns, parseRuntime, UNKNOWN };
