import '../css/app.css';
import { createInertiaApp, socketId } from '@inertiajs/react';

import { AppShell } from '@/layouts/AppShell';
import { getEchoSocketId } from '@/lib/echo';

socketId.resolveUsing(() => getEchoSocketId());

void createInertiaApp({
    serverHead: true,
    layout: (name) => {
        if (name === 'Welcome' || name === 'Error' || name.startsWith('Auth/')) {
            return undefined;
        }

        return AppShell;
    },
    progress: {
        color: '#f43f5e',
        delay: 100,
        includeCSS: true,
        showSpinner: false,
    },
});
