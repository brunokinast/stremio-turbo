// Copyright (C) 2017-2026 Smart code 203358507

// Whether the device is online, from navigator.onLine and its events (the
// Android app keeps the WebView's value in step with the system; WebView2
// and browsers do it themselves).

import { useEffect, useState } from 'react';

const useOnline = (): boolean => {
    const [online, setOnline] = useState(() => typeof navigator === 'undefined' || navigator.onLine !== false);
    useEffect(() => {
        const update = () => setOnline(navigator.onLine !== false);
        window.addEventListener('online', update);
        window.addEventListener('offline', update);
        update();
        return () => {
            window.removeEventListener('online', update);
            window.removeEventListener('offline', update);
        };
    }, []);
    return online;
};

export default useOnline;
