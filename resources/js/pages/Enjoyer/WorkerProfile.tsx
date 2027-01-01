import { Link, useForm } from '@inertiajs/react';
import { type FormEvent, useEffect, useState } from 'react';

import { SafetyActions } from '@/components/SafetyActions';
import { ServiceBundlePicker } from '@/components/ServiceBundlePicker';
import { formatKes } from '@/lib/format';
import type { DiscoveredWorkerProfile, PokeEligibility, WorkerAvailability } from '@/types/mpoko';

interface Props {
    worker: DiscoveredWorkerProfile;
    pokeEligibility: PokeEligibility;
    backToScanUrl: string;
}

const availabilityBadge: Record<WorkerAvailability, { label: string; className: string; dotClassName: string }> = {
    offline: {
        label: 'Offline',
        className: 'border-zinc-700 bg-zinc-800/80 text-zinc-300',
        dotClassName: 'bg-zinc-400',
    },
    online: {
        label: 'Online',
        className: 'border-emerald-500/30 bg-emerald-500/10 text-emerald-200',
        dotClassName: 'bg-emerald-400',
    },
    busy: {
        label: 'Busy',
        className: 'border-rose-500/30 bg-rose-500/10 text-rose-200',
        dotClassName: 'bg-rose-400',
    },
};

function formatRatingDate(iso: string): string {
    const date = new Date(iso);
    if (Number.isNaN(date.getTime())) {
        return '';
    }

    return date.toLocaleDateString('en-KE', {
        month: 'short',
        day: 'numeric',
        year: 'numeric',
    });
}

function getDisplayInitials(displayName: string): string {
    const parts = displayName.trim().split(/\s+/).filter(Boolean);
    if (parts.length === 0) {
        return '?';
    }
    if (parts.length === 1) {
        return parts[0].slice(0, 2).toUpperCase();
    }
    return `${parts[0][0] ?? ''}${parts[1][0] ?? ''}`.toUpperCase();
}

