import '../css/app.css';
import { createInertiaApp, socketId } from '@inertiajs/react';

import { getEchoSocketId } from '@/lib/echo';

socketId.resolveUsing(() => getEchoSocketId());

void createInertiaApp({
    serverHead: true,
    progress: {
        color: '#F53003',
    },
});
