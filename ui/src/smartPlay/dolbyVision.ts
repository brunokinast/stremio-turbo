// Copyright (C) 2017-2026 Smart code 203358507

// Dolby Vision profile 5 has no HDR10 base layer: where the app plays it only
// with software decoding (capability softwareDolbyVision5, the Android app),
// smart play tests releases with an HDR10 base layer first. A release named DV
// with HDR / HDR10 / HDR10+ is profile 8 (the base layer is the HDR); DV alone
// is likely profile 5. Torrentio's label isn't enough: its "4k DV" tier holds
// "DV.HDR10P" files (profile 8, seen on the S25), so the title decides.

let avoidDv5 = false;

const likelyDolbyVision5 = (stream: { name?: string, description?: string, title?: string }): boolean => {
    const text = `${stream.name ?? ''} ${stream.title ?? ''} ${stream.description ?? ''}`.replace(/[._[\]()|+-]+/g, ' ');
    return /\b(DV|DoVi|Dolby ?Vision)\b/i.test(text) && !/\bHDR/i.test(text);
};

// Likely-profile-5 releases after the others (each group keeps its order),
// when the app plays them only in software and there is something else.
const dolbyVision5Last = <T extends { stream: { name?: string, description?: string } }>(sources: T[]): T[] => {
    if (!avoidDv5) return sources;
    const dv5 = sources.filter((source) => likelyDolbyVision5(source.stream));
    return dv5.length === 0 || dv5.length === sources.length ? sources : [...sources.filter((source) => !dv5.includes(source)), ...dv5];
};

const setAvoidDolbyVision5 = (avoid: boolean) => {
    avoidDv5 = avoid;
};

export { likelyDolbyVision5, dolbyVision5Last, setAvoidDolbyVision5 };
