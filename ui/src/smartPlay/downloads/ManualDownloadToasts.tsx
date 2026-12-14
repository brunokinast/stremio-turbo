// Copyright (C) 2017-2026 Smart code 203358507

// Says how each download job ended (the engine's jobs): what was queued,
// any episode taken below the chosen quality, any that found no source.
// Informational only: downloads are managed on the Downloads screen.
// Mounted in App, so a job that outlives its chooser still reports.

import { useEffect, useRef } from 'react';
import { useTranslation } from 'react-i18next';
import useToast from 'stremio/common/Toast/useToast';
import { useJobs } from 'stremio/engine';
import { episodeRuns, gb } from '../format';

const ManualDownloadToasts = () => {
    const { t } = useTranslation();
    const toast = useToast();
    const jobs = useJobs();
    const ref = useRef({ t, toast });
    ref.current = { t, toast };
    // Jobs already said (or already ended when the app first saw them).
    const said = useRef<Set<string> | null>(null);

    useEffect(() => {
        if (jobs === null) {
            return;
        }
        const ended = Object.values(jobs).filter((job) => job.state === 'done');
        if (said.current === null) {
            said.current = new Set(ended.map((job) => job.id));
            return;
        }
        const done = said.current;
        ended.filter((job) => !done.has(job.id)).forEach((job) => {
            done.add(job.id);
            const { t: tr, toast: toaster } = ref.current;
            const queued = job.videos.filter((ep) => ep.state === 'queued');
            const failed = job.videos.filter((ep) => ep.state === 'failed');
            const stepped = queued.filter((ep) => ep.stepped);
            // A video with no season (a movie, an anime episode…): nothing
            // but the quality to name.
            const single = !job.season;
            if (queued.length === 0) {
                // A cancel needs no toast; the page and Downloads show a failure until dismissed.
                if (failed.every((ep) => ep.reason === 'cancelled')) {
                    return;
                }
                const reason = failed[0]?.reason ?? 'no_source';
                const none = single ? tr('SMART_PLAY_MANUAL_NONE_SINGLE') : tr('SMART_PLAY_MANUAL_NONE', { episodes: episodeRuns(failed.map((ep) => ep.episode)) });
                toaster.show({ type: 'error', title: none, message: tr(`SMART_PLAY_REASON_${reason}`), timeout: 10000 });
                return;
            }
            const notes = [
                queued.some((ep) => ep.blind) ? tr('SMART_PLAY_EPISODE_BLIND') : null,
                ...(single ? [] : stepped.map((ep) => tr('SMART_PLAY_MANUAL_STEPPED', { episode: `E${ep.episode}`, quality: ep.label }))),
                failed.length > 0 ? tr('SMART_PLAY_MANUAL_FAILED', { episodes: episodeRuns(failed.map((ep) => ep.episode)) }) : null,
                tr('SMART_PLAY_MANUAL_MANAGE'),
            ].filter((part) => part !== null);
            toaster.show({
                type: stepped.length > 0 || failed.length > 0 ? 'alert' : 'success',
                title: single ?
                    tr('SMART_PLAY_MANUAL_QUEUED_SINGLE', { quality: job.quality, size: gb(job.bytes) })
                    :
                    tr('SMART_PLAY_MANUAL_QUEUED', {
                        episodes: episodeRuns(queued.map((ep) => ep.episode)),
                        season: job.season,
                        quality: job.quality,
                        size: gb(job.bytes),
                    }),
                message: notes.join(' · '),
                timeout: 10000,
            });
        });
    }, [jobs]);

    return null;
};

export default ManualDownloadToasts;
