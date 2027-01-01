import Echo from 'laravel-echo';
import Pusher from 'pusher-js';
import type { ChannelAuthorizationCallback, ChannelAuthorizationData } from 'pusher-js/types/src/core/auth/options';

declare global {
    interface Window {
        Pusher?: typeof Pusher;
    }
}

let echoInstance: Echo<'reverb'> | null = null;
let initialized = false;

export function readXsrfToken(): string | null {
    if (typeof document === 'undefined') {
        return null;
    }

    const prefix = 'XSRF-TOKEN=';
    for (const part of document.cookie.split(';')) {
        const trimmed = part.trim();
        if (trimmed.startsWith(prefix)) {
            return decodeURIComponent(trimmed.slice(prefix.length));
        }
    }

    return null;
}

export function getEcho(): Echo<'reverb'> | null {
    if (typeof window === 'undefined') {
        return null;
    }

    if (initialized) {
        return echoInstance;
    }

    initialized = true;

    const appKey = import.meta.env.VITE_REVERB_APP_KEY;
    if (!appKey) {
        echoInstance = null;
        return null;
    }

    const scheme = (import.meta.env.VITE_REVERB_SCHEME || 'http').toLowerCase();
    const forceTLS = scheme === 'https';
    const wsHost = import.meta.env.VITE_REVERB_HOST || window.location.hostname;
    const rawPort = import.meta.env.VITE_REVERB_PORT;
    const port = rawPort ? Number(rawPort) : forceTLS ? 443 : 8080;

    window.Pusher = Pusher;

    echoInstance = new Echo<'reverb'>({
        broadcaster: 'reverb',
        key: appKey,
        wsHost,
        wsPort: port,
        wssPort: port,
        forceTLS,
        enabledTransports: ['ws', 'wss'],
        namespace: false,
        authorizer: (channel: { name: string }) => ({
            authorize: (socketId: string, callback: ChannelAuthorizationCallback) => {
                const headers: Record<string, string> = {
                    'Content-Type': 'application/json',
                    Accept: 'application/json',
                };
                const xsrf = readXsrfToken();
                if (xsrf) {
                    headers['X-XSRF-TOKEN'] = xsrf;
                }

                void fetch('/broadcasting/auth', {
                    method: 'POST',
                    credentials: 'same-origin',
                    headers,
                    body: JSON.stringify({
                        socket_id: socketId,
                        channel_name: channel.name,
                    }),
                })
                    .then(async (response) => {
                        if (!response.ok) {
                            throw new Error(`Channel auth failed (${response.status})`);
                        }
                        const data = (await response.json()) as ChannelAuthorizationData;
                        callback(null, data);
                    })
                    .catch((err: unknown) => {
                        callback(err instanceof Error ? err : new Error('Channel auth failed'), null);
                    });
            },
        }),
    });

    return echoInstance;
}

export function getEchoSocketId(): string | undefined {
    return getEcho()?.socketId();
}

export function isEchoConnected(): boolean {
    const echo = getEcho();
    if (!echo) {
        return false;
    }

    const connector = echo.connector as { pusher?: { connection?: { state?: string } } } | undefined;
    return connector?.pusher?.connection?.state === 'connected';
}
