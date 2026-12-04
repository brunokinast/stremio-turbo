// Copyright (C) 2017-2026 Smart code 203358507

// Where the streaming server keeps copies of downloaded shows' pictures
// (Turbo Downloads' /turbo-addon/image): a picture that fails to load (offline)
// is tried there once before its placeholder.

let server: string | null = null;

// Set by RequiredAddons once the streaming server is known.
const setImageServer = (url: string | null) => {
    server = url === null ? null : url.replace(/\/+$/, '');
};

// The saved copy's address for a web picture, or null (no server yet, not a
// web address, or already a saved copy).
const savedImageUrl = (src: string | undefined): string | null => {
    if (server === null || typeof src !== 'string' || !/^https?:\/\//i.test(src) || src.startsWith(`${server}/`)) {
        return null;
    }
    return `${server}/turbo-addon/image?url=${encodeURIComponent(src)}`;
};

export { setImageServer, savedImageUrl };
