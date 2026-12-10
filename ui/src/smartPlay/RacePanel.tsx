// Copyright (C) 2017-2026 Smart code 203358507

// A race in progress, as Play and Download show it: the quality steps
// passed, the sources being tested with their speed against what playback
// needs, the leader, and its buttons. A download is the same race with
// another outcome (the engine's play/download.go), so it looks the same.

import React, { useEffect, useRef } from 'react';
import { useTranslation } from 'react-i18next';
import classNames from 'classnames';
import Button from 'stremio/components/Button';
import type { CandidateView as Candidate, RaceView } from 'stremio/engine';
import styles from './QualityRows.less';
import { gb, times, UNKNOWN } from './format';

// A race row's speed bar is full at this many times the speed playback needs.
const RACE_BAR_FULL = 3;

type Props = {
    race: RaceView,
    // The quality's label.
    label: string,
    outcome: 'play' | 'download',
    renderSeeders: (seeders: number | null) => React.ReactNode,
    onLeader: () => void,
    onCancel: () => void,
};

const RacePanel = ({ race, label, outcome, renderSeeders, onLeader, onCancel }: Props) => {
    const { t } = useTranslation();
    // A race started from elsewhere (Resume, at the page's top on a phone)
    // brings its panel into view.
    const ref = useRef<HTMLDivElement>(null);
    useEffect(() => {
        ref.current?.scrollIntoView({ behavior: 'smooth', block: 'nearest' });
    }, []);

    const timesX = (ratio: number | null) => ratio === null ? UNKNOWN : `${times(ratio)}×`;

    // One candidate of the step being tested: how many times the speed it
    // needs it downloads (or what it's waiting for), short for the row and in
    // full for its tooltip.
    const candidateStatus = (candidate: Candidate) => {
        if (candidate.need === 0) {
            return { short: t('SMART_PLAY_DOWNLOAD_ON_DISK'), full: t('SMART_PLAY_DOWNLOAD_ON_DISK') };
        }
        if (candidate.ratio === null) {
            return { short: t('SMART_PLAY_DOWNLOADS_CONNECTING'), full: t('SMART_PLAY_DOWNLOADS_CONNECTING') };
        }
        const full = candidate.live ? t('SMART_PLAY_CANDIDATE_HEALTH', { ratio: timesX(candidate.ratio) }) : t('SMART_PLAY_CANDIDATE_REMEMBERED', { ratio: timesX(candidate.ratio) });
        // A remembered rate says so: it isn't this race's measurement.
        return { short: candidate.live ? timesX(candidate.ratio) : full, full };
    };

    // The candidate's speed against what playback needs, as a bar: full at
    // RACE_BAR_FULL times, with a tick at the health margin.
    const renderRaceBar = (candidate: Candidate) => {
        const ratio = candidate.need === 0 ? RACE_BAR_FULL : candidate.ratio;
        const fill = ratio === null ? 0 : Math.min(1, ratio / RACE_BAR_FULL);
        const healthy = candidate.healthy || candidate.need === 0;
        return (
            <span className={styles['race-bar']}>
                <span className={classNames(styles['race-fill'], { [styles['healthy']]: healthy, [styles['remembered']]: !candidate.live })} style={{ width: `${(fill * 100).toFixed(1)}%` }} />
                <span className={styles['race-tick']} style={{ left: `${(race.margin / RACE_BAR_FULL * 100).toFixed(1)}%` }} title={t('SMART_PLAY_RACE_MARGIN', { ratio: `${times(race.margin)}×` })} />
            </span>
        );
    };

    const passed = race.steps.filter(({ result }) => result === 'too-slow');
    const current = race.steps.filter(({ result }) => result !== 'too-slow');
    return (
        <div ref={ref} className={styles['racing']} role={'status'}>
            <div className={styles['racing-label']}>{t(outcome === 'download' ? 'SMART_PLAY_DOWNLOAD_CHOOSING' : 'SMART_PLAY_FINDING', { quality: label })}</div>
            <div className={styles['racing-line']} />
            <div className={styles['steps']}>
                {
                    passed.length > 0 ?
                        <div className={styles['passed']}>
                            {passed.map(({ label: step, best }) => `${step} · ${t('SMART_PLAY_STEP_TOO_SLOW', { ratio: timesX(best) })}`).join('  →  ')}
                        </div>
                        :
                        null
                }
                {
                    current.map(({ key, label: step, result, best }, index) => (
                        <div key={key + index} className={classNames(styles['step'], styles[result])}>
                            <div className={styles['step-head']}>
                                <span className={styles['step-label']}>{step}</span>
                                <span className={styles['step-result']}>
                                    {result === 'testing' ? t('SMART_PLAY_STEP_TESTING') : t('SMART_PLAY_STEP_HEALTHY', { ratio: timesX(best) })}
                                </span>
                            </div>
                            {
                                result === 'testing' ?
                                    <div className={styles['racers']}>
                                        {
                                            race.candidates.map((candidate) => {
                                                const status = candidateStatus(candidate);
                                                return (
                                                    <div key={candidate.id} className={classNames(styles['racer'], { [styles['leader']]: race.leader === candidate.id })} title={status.full}>
                                                        <span className={styles['racer-size']}>{candidate.size !== null ? `${gb(candidate.size)} GB` : UNKNOWN}</span>
                                                        <span className={styles['racer-seeders']}>{candidate.need === 0 ? null : renderSeeders(candidate.seeders)}</span>
                                                        {renderRaceBar(candidate)}
                                                        <span className={classNames(styles['racer-status'], { [styles['pending']]: candidate.ratio === null && candidate.need !== 0 })}>{status.short}</span>
                                                    </div>
                                                );
                                            })
                                        }
                                    </div>
                                    :
                                    null
                            }
                        </div>
                    ))
                }
            </div>
            <div className={styles['racing-buttons']}>
                {
                    race.leader !== undefined ?
                        <Button className={styles['racing-lead']} onClick={onLeader}>{t(outcome === 'download' ? 'SMART_PLAY_DOWNLOAD_LEADER' : 'SMART_PLAY_PLAY_LEADER')}</Button>
                        :
                        null
                }
                <Button className={styles['racing-cancel']} onClick={onCancel}>{t('SMART_PLAY_CANCEL')}</Button>
            </div>
        </div>
    );
};

export default RacePanel;
