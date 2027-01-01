import { Link, router, usePage } from '@inertiajs/react';
import { type ReactNode, useEffect } from 'react';

import { readXsrfToken } from '@/lib/echo';
import type { SharedProps } from '@/types/mpoko';

export const WORKER_HEARTBEAT_EVENT = 'mpoko:worker-heartbeat';

interface NavItem {
    label: string;
    href?: string;
}

const workerNav: NavItem[] = [
    { label: 'Dashboard', href: '/worker' },
    { label: 'Profile', href: '/worker/profile' },
    { label: 'Pokes', href: '/worker/pokes' },
    { label: 'Conversations', href: '/conversations' },
];

const enjoyerNav: NavItem[] = [
    { label: 'Scan', href: '/scan' },
    { label: 'Pokes', href: '/pokes' },
    { label: 'Conversations', href: '/conversations' },
];

interface AppShellProps {
    title?: string;
    wide?: boolean;
    children: ReactNode;
}

export function AppShell({ title, wide = false, children }: AppShellProps) {
    const page = usePage<SharedProps>();
    const user = page.props.auth.user;
    const flash = page.props.flash;
    const currentPath = page.url.split('?')[0];

    const isSexWorker = user?.role === 'sex_worker';
    const isAdmin = Boolean(user?.is_admin);
    const workerAvailability = page.props.worker_availability ?? null;
    const workerHeartbeatIntervalSeconds = page.props.worker_heartbeat_interval_seconds ?? 60;
    const homeHref = isSexWorker ? '/worker' : '/scan';
    const baseNav = isSexWorker ? workerNav : enjoyerNav;
    const navItems = isAdmin ? [...baseNav, { label: 'Admin', href: '/admin' }] : baseNav;
    const maxWidthClass = wide ? 'max-w-4xl' : 'max-w-md';

    useEffect(() => {
        if (
            !isSexWorker ||
            workerAvailability !== 'online' ||
            typeof window === 'undefined' ||
            !('geolocation' in navigator)
        ) {
            return;
        }

        const sendHeartbeat = async (lat: number, lng: number) => {
            try {
                const headers: Record<string, string> = {
                    'Content-Type': 'application/json',
                    Accept: 'application/json',
                };
                const xsrf = readXsrfToken();
                if (xsrf) {
                    headers['X-XSRF-TOKEN'] = xsrf;
                }

                const response = await fetch('/worker/heartbeat', {
                    method: 'POST',
                    credentials: 'same-origin',
                    headers,
                    body: JSON.stringify({ lat, lng }),
                });

                if (response.status === 409) {
                    router.reload();
                    return;
                }

                if (response.ok) {
                    const payload = (await response.json()) as { ok: boolean; last_seen_at?: string | null };
                    window.dispatchEvent(
                        new CustomEvent<{ last_seen_at: string | null }>(WORKER_HEARTBEAT_EVENT, {
                            detail: { last_seen_at: payload.last_seen_at ?? null },
                        }),
                    );
                }
            } catch {
                // Silent network retry on next heartbeat tick.
            }
        };

        const intervalMs = Math.max(15, workerHeartbeatIntervalSeconds) * 1000;
        const timer = window.setInterval(() => {
            navigator.geolocation.getCurrentPosition(
                (position) => {
                    void sendHeartbeat(position.coords.latitude, position.coords.longitude);
                },
                () => {
                    // Silent retry on next heartbeat tick if transient GPS error occurs.
                },
                { enableHighAccuracy: false, timeout: 10000, maximumAge: 30000 },
            );
        }, intervalMs);

        return () => {
            window.clearInterval(timer);
        };
    }, [isSexWorker, workerAvailability, workerHeartbeatIntervalSeconds]);

    return (
        <div className="min-h-screen bg-zinc-950 text-zinc-100">
            <div className={`mx-auto flex min-h-screen ${maxWidthClass} flex-col border-x border-zinc-900 bg-zinc-950`}>
                <header className="sticky top-0 z-30 border-b border-zinc-800/80 bg-zinc-950/95 px-4 py-3 backdrop-blur">
                    <div className="flex items-center justify-between gap-3">
                        <div className="min-w-0">
                            <Link
                                href={homeHref}
                                className="inline-flex items-center gap-2 text-base font-semibold tracking-tight text-white"
                            >
                                <span className="h-2 w-2 rounded-full bg-rose-500" />
                                <span>Mpoko</span>
                            </Link>
                            {title && <p className="truncate text-xs text-zinc-400">{title}</p>}
                        </div>

                        {user && (
                            <div className="flex items-center gap-2.5">
                                {isAdmin && (
                                    <Link
                                        href="/admin"
                                        className={`rounded-lg border px-2.5 py-1.5 text-xs font-medium transition ${
                                            currentPath === '/admin' || currentPath.startsWith('/admin/')
                                                ? 'border-rose-500/40 bg-rose-500/15 text-rose-200'
                                                : 'border-zinc-800 bg-zinc-900 text-zinc-200 hover:border-zinc-700 hover:bg-zinc-800'
                                        }`}
                                    >
                                        Admin
                                    </Link>
                                )}
                                <div className="text-right">
                                    <p className="max-w-32 truncate text-xs font-medium text-zinc-100">
                                        {user.display_name}
                                    </p>
                                    <p className="text-[11px] text-zinc-400">
                                        {isSexWorker ? 'Sex Worker' : 'Sex Enjoyer'}
                                    </p>
                                </div>
                                <Link
                                    href="/logout"
                                    method="post"
                                    as="button"
                                    className="rounded-lg border border-zinc-800 bg-zinc-900 px-2.5 py-1.5 text-xs font-medium text-zinc-200 transition hover:border-zinc-700 hover:bg-zinc-800"
                                >
                                    Sign Out
                                </Link>
                            </div>
                        )}
                    </div>
                </header>

                <main className="flex-1 space-y-4 px-4 py-5 pb-24">
                    {flash.status && (
                        <div
                            role="status"
                            className="rounded-xl border border-emerald-500/30 bg-emerald-500/10 px-4 py-3 text-sm text-emerald-200"
                        >
                            {flash.status}
                        </div>
                    )}
                    {flash.error && (
                        <div
                            role="alert"
                            className="rounded-xl border border-rose-500/30 bg-rose-500/10 px-4 py-3 text-sm text-rose-200"
                        >
                            {flash.error}
                        </div>
                    )}

                    {children}
                </main>

                {user && (
                    <nav
                        aria-label="Primary navigation"
                        className="fixed inset-x-0 bottom-0 z-30 border-t border-zinc-800/80 bg-zinc-950/95 backdrop-blur"
                    >
                        <div className={`mx-auto grid ${maxWidthClass} auto-cols-fr grid-flow-col px-2 py-2`}>
                            {navItems.map((item) => {
                                const isCurrent =
                                    item.href !== undefined &&
                                    (currentPath === item.href ||
                                        (item.href !== '/worker' && currentPath.startsWith(`${item.href}/`)));

                                if (item.href) {
                                    return (
                                        <Link
                                            key={item.label}
                                            href={item.href}
                                            className={`flex flex-col items-center justify-center rounded-lg px-2 py-2 text-xs font-medium transition ${
                                                isCurrent
                                                    ? 'bg-rose-500/15 text-rose-300'
                                                    : 'text-zinc-400 hover:text-zinc-100'
                                            }`}
                                        >
                                            <span>{item.label}</span>
                                        </Link>
                                    );
                                }

                                return (
                                    <span
                                        key={item.label}
                                        aria-disabled="true"
                                        className="flex flex-col items-center justify-center rounded-lg px-2 py-2 text-xs font-medium text-zinc-600"
                                    >
                                        <span>{item.label}</span>
                                    </span>
                                );
                            })}
                        </div>
                    </nav>
                )}
            </div>
        </div>
    );
}
