// Copyright (C) 2017-2026 Smart code 203358507

// Turbo: the player's casting, in one place so upstream's Player.js keeps a
// few touch points. The engine plays the video on a TV (stremio/cast); the
// app's own second screen (Smart View, HDMI) shows mpv's picture. While the
// video plays elsewhere the controller shows it, and leaving the player parks
// it (stremio/cast parking.ts): the cast goes on, the mini bar shows it, and
// it opens again here. A parked player takes no input and never moves the
// user (castEnd.ts).

import { useCallback, useEffect, useRef } from 'react';
import { useLocation, useNavigate } from 'react-router';
import type { TFunction } from 'i18next';
import { castView, followCast, moveParked, screenView, setParked, usePlayerCast } from 'stremio/cast';
import type { CastView } from 'stremio/cast/CastController';
import { useExternalDisplay, useFullscreenPlayer, useScreenSubtitles } from 'stremio/phonePlayer';
import { toPath } from 'stremio-router';

type Video = Parameters<typeof usePlayerCast>[0]['video'] & {
    state: { paused: boolean | null, time: number | null, duration: number | null },
};

type Options = {
    // the engine's API on loopback, and the stream a TV can play (null: none)
    engineUrl: string | null,
    castUrl: string | null,
    title: string,
    poster: string | null,
    video: Video,
    routeFocused: boolean,
    bingeWatching: boolean,
    // the next video (null: none; EPG has none) and core's actions for it
    nextVideo: { deepLinks: { player?: string | null } } | null,
    ended: () => void,
    goNext: () => void,
    shell: { send: (method: string, ...args: (string | number | object)[]) => void },
    closeCastMenu: () => void,
    t: TFunction,
};

// The player's own handlers, set by the player after they exist.
type Local = { onEnded: () => void, onPlayRequested: () => void, onPauseRequested: () => void };

const usePlayerTurbo = ({ engineUrl, castUrl, title, poster, video, routeFocused, bingeWatching, nextVideo, ended, goNext, shell, closeCastMenu, t }: Options) => {
    const navigate = useNavigate();
    const local = useRef<Local>({ onEnded: () => undefined, onPlayRequested: () => undefined, onPauseRequested: () => undefined });
    const parked = !routeFocused;
    const { screen: externalDisplay, release: releaseExternalDisplay } = useExternalDisplay(parked);

    // The cast's end (castEnd.ts): shown, the player's own end, the next
    // video following on the TV with binge watching; parked, the next video
    // plays on the TV and the player moves to it, still parked.
    const now = useRef({ nextVideo, castUrl, ended, goNext });
    now.current = { nextVideo, castUrl, ended, goNext };
    const onTVEnded = useCallback((deviceId: string, follow: boolean) => {
        const { nextVideo, castUrl } = now.current;
        if (follow && nextVideo !== null && castUrl) followCast(deviceId, castUrl);
        local.current.onEnded();
    }, []);
    const onNextOnTV = useCallback((deviceId: string) => {
        const { nextVideo, castUrl, ended, goNext } = now.current;
        ended();
        const next = nextVideo?.deepLinks.player;
        if (typeof next !== 'string' || !castUrl) return;
        goNext();
        followCast(deviceId, castUrl);
        moveParked(toPath(next));
    }, []);
    const tvCast = usePlayerCast({
        baseUrl: engineUrl, source: castUrl, title, video, parked, bingeWatching,
        nextPlayer: typeof nextVideo?.deepLinks.player === 'string', onTVEnded, onNextOnTV,
    });

    const controllerView: CastView | null = tvCast.session !== null ? castView(tvCast.session, t)
        : externalDisplay !== null ? screenView(externalDisplay, video.state.paused, video.state.time, video.state.duration, t)
            : null;

    // The controller's and the mini bar's buttons.
    const onPlayPause = tvCast.session !== null ? tvCast.playPause
        : () => (video.state.paused ? local.current.onPlayRequested() : local.current.onPauseRequested());
    const location = useLocation();
    const href = `#${location.pathname}${location.search}`;
    // "Play on this phone" for a second screen opens the player here first.
    const onStop = tvCast.session !== null ? tvCast.stop : () => {
        if (parked) navigate(href.slice(1));
        releaseExternalDisplay();
    };
    const actions = useRef({ onPlayPause, onStop });
    actions.current = { onPlayPause, onStop };
    const parkable = tvCast.casting || externalDisplay !== null;
    useEffect(() => {
        setParked(parkable && controllerView !== null ? {
            href, title, poster, view: controllerView,
            onPlayPause: () => actions.current.onPlayPause(),
            onStop: () => actions.current.onStop(),
        } : null);
    });
    useEffect(() => () => setParked(null), []);

    // Fullscreen (landscape on a phone) only while this phone shows the
    // picture; the controller is a portrait remote.
    const fullscreenPlayer = useFullscreenPlayer(tvCast.session === null && externalDisplay === null);
    // On a second screen mpv takes the add-on subtitle too, for the TV (add-on
    // tracks only: mpv has the embedded ones already).
    const extraSelected = (video.state as { selectedExtraSubtitlesTrackId: string | null }).selectedExtraSubtitlesTrackId;
    useScreenSubtitles(externalDisplay?.name ?? null, engineUrl, extraSelected ? tvCast.subtitles.subtitlesSrc : null, tvCast.subtitles.subtitlesDelay);

    // The cast sheet's choices.
    const onCastPlayOn = useCallback((deviceId: string) => {
        tvCast.playOn(deviceId);
        closeCastMenu();
    }, [tvCast.playOn, closeCastMenu]);
    const onCastThisPhone = useCallback(() => {
        tvCast.stopAny();
        closeCastMenu();
    }, [tvCast.stopAny, closeCastMenu]);
    const onMirrorScreen = useCallback(() => {
        shell.send('open-cast-picker');
        closeCastMenu();
    }, [shell, closeCastMenu]);

    return {
        tvCast, externalDisplay, controllerView, fullscreenPlayer, onPlayPause, onStop, onCastPlayOn, onCastThisPhone, onMirrorScreen, local,
    };
};

export default usePlayerTurbo;
