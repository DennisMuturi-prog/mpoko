import { Form, Link, router, usePage } from '@inertiajs/react';
import { useEffect, useRef, useState } from 'react';

import { LocationPermissionModal } from '@/components/LocationPermissionModal';
import { ServiceBundleDisplay } from '@/components/ServiceBundleDisplay';
import { WORKER_HEARTBEAT_EVENT } from '@/layouts/AppShell';
import { getEcho, isEchoConnected } from '@/lib/echo';
import { describeGeolocationError, type GeolocationErrorInfo, useLocationPermission } from '@/lib/geolocation';
import type {
    IncomingPokeItem,
    LinkUpUpdatedPayload,
    OnlineReadiness,
    PokeCreatedPayload,
    PokeUpdatedPayload,
    SexWorkerProfile,
    SharedProps,
    VerificationStatus,
    WorkerAvailability,
    WorkerDashboardChecklist,
} from '@/types/mpoko';

const MAX_DASHBOARD_PENDING_POKES = 5;

interface Props {
    profile: SexWorkerProfile;
    checklist: WorkerDashboardChecklist;
    readiness: OnlineReadiness;
    pendingPokes: IncomingPokeItem[];
    pendingPokesCount: number;
    heartbeatIntervalSeconds: number;
    activeLinkUpConversationId?: number | null;
    fakeVerificationUrl?: string | null;
}

type GeoErrorState = GeolocationErrorInfo | null;

const verificationBadge: Record<VerificationStatus, { label: string; className: string }> = {
    unverified: {
        label: 'Unverified',
        className: 'border-amber-500/30 bg-amber-500/10 text-amber-200',
    },
    pending: {
        label: 'Pending',
        className: 'border-sky-500/30 bg-sky-500/10 text-sky-200',
    },
    verified: {
        label: 'Verified',
        className: 'border-emerald-500/30 bg-emerald-500/10 text-emerald-200',
    },
    needs_review: {
        label: 'Needs Review',
        className: 'border-orange-500/30 bg-orange-500/10 text-orange-200',
    },
    rejected: {
        label: 'Rejected',
        className: 'border-rose-500/30 bg-rose-500/10 text-rose-200',
    },
};

const availabilityBadge: Record<WorkerAvailability, { label: string; className: string }> = {
    offline: {
        label: 'Offline',
        className: 'border-zinc-700 bg-zinc-800/80 text-zinc-300',
    },
    online: {
        label: 'Online',
        className: 'border-emerald-500/30 bg-emerald-500/10 text-emerald-200',
    },
    busy: {
        label: 'Busy',
        className: 'border-rose-500/30 bg-rose-500/10 text-rose-200',
    },
};

function formatLastSeen(isoDate: string | null): string | null {
    if (!isoDate) {
        return null;
    }

    const parsed = new Date(isoDate);
    if (Number.isNaN(parsed.getTime())) {
        return null;
    }

    return parsed.toLocaleTimeString('en-KE', {
        hour: '2-digit',
        minute: '2-digit',
    });
}

function formatPokeTime(iso: string): string {
    const parsed = new Date(iso);
    if (Number.isNaN(parsed.getTime())) {
        return '';
    }

    return parsed.toLocaleTimeString([], { hour: '2-digit', minute: '2-digit' });
}

