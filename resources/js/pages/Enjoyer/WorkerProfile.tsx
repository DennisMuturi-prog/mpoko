import { Link } from '@inertiajs/react';
import { useState } from 'react';

import { AppShell } from '@/layouts/AppShell';
import type { DiscoveredWorkerProfile, WorkerAvailability } from '@/types/mpoko';

interface Props {
    worker: DiscoveredWorkerProfile;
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

function formatKes(amount: number): string {
    return `KES ${amount.toLocaleString('en-KE')}`;
}

export default function WorkerProfile({ worker, backToScanUrl }: Props) {
    const [activePhotoIndex, setActivePhotoIndex] = useState(0);
    const activePhoto = worker.gallery_photos[activePhotoIndex] ?? worker.gallery_photos[0] ?? null;
    const availability = availabilityBadge[worker.availability];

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
                                ? `${worker.rating_average.toFixed(1)} average across ${worker.rating_count} ${worker.rating_count === 1 ? 'Rating' : 'Ratings'}`
                                : 'No Ratings yet — Ratings are shared mutually after completed Link-Ups.'}
                        </p>
                    </div>

                    {worker.bio.trim() !== '' && (
                        <div className="border-t border-zinc-800 pt-3">
                            <h2 className="text-xs font-medium tracking-wide text-zinc-400 uppercase">About</h2>
                            <p className="mt-1.5 text-sm leading-6 whitespace-pre-line text-zinc-200">{worker.bio}</p>
                        </div>
                    )}
                </div>
            </section>

            <section className="rounded-2xl border border-zinc-800/80 bg-zinc-900/60 p-4">
                <div className="space-y-1">
                    <h2 className="text-sm font-semibold text-white">Services &amp; Listed KES Rates</h2>
                    <p className="text-xs text-zinc-400">
                        Listed Rates are starting points for negotiation in a Conversation. Payment is settled
                        off-platform.
                    </p>
                </div>

                {worker.services.length === 0 ? (
                    <p className="mt-3 text-xs text-zinc-400">No active Services listed right now.</p>
                ) : (
                    <ul className="mt-3 space-y-2.5">
                        {worker.services.map((service) => (
                            <li
                                key={service.service_id}
                                className="rounded-xl border border-zinc-800 bg-zinc-950/80 p-3"
                            >
                                <div className="flex items-center justify-between gap-3">
                                    <span className="text-sm font-medium text-white">{service.name}</span>
                                    <span className="shrink-0 text-sm font-semibold text-rose-300">
                                        {formatKes(service.rate_kes)}
                                    </span>
                                </div>
                                {service.note.trim() !== '' && (
                                    <p className="mt-1.5 text-xs leading-5 text-zinc-400">{service.note}</p>
                                )}
                            </li>
                        ))}
                    </ul>
                )}
            </section>

            <section className="rounded-2xl border border-zinc-800/80 bg-zinc-900/60 p-4">
                <h2 className="text-sm font-semibold text-white">Ratings</h2>
                <p className="mt-1 text-xs leading-5 text-zinc-400">
                    {worker.rating_count > 0 && worker.rating_average !== null
                        ? `${worker.rating_average.toFixed(1)} / 5 from ${worker.rating_count} completed Link-Ups.`
                        : 'No Ratings yet. Verified Ratings appear here after completed Link-Ups.'}
                </p>
            </section>
        </AppShell>
    );
}
