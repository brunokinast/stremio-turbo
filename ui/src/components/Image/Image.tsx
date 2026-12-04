// Copyright (C) 2017-2023 Smart code 203358507

import React, { useCallback, useMemo, useState } from 'react';
import { savedImageUrl } from 'stremio/smartPlay/savedImages';

type Props = React.ImgHTMLAttributes<HTMLImageElement> & {
    className?: string,
    src?: string,
    alt?: string,
    fallbackSrc?: string,
    renderFallback?: () => React.ReactNode,
    onError?: (event: React.SyntheticEvent<HTMLImageElement>) => void,
};

const ImageContent = ({ className, src, alt, fallbackSrc, renderFallback, ...props }: Props) => {
    const [broken, setBroken] = useState(false);
    // Turbo: a picture that fails (offline) is tried once from the streaming
    // server's saved copies before the fallback.
    const saved = useMemo(() => savedImageUrl(src), [src]);
    const [useSaved, setUseSaved] = useState(false);
    const onError = useCallback((event: React.SyntheticEvent<HTMLImageElement>) => {
        if (!useSaved && saved !== null) {
            setUseSaved(true);
            return;
        }
        if (typeof props.onError === 'function') {
            props.onError(event);
        }

        setBroken(true);
    }, [props.onError, useSaved, saved]);

    return (broken || typeof src !== 'string' || src.length === 0) && (typeof renderFallback === 'function' || typeof fallbackSrc === 'string') ?
        typeof renderFallback === 'function' ?
            renderFallback()
            :
            <img {...props} className={className} src={fallbackSrc} alt={alt} loading='lazy'/>
        :
        <img {...props} className={className} src={useSaved && saved !== null ? saved : src} alt={alt} loading='lazy' onError={onError} />;
};

const Image = (props: Props) => <ImageContent key={props.src} {...props} />;

export default Image;
