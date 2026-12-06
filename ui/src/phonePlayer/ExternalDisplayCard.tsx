// Copyright (C) 2017-2026 Smart code 203358507

// Where the picture was, while it plays on a second screen (useExternalDisplay).

import React from 'react';
import classNames from 'classnames';
import { useTranslation } from 'react-i18next';
import styles from './ExternalDisplayCard.less';

type Props = { className?: string, name: string };

const ExternalDisplayCard = ({ className, name }: Props) => {
    const { t } = useTranslation();
    return (
        <div className={classNames(className, styles['external-display'])}>
            <div className={styles['title']}>{t('CAST_PLAYING_ON', { name })}</div>
            <div className={styles['hint']}>{t('CAST_PHONE_IS_REMOTE')}</div>
        </div>
    );
};

export default ExternalDisplayCard;
