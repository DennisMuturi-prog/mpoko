import { Form, Link, router, usePage } from '@inertiajs/react';
import { useCallback, useEffect, useState } from 'react';

import { AppShell } from '@/layouts/AppShell';
import type {
    OnlineReadiness,
    SexWorkerProfile,
    SharedProps,
    VerificationStatus,
    WorkerAvailability,
    WorkerDashboardChecklist,
} from '@/types/mpoko';

interface Props {
    profile: SexWorkerProfile;
    checklist: WorkerDashboardChecklist;
    readiness: OnlineReadiness;
    heartbeatIntervalSeconds: number;
    activeLinkUpConversationId?: number | null;
    fakeVerificationUrl?: string | null;
}

type GeoErrorState = {
    denied: boolean;
    message: string;
} | null;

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

function formatVerifiedDate(isoDate: string | null): string | null {
    if (!isoDate) {
        return null;
    }

    const parsed = new Date(isoDate);
    if (Number.isNaN(parsed.getTime())) {
        return null;
    }

    return parsed.toLocaleDateString('en-KE', {
        year: 'numeric',
        month: 'short',
        day: 'numeric',
        timeZone: 'UTC',
    });
}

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

function readXsrfToken(): string {
    if (typeof document === 'undefined') {
        return '';
    }

    const match = document.cookie
        .split('; ')
        .find((entry) => entry.startsWith('XSRF-TOKEN='))
        ?.slice('XSRF-TOKEN='.length);

    return match ? decodeURIComponent(match) : '';
}

function describeGeolocationError(err: GeolocationPositionError): { denied: boolean; message: string } {
    if (err.code === err.PERMISSION_DENIED) {
        return {
            denied: true,
            message:
                'Location access was denied. Mpoko needs your approximate location while Online so nearby Scans can find you.',
        };
    }
    if (err.code === err.TIMEOUT) {
        return {
            denied: false,
            message: 'Location request timed out. Move to an area with better GPS signal and try again.',
        };
    }

    return {
        denied: false,
        message: 'Could not determine your current location. Check device location services and try again.',
    };
}