export default function WorkerProfile({ worker, pokeEligibility, backToScanUrl }: Props) {
    const [selectedServiceIds, setSelectedServiceIds] = useState<number[]>([]);
    const [pokeModalOpen, setPokeModalOpen] = useState(false);
    const [lightboxIndex, setLightboxIndex] = useState<number | null>(null);

    const availability = availabilityBadge[worker.availability];
    const coverPhotoIndex = Math.max(
        0,
        worker.gallery_photos.findIndex((photo) => photo.is_cover),
    );
    const coverPhoto = worker.gallery_photos[coverPhotoIndex] ?? null;
    const lightboxPhoto = lightboxIndex !== null ? (worker.gallery_photos[lightboxIndex] ?? null) : null;

    const pokeForm = useForm<{ service_ids: number[]; note: string }>({
        service_ids: [],
        note: '',
    });

    const pokeErrors = pokeForm.errors as Partial<Record<'service_ids' | 'note' | 'poke', string>>;
    const hasPokeErrors = Boolean(pokeErrors.poke || pokeErrors.service_ids || pokeErrors.note);

    useEffect(() => {
        setSelectedServiceIds([]);
        setPokeModalOpen(false);
        setLightboxIndex(null);
    }, [worker.worker_id]);

    useEffect(() => {
        if (hasPokeErrors && pokeEligibility.can_poke) {
            setPokeModalOpen(true);
        }
    }, [hasPokeErrors, pokeEligibility.can_poke]);

    useEffect(() => {
        if (!pokeModalOpen && lightboxIndex === null) {
            return;
        }

        const handleKeyDown = (event: KeyboardEvent) => {
            if (event.key === 'Escape') {
                if (lightboxIndex !== null) {
                    setLightboxIndex(null);
                } else if (pokeModalOpen && !pokeForm.processing) {
                    setPokeModalOpen(false);
                }
                return;
            }

            if (lightboxIndex !== null && worker.gallery_photos.length > 1) {
                if (event.key === 'ArrowRight') {
                    setLightboxIndex((current) =>
                        current === null ? 0 : (current + 1) % worker.gallery_photos.length,
                    );
                } else if (event.key === 'ArrowLeft') {
                    setLightboxIndex((current) =>
                        current === null
                            ? 0
                            : (current - 1 + worker.gallery_photos.length) % worker.gallery_photos.length,
                    );
                }
            }
        };

        window.addEventListener('keydown', handleKeyDown);
        return () => {
            window.removeEventListener('keydown', handleKeyDown);
        };
    }, [lightboxIndex, pokeModalOpen, pokeForm.processing, worker.gallery_photos.length]);

    const selectedServices = worker.services.filter((service) => selectedServiceIds.includes(service.service_id));
    const selectedTotalKes = selectedServices.reduce((sum, service) => sum + service.rate_kes, 0);

    const toggleService = (serviceId: number) => {
        setSelectedServiceIds((current) =>
            current.includes(serviceId) ? current.filter((id) => id !== serviceId) : [...current, serviceId],
        );
    };

    const handleSendPoke = (event: FormEvent) => {
        event.preventDefault();
        const orderedServiceIds = selectedServices.map((service) => service.service_id);
        pokeForm.transform((data) => ({
            service_ids: orderedServiceIds,
            note: data.note,
        }));
        pokeForm.post(`/workers/${worker.worker_id}/pokes`, {
            preserveScroll: true,
        });
    };

    const hasRatings = worker.rating_count > 0 && worker.rating_average !== null;
    const showStickyPokeBar =
        selectedServices.length > 0 && pokeEligibility.can_poke && !pokeModalOpen && lightboxIndex === null;

    return (
        <>
            <div className="flex items-center justify-between gap-2">
                <Link
                    key={backToScanUrl}
                    href={backToScanUrl}
                    prefetch="mount"
                    cacheFor={['15s', '60s']}
                    className="inline-flex min-h-[36px] items-center gap-1.5 rounded-lg border border-zinc-800 bg-zinc-900 px-3 py-1.5 text-xs font-medium text-zinc-200 transition hover:border-zinc-700 hover:text-white"
                >
                    &larr; Back to Scan
                </Link>

                <div className="flex items-center gap-1.5">
                    {worker.distance_label && (
                        <span className="rounded-full border border-zinc-800 bg-zinc-900 px-2.5 py-1 text-[11px] font-medium text-zinc-300">
                            {worker.distance_label}
                        </span>
                    )}
                    <span
                        className={`inline-flex items-center gap-1.5 rounded-full border px-2.5 py-1 text-xs font-medium ${availability.className}`}
                    >
                        <span aria-hidden="true" className={`h-1.5 w-1.5 rounded-full ${availability.dotClassName}`} />
                        <span>{availability.label}</span>
                    </span>
                </div>
            </div>

            <section
                aria-label="Profile overview"
                className="overflow-hidden rounded-2xl border border-zinc-800/80 bg-zinc-900/60"
            >
                <div className="flex items-center gap-3 p-3.5">
                    {coverPhoto ? (
                        <button
                            type="button"
                            onClick={() => setLightboxIndex(coverPhotoIndex)}
                            aria-label={`Expand ${worker.display_name} cover photo`}
                            className="relative h-16 w-16 shrink-0 cursor-pointer overflow-hidden rounded-xl border border-zinc-800 bg-zinc-950 transition hover:border-rose-500/60 focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-rose-400"
                        >
                            <img
                                src={coverPhoto.url}
                                alt={`${worker.display_name} cover photo`}
                                className="h-full w-full object-cover"
                            />
                            {worker.availability === 'online' && (
                                <span
                                    aria-hidden="true"
                                    className="absolute right-1 bottom-1 h-2.5 w-2.5 rounded-full border-2 border-zinc-950 bg-emerald-400"
                                />
                            )}
                        </button>
                    ) : (
                        <div className="relative flex h-16 w-16 shrink-0 items-center justify-center rounded-xl border border-zinc-800 bg-zinc-950 text-sm font-bold text-rose-200">
                            {getDisplayInitials(worker.display_name)}
                            {worker.availability === 'online' && (
                                <span
                                    aria-hidden="true"
                                    className="absolute right-1 bottom-1 h-2.5 w-2.5 rounded-full border-2 border-zinc-950 bg-emerald-400"
                                />
                            )}
                        </div>
                    )}

                    <div className="min-w-0 flex-1 space-y-1.5">
                        <div className="flex flex-wrap items-center gap-1.5">
                            <h1 className="truncate text-lg leading-tight font-semibold tracking-tight text-white">
                                {worker.display_name}
                                {worker.age > 0 ? `, ${worker.age}` : ''}
                            </h1>
                            <span className="shrink-0 rounded-full border border-emerald-500/30 bg-emerald-500/10 px-2 py-0.5 text-[10px] font-medium text-emerald-200">
                                Verified 18+
                            </span>
                        </div>

                        <div className="flex flex-wrap items-center gap-1.5">
                            {hasRatings ? (
                                <a
                                    href="#worker-ratings"
                                    className="inline-flex items-center gap-1 rounded-full border border-amber-400/35 bg-amber-400/12 px-2.5 py-0.5 text-xs font-semibold text-amber-200 transition hover:bg-amber-400/20"
                                >
                                    <span aria-hidden="true">&#9733;</span>
                                    <span>{worker.rating_average!.toFixed(1)}</span>
                                    <span className="font-normal text-amber-200/80">
                                        ({worker.rating_count} {worker.rating_count === 1 ? 'Rating' : 'Ratings'})
                                    </span>
                                </a>
                            ) : (
                                <span className="inline-flex items-center gap-1 rounded-full border border-zinc-700/80 bg-zinc-950/80 px-2.5 py-0.5 text-[11px] font-medium text-zinc-300">
                                    <span aria-hidden="true" className="text-zinc-500">
                                        &#9733;
                                    </span>
                                    <span>No Ratings yet</span>
                                </span>
                            )}
                        </div>
                    </div>

                    <div className="shrink-0">
                        {pokeEligibility.can_poke ? (
                            <button
                                type="button"
                                onClick={() => setPokeModalOpen(true)}
                                className="inline-flex min-h-[44px] cursor-pointer items-center gap-1.5 rounded-xl bg-rose-500 px-3.5 py-2 text-sm font-semibold text-white shadow-lg shadow-rose-500/20 transition hover:bg-rose-400 focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-rose-300"
                            >
                                <svg
                                    viewBox="0 0 24 24"
                                    fill="currentColor"
                                    aria-hidden="true"
                                    className="h-4 w-4 shrink-0"
                                >
                                    <path d="M13 2 4.5 13.5H12L11 22l8.5-11.5H12L13 2Z" />
                                </svg>
                                <span>Poke</span>
                                {selectedServices.length > 0 && (
                                    <span className="inline-flex h-5 min-w-5 items-center justify-center rounded-full bg-white/20 px-1.5 text-[11px] font-bold text-white">
                                        {selectedServices.length}
                                    </span>
                                )}
                            </button>
                        ) : pokeEligibility.existing_conversation_id !== null ? (
                            <Link
                                href={`/conversations/${pokeEligibility.existing_conversation_id}`}
                                prefetch={['hover', 'click']}
                                cacheFor={['10s', '30s']}
                                className="inline-flex min-h-[44px] items-center justify-center rounded-xl bg-rose-500 px-3.5 py-2 text-xs font-semibold text-white transition hover:bg-rose-400"
                            >
                                Open Chat
                            </Link>
                        ) : pokeEligibility.pending_poke_id !== null ? (
                            <Link
                                href="/pokes"
                                prefetch={['hover', 'click']}
                                cacheFor={['10s', '30s']}
                                className="inline-flex min-h-[44px] items-center justify-center rounded-xl border border-amber-400/40 bg-amber-400/10 px-3 py-2 text-xs font-semibold text-amber-200 transition hover:bg-amber-400/20"
                            >
                                Pending Poke
                            </Link>
                        ) : pokeEligibility.code === 'decline_cooldown' ? (
                            <span className="inline-flex min-h-[38px] items-center justify-center rounded-xl border border-zinc-700 bg-zinc-950/80 px-3 py-1.5 text-xs font-medium text-zinc-400">
                                Cooldown
                            </span>
                        ) : null}
                    </div>
                </div>

                {!pokeEligibility.can_poke && (
                    <div
                        className={`flex flex-wrap items-center justify-between gap-2 border-t px-3.5 py-2.5 text-xs ${
                            pokeEligibility.existing_conversation_id !== null
                                ? 'border-emerald-500/25 bg-emerald-500/10 text-emerald-200'
                                : pokeEligibility.pending_poke_id !== null
                                  ? 'border-amber-500/25 bg-amber-500/10 text-amber-100/90'
                                  : 'border-zinc-800 bg-zinc-950/70 text-zinc-400'
                        }`}
                    >
                        <p className="min-w-0 flex-1 leading-5">{pokeEligibility.reason}</p>
                        {pokeEligibility.existing_conversation_id !== null && (
                            <Link
                                href={`/conversations/${pokeEligibility.existing_conversation_id}`}
                                prefetch={['hover', 'click']}
                                cacheFor={['10s', '30s']}
                                className="shrink-0 font-semibold text-emerald-200 underline underline-offset-4 hover:text-white"
                            >
                                Open Conversation
                            </Link>
                        )}
                        {pokeEligibility.pending_poke_id !== null && (
                            <Link
                                href="/pokes"
                                prefetch={['hover', 'click']}
                                cacheFor={['10s', '30s']}
                                className="shrink-0 font-semibold text-amber-200 underline underline-offset-4 hover:text-white"
                            >
                                Manage in Pokes
                            </Link>
                        )}
                    </div>
                )}

                {worker.gallery_photos.length > 0 && (
                    <div className="border-t border-zinc-800/80 bg-zinc-950/60 px-3.5 py-2.5">
                        <div className="mb-2 flex items-center justify-between text-[11px]">
                            <span className="font-medium tracking-wide text-zinc-400 uppercase">
                                Gallery ({worker.gallery_photos.length})
                            </span>
                            <span className="text-zinc-500">Tap photo to expand</span>
                        </div>
                        <div className="flex snap-x snap-mandatory gap-2 overflow-x-auto pb-0.5">
                            {worker.gallery_photos.map((photo, index) => (
                                <button
                                    key={photo.id}
                                    type="button"
                                    onClick={() => setLightboxIndex(index)}
                                    aria-label={`View Gallery photo ${index + 1}`}
                                    className="group relative h-24 w-24 shrink-0 cursor-pointer snap-start overflow-hidden rounded-xl border border-zinc-800 bg-zinc-900 transition hover:border-rose-500/60 focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-rose-400 sm:h-28 sm:w-28"
                                >
                                    <img
                                        src={photo.url}
                                        alt={`${worker.display_name} Gallery photo ${index + 1}`}
                                        className="h-full w-full object-cover transition duration-200 group-hover:scale-105"
                                    />
                                </button>
                            ))}
                        </div>
                    </div>
                )}
            </section>

            <section
                aria-label="Services and Listed KES Rates"
                className="rounded-2xl border border-zinc-800/80 bg-zinc-900/60 p-4"
            >
                <div className="space-y-1">
                    <h2 className="text-sm font-semibold text-white">Services &amp; Listed KES Rates</h2>
                    <p className="text-xs leading-5 text-zinc-400">
                        Select Services to build a Service Bundle for your Poke. Listed Rates are starting points for
                        negotiation in a Conversation; payment is settled off-platform.
                    </p>
                </div>

                {worker.services.length === 0 ? (
                    <p className="mt-3 text-xs text-zinc-400">No active Services listed right now.</p>
                ) : (
                    <>
                        <div
                            aria-live="polite"
                            className={`mt-3 flex flex-wrap items-center justify-between gap-2 rounded-xl border px-3.5 py-2.5 transition ${
                                selectedServices.length > 0
                                    ? 'border-rose-500/40 bg-rose-500/10'
                                    : 'border-zinc-800 bg-zinc-950/70'
                            }`}
                        >
                            <div>
                                <p className="text-[11px] font-medium tracking-wide text-zinc-400 uppercase">
                                    Service Bundle Total
                                </p>
                                <p className="mt-0.5 text-xs text-zinc-200">
                                    {selectedServices.length === 0
                                        ? 'No Services selected'
                                        : `${selectedServices.length} ${selectedServices.length === 1 ? 'Service' : 'Services'} selected`}
                                </p>
                            </div>
                            <div className="flex items-center gap-2">
                                <span
                                    className={`text-sm font-semibold ${
                                        selectedServices.length > 0 ? 'text-rose-200' : 'text-zinc-400'
                                    }`}
                                >
                                    {formatKes(selectedTotalKes)}
                                </span>
                                {selectedServices.length > 0 && !pokeEligibility.can_poke && (
                                    <button
                                        type="button"
                                        onClick={() => setSelectedServiceIds([])}
                                        className="cursor-pointer rounded-lg border border-zinc-700 bg-zinc-950 px-2.5 py-1 text-xs font-medium text-zinc-200 transition hover:border-zinc-600 hover:text-white"
                                    >
                                        Clear
                                    </button>
                                )}
                            </div>
                        </div>

                        <ServiceBundlePicker
                            options={worker.services.map((service) => ({
                                id: service.service_id,
                                name: service.name,
                                rateKes: service.rate_kes,
                                note: service.note,
                            }))}
                            selectedIds={selectedServiceIds}
                            onToggle={toggleService}
                            compact
                            className="mt-3"
                        />
                    </>
                )}
            </section>

            {worker.bio.trim() !== '' && (
                <section className="rounded-2xl border border-zinc-800/80 bg-zinc-900/60 p-4">
                    <h2 className="text-xs font-semibold tracking-wide text-zinc-400 uppercase">About</h2>
                    <p className="mt-1.5 text-sm leading-6 whitespace-pre-line text-zinc-200">{worker.bio}</p>
                </section>
            )}

            <section id="worker-ratings" className="space-y-3 rounded-2xl border border-zinc-800/80 bg-zinc-900/60 p-4">
                <div className="flex items-center justify-between gap-2">
                    <h2 className="text-sm font-semibold text-white">Ratings</h2>
                    {hasRatings && (
                        <span className="rounded-full border border-amber-400/30 bg-amber-400/10 px-2.5 py-0.5 text-xs font-semibold text-amber-200">
                            &#9733; {worker.rating_average!.toFixed(1)} ({worker.rating_count}{' '}
                            {worker.rating_count === 1 ? 'Rating' : 'Ratings'})
                        </span>
                    )}
                </div>

                {!hasRatings ? (
                    <p className="text-xs leading-5 text-zinc-400">
                        No Ratings yet. Verified Ratings appear here after completed Link-Ups.
                    </p>
                ) : (
                    <ul className="space-y-2.5">
                        {worker.ratings.map((rating) => (
                            <li
                                key={rating.id}
                                className="space-y-1.5 rounded-xl border border-zinc-800 bg-zinc-950/80 p-3"
                            >
                                <div className="flex items-center justify-between gap-2">
                                    <span className="text-xs font-semibold text-white">
                                        {rating.rater_display_name}
                                    </span>
                                    <div className="flex items-center gap-2">
                                        <span className="text-xs font-semibold text-amber-300">
                                            &#9733; {rating.score}/5
                                        </span>
                                        <span className="text-[11px] text-zinc-500">
                                            {formatRatingDate(rating.created_at)}
                                        </span>
                                    </div>
                                </div>
                                {rating.comment.trim() !== '' && (
                                    <p className="text-xs leading-5 whitespace-pre-line text-zinc-300">
                                        {rating.comment}
                                    </p>
                                )}
                            </li>
                        ))}
                    </ul>
                )}
            </section>

            <section
                className={`flex items-center justify-between gap-2 rounded-2xl border border-zinc-800/80 bg-zinc-900/60 px-4 py-3 ${
                    showStickyPokeBar ? 'mb-20' : ''
                }`}
            >
                <span className="text-xs font-medium text-zinc-400">Safety controls</span>
                <SafetyActions targetUserId={worker.worker_id} targetDisplayName={worker.display_name} compact />
            </section>

            {showStickyPokeBar && (
                <div
                    role="region"
                    aria-label="Selected Service Bundle"
                    className="mpoko-sticky-bar-enter fixed inset-x-0 bottom-0 z-30 border-t border-zinc-800/90 bg-zinc-950/95 pb-[env(safe-area-inset-bottom)] shadow-2xl shadow-black/70 backdrop-blur"
                >
                    <div className="mx-auto flex w-full max-w-lg items-center justify-between gap-3 px-4 py-2.5">
                        <div className="min-w-0">
                            <p className="text-[11px] font-medium text-zinc-400">
                                {selectedServices.length} {selectedServices.length === 1 ? 'Service' : 'Services'}
                            </p>
                            <p className="truncate text-sm font-semibold text-white">{formatKes(selectedTotalKes)}</p>
                        </div>

                        <div className="flex shrink-0 items-center gap-2">
                            <button
                                type="button"
                                onClick={() => setSelectedServiceIds([])}
                                className="min-h-[42px] cursor-pointer rounded-xl border border-zinc-700 bg-zinc-900 px-3 py-2 text-xs font-medium text-zinc-200 transition hover:border-zinc-600 hover:text-white"
                            >
                                Clear
                            </button>
                            <button
                                type="button"
                                onClick={() => setPokeModalOpen(true)}
                                className="inline-flex min-h-[42px] cursor-pointer items-center gap-1.5 rounded-xl bg-rose-500 px-4 py-2 text-sm font-semibold text-white shadow-lg shadow-rose-500/20 transition hover:bg-rose-400 focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-rose-300"
                            >
                                <svg
                                    viewBox="0 0 24 24"
                                    fill="currentColor"
                                    aria-hidden="true"
                                    className="h-4 w-4 shrink-0"
                                >
                                    <path d="M13 2 4.5 13.5H12L11 22l8.5-11.5H12L13 2Z" />
                                </svg>
                                <span>Poke</span>
                                <span className="inline-flex h-5 min-w-5 items-center justify-center rounded-full bg-white/20 px-1.5 text-[11px] font-bold text-white">
                                    {selectedServices.length}
                                </span>
                            </button>
                        </div>
                    </div>
                </div>
            )}

            {pokeModalOpen && pokeEligibility.can_poke && (
                <div
                    role="dialog"
                    aria-modal="true"
                    aria-labelledby="poke-modal-title"
                    onClick={(event) => {
                        if (event.target === event.currentTarget && !pokeForm.processing) {
                            setPokeModalOpen(false);
                        }
                    }}
                    className="fixed inset-0 z-50 flex items-end justify-center bg-zinc-950/80 p-4 backdrop-blur-sm sm:items-center"
                >
                    <form
                        onSubmit={handleSendPoke}
                        className="flex max-h-[90dvh] w-full max-w-md flex-col overflow-hidden rounded-2xl border border-zinc-800 bg-zinc-900 shadow-2xl"
                    >
                        <div className="flex-1 space-y-4 overflow-y-auto p-5 pb-3">
                            <div className="flex items-start justify-between gap-3">
                                <div className="space-y-1">
                                    <h2 id="poke-modal-title" className="text-base font-semibold text-white">
                                        Poke {worker.display_name}
                                    </h2>
                                    <p className="text-xs leading-5 text-zinc-400">
                                        Conversations open only after a Sex Worker accepts your Poke. Pokes expire after
                                        30 minutes if unanswered.
                                    </p>
                                </div>
                                <button
                                    type="button"
                                    aria-label="Close Poke dialog"
                                    disabled={pokeForm.processing}
                                    onClick={() => setPokeModalOpen(false)}
                                    className="inline-flex h-8 w-8 shrink-0 cursor-pointer items-center justify-center rounded-lg border border-zinc-800 bg-zinc-950 text-zinc-400 transition hover:border-zinc-700 hover:text-white disabled:opacity-50"
                                >
                                    <svg
                                        viewBox="0 0 20 20"
                                        fill="none"
                                        aria-hidden="true"
                                        className="h-4 w-4"
                                        stroke="currentColor"
                                        strokeWidth={2}
                                    >
                                        <path strokeLinecap="round" strokeLinejoin="round" d="M5 5l10 10M15 5L5 15" />
                                    </svg>
                                </button>
                            </div>

                            {pokeErrors.poke && (
                                <p
                                    role="alert"
                                    className="rounded-lg border border-rose-500/30 bg-rose-500/10 px-3 py-2 text-xs text-rose-200"
                                >
                                    {pokeErrors.poke}
                                </p>
                            )}

                            <div className="space-y-2.5 rounded-xl border border-zinc-800 bg-zinc-950/80 p-3">
                                <div className="flex items-start justify-between gap-2">
                                    <div className="min-w-0 space-y-0.5">
                                        <span className="block text-[11px] font-medium tracking-wide text-zinc-400 uppercase">
                                            Attached Service Bundle (optional)
                                        </span>
                                        {selectedServices.length > 0 ? (
                                            <p className="text-xs leading-5 text-zinc-200">
                                                {selectedServices.map((service) => service.name).join(' + ')}
                                            </p>
                                        ) : (
                                            <p className="text-xs font-medium text-zinc-200">
                                                General Poke &mdash; no Services selected
                                            </p>
                                        )}
                                    </div>
                                    {selectedServices.length > 0 && (
                                        <div className="flex shrink-0 items-center gap-2">
                                            <span className="text-xs font-semibold text-rose-300">
                                                {formatKes(selectedTotalKes)}
                                            </span>
                                            <button
                                                type="button"
                                                onClick={() => setSelectedServiceIds([])}
                                                className="cursor-pointer rounded-md border border-zinc-700 bg-zinc-900 px-2 py-0.5 text-[11px] font-medium text-zinc-300 transition hover:border-zinc-600 hover:text-white"
                                            >
                                                Clear
                                            </button>
                                        </div>
                                    )}
                                </div>

                                {worker.services.length > 0 && (
                                    <div className="max-h-44 overflow-y-auto pr-0.5">
                                        <ServiceBundlePicker
                                            options={worker.services.map((service) => ({
                                                id: service.service_id,
                                                name: service.name,
                                                rateKes: service.rate_kes,
                                            }))}
                                            selectedIds={selectedServiceIds}
                                            onToggle={toggleService}
                                            ariaLabel="Select Services for Poke"
                                            compact
                                        />
                                    </div>
                                )}

                                {pokeErrors.service_ids && (
                                    <p role="alert" className="text-xs text-rose-300">
                                        {pokeErrors.service_ids}
                                    </p>
                                )}
                            </div>

                            <div className="space-y-1.5">
                                <div className="flex items-center justify-between">
                                    <label htmlFor="poke-note" className="block text-xs font-medium text-zinc-300">
                                        Short note (optional)
                                    </label>
                                    <span className="text-[11px] text-zinc-500">{pokeForm.data.note.length}/200</span>
                                </div>
                                <textarea
                                    id="poke-note"
                                    rows={2}
                                    maxLength={200}
                                    value={pokeForm.data.note}
                                    onChange={(e) => pokeForm.setData('note', e.target.value)}
                                    placeholder="Introduce yourself briefly or share preferred timing..."
                                    className="w-full rounded-xl border border-zinc-800 bg-zinc-950 px-3 py-2 text-sm text-zinc-100 placeholder:text-zinc-500 focus:border-rose-500 focus:outline-none"
                                />
                                {pokeErrors.note && <p className="text-xs text-rose-300">{pokeErrors.note}</p>}
                            </div>
                        </div>

                        <div className="flex items-center gap-2 border-t border-zinc-800/80 bg-zinc-900 px-5 py-3.5">
                            <button
                                type="button"
                                disabled={pokeForm.processing}
                                onClick={() => setPokeModalOpen(false)}
                                className="min-h-[44px] cursor-pointer rounded-xl border border-zinc-700 bg-zinc-950 px-4 py-2.5 text-xs font-medium text-zinc-200 transition hover:border-zinc-600 hover:text-white disabled:opacity-50"
                            >
                                Cancel
                            </button>
                            <button
                                type="submit"
                                disabled={pokeForm.processing}
                                className="min-h-[44px] flex-1 cursor-pointer rounded-xl bg-rose-500 px-4 py-2.5 text-sm font-semibold text-white transition hover:bg-rose-400 disabled:cursor-not-allowed disabled:opacity-50"
                            >
                                {pokeForm.processing ? 'Sending Poke...' : 'Send a Poke'}
                            </button>
                        </div>
                    </form>
                </div>
            )}

            {lightboxPhoto !== null && lightboxIndex !== null && (
                <div
                    role="dialog"
                    aria-modal="true"
                    aria-label={`${worker.display_name} Gallery viewer`}
                    onClick={(event) => {
                        if (event.target === event.currentTarget) {
                            setLightboxIndex(null);
                        }
                    }}
                    className="fixed inset-0 z-50 flex flex-col items-center justify-center bg-zinc-950/92 p-4 backdrop-blur-sm"
                >
                    <div className="w-full max-w-lg space-y-3">
                        <div className="flex items-center justify-between gap-2">
                            <span className="text-xs font-medium text-zinc-300">
                                {worker.display_name} &middot; {lightboxIndex + 1} / {worker.gallery_photos.length}
                            </span>
                            <button
                                type="button"
                                aria-label="Close Gallery"
                                onClick={() => setLightboxIndex(null)}
                                className="inline-flex h-9 w-9 cursor-pointer items-center justify-center rounded-xl border border-zinc-700 bg-zinc-900 text-zinc-200 transition hover:border-zinc-600 hover:text-white"
                            >
                                <svg
                                    viewBox="0 0 20 20"
                                    fill="none"
                                    aria-hidden="true"
                                    className="h-4 w-4"
                                    stroke="currentColor"
                                    strokeWidth={2}
                                >
                                    <path strokeLinecap="round" strokeLinejoin="round" d="M5 5l10 10M15 5L5 15" />
                                </svg>
                            </button>
                        </div>

                        <div className="relative overflow-hidden rounded-2xl border border-zinc-800 bg-zinc-950">
                            <img
                                src={lightboxPhoto.url}
                                alt={`${worker.display_name} Gallery photo ${lightboxIndex + 1} full view`}
                                className="max-h-[70vh] w-full object-contain"
                            />

                            {worker.gallery_photos.length > 1 && (
                                <>
                                    <button
                                        type="button"
                                        aria-label="Previous Gallery photo"
                                        onClick={() =>
                                            setLightboxIndex(
                                                (lightboxIndex - 1 + worker.gallery_photos.length) %
                                                    worker.gallery_photos.length,
                                            )
                                        }
                                        className="absolute top-1/2 left-2.5 inline-flex h-10 w-10 -translate-y-1/2 cursor-pointer items-center justify-center rounded-full border border-zinc-700/90 bg-zinc-950/85 text-white transition hover:bg-zinc-900"
                                    >
                                        &larr;
                                    </button>
                                    <button
                                        type="button"
                                        aria-label="Next Gallery photo"
                                        onClick={() =>
                                            setLightboxIndex((lightboxIndex + 1) % worker.gallery_photos.length)
                                        }
                                        className="absolute top-1/2 right-2.5 inline-flex h-10 w-10 -translate-y-1/2 cursor-pointer items-center justify-center rounded-full border border-zinc-700/90 bg-zinc-950/85 text-white transition hover:bg-zinc-900"
                                    >
                                        &rarr;
                                    </button>
                                </>
                            )}
                        </div>

                        {worker.gallery_photos.length > 1 && (
                            <div className="flex justify-center gap-2 overflow-x-auto py-1">
                                {worker.gallery_photos.map((photo, index) => (
                                    <button
                                        key={photo.id}
                                        type="button"
                                        onClick={() => setLightboxIndex(index)}
                                        aria-label={`Select Gallery photo ${index + 1}`}
                                        className={`h-12 w-12 shrink-0 cursor-pointer overflow-hidden rounded-lg border transition ${
                                            index === lightboxIndex
                                                ? 'border-rose-500 ring-2 ring-rose-500/40'
                                                : 'border-zinc-800 opacity-60 hover:opacity-100'
                                        }`}
                                    >
                                        <img
                                            src={photo.url}
                                            alt=""
                                            aria-hidden="true"
                                            className="h-full w-full object-cover"
                                        />
                                    </button>
                                ))}
                            </div>
                        )}
                    </div>
                </div>
            )}
        </>
    );
}