export default function Dashboard({
    profile,
    checklist,
    readiness,
    pendingPokes: initialPendingPokes,
    pendingPokesCount: initialPendingPokesCount,
    activeLinkUpConversationId,
    fakeVerificationUrl,
}: Props) {
    const page = usePage<SharedProps & { errors?: Record<string, string> }>();
    const availabilityError = page.props.errors?.availability;
    const pokeError = page.props.errors?.poke;
    const userId = page.props.auth.user?.id ?? null;

    const [toggling, setToggling] = useState(false);
    const [locating, setLocating] = useState(false);
    const [geoError, setGeoError] = useState<GeoErrorState>(null);
    const [showLocationModal, setShowLocationModal] = useState(false);
    const [lastSeenAt, setLastSeenAt] = useState<string | null>(profile.last_seen_at);
    const [availabilityState, setAvailabilityState] = useState<WorkerAvailability>(profile.availability);
    const [activeConvId, setActiveConvId] = useState<number | null>(activeLinkUpConversationId ?? null);
    const [mounted, setMounted] = useState(false);
    const [pendingPokes, setPendingPokes] = useState<IncomingPokeItem[]>(initialPendingPokes);
    const [pendingPokesCount, setPendingPokesCount] = useState<number>(initialPendingPokesCount);
    const [busyPokeAction, setBusyPokeAction] = useState<{ id: number; type: 'accept' | 'decline' } | null>(null);

    const pendingPokesRef = useRef<IncomingPokeItem[]>(initialPendingPokes);
    const pendingPokesCountRef = useRef<number>(initialPendingPokesCount);

    const { markGranted, markDenied, checkPermissionNow } = useLocationPermission();

    useEffect(() => {
        setMounted(true);
    }, []);

    useEffect(() => {
        setLastSeenAt(profile.last_seen_at);
        setAvailabilityState(profile.availability);
        setActiveConvId(activeLinkUpConversationId ?? null);
    }, [profile, activeLinkUpConversationId]);

    useEffect(() => {
        pendingPokesRef.current = initialPendingPokes;
        pendingPokesCountRef.current = initialPendingPokesCount;
        setPendingPokes(initialPendingPokes);
        setPendingPokesCount(initialPendingPokesCount);
    }, [initialPendingPokes, initialPendingPokesCount]);

    useEffect(() => {
        if (!userId) {
            return;
        }

        const echo = getEcho();
        if (!echo) {
            return;
        }

        const channelName = `users.${userId}`;
        const channel = echo.private(channelName);

        channel.listen('PokeCreated', (payload: PokeCreatedPayload) => {
            if (payload.status !== 'pending') {
                return;
            }

            router.flushAll();

            const current = pendingPokesRef.current;
            if (current.some((item) => item.id === payload.id)) {
                return;
            }

            const incoming: IncomingPokeItem = {
                ...payload,
                responded_at: null,
                conversation_id: null,
            };

            const nextPokes = [incoming, ...current].slice(0, MAX_DASHBOARD_PENDING_POKES);
            const nextCount = pendingPokesCountRef.current + 1;

            pendingPokesRef.current = nextPokes;
            pendingPokesCountRef.current = nextCount;
            setPendingPokes(nextPokes);
            setPendingPokesCount(nextCount);
        });

        channel.listen('PokeUpdated', (payload: PokeUpdatedPayload) => {
            if (payload.status === 'pending') {
                return;
            }

            router.flushAll();

            const current = pendingPokesRef.current;
            const hadItem = current.some((item) => item.id === payload.id);

            if (hadItem) {
                const nextPokes = current.filter((item) => item.id !== payload.id);
                const nextCount = Math.max(nextPokes.length, pendingPokesCountRef.current - 1);

                pendingPokesRef.current = nextPokes;
                pendingPokesCountRef.current = nextCount;
                setPendingPokes(nextPokes);
                setPendingPokesCount(nextCount);

                if (nextCount > nextPokes.length) {
                    router.reload({ only: ['pendingPokes', 'pendingPokesCount'] });
                }

                return;
            }

            if (pendingPokesCountRef.current > current.length) {
                router.reload({ only: ['pendingPokes', 'pendingPokesCount'] });
            }
        });

        channel.listen('LinkUpUpdated', (payload: LinkUpUpdatedPayload) => {
            if (payload.worker_id !== userId) {
                return;
            }

            router.flushAll();
            setAvailabilityState(payload.worker_availability);
            setActiveConvId(payload.worker_availability === 'busy' ? payload.conversation_id : null);
            if (payload.worker_availability !== 'online') {
                setLastSeenAt(null);
            }

            router.reload({
                only: [
                    'profile',
                    'activeLinkUpConversationId',
                    'readiness',
                    'pendingPokes',
                    'pendingPokesCount',
                    'worker_availability',
                ],
            });
        });

        return () => {
            channel.stopListening('PokeCreated');
            channel.stopListening('PokeUpdated');
            channel.stopListening('LinkUpUpdated');
            echo.leave(channelName);
        };
    }, [userId]);

    useEffect(() => {
        if (!userId || typeof window === 'undefined') {
            return;
        }

        let reloading = false;
        const reloadDashboard = () => {
            if (reloading || document.visibilityState !== 'visible') {
                return;
            }
            reloading = true;
            router.reload({
                only: [
                    'profile',
                    'activeLinkUpConversationId',
                    'readiness',
                    'pendingPokes',
                    'pendingPokesCount',
                    'worker_availability',
                ],
                onFinish: () => {
                    reloading = false;
                },
            });
        };

        const handleVisibilityChange = () => {
            if (document.visibilityState === 'visible') {
                reloadDashboard();
            }
        };

        window.addEventListener('focus', reloadDashboard);
        document.addEventListener('visibilitychange', handleVisibilityChange);

        const interval = window.setInterval(() => {
            if (!isEchoConnected()) {
                reloadDashboard();
            }
        }, 4000);

        return () => {
            window.removeEventListener('focus', reloadDashboard);
            document.removeEventListener('visibilitychange', handleVisibilityChange);
            window.clearInterval(interval);
        };
    }, [userId]);

    useEffect(() => {
        if (typeof window === 'undefined' || pendingPokes.length === 0) {
            return;
        }

        const expiryTimes = pendingPokes.map((poke) => Date.parse(poke.expires_at)).filter((ms) => !Number.isNaN(ms));
        if (expiryTimes.length === 0) {
            return;
        }

        const earliestMs = Math.min(...expiryTimes);
        const delayMs = Math.min(Math.max(0, earliestMs - Date.now()), 2_147_483_647);

        const timer = window.setTimeout(() => {
            const nowMs = Date.now();
            const current = pendingPokesRef.current;
            const nextPokes = current.filter((poke) => {
                const exp = Date.parse(poke.expires_at);
                return Number.isNaN(exp) || exp > nowMs;
            });

            if (nextPokes.length === current.length) {
                return;
            }

            const removedCount = current.length - nextPokes.length;
            const nextCount = Math.max(nextPokes.length, pendingPokesCountRef.current - removedCount);

            router.flushAll();
            pendingPokesRef.current = nextPokes;
            pendingPokesCountRef.current = nextCount;
            setPendingPokes(nextPokes);
            setPendingPokesCount(nextCount);

            if (nextCount > nextPokes.length) {
                router.reload({ only: ['pendingPokes', 'pendingPokesCount'] });
            }
        }, delayMs);

        return () => {
            window.clearTimeout(timer);
        };
    }, [pendingPokes]);

    useEffect(() => {
        if (typeof window === 'undefined') {
            return;
        }

        const handleHeartbeat = (event: Event) => {
            const detail = (event as CustomEvent<{ last_seen_at: string | null }>).detail;
            if (detail?.last_seen_at) {
                setLastSeenAt(detail.last_seen_at);
            }
        };

        window.addEventListener(WORKER_HEARTBEAT_EVENT, handleHeartbeat);
        return () => {
            window.removeEventListener(WORKER_HEARTBEAT_EVENT, handleHeartbeat);
        };
    }, []);

    function requestLocationAndGoOnline() {
        setGeoError(null);

        if (typeof window === 'undefined' || !('geolocation' in navigator)) {
            setGeoError({
                denied: false,
                message: 'Your browser does not support Geolocation, which is required to go Online.',
            });
            return;
        }

        setLocating(true);
        navigator.geolocation.getCurrentPosition(
            (position) => {
                setLocating(false);
                markGranted();
                setToggling(true);
                router.put(
                    '/worker/availability',
                    {
                        availability: 'online',
                        lat: position.coords.latitude,
                        lng: position.coords.longitude,
                    },
                    {
                        preserveScroll: true,
                        onFinish: () => setToggling(false),
                    },
                );
            },
            (error) => {
                setLocating(false);
                const described = describeGeolocationError(error, 'worker_online');
                if (described.denied) {
                    markDenied();
                }
                setGeoError(described);
            },
            { enableHighAccuracy: true, timeout: 15000, maximumAge: 0 },
        );
    }

    async function handleGoOnline() {
        if (locating || toggling) {
            return;
        }

        const currentPermission = await checkPermissionNow();
        if (currentPermission === 'granted') {
            requestLocationAndGoOnline();
            return;
        }

        setShowLocationModal(true);
    }

    function handleConfirmGoOnlineLocation() {
        setShowLocationModal(false);
        requestLocationAndGoOnline();
    }

    function handleGoOffline() {
        setGeoError(null);
        setToggling(true);
        router.put(
            '/worker/availability',
            { availability: 'offline' },
            {
                preserveScroll: true,
                onFinish: () => setToggling(false),
            },
        );
    }

    function handleAcceptPoke(pokeId: number) {
        if (busyPokeAction?.id === pokeId) {
            return;
        }

        setBusyPokeAction({ id: pokeId, type: 'accept' });
        router.post(
            `/worker/pokes/${pokeId}/acceptance`,
            {},
            {
                preserveScroll: true,
                onFinish: () => setBusyPokeAction(null),
            },
        );
    }

    function handleDeclinePoke(pokeId: number) {
        if (busyPokeAction?.id === pokeId) {
            return;
        }

        setBusyPokeAction({ id: pokeId, type: 'decline' });
        router.post(
            `/worker/pokes/${pokeId}/decline`,
            {},
            {
                preserveScroll: true,
                onFinish: () => setBusyPokeAction(null),
            },
        );
    }

    const isUnderageLocked = profile.verification_locked_underage;
    const verification = isUnderageLocked
        ? {
              label: 'Locked (Under 18)',
              className: 'border-rose-500/40 bg-rose-500/15 text-rose-200',
          }
        : verificationBadge[profile.verification_status];
    const availability = availabilityBadge[availabilityState];
    const isVerified = profile.verification_status === 'verified';
    const showVerificationCard = !isVerified || isUnderageLocked;
    const formattedLastSeen = formatLastSeen(lastSeenAt);
    const hasServices = checklist.enabled_services_count > 0;
    const hasCoverPhoto = checklist.has_cover_photo;

    const remainingChecklistSteps = [
        !checklist.has_display_name
            ? {
                  key: 'display_name',
                  title: 'Display Name & Bio',
                  description: 'Choose a public Display Name in your profile.',
              }
            : null,
        !isVerified
            ? {
                  key: 'verification',
                  title: 'Pass Verification',
                  description: 'Required before you can go Online in nearby Scans.',
              }
            : null,
        !hasCoverPhoto
            ? {
                  key: 'cover_photo',
                  title: 'Scan Cover Photo & Gallery',
                  description: 'Upload at least one photo to your private Gallery to set a Scan cover.',
              }
            : null,
        !hasServices
            ? {
                  key: 'services',
                  title: 'Services & KES Rates',
                  description: 'Enable at least one standardized Service with a listed KES Rate.',
              }
            : null,
    ].filter((step): step is { key: string; title: string; description: string } => step !== null);

    return (
        <>
            {pokeError && (
                <div
                    role="alert"
                    className="rounded-xl border border-rose-500/30 bg-rose-500/10 px-4 py-3 text-xs leading-5 text-rose-200"
                >
                    {pokeError}
                </div>
            )}

            {pendingPokes.length > 0 && (
                <section
                    aria-label="Unattended Pokes"
                    className="rounded-2xl border border-amber-500/40 bg-gradient-to-b from-amber-500/[0.09] to-zinc-900/80 p-4 shadow-lg shadow-amber-950/20 ring-1 ring-amber-500/15"
                >
                    <div className="flex flex-wrap items-start justify-between gap-2">
                        <div className="space-y-0.5">
                            <div className="flex flex-wrap items-center gap-2">
                                <h1 className="text-base font-semibold text-white">Unattended Pokes</h1>
                                <span className="inline-flex items-center gap-1.5 rounded-full border border-amber-400/40 bg-amber-500/15 px-2.5 py-0.5 text-[11px] font-semibold text-amber-200">
                                    <span className="h-1.5 w-1.5 rounded-full bg-amber-400" aria-hidden="true" />
                                    {pendingPokesCount} Pending
                                </span>
                            </div>
                            <p className="text-xs text-amber-100/80">Respond to incoming Pokes before they expire.</p>
                        </div>
                        <Link
                            href="/worker/pokes"
                            prefetch={['hover', 'click']}
                            cacheFor={['10s', '30s']}
                            className="text-xs font-medium text-rose-300 transition hover:text-rose-200"
                        >
                            View all
                        </Link>
                    </div>

                    <ul className="mt-3.5 space-y-3">
                        {pendingPokes.map((poke) => {
                            const isBusy = busyPokeAction?.id === poke.id;

                            return (
                                <li
                                    key={poke.id}
                                    className="space-y-3 rounded-xl border border-amber-500/20 bg-zinc-950/75 p-3.5"
                                >
                                    <div className="flex items-start justify-between gap-3">
                                        <div className="min-w-0">
                                            <h2 className="truncate text-sm font-semibold text-white">
                                                {poke.display_name}
                                                {poke.age > 0 ? `, ${poke.age}` : ''}
                                            </h2>
                                            {poke.service_bundle === null && (
                                                <p className="mt-0.5 text-xs text-zinc-400">General Poke</p>
                                            )}
                                        </div>
                                        <span className="shrink-0 rounded-full border border-amber-500/30 bg-amber-500/10 px-2.5 py-0.5 text-[11px] font-medium text-amber-200">
                                            Pending
                                        </span>
                                    </div>

                                    {poke.service_bundle !== null && (
                                        <ServiceBundleDisplay bundle={poke.service_bundle} />
                                    )}

                                    <div className="grid grid-cols-3 gap-2 rounded-xl border border-zinc-800 bg-zinc-950/70 p-2.5 text-center">
                                        <div>
                                            <p className="text-[11px] text-zinc-500">Rating</p>
                                            <p className="mt-0.5 text-xs font-semibold text-zinc-100">
                                                {poke.rating_count > 0 && poke.rating_average !== null
                                                    ? `★ ${poke.rating_average.toFixed(1)} (${poke.rating_count})`
                                                    : 'New'}
                                            </p>
                                        </div>
                                        <div>
                                            <p className="text-[11px] text-zinc-500">Link-Ups</p>
                                            <p className="mt-0.5 text-xs font-semibold text-zinc-100">
                                                {poke.completed_link_ups_count}
                                            </p>
                                        </div>
                                        <div>
                                            <p className="text-[11px] text-zinc-500">En-Route Cancels</p>
                                            <p className="mt-0.5 text-xs font-semibold text-zinc-100">
                                                {poke.en_route_cancellations_count}
                                            </p>
                                        </div>
                                    </div>

                                    {poke.note.trim() !== '' && (
                                        <p className="rounded-xl border border-zinc-800/80 bg-zinc-950/70 px-3 py-2 text-xs leading-5 text-zinc-200">
                                            {poke.note}
                                        </p>
                                    )}

                                    {mounted && (
                                        <div className="flex flex-wrap items-center gap-2 text-[11px] text-zinc-400">
                                            <span>Received at {formatPokeTime(poke.created_at)}</span>
                                            <span>· Expires at {formatPokeTime(poke.expires_at)}</span>
                                        </div>
                                    )}

                                    <div className="grid grid-cols-2 gap-2 border-t border-zinc-800/80 pt-3">
                                        <button
                                            type="button"
                                            disabled={isBusy}
                                            onClick={() => handleDeclinePoke(poke.id)}
                                            className="rounded-xl border border-zinc-700 bg-zinc-950 px-3 py-2.5 text-xs font-semibold text-zinc-200 transition hover:border-zinc-600 hover:text-white disabled:opacity-50"
                                        >
                                            {isBusy && busyPokeAction?.type === 'decline' ? 'Declining...' : 'Decline'}
                                        </button>
                                        <button
                                            type="button"
                                            disabled={isBusy}
                                            onClick={() => handleAcceptPoke(poke.id)}
                                            className="rounded-xl bg-rose-500 px-3 py-2.5 text-xs font-semibold text-white transition hover:bg-rose-400 disabled:opacity-50"
                                        >
                                            {isBusy && busyPokeAction?.type === 'accept'
                                                ? 'Accepting...'
                                                : 'Accept Poke'}
                                        </button>
                                    </div>
                                </li>
                            );
                        })}
                    </ul>

                    {pendingPokesCount > pendingPokes.length && (
                        <div className="mt-3 border-t border-amber-500/20 pt-3">
                            <Link
                                href="/worker/pokes"
                                prefetch={['hover', 'click']}
                                cacheFor={['10s', '30s']}
                                className="inline-flex w-full items-center justify-center rounded-xl bg-amber-500/15 px-4 py-2.5 text-xs font-semibold text-amber-100 transition hover:bg-amber-500/25"
                            >
                                View all {pendingPokesCount} Unattended Pokes
                            </Link>
                        </div>
                    )}
                </section>
            )}

            <section className="rounded-2xl border border-zinc-800/80 bg-zinc-900/60 p-4">
                <div className="flex flex-wrap items-center justify-between gap-2">
                    <span className="text-xs font-medium tracking-wide text-zinc-400 uppercase">
                        Worker Availability
                    </span>
                    <span className={`rounded-full border px-2.5 py-1 text-xs font-medium ${availability.className}`}>
                        {availability.label}
                    </span>
                </div>

                <div className="mt-3 space-y-3 text-xs leading-5 text-zinc-300">
                    {availabilityError && (
                        <div
                            role="alert"
                            className="rounded-xl border border-rose-500/30 bg-rose-500/10 p-3 text-rose-200"
                        >
                            {availabilityError}
                        </div>
                    )}

                    {geoError && (
                        <div
                            role="alert"
                            className="space-y-2 rounded-xl border border-amber-500/30 bg-amber-500/10 p-3 text-amber-100"
                        >
                            <p className="font-semibold">
                                {geoError.denied ? 'Location Permission Denied' : 'Location Unavailable'}
                            </p>
                            <p className="text-amber-200/90">{geoError.message}</p>
                            {geoError.denied && (
                                <ol className="list-decimal space-y-1 pl-4 text-[11px] text-amber-200/85">
                                    <li>
                                        Open your browser&apos;s site settings (lock or tune icon in the address bar).
                                    </li>
                                    <li>Set Location permission for Mpoko to Allow.</li>
                                    <li>Return here and tap Retry Location below.</li>
                                </ol>
                            )}
                            {availabilityState === 'offline' && readiness.ready && (
                                <button
                                    type="button"
                                    onClick={requestLocationAndGoOnline}
                                    disabled={locating || toggling}
                                    className="rounded-lg bg-amber-400 px-3 py-1.5 text-xs font-semibold text-zinc-950 transition hover:bg-amber-300 disabled:opacity-60"
                                >
                                    {locating ? 'Requesting Location...' : 'Retry Location & Go Online'}
                                </button>
                            )}
                        </div>
                    )}

                    {availabilityState === 'busy' && (
                        <div className="space-y-2.5 rounded-xl border border-rose-500/20 bg-rose-500/10 p-3 text-rose-100">
                            <div className="space-y-1">
                                <p className="font-medium">Currently Busy in an active Link-Up</p>
                                <p className="text-rose-200/80">
                                    You are temporarily hidden from Scans until your current Link-Up finishes. Worker
                                    Availability cannot be changed manually while Busy.
                                </p>
                            </div>
                            {activeConvId && (
                                <Link
                                    href={`/conversations/${activeConvId}`}
                                    prefetch={['hover', 'click']}
                                    cacheFor={['10s', '30s']}
                                    className="inline-flex w-full items-center justify-center rounded-lg bg-rose-500 px-3 py-2 text-xs font-semibold text-white transition hover:bg-rose-400"
                                >
                                    Open Active Link-Up Conversation
                                </Link>
                            )}
                        </div>
                    )}

                    {availabilityState === 'online' && (
                        <div className="space-y-3">
                            <div className="space-y-1 rounded-xl border border-emerald-500/20 bg-emerald-500/10 p-3 text-emerald-100">
                                <p className="font-medium">Visible in nearby Scans (approximate distance only)</p>
                                <p className="text-emerald-200/80">
                                    Mpoko never shares your exact GPS pin. Heartbeats refresh automatically while this
                                    page stays open; after 30 minutes without a heartbeat you will be switched Offline.
                                </p>
                                {formattedLastSeen && (
                                    <p className="text-[11px] text-emerald-200/90">
                                        Last heartbeat recorded at {formattedLastSeen}
                                    </p>
                                )}
                            </div>
                            <button
                                type="button"
                                onClick={handleGoOffline}
                                disabled={toggling}
                                className="w-full rounded-xl border border-zinc-700 bg-zinc-800 px-4 py-2.5 text-sm font-semibold text-white transition hover:bg-zinc-700 disabled:opacity-60"
                            >
                                {toggling ? 'Switching Offline...' : 'Go Offline'}
                            </button>
                        </div>
                    )}

                    {availabilityState === 'offline' && (
                        <div className="space-y-3">
                            {readiness.ready ? (
                                <>
                                    <p className="text-zinc-400">
                                        Your profile meets every requirement. Go Online to appear in nearby Scans by
                                        approximate distance only.
                                    </p>
                                    <button
                                        type="button"
                                        onClick={() => void handleGoOnline()}
                                        disabled={locating || toggling}
                                        className="w-full rounded-xl bg-emerald-500 px-4 py-2.5 text-sm font-semibold text-zinc-950 transition hover:bg-emerald-400 disabled:opacity-60"
                                    >
                                        {locating
                                            ? 'Getting Your Location...'
                                            : toggling
                                              ? 'Going Online...'
                                              : 'Go Online'}
                                    </button>
                                </>
                            ) : (
                                <>
                                    <div className="space-y-2 rounded-xl border border-zinc-800 bg-zinc-950/70 p-3">
                                        <p className="font-medium text-zinc-200">
                                            Complete these requirements before going Online:
                                        </p>
                                        <ul className="list-disc space-y-1 pl-4 text-zinc-400">
                                            {readiness.missing.map((item) => (
                                                <li key={item}>{item}</li>
                                            ))}
                                        </ul>
                                    </div>
                                    <button
                                        type="button"
                                        disabled
                                        className="w-full cursor-not-allowed rounded-xl bg-zinc-800 px-4 py-2.5 text-sm font-semibold text-zinc-500"
                                    >
                                        Go Online (Requirements Incomplete)
                                    </button>
                                </>
                            )}
                        </div>
                    )}
                </div>
            </section>

            {showVerificationCard && (
                <section className="rounded-2xl border border-zinc-800/80 bg-zinc-900/60 p-4">
                    <div className="flex flex-wrap items-center justify-between gap-2">
                        <span className="text-xs font-medium tracking-wide text-zinc-400 uppercase">Verification</span>
                        <span
                            className={`rounded-full border px-2.5 py-1 text-xs font-medium ${verification.className}`}
                        >
                            {verification.label}
                        </span>
                    </div>

                    <div className="mt-3 space-y-3 text-xs leading-5 text-zinc-300">
                        {profile.verification_status === 'unverified' && !isUnderageLocked && (
                            <>
                                <p className="text-zinc-400">
                                    Complete automated 18+ identity Verification before going Online to appear in nearby
                                    Scans. Mpoko never stores your government ID photos or ID number.
                                </p>
                                <Form action="/worker/verification" method="post">
                                    {({ processing }) => (
                                        <button
                                            type="submit"
                                            disabled={processing}
                                            className="w-full rounded-xl bg-rose-500 px-4 py-2.5 text-sm font-semibold text-white transition hover:bg-rose-400 disabled:opacity-60"
                                        >
                                            {processing ? 'Starting Verification...' : 'Start Verification'}
                                        </button>
                                    )}
                                </Form>
                            </>
                        )}

                        {profile.verification_status === 'pending' && !isUnderageLocked && (
                            <div className="space-y-2.5 rounded-xl border border-sky-500/20 bg-sky-500/10 p-3 text-sky-100">
                                <p className="font-medium">Verification in progress</p>
                                <p className="text-sky-200/80">
                                    Your Verification check has started. Once the result is received, your status here
                                    will update automatically.
                                </p>
                                {fakeVerificationUrl && (
                                    <Link
                                        href={fakeVerificationUrl}
                                        prefetch={['hover', 'click']}
                                        cacheFor={['10s', '30s']}
                                        className="inline-flex w-full items-center justify-center rounded-lg bg-sky-500 px-3 py-2 text-xs font-semibold text-zinc-950 transition hover:bg-sky-400"
                                    >
                                        Continue Local Verification
                                    </Link>
                                )}
                            </div>
                        )}

                        {profile.verification_status === 'needs_review' && !isUnderageLocked && (
                            <div className="space-y-1 rounded-xl border border-orange-500/20 bg-orange-500/10 p-3 text-orange-100">
                                <p className="font-medium">Under manual review</p>
                                <p className="text-orange-200/80">
                                    Your Verification result could not be decided automatically and is currently under
                                    manual review. Check back shortly.
                                </p>
                            </div>
                        )}

                        {profile.verification_status === 'rejected' && !isUnderageLocked && (
                            <div className="space-y-3 rounded-xl border border-rose-500/20 bg-rose-500/10 p-3 text-rose-100">
                                <div className="space-y-1">
                                    <p className="font-medium">Verification was not completed</p>
                                    <p className="text-rose-200/80">
                                        Your previous attempt could not be confirmed (for example, due to a blurry ID
                                        photo or low lighting). You can start a new Verification check.
                                    </p>
                                </div>
                                <Form action="/worker/verification" method="post">
                                    {({ processing }) => (
                                        <button
                                            type="submit"
                                            disabled={processing}
                                            className="w-full rounded-xl bg-rose-500 px-4 py-2.5 text-sm font-semibold text-white transition hover:bg-rose-400 disabled:opacity-60"
                                        >
                                            {processing ? 'Starting Verification...' : 'Retry Verification'}
                                        </button>
                                    )}
                                </Form>
                            </div>
                        )}

                        {isUnderageLocked && (
                            <div className="space-y-1 rounded-xl border border-rose-500/30 bg-rose-500/15 p-3 text-rose-100">
                                <p className="font-medium">Verification permanently locked</p>
                                <p className="text-rose-200/85">
                                    Verification could not confirm that you meet Mpoko&apos;s strict 18+ age
                                    requirement. This Sex Worker account is permanently locked from Verification and
                                    cannot go Online.
                                </p>
                            </div>
                        )}
                    </div>
                </section>
            )}

            {remainingChecklistSteps.length > 0 && (
                <section className="rounded-2xl border border-zinc-800/80 bg-zinc-900/60 p-4">
                    <div className="flex items-center justify-between gap-3">
                        <div>
                            <div className="flex flex-wrap items-center gap-2">
                                <h2 className="text-sm font-semibold text-white">Getting Started Checklist</h2>
                                <span className="rounded-full border border-amber-500/30 bg-amber-500/10 px-2 py-0.5 text-[11px] font-medium text-amber-200">
                                    {remainingChecklistSteps.length} left
                                </span>
                            </div>
                            <p className="mt-1 text-xs text-zinc-400">
                                Finish the remaining {remainingChecklistSteps.length === 1 ? 'step' : 'steps'} to start
                                receiving Pokes and confirming Link-Ups.
                            </p>
                        </div>
                        <Link
                            href="/worker/profile"
                            prefetch={['hover', 'click']}
                            cacheFor={['10s', '30s']}
                            className="shrink-0 rounded-lg border border-zinc-700 bg-zinc-900 px-3 py-1.5 text-xs font-medium text-zinc-100 transition hover:border-rose-500/60 hover:text-rose-200"
                        >
                            Edit Profile
                        </Link>
                    </div>

                    <ol className="mt-4 space-y-3 text-xs">
                        {remainingChecklistSteps.map((step, index) => (
                            <li key={step.key} className="flex items-start gap-3">
                                <span className="mt-0.5 flex h-5 w-5 shrink-0 items-center justify-center rounded-full bg-amber-500/20 text-[11px] font-semibold text-amber-200">
                                    {index + 1}
                                </span>
                                <div>
                                    <p className="font-medium text-zinc-100">{step.title}</p>
                                    <p className="text-zinc-400">{step.description}</p>
                                </div>
                            </li>
                        ))}
                    </ol>

                    <div className="mt-4 border-t border-zinc-800 pt-3">
                        <Link
                            href="/worker/profile"
                            prefetch={['hover', 'click']}
                            cacheFor={['10s', '30s']}
                            className="inline-flex w-full items-center justify-center rounded-xl bg-zinc-800 px-4 py-2.5 text-xs font-semibold text-white transition hover:bg-zinc-700"
                        >
                            Manage Profile, Services &amp; Gallery
                        </Link>
                    </div>
                </section>
            )}

            <LocationPermissionModal
                open={showLocationModal}
                reason="worker_online"
                busy={locating}
                onConfirm={handleConfirmGoOnlineLocation}
                onCancel={() => setShowLocationModal(false)}
            />
        </>
    );
}