export default function Dashboard({
    profile,
    checklist,
    readiness,
    heartbeatIntervalSeconds,
    activeLinkUpConversationId,
    fakeVerificationUrl,
}: Props) {
    const page = usePage<SharedProps & { errors?: Record<string, string> }>();
    const availabilityError = page.props.errors?.availability;

    const [toggling, setToggling] = useState(false);
    const [locating, setLocating] = useState(false);
    const [geoError, setGeoError] = useState<GeoErrorState>(null);
    const [lastSeenAt, setLastSeenAt] = useState<string | null>(profile.last_seen_at);

    useEffect(() => {
        setLastSeenAt(profile.last_seen_at);
    }, [profile.last_seen_at]);

    const sendHeartbeat = useCallback(async (lat: number, lng: number) => {
        try {
            const response = await fetch('/worker/heartbeat', {
                method: 'POST',
                credentials: 'same-origin',
                headers: {
                    'Content-Type': 'application/json',
                    Accept: 'application/json',
                    'X-XSRF-TOKEN': readXsrfToken(),
                },
                body: JSON.stringify({ lat, lng }),
            });

            if (response.status === 409) {
                router.reload({ only: ['profile', 'readiness'] });
                return;
            }

            if (response.ok) {
                const payload = (await response.json()) as { ok: boolean; last_seen_at?: string | null };
                if (payload.last_seen_at) {
                    setLastSeenAt(payload.last_seen_at);
                }
            }
        } catch {
            // Silent network retry on next heartbeat tick.
        }
    }, []);

    useEffect(() => {
        if (profile.availability !== 'online' || typeof window === 'undefined' || !('geolocation' in navigator)) {
            return;
        }

        const intervalMs = Math.max(15, heartbeatIntervalSeconds) * 1000;
        const timer = window.setInterval(() => {
            navigator.geolocation.getCurrentPosition(
                (position) => {
                    setGeoError(null);
                    void sendHeartbeat(position.coords.latitude, position.coords.longitude);
                },
                (error) => {
                    setGeoError(describeGeolocationError(error));
                },
                { enableHighAccuracy: false, timeout: 10000, maximumAge: 30000 },
            );
        }, intervalMs);

        return () => {
            window.clearInterval(timer);
        };
    }, [profile.availability, heartbeatIntervalSeconds, sendHeartbeat]);

    function handleGoOnline() {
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
                setGeoError(describeGeolocationError(error));
            },
            { enableHighAccuracy: true, timeout: 15000, maximumAge: 0 },
        );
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

    const isUnderageLocked = profile.verification_locked_underage;
    const verification = isUnderageLocked
        ? {
              label: 'Locked (Under 18)',
              className: 'border-rose-500/40 bg-rose-500/15 text-rose-200',
          }
        : verificationBadge[profile.verification_status];
    const availability = availabilityBadge[profile.availability];
    const isVerified = profile.verification_status === 'verified';
    const verifiedDate = formatVerifiedDate(profile.verified_at);
    const formattedLastSeen = formatLastSeen(lastSeenAt);
    const hasServices = checklist.enabled_services_count > 0;
    const hasCoverPhoto = checklist.has_cover_photo;

    return (
        <AppShell title="Sex Worker Dashboard">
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
                            {profile.availability === 'offline' && readiness.ready && (
                                <button
                                    type="button"
                                    onClick={handleGoOnline}
                                    disabled={locating || toggling}
                                    className="rounded-lg bg-amber-400 px-3 py-1.5 text-xs font-semibold text-zinc-950 transition hover:bg-amber-300 disabled:opacity-60"
                                >
                                    {locating ? 'Requesting Location...' : 'Retry Location & Go Online'}
                                </button>
                            )}
                        </div>
                    )}

                    {profile.availability === 'busy' && (
                        <div className="space-y-2.5 rounded-xl border border-rose-500/20 bg-rose-500/10 p-3 text-rose-100">
                            <div className="space-y-1">
                                <p className="font-medium">Currently Busy in an active Link-Up</p>
                                <p className="text-rose-200/80">
                                    You are temporarily hidden from Scans until your current Link-Up finishes. Worker
                                    Availability cannot be changed manually while Busy.
                                </p>
                            </div>
                            {activeLinkUpConversationId && (
                                <Link
                                    href={`/conversations/${activeLinkUpConversationId}`}
                                    className="inline-flex w-full items-center justify-center rounded-lg bg-rose-500 px-3 py-2 text-xs font-semibold text-white transition hover:bg-rose-400"
                                >
                                    Open Active Link-Up Conversation
                                </Link>
                            )}
                        </div>
                    )}

                    {profile.availability === 'online' && (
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

                    {profile.availability === 'offline' && (
                        <div className="space-y-3">
                            {readiness.ready ? (
                                <>
                                    <p className="text-zinc-400">
                                        Your profile meets every requirement. Go Online to appear in nearby Scans by
                                        approximate distance only.
                                    </p>
                                    <button
                                        type="button"
                                        onClick={handleGoOnline}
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

            <section className="rounded-2xl border border-zinc-800/80 bg-zinc-900/60 p-4">
                <div className="flex flex-wrap items-center justify-between gap-2">
                    <span className="text-xs font-medium tracking-wide text-zinc-400 uppercase">Verification</span>
                    <span className={`rounded-full border px-2.5 py-1 text-xs font-medium ${verification.className}`}>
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
                                Your Verification check has started. Once the result is received, your status here will
                                update automatically.
                            </p>
                            {fakeVerificationUrl && (
                                <Link
                                    href={fakeVerificationUrl}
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
                                    Your previous attempt could not be confirmed (for example, due to a blurry ID photo
                                    or low lighting). You can start a new Verification check.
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
                                Verification could not confirm that you meet Mpoko&apos;s strict 18+ age requirement.
                                This Sex Worker account is permanently locked from Verification and cannot go Online.
                            </p>
                        </div>
                    )}

                    {isVerified && (
                        <div className="flex items-center justify-between gap-2 rounded-xl border border-emerald-500/20 bg-emerald-500/10 px-3 py-2.5 text-emerald-100">
                            <span className="font-medium">Identity and 18+ Verification passed</span>
                            {verifiedDate && <span className="text-[11px] text-emerald-200/80">{verifiedDate}</span>}
                        </div>
                    )}
                </div>
            </section>

            <section className="rounded-2xl border border-zinc-800/80 bg-zinc-900/60 p-4">
                <div className="flex items-center justify-between gap-3">
                    <div>
                        <h1 className="text-sm font-semibold text-white">Getting Started Checklist</h1>
                        <p className="mt-1 text-xs text-zinc-400">
                            Finish each step to start receiving Pokes and confirming Link-Ups.
                        </p>
                    </div>
                    <Link
                        href="/worker/profile"
                        className="shrink-0 rounded-lg border border-zinc-700 bg-zinc-900 px-3 py-1.5 text-xs font-medium text-zinc-100 transition hover:border-rose-500/60 hover:text-rose-200"
                    >
                        Edit Profile
                    </Link>
                </div>

                <ol className="mt-4 space-y-3 text-xs">
                    <li className="flex items-start gap-3">
                        <span
                            className={`mt-0.5 flex h-5 w-5 shrink-0 items-center justify-center rounded-full text-[11px] font-semibold ${
                                checklist.has_display_name
                                    ? 'bg-emerald-500/20 text-emerald-300'
                                    : 'bg-amber-500/20 text-amber-200'
                            }`}
                        >
                            1
                        </span>
                        <div>
                            <p className="font-medium text-zinc-100">Display Name &amp; Bio</p>
                            <p className="text-zinc-400">
                                {checklist.has_display_name
                                    ? 'Your public Display Name is set.'
                                    : 'Choose a public Display Name in your profile.'}
                            </p>
                        </div>
                    </li>

                    <li className="flex items-start gap-3">
                        <span
                            className={`mt-0.5 flex h-5 w-5 shrink-0 items-center justify-center rounded-full text-[11px] font-semibold ${
                                isVerified ? 'bg-emerald-500/20 text-emerald-300' : 'bg-amber-500/20 text-amber-200'
                            }`}
                        >
                            2
                        </span>
                        <div>
                            <p className="font-medium text-zinc-100">Pass Verification</p>
                            <p className="text-zinc-400">
                                {isVerified
                                    ? 'Identity and 18+ Verification passed.'
                                    : 'Required before you can go Online in nearby Scans.'}
                            </p>
                        </div>
                    </li>

                    <li className="flex items-start gap-3">
                        <span
                            className={`mt-0.5 flex h-5 w-5 shrink-0 items-center justify-center rounded-full text-[11px] font-semibold ${
                                hasCoverPhoto ? 'bg-emerald-500/20 text-emerald-300' : 'bg-amber-500/20 text-amber-200'
                            }`}
                        >
                            3
                        </span>
                        <div>
                            <p className="font-medium text-zinc-100">Scan Cover Photo &amp; Gallery</p>
                            <p className="text-zinc-400">
                                {hasCoverPhoto
                                    ? `Scan cover photo selected (${checklist.gallery_photos_count} / 10 Gallery photos).`
                                    : 'Upload at least one photo to your private Gallery to set a Scan cover.'}
                            </p>
                        </div>
                    </li>

                    <li className="flex items-start gap-3">
                        <span
                            className={`mt-0.5 flex h-5 w-5 shrink-0 items-center justify-center rounded-full text-[11px] font-semibold ${
                                hasServices ? 'bg-emerald-500/20 text-emerald-300' : 'bg-amber-500/20 text-amber-200'
                            }`}
                        >
                            4
                        </span>
                        <div>
                            <p className="font-medium text-zinc-100">Services &amp; KES Rates</p>
                            <p className="text-zinc-400">
                                {hasServices
                                    ? `${checklist.enabled_services_count} standardized ${checklist.enabled_services_count === 1 ? 'Service' : 'Services'} enabled with KES Rates.`
                                    : 'Enable at least one standardized Service with a listed KES Rate.'}
                            </p>
                        </div>
                    </li>
                </ol>

                <div className="mt-4 border-t border-zinc-800 pt-3">
                    <Link
                        href="/worker/profile"
                        className="inline-flex w-full items-center justify-center rounded-xl bg-zinc-800 px-4 py-2.5 text-xs font-semibold text-white transition hover:bg-zinc-700"
                    >
                        Manage Profile, Services &amp; Gallery
                    </Link>
                </div>
            </section>
        </AppShell>
    );
}
