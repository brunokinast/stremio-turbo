// Copyright (C) 2017-2026 Smart code 203358507

// Records saved before the client said which show they are (found by file
// name only): the show is searched in the user's Cinemeta add-on once, and
// its id, name and poster written onto them, so the screen shows posters and
// the search never repeats. (A named record's name, poster and runtime come
// from the engine's saved show.)

import { useEffect } from 'react';
import { useProfile } from 'stremio/common';
import { setDownloadMeta } from 'stremio/engine';
import type { DownloadMeta } from 'stremio/smartPlay/downloads';
import type { Group, Item } from './groups';

const CINEMETA = 'com.linvo.cinemeta';
// Show names searched this session (found or not).
const searched = new Set<string>();

type Meta = { id: string, type: string, name: string, poster?: string };

const getJson = async <T, >(url: string): Promise<T | null> => {
    try {
        const response = await fetch(url);
        return response.ok ? await response.json() as T : null;
    } catch (_e) {
        return null;
    }
};

const search = async (base: string, type: string, name: string): Promise<Meta | null> => {
    const body = await getJson<{ metas?: Meta[] }>(`${base}/catalog/${type}/top/search=${encodeURIComponent(name)}.json`);
    const metas = body?.metas ?? [];
    return metas.find((meta) => meta.name.toLowerCase() === name.toLowerCase()) ?? metas[0] ?? null;
};

const typeOf = (group: Group) => group.items.some((item) => item.episodeLabel !== null) ? 'series' : 'movie';

// Writes details onto a group's kept records (the server stores them).
const writeMeta = (baseUrl: string, items: Item[], details: (item: Item) => DownloadMeta) => {
    items.filter((item) => item.record.kind === 'kept').forEach((item) => {
        // Naming a record is a nicety: a failure leaves it as it was.
        setDownloadMeta(item.record.infoHash, item.record.fileIdx, { ...item.record.meta, ...details(item) }, baseUrl).catch(() => undefined);
    });
};

const useShowInfo = (groups: Group[], baseUrl: string | null): void => {
    const profile = useProfile() as { addons: { transportUrl: string, manifest: { id: string } }[] };
    const cinemeta = profile.addons.find((addon) => addon.manifest.id === CINEMETA)?.transportUrl.replace(/\/manifest\.json$/, '') ?? null;

    useEffect(() => {
        if (baseUrl === null || cinemeta === null) {
            return;
        }
        groups.filter((group) => !group.unknown && group.name.length > 0).forEach((group) => {
            const type = typeOf(group);
            if (group.poster === null && !searched.has(group.name.toLowerCase())) {
                searched.add(group.name.toLowerCase());
                search(cinemeta, type, group.name).then((meta) => {
                    if (meta !== null) {
                        writeMeta(baseUrl, group.items, (item) => ({
                            metaId: item.record.meta?.metaId ?? meta.id,
                            type: item.record.meta?.type ?? meta.type,
                            name: meta.name,
                            poster: meta.poster,
                            season: item.record.meta?.season ?? (item.season || undefined),
                            episode: item.record.meta?.episode ?? (item.episode || undefined),
                        }));
                    }
                });
            }
        });
    }, [groups, baseUrl, cinemeta]);
};

export default useShowInfo;
