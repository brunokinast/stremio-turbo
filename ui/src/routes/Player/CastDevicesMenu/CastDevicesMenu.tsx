// Copyright (C) 2017-2026 Smart code 203358507

import React, { forwardRef, memo, MouseEvent } from 'react';
import { useTranslation } from 'react-i18next';
import classNames from 'classnames';
import Option from '../OptionsMenu/Option';
import styles from './styles.less';

type CastDevice = {
    id: string,
    name: string,
};

type Props = {
    className: string,
    devices: CastDevice[],
    loading: boolean,
    onDeviceSelected: (deviceId: string) => void,
    // Turbo: the system's mirroring picker (open-cast-picker), when the app has one.
    onMirrorScreen?: () => void,
};

const CastDevicesMenu = memo(forwardRef<HTMLDivElement, Props>(({ className, devices, loading, onDeviceSelected, onMirrorScreen }, ref) => {
    const { t } = useTranslation();

    const onMouseDown = React.useCallback((event: MouseEvent) => {
        // @ts-expect-error: Property 'castDevicesMenuClosePrevented' does not exist on type 'MouseEvent'.
        event.nativeEvent.castDevicesMenuClosePrevented = true;
    }, []);

    return (
        <div ref={ref} className={classNames(className, styles['cast-devices-menu-container'])} onMouseDown={onMouseDown}>
            <div className={styles['title']}>{t('CAST_SHEET_TITLE')}</div>
            {
                devices.length > 0 ?
                    devices.map(({ id, name }) => (
                        <Option
                            key={id}
                            icon={'cast'}
                            label={t('PLAYER_PLAY_IN', { device: name })}
                            deviceId={id}
                            onClick={onDeviceSelected}
                        />
                    ))
                    :
                    <div className={styles['message']}>
                        {
                            loading ?
                                t('CAST_SEARCHING')
                                :
                                t('PLAYER_NO_CAST_DEVICES_FOUND')
                        }
                    </div>
            }
            {
                onMirrorScreen ?
                    <>
                        <div className={styles['divider']} />
                        <Option icon={'cast'} label={t('CAST_MIRROR_SCREEN')} onClick={onMirrorScreen} />
                    </>
                    :
                    null
            }
        </div>
    );
}));

export default CastDevicesMenu;
