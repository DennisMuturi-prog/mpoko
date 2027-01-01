import { Link, router, usePage } from '@inertiajs/react';
import { type ReactNode, useCallback, useEffect, useRef, useState } from 'react';

import { readXsrfToken } from '@/lib/echo';
import {
    clearLastScanUrl as clearStoredScanState,
    isActiveScanUrl,
    readLastScanUrl,
    saveLastScanUrl,
} from '@/lib/scanState';
import type { SharedProps } from '@/types/mpoko';

export const WORKER_HEARTBEAT_EVENT = 'mpoko:worker-heartbeat';
export const FLASH_OVERRIDE_EVENT = 'mpoko:flash-override';

export interface FlashOverrideDetail {
    status?: string | null;
    error?: string | null;
}

export function setLiveFlash(detail: FlashOverrideDetail): void {
    if (typeof window === 'undefined') {
        return;
    }

    window.dispatchEvent(new CustomEvent<FlashOverrideDetail>(FLASH_OVERRIDE_EVENT, { detail }));
}

type NavIconName = 'scan' | 'pokes' | 'conversations' | 'dashboard' | 'profile' | 'admin';

interface NavItem {
    label: string;
    href: string;
    icon: NavIconName;
}

function isNavPathActive(activePath: string, itemHref: string): boolean {
    const itemPath = itemHref.split('?')[0];
    if (activePath === itemPath) {
        return true;
    }
    if (itemPath === '/worker') {
        return false;
    }
    return activePath.startsWith(`${itemPath}/`);
}

function resolvePageTitle(component: string, props: SharedProps): string | undefined {
    switch (component) {
        case 'Enjoyer/Scan':
            return 'Scan';
        case 'Enjoyer/WorkerProfile':
            return (props.worker as { display_name?: string } | undefined)?.display_name ?? 'Profile';
        case 'Enjoyer/Pokes':
            return 'Sent Pokes';
        case 'Worker/Dashboard':
            return 'Sex Worker Dashboard';
        case 'Worker/FakeVerification':
            return 'Local Verification';
        case 'Worker/Profile':
            return 'Sex Worker Profile';
        case 'Worker/Pokes':
            return 'Incoming Pokes';
        case 'Conversations/Index':
            return 'Conversations';
        case 'Conversations/Show':
            return (
                (props.conversation as { counterpart?: { display_name?: string } } | undefined)?.counterpart
                    ?.display_name ?? 'Conversation'
            );
        case 'Admin/Console':
            return 'Admin Moderation Console';
        default:
            return undefined;
    }
}

function NavIcon({ name, active }: { name: NavIconName; active: boolean }) {
    const strokeWidth = active ? 2.1 : 1.75;

    switch (name) {
        case 'scan':
            return (
                <svg
                    viewBox="0 0 24 24"
                    fill="none"
                    aria-hidden="true"
                    className="h-5 w-5 shrink-0"
                    stroke="currentColor"
                    strokeWidth={strokeWidth}
                >
                    <circle cx="12" cy="12" r="2.75" fill={active ? 'currentColor' : 'none'} />
                    <path
                        strokeLinecap="round"
                        d="M7.8 16.2a6 6 0 0 1 0-8.4m8.4 0a6 6 0 0 1 0 8.4M5 19a10 10 0 0 1 0-14m14 0a10 10 0 0 1 0 14"
                    />
                </svg>
            );
        case 'pokes':
            return (
                <svg
                    viewBox="0 0 24 24"
                    fill={active ? 'currentColor' : 'none'}
                    aria-hidden="true"
                    className="h-5 w-5 shrink-0"
                    stroke="currentColor"
                    strokeWidth={strokeWidth}
                >
                    <path strokeLinecap="round" strokeLinejoin="round" d="M13 2 4.5 13.5H12L11 22l8.5-11.5H12L13 2Z" />
                </svg>
            );
        case 'conversations':
            return (
                <svg
                    viewBox="0 0 24 24"
                    fill={active ? 'currentColor' : 'none'}
                    aria-hidden="true"
                    className="h-5 w-5 shrink-0"
                    stroke="currentColor"
                    strokeWidth={strokeWidth}
                >
                    <path
                        strokeLinecap="round"
                        strokeLinejoin="round"
                        d="M21 11.5a8.38 8.38 0 0 1-.9 3.8 8.5 8.5 0 0 1-7.6 4.7 8.38 8.38 0 0 1-3.8-.9L3 21l1.9-5.7a8.38 8.38 0 0 1-.9-3.8 8.5 8.5 0 0 1 4.7-7.6 8.38 8.38 0 0 1 3.8-.9h.5a8.48 8.48 0 0 1 8 8v.5Z"
                    />
                </svg>
            );
        case 'dashboard':
            return (
                <svg
                    viewBox="0 0 24 24"
                    fill={active ? 'currentColor' : 'none'}
                    aria-hidden="true"
                    className="h-5 w-5 shrink-0"
                    stroke="currentColor"
                    strokeWidth={strokeWidth}
                >
                    <rect x="3.5" y="3.5" width="7" height="7" rx="1.5" />
                    <rect x="13.5" y="3.5" width="7" height="7" rx="1.5" />
                    <rect x="3.5" y="13.5" width="7" height="7" rx="1.5" />
                    <rect x="13.5" y="13.5" width="7" height="7" rx="1.5" />
                </svg>
            );
        case 'profile':
            return (
                <svg
                    viewBox="0 0 24 24"
                    fill={active ? 'currentColor' : 'none'}
                    aria-hidden="true"
                    className="h-5 w-5 shrink-0"
                    stroke="currentColor"
                    strokeWidth={strokeWidth}
                >
                    <circle cx="12" cy="8" r="4" />
                    <path strokeLinecap="round" strokeLinejoin="round" d="M4.5 20a7.5 7.5 0 0 1 15 0" />
                </svg>
            );
        case 'admin':
            return (
                <svg
                    viewBox="0 0 24 24"
                    fill={active ? 'currentColor' : 'none'}
                    aria-hidden="true"
                    className="h-5 w-5 shrink-0"
                    stroke="currentColor"
                    strokeWidth={strokeWidth}
                >
                    <path
                        strokeLinecap="round"
                        strokeLinejoin="round"
                        d="M12 3 4.5 6.2v5.4c0 4.6 3.2 8.7 7.5 9.9 4.3-1.2 7.5-5.3 7.5-9.9V6.2L12 3Z"
                    />
                </svg>
            );
    }
}

