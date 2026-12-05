// Copyright (C) 2017-2026 Smart code 203358507

// Smart play's app-wide services, mounted once (App.js): the port and disk
// notices, the download jobs' toasts, and the required add-ons.

import React from 'react';
import PortCheck from './PortCheck';
import DiskCheck from './DiskCheck';
import RequiredAddons from './RequiredAddons';
import { ManualDownloadToasts } from '../downloads';

const SmartPlayServices = () => (
    <React.Fragment>
        <PortCheck />
        <DiskCheck />
        <ManualDownloadToasts />
        <RequiredAddons />
    </React.Fragment>
);

export default SmartPlayServices;
