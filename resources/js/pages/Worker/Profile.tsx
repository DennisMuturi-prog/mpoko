import { router, useForm, usePage } from '@inertiajs/react';
import { type FormEvent, useRef, useState } from 'react';

import { AppShell } from '@/layouts/AppShell';
import type { GalleryPhoto, Service, SexWorkerProfile, SharedProps, WorkerService } from '@/types/mpoko';

interface Props {
    profile: SexWorkerProfile;
    services: Service[];
    workerServices: WorkerService[];
    galleryPhotos: GalleryPhoto[];
    maxGalleryPhotos: number;
}

interface ServiceFormItem {
    service_id: number;
    enabled: boolean;
    rate_kes: string;
    note: string;
}

export default function Profile({ profile, services, workerServices, galleryPhotos, maxGalleryPhotos }: Props) {
    const page = usePage<SharedProps>();
    const currentUser = page.props.auth.user;

    const existingByServiceId = new Map<number, WorkerService>(workerServices.map((item) => [item.service_id, item]));

    const profileForm = useForm({
        display_name: currentUser?.display_name ?? '',
        bio: profile.bio ?? '',
    });

    const servicesForm = useForm<{ services: ServiceFormItem[] }>({
        services: services.map((service) => {
            const existing = existingByServiceId.get(service.id);
            return {
                service_id: service.id,
                enabled: Boolean(existing?.active),
                rate_kes: existing ? String(existing.rate_kes) : '',
                note: existing?.note ?? '',
            };
        }),
    });

    const galleryUploadForm = useForm<{ photo: File | null }>({
        photo: null,
    });
    const fileInputRef = useRef<HTMLInputElement | null>(null);
    const [busyPhotoAction, setBusyPhotoAction] = useState(false);

    const serviceErrors = servicesForm.errors as Record<string, string | undefined>;
    const galleryLimitReached = galleryPhotos.length >= maxGalleryPhotos;

    function handleProfileSubmit(event: FormEvent<HTMLFormElement>) {
        event.preventDefault();
        profileForm.patch('/worker/profile', { preserveScroll: true });
    }

    function updateServiceRow(index: number, patch: Partial<ServiceFormItem>) {
        const next = servicesForm.data.services.map((item, idx) => (idx === index ? { ...item, ...patch } : item));
        servicesForm.setData('services', next);
    }

    function handleServicesSubmit(event: FormEvent<HTMLFormElement>) {
        event.preventDefault();
        servicesForm.transform((data) => ({
            services: data.services.map((item) => {
                const parsedRate = Number.parseInt(item.rate_kes, 10);
                return {
                    service_id: item.service_id,
                    enabled: item.enabled,
                    rate_kes: Number.isNaN(parsedRate) ? null : parsedRate,
                    note: item.note,
                };
            }),
        }));
        servicesForm.put('/worker/services', { preserveScroll: true });
    }

    function handlePhotoUpload(event: FormEvent<HTMLFormElement>) {
        event.preventDefault();
        if (!galleryUploadForm.data.photo) {
            return;
        }
        galleryUploadForm.post('/worker/gallery', {
            forceFormData: true,
            preserveScroll: true,
            onSuccess: () => {
                galleryUploadForm.reset('photo');
                if (fileInputRef.current) {
                    fileInputRef.current.value = '';
                }
            },
        });
    }

    function handleSetCover(photoId: number) {
        router.put(
            `/worker/gallery/${photoId}/cover`,
            {},
            {
                preserveScroll: true,
                onStart: () => setBusyPhotoAction(true),
                onFinish: () => setBusyPhotoAction(false),
            },
        );
    }

    function handleMovePhoto(index: number, direction: -1 | 1) {
        const target = index + direction;
        if (target < 0 || target >= galleryPhotos.length) {
            return;
        }

        const nextOrder = galleryPhotos.map((item) => item.id);
        const [moved] = nextOrder.splice(index, 1);
        nextOrder.splice(target, 0, moved);

        router.put(
            '/worker/gallery/order',
            { photo_ids: nextOrder },
            {
                preserveScroll: true,
                onStart: () => setBusyPhotoAction(true),
                onFinish: () => setBusyPhotoAction(false),
            },
        );
    }

    function handleDeletePhoto(photoId: number) {
        router.delete(`/worker/gallery/${photoId}`, {
            preserveScroll: true,
            onStart: () => setBusyPhotoAction(true),
            onFinish: () => setBusyPhotoAction(false),
        });
    }

    return (
        <AppShell title="Sex Worker Profile">
            <section className="rounded-2xl border border-zinc-800/80 bg-zinc-900/60 p-4">
                <div className="space-y-1">
                    <h1 className="text-sm font-semibold text-white">Display Name &amp; Bio</h1>
                    <p className="text-xs text-zinc-400">
                        Only your Display Name and bio are visible to Sex Enjoyers. Your email and legal details stay
                        private.
                    </p>
                </div>

                <form onSubmit={handleProfileSubmit} className="mt-4 space-y-4">
                    <div className="space-y-1.5">
                        <label htmlFor="display_name" className="block text-xs font-medium text-zinc-300">
                            Display Name
                        </label>
                        <input
                            id="display_name"
                            name="display_name"
                            type="text"
                            required
                            minLength={2}
                            maxLength={60}
                            value={profileForm.data.display_name}
                            onChange={(event) => profileForm.setData('display_name', event.target.value)}
                            className="w-full rounded-xl border border-zinc-800 bg-zinc-950 px-3.5 py-2.5 text-sm text-white placeholder:text-zinc-500 focus:border-rose-500 focus:outline-none"
                        />
                        {profileForm.errors.display_name && (
                            <p className="text-xs text-rose-400">{profileForm.errors.display_name}</p>
                        )}
                    </div>

                    <div className="space-y-1.5">
                        <div className="flex items-center justify-between">
                            <label htmlFor="bio" className="block text-xs font-medium text-zinc-300">
                                Bio
                            </label>
                            <span className="text-[11px] text-zinc-500">{profileForm.data.bio.length} / 500</span>
                        </div>
                        <textarea
                            id="bio"
                            name="bio"
                            rows={4}
                            maxLength={500}
                            placeholder="Share a short introduction, your vibe, and what Sex Enjoyers should expect."
                            value={profileForm.data.bio}
                            onChange={(event) => profileForm.setData('bio', event.target.value)}
                            className="w-full rounded-xl border border-zinc-800 bg-zinc-950 px-3.5 py-2.5 text-sm text-white placeholder:text-zinc-500 focus:border-rose-500 focus:outline-none"
                        />
                        {profileForm.errors.bio && <p className="text-xs text-rose-400">{profileForm.errors.bio}</p>}
                    </div>

                    <button
                        type="submit"
                        disabled={profileForm.processing}
                        className="w-full rounded-xl bg-rose-500 px-4 py-2.5 text-sm font-semibold text-white transition hover:bg-rose-400 disabled:opacity-60"
                    >
                        {profileForm.processing ? 'Saving Profile...' : 'Save Profile'}
                    </button>
                </form>
            </section>

            <section className="rounded-2xl border border-zinc-800/80 bg-zinc-900/60 p-4">
                <div className="space-y-1">
                    <h2 className="text-sm font-semibold text-white">Standardized Services &amp; KES Rates</h2>
                    <p className="text-xs text-zinc-400">
                        Enable the Services you offer and set your starting KES Rate. Final terms are agreed in a
                        Conversation and settled off-platform.
                    </p>
                </div>

                <form onSubmit={handleServicesSubmit} className="mt-4 space-y-3">
                    {services.map((service, index) => {
                        const row = servicesForm.data.services[index];
                        if (!row) {
                            return null;
                        }

                        const serviceError = serviceErrors[`services.${index}.service_id`];
                        const rateError = serviceErrors[`services.${index}.rate_kes`];
                        const noteError = serviceErrors[`services.${index}.note`];

                        return (
                            <div
                                key={service.id}
                                className={`rounded-xl border p-3 transition ${
                                    row.enabled
                                        ? 'border-rose-500/40 bg-zinc-950/90'
                                        : 'border-zinc-800/80 bg-zinc-950/40'
                                }`}
                            >
                                <label className="flex cursor-pointer items-center justify-between gap-3">
                                    <span className="text-sm font-medium text-white">{service.name}</span>
                                    <input
                                        type="checkbox"
                                        checked={row.enabled}
                                        onChange={(event) => updateServiceRow(index, { enabled: event.target.checked })}
                                        className="h-4 w-4 rounded accent-rose-500"
                                    />
                                </label>

                                {serviceError && <p className="mt-1.5 text-xs text-rose-400">{serviceError}</p>}

                                {row.enabled && (
                                    <div className="mt-3 space-y-2.5 border-t border-zinc-800/80 pt-3">
                                        <div className="space-y-1">
                                            <label
                                                htmlFor={`service-rate-${service.id}`}
                                                className="block text-[11px] font-medium text-zinc-400"
                                            >
                                                Listed Rate (KES)
                                            </label>
                                            <div className="relative">
                                                <span className="pointer-events-none absolute inset-y-0 left-3 flex items-center text-xs font-semibold text-zinc-400">
                                                    KES
                                                </span>
                                                <input
                                                    id={`service-rate-${service.id}`}
                                                    type="number"
                                                    inputMode="numeric"
                                                    min={1}
                                                    step={1}
                                                    required
                                                    placeholder="3000"
                                                    value={row.rate_kes}
                                                    onChange={(event) =>
                                                        updateServiceRow(index, { rate_kes: event.target.value })
                                                    }
                                                    className="w-full rounded-lg border border-zinc-800 bg-zinc-900 py-2 pr-3 pl-12 text-sm text-white placeholder:text-zinc-500 focus:border-rose-500 focus:outline-none"
                                                />
                                            </div>
                                            {rateError && <p className="text-xs text-rose-400">{rateError}</p>}
                                        </div>

                                        <div className="space-y-1">
                                            <label
                                                htmlFor={`service-note-${service.id}`}
                                                className="block text-[11px] font-medium text-zinc-400"
                                            >
                                                Optional Note
                                            </label>
                                            <input
                                                id={`service-note-${service.id}`}
                                                type="text"
                                                maxLength={240}
                                                placeholder="Optional note (e.g. boundaries or outcall info)"
                                                value={row.note}
                                                onChange={(event) =>
                                                    updateServiceRow(index, { note: event.target.value })
                                                }
                                                className="w-full rounded-lg border border-zinc-800 bg-zinc-900 px-3 py-2 text-xs text-white placeholder:text-zinc-500 focus:border-rose-500 focus:outline-none"
                                            />
                                            {noteError && <p className="text-xs text-rose-400">{noteError}</p>}
                                        </div>
                                    </div>
                                )}
                            </div>
                        );
                    })}

                    <button
                        type="submit"
                        disabled={servicesForm.processing}
                        className="w-full rounded-xl bg-rose-500 px-4 py-2.5 text-sm font-semibold text-white transition hover:bg-rose-400 disabled:opacity-60"
                    >
                        {servicesForm.processing ? 'Saving Services...' : 'Save Services & Rates'}
                    </button>
                </form>
            </section>

            <section className="rounded-2xl border border-zinc-800/80 bg-zinc-900/60 p-4">
                <div className="flex items-start justify-between gap-3">
                    <div className="space-y-1">
                        <h2 className="text-sm font-semibold text-white">Private Gallery</h2>
                        <p className="text-xs text-zinc-400">
                            Visible only to signed-in adult users. Camera and GPS metadata are automatically stripped on
                            upload.
                        </p>
                    </div>
                    <span className="shrink-0 rounded-full border border-zinc-700 bg-zinc-900 px-2.5 py-1 text-xs font-medium text-zinc-200">
                        {galleryPhotos.length} / {maxGalleryPhotos} photos
                    </span>
                </div>

                <form onSubmit={handlePhotoUpload} className="mt-4 space-y-2.5">
                    <div className="flex flex-col gap-2">
                        <input
                            ref={fileInputRef}
                            id="gallery-photo-upload"
                            name="photo"
                            type="file"
                            accept="image/jpeg,image/png,image/webp"
                            disabled={galleryLimitReached || galleryUploadForm.processing}
                            onChange={(event) => {
                                const file = event.target.files?.[0] ?? null;
                                galleryUploadForm.setData('photo', file);
                            }}
                            className="block w-full rounded-xl border border-zinc-800 bg-zinc-950 px-3 py-2 text-xs text-zinc-300 file:mr-3 file:rounded-lg file:border-0 file:bg-zinc-800 file:px-3 file:py-1.5 file:text-xs file:font-semibold file:text-white hover:file:bg-zinc-700 disabled:opacity-60"
                        />
                        {galleryUploadForm.errors.photo && (
                            <p className="text-xs text-rose-400">{galleryUploadForm.errors.photo}</p>
                        )}
                    </div>

                    <button
                        type="submit"
                        disabled={galleryLimitReached || !galleryUploadForm.data.photo || galleryUploadForm.processing}
                        className="w-full rounded-xl bg-rose-500 px-4 py-2.5 text-sm font-semibold text-white transition hover:bg-rose-400 disabled:opacity-50"
                    >
                        {galleryLimitReached
                            ? `Gallery Full (${maxGalleryPhotos} / ${maxGalleryPhotos} photos)`
                            : galleryUploadForm.processing
                              ? 'Uploading Photo...'
                              : 'Upload Photo'}
                    </button>
                </form>

                {galleryPhotos.length === 0 ? (
                    <div className="mt-4 rounded-xl border border-dashed border-zinc-800 bg-zinc-950/60 px-4 py-6 text-center text-xs text-zinc-400">
                        No Gallery photos yet. Your first photo is automatically set as your Scan cover photo.
                    </div>
                ) : (
                    <ul className="mt-4 space-y-3">
                        {galleryPhotos.map((photo, index) => (
                            <li
                                key={photo.id}
                                className="overflow-hidden rounded-xl border border-zinc-800 bg-zinc-950/80"
                            >
                                <div className="relative aspect-[4/3] w-full bg-zinc-900">
                                    <img
                                        src={photo.url}
                                        alt={`Gallery photo ${index + 1}`}
                                        className="h-full w-full object-cover"
                                    />
                                    {photo.is_cover && (
                                        <span className="absolute top-2.5 left-2.5 rounded-full border border-emerald-500/40 bg-zinc-950/90 px-2.5 py-1 text-[11px] font-semibold text-emerald-300">
                                            Scan Cover
                                        </span>
                                    )}
                                </div>

                                <div className="flex flex-wrap items-center justify-between gap-2 p-2.5">
                                    <div className="flex items-center gap-1.5">
                                        {!photo.is_cover && (
                                            <button
                                                type="button"
                                                disabled={busyPhotoAction}
                                                onClick={() => handleSetCover(photo.id)}
                                                className="rounded-lg border border-zinc-700 bg-zinc-900 px-2.5 py-1.5 text-xs font-medium text-zinc-100 transition hover:border-emerald-500/60 hover:text-emerald-200 disabled:opacity-50"
                                            >
                                                Set Cover
                                            </button>
                                        )}
                                        <button
                                            type="button"
                                            disabled={busyPhotoAction || index === 0}
                                            onClick={() => handleMovePhoto(index, -1)}
                                            className="rounded-lg border border-zinc-800 bg-zinc-900 px-2.5 py-1.5 text-xs font-medium text-zinc-300 transition hover:border-zinc-700 hover:text-white disabled:opacity-40"
                                        >
                                            Move Up
                                        </button>
                                        <button
                                            type="button"
                                            disabled={busyPhotoAction || index === galleryPhotos.length - 1}
                                            onClick={() => handleMovePhoto(index, 1)}
                                            className="rounded-lg border border-zinc-800 bg-zinc-900 px-2.5 py-1.5 text-xs font-medium text-zinc-300 transition hover:border-zinc-700 hover:text-white disabled:opacity-40"
                                        >
                                            Move Down
                                        </button>
                                    </div>

                                    <button
                                        type="button"
                                        disabled={busyPhotoAction}
                                        onClick={() => handleDeletePhoto(photo.id)}
                                        className="rounded-lg border border-rose-500/30 bg-rose-500/10 px-2.5 py-1.5 text-xs font-medium text-rose-200 transition hover:bg-rose-500/20 disabled:opacity-50"
                                    >
                                        Delete
                                    </button>
                                </div>
                            </li>
                        ))}
                    </ul>
                )}
            </section>
        </AppShell>
    );
}
