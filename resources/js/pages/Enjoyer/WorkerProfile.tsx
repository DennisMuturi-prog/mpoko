import { Link, useForm } from '@inertiajs/react';
import { type FormEvent, useEffect, useState } from 'react';

import { SafetyActions } from '@/components/SafetyActions';
import { AppShell } from '@/layouts/AppShell';
import { formatKes } from '@/lib/format';
import type { DiscoveredWorkerProfile, PokeEligibility, WorkerAvailability } from '@/types/mpoko';

interface Props {
    worker: DiscoveredWorkerProfile;
    pokeEligibility: PokeEligibility;
    backToScanUrl: string;
}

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

export default function WorkerProfile({ worker, pokeEligibility, backToScanUrl }: Props) {
    const [activePhotoIndex, setActivePhotoIndex] = useState(0);
    const [selectedServiceIds, setSelectedServiceIds] = useState<number[]>([]);
    const activePhoto = worker.gallery_photos[activePhotoIndex] ?? worker.gallery_photos[0] ?? null;
    const availability = availabilityBadge[worker.availability];

    useEffect(() => {
        setSelectedServiceIds([]);
        setActivePhotoIndex(0);
    }, [worker.worker_id]);

    const selectedServices = worker.services.filter((service) => selectedServiceIds.includes(service.service_id));
    const selectedTotalKes = selectedServices.reduce((sum, service) => sum + service.rate_kes, 0);

    const toggleService = (serviceId: number) => {
        setSelectedServiceIds((current) =>
            current.includes(serviceId) ? current.filter((id) => id !== serviceId) : [...current, serviceId],
        );
    };

    const pokeForm = useForm<{ service_ids: number[]; note: string }>({
        service_ids: [],
        note: '',
    });

    const pokeErrors = pokeForm.errors as Partial<Record<'service_ids' | 'note' | 'poke', string>>;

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

    return (
        <AppShell title={worker.display_name}>
            <div className="flex items-center justify-between gap-2">
                <Link
                    href={backToScanUrl}
                    className="inline-flex items-center gap-1.5 rounded-lg border border-zinc-800 bg-zinc-900 px-3 py-1.5 text-xs font-medium text-zinc-200 transition hover:border-zinc-700 hover:text-white"
                >
                    &larr; Back to Scan
                </Link>
                <span className={`rounded-full border px-2.5 py-1 text-xs font-medium ${availability.className}`}>
                    {availability.label}
                </span>
            </div>

            <section className="overflow-hidden rounded-2xl border border-zinc-800/80 bg-zinc-900/60">
                <div className="relative aspect-[4/3] w-full bg-zinc-950">
                    {activePhoto ? (
                        <img
                            src={activePhoto.url}
                            alt={`${worker.display_name} Gallery photo ${activePhotoIndex + 1}`}
                            className="h-full w-full object-cover"
                        />
                    ) : (
                        <div className="flex h-full w-full items-center justify-center text-xs text-zinc-500">
                            No Gallery photos available
                        </div>
                    )}

                    {worker.distance_label && (
                        <span className="absolute top-3 right-3 rounded-full border border-zinc-700/80 bg-zinc-950/90 px-2.5 py-1 text-xs font-medium text-zinc-100 backdrop-blur">
                            {worker.distance_label}
                        </span>
                    )}
                </div>

                {worker.gallery_photos.length > 1 && (
                    <div className="grid grid-cols-5 gap-2 border-t border-zinc-800 bg-zinc-950/70 p-2.5">
                        {worker.gallery_photos.map((photo, index) => (
                            <button
                                key={photo.id}
                                type="button"
                                onClick={() => setActivePhotoIndex(index)}
                                aria-label={`View Gallery photo ${index + 1}`}
                                className={`overflow-hidden rounded-lg border transition ${
                                    index === activePhotoIndex
                                        ? 'border-rose-500 ring-2 ring-rose-500/40'
                                        : 'border-zinc-800 opacity-75 hover:opacity-100'
                                }`}
                            >
                                <img
                                    src={photo.url}
                                    alt={`${worker.display_name} thumbnail ${index + 1}`}
                                    className="aspect-square w-full object-cover"
                                />
                            </button>
                        ))}
                    </div>
                )}

                <div className="space-y-3 p-4">
                    <div>
                        <div className="flex flex-wrap items-center gap-2">
                            <h1 className="text-xl font-semibold tracking-tight text-white">
                                {worker.display_name}
                                {worker.age > 0 ? `, ${worker.age}` : ''}
                            </h1>
                            <span className="rounded-full border border-emerald-500/30 bg-emerald-500/10 px-2 py-0.5 text-[11px] font-medium text-emerald-200">
                                Verified 18+
                            </span>
                        </div>
                        <p className="mt-1 text-xs text-zinc-400">
                            {worker.rating_count > 0 && worker.rating_average !== null
                                ? `★ ${worker.rating_average.toFixed(1)} average across ${worker.rating_count} ${worker.rating_count === 1 ? 'Rating' : 'Ratings'}`
                                : 'No Ratings yet — Ratings are shared mutually after completed Link-Ups.'}
                        </p>
                    </div>

                    {worker.bio.trim() !== '' && (
                        <div className="border-t border-zinc-800 pt-3">
                            <h2 className="text-xs font-medium tracking-wide text-zinc-400 uppercase">About</h2>
                            <p className="mt-1.5 text-sm leading-6 whitespace-pre-line text-zinc-200">{worker.bio}</p>
                        </div>
                    )}

                    <div className="flex items-center justify-between gap-2 border-t border-zinc-800 pt-3">
                        <span className="text-[11px] font-medium text-zinc-500">Safety controls</span>
                        <SafetyActions
                            targetUserId={worker.worker_id}
                            targetDisplayName={worker.display_name}
                            compact
                        />
                    </div>
                </div>
            </section>

            <section className="rounded-2xl border border-zinc-800/80 bg-zinc-900/60 p-4">
                <div className="space-y-1">
                    <h2 className="text-sm font-semibold text-white">Services &amp; Listed KES Rates</h2>
                    <p className="text-xs leading-5 text-zinc-400">
                        Select Services to build a Service Bundle and see the calculated KES total. Listed Rates are
                        starting points for negotiation in a Conversation. Payment is settled off-platform.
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
                            <div className="flex items-center gap-2.5">
                                <span
                                    className={`text-sm font-semibold ${
                                        selectedServices.length > 0 ? 'text-rose-200' : 'text-zinc-400'
                                    }`}
                                >
                                    {formatKes(selectedTotalKes)}
                                </span>
                                {selectedServices.length > 0 && (
                                    <button
                                        type="button"
                                        onClick={() => setSelectedServiceIds([])}
                                        className="rounded-lg border border-zinc-700 bg-zinc-950 px-2.5 py-1 text-xs font-medium text-zinc-200 transition hover:border-zinc-600 hover:text-white"
                                    >
                                        Clear
                                    </button>
                                )}
                            </div>
                        </div>

                        <ul className="mt-3 space-y-2.5">
                            {worker.services.map((service) => {
                                const isSelected = selectedServiceIds.includes(service.service_id);

                                return (
                                    <li key={service.service_id}>
                                        <button
                                            type="button"
                                            aria-pressed={isSelected}
                                            onClick={() => toggleService(service.service_id)}
                                            className={`w-full rounded-xl border p-3 text-left transition ${
                                                isSelected
                                                    ? 'border-rose-500/60 bg-rose-500/10 ring-1 ring-rose-500/30'
                                                    : 'border-zinc-800 bg-zinc-950/80 hover:border-zinc-700 hover:bg-zinc-950'
                                            }`}
                                        >
                                            <div className="flex items-center justify-between gap-3">
                                                <div className="flex min-w-0 items-center gap-2.5">
                                                    <span
                                                        aria-hidden="true"
                                                        className={`flex h-4 w-4 shrink-0 items-center justify-center rounded border transition ${
                                                            isSelected
                                                                ? 'border-rose-400 bg-rose-500 text-white'
                                                                : 'border-zinc-700 bg-zinc-900'
                                                        }`}
                                                    >
                                                        {isSelected && (
                                                            <svg
                                                                viewBox="0 0 12 12"
                                                                fill="none"
                                                                className="h-3 w-3"
                                                                stroke="currentColor"
                                                                strokeWidth={2}
                                                            >
                                                                <path
                                                                    strokeLinecap="round"
                                                                    strokeLinejoin="round"
                                                                    d="M2.5 6.25L5 8.75L9.5 3.5"
                                                                />
                                                            </svg>
                                                        )}
                                                    </span>
                                                    <span className="truncate text-sm font-medium text-white">
                                                        {service.name}
                                                    </span>
                                                </div>
                                                <span className="shrink-0 text-sm font-semibold text-rose-300">
                                                    {formatKes(service.rate_kes)}
                                                </span>
                                            </div>
                                            {service.note.trim() !== '' && (
                                                <p className="mt-1.5 pl-6.5 text-xs leading-5 text-zinc-400">
                                                    {service.note}
                                                </p>
                                            )}
                                        </button>
                                    </li>
                                );
                            })}
                        </ul>
                    </>
                )}
            </section>

            <section className="rounded-2xl border border-zinc-800/80 bg-zinc-900/60 p-4">
                <div className="space-y-1">
                    <h2 className="text-sm font-semibold text-white">Poke to Open a Conversation</h2>
                    <p className="text-xs leading-5 text-zinc-400">
                        Conversations open only after a Sex Worker accepts your Poke. Pokes expire automatically after
                        30 minutes if unanswered.
                    </p>
                </div>

                {pokeEligibility.existing_conversation_id !== null ? (
                    <div className="mt-3 space-y-3 rounded-xl border border-emerald-500/30 bg-emerald-500/10 p-3.5">
                        <p className="text-xs text-emerald-200">{pokeEligibility.reason}</p>
                        <Link
                            href={`/conversations/${pokeEligibility.existing_conversation_id}`}
                            className="inline-flex w-full items-center justify-center rounded-xl bg-rose-500 px-4 py-2.5 text-sm font-semibold text-white transition hover:bg-rose-400"
                        >
                            Open Conversation
                        </Link>
                    </div>
                ) : pokeEligibility.pending_poke_id !== null ? (
                    <div className="mt-3 space-y-3 rounded-xl border border-amber-500/30 bg-amber-500/10 p-3.5">
                        <div className="flex items-center justify-between gap-2">
                            <span className="rounded-full border border-amber-400/40 bg-amber-400/10 px-2.5 py-0.5 text-xs font-medium text-amber-200">
                                Pending Poke
                            </span>
                            <Link
                                href="/pokes"
                                className="text-xs font-medium text-amber-200 underline underline-offset-4 hover:text-white"
                            >
                                Manage in Pokes
                            </Link>
                        </div>
                        <p className="text-xs text-amber-100/90">{pokeEligibility.reason}</p>
                    </div>
                ) : pokeEligibility.code === 'decline_cooldown' ? (
                    <div className="mt-3 rounded-xl border border-zinc-700 bg-zinc-950/80 p-3.5">
                        <p className="text-xs font-medium text-zinc-200">24-hour cooldown active</p>
                        <p className="mt-1 text-xs leading-5 text-zinc-400">{pokeEligibility.reason}</p>
                    </div>
                ) : !pokeEligibility.can_poke ? (
                    <div className="mt-3 rounded-xl border border-zinc-800 bg-zinc-950/80 p-3.5">
                        <p className="text-xs leading-5 text-zinc-400">{pokeEligibility.reason}</p>
                    </div>
                ) : (
                    <form onSubmit={handleSendPoke} className="mt-3 space-y-3">
                        {pokeErrors.poke && (
                            <p className="rounded-lg border border-rose-500/30 bg-rose-500/10 px-3 py-2 text-xs text-rose-200">
                                {pokeErrors.poke}
                            </p>
                        )}

                        <div className="space-y-1.5 rounded-xl border border-zinc-800 bg-zinc-950/80 p-3">
                            <div className="flex items-center justify-between gap-2">
                                <span className="text-[11px] font-medium tracking-wide text-zinc-400 uppercase">
                                    Attached Service Bundle
                                </span>
                                {selectedServices.length > 0 && (
                                    <span className="text-xs font-semibold text-rose-300">
                                        {formatKes(selectedTotalKes)}
                                    </span>
                                )}
                            </div>
                            {selectedServices.length > 0 ? (
                                <p className="text-xs leading-5 text-zinc-200">
                                    {selectedServices.map((service) => service.name).join(' + ')}
                                </p>
                            ) : (
                                <div className="space-y-0.5">
                                    <p className="text-xs font-medium text-zinc-200">
                                        General Poke &mdash; no Services selected
                                    </p>
                                    {worker.services.length > 0 && (
                                        <p className="text-[11px] text-zinc-400">
                                            Tap Services above to attach a Service Bundle to this Poke.
                                        </p>
                                    )}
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
                                rows={3}
                                maxLength={200}
                                value={pokeForm.data.note}
                                onChange={(e) => pokeForm.setData('note', e.target.value)}
                                placeholder="Introduce yourself briefly or share preferred timing..."
                                className="w-full rounded-xl border border-zinc-800 bg-zinc-950 px-3 py-2.5 text-sm text-zinc-100 placeholder:text-zinc-500 focus:border-rose-500 focus:outline-none"
                            />
                            {pokeErrors.note && <p className="text-xs text-rose-300">{pokeErrors.note}</p>}
                        </div>

                        <button
                            type="submit"
                            disabled={pokeForm.processing}
                            className="w-full rounded-xl bg-rose-500 px-4 py-2.5 text-sm font-semibold text-white transition hover:bg-rose-400 disabled:cursor-not-allowed disabled:opacity-50"
                        >
                            {pokeForm.processing ? 'Sending Poke...' : 'Send a Poke'}
                        </button>
                    </form>
                )}
            </section>

            <section className="space-y-3 rounded-2xl border border-zinc-800/80 bg-zinc-900/60 p-4">
                <div className="flex items-center justify-between gap-2">
                    <h2 className="text-sm font-semibold text-white">Ratings</h2>
                    {worker.rating_count > 0 && worker.rating_average !== null && (
                        <span className="rounded-full border border-amber-400/30 bg-amber-400/10 px-2.5 py-0.5 text-xs font-semibold text-amber-200">
                            &#9733; {worker.rating_average.toFixed(1)} ({worker.rating_count}{' '}
                            {worker.rating_count === 1 ? 'Rating' : 'Ratings'})
                        </span>
                    )}
                </div>

                {worker.rating_count === 0 || worker.rating_average === null ? (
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
        </AppShell>
    );
}
