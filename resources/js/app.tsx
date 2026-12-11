import { createInertiaApp } from '@inertiajs/react';

import { ensurePoliteRegion } from './lib/announce';

ensurePoliteRegion();

void createInertiaApp({
    serverHead: true,
    progress: {
        color: '#2563eb',
    },
});