interface AppShellProps {
    children: ReactNode;
}

export function AppShell({ children }: AppShellProps) {
    const page = usePage<SharedProps>();
    const user = page.props.auth.user;
    const userId = user?.id ?? null;
    const flash = page.props.flash;
    const currentPath = page.url.split('?')[0];

    const [pendingPath, setPendingPath] = useState<string | null>(null);
    const [visibleStatus, setVisibleStatus] = useState<string | null>(flash.status);
    const [visibleError, setVisibleError] = useState<string | null>(flash.error);
    const [lastScanUrl, setLastScanUrl] = useState<string | null>(() => (isActiveScanUrl(page.url) ? page.url : null));
    const previousUserIdRef = useRef<number | null>(userId);

    useEffect(() => {
        setVisibleStatus(flash.status);
        setVisibleError(flash.error);
    }, [flash, page.url]);

    useEffect(() => {
        if (typeof window === 'undefined') {
            return;
        }

        const handleFlashOverride = (event: Event) => {
            const detail = (event as CustomEvent<FlashOverrideDetail>).detail;
            if (!detail) {
                return;
            }
            if ('status' in detail) {
                setVisibleStatus(detail.status ?? null);
            }
            if ('error' in detail) {
                setVisibleError(detail.error ?? null);
            }
        };

        window.addEventListener(FLASH_OVERRIDE_EVENT, handleFlashOverride);
        return () => {
            window.removeEventListener(FLASH_OVERRIDE_EVENT, handleFlashOverride);
        };
    }, []);

    const clearLastScanUrl = useCallback(() => {
        setLastScanUrl(null);
        clearStoredScanState();
        router.flushAll();
    }, []);

    // Track in-flight Inertia GET navigations for instant optimistic active tab highlighting,
    // and invalidate cached prefetch responses after any mutation visit.
    useEffect(() => {
        const removeStart = router.on('start', (event) => {
            const visit = event.detail.visit;
            if (visit.method !== 'get' || visit.prefetch) {
                return;
            }
            setPendingPath(visit.url.pathname);
        });

        const removeFinish = router.on('finish', (event) => {
            const visit = event.detail.visit;
            if (visit.prefetch) {
                return;
            }
            if (visit.method !== 'get') {
                router.flushAll();
            }
            setPendingPath(null);
        });

        const removeNavigate = router.on('navigate', (event) => {
            if (event.detail.type !== 'history') {
                return;
            }
            const component = event.detail.page.component;
            if (
                component === 'Worker/Dashboard' ||
                component === 'Conversations/Show' ||
                component === 'Enjoyer/WorkerProfile'
            ) {
                router.reload();
            }
        });

        return () => {
            removeStart();
            removeFinish();
            removeNavigate();
        };
    }, []);

    // Sync last active Scan URL with sessionStorage and clear across user changes / logout.
    useEffect(() => {
        if (typeof window === 'undefined') {
            return;
        }

        const prevUserId = previousUserIdRef.current;
        previousUserIdRef.current = userId;

        if (userId === null) {
            clearLastScanUrl();
            return;
        }

        if (prevUserId !== null && prevUserId !== userId) {
            clearLastScanUrl();
        }

        if (isActiveScanUrl(page.url)) {
            setLastScanUrl(page.url);
            saveLastScanUrl(userId, page.url);
            return;
        }

        setLastScanUrl(readLastScanUrl(userId));
    }, [page.url, userId, clearLastScanUrl]);

    const title = resolvePageTitle(page.component, page.props);
    const isChatView = page.component === 'Conversations/Show';
    const isFlushMap =
        page.component === 'Enjoyer/Scan' &&
        Boolean(page.props.hasLocation) &&
        Array.isArray(page.props.results) &&
        page.props.results.length > 0;
    const hideBottomNav = page.component === 'Enjoyer/WorkerProfile' || isChatView;
    const isWideContent = isFlushMap || page.component === 'Admin/Console';

    const isSexWorker = user?.role === 'sex_worker';
    const isAdmin = Boolean(user?.is_admin);
    const workerAvailability = page.props.worker_availability ?? null;
    const workerHeartbeatIntervalSeconds = page.props.worker_heartbeat_interval_seconds ?? 60;

    const effectiveScanHref = isActiveScanUrl(page.url) ? page.url : (lastScanUrl ?? '/scan');
    const homeHref = isSexWorker ? '/worker' : effectiveScanHref;

    const workerNav: NavItem[] = [
        { label: 'Dashboard', href: '/worker', icon: 'dashboard' },
        { label: 'Profile', href: '/worker/profile', icon: 'profile' },
        { label: 'Pokes', href: '/worker/pokes', icon: 'pokes' },
        { label: 'Conversations', href: '/conversations', icon: 'conversations' },
    ];

    const enjoyerNav: NavItem[] = [
        { label: 'Scan', href: effectiveScanHref, icon: 'scan' },
        { label: 'Pokes', href: '/pokes', icon: 'pokes' },
        { label: 'Conversations', href: '/conversations', icon: 'conversations' },
    ];

    const baseNav = isSexWorker ? workerNav : enjoyerNav;
    const navItems: NavItem[] = isAdmin ? [...baseNav, { label: 'Admin', href: '/admin', icon: 'admin' }] : baseNav;
    const activePath = pendingPath ?? currentPath;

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

    const mainClassName = isChatView
        ? 'flex min-h-0 flex-1 flex-col overflow-hidden'
        : isFlushMap
          ? 'flex flex-1 flex-col px-0 py-0 pb-[calc(4.25rem+env(safe-area-inset-bottom))] sm:px-4 sm:py-4 sm:pb-24'
          : hideBottomNav
            ? 'mx-auto w-full max-w-lg flex-1 space-y-4 px-4 py-4 pb-[calc(1.5rem+env(safe-area-inset-bottom))]'
            : isWideContent
              ? 'mx-auto w-full flex-1 space-y-4 px-4 py-5 pb-[calc(5.25rem+env(safe-area-inset-bottom))]'
              : 'mx-auto w-full max-w-lg flex-1 space-y-4 px-4 py-5 pb-[calc(5.25rem+env(safe-area-inset-bottom))]';

    return (
        <div
            className={
                isChatView
                    ? 'h-dvh overflow-hidden bg-zinc-950 text-zinc-100'
                    : 'min-h-screen bg-zinc-950 text-zinc-100'
            }
        >
            <div
                className={
                    isChatView
                        ? 'mx-auto flex h-dvh w-full max-w-2xl flex-col border-x border-zinc-900 bg-zinc-950'
                        : 'mx-auto flex min-h-screen w-full max-w-4xl flex-col border-x border-zinc-900 bg-zinc-950'
                }
            >
                {!isChatView && (
                    <header className="sticky top-0 z-30 border-b border-zinc-800/80 bg-zinc-950/95 px-4 py-3 backdrop-blur">
                        <div className="flex items-center justify-between gap-3">
                            <div className="min-w-0">
                                <Link
                                    href={homeHref}
                                    prefetch={['hover', 'click']}
                                    cacheFor={['10s', '30s']}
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
                                            prefetch={['hover', 'click']}
                                            cacheFor={['10s', '30s']}
                                            className={`rounded-lg border px-2.5 py-1.5 text-xs font-medium transition ${
                                                isNavPathActive(activePath, '/admin')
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
                                        onBefore={clearLastScanUrl}
                                        onClick={clearLastScanUrl}
                                        className="rounded-lg border border-zinc-800 bg-zinc-900 px-2.5 py-1.5 text-xs font-medium text-zinc-200 transition hover:border-zinc-700 hover:bg-zinc-800"
                                    >
                                        Sign Out
                                    </Link>
                                </div>
                            )}
                        </div>

                        {pendingPath !== null && (
                            <span
                                aria-hidden="true"
                                className="pointer-events-none absolute inset-x-0 bottom-0 h-0.5 animate-pulse bg-gradient-to-r from-transparent via-rose-500 to-transparent opacity-80"
                            />
                        )}
                    </header>
                )}

                <main className={mainClassName}>
                    {(visibleStatus || visibleError) && (
                        <div
                            className={
                                isChatView
                                    ? 'shrink-0 space-y-2 border-b border-zinc-800/80 bg-zinc-950 px-3.5 py-2'
                                    : isFlushMap
                                      ? 'space-y-3 px-4 pt-3 sm:px-0 sm:pt-0'
                                      : 'space-y-4'
                            }
                        >
                            {visibleStatus && (
                                <div
                                    role="status"
                                    className="flex items-start justify-between gap-3 rounded-xl border border-emerald-500/30 bg-emerald-500/10 px-3.5 py-2.5 text-xs text-emerald-200 sm:text-sm"
                                >
                                    <span>{visibleStatus}</span>
                                    <button
                                        type="button"
                                        aria-label="Dismiss status message"
                                        onClick={() => setVisibleStatus(null)}
                                        className="shrink-0 rounded-md p-0.5 text-emerald-200/70 transition hover:bg-emerald-500/15 hover:text-emerald-100"
                                    >
                                        <svg
                                            viewBox="0 0 16 16"
                                            fill="none"
                                            aria-hidden="true"
                                            className="h-4 w-4"
                                            stroke="currentColor"
                                            strokeWidth={1.8}
                                        >
                                            <path strokeLinecap="round" d="m4 4 8 8M12 4l-8 8" />
                                        </svg>
                                    </button>
                                </div>
                            )}
                            {visibleError && (
                                <div
                                    role="alert"
                                    className="flex items-start justify-between gap-3 rounded-xl border border-rose-500/30 bg-rose-500/10 px-3.5 py-2.5 text-xs text-rose-200 sm:text-sm"
                                >
                                    <span>{visibleError}</span>
                                    <button
                                        type="button"
                                        aria-label="Dismiss error message"
                                        onClick={() => setVisibleError(null)}
                                        className="shrink-0 rounded-md p-0.5 text-rose-200/70 transition hover:bg-rose-500/15 hover:text-rose-100"
                                    >
                                        <svg
                                            viewBox="0 0 16 16"
                                            fill="none"
                                            aria-hidden="true"
                                            className="h-4 w-4"
                                            stroke="currentColor"
                                            strokeWidth={1.8}
                                        >
                                            <path strokeLinecap="round" d="m4 4 8 8M12 4l-8 8" />
                                        </svg>
                                    </button>
                                </div>
                            )}
                        </div>
                    )}

                    <div
                        className={
                            isChatView
                                ? 'flex min-h-0 flex-1 flex-col overflow-hidden'
                                : isFlushMap
                                  ? 'flex flex-1 flex-col'
                                  : 'space-y-4'
                        }
                    >
                        {children}
                    </div>
                </main>

                {user && !hideBottomNav && (
                    <nav
                        aria-label="Primary navigation"
                        className="fixed inset-x-0 bottom-0 z-30 border-t border-zinc-800/80 bg-zinc-950/95 pb-[env(safe-area-inset-bottom)] backdrop-blur"
                    >
                        <div className="mx-auto grid w-full max-w-4xl auto-cols-fr grid-flow-col gap-1 px-2 py-1.5">
                            {navItems.map((item) => {
                                const isCurrent = isNavPathActive(activePath, item.href);

                                return (
                                    <Link
                                        key={item.label}
                                        href={item.href}
                                        prefetch={['hover', 'click']}
                                        cacheFor={['10s', '30s']}
                                        aria-current={isCurrent ? 'page' : undefined}
                                        className={`flex min-h-[52px] flex-col items-center justify-center gap-1 rounded-xl px-2 py-1.5 text-[11px] leading-tight font-medium transition ${
                                            isCurrent
                                                ? 'bg-rose-500/15 text-rose-300'
                                                : 'text-zinc-400 hover:bg-zinc-900/70 hover:text-zinc-100'
                                        }`}
                                    >
                                        <NavIcon name={item.icon} active={isCurrent} />
                                        <span>{item.label}</span>
                                    </Link>
                                );
                            })}
                        </div>
                    </nav>
                )}
            </div>
        </div>
    );
}
